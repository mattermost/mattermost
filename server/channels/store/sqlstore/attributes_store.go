// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lib/pq"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"
)

type SqlAttributesStore struct {
	*SqlStore
	metrics einterfaces.MetricsInterface
}

// attributeViewsByObjectType is the single source of truth for the
// object-type-to-materialized-view mapping: both the per-type lookup and the
// refresh sweep read it, so adding an object type cannot leave a new view
// perpetually stale.
var attributeViewsByObjectType = map[string]string{
	model.PropertyFieldObjectTypeChannel: "ChannelAttributeView",
	model.PropertyFieldObjectTypeUser:    "UserAttributeView",
}

// userAttributeViewAccessControlGroup limits a UserAttributeView join to the
// access_control row, since other groups can hold user fields too. It's a
// literal because the callers number their placeholders by hand.
const userAttributeViewAccessControlGroup = "UserAttributeView.GroupID = (SELECT ID FROM PropertyGroups WHERE Name = '" + model.AccessControlPropertyGroupName + "')"

// attributeViewFor maps a property-field object type to its materialized view.
// An unrecognized type is an error rather than a fallback to the user view: a
// silent coercion would surface a future miswire as a wrong-but-successful user
// lookup.
func attributeViewFor(objectType string) (string, error) {
	view, ok := attributeViewsByObjectType[objectType]
	if !ok {
		return "", errors.Errorf("unknown object type %q for attribute view", objectType)
	}
	return view, nil
}

// qualify prefixes each column with the given table name. The members-to-remove
// queries join Users, whose columns (Roles, DeleteAt, CreateAt) collide with the
// member columns, so the member SELECT must be table-qualified to stay unambiguous.
func qualify(table string, columns []string) []string {
	qualified := make([]string, len(columns))
	for i, c := range columns {
		qualified[i] = table + "." + c
	}
	return qualified
}

func newSqlAttributesStore(sqlStore *SqlStore, metrics einterfaces.MetricsInterface) store.AttributesStore {
	s := &SqlAttributesStore{
		SqlStore: sqlStore,
		metrics:  metrics,
	}

	return s
}

func (s *SqlAttributesStore) RefreshAttributes() error {
	// Both per-object-type views (migration 000216) refresh on one cadence, so a
	// caller does not have to know which object types it is about to read. They
	// refresh in separate statements, though, so this is not an atomic snapshot:
	// a read straddling a refresh can see the two views a generation apart. Every
	// consumer tolerates that — values are eventually consistent and the
	// membership sync re-runs on cadence and converges. Refreshing only the view
	// whose attributes actually changed is a scale follow-up. Refresh order is
	// unspecified (map iteration) and does not matter: each REFRESH is its own
	// independent statement.
	for _, view := range attributeViewsByObjectType {
		if _, err := s.GetMaster().Exec("REFRESH MATERIALIZED VIEW " + view); err != nil {
			return errors.Wrapf(err, "error refreshing materialized view %s", view)
		}
	}

	return nil
}

func (s *SqlAttributesStore) GetSubject(rctx request.CTX, ID, groupID, objectType string) (*model.Subject, error) {
	subjects, _, err := s.GetSubjects(rctx, groupID, objectType, model.SubjectListOptions{IDs: []string{ID}})
	if err != nil {
		return nil, err
	}
	if len(subjects) == 0 {
		return nil, store.NewErrNotFound("Attributes", ID)
	}
	return subjects[0], nil
}

// subjectsChunk bounds the targets one projection query reads.
const subjectsChunk = 1000

