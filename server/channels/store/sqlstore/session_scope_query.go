// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"slices"
	"strings"

	sq "github.com/mattermost/squirrel"

	"github.com/mattermost/mattermost/server/public/model"
)

func sessionScopeHasResources(resources *model.SessionScopeResources) bool {
	return resources != nil && (len(resources.ChannelIDs) > 0 || resources.OpenTeamPublicChannels || len(resources.PublicChannelTeamIDs) > 0)
}

// applySessionScopeChannelFilter restricts a query that already selects from
// Channels (aliased as channelAlias) joined to Teams (aliased as teamAlias) to
// the channels in resources. It is the SQL form of model.SessionScopeAllowsChannel
// and model.SessionScopeGrantsTeamPublicChannels and must stay in step with them.
// The caller has already applied the server's limits
// (model.SessionScopeResources.WithLimits).
func applySessionScopeChannelFilter(query sq.SelectBuilder, channelAlias, teamAlias, teamID string, resources *model.SessionScopeResources) sq.SelectBuilder {
	if !sessionScopeHasResources(resources) {
		return query.Where(sq.Expr("1 = 0"))
	}

	cID := channelAlias + ".Id"
	cTeamID := channelAlias + ".TeamId"
	cType := channelAlias + ".Type"
	cDeleteAt := channelAlias + ".DeleteAt"
	tID := teamAlias + ".Id"
	tDeleteAt := teamAlias + ".DeleteAt"

	query = query.
		Where(sq.Eq{
			cDeleteAt: 0,
			tDeleteAt: 0,
		}).
		Where(sq.NotEq{cType: []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup}}).
		Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies acp WHERE acp.ID = "+cID+" AND acp.Type = ?)", model.AccessControlPolicyTypeChannel)).
		Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies tacp WHERE tacp.ID = "+tID+" AND tacp.Type = ?)", model.AccessControlPolicyTypeTeam))

	inScope := sq.Or{}
	if len(resources.ChannelIDs) > 0 {
		inScope = append(inScope, sq.Eq{cID: resources.ChannelIDs})
	}
	if resources.OpenTeamPublicChannels {
		inScope = append(inScope, sq.And{
			sq.Eq{
				cType:                          model.ChannelTypeOpen,
				teamAlias + ".AllowOpenInvite": true,
			},
			sq.Or{
				sq.Eq{teamAlias + ".GroupConstrained": nil},
				sq.Eq{teamAlias + ".GroupConstrained": false},
			},
			sq.Or{
				sq.Eq{teamAlias + ".AllowedDomains": nil},
				sq.Eq{teamAlias + ".AllowedDomains": ""},
			},
		})
	}
	if len(resources.PublicChannelTeamIDs) > 0 && (teamID == "" || slices.Contains(resources.PublicChannelTeamIDs, teamID)) {
		inScope = append(inScope, sq.And{
			sq.Eq{
				cType:   model.ChannelTypeOpen,
				cTeamID: resources.PublicChannelTeamIDs,
			},
		})
	}
	if len(inScope) == 0 {
		return query.Where(sq.Expr("1 = 0"))
	}

	return query.Where(inScope)
}

// sessionScopeChannelInQuery builds the SELECT Channels.Id subquery used by
// SqlPostStore.search inside ChannelId IN (...). Keeping it as a single SELECT
// without UNION lets PostgreSQL pull up the semi-join to probe Channels(Id) by
// primary key when the full-text index on Posts is selective. When teamID is
// set, team eligibility is checked via uncorrelated EXISTS InitPlans so the
// Teams join does not distort Channels cardinality estimates.
func sessionScopeChannelInQuery(builder sq.StatementBuilderType, teamID string, resources *model.SessionScopeResources) sq.SelectBuilder {
	if !sessionScopeHasResources(resources) {
		return builder.Select("Channels.Id").From("Channels").Where(sq.Expr("1 = 0"))
	}

	if teamID == "" {
		q := builder.Select("Channels.Id").
			From("Channels").
			Join("Teams scope_team ON scope_team.Id = Channels.TeamId")
		return applySessionScopeChannelFilter(q, "Channels", "scope_team", "", resources)
	}

	q := builder.Select("Channels.Id").
		From("Channels").
		Where(sq.Eq{
			"Channels.TeamId":   teamID,
			"Channels.DeleteAt": 0,
		}).
		Where(sq.NotEq{"Channels.Type": []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup}}).
		Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies acp WHERE acp.ID = Channels.Id AND acp.Type = ?)", model.AccessControlPolicyTypeChannel)).
		Where(sq.Expr("EXISTS (SELECT 1 FROM Teams scope_team WHERE scope_team.Id = ? AND scope_team.DeleteAt = 0 AND NOT EXISTS (SELECT 1 FROM AccessControlPolicies tacp WHERE tacp.ID = scope_team.Id AND tacp.Type = ?))", teamID, model.AccessControlPolicyTypeTeam))

	inScope := sq.Or{}
	if len(resources.ChannelIDs) > 0 {
		inScope = append(inScope, sq.Eq{"Channels.Id": resources.ChannelIDs})
	}
	if slices.Contains(resources.PublicChannelTeamIDs, teamID) {
		inScope = append(inScope, sq.Eq{"Channels.Type": model.ChannelTypeOpen})
	} else if resources.OpenTeamPublicChannels {
		inScope = append(inScope, sq.And{
			sq.Eq{"Channels.Type": model.ChannelTypeOpen},
			sq.Expr("EXISTS (SELECT 1 FROM Teams scope_team WHERE scope_team.Id = ? AND scope_team.AllowOpenInvite = true AND (scope_team.GroupConstrained IS NULL OR scope_team.GroupConstrained = false) AND (scope_team.AllowedDomains IS NULL OR scope_team.AllowedDomains = ''))", teamID),
		})
	}
	if len(inScope) == 0 {
		return q.Where(sq.Expr("1 = 0"))
	}
	return q.Where(inScope)
}

