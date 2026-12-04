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
			sq.Expr("COALESCE(" + teamAlias + ".GroupConstrained, false) = false"),
			sq.Expr("COALESCE(" + teamAlias + ".AllowedDomains, '') = ''"),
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

// sessionScopeChannelIDsSQL builds a UNION query returning the ordered IDs of
// all channels in resources. Each resource grant is a separate UNION arm so
// Postgres can use the primary key index on Channels(Id) for listed channels
// and idx_channels_team_id_type for public-channel team grants instead of
// scanning Channels with an OR over subqueries.
func sessionScopeChannelIDsSQL(builder sq.StatementBuilderType, teamID string, resources *model.SessionScopeResources, publicOnly bool) (string, []any, bool, error) {
	if !sessionScopeHasResources(resources) {
		return "", nil, false, nil
	}

	baseBranch := func() sq.SelectBuilder {
		q := builder.Select("Channels.Id", "Channels.DisplayName").
			From("Channels").
			Join("Teams scope_team ON scope_team.Id = Channels.TeamId").
			Where(sq.Eq{
				"Channels.DeleteAt":   0,
				"scope_team.DeleteAt": 0,
			}).
			Where(sq.NotEq{"Channels.Type": []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup}}).
			Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies acp WHERE acp.ID = Channels.Id AND acp.Type = ?)", model.AccessControlPolicyTypeChannel)).
			Where(sq.Expr("NOT EXISTS (SELECT 1 FROM AccessControlPolicies tacp WHERE tacp.ID = scope_team.Id AND tacp.Type = ?)", model.AccessControlPolicyTypeTeam))
		if teamID != "" {
			q = q.Where(sq.Eq{"Channels.TeamId": teamID})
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
		q := baseBranch().Where(sq.Eq{"Channels.Id": resources.ChannelIDs})
		if publicOnly {
			q = q.Where(sq.Eq{"Channels.Type": model.ChannelTypeOpen})
		}
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if resources.OpenTeamPublicChannels {
		q := baseBranch().
			Where(sq.Eq{
				"Channels.Type":              model.ChannelTypeOpen,
				"scope_team.AllowOpenInvite": true,
			}).
			Where(sq.Expr("COALESCE(scope_team.GroupConstrained, false) = false")).
			Where(sq.Expr("COALESCE(scope_team.AllowedDomains, '') = ''"))
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if len(resources.PublicChannelTeamIDs) > 0 && (teamID == "" || slices.Contains(resources.PublicChannelTeamIDs, teamID)) {
		q := baseBranch().
			Where(sq.Eq{
				"Channels.Type":   model.ChannelTypeOpen,
				"Channels.TeamId": resources.PublicChannelTeamIDs,
			})
		if err := addBranch(q); err != nil {
			return "", nil, false, err
		}
	}

	if len(branchSQLs) == 0 {
		return "", nil, false, nil
	}

	rawSQL := "SELECT Id FROM (" + strings.Join(branchSQLs, " UNION ") + ") scoped_channels ORDER BY DisplayName, Id"
	sqlStr, err := sq.Dollar.ReplacePlaceholders(rawSQL)
	if err != nil {
		return "", nil, false, err
	}
	return sqlStr, args, true, nil
}