func (s *SqlAttributesStore) GetSubjects(rctx request.CTX, groupID, objectType string, opts model.SubjectListOptions) ([]*model.Subject, string, error) {
	if _, err := attributeViewFor(objectType); err != nil {
		return nil, "", err
	}
	fields, err := s.loadProjectionFields(rctx, objectType)
	if err != nil {
		return nil, "", err
	}
	if len(fields) == 0 {
		return nil, "", nil
	}

	targetIDs := opts.IDs
	next := ""
	if targetIDs == nil {
		limit := opts.Limit
		if limit <= 0 || limit > subjectsChunk {
			limit = subjectsChunk
		}
		query := s.getQueryBuilder().
			Select("DISTINCT TargetID").
			From("PropertyValues").
			Where(sq.Eq{"GroupID": groupID, "FieldID": slices.Collect(mapKeys(fields)), "DeleteAt": 0}).
			Where(sq.Gt{"TargetID": opts.AfterID}).
			OrderBy("TargetID").
			Limit(uint64(limit))
		if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&targetIDs, query); err != nil {
			return nil, "", errors.Wrap(err, "failed to page attribute targets")
		}
		if len(targetIDs) == limit {
			next = targetIDs[len(targetIDs)-1]
		}
	}

	var subjects []*model.Subject
	for chunk := range slices.Chunk(targetIDs, subjectsChunk) {
		projected, err := s.projectSubjects(rctx, groupID, fields, chunk)
		if err != nil {
			return nil, "", err
		}
		subjects = append(subjects, projected...)
	}
	return subjects, next, nil
}

func (s *SqlAttributesStore) GetAttributeChangesSince(rctx request.CTX, groupID, objectType string, since int64) (*model.AttributeChanges, error) {
	if _, err := attributeViewFor(objectType); err != nil {
		return nil, err
	}
	db := s.DBXFromContext(rctx.Context())

	// A field or option change can alter the projection of values nobody wrote. Options are few
	// and can be shared through linked fields of any object type, so any option change counts.
	var schemaChanged []int
	fieldQuery := s.getQueryBuilder().
		Select("1").From("PropertyFields").
		Where(sq.Eq{"ObjectType": objectType}).
		Where(sq.Or{sq.GtOrEq{"UpdateAt": since}, sq.GtOrEq{"DeleteAt": since}}).
		Limit(1)
	if err := db.SelectBuilder(&schemaChanged, fieldQuery); err != nil {
		return nil, errors.Wrap(err, "failed to check property fields for changes")
	}
	if len(schemaChanged) == 0 {
		optionQuery := s.getQueryBuilder().
			Select("1").From("PropertyOptions").
			Where(sq.Or{sq.GtOrEq{"UpdateAt": since}, sq.GtOrEq{"DeleteAt": since}}).
			Limit(1)
		if err := db.SelectBuilder(&schemaChanged, optionQuery); err != nil {
			return nil, errors.Wrap(err, "failed to check property options for changes")
		}
	}
	if len(schemaChanged) > 0 {
		return &model.AttributeChanges{All: true}, nil
	}

	// Deletes move UpdateAt too, so one indexed range finds writes and deletes.
	var targetIDs []string
	valueQuery := s.getQueryBuilder().
		Select("DISTINCT pv.TargetID").
		From("PropertyValues pv").
		Join("PropertyFields pf ON pf.ID = pv.FieldID").
		Where(sq.Eq{"pv.GroupID": groupID, "pf.ObjectType": objectType}).
		Where(sq.GtOrEq{"pv.UpdateAt": since})
	if err := db.SelectBuilder(&targetIDs, valueQuery); err != nil {
		return nil, errors.Wrap(err, "failed to read changed attribute targets")
	}
	return &model.AttributeChanges{TargetIDs: targetIDs}, nil
}

func (s *SqlAttributesStore) GetUserNatives(rctx request.CTX, opts model.UserNativesOptions) ([]*model.UserNatives, error) {
	query := s.getQueryBuilder().
		Select("u.Id AS ID", "u.Email", "u.EmailVerified", "b.UserId IS NOT NULL AS IsBot", "u.CreateAt", "u.UpdateAt", "u.DeleteAt").
		From("Users u").
		LeftJoin("Bots b ON b.UserId = u.Id").
		OrderBy("u.Id")
	switch {
	case opts.IDs != nil:
		if len(opts.IDs) == 0 {
			return nil, nil
		}
		query = query.Where(sq.Eq{"u.Id": opts.IDs})
	case opts.UpdatedSince > 0:
		query = query.Where(sq.GtOrEq{"u.UpdateAt": opts.UpdatedSince})
	default:
		limit := opts.Limit
		if limit <= 0 {
			limit = subjectsChunk
		}
		query = query.Where(sq.Gt{"u.Id": opts.AfterID}).Limit(uint64(limit))
	}

	var natives []*model.UserNatives
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&natives, query); err != nil {
		return nil, errors.Wrap(err, "failed to read native user attributes")
	}
	return natives, nil
}