// sessionScopeChannelIDsSQL builds a UNION query returning the ordered IDs of
// all channels in resources. Each resource grant is a separate UNION arm so
// Postgres can use the primary key index on Channels(Id) for listed channels
// and idx_channels_team_id_type for public-channel team grants instead of an OR
// over IN subqueries. When teamID is set, team eligibility is checked via an
// uncorrelated EXISTS InitPlan so the Teams join does not distort Channels
// cardinality estimates.
func sessionScopeChannelIDsSQL(builder sq.StatementBuilderType, teamID string, resources *model.SessionScopeResources, publicOnly bool) (string, []any, bool, error) {
	if !sessionScopeHasResources(resources) {
		return "", nil, false, nil
	}

	teamEligibleExpr := func(openOnly bool) (string, []any) {
		var sb strings.Builder
		a := []any{teamID}
		sb.WriteString("EXISTS (SELECT 1 FROM Teams scope_team WHERE scope_team.Id = ? AND scope_team.DeleteAt = 0")
		if openOnly {
			sb.WriteString(" AND scope_team.AllowOpenInvite = true AND (scope_team.GroupConstrained IS NULL OR scope_team.GroupConstrained = false) AND (scope_team.AllowedDomains IS NULL OR scope_team.AllowedDomains = '')")
		}
		sb.WriteString(" AND NOT EXISTS (SELECT 1 FROM AccessControlPolicies tacp WHERE tacp.ID = scope_team.Id AND tacp.Type = ?))")
		a = append(a, model.AccessControlPolicyTypeTeam)
		return sb.String(), a
	}

	baseBranch := func(openTeamOnly bool) sq.SelectBuilder {
		q := builder.Select("Channels.DisplayName", "Channels.Id").
			From("Channels").
			Where(sq.Eq{"Channels.DeleteAt": 0}).
			Where(sq.NotEq{"Channels.Type": []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup}})
		if teamID != "" {
			expr, exprArgs := teamEligibleExpr(openTeamOnly)
			q = q.Where(sq.Eq{"Channels.TeamId": teamID}).
				Where(sq.Expr(expr, exprArgs...))
		} else {
			q = q.Join("Teams scope_team ON scope_team.Id = Channels.TeamId").
				Where(sq.Eq{"scope_team.DeleteAt": 0}).
				Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies tacp WHERE tacp.ID = scope_team.Id AND tacp.Type = ?)", model.AccessControlPolicyTypeTeam))
			if openTeamOnly {
				q = q.Where(sq.Eq{"scope_team.AllowOpenInvite": true}).
					Where(sq.Or{
						sq.Eq{"scope_team.GroupConstrained": nil},
						sq.Eq{"scope_team.GroupConstrained": false},
					}).
					Where(sq.Or{
						sq.Eq{"scope_team.AllowedDomains": nil},
						sq.Eq{"scope_team.AllowedDomains": ""},
					})
			}
		}
		return q
	}

	var branchSQLs []string
	var args []any
	addBranch := func(q sq.SelectBuilder) error {
		sqlStr, branchArgs, err := q.ToSql()
		if err != nil {
			return err
		}
		branchSQLs = append(branchSQLs, "("+sqlStr+")")
		args = append(args, branchArgs...)
		return nil
	}

	if len(resources.ChannelIDs) > 0 {
		q := baseBranch(false).Where(sq.Eq{"Channels.Id": resources.ChannelIDs})
		if publicOnly {
			q = q.Where(sq.Eq{"Channels.Type": model.ChannelTypeOpen})
		}
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if resources.OpenTeamPublicChannels {
		q := baseBranch(true).Where(sq.Eq{"Channels.Type": model.ChannelTypeOpen})
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if len(resources.PublicChannelTeamIDs) > 0 && (teamID == "" || slices.Contains(resources.PublicChannelTeamIDs, teamID)) {
		q := baseBranch(false).Where(sq.Eq{"Channels.Type": model.ChannelTypeOpen})
		if teamID == "" {
			q = q.Where(sq.Eq{"Channels.TeamId": resources.PublicChannelTeamIDs})
		}
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if len(branchSQLs) == 0 {
		return "", nil, false, nil
	}

	rawSQL := "SELECT scoped_channels.Id FROM (" + strings.Join(branchSQLs, " UNION ") + ") scoped_channels WHERE NOT EXISTS (SELECT 1 FROM AccessControlPolicies acp WHERE acp.ID = scoped_channels.Id AND acp.Type = ?) ORDER BY scoped_channels.DisplayName, scoped_channels.Id"
	args = append(args, model.AccessControlPolicyTypeChannel)
	sqlStr, err := sq.Dollar.ReplacePlaceholders(rawSQL)
	if err != nil {
		return "", nil, false, err
	}
	return sqlStr, args, true, nil
}