func (s *SqlAttributesStore) GetChannelMembersPage(rctx request.CTX, channelID, afterUserID string, limit int) ([]*model.ChannelMember, error) {
	if limit <= 0 || limit > MaxPerPage {
		limit = MaxPerPage
	}
	query := s.getQueryBuilder().
		Select(channelMemberSliceColumns()...).
		From("ChannelMembers").
		Where(sq.Eq{"ChannelId": channelID}).
		Where(sq.Gt{"UserId": afterUserID}).
		OrderBy("UserId").
		Limit(uint64(limit))
	members := []*model.ChannelMember{}
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&members, query); err != nil {
		return nil, errors.Wrapf(err, "failed to page members of channel %s", channelID)
	}
	return members, nil
}

func (s *SqlAttributesStore) GetTeamMembersPage(rctx request.CTX, teamID, afterUserID string, limit int) ([]*model.TeamMember, error) {
	if limit <= 0 || limit > MaxPerPage {
		limit = MaxPerPage
	}
	query := s.getQueryBuilder().
		Select(teamMemberSliceColumns()...).
		From("TeamMembers").
		Where(sq.Eq{"TeamId": teamID, "DeleteAt": 0}).
		Where(sq.Gt{"UserId": afterUserID}).
		OrderBy("UserId").
		Limit(uint64(limit))
	members := []*model.TeamMember{}
	if err := s.DBXFromContext(rctx.Context()).SelectBuilder(&members, query); err != nil {
		return nil, errors.Wrapf(err, "failed to page members of team %s", teamID)
	}
	return members, nil
}

func (s *SqlAttributesStore) SearchUsers(rctx request.CTX, opts model.SubjectSearchOptions) ([]*model.User, int64, error) {
	query := s.getQueryBuilder().
		Select(getUsersColumns()...).From("Users").
		OrderBy("Users.Id ASC")

	count := s.getQueryBuilder().Select("COUNT(*)").From("Users")

	if opts.ExcludeSubjectIDs {
		return nil, 0, errors.New("SearchUsers takes no excluded subject ids; only CountUsers does")
	}
	if opts.SubjectIDs != nil {
		if len(opts.SubjectIDs) == 0 {
			return []*model.User{}, 0, nil
		}
		if len(opts.SubjectIDs) > subjectsChunk {
			return nil, 0, errors.Errorf("at most %d subject ids can be hydrated at once, got %d", subjectsChunk, len(opts.SubjectIDs))
		}
	}

	if opts.Query != "" {
		query = query.LeftJoin("UserAttributeView ON Users.Id = UserAttributeView.TargetID AND " + userAttributeViewAccessControlGroup)
		count = count.LeftJoin("UserAttributeView ON Users.Id = UserAttributeView.TargetID AND " + userAttributeViewAccessControlGroup)

		// Wrap the CEL-derived expression in parentheses so that any top-level
		// OR (e.g. produced by "has any of [a, b]") does not bind across the
		// AND-joined WHERE clauses appended below (SubjectID, DeleteAt,
		// TeamID, ExcludeChannelMembers, Cursor, Term). Without these
		// parens, "A OR B AND Users.Id = $X" would be parsed as
		// "A OR (B AND Users.Id = $X)" because AND binds tighter than OR.
		wrapped := "(" + opts.Query + ")"
		query = query.Where(sq.Expr(wrapped, opts.Args...))
		count = count.Where(sq.Expr(wrapped, opts.Args...))
	}

	argCount := len(opts.Args)

	if opts.Limit > 0 {
		query = query.Limit(uint64(opts.Limit))
	} else if opts.Limit > MaxPerPage {
		query = query.Limit(uint64(MaxPerPage))
	}

	if !opts.AllowInactive {
		query = query.Where("Users.DeleteAt = 0")
		count = count.Where("Users.DeleteAt = 0")
	}

	if opts.SubjectID != "" {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("Users.Id = $%d", argCount), opts.SubjectID))
		count = count.Where(sq.Expr(fmt.Sprintf("Users.Id = $%d", argCount), opts.SubjectID))
	}

	if len(opts.SubjectIDs) > 0 {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("Users.Id = ANY($%d)", argCount), pq.Array(opts.SubjectIDs)))
		count = count.Where(sq.Expr(fmt.Sprintf("Users.Id = ANY($%d)", argCount), pq.Array(opts.SubjectIDs)))
	}

	if opts.TeamID != "" {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("Users.Id IN (SELECT UserId FROM TeamMembers WHERE TeamId = $%d AND DeleteAt = 0)", argCount), opts.TeamID))
		count = count.Where(sq.Expr(fmt.Sprintf("Users.Id IN (SELECT UserId FROM TeamMembers WHERE TeamId = $%d AND DeleteAt = 0)", argCount), opts.TeamID))
	}

	// ExcludeChannelMembers and Cursor narrow the page only, so the count numbers its
	// parameters without them.
	countArgCount := argCount

	if opts.ExcludeChannelMembers != "" {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("NOT EXISTS (SELECT 1 FROM ChannelMembers WHERE ChannelMembers.UserId = Users.Id AND ChannelMembers.ChannelId = $%d)", argCount), opts.ExcludeChannelMembers))
	}

	if opts.Cursor.TargetID != "" {
		argCount++
		// Paginate on Users.Id (the ORDER BY column), not UserAttributeView.TargetID.
		// The cursor value is a user id, and TargetID comes from a LEFT JOIN so it
		// is NULL for users with no custom-attribute row — comparing against it
		// silently drops those users (e.g. matches of a native-only policy).
		query = query.Where(sq.Expr(fmt.Sprintf("Users.Id > $%d", argCount), opts.Cursor.TargetID))
	}

	searchFields := subjectSearchFields(opts.ExcludeFullNames)
	if term := opts.Term; strings.TrimSpace(term) != "" {
		_, query = generateSearchQueryForExpression(query, strings.Fields(term), searchFields, argCount)
		_, count = generateSearchQueryForExpression(count, strings.Fields(term), searchFields, countArgCount)
	}

	q, args, err := query.ToSql()
	if err != nil {
		return nil, 0, errors.Wrap(err, "failed to build query for subjects")
	}

	users := []*model.User{}
	if err = s.GetReplica().Select(&users, q, args...); err != nil {
		return nil, 0, errors.Wrapf(err, "failed to find Users with term=%s and searchType=%v", opts.Term, searchFields)
	}

	for _, u := range users {
		u.Sanitize(map[string]bool{})
	}

	var total int64

	if !opts.IgnoreCount {
		err = s.GetReplica().GetBuilder(&total, count)
		if err != nil {
			return nil, 0, errors.Wrapf(err, "failed to count Users with term=%s and searchType=%v", opts.Term, searchFields)
		}
	}

	return users, total, nil
}

// CountUsers counts the users among opts.SubjectIDs, or with ExcludeSubjectIDs every user but
// them, that pass its other filters, as SearchUsers counts a total, in one query however many
// ids there are.
func (s *SqlAttributesStore) CountUsers(rctx request.CTX, opts model.SubjectSearchOptions) (int64, error) {
	if opts.Query != "" || len(opts.Args) > 0 {
		return 0, errors.New("CountUsers takes no expression; pass the matches as SubjectIDs")
	}
	if len(opts.SubjectIDs) == 0 && !opts.ExcludeSubjectIDs {
		return 0, nil
	}

	ids := sq.Expr("Users.Id = ANY($1)", pq.Array(opts.SubjectIDs))
	if opts.ExcludeSubjectIDs {
		ids = sq.Expr("NOT (Users.Id = ANY($1))", pq.Array(append([]string{}, opts.SubjectIDs...)))
	}
	argCount := 1
	count := s.getQueryBuilder().Select("COUNT(*)").From("Users").Where(ids)
	if !opts.AllowInactive {
		count = count.Where("Users.DeleteAt = 0")
	}
	if opts.TeamID != "" {
		argCount++
		count = count.Where(sq.Expr(fmt.Sprintf("Users.Id IN (SELECT UserId FROM TeamMembers WHERE TeamId = $%d AND DeleteAt = 0)", argCount), opts.TeamID))
	}
	if term := opts.Term; strings.TrimSpace(term) != "" {
		_, count = generateSearchQueryForExpression(count, strings.Fields(term), subjectSearchFields(opts.ExcludeFullNames), argCount)
	}

	var total int64
	if err := s.GetReplica().GetBuilder(&total, count); err != nil {
		return 0, errors.Wrapf(err, "failed to count Users with term=%s", opts.Term)
	}
	return total, nil
}

func subjectSearchFields(excludeFullNames bool) []string {
	termFields := UserSearchTypeNames
	if excludeFullNames {
		termFields = UserSearchTypeNamesNoFullName
	}
	searchFields := make([]string, 0, len(termFields))
	for _, field := range termFields {
		searchFields = append(searchFields, "Users."+field)
	}
	return searchFields
}

func (s *SqlAttributesStore) GetChannelMembersToRemove(rctx request.CTX, channelID string, opts model.SubjectSearchOptions) ([]*model.ChannelMember, error) {
	query := s.getQueryBuilder().
		Select(qualify("ChannelMembers", channelMemberSliceColumns())...).From("ChannelMembers").
		// Join Users so native-attribute expressions (e.g. Users.EmailVerified)
		// resolve here, mirroring SearchUsers on the add path.
		LeftJoin("Users ON Users.Id = ChannelMembers.UserId").
		LeftJoin("UserAttributeView ON ChannelMembers.UserId = UserAttributeView.TargetID AND " + userAttributeViewAccessControlGroup).
		OrderBy("ChannelMembers.UserId ASC")

	if opts.Query != "" {
		// A member is removed when they do NOT satisfy the policy; a NULL result
		// (e.g. a missing custom attribute) counts as "does not satisfy" via
		// COALESCE. We must not additionally remove members just because they
		// lack a UserAttributeView row — a native-only policy matches against the
		// Users table, so a user with zero custom attributes can still satisfy it.
		query = query.Where(sq.Expr(fmt.Sprintf("NOT COALESCE((%s), FALSE)", opts.Query), opts.Args...))
	}

	argCount := len(opts.Args)

	argCount++
	query = query.Where(sq.Expr(fmt.Sprintf("ChannelMembers.ChannelId = $%d", argCount), channelID))

	if opts.Limit > 0 {
		query = query.Limit(uint64(opts.Limit))
	} else if opts.Limit > MaxPerPage {
		query = query.Limit(uint64(MaxPerPage))
	}

	if opts.Cursor.TargetID != "" {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("ChannelMembers.UserId > $%d", argCount), opts.Cursor.TargetID))
	}

	q, args, err := query.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "failed to build query for subjects")
	}

	members := []*model.ChannelMember{}
	if err := s.GetReplica().Select(&members, q, args...); err != nil {
		return nil, errors.Wrapf(err, "failed to find channel members with for channel id=%s", channelID)
	}

	return members, nil
}

// Count folded in alongside the max to catch soft deletes: dropping a value that isn't the most
// recently updated leaves MAX(UpdateAt) unchanged, and the stale ETag would keep matching.
func (s *SqlAttributesStore) GetUserPropertyValuesEpoch(rctx request.CTX, userID string) (string, error) {
	query, args, err := s.getQueryBuilder().
		Select("COALESCE(MAX(UpdateAt), 0) AS MaxUpdateAt", "COUNT(*) AS Total").
		From("PropertyValues").
		Where(sq.Eq{"TargetID": userID}).
		Where("DeleteAt = 0").
		ToSql()
	if err != nil {
		return "", errors.Wrap(err, "GetUserPropertyValuesEpoch: failed to build query")
	}

	var epoch struct {
		MaxUpdateAt int64
		Total       int64
	}
	// Master, not replica: the caller invalidates this key right after the write commits, so a
	// lagging replica would re-cache the pre-write epoch and the client would keep 304ing onto
	// content sanitized under the old attributes until the entry expires.
	if err := s.GetMaster().Get(&epoch, query, args...); err != nil {
		return "", errors.Wrap(err, "GetUserPropertyValuesEpoch: query failed")
	}
	return fmt.Sprintf("%d-%d", epoch.MaxUpdateAt, epoch.Total), nil
}

// No-op at the SQL layer; the per-user epoch is cached in and invalidated by the local cache layer.
func (s *SqlAttributesStore) InvalidateUserPropertyValuesEpoch(userID string) {}
func (s *SqlAttributesStore) ClearUserPropertyValuesEpochCache()              {}

// No-op at the SQL layer; the user-attributes Subject is cached in and invalidated by the local
// cache layer.
func (s *SqlAttributesStore) InvalidateUserAttributes(userID string) {}
func (s *SqlAttributesStore) ClearUserAttributesCache()              {}

func (s *SqlAttributesStore) GetTeamMembersToRemove(rctx request.CTX, teamID string, opts model.SubjectSearchOptions) ([]*model.TeamMember, error) {
	query := s.getQueryBuilder().
		Select(qualify("TeamMembers", teamMemberSliceColumns())...).From("TeamMembers").
		// Join Users so native-attribute expressions (e.g. Users.EmailVerified)
		// resolve here, mirroring SearchUsers on the add path.
		LeftJoin("Users ON Users.Id = TeamMembers.UserId").
		LeftJoin("UserAttributeView ON TeamMembers.UserId = UserAttributeView.TargetID AND " + userAttributeViewAccessControlGroup).
		Where("TeamMembers.DeleteAt = 0").
		OrderBy("TeamMembers.UserId ASC")

	if opts.Query != "" {
		// A member is removed when they do NOT satisfy the policy; a NULL result
		// (e.g. a missing custom attribute) counts as "does not satisfy" via
		// COALESCE. We must not additionally remove members just because they
		// lack a UserAttributeView row — a native-only policy matches against the
		// Users table, so a user with zero custom attributes can still satisfy it.
		query = query.Where(sq.Expr(fmt.Sprintf("NOT COALESCE((%s), FALSE)", opts.Query), opts.Args...))
	}

	argCount := len(opts.Args)

	argCount++
	query = query.Where(sq.Expr(fmt.Sprintf("TeamMembers.TeamId = $%d", argCount), teamID))

	// An explicit limit is capped at MaxPerPage; an unset limit (0) intentionally
	// returns every removal candidate for the team. The membership-sync caller
	// consumes the full set in one pass, so capping an unset limit here would
	// permanently leave members beyond the cap in a team they no longer qualify
	// for. The result is naturally bounded by the team's membership.
	if opts.Limit > 0 {
		limit := min(opts.Limit, MaxPerPage)
		query = query.Limit(uint64(limit))
	}

	if opts.Cursor.TargetID != "" {
		argCount++
		query = query.Where(sq.Expr(fmt.Sprintf("TeamMembers.UserId > $%d", argCount), opts.Cursor.TargetID))
	}

	q, args, err := query.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "failed to build query for subjects")
	}

	members := []*model.TeamMember{}
	if err := s.GetReplica().Select(&members, q, args...); err != nil {
		return nil, errors.Wrapf(err, "failed to find team members for team id=%s", teamID)
	}

	return members, nil
}

func generateSearchQueryForExpression(query sq.SelectBuilder, terms []string, fields []string, prevArgs int) (int, sq.SelectBuilder) {
	for _, term := range terms {
		searchFields := []string{}
		termArgs := []any{}
		for _, field := range fields {
			prevArgs++
			searchFields = append(searchFields, fmt.Sprintf("lower(%s) LIKE lower($%d) escape '*' ", field, prevArgs))
			termArgs = append(termArgs, fmt.Sprintf("%%%s%%", strings.TrimLeft(term, "@")))
		}
		prevArgs++
		searchFields = append(searchFields, fmt.Sprintf("lower(%s) LIKE lower($%d) escape '*' ", "Id", prevArgs))
		termArgs = append(termArgs, strings.TrimLeft(term, "@"))
		query = query.Where(fmt.Sprintf("(%s)", strings.Join(searchFields, " OR ")), termArgs...)
	}

	return prevArgs, query
}
