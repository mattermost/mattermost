// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/pkg/errors"

	sq "github.com/mattermost/squirrel"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// Regex to get quoted strings
var (
	quotedStringsRegex = regexp.MustCompile(`("[^"]*")`)
	wildCardRegex      = regexp.MustCompile(`\*($| )`)
)

func membershipSystemPostTypesSQLList() string {
	types := model.MembershipSystemPostTypes()
	quoted := make([]string, len(types))
	for i, t := range types {
		quoted[i] = "'" + t + "'"
	}
	return strings.Join(quoted, ", ")
}

func membershipSystemPostsExcludeSQLClause(tablePrefix string, exclude bool) string {
	if !exclude {
		return ""
	}
	return fmt.Sprintf(" AND %sType NOT IN (%s)", tablePrefix, membershipSystemPostTypesSQLList())
}

func appendMembershipSystemPostsExcludeCondition(query sq.SelectBuilder, tableAlias string, exclude bool) sq.SelectBuilder {
	if !exclude {
		return query
	}
	typeCol := "Type"
	if tableAlias != "" {
		typeCol = tableAlias + ".Type"
	}
	return query.Where(sq.NotEq{typeCol: model.MembershipSystemPostTypes()})
}

type SqlPostStore struct {
	*SqlStore
	metrics           einterfaces.MetricsInterface
	maxPostSizeOnce   sync.Once
	maxPostSizeCached int

	// postsQuery is a starting point for queries that return one or more Posts.
	postsQuery sq.SelectBuilder
}

type postWithExtra struct {
	ThreadReplyCount   int64
	IsFollowing        *bool
	ThreadParticipants model.StringArray
	model.Post
}

func (s *SqlPostStore) ClearCaches() {
}

func postSliceColumnsWithTypes() []struct {
	Name string
	Type reflect.Kind
} {
	return []struct {
		Name string
		Type reflect.Kind
	}{
		{"Id", reflect.String},
		{"CreateAt", reflect.Int64},
		{"UpdateAt", reflect.Int64},
		{"EditAt", reflect.Int64},
		{"DeleteAt", reflect.Int64},
		{"IsPinned", reflect.Bool},
		{"UserId", reflect.String},
		{"ChannelId", reflect.String},
		{"RootId", reflect.String},
		{"OriginalId", reflect.String},
		{"Message", reflect.String},
		{"Type", reflect.String},
		{"Props", reflect.Map},
		{"Hashtags", reflect.String},
		{"Filenames", reflect.Slice},
		{"FileIds", reflect.Slice},
		{"HasReactions", reflect.Bool},
		{"RemoteId", reflect.String},
	}
}

func postToSlice(post *model.Post) []any {
	return []any{
		post.Id,
		post.CreateAt,
		post.UpdateAt,
		post.EditAt,
		post.DeleteAt,
		post.IsPinned,
		post.UserId,
		post.ChannelId,
		post.RootId,
		post.OriginalId,
		post.Message,
		post.Type,
		model.StringInterfaceToJSON(post.Props),
		post.Hashtags,
		model.ArrayToJSON(post.Filenames),
		model.ArrayToJSON(post.FileIds),
		post.HasReactions,
		post.RemoteId,
	}
}

func postSliceColumns() []string {
	colInfos := postSliceColumnsWithTypes()
	cols := make([]string, len(colInfos))
	for i, colInfo := range colInfos {
		cols[i] = colInfo.Name
	}
	return cols
}

func postSliceColumnsWithName(name string) []string {
	colInfos := postSliceColumnsWithTypes()
	cols := make([]string, len(colInfos))
	for i, colInfo := range colInfos {
		cols[i] = name + "." + colInfo.Name
	}
	return cols
}

func postSliceCoalesceQuery() string {
	colInfos := postSliceColumnsWithTypes()
	cols := make([]string, len(colInfos))
	for i, colInfo := range colInfos {
		var defaultValue string
		switch colInfo.Type {
		case reflect.String:
			defaultValue = "''"
		case reflect.Int64:
			defaultValue = "0"
		case reflect.Bool:
			defaultValue = "false"
		case reflect.Map:
			defaultValue = "'{}'"
		case reflect.Slice:
			defaultValue = "'[]'"
		}
		cols[i] = "COALESCE(Posts." + colInfo.Name + "," + defaultValue + ") AS " + colInfo.Name
	}
	return strings.Join(cols, ",")
}

func newSqlPostStore(sqlStore *SqlStore, metrics einterfaces.MetricsInterface) store.PostStore {
	s := &SqlPostStore{
		SqlStore:          sqlStore,
		metrics:           metrics,
		maxPostSizeCached: model.PostMessageMaxRunesV1,
	}

	s.postsQuery = s.getQueryBuilder().
		Select(postSliceColumnsWithName("Posts")...).
		From("Posts")

	return s
}

func (s *SqlPostStore) SaveMultiple(rctx request.CTX, posts []*model.Post) ([]*model.Post, int, error) {
	channelNewPosts := make(map[string]int)
	channelNewRootPosts := make(map[string]int)
	maxDateNewPosts := make(map[string]int64)
	maxDateNewRootPosts := make(map[string]int64)
	rootIds := make(map[string]int)
	maxDateRootIds := make(map[string]int64)
	burnOnReadPosts := make(map[string]*model.TemporaryPost)
	for idx, post := range posts {
		if post.Id != "" && !post.IsRemote() {
			return nil, idx, store.NewErrInvalidInput("Post", "id", post.Id)
		}
		post.PreSave()
		maxPostSize := s.GetMaxPostSize()

		if err := post.IsValid(maxPostSize); err != nil {
			return nil, idx, err
		}
		post.ValidateProps(rctx.Logger())

		if post.Type == model.PostTypeBurnOnRead {
			expireAt := post.GetProp(model.PostPropsExpireAt)
			if expireAt == "" {
				return nil, idx, errors.New("expire_at is required for burn on read posts")
			}

			if post.RootId != "" {
				return nil, idx, errors.New("burn on read posts cannot have a root_id")
			}

			expireAtInt, ok := expireAt.(int64)
			if !ok {
				return nil, idx, fmt.Errorf("expire_at is not a valid int64: %s", expireAt)
			}

			burnOnReadPost, _, err := model.CreateTemporaryPost(post, expireAtInt)
			if err != nil {
				return nil, idx, errors.Wrap(err, "failed to create burn on read post")
			}
			burnOnReadPosts[post.Id] = burnOnReadPost
			continue
		}

		if currentChannelCount, ok := channelNewPosts[post.ChannelId]; !ok {
			if post.ExcludesFromChannelMessageCount() {
				channelNewPosts[post.ChannelId] = 0
			} else {
				channelNewPosts[post.ChannelId] = 1
			}
			maxDateNewPosts[post.ChannelId] = post.CreateAt
		} else {
			if !post.ExcludesFromChannelMessageCount() {
				channelNewPosts[post.ChannelId] = currentChannelCount + 1
			}
			if post.CreateAt > maxDateNewPosts[post.ChannelId] {
				maxDateNewPosts[post.ChannelId] = post.CreateAt
			}
		}

		if post.RootId == "" {
			if currentChannelCount, ok := channelNewRootPosts[post.ChannelId]; !ok {
				if post.ExcludesFromChannelMessageCount() {
					channelNewRootPosts[post.ChannelId] = 0
				} else {
					channelNewRootPosts[post.ChannelId] = 1
				}
				maxDateNewRootPosts[post.ChannelId] = post.CreateAt
			} else {
				if !post.ExcludesFromChannelMessageCount() {
					channelNewRootPosts[post.ChannelId] = currentChannelCount + 1
				}
				if post.CreateAt > maxDateNewRootPosts[post.ChannelId] {
					maxDateNewRootPosts[post.ChannelId] = post.CreateAt
				}
			}
			continue
		}

		if currentRootCount, ok := rootIds[post.RootId]; !ok {
			rootIds[post.RootId] = 1
			maxDateRootIds[post.RootId] = post.CreateAt
		} else {
			rootIds[post.RootId] = currentRootCount + 1
			if post.CreateAt > maxDateRootIds[post.RootId] {
				maxDateRootIds[post.RootId] = post.CreateAt
			}
		}
	}

	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return posts, -1, errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	chunks := chunkSlice(posts, len(postSliceColumns()), s.SqlStore.getMaxInsertParams())
	for _, chunk := range chunks {
		builder := s.getQueryBuilder().Insert("Posts").Columns(postSliceColumns()...)
		for _, post := range chunk {
			builder = builder.Values(postToSlice(post)...)
		}
		if _, err = transaction.ExecBuilder(builder); err != nil {
			return nil, -1, errors.Wrap(err, "failed to save Post")
		}
	}

	if err = s.updateThreadsFromPosts(transaction, posts); err != nil {
		return nil, -1, errors.Wrap(err, "update thread from posts failed")
	}

	if err = s.savePostsPriority(transaction, posts); err != nil {
		return nil, -1, errors.Wrap(err, "failed to save PostPriority")
	}

	if err = s.savePostsPersistentNotifications(transaction, posts); err != nil {
		return nil, -1, errors.Wrap(err, "failed to save posts persistent notifications")
	}

	for _, post := range burnOnReadPosts {
		tmpStore := s.SqlStore.TemporaryPost()
		tps, ok := tmpStore.(*SqlTemporaryPostStore)
		if !ok {
			return nil, -1, errors.New("temporary post store is not a SqlTemporaryPostStore")
		}

		_, err = tps.saveT(transaction, post)
		if err != nil {
			return nil, -1, errors.Wrap(err, "failed to save burn on read post")
		}
	}

	if err = transaction.Commit(); err != nil {
		// don't need to rollback here since the transaction is already closed
		return posts, -1, errors.Wrap(err, "commit_transaction")
	}

	for channelId, count := range channelNewPosts {
		countRoot := channelNewRootPosts[channelId]

		if _, err = s.GetMaster().NamedExec(`UPDATE Channels
			SET LastPostAt = GREATEST(:lastpostat, LastPostAt),
				LastRootPostAt = GREATEST(:lastrootpostat, LastRootPostAt),
				TotalMsgCount = TotalMsgCount + :count,
				TotalMsgCountRoot = TotalMsgCountRoot + :countroot
			WHERE Id = :channelid`, map[string]any{
			"lastpostat":     maxDateNewPosts[channelId],
			"lastrootpostat": maxDateNewRootPosts[channelId],
			"channelid":      channelId,
			"count":          count,
			"countroot":      countRoot,
		}); err != nil {
			rctx.Logger().Warn("Error updating Channel LastPostAt.", mlog.Err(err))
		}
	}

	for rootId := range rootIds {
		if _, err = s.GetMaster().Exec("UPDATE Posts SET UpdateAt = ? WHERE Id = ?", maxDateRootIds[rootId], rootId); err != nil {
			rctx.Logger().Warn("Error updating Post UpdateAt.", mlog.Err(err))
		}
	}

	var unknownRepliesPosts []*model.Post
	for _, post := range posts {
		if post.RootId == "" {
			count, ok := rootIds[post.Id]
			if ok {
				post.ReplyCount += int64(count)
			}
		} else {
			unknownRepliesPosts = append(unknownRepliesPosts, post)
		}
	}

	if len(unknownRepliesPosts) > 0 {
		if err := s.populateReplyCount(unknownRepliesPosts); err != nil {
			rctx.Logger().Warn("Unable to populate the reply count in some posts.", mlog.Err(err))
		}
	}

	return posts, -1, nil
}

func (s *SqlPostStore) Save(rctx request.CTX, post *model.Post) (*model.Post, error) {
	posts, _, err := s.SaveMultiple(rctx, []*model.Post{post})
	if err != nil {
		return nil, err
	}
	return posts[0], nil
}

func (s *SqlPostStore) populateReplyCount(posts []*model.Post) error {
	// Deduplicate root IDs, skipping any root posts (RootId == "").
	seen := make(map[string]struct{}, len(posts))
	var rootIds []string
	for _, post := range posts {
		if post.RootId == "" {
			continue
		}
		if _, ok := seen[post.RootId]; !ok {
			seen[post.RootId] = struct{}{}
			rootIds = append(rootIds, post.RootId)
		}
	}

	// Query in chunks — each root ID uses 1 parameter in the WHERE IN clause.
	counts := map[string]int64{}
	idChunks := chunkSlice(rootIds, 1, s.SqlStore.getMaxInsertParams())
	for _, idChunk := range idChunks {
		countList := []struct {
			RootId string
			Count  int64
		}{}
		query := s.getQueryBuilder().
			Select("RootId, COUNT(Id) AS Count").
			From("Posts").
			Where(sq.Eq{"RootId": idChunk}).
			Where(sq.Eq{"Posts.DeleteAt": 0}).
			GroupBy("RootId")

		if err := s.GetMaster().SelectBuilder(&countList, query); err != nil {
			return errors.Wrap(err, "failed to count Posts")
		}
		for _, c := range countList {
			counts[c.RootId] = c.Count
		}
	}

	for _, post := range posts {
		post.ReplyCount = counts[post.RootId]
	}

	return nil
}

// postPropsUpdateExpr writes :Props over a post's Props, keeping the notification markers of
// the stored row: only CreatePost sets them and only ReleaseDeferredNotification clears them.
// Callers build :Props from a copy of the row read earlier, so without this an edit that
// overlaps a release would write the markers back, and the post would be released, counted,
// and notified a second time. The expression reads the row under its lock, so it also holds
// when the release commits while the update waits.
//
// Rows received through Shared Channels are written as given: the origin cluster releases
// the post, and its federated update is the only thing that clears the markers here.
//
// It must stay free of "::" casts and JSON literals: sqlx named queries treat ":" as the
// start of a parameter name.
const postPropsUpdateExpr = `CASE
	WHEN COALESCE(Posts.RemoteId, '') <> ''
		THEN CAST(:Props AS jsonb)
	ELSE (COALESCE(NULLIF(CAST(:Props AS jsonb), 'null'), jsonb_build_object()) - 'deferred_notification' - 'silent_notification')
		|| jsonb_strip_nulls(jsonb_build_object(
			'deferred_notification', Posts.Props -> 'deferred_notification',
			'silent_notification', Posts.Props -> 'silent_notification'))
END`

// namedGet runs a named statement that returns a single row, with the parameter naming
// rules NamedExec applies.
func namedGet(ex interface {
	Get(dest any, query string, args ...any) error
}, dest any, query string, arg any) error {
	query, args, err := sqlx.Named(namedParamRegex.ReplaceAllStringFunc(query, strings.ToLower), arg)
	if err != nil {
		return err
	}
	return ex.Get(dest, query, args...)
}

func (s *SqlPostStore) Update(rctx request.CTX, newPost *model.Post, oldPost *model.Post) (*model.Post, error) {
	newPost.UpdateAt = model.GetMillis()
	newPost.PreCommit()

	oldPost.DeleteAt = newPost.UpdateAt
	oldPost.UpdateAt = newPost.UpdateAt
	oldPost.OriginalId = oldPost.Id
	oldPost.Id = model.NewId()
	oldPost.PreCommit()

	maxPostSize := s.GetMaxPostSize()

	if err := newPost.IsValid(maxPostSize); err != nil {
		return nil, err
	}
	newPost.ValidateProps(rctx.Logger())

	var storedProps model.StringInterface
	if err := namedGet(s.GetMaster(), &storedProps, `UPDATE Posts
		SET CreateAt=:CreateAt,
			UpdateAt=:UpdateAt,
			EditAt=:EditAt,
			DeleteAt=:DeleteAt,
			IsPinned=:IsPinned,
			UserId=:UserId,
			ChannelId=:ChannelId,
			RootId=:RootId,
			OriginalId=:OriginalId,
			Message=:Message,
			Type=:Type,
			Props=`+postPropsUpdateExpr+`,
			Hashtags=:Hashtags,
			Filenames=:Filenames,
			FileIds=:FileIds,
			HasReactions=:HasReactions,
			RemoteId=:RemoteId
		WHERE
			Id=:Id
		RETURNING Props
		`, newPost); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, errors.Wrapf(err, "failed to update Post with id=%s", newPost.Id)
		}
	} else {
		newPost.SetProps(storedProps)
	}

	time := model.GetMillis()
	if _, err := s.GetMaster().Exec("UPDATE Channels SET LastPostAt = ?  WHERE Id = ? AND LastPostAt < ?", time, newPost.ChannelId, time); err != nil {
		return nil, errors.Wrap(err, "failed to update lastpostat of channels")
	}

	if newPost.RootId != "" {
		if _, err := s.GetMaster().Exec("UPDATE Posts SET UpdateAt = ? WHERE Id = ? AND UpdateAt < ?", time, newPost.RootId, time); err != nil {
			return nil, errors.Wrap(err, "failed to update updateAt of posts")
		}
	}

	// mark the old post as deleted
	builder := s.getQueryBuilder().
		Insert("Posts").
		Columns(postSliceColumns()...).
		Values(postToSlice(oldPost)...)
	if _, err := s.GetMaster().ExecBuilder(builder); err != nil {
		return nil, errors.Wrap(err, "failed to insert the old post")
	}

	return newPost, nil
}

func (s *SqlPostStore) OverwriteMultiple(rctx request.CTX, posts []*model.Post) (_ []*model.Post, _ int, err error) {
	updateAt := model.GetMillis()
	maxPostSize := s.GetMaxPostSize()
	for idx, post := range posts {
		post.UpdateAt = updateAt

		if appErr := post.IsValid(maxPostSize); appErr != nil {
			return nil, idx, appErr
		}
		post.ValidateProps(rctx.Logger())
	}

	tx, err := s.GetMaster().Begin()
	if err != nil {
		return nil, -1, errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(tx, &err)

	for idx, post := range posts {
		var storedProps model.StringInterface
		if err2 := namedGet(tx, &storedProps, `UPDATE Posts
				SET CreateAt=:CreateAt,
					UpdateAt=:UpdateAt,
					EditAt=:EditAt,
					DeleteAt=:DeleteAt,
					IsPinned=:IsPinned,
					UserId=:UserId,
					ChannelId=:ChannelId,
					RootId=:RootId,
					OriginalId=:OriginalId,
					Message=:Message,
					Type=:Type,
					Props=`+postPropsUpdateExpr+`,
					Hashtags=:Hashtags,
					Filenames=:Filenames,
					FileIds=:FileIds,
					HasReactions=:HasReactions,
					RemoteId=:RemoteId
				WHERE
					Id=:Id
				RETURNING Props
			`, post); err2 != nil {
			if !errors.Is(err2, sql.ErrNoRows) {
				return nil, idx, errors.Wrapf(err2, "failed to update Post with id=%s", post.Id)
			}
		} else {
			post.SetProps(storedProps)
		}
		if post.RootId != "" {
			if _, err2 := tx.Exec("UPDATE Threads SET LastReplyAt = ? WHERE PostId = ?", updateAt, post.Id); err2 != nil {
				return nil, idx, errors.Wrapf(err2, "failed to update Threads with postid=%s", post.Id)
			}
		}
	}
	err = tx.Commit()
	if err != nil {
		return nil, -1, errors.Wrap(err, "commit_transaction")
	}

	return posts, -1, nil
}

func (s *SqlPostStore) Overwrite(rctx request.CTX, post *model.Post) (*model.Post, error) {
	posts, _, err := s.OverwriteMultiple(rctx, []*model.Post{post})
	if err != nil {
		return nil, err
	}

	return posts[0], nil
}

func (s *SqlPostStore) ReleaseDeferredNotification(rctx request.CTX, postID string, releaseAt int64) (_ *model.Post, err error) {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return nil, errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	// The containment check is what makes the release happen at most once: a concurrent
	// caller, or an HA peer, blocks on the row lock and then matches no row. Both markers
	// are required because SaveMultiple only left the post out of the message totals if
	// it was silent.
	releaseQuery := s.getQueryBuilder().
		Update("Posts").
		Set("Props", sq.Expr("Props - ?::text - ?::text", model.PostPropsDeferredNotification, model.PostPropsSilentNotification)).
		Set("UpdateAt", sq.Expr("GREATEST(UpdateAt + 1, ?)", releaseAt)).
		Where(sq.Eq{"Id": postID, "DeleteAt": 0}).
		Where(sq.Expr("Props @> ?::jsonb", fmt.Sprintf(`{%q: true, %q: true}`, model.PostPropsDeferredNotification, model.PostPropsSilentNotification))).
		Suffix("RETURNING " + strings.Join(postSliceColumnsWithName("Posts"), ", ") +
			", (SELECT COUNT(*) FROM Posts p WHERE p.RootId = (CASE WHEN Posts.RootId = '' THEN Posts.Id ELSE Posts.RootId END) AND p.DeleteAt = 0) AS ReplyCount")

	var released model.Post
	if err = transaction.GetBuilder(&released, releaseQuery); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "failed to release deferred notification for Post with id=%s", postID)
	}

	countDelta := 1
	if released.ExcludesFromChannelMessageCount() {
		countDelta = 0
	}
	channelQuery := s.getQueryBuilder().
		Update("Channels").
		Set("LastPostAt", sq.Expr("GREATEST(LastPostAt, ?)", releaseAt)).
		Set("TotalMsgCount", sq.Expr("TotalMsgCount + ?", countDelta)).
		Where(sq.Eq{"Id": released.ChannelId})
	if released.RootId == "" {
		channelQuery = channelQuery.
			Set("LastRootPostAt", sq.Expr("GREATEST(LastRootPostAt, ?)", releaseAt)).
			Set("TotalMsgCountRoot", sq.Expr("TotalMsgCountRoot + ?", countDelta))
	}
	if _, err = transaction.ExecBuilder(channelQuery); err != nil {
		return nil, errors.Wrapf(err, "failed to update Channel with id=%s", released.ChannelId)
	}

	if released.RootId != "" {
		threadQuery := s.getQueryBuilder().
			Update("Threads").
			Set("LastReplyAt", sq.Expr("GREATEST(LastReplyAt, ?)", releaseAt)).
			Where(sq.Eq{"PostId": released.RootId})
		if _, err = transaction.ExecBuilder(threadQuery); err != nil {
			return nil, errors.Wrapf(err, "failed to update Thread with id=%s", released.RootId)
		}

		rootQuery := s.getQueryBuilder().
			Update("Posts").
			Set("UpdateAt", sq.Expr("GREATEST(UpdateAt, ?)", releaseAt)).
			Where(sq.Eq{"Id": released.RootId})
		if _, err = transaction.ExecBuilder(rootQuery); err != nil {
			return nil, errors.Wrapf(err, "failed to update root Post with id=%s", released.RootId)
		}
	}

	if countDelta > 0 {
		// Unread state is computed from CreateAt, so anyone who opened the thread or
		// channel while the post was deferred would never see it as unread. Rewind their
		// view to just before it, the way marking a post unread does. Replies only rewind
		// thread memberships: for users with collapsed threads, a channel view rewound to a
		// reply would mark root posts they have already read as new.
		var viewQuery sq.UpdateBuilder
		if released.RootId != "" {
			viewQuery = s.getQueryBuilder().
				Update("ThreadMemberships").
				Set("LastViewed", released.CreateAt-1).
				Set("LastUpdated", releaseAt).
				Where(sq.Eq{"PostId": released.RootId}).
				Where(sq.NotEq{"UserId": released.UserId}).
				Where(sq.GtOrEq{"LastViewed": released.CreateAt})
		} else {
			viewQuery = s.getQueryBuilder().
				Update("ChannelMembers").
				Set("LastViewedAt", released.CreateAt-1).
				Set("LastUpdateAt", releaseAt).
				Where(sq.Eq{"ChannelId": released.ChannelId}).
				Where(sq.NotEq{"UserId": released.UserId}).
				Where(sq.GtOrEq{"LastViewedAt": released.CreateAt})
		}
		if _, err = transaction.ExecBuilder(viewQuery); err != nil {
			return nil, errors.Wrapf(err, "failed to rewind views of Post with id=%s", released.Id)
		}
	}

	if err = transaction.Commit(); err != nil {
		return nil, errors.Wrap(err, "commit_transaction")
	}

	return &released, nil
}

func (s *SqlPostStore) GetFlaggedPosts(userId string, offset int, limit int) (*model.PostList, error) {
	return s.getFlaggedPosts(userId, "", "", offset, limit)
}

func (s *SqlPostStore) GetFlaggedPostsForTeam(userId, teamId string, offset int, limit int) (*model.PostList, error) {
	return s.getFlaggedPosts(userId, "", teamId, offset, limit)
}

func (s *SqlPostStore) GetFlaggedPostsForChannel(userId, channelId string, offset int, limit int) (*model.PostList, error) {
	return s.getFlaggedPosts(userId, channelId, "", offset, limit)
}

// TODO: convert to squirrel HW
func (s *SqlPostStore) getFlaggedPosts(userId, channelId, teamId string, offset int, limit int) (*model.PostList, error) {
	pl := model.NewPostList()

	postColumnsA := strings.Join(postSliceColumnsWithName("A"), ", ")
	postColumnsPosts := strings.Join(postSliceColumnsWithName("Posts"), ", ")

	posts := []*model.Post{}
	query := `
            SELECT
                ` + postColumnsA + `, (SELECT count(*) FROM Posts WHERE Posts.RootId = (CASE WHEN A.RootId = '' THEN A.Id ELSE A.RootId END) AND Posts.DeleteAt = 0) as ReplyCount
            FROM
                (SELECT
                    ` + postColumnsPosts + `
                FROM
                    Posts
                WHERE
                    Id
                IN
                    (
						SELECT
							Name
						FROM
							Preferences
						WHERE
							UserId = ?
							AND Category = ?
					)
					CHANNEL_FILTER
					AND Posts.DeleteAt = 0
                ) as A
            INNER JOIN Channels as B
                ON B.Id = A.ChannelId
			WHERE
				ChannelId IN (
					SELECT
						ChannelId
					FROM
						ChannelMembers
					WHERE UserId = ?
				)
				TEAM_FILTER
            ORDER BY CreateAt DESC
            LIMIT ? OFFSET ?`

	queryParams := []any{userId, model.PreferenceCategoryFlaggedPost}

	var channelClause, teamClause string
	channelClause, queryParams = s.buildFlaggedPostChannelFilterClause(channelId, queryParams)
	query = strings.Replace(query, "CHANNEL_FILTER", channelClause, 1)

	queryParams = append(queryParams, userId)

	teamClause, queryParams = s.buildFlaggedPostTeamFilterClause(teamId, queryParams)
	query = strings.Replace(query, "TEAM_FILTER", teamClause, 1)

	queryParams = append(queryParams, limit, offset)

	if err := s.GetReplica().Select(&posts, query, queryParams...); err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}

	for _, post := range posts {
		pl.AddPost(post)
		pl.AddOrder(post.Id)
	}

	return pl, nil
}

func (s *SqlPostStore) buildFlaggedPostTeamFilterClause(teamId string, queryParams []any) (string, []any) {
	if teamId == "" {
		return "", queryParams
	}

	return "AND B.TeamId = ? OR B.TeamId = ''", append(queryParams, teamId)
}

func (s *SqlPostStore) buildFlaggedPostChannelFilterClause(channelId string, queryParams []any) (string, []any) {
	if channelId == "" {
		return "", queryParams
	}

	return "AND ChannelId = ?", append(queryParams, channelId)
}

func threadUpdatesIncludeDeletions(opts model.GetPostsOptions) bool {
	return opts.UpdatesOnly && opts.Direction == "down" && opts.FromUpdateAt != 0
}

func (s *SqlPostStore) getPostWithCollapsedThreads(rctx request.CTX, id, userID string, opts model.GetPostsOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if id == "" {
		return nil, store.NewErrInvalidInput("Post", "id", id)
	}

	var columns []string
	for _, c := range postSliceColumns() {
		columns = append(columns, "Posts."+c)
	}
	columns = append(columns,
		"COALESCE(Threads.ReplyCount, 0) as ThreadReplyCount",
		"COALESCE(Threads.LastReplyAt, 0) as LastReplyAt",
		"COALESCE(Threads.Participants, '[]') as ThreadParticipants",
		"ThreadMemberships.Following as IsFollowing",
	)
	var post postWithExtra

	query := s.getQueryBuilder().
		Select(columns...).
		From("Posts").
		LeftJoin("Threads ON Threads.PostId = Id").
		LeftJoin("ThreadMemberships ON ThreadMemberships.PostId = Id AND ThreadMemberships.UserId = ?", userID).
		Where(sq.Eq{"Posts.DeleteAt": 0}).
		Where(sq.Eq{"Posts.Id": id})

	if err := s.GetReplica().GetBuilder(&post, query); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Post", id)
		}
		return nil, errors.Wrapf(err, "failed to get Post with id=%s", id)
	}

	posts := []*model.Post{}
	query = s.postsQuery.Where(sq.Eq{"Posts.RootId": id})
	if !threadUpdatesIncludeDeletions(opts) {
		query = query.Where(sq.Eq{"Posts.DeleteAt": 0})
	}

	var sort string
	if opts.Direction != "" {
		if opts.Direction == "up" {
			sort = "DESC"
		} else if opts.Direction == "down" {
			sort = "ASC"
		}
	}
	if sort != "" {
		if opts.UpdatesOnly {
			query = query.OrderBy("UpdateAt " + sort + ", Id " + sort)
		} else {
			query = query.OrderBy("CreateAt " + sort + ", Id " + sort)
		}
	}

	if opts.FromCreateAt != 0 {
		var direction sq.Sqlizer
		var pagination sq.Sqlizer

		if opts.Direction == "down" {
			direction = sq.Gt{"Posts.CreateAt": opts.FromCreateAt}
			pagination = sq.Gt{"Posts.Id": opts.FromPost}
		} else {
			direction = sq.Lt{"Posts.CreateAt": opts.FromCreateAt}
			pagination = sq.Lt{"Posts.Id": opts.FromPost}
		}

		if opts.FromPost != "" {
			query = query.Where(sq.Or{
				direction,
				sq.And{
					sq.Eq{"Posts.CreateAt": opts.FromCreateAt},
					pagination,
				},
			})
		} else {
			query = query.Where(direction)
		}
	}

	if opts.FromUpdateAt != 0 && opts.Direction == "down" {
		direction := sq.Gt{"Posts.UpdateAt": opts.FromUpdateAt}
		if opts.FromPost != "" {
			query = query.Where(sq.Or{
				direction,
				sq.And{
					sq.Eq{"Posts.UpdateAt": opts.FromUpdateAt},
					sq.Gt{"Posts.Id": opts.FromPost},
				},
			})
		} else {
			query = query.Where(direction)
		}
	}

	if opts.PerPage != 0 {
		query = query.Limit(uint64(opts.PerPage + 1))
	}

	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts for thread %s", id)
	}

	var hasNext bool
	if opts.PerPage != 0 {
		if len(posts) == opts.PerPage+1 {
			hasNext = true
		}
	}
	if hasNext {
		// Shave off the last item.
		posts = posts[:len(posts)-1]
	}

	list, err := s.prepareThreadedResponse(rctx, []*postWithExtra{&post}, opts.CollapsedThreadsExtended, false, sanitizeOptions)
	if err != nil {
		return nil, err
	}
	for _, p := range posts {
		list.AddPost(p)
		list.AddOrder(p.Id)
	}
	list.HasNext = &hasNext

	return list, nil
}

func (s *SqlPostStore) Get(rctx request.CTX, id string, opts model.GetPostsOptions, userID string, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if opts.CollapsedThreads {
		return s.getPostWithCollapsedThreads(rctx, id, userID, opts, sanitizeOptions)
	}
	pl := model.NewPostList()

	if id == "" {
		return nil, store.NewErrInvalidInput("Post", "id", id)
	}
	var post model.Post
	postColumns := strings.Join(postSliceColumnsWithName("p"), ", ")
	postFetchQuery := "SELECT " + postColumns + ", (SELECT count(*) FROM Posts WHERE Posts.RootId = (CASE WHEN p.RootId = '' THEN p.Id ELSE p.RootId END) AND Posts.DeleteAt = 0) as ReplyCount FROM Posts p WHERE p.Id = ? AND p.DeleteAt = 0"
	err := s.DBXFromContext(rctx.Context()).Get(&post, postFetchQuery, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Post", id)
		}

		return nil, errors.Wrapf(err, "failed to get Post with id=%s", id)
	}
	pl.AddPost(&post)
	pl.AddOrder(id)
	if !opts.SkipFetchThreads {
		rootId := post.RootId

		rootId = cmp.Or(rootId, post.Id)

		if rootId == "" {
			return nil, errors.Wrapf(err, "invalid rootId with value=%s", rootId)
		}

		var query sq.SelectBuilder
		query = s.getQueryBuilder().
			Select(postSliceColumnsWithName("p")...).
			Column("replycount.num as ReplyCount").
			PrefixExpr(s.getQueryBuilder().
				Select().
				Prefix("WITH replycount as (").
				Columns("count(*) as num").
				From("posts").
				Where(sq.And{
					sq.Eq{"RootId": rootId},
					sq.Eq{"DeleteAt": 0},
				}).Suffix(")"),
			).
			From("Posts p, replycount").
			Where(sq.Or{
				sq.Eq{"p.Id": rootId},
				sq.Eq{"p.RootId": rootId},
			})
		if !threadUpdatesIncludeDeletions(opts) {
			query = query.Where(sq.Eq{"p.DeleteAt": 0})
		}

		var sort string
		if opts.Direction != "" {
			if opts.Direction == "up" {
				sort = "DESC"
			} else if opts.Direction == "down" {
				sort = "ASC"
			}
		}
		if sort != "" {
			if opts.UpdatesOnly {
				query = query.OrderBy("UpdateAt " + sort + ", Id " + sort)
			} else {
				query = query.OrderBy("CreateAt " + sort + ", Id " + sort)
			}
		}

		if opts.FromCreateAt != 0 {
			if opts.Direction == "down" {
				direction := sq.Gt{"p.CreateAt": opts.FromCreateAt}
				if opts.FromPost != "" {
					query = query.Where(sq.Or{
						direction,
						sq.And{
							sq.Eq{"p.CreateAt": opts.FromCreateAt},
							sq.Gt{"p.Id": opts.FromPost},
						},
					})
				} else {
					query = query.Where(direction)
				}
			} else {
				direction := sq.Lt{"p.CreateAt": opts.FromCreateAt}
				if opts.FromPost != "" {
					query = query.Where(sq.Or{
						direction,
						sq.And{
							sq.Eq{"p.CreateAt": opts.FromCreateAt},
							sq.Lt{"p.Id": opts.FromPost},
						},
					})
				} else {
					query = query.Where(direction)
				}
			}
		}

		if opts.FromUpdateAt != 0 {
			if opts.Direction == "down" {
				direction := sq.Gt{"p.UpdateAt": opts.FromUpdateAt}
				if opts.FromPost != "" {
					query = query.Where(sq.Or{
						direction,
						sq.And{
							sq.Eq{"p.UpdateAt": opts.FromUpdateAt},
							sq.Gt{"p.Id": opts.FromPost},
						},
					})
				} else {
					query = query.Where(direction)
				}
			} else {
				direction := sq.Lt{"p.UpdateAt": opts.FromUpdateAt}
				if opts.FromPost != "" {
					query = query.Where(sq.Or{
						direction,
						sq.And{
							sq.Eq{"p.UpdateAt": opts.FromUpdateAt},
							sq.Lt{"p.Id": opts.FromPost},
						},
					})
				} else {
					query = query.Where(direction)
				}
			}
		}

		if opts.PerPage != 0 {
			query = query.Limit(uint64(opts.PerPage + 1))
		}

		posts := []*model.Post{}
		if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
			return nil, errors.Wrap(err, "failed to find Posts")
		}

		var hasNext bool
		if opts.PerPage != 0 {
			if len(posts) == opts.PerPage+1 {
				hasNext = true
			}
		}
		if hasNext {
			// Shave off the last item
			posts = posts[:len(posts)-1]
		}

		for _, p := range posts {
			if p.Type == model.PostTypeBurnOnRead {
				pl.BurnOnReadPosts[p.Id] = p
			}

			if p.Id == id {
				// Based on the conditions above such as sq.Or{ sq.Eq{"p.Id": rootId}, sq.Eq{"p.RootId": rootId}, }
				// posts may contain the "id" post which has already been fetched and added in the "pl"
				// So, skip the "id" to avoid duplicate entry of the post
				continue
			}

			pl.AddPost(p)
			pl.AddOrder(p.Id)
		}
		pl.HasNext = &hasNext
	}
	return pl, nil
}

func (s *SqlPostStore) GetSingle(rctx request.CTX, id string, inclDeleted bool) (*model.Post, error) {
	query := s.postsQuery.Where(sq.Eq{"Posts.Id": id})

	replyCountSubQuery := s.getQueryBuilder().
		Select("COUNT(*)").
		From("Posts p").
		Where(sq.Expr("p.RootId = (CASE WHEN Posts.RootId = '' THEN Posts.Id ELSE Posts.RootId END) AND p.DeleteAt = 0"))

	if !inclDeleted {
		query = query.Where(sq.Eq{"Posts.DeleteAt": 0})
	}
	query = query.Column(sq.Alias(replyCountSubQuery, "ReplyCount"))

	var post model.Post
	if err := s.DBXFromContext(rctx.Context()).GetBuilder(&post, query); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Post", id)
		}
		return nil, errors.Wrapf(err, "failed to get Post with id=%s", id)
	}
	return &post, nil
}

type etagPosts struct {
	Id       string
	UpdateAt int64
}

//nolint:unparam
func (s *SqlPostStore) InvalidateLastPostTimeCache(channelId string) {
}

//nolint:unparam
func (s *SqlPostStore) GetEtag(channelId string, allowFromCache, collapsedThreads bool, includeTranslations bool) string {
	q := s.getQueryBuilder().Select("Id", "UpdateAt").From("Posts").Where(sq.Eq{"ChannelId": channelId}).OrderBy("UpdateAt DESC").Limit(1)
	if collapsedThreads {
		q.Where(sq.Eq{"RootId": ""})
	}
	sql, args := q.MustSql()

	var et etagPosts
	err := s.GetReplica().Get(&et, sql, args...)
	var result string
	if err != nil {
		result = fmt.Sprintf("%v.%v", model.CurrentVersion, model.GetMillis())
	} else {
		result = fmt.Sprintf("%v.%v", model.CurrentVersion, et.UpdateAt)
	}

	return result
}

// Soft deletes a post
// and cleans up the thread if it's a comment
func (s *SqlPostStore) Delete(rctx request.CTX, postID string, time int64, deleteByID string) (err error) {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	id := postIds{}
	// TODO: change this to later delete thread directly from postID
	err = transaction.Get(&id, "SELECT RootId, UserId FROM Posts WHERE Id = ?", postID)
	if err != nil {
		if err == sql.ErrNoRows {
			return store.NewErrNotFound("Post", postID)
		}

		return errors.Wrapf(err, "failed to delete Post with id=%s", postID)
	}

	_, err = transaction.Exec(`UPDATE Posts
			SET DeleteAt = $1,
				UpdateAt = $1,
				Props = jsonb_set(Props, $2, $3)
			WHERE Id = $4 OR RootId = $4`, time, jsonKeyPath(model.PostPropsDeleteBy), jsonStringVal(deleteByID), postID)
	if err != nil {
		return errors.Wrap(err, "failed to update Posts")
	}

	if id.RootId == "" {
		err = s.deleteThread(transaction, postID, time)
	} else {
		err = s.updateThreadAfterReplyDeletion(transaction, id.RootId, id.UserId)
	}

	if err != nil {
		return errors.Wrapf(err, "failed to cleanup Thread with postid=%s", id.RootId)
	}

	if id.RootId != "" {
		updatePostQuery := s.getQueryBuilder().
			Update("Posts").
			Set("UpdateAt", time).
			Where(sq.Eq{"Id": id.RootId})
		if _, err = transaction.ExecBuilder(updatePostQuery); err != nil {
			return errors.Wrapf(err, "failed to update UpdateAt of root post with id=%s", id.RootId)
		}
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

func (s *SqlPostStore) PermanentDelete(rctx request.CTX, postID string) (err error) {
	return s.permanentDelete([]string{postID})
}

func (s *SqlPostStore) permanentDelete(postIds []string) (err error) {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	err = s.permanentDeleteAssociatedData(transaction, postIds)
	if err != nil {
		return err
	}

	query := s.getQueryBuilder().
		Delete("Posts").
		Where(sq.Eq{"Id": postIds})

	if _, err = transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete Posts")
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

// PermanentDeleteAssociatedData deletes the following data items associated with the given post IDs
// and with every reply to them:
// - Threads
// - Reactions
// - Temporary Posts
// - Read Receipts
// - Acknowledgements
// - Priority and persistent notifications
// - Reminders
// - Thread replies if post is a root post
func (s *SqlPostStore) PermanentDeleteAssociatedData(postIds []string) error {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	err = s.permanentDeleteAssociatedData(transaction, postIds)
	if err != nil {
		return err
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

func (s *SqlPostStore) permanentDeleteAssociatedData(transaction *sqlxTxWrapper, postIds []string) (err error) {
	if err = s.permanentDeleteThreads(transaction, postIds); err != nil {
		return err
	}

	// Replies are matched with a subquery instead of by fetching their IDs and passing them as
	// parameters: a root post can have any number of replies, and a statement can only take a
	// limited number of parameters. The subquery gets its own statement because Postgres cannot
	// use an index for a subquery under OR.
	replyIds := sq.Select("Id").From("Posts").Where(sq.Eq{"RootId": postIds})
	for _, table := range []string{
		"Reactions",
		"TemporaryPosts",
		"ReadReceipts",
		"PostAcknowledgements",
		"PostsPriority",
		"PersistentNotifications",
		"PostReminders",
	} {
		if _, err = transaction.ExecBuilder(s.getQueryBuilder().Delete(table).Where(sq.Eq{"PostId": postIds})); err != nil {
			return errors.Wrapf(err, "failed to delete %s", table)
		}
		if _, err = transaction.ExecBuilder(s.getQueryBuilder().Delete(table).Where(sq.Expr("PostId IN (?)", replyIds))); err != nil {
			return errors.Wrapf(err, "failed to delete %s for replies", table)
		}
	}

	query := s.getQueryBuilder().
		Delete("Posts").
		Where(sq.Eq{"RootId": postIds})

	if _, err = transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete Posts")
	}

	return nil
}

type postIds struct {
	Id     string
	RootId string
	UserId string
}

const permanentDeleteByUserBatchSize = 1000

// nextPermanentDeleteBatchForUser returns up to permanentDeleteByUserBatchSize of the user's
// posts, replies before root posts.
func (s *SqlPostStore) nextPermanentDeleteBatchForUser(userId string) ([]postIds, error) {
	batch := []postIds{}
	if err := s.GetMaster().Select(&batch, "SELECT Id, RootId FROM Posts WHERE UserId = ? AND RootId != '' LIMIT ?", userId, permanentDeleteByUserBatchSize); err != nil {
		return nil, errors.Wrapf(err, "failed to find replies with userId=%s", userId)
	}
	if len(batch) > 0 {
		return batch, nil
	}

	if err := s.GetMaster().Select(&batch, "SELECT Id, RootId FROM Posts WHERE UserId = ? LIMIT ?", userId, permanentDeleteByUserBatchSize); err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with userId=%s", userId)
	}
	return batch, nil
}

func (s *SqlPostStore) permanentDeleteBatchForUser(userId string, batch []postIds) (err error) {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	ids := make([]string, 0, len(batch))
	threadIds := map[string]bool{}
	for _, post := range batch {
		ids = append(ids, post.Id)
		if post.RootId != "" {
			threadIds[post.RootId] = true
		}
	}

	if err = s.permanentDeleteAssociatedData(transaction, ids); err != nil {
		return err
	}

	if _, err = transaction.ExecBuilder(s.getQueryBuilder().Delete("Posts").Where(sq.Eq{"Id": ids})); err != nil {
		return errors.Wrap(err, "failed to delete Posts")
	}

	for rootId := range threadIds {
		if err = s.updateThreadAfterReplyDeletion(transaction, rootId, userId); err != nil {
			return err
		}
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

// PermanentDeleteByUser permanently deletes the user's posts, replies first and then root posts
// together with every reply to them, cleaning up threads and post-keyed data along the way.
// File infos are left for the caller, who must remove the files from storage first.
//
// Each batch of posts is deleted in its own transaction, so a call that stops partway can simply
// be repeated. At most store.MaxPostsPerUserPermanentDelete of the user's posts are deleted per
// call; if any remain after that, ErrLimitExceeded is returned and the caller should call again.
func (s *SqlPostStore) PermanentDeleteByUser(rctx request.CTX, userId string) error {
	deleted := 0
	for {
		batch, err := s.nextPermanentDeleteBatchForUser(userId)
		if err != nil {
			return err
		}

		if len(batch) == 0 {
			return nil
		}

		if deleted >= store.MaxPostsPerUserPermanentDelete {
			return store.NewErrLimitExceeded("permanently deleting posts for user", store.MaxPostsPerUserPermanentDelete, "userId="+userId)
		}

		batch = batch[:min(len(batch), store.MaxPostsPerUserPermanentDelete-deleted)]
		if err := s.permanentDeleteBatchForUser(userId, batch); err != nil {
			return err
		}
		deleted += len(batch)
	}
}

// Permanent deletes all channel root posts and comments,
// deletes all threads and thread memberships
// deletes all reactions
// no thread comment cleanup needed, since we are deleting threads and thread memberships
func (s *SqlPostStore) PermanentDeleteByChannel(rctx request.CTX, channelId string) (err error) {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	id := ""
	for {
		ids := []string{}
		err = transaction.Select(&ids, "SELECT Id FROM Posts WHERE ChannelId = ? AND Id > ? ORDER BY Id ASC LIMIT 500", channelId, id)
		if err != nil {
			return errors.Wrapf(err, "failed to fetch Posts with channelId=%s", channelId)
		}

		if len(ids) == 0 {
			break
		}

		id = ids[len(ids)-1]

		if err = s.permanentDeleteThreads(transaction, ids); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)

		if err = s.permanentDeleteReactions(transaction, ids); err != nil {
			return err
		}
		time.Sleep(10 * time.Millisecond)

		if err = s.permanentDeleteTemporaryPosts(transaction, ids); err != nil {
			return err
		}

		if err = s.permanentDeleteReadReceipts(transaction, ids); err != nil {
			return err
		}

		query := s.getQueryBuilder().
			Delete("Posts").
			Where(
				sq.Eq{"Id": ids},
			)
		if _, err = transaction.ExecBuilder(query); err != nil {
			return errors.Wrap(err, "failed to delete Posts")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

func (s *SqlPostStore) prepareThreadedResponse(rctx request.CTX, posts []*postWithExtra, extended, reversed bool, sanitizeOptions map[string]bool) (*model.PostList, error) {
	list := model.NewPostList()
	var userIds []string
	userIdMap := map[string]bool{}
	for _, thread := range posts {
		for _, participantId := range thread.ThreadParticipants {
			if _, ok := userIdMap[participantId]; !ok {
				userIdMap[participantId] = true
				userIds = append(userIds, participantId)
			}
		}
	}
	// usersMap is the global profile map of all participants from all threads.
	usersMap := make(map[string]*model.User, len(userIds))
	if extended {
		users, err := s.User().GetProfileByIds(rctx, userIds, &store.UserGetByIdsOpts{}, true)
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			user.SanitizeProfile(sanitizeOptions, false)
			usersMap[user.Id] = user
		}
	} else {
		for _, userId := range userIds {
			usersMap[userId] = &model.User{Id: userId}
		}
	}

	processPost := func(p *postWithExtra) error {
		p.Post.ReplyCount = p.ThreadReplyCount
		if p.IsFollowing != nil {
			p.Post.IsFollowing = new(*p.IsFollowing)
		}
		for _, userID := range p.ThreadParticipants {
			participant, ok := usersMap[userID]
			if !ok {
				return errors.New("cannot find thread participant with id=" + userID)
			}
			p.Post.Participants = append(p.Post.Participants, participant)
		}
		return nil
	}

	l := len(posts)
	for i := range posts {
		idx := i
		// We need to flip the order if we selected backwards

		if reversed {
			idx = l - i - 1
		}
		if err := processPost(posts[idx]); err != nil {
			return nil, err
		}
		post := &posts[idx].Post
		list.AddPost(post)
		list.AddOrder(posts[idx].Id)
	}

	return list, nil
}

func (s *SqlPostStore) getPostsCollapsedThreads(rctx request.CTX, options model.GetPostsOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	var columns []string
	for _, c := range postSliceColumns() {
		columns = append(columns, "Posts."+c)
	}
	columns = append(columns,
		"COALESCE(Threads.ReplyCount, 0) as ThreadReplyCount",
		"COALESCE(Threads.LastReplyAt, 0) as LastReplyAt",
		"COALESCE(Threads.Participants, '[]') as ThreadParticipants",
		"ThreadMemberships.Following as IsFollowing",
	)
	var posts []*postWithExtra
	offset := options.PerPage * options.Page

	query := s.getQueryBuilder().
		Select(columns...).
		From("Posts").
		LeftJoin("Threads ON Threads.PostId = Posts.Id").
		LeftJoin("ThreadMemberships ON ThreadMemberships.PostId = Posts.Id AND ThreadMemberships.UserId = ?", options.UserId).
		Where(sq.Eq{"Posts.DeleteAt": 0}).
		Where(sq.Eq{"Posts.ChannelId": options.ChannelId}).
		Where(sq.Eq{"Posts.RootId": ""}).
		Limit(uint64(options.PerPage)).
		Offset(uint64(offset)).
		OrderBy("Posts.CreateAt DESC")
	query = appendMembershipSystemPostsExcludeCondition(query, "Posts", options.ExcludeMembershipSystemPosts)

	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", options.ChannelId)
	}

	return s.prepareThreadedResponse(rctx, posts, options.CollapsedThreadsExtended, false, sanitizeOptions)
}

func (s *SqlPostStore) GetPosts(rctx request.CTX, options model.GetPostsOptions, _ bool, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if options.PerPage > 1000 {
		return nil, store.NewErrInvalidInput("Post", "<options.PerPage>", options.PerPage)
	}
	if options.CollapsedThreads {
		return s.getPostsCollapsedThreads(rctx, options, sanitizeOptions)
	}
	offset := options.PerPage * options.Page

	rpc := make(chan store.StoreResult[[]*model.Post], 1)
	go func() {
		posts, err := s.getRootPosts(options.ChannelId, offset, options.PerPage, options.SkipFetchThreads, options.IncludeDeleted, options.ExcludeMembershipSystemPosts)
		rpc <- store.StoreResult[[]*model.Post]{Data: posts, NErr: err}
		close(rpc)
	}()
	cpc := make(chan store.StoreResult[[]*model.Post], 1)
	go func() {
		posts, err := s.getParentsPosts(options.ChannelId, offset, options.PerPage, options.SkipFetchThreads, options.IncludeDeleted, options.ExcludeMembershipSystemPosts)
		cpc <- store.StoreResult[[]*model.Post]{Data: posts, NErr: err}
		close(cpc)
	}()

	list := model.NewPostList()

	rpr := <-rpc
	if rpr.NErr != nil {
		return nil, rpr.NErr
	}

	cpr := <-cpc
	if cpr.NErr != nil {
		return nil, cpr.NErr
	}

	posts := rpr.Data
	parents := cpr.Data

	for _, p := range posts {
		list.AddPost(p)
		list.AddOrder(p.Id)
	}

	for _, p := range parents {
		list.AddPost(p)
	}

	list.MakeNonNil()

	return list, nil
}

func (s *SqlPostStore) getPostsSinceCollapsedThreads(rctx request.CTX, options model.GetPostsSinceOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	var columns []string
	for _, c := range postSliceColumns() {
		columns = append(columns, "Posts."+c)
	}
	columns = append(columns,
		"COALESCE(Threads.ReplyCount, 0) as ThreadReplyCount",
		"COALESCE(Threads.LastReplyAt, 0) as LastReplyAt",
		"COALESCE(Threads.Participants, '[]') as ThreadParticipants",
		"ThreadMemberships.Following as IsFollowing",
	)
	var posts []*postWithExtra

	query := s.getQueryBuilder().
		Select(columns...).
		From("Posts").
		LeftJoin("Threads ON Threads.PostId = Posts.Id").
		LeftJoin("ThreadMemberships ON ThreadMemberships.PostId = Posts.Id AND ThreadMemberships.UserId = ?", options.UserId).
		Where(sq.Eq{"Posts.ChannelId": options.ChannelId}).
		Where(sq.Gt{"Posts.UpdateAt": options.Time}).
		Where(sq.Eq{"Posts.RootId": ""}).
		OrderBy("Posts.CreateAt DESC").
		Limit(1000)
	query = appendMembershipSystemPostsExcludeCondition(query, "Posts", options.ExcludeMembershipSystemPosts)

	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", options.ChannelId)
	}
	return s.prepareThreadedResponse(rctx, posts, options.CollapsedThreadsExtended, false, sanitizeOptions)
}

//nolint:unparam
func (s *SqlPostStore) GetPostsSince(rctx request.CTX, options model.GetPostsSinceOptions, allowFromCache bool, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if options.CollapsedThreads {
		return s.getPostsSinceCollapsedThreads(rctx, options, sanitizeOptions)
	}

	posts := []*model.Post{}

	order := "DESC"
	if options.SortAscending {
		order = "ASC"
	}

	replyCountQuery1 := ""
	replyCountQuery2 := ""
	if options.SkipFetchThreads {
		replyCountQuery1 = `, (SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN p1.RootId = '' THEN p1.Id ELSE p1.RootId END) AND Posts.DeleteAt = 0) as ReplyCount`
		replyCountQuery2 = `, (SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN cte.RootId = '' THEN cte.Id ELSE cte.RootId END) AND Posts.DeleteAt = 0) as ReplyCount`
	}
	var query string
	var params []any

	postColumnsPosts := strings.Join(postSliceColumnsWithName("Posts"), ", ")
	postColumnsCte := strings.Join(postSliceColumnsWithName("cte"), ", ")
	postColumnsP1 := strings.Join(postSliceColumnsWithName("p1"), ", ")

	membershipExcludeClause := membershipSystemPostsExcludeSQLClause("", options.ExcludeMembershipSystemPosts)
	membershipExcludeP1 := membershipSystemPostsExcludeSQLClause("p1.", options.ExcludeMembershipSystemPosts)
	query = `WITH cte AS (SELECT
	       ` + postColumnsPosts + `
	FROM
	       Posts
	WHERE
	       UpdateAt > ? AND ChannelId = ?` + membershipExcludeClause + `
	       LIMIT 1000)
	(SELECT ` + postColumnsCte + replyCountQuery2 + ` FROM cte)
	UNION
	(SELECT ` + postColumnsP1 + replyCountQuery1 + ` FROM Posts p1 WHERE id in (SELECT rootid FROM cte)` + membershipExcludeP1 + `)
	ORDER BY CreateAt ` + order

	params = []any{options.Time, options.ChannelId}
	err := s.GetReplica().Select(&posts, query, params...)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", options.ChannelId)
	}

	list := model.NewPostList()

	for _, p := range posts {
		list.AddPost(p)
		if p.UpdateAt > options.Time {
			list.AddOrder(p.Id)
		}
	}

	return list, nil
}

func (s *SqlPostStore) HasAutoResponsePostByUserSince(options model.GetPostsSinceOptions, userId string) (bool, error) {
	query := `
		SELECT EXISTS (SELECT 1
				FROM
					Posts
				WHERE
					UpdateAt >= ?
					AND
					ChannelId = ?
					AND
					UserId = ?
					AND
					Type = ?
				LIMIT 1)`

	var exist bool
	err := s.GetReplica().Get(&exist, query, options.Time, options.ChannelId, userId, model.PostTypeAutoResponder)
	if err != nil {
		return false, errors.Wrapf(err,
			"failed to check if autoresponse posts in channelId=%s for userId=%s since %s", options.ChannelId, userId, model.GetTimeForMillis(options.Time))
	}

	return exist, nil
}

func (s *SqlPostStore) GetPostsSinceForSync(options model.GetPostsSinceForSyncOptions, cursor model.GetPostsSinceForSyncCursor, limit int) ([]*model.Post, model.GetPostsSinceForSyncCursor, error) {
	query := s.postsQuery

	if options.SinceCreateAt {
		// The redundant lower bound lets the CreateAt index range start at the cursor.
		query = query.Where(sq.GtOrEq{"Posts.CreateAt": cursor.LastPostCreateAt}).Where(sq.Or{
			sq.Gt{"Posts.CreateAt": cursor.LastPostCreateAt},
			sq.And{
				sq.Eq{"Posts.CreateAt": cursor.LastPostCreateAt},
				sq.Gt{"Posts.Id": cursor.LastPostCreateID},
			},
		})
	} else {
		query = query.Where(sq.GtOrEq{"Posts.UpdateAt": cursor.LastPostUpdateAt}).Where(sq.Or{
			sq.Gt{"Posts.UpdateAt": cursor.LastPostUpdateAt},
			sq.And{sq.Eq{"Posts.UpdateAt": cursor.LastPostUpdateAt}, sq.Gt{"Posts.Id": cursor.LastPostUpdateID}},
		})
	}

	if options.ChannelId != "" {
		query = query.Where(sq.Eq{"Posts.ChannelId": options.ChannelId})
	}

	if !options.IncludeDeleted {
		query = query.Where(sq.Eq{"Posts.DeleteAt": 0})
	}

	if options.ExcludeRemoteId != "" {
		query = query.Where(sq.NotEq{"COALESCE(Posts.RemoteId,'')": options.ExcludeRemoteId})
	}

	if options.ExcludeChannelMetadataSystemPosts {
		query = query.Where(sq.NotEq{"Posts.Type": []string{
			model.PostTypeHeaderChange,
			model.PostTypeDisplaynameChange,
			model.PostTypePurposeChange,
		}})
	}

	if len(options.ExcludedPostTypes) > 0 {
		query = query.Where(sq.NotEq{"Posts.Type": options.ExcludedPostTypes})
	}

	posts := []*model.Post{}
	var err error
	switch {
	case options.SinceCreateAt && options.IncludeDeleted:
		posts, err = s.getPostsSinceCreateForSyncIncludingDeleted(query, limit)
	case options.SinceCreateAt:
		err = s.GetReplica().SelectBuilder(&posts, query.OrderBy("Posts.CreateAt", "Posts.Id").Limit(uint64(limit)))
	default:
		err = s.GetReplica().SelectBuilder(&posts, query.OrderBy("Posts.UpdateAt", "Id").Limit(uint64(limit)))
	}
	if err != nil {
		return nil, cursor, errors.Wrapf(err, "error getting Posts with channelId=%s", options.ChannelId)
	}

	if len(posts) != 0 {
		if options.SinceCreateAt {
			cursor.LastPostCreateAt = posts[len(posts)-1].CreateAt
			cursor.LastPostCreateID = posts[len(posts)-1].Id
		} else {
			cursor.LastPostUpdateAt = posts[len(posts)-1].UpdateAt
			cursor.LastPostUpdateID = posts[len(posts)-1].Id
		}
	}
	return posts, cursor, nil
}

// getPostsSinceCreateForSyncIncludingDeleted pages live and deleted posts with separate queries, since no
// index orders a channel's posts by CreateAt across all DeleteAt values, and merges them by (CreateAt, Id).
// Both queries must share one snapshot on one replica, or a deleted post could be missed for good or
// returned by both.
func (s *SqlPostStore) getPostsSinceCreateForSyncIncludingDeleted(query sq.SelectBuilder, limit int) (_ []*model.Post, err error) {
	tx, err := s.GetReplica().BeginWithIsolation(&sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(tx, &err)

	live := []*model.Post{}
	liveQuery := query.Where(sq.Eq{"Posts.DeleteAt": 0}).OrderBy("Posts.CreateAt", "Posts.Id").Limit(uint64(limit))
	if err = tx.SelectBuilder(&live, liveQuery); err != nil {
		return nil, errors.Wrap(err, "failed to get live posts")
	}

	deletedQuery := query.Where(sq.Gt{"Posts.DeleteAt": 0})
	if len(live) == limit {
		deletedQuery = deletedQuery.Where(sq.LtOrEq{"Posts.CreateAt": live[limit-1].CreateAt})
	}
	// "+ 0" keeps the planner from walking the server-wide CreateAt index hoping LIMIT stops it early.
	deletedQuery = deletedQuery.OrderBy("Posts.CreateAt + 0", "Posts.Id").Limit(uint64(limit))
	deleted := []*model.Post{}
	if err = tx.SelectBuilder(&deleted, deletedQuery); err != nil {
		return nil, errors.Wrap(err, "failed to get deleted posts")
	}

	if err = tx.Commit(); err != nil {
		return nil, errors.Wrap(err, "commit_transaction")
	}

	posts := append(live, deleted...)
	slices.SortFunc(posts, func(a, b *model.Post) int {
		return cmp.Or(cmp.Compare(a.CreateAt, b.CreateAt), strings.Compare(a.Id, b.Id))
	})
	if len(posts) > limit {
		posts = posts[:limit]
	}
	return posts, nil
}

func (s *SqlPostStore) GetPostsBefore(rctx request.CTX, options model.GetPostsOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	return s.getPostsAround(rctx, true, options, sanitizeOptions)
}

func (s *SqlPostStore) GetPostsAfter(rctx request.CTX, options model.GetPostsOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	return s.getPostsAround(rctx, false, options, sanitizeOptions)
}

func (s *SqlPostStore) GetPostsForReporting(rctx request.CTX, queryParams model.ReportPostQueryParams) (*model.ReportPostListResponse, error) {
	// Validate required parameters
	if queryParams.ChannelId == "" {
		return nil, store.NewErrInvalidInput("Post", "ChannelId", "")
	}

	// Convert model field names to SQL column names
	timeField := "CreateAt"
	if queryParams.TimeField == model.ReportingTimeFieldUpdateAt {
		timeField = "UpdateAt"
	}

	sortDirection := "ASC"
	if queryParams.SortDirection == model.ReportingSortDirectionDesc {
		sortDirection = "DESC"
	}

	// Build base query - request one extra to determine if there are more pages
	query := s.postsQuery.
		Where(sq.Eq{"ChannelId": queryParams.ChannelId}).
		OrderBy(fmt.Sprintf("%s %s", timeField, sortDirection), fmt.Sprintf("Id %s", sortDirection)).
		Limit(uint64(queryParams.PerPage + 1))

	// Apply cursor pagination: continue from where the last query left off using time + ID
	// Use row value comparison for efficient pagination: (timeField, Id) > (cursor_time, cursor_id)
	if sortDirection == "ASC" {
		query = query.Where(
			fmt.Sprintf("(%s, Id) > (?, ?)", timeField),
			queryParams.CursorTime,
			queryParams.CursorId,
		)
	} else {
		query = query.Where(
			fmt.Sprintf("(%s, Id) < (?, ?)", timeField),
			queryParams.CursorTime,
			queryParams.CursorId,
		)
	}

	// Add delete filter
	if !queryParams.IncludeDeleted {
		query = query.Where(sq.Eq{"DeleteAt": 0})
	}

	// Exclude all system posts
	// System posts are any posts with Type starting with "system_"
	if queryParams.ExcludeSystemPosts {
		query = query.Where(sq.NotLike{"Type": model.PostSystemMessagePrefix + "%"})
	}

	// Execute query on replica
	posts := []*model.Post{}
	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrap(err, "failed to get posts for reporting")
	}

	// Determine if there are more pages and calculate next cursor
	// We request perPage+1 to detect if more results exist:
	// - If we get exactly perPage posts: no more results, nextCursor = nil
	// - If we get perPage+1 posts: more results exist, create cursor from last returned post
	var nextCursor *model.ReportPostOptionsCursor
	if len(posts) == queryParams.PerPage+1 {
		// More results available beyond this page
		// The cursor should point to the last post we're returning (posts[perPage-1]),
		// so the next request continues from there
		// Example: perPage=5, fetched 6 posts (indices 0-5)
		//   - Return posts[0:5] to client
		//   - Cursor points to posts[4] (last returned post)
		//   - posts[5] is discarded (only used to detect "has more")
		lastPostReturned := posts[queryParams.PerPage-1]
		var nextCursorTime int64
		if queryParams.TimeField == model.ReportingTimeFieldUpdateAt {
			nextCursorTime = lastPostReturned.UpdateAt
		} else {
			nextCursorTime = lastPostReturned.CreateAt
		}

		// Encode cursor with all query-affecting parameters
		nextCursor = &model.ReportPostOptionsCursor{
			Cursor: model.EncodeReportPostCursor(
				queryParams.ChannelId,
				queryParams.TimeField,
				queryParams.IncludeDeleted,
				queryParams.ExcludeSystemPosts,
				queryParams.SortDirection,
				nextCursorTime,
				lastPostReturned.Id,
			),
		}
		// Trim to the requested page size
		posts = posts[:queryParams.PerPage]
	}

	// Return posts as ordered array (already sorted by the query)
	return &model.ReportPostListResponse{
		Posts:      posts,
		NextCursor: nextCursor,
	}, nil
}

func (s *SqlPostStore) GetPostsByThread(threadId string, since int64) ([]*model.Post, error) {
	query := s.postsQuery.
		Where(sq.Eq{"RootId": threadId}).
		Where(sq.Eq{"DeleteAt": 0}).
		Where(sq.GtOrEq{"CreateAt": since})

	result := []*model.Post{}
	err := s.GetReplica().SelectBuilder(&result, query)
	if err != nil {
		return nil, errors.Wrap(err, "failed to fetch thread posts")
	}

	return result, nil
}

func (s *SqlPostStore) getPostsAround(rctx request.CTX, before bool, options model.GetPostsOptions, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if options.Page < 0 {
		return nil, store.NewErrInvalidInput("Post", "<options.Page>", options.Page)
	}

	if options.PerPage < 0 {
		return nil, store.NewErrInvalidInput("Post", "<options.PerPage>", options.PerPage)
	}

	offset := options.Page * options.PerPage
	posts := []*postWithExtra{}
	parents := []*model.Post{}

	var direction string
	var sort string
	if before {
		direction = "<"
		sort = "DESC"
	} else {
		direction = ">"
		sort = "ASC"
	}
	columns := postSliceColumnsWithName("p")
	if options.CollapsedThreads {
		columns = append(columns,
			"COALESCE(Threads.ReplyCount, 0) as ThreadReplyCount",
			"COALESCE(Threads.LastReplyAt, 0) as LastReplyAt",
			"COALESCE(Threads.Participants, '[]') as ThreadParticipants",
			"ThreadMemberships.Following as IsFollowing",
		)
	}
	query := s.getQueryBuilder().Select(columns...)
	replyCountSubQuery := s.getQueryBuilder().Select("COUNT(*)").From("Posts").Where(sq.Expr("Posts.RootId = (CASE WHEN p.RootId = '' THEN p.Id ELSE p.RootId END)"))

	query = query.
		Where(sq.Expr(`CreateAt `+direction+` (SELECT CreateAt FROM Posts WHERE Id = ?)`, options.PostId)).
		Where(sq.Eq{"p.ChannelId": options.ChannelId})

	// Skip burn-on-read posts already expired for the user so pagination can page
	// past a run of them instead of returning a window that filters to empty and
	// looks like the end of the channel (MM-67500). Only applied when the feature
	// is enabled, so there is no query overhead otherwise.
	if options.ExcludeExpiredBurnOnReadPosts {
		query = query.Where(burnOnReadVisibleCondition("p", options.UserId))
	}

	if !options.IncludeDeleted {
		replyCountSubQuery = replyCountSubQuery.Where(sq.Expr("Posts.DeleteAt = 0"))
		query = query.Where(sq.Eq{"p.DeleteAt": int(0)})
	}

	query = appendMembershipSystemPostsExcludeCondition(query, "p", options.ExcludeMembershipSystemPosts)

	if options.CollapsedThreads {
		query = query.Where(sq.Eq{"RootId": ""})
		query = query.LeftJoin("Threads ON Threads.PostId = p.Id").LeftJoin("ThreadMemberships ON ThreadMemberships.PostId = p.Id AND ThreadMemberships.UserId=?", options.UserId)
	} else {
		query = query.Column(sq.Alias(replyCountSubQuery, "ReplyCount"))
	}
	query = query.From("Posts p").
		OrderBy("p.CreateAt " + sort).
		Limit(uint64(options.PerPage)).
		Offset(uint64(offset))

	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", options.ChannelId)
	}

	if !options.CollapsedThreads && len(posts) > 0 {
		rootIds := []string{}
		for _, post := range posts {
			rootIds = append(rootIds, post.Id)
			if post.RootId != "" {
				rootIds = append(rootIds, post.RootId)
			}
		}
		rootQuery := s.getQueryBuilder().Select(postSliceColumnsWithName("p")...)
		idQuery := sq.Or{
			sq.Eq{"Id": rootIds},
		}
		rootQuery = rootQuery.Column(sq.Alias(replyCountSubQuery, "ReplyCount"))
		if !options.SkipFetchThreads {
			idQuery = append(idQuery, sq.Eq{"RootId": rootIds}) // preserve original behaviour
		}

		rootQuery = rootQuery.From("Posts p").
			Where(sq.And{
				idQuery,
				sq.Eq{"p.ChannelId": options.ChannelId},
			}).
			OrderBy("CreateAt DESC")

		if !options.IncludeDeleted {
			rootQuery = rootQuery.Where(sq.Eq{"p.DeleteAt": 0})
		}

		rootQuery = appendMembershipSystemPostsExcludeCondition(rootQuery, "p", options.ExcludeMembershipSystemPosts)

		if err := s.GetReplica().SelectBuilder(&parents, rootQuery); err != nil {
			return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", options.ChannelId)
		}
	}

	list, err := s.prepareThreadedResponse(rctx, posts, options.CollapsedThreadsExtended, !before, sanitizeOptions)
	if err != nil {
		return nil, err
	}

	for _, p := range parents {
		list.AddPost(p)
	}

	return list, nil
}

func (s *SqlPostStore) GetPostIdBeforeTime(channelId string, time int64, collapsedThreads bool, excludeMembershipSystemPosts bool) (string, error) {
	return s.getPostIdAroundTime(channelId, time, true, collapsedThreads, excludeMembershipSystemPosts)
}

func (s *SqlPostStore) GetPostIdAfterTime(channelId string, time int64, collapsedThreads bool, excludeMembershipSystemPosts bool) (string, error) {
	return s.getPostIdAroundTime(channelId, time, false, collapsedThreads, excludeMembershipSystemPosts)
}

func (s *SqlPostStore) getPostIdAroundTime(channelId string, time int64, before bool, collapsedThreads bool, excludeMembershipSystemPosts bool) (string, error) {
	var direction sq.Sqlizer
	var sort string
	if before {
		direction = sq.Lt{"CreateAt": time}
		sort = "DESC"
	} else {
		direction = sq.Gt{"CreateAt": time}
		sort = "ASC"
	}

	query := s.getQueryBuilder().
		Select("Id").
		From("Posts").
		Where(direction).
		Where(sq.Eq{"Posts.ChannelId": channelId}).
		Where(sq.Eq{"Posts.DeleteAt": int(0)}).
		OrderBy("Posts.CreateAt " + sort).
		Limit(1)
	if collapsedThreads {
		query = query.Where(sq.Eq{"Posts.RootId": ""})
	}
	query = appendMembershipSystemPostsExcludeCondition(query, "Posts", excludeMembershipSystemPosts)

	var postId string
	if err := s.GetMaster().GetBuilder(&postId, query); err != nil {
		if err != sql.ErrNoRows {
			return "", errors.Wrapf(err, "failed to get Post id with channelId=%s", channelId)
		}
	}

	return postId, nil
}

// burnOnReadVisibleCondition returns a SQL condition that excludes burn-on-read
// posts whose read receipt has already expired for the given user. Posts that are
// not burn-on-read, are authored by the user, or have no expired receipt (no
// receipt at all, which renders as a placeholder, or a receipt that is still
// valid) are kept. Applying this in the query itself lets channel reads page past
// an arbitrarily long run of expired burn-on-read posts in a single round trip,
// instead of returning a window full of posts that are later filtered out.
//
// The Type check is intentionally first so that, for the overwhelmingly common
// non-burn-on-read posts, the optimizer short-circuits and never evaluates the
// ReadReceipts subquery. When userID is empty the condition is a no-op.
func burnOnReadVisibleCondition(alias, userID string) sq.Sqlizer {
	if userID == "" {
		return sq.Eq{}
	}
	return sq.Expr(
		"("+alias+".Type != ? OR "+alias+".UserId = ? OR NOT EXISTS ("+
			"SELECT 1 FROM ReadReceipts rr "+
			"WHERE rr.PostId = "+alias+".Id AND rr.UserId = ? AND rr.ExpireAt < ?"+
			"))",
		model.PostTypeBurnOnRead, userID, userID, model.GetMillis(),
	)
}

// GetVisiblePostIdAroundTime finds the nearest post before or after the given
// timestamp that is visible to the user, skipping over burn-on-read posts whose
// read receipt has already expired for that user. Because the filtering happens
// in a single query, any number of consecutive expired posts are skipped in one
// round trip, so pagination cursors never point at a post the user can't see.
func (s *SqlPostStore) GetVisiblePostIdAroundTime(channelId string, time int64, before bool, collapsedThreads bool, userId string, excludeMembershipSystemPosts bool) (string, error) {
	var direction sq.Sqlizer
	var sort string
	if before {
		direction = sq.Lt{"Posts.CreateAt": time}
		sort = "DESC"
	} else {
		direction = sq.Gt{"Posts.CreateAt": time}
		sort = "ASC"
	}

	conditions := sq.And{
		direction,
		sq.Eq{"Posts.ChannelId": channelId},
		sq.Eq{"Posts.DeleteAt": int(0)},
		burnOnReadVisibleCondition("Posts", userId),
	}
	if collapsedThreads {
		conditions = append(conditions, sq.Eq{"Posts.RootId": ""})
	}
	if excludeMembershipSystemPosts {
		conditions = append(conditions, sq.NotEq{"Posts.Type": model.MembershipSystemPostTypes()})
	}

	query := s.getQueryBuilder().
		Select("Posts.Id").
		From("Posts").
		Where(conditions).
		OrderBy("Posts.CreateAt " + sort).
		Limit(1)

	var postId string
	if err := s.GetMaster().GetBuilder(&postId, query); err != nil {
		if err != sql.ErrNoRows {
			return "", errors.Wrapf(err, "failed to get visible Post id with channelId=%s", channelId)
		}
	}

	return postId, nil
}

func (s *SqlPostStore) GetPostAfterTime(channelId string, time int64, collapsedThreads bool) (*model.Post, error) {
	conditions := sq.And{
		sq.Gt{"Posts.CreateAt": time},
		sq.Eq{"Posts.ChannelId": channelId},
		sq.Eq{"Posts.DeleteAt": int(0)},
	}
	if collapsedThreads {
		conditions = sq.And{conditions, sq.Eq{"RootId": ""}}
	}
	query := s.postsQuery.
		Where(conditions).
		OrderBy("Posts.CreateAt ASC").
		Limit(1)

	var post model.Post
	if err := s.GetMaster().GetBuilder(&post, query); err != nil {
		if err != sql.ErrNoRows {
			return nil, errors.Wrapf(err, "failed to get Post with channelId=%s", channelId)
		}
	}

	return &post, nil
}

func (s *SqlPostStore) getRootPosts(channelId string, offset int, limit int, skipFetchThreads bool, includeDeleted bool, excludeMembershipSystemPosts bool) ([]*model.Post, error) {
	posts := []*model.Post{}
	var fetchQuery string
	postColumnsP := strings.Join(postSliceColumnsWithName("p"), ", ")
	postColumnsPosts := strings.Join(postSliceColumnsWithName("Posts"), ", ")
	membershipExcludeP := membershipSystemPostsExcludeSQLClause("p.", excludeMembershipSystemPosts)
	membershipExcludePosts := membershipSystemPostsExcludeSQLClause("Posts.", excludeMembershipSystemPosts)
	if skipFetchThreads {
		fetchQuery = "SELECT " + postColumnsP + ", (SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN p.RootId = '' THEN p.Id ELSE p.RootId END)) as ReplyCount FROM Posts p WHERE p.ChannelId = ?" + membershipExcludeP + " ORDER BY p.CreateAt DESC LIMIT ? OFFSET ?"
		if !includeDeleted {
			fetchQuery = "SELECT " + postColumnsP + ", (SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN p.RootId = '' THEN p.Id ELSE p.RootId END) AND Posts.DeleteAt = 0) as ReplyCount FROM Posts p WHERE p.ChannelId = ? AND p.DeleteAt = 0" + membershipExcludeP + " ORDER BY p.CreateAt DESC LIMIT ? OFFSET ?"
		}
	} else {
		fetchQuery = "SELECT " + postColumnsPosts + " FROM Posts WHERE Posts.ChannelId = ?" + membershipExcludePosts + " ORDER BY Posts.CreateAt DESC LIMIT ? OFFSET ?"
		if !includeDeleted {
			fetchQuery = "SELECT " + postColumnsPosts + " FROM Posts WHERE Posts.ChannelId = ? AND Posts.DeleteAt = 0" + membershipExcludePosts + " ORDER BY Posts.CreateAt DESC LIMIT ? OFFSET ?"
		}
	}
	err := s.GetReplica().Select(&posts, fetchQuery, channelId, limit, offset)
	if err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}
	return posts, nil
}

func (s *SqlPostStore) getParentsPosts(channelId string, offset int, limit int, skipFetchThreads bool, includeDeleted bool, excludeMembershipSystemPosts bool) ([]*model.Post, error) {
	posts := []*model.Post{}
	replyCountQuery := ""
	onStatement := "q1.RootId = q2.Id"
	if skipFetchThreads {
		replyCountQuery = ` ,(SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN q2.RootId = '' THEN q2.Id ELSE q2.RootId END)) as ReplyCount`
		if !includeDeleted {
			replyCountQuery = ` ,(SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN q2.RootId = '' THEN q2.Id ELSE q2.RootId END) AND Posts.DeleteAt = 0) as ReplyCount`
		}
	} else {
		onStatement += " OR q1.RootId = q2.RootId"
	}

	deleteAtQueryCondition := "AND q2.DeleteAt = 0"
	deleteAtSubQueryCondition := "AND Posts.DeleteAt = 0"
	if includeDeleted {
		deleteAtQueryCondition, deleteAtSubQueryCondition = "", ""
	}

	postColumnsQ2 := strings.Join(postSliceColumnsWithName("q2"), ", ")
	membershipExcludeQ2 := membershipSystemPostsExcludeSQLClause("q2.", excludeMembershipSystemPosts)

	err := s.GetReplica().Select(&posts,
		`SELECT `+postColumnsQ2+replyCountQuery+`
        FROM
            Posts q2
                INNER JOIN
            (SELECT DISTINCT
                q3.RootId
            FROM
                (SELECT
                    Posts.RootId
                FROM
                    Posts
                WHERE
                    Posts.ChannelId = ? `+deleteAtSubQueryCondition+`
                ORDER BY Posts.CreateAt DESC
                LIMIT ? OFFSET ?) q3
            WHERE q3.RootId != '') q1
            ON `+onStatement+`
        WHERE
            q2.ChannelId = ? `+deleteAtQueryCondition+membershipExcludeQ2+`
        ORDER BY q2.CreateAt`, channelId, limit, offset, channelId)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", channelId)
	}
	return posts, nil
}

// GetNthRecentPostTime returns the CreateAt time of the nth most recent post.
func (s *SqlPostStore) GetNthRecentPostTime(n int64) (int64, error) {
	if n <= 0 {
		return 0, errors.New("n can't be less than 1")
	}

	query := s.getQueryBuilder().
		Select("CreateAt").
		From("Posts p").
		// Consider users posts only for cloud limit
		Where(sq.And{
			sq.Eq{"p.Type": ""},
			sq.Expr("p.UserId NOT IN (SELECT UserId FROM Bots)"),
		}).
		OrderBy("p.CreateAt DESC").
		Limit(1).
		Offset(uint64(n - 1))

	var createAt int64
	if err := s.GetMaster().GetBuilder(&createAt, query); err != nil {
		if err == sql.ErrNoRows {
			return 0, store.NewErrNotFound("Post", "none")
		}
		return 0, errors.Wrapf(err, "failed to get the Nth Post=%d", n)
	}

	return createAt, nil
}

func (s *SqlPostStore) buildCreateDateFilterClause(params *model.SearchParams, builder sq.SelectBuilder) sq.SelectBuilder {
	// handle after: before: on: filters
	if params.OnDate != "" {
		onDateStart, onDateEnd := params.GetOnDateMillis()
		// between `on date` start of day and end of day
		builder = builder.Where("CreateAt BETWEEN ? AND ?", onDateStart, onDateEnd)
		return builder
	}

	if params.ExcludedDate != "" {
		excludedDateStart, excludedDateEnd := params.GetExcludedDateMillis()
		builder = builder.Where("CreateAt NOT BETWEEN ? AND ?", excludedDateStart, excludedDateEnd)
	}

	if params.AfterDate != "" {
		afterDate := params.GetAfterDateMillis()
		// greater than `after date`
		builder = builder.Where("CreateAt >= ?", afterDate)
	}

	if params.BeforeDate != "" {
		beforeDate := params.GetBeforeDateMillis()
		// less than `before date`
		builder = builder.Where("CreateAt <= ?", beforeDate)
	}

	if params.ExcludedAfterDate != "" {
		afterDate := params.GetExcludedAfterDateMillis()
		builder = builder.Where("CreateAt < ?", afterDate)
	}

	if params.ExcludedBeforeDate != "" {
		beforeDate := params.GetExcludedBeforeDateMillis()
		builder = builder.Where("CreateAt > ?", beforeDate)
	}

	return builder
}

func (s *SqlPostStore) buildSearchTeamFilterClause(teamId string, builder sq.SelectBuilder) sq.SelectBuilder {
	if teamId == "" {
		return builder
	}

	return builder.Where(sq.Or{
		sq.Eq{"Channels.TeamId": teamId},
		sq.Eq{"Channels.TeamId": ""},
	})
}

func (s *SqlPostStore) buildSearchChannelFilterClause(channels []string, exclusion bool, byName bool, builder sq.SelectBuilder) sq.SelectBuilder {
	if len(channels) == 0 {
		return builder
	}

	if byName {
		if exclusion {
			return builder.Where(sq.NotEq{"Channels.Name": channels})
		}
		return builder.Where(sq.Eq{"Channels.Name": channels})
	}

	if exclusion {
		return builder.Where(sq.NotEq{"Channels.Id": channels})
	}
	return builder.Where(sq.Eq{"Channels.Id": channels})
}

func (s *SqlPostStore) buildSearchUserFilterClause(users []string, exclusion bool, byUsername bool, builder sq.SelectBuilder) sq.SelectBuilder {
	if len(users) == 0 {
		return builder
	}

	if byUsername {
		if exclusion {
			return builder.Where(sq.NotEq{"Username": users})
		}
		return builder.Where(sq.Eq{"Username": users})
	}

	if exclusion {
		return builder.Where(sq.NotEq{"Id": users})
	}
	return builder.Where(sq.Eq{"Id": users})
}

func (s *SqlPostStore) buildSearchPostFilterClause(teamID string, fromUsers []string, excludedUsers []string, userByUsername bool, builder sq.SelectBuilder) (sq.SelectBuilder, error) {
	if len(fromUsers) == 0 && len(excludedUsers) == 0 {
		return builder, nil
	}

	// Sub-query builder.
	sb := s.getSubQueryBuilder().Select("Id")
	if teamID == "" {
		// Cross-team search: don't filter by team membership
		sb = sb.From("Users")
	} else {
		// Team-scoped search: filter by team membership
		sb = sb.From("Users, TeamMembers").Where(
			sq.And{
				sq.Eq{"TeamMembers.TeamId": teamID},
				sq.Expr("Users.Id = TeamMembers.UserId"),
			})
	}
	sb = s.buildSearchUserFilterClause(fromUsers, false, userByUsername, sb)
	sb = s.buildSearchUserFilterClause(excludedUsers, true, userByUsername, sb)
	subQuery, subQueryArgs, err := sb.ToSql()
	if err != nil {
		return sq.SelectBuilder{}, err
	}

	/*
	 * Squirrel does not support a sub-query in the WHERE condition.
	 * https://github.com/Masterminds/squirrel/issues/299
	 */
	return builder.Where("UserId IN ("+subQuery+")", subQueryArgs...), nil
}

func (s *SqlPostStore) Search(teamId string, userId string, params *model.SearchParams) (*model.PostList, error) {
	return s.search(s.Logger(), teamId, userId, params, true, true)
}

// splitCJKSearchTerms splits search terms for LIKE usage.
// It extracts quoted phrases as single terms, splits remaining text by whitespace,
// and strips trailing wildcards (LIKE '%term%' is already bidirectional).
func splitCJKSearchTerms(input string) []string {
	var terms []string
	// Extract quoted phrases first
	quotes := quotedStringsRegex.FindAllStringIndex(input, -1)
	remaining := input
	offset := 0
	for _, loc := range quotes {
		// Add the quoted phrase content (without quotes)
		phrase := input[loc[0]+1 : loc[1]-1]
		if phrase != "" {
			terms = append(terms, strings.TrimRight(phrase, "*"))
		}
		// Remove this quoted section from remaining
		remaining = remaining[:loc[0]-offset] + " " + remaining[loc[1]-offset:]
		offset += (loc[1] - loc[0]) - 1
	}
	// Split remaining unquoted text by whitespace
	for word := range strings.FieldsSeq(remaining) {
		word = strings.TrimRight(word, "*")
		if word != "" {
			terms = append(terms, word)
		}
	}
	return terms
}

// buildCJKSearchClause builds LIKE WHERE clauses for CJK search terms.
func (s *SqlPostStore) buildCJKSearchClause(baseQuery sq.SelectBuilder, searchType, terms, excludedTerms string, orTerms bool) sq.SelectBuilder {
	escapeChar := "\\"

	if terms != "" {
		parsedTerms := splitCJKSearchTerms(terms)
		if orTerms {
			ors := sq.Or{}
			for _, term := range parsedTerms {
				sanitized := sanitizeSearchTerm(term, escapeChar)
				ors = append(ors, sq.Like{searchType: "%" + sanitized + "%"})
			}
			if len(ors) > 0 {
				baseQuery = baseQuery.Where(ors)
			}
		} else {
			for _, term := range parsedTerms {
				sanitized := sanitizeSearchTerm(term, escapeChar)
				baseQuery = baseQuery.Where(sq.Like{searchType: "%" + sanitized + "%"})
			}
		}
	}

	if excludedTerms != "" {
		parsedExcluded := splitCJKSearchTerms(excludedTerms)
		for _, term := range parsedExcluded {
			sanitized := sanitizeSearchTerm(term, escapeChar)
			baseQuery = baseQuery.Where(sq.NotLike{searchType: "%" + sanitized + "%"})
		}
	}

	return baseQuery
}

func (s *SqlPostStore) search(logger mlog.LoggerIFace, teamId string, userId string, params *model.SearchParams, channelsByName bool, userByUsername bool) (*model.PostList, error) {
	list := model.NewPostList()
	if params.Terms == "" && params.ExcludedTerms == "" &&
		len(params.InChannels) == 0 && len(params.ExcludedChannels) == 0 &&
		len(params.FromUsers) == 0 && len(params.ExcludedUsers) == 0 &&
		params.OnDate == "" && params.AfterDate == "" && params.BeforeDate == "" {
		return list, nil
	}

	baseQuery := s.getQueryBuilder().Select(
		postSliceColumnsWithName("q2")...,
	).Column(
		"(SELECT COUNT(*) FROM Posts WHERE Posts.RootId = (CASE WHEN q2.RootId = '' THEN q2.Id ELSE q2.RootId END) AND Posts.DeleteAt = 0) as ReplyCount",
	).From("Posts q2").
		Where("q2.DeleteAt = 0").
		Where(fmt.Sprintf("q2.Type NOT LIKE '%s%%'", model.PostSystemMessagePrefix)).
		OrderByClause("q2.CreateAt DESC").
		Limit(100)

	var err error
	baseQuery, err = s.buildSearchPostFilterClause(teamId, params.FromUsers, params.ExcludedUsers, userByUsername, baseQuery)
	if err != nil {
		return nil, errors.Wrap(err, "failed to build search post filter clause")
	}
	baseQuery = s.buildCreateDateFilterClause(params, baseQuery)

	termMap := map[string]bool{}
	terms := params.Terms
	excludedTerms := params.ExcludedTerms

	searchType := "Message"
	if params.IsHashtag {
		searchType = "Hashtags"
		for term := range strings.SplitSeq(terms, " ") {
			termMap[strings.ToUpper(term)] = true
		}
	}

	for _, c := range specialSearchChars {
		if !params.IsHashtag {
			terms = strings.Replace(terms, c, " ", -1)
		}
		excludedTerms = strings.Replace(excludedTerms, c, " ", -1)
	}

	if terms == "" && excludedTerms == "" {
		// we've already confirmed that we have a channel or user to search for
	} else if s.getFeatureFlags().CJKSearch && (model.ContainsCJK(terms) || model.ContainsCJK(excludedTerms)) {
		// CJK characters are not supported by PostgreSQL's to_tsvector/to_tsquery
		// with the default English text search config. Fall back to LIKE matching.
		//
		// Why not pg_bigm? pg_bigm provides excellent CJK full-text search,
		// but it requires installing a third-party C extension.
		// Some managed PostgreSQL services do not support pg_bigm, so we cannot rely on it
		// for all deployments. LIKE-based matching works with vanilla PostgreSQL.
		// It also adds complexity as we would only need that index for CJK deployments.
		baseQuery = s.buildCJKSearchClause(baseQuery, searchType, terms, excludedTerms, params.OrTerms)
	} else {
		// Preserve internal hyphens (e.g. "t-shirt") as compound-word searches,
		// while neutralizing malformed hyphen usage that would otherwise be
		// passed to to_tsquery.
		terms = neutralizeNonWordHyphens(terms)
		excludedTerms = neutralizeNonWordHyphens(excludedTerms)

		// Parse text for wildcards
		terms = wildCardRegex.ReplaceAllLiteralString(terms, ":* ")
		excludedTerms = wildCardRegex.ReplaceAllLiteralString(excludedTerms, ":* ")

		terms = expandNumericTerms(terms)
		excludedTerms = expandNumericTerms(excludedTerms)

		// Replace spaces with to_tsquery symbols
		replaceSpaces := func(input string, excludedInput bool) string {
			if input == "" {
				return input
			}

			// Remove extra spaces
			input = strings.Join(strings.Fields(input), " ")

			// Replace spaces within quoted strings with '<->'
			input = quotedStringsRegex.ReplaceAllStringFunc(input, func(match string) string {
				return strings.Replace(match, " ", "<->", -1)
			})

			// Replace spaces outside of quoted substrings with '&' or '|'
			replacer := "&"
			if excludedInput || params.OrTerms {
				replacer = "|"
			}
			input = strings.Replace(input, " ", replacer, -1)

			return input
		}

		tsQueryClause := replaceSpaces(terms, false)
		excludedClause := replaceSpaces(excludedTerms, true)
		if excludedClause != "" {
			tsQueryClause += " &!(" + excludedClause + ")"
		}

		textSearchCfg := s.pgDefaultTextSearchConfig
		searchClause := fmt.Sprintf("to_tsvector('%[1]s', %[2]s) @@  to_tsquery('%[1]s', ?)", textSearchCfg, searchType)
		baseQuery = baseQuery.Where(searchClause, tsQueryClause)
	}

	if params.ScopedChannels != nil {
		if !sessionScopeHasResources(params.ScopedChannels) {
			list.MakeNonNil()
			return list, nil
		}
		inQuery := sessionScopeChannelInQuery(s.getSubQueryBuilder(), teamId, params.ScopedChannels)
		inQuery = s.buildSearchChannelFilterClause(params.InChannels, false, channelsByName, inQuery)
		inQuery = s.buildSearchChannelFilterClause(params.ExcludedChannels, true, channelsByName, inQuery)

		inQueryClause, inQueryClauseArgs, err := inQuery.ToSql()
		if err != nil {
			return nil, err
		}

		baseQuery = baseQuery.Where(fmt.Sprintf("ChannelId IN (%s)", inQueryClause), inQueryClauseArgs...)
	} else {
		inQuery := s.getSubQueryBuilder().Select("Id").
			From("Channels, ChannelMembers").
			Where("Id = ChannelId")

		if !params.IncludeDeletedChannels {
			inQuery = inQuery.Where("Channels.DeleteAt = 0")
		}

		if !params.SearchWithoutUserId {
			inQuery = inQuery.Where("ChannelMembers.UserId = ?", userId)
		}

		inQuery = s.buildSearchTeamFilterClause(teamId, inQuery)
		inQuery = s.buildSearchChannelFilterClause(params.InChannels, false, channelsByName, inQuery)
		inQuery = s.buildSearchChannelFilterClause(params.ExcludedChannels, true, channelsByName, inQuery)

		inQueryClause, inQueryClauseArgs, err := inQuery.ToSql()
		if err != nil {
			return nil, err
		}

		baseQuery = baseQuery.Where(fmt.Sprintf("ChannelId IN (%s)", inQueryClause), inQueryClauseArgs...)
	}

	var posts []*model.Post

	if err := s.GetSearchReplicaX().SelectBuilder(&posts, baseQuery); err != nil {
		logger.Warn("Query error searching posts.", mlog.String("error", trimInput(err.Error())))
		// Don't return the error to the caller as it is of no use to the user. Instead return an empty set of search results.
	} else {
		for _, p := range posts {
			// exclude burn on read posts from search results
			if p.Type == model.PostTypeBurnOnRead {
				continue
			}
			if searchType == "Hashtags" {
				exactMatch := false
				for tag := range strings.SplitSeq(p.Hashtags, " ") {
					if termMap[strings.ToUpper(tag)] {
						exactMatch = true
						break
					}
				}
				if !exactMatch {
					continue
				}
			}
			list.AddPost(p)
			list.AddOrder(p.Id)
		}
	}
	list.MakeNonNil()
	return list, nil
}

// TODO: convert to squirrel HW
func (s *SqlPostStore) AnalyticsUserCountsWithPostsByDay(teamId string) (model.AnalyticsRows, error) {
	var args []any
	query :=
		`SELECT
			TO_CHAR(DATE(TO_TIMESTAMP(Posts.CreateAt / 1000)), 'YYYY-MM-DD') AS Name, COUNT(DISTINCT Posts.UserId) AS Value
		FROM Posts`

	if teamId != "" {
		query += " INNER JOIN Channels ON Posts.ChannelId = Channels.Id AND Channels.TeamId = ? AND"
		args = []any{teamId}
	} else {
		query += " WHERE"
	}

	query += ` Posts.CreateAt >= ? AND Posts.CreateAt <= ?
		GROUP BY DATE(TO_TIMESTAMP(Posts.CreateAt / 1000))
		ORDER BY Name DESC
		LIMIT 30`

	end := utils.MillisFromTime(utils.EndOfDay(utils.Yesterday()))
	start := utils.MillisFromTime(utils.StartOfDay(utils.Yesterday().AddDate(0, 0, -31)))
	args = append(args, start, end)

	rows := model.AnalyticsRows{}
	err := s.GetReplica().Select(
		&rows,
		query,
		args...)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with teamId=%s", teamId)
	}
	return rows, nil
}

func (s *SqlPostStore) countBotPostsByDay(teamID, startDay, endDay string) (model.AnalyticsRows, error) {
	var query sq.SelectBuilder
	if teamID != "" {
		query = s.getQueryBuilder().
			Select("TO_CHAR(day, 'YYYY-MM-DD') as Name, num as Value").
			From("bot_posts_by_team_day").
			Where(sq.Eq{"teamid": teamID})
	} else {
		query = s.getQueryBuilder().
			Select("TO_CHAR(day, 'YYYY-MM-DD') as Name, COALESCE(SUM(num), 0) as Value").
			From("bot_posts_by_team_day").
			GroupBy("Name")
	}

	query = query.
		Where(sq.GtOrEq{"day": startDay}).
		Where(sq.LtOrEq{"day": endDay}).
		OrderBy("Name DESC").
		Limit(30)

	rows := model.AnalyticsRows{}
	err := s.GetReplica().SelectBuilder(&rows, query)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find bot posts with teamId=%s", teamID)
	}

	return rows, nil
}

func (s *SqlPostStore) countPostsByDay(teamID, startDay, endDay string) (model.AnalyticsRows, error) {
	var query sq.SelectBuilder
	if teamID != "" {
		query = s.getQueryBuilder().
			Select("TO_CHAR(day, 'YYYY-MM-DD') as Name, num as Value").
			From("posts_by_team_day").
			Where(sq.Eq{"teamid": teamID})
	} else {
		query = s.getQueryBuilder().
			Select("TO_CHAR(day, 'YYYY-MM-DD') as Name, COALESCE(SUM(num), 0) as Value").
			From("posts_by_team_day").
			GroupBy("Name")
	}

	query = query.
		Where(sq.GtOrEq{"day": startDay}).
		Where(sq.LtOrEq{"day": endDay}).
		OrderBy("Name DESC").
		Limit(30)

	rows := model.AnalyticsRows{}
	err := s.GetReplica().SelectBuilder(&rows, query)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find posts with teamId=%s", teamID)
	}

	return rows, nil
}

// TODO: convert to squirrel HW
func (s *SqlPostStore) AnalyticsPostCountsByDay(options *model.AnalyticsPostCountsOptions) (model.AnalyticsRows, error) {
	endDay := utils.Yesterday().Format("2006-01-02")
	startDay := utils.Yesterday().AddDate(0, 0, -31).Format("2006-01-02")
	if options.YesterdayOnly {
		startDay = utils.Yesterday().AddDate(0, 0, -1).Format("2006-01-02")
	}
	// Use materialized views
	if options.BotsOnly {
		return s.countBotPostsByDay(options.TeamId, startDay, endDay)
	}
	return s.countPostsByDay(options.TeamId, startDay, endDay)
}

func (s *SqlPostStore) countByTeam(teamID string) (int64, error) {
	query := s.getQueryBuilder().
		Select("COALESCE(SUM(num), 0) AS total").
		From("posts_by_team_day")

	if teamID != "" {
		query = query.Where(sq.Eq{"teamid": teamID})
	}

	var v int64
	err := s.GetReplica().GetBuilder(&v, query)
	if err != nil {
		return 0, fmt.Errorf("failed to count Posts by team: %w, teamID: %s", err, teamID)
	}

	return v, nil
}

func (s *SqlPostStore) AnalyticsPostCountByTeam(teamID string) (int64, error) {
	return s.countByTeam(teamID)
}

func (s *SqlPostStore) AnalyticsPostCount(options *model.PostCountOptions) (int64, error) {
	query := s.getQueryBuilder().
		Select("COUNT(*) AS Value").
		From("Posts p")

	if options.TeamId != "" {
		query = query.
			Join("Channels c ON (c.Id = p.ChannelId)").
			Where(sq.Eq{"c.TeamId": options.TeamId})
	}

	if options.UsersPostsOnly {
		query = query.Where(sq.And{
			sq.Eq{"p.Type": ""},
			sq.Expr("p.UserId NOT IN (SELECT UserId FROM Bots)"),
		})
	}

	if options.MustHaveFile {
		query = query.Where(sq.Or{sq.NotEq{"p.FileIds": "[]"}, sq.NotEq{"p.Filenames": "[]"}})
	}

	if options.MustHaveHashtag {
		query = query.Where(sq.NotEq{"p.Hashtags": ""})
	}

	if options.ExcludeDeleted {
		query = query.Where(sq.Eq{"p.DeleteAt": 0})
	}

	if options.ExcludeSystemPosts {
		query = query.Where("p.Type NOT LIKE 'system_%'")
	}

	if options.SinceUpdateAt > 0 {
		query = query.Where(sq.Or{
			sq.Gt{"p.UpdateAt": options.SinceUpdateAt},
			sq.And{
				sq.Eq{"p.UpdateAt": options.SinceUpdateAt},
				sq.Gt{"p.Id": options.SincePostID},
			},
		})
	}

	if options.UntilUpdateAt > 0 {
		query = query.Where(sq.LtOrEq{"p.UpdateAt": options.UntilUpdateAt})
	}

	var v int64
	err := s.GetReplica().GetBuilder(&v, query)
	if err != nil {
		return 0, fmt.Errorf("failed to count Posts: %w", err)
	}

	return v, nil
}

// postsTableStatsQuery reads the planner statistics for Posts from the catalog, never the table
// itself. It must run against the primary: pg_stat_user_tables change counters are not maintained
// on standbys.
const postsTableStatsQuery = `
SELECT
    c.reltuples,
    c.relpages,
    pg_relation_size(c.oid) / current_setting('block_size')::bigint AS pages,
    COALESCE(s.n_mod_since_analyze, 0) AS n_mod_since_analyze
FROM pg_class AS c
LEFT JOIN pg_stat_user_tables AS s ON s.relid = c.oid
WHERE c.oid = to_regclass('posts')`

// maxPostsChangedSinceAnalyze and maxPostsChangedSinceAnalyzeBase bound the number of Posts rows
// that may have changed since the last ANALYZE before the statistics count as out of date.
// Autovacuum analyzes Posts after 50 rows plus 5% have changed, so allowing twice that only trips
// when an ANALYZE is held up, typically by a long autovacuum after a bulk delete.
const (
	maxPostsChangedSinceAnalyze     = 0.1
	maxPostsChangedSinceAnalyzeBase = 100
)

type postsTableStats struct {
	RelTuples        float64 `db:"reltuples"`
	RelPages         int64   `db:"relpages"`
	Pages            int64   `db:"pages"`
	ModsSinceAnalyze int64   `db:"n_mod_since_analyze"`
}

// estimate scales the row density of the last VACUUM or ANALYZE by the table's current size,
// as the planner does.
func (st postsTableStats) estimate() (int64, bool) {
	switch {
	case st.RelTuples < 0:
		// Never vacuumed or analyzed.
		return 0, false
	case st.RelTuples == 0 || st.RelPages == 0:
		// Analyzed while empty, as migrations do on a fresh install, or after every post was deleted.
		return 0, st.Pages == 0
	case float64(st.ModsSinceAnalyze) > maxPostsChangedSinceAnalyzeBase+maxPostsChangedSinceAnalyze*st.RelTuples:
		return 0, false
	}

	return int64(math.Round(st.RelTuples / float64(st.RelPages) * float64(st.Pages))), true
}

// postCountFallbackMaxPages is the largest Posts table, in pages, that AnalyticsPostCountEstimate
// counts exactly when the statistics give no estimate: 10 MB with the default 8 kB pages.
const postCountFallbackMaxPages = 1280

func (s *SqlPostStore) AnalyticsPostCountEstimate() (int64, bool, error) {
	var stats postsTableStats
	if err := s.GetMaster().Get(&stats, postsTableStatsQuery); err != nil {
		return 0, false, fmt.Errorf("failed to read Posts table statistics: %w", err)
	}

	if count, known := stats.estimate(); known {
		return count, true, nil
	}

	// A physically small table is cheap to count exactly, however many dead rows it holds. A row
	// limit would not bound the work: after a purge, the scan reads past every dead row first.
	// This covers a new install, whose Posts table was analyzed while empty and won't be analyzed
	// again until enough posts have changed.
	if stats.Pages > postCountFallbackMaxPages {
		return 0, false, nil
	}

	// Count on the primary, like the statistics: a lagging replica could report a large table as small.
	var count int64
	if err := s.GetMaster().Get(&count, "SELECT COUNT(*) FROM Posts"); err != nil {
		return 0, false, fmt.Errorf("failed to count Posts: %w", err)
	}
	return count, true, nil
}

func (s *SqlPostStore) AnalyticsPostCountUpTo(limit int) (int64, error) {
	var count int64
	// Postgres before 16 requires the subquery alias.
	if err := s.GetReplica().Get(&count, "SELECT COUNT(*) FROM (SELECT 1 FROM Posts LIMIT ?) AS p", limit); err != nil {
		return 0, fmt.Errorf("failed to count Posts: %w", err)
	}

	return count, nil
}

func (s *SqlPostStore) GetPostsCreatedAt(channelId string, time int64) ([]*model.Post, error) {
	postColumns := strings.Join(postSliceColumns(), ", ")
	query := "SELECT " + postColumns + " FROM Posts WHERE CreateAt = ? AND ChannelId = ?"

	posts := []*model.Post{}
	err := s.GetReplica().Select(&posts, query, time, channelId)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to find Posts with channelId=%s", channelId)
	}
	return posts, nil
}

func (s *SqlPostStore) GetPostsByIds(postIds []string) ([]*model.Post, error) {
	query := s.getQueryBuilder().
		Select(postSliceColumnsWithName("p")...).
		Column("(SELECT count(*) FROM Posts WHERE Posts.RootId = (CASE WHEN p.RootId = '' THEN p.Id ELSE p.RootId END) AND Posts.DeleteAt = 0) as ReplyCount").
		From("Posts p").
		Where(sq.Eq{"p.Id": postIds}).
		OrderBy("CreateAt DESC")

	posts := []*model.Post{}
	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}
	if len(posts) == 0 {
		return nil, store.NewErrNotFound("Post", fmt.Sprintf("postIds=%v", postIds))
	}
	return posts, nil
}

func (s *SqlPostStore) GetEditHistoryForPost(postId string) ([]*model.Post, error) {
	query := s.postsQuery.
		Where(sq.Eq{"Posts.OriginalId": postId}).
		OrderBy("Posts.EditAt DESC")

	posts := []*model.Post{}
	if err := s.GetReplica().SelectBuilder(&posts, query); err != nil {
		return nil, errors.Wrapf(err, "error getting posts edit history with postId=%s", postId)
	}

	if len(posts) == 0 {
		return nil, store.NewErrNotFound("failed to find post history", postId)
	}

	return posts, nil
}

func (s *SqlPostStore) GetPostsBatchForIndexing(startTime int64, startPostID string, limit int) ([]*model.PostForIndexing, error) {
	posts := []*model.PostForIndexing{}

	var err error
	// In order to use an index scan, we need to do
	//     (CreateAt, Id) > (?, ?)
	// The wrong choice for any of the two databases makes the query go from
	// milliseconds to dozens of seconds.
	// More information in: https://github.com/mattermost/mattermost/pull/26517
	// and https://community.mattermost.com/core/pl/ui5dz96shinetb8nq83myggbma

	postColumnsPosts := strings.Join(postSliceColumnsWithName("Posts"), ", ")
	query := `SELECT
				` + postColumnsPosts + `, Channels.TeamId, Channels.Type AS ChannelType
			FROM Posts
			LEFT JOIN
				Channels
			ON
				Posts.ChannelId = Channels.Id
			WHERE
				(Posts.CreateAt, Posts.Id) > (?, ?)
			ORDER BY
				Posts.CreateAt ASC, Posts.Id ASC
			LIMIT
				?`
	err = s.GetSearchReplicaX().Select(&posts, query, startTime, startPostID, limit)
	if err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}
	return posts, nil
}

// PermanentDeleteBatchForRetentionPolicies deletes a batch of records which are affected by
// the global or a granular retention policy.
// See `genericPermanentDeleteBatchForRetentionPolicies` for details.
func (s *SqlPostStore) PermanentDeleteBatchForRetentionPolicies(retentionPolicyBatchConfigs model.RetentionPolicyBatchConfigs, cursor model.RetentionPolicyCursor) (int64, model.RetentionPolicyCursor, error) {
	builder := s.getQueryBuilder().
		Select("Posts.Id").
		From("Posts")

	if retentionPolicyBatchConfigs.PreservePinnedPosts {
		builder = builder.Where(sq.Or{
			sq.Eq{"Posts.IsPinned": false},
			sq.And{
				sq.Eq{"Posts.IsPinned": true},
				sq.Gt{"Posts.DeleteAt": 0},
			},
		})
	}

	return genericPermanentDeleteBatchForRetentionPolicies(RetentionPolicyBatchDeletionInfo{
		BaseBuilder:         builder,
		Table:               "Posts",
		TimeColumn:          "CreateAt",
		PrimaryKeys:         []string{"Id"},
		ChannelIDTable:      "Posts",
		NowMillis:           retentionPolicyBatchConfigs.Now,
		GlobalPolicyEndTime: retentionPolicyBatchConfigs.GlobalPolicyEndTime,
		Limit:               retentionPolicyBatchConfigs.Limit,
		StoreDeletedIds:     true,
	}, s.SqlStore, cursor)
}

func (s *SqlPostStore) PermanentDeleteBatch(endTime int64, limit int64) (int64, error) {
	query := "DELETE from Posts WHERE Id = any (array (SELECT Id FROM Posts WHERE CreateAt < ? LIMIT ?))"

	sqlResult, err := s.GetMaster().Exec(query, endTime, limit)
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete Posts")
	}

	rowsAffected, err := sqlResult.RowsAffected()
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete Posts")
	}
	return rowsAffected, nil
}

func (s *SqlPostStore) GetOldest() (*model.Post, error) {
	var post model.Post
	postColumns := strings.Join(postSliceColumns(), ", ")
	query := "SELECT " + postColumns + " FROM Posts ORDER BY CreateAt LIMIT 1"
	err := s.GetReplica().Get(&post, query)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Post", "none")
		}

		return nil, errors.Wrap(err, "failed to get oldest Post")
	}

	return &post, nil
}

func (s *SqlPostStore) determineMaxPostSize() int {
	var maxPostSizeBytes int32

	// The Post.Message column in Postgres has historically been VARCHAR(4000), but
	// may be manually enlarged to support longer posts.
	if err := s.GetReplica().Get(&maxPostSizeBytes, `
		SELECT
			COALESCE(character_maximum_length, 0)
		FROM
			information_schema.columns
		WHERE
			table_name = 'posts'
		AND	column_name = 'message'
	`); err != nil {
		mlog.Warn("Unable to determine the maximum supported post size", mlog.Err(err))
	}

	// Assume a worst-case representation of four bytes per rune.
	maxPostSize := max(int(maxPostSizeBytes)/4, model.PostMessageMaxRunesV2)

	mlog.Info("Post.Message has size restrictions", mlog.Int("max_characters", maxPostSize), mlog.Int("max_bytes", maxPostSizeBytes))

	return maxPostSize
}

// GetMaxPostSize returns the maximum number of runes that may be stored in a post.
func (s *SqlPostStore) GetMaxPostSize() int {
	s.maxPostSizeOnce.Do(func() {
		s.maxPostSizeCached = s.determineMaxPostSize()
	})
	return s.maxPostSizeCached
}

func (s *SqlPostStore) GetPostAuthorIDsForTeam(teamName string, includeArchivedChannels bool) ([]string, error) {
	userIDs := []string{}
	channelFilter := "AND Channels.DeleteAt = 0"
	if includeArchivedChannels {
		channelFilter = ""
	}
	err := s.GetReplica().Select(&userIDs,
		`SELECT DISTINCT Posts.UserId
		FROM Posts
		INNER JOIN Channels ON Posts.ChannelId = Channels.Id
		INNER JOIN Teams ON Channels.TeamId = Teams.Id
		WHERE Teams.Name = ?
		  AND Posts.DeleteAt = 0
		  `+channelFilter+`
		  AND Teams.DeleteAt = 0`,
		teamName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get post author IDs for team")
	}
	return userIDs, nil
}

func (s *SqlPostStore) GetPostAuthorIDsForChannel(teamName string, channelName string, includeArchivedChannels bool) ([]string, error) {
	userIDs := []string{}
	channelFilter := "AND Channels.DeleteAt = 0"
	if includeArchivedChannels {
		channelFilter = ""
	}
	err := s.GetReplica().Select(&userIDs,
		`SELECT DISTINCT Posts.UserId
		FROM Posts
		INNER JOIN Channels ON Posts.ChannelId = Channels.Id
		INNER JOIN Teams ON Channels.TeamId = Teams.Id
		WHERE Teams.Name = ?
		  AND Channels.Name = ?
		  AND Posts.DeleteAt = 0
		  `+channelFilter+`
		  AND Teams.DeleteAt = 0`,
		teamName, channelName)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get post author IDs for channel")
	}
	return userIDs, nil
}

func (s *SqlPostStore) GetParentsForExportAfter(limit int, afterId string, includeArchivedChannel bool, teamNameFilter string, channelNameFilter string) ([]*model.PostForExport, error) {
	// Only scoped exports need the Channels/Teams join in the ID-selection query.
	// Archived-channel filtering is deliberately left to the data query below (and
	// its retry loop) so that an unscoped full export keeps the cheap Posts-only
	// index scan it has always used.
	needsScopeJoin := teamNameFilter != "" || channelNameFilter != ""

	excludeDeletedCond := sq.And{sq.Eq{"Teams.DeleteAt": 0}}
	if !includeArchivedChannel {
		excludeDeletedCond = append(excludeDeletedCond, sq.Eq{"Channels.DeleteAt": 0})
	}
	if teamNameFilter != "" {
		excludeDeletedCond = append(excludeDeletedCond, sq.Eq{"Teams.Name": teamNameFilter})
	}
	if channelNameFilter != "" {
		excludeDeletedCond = append(excludeDeletedCond, sq.Eq{"Channels.Name": channelNameFilter})
	}

	aggFn := "COALESCE(json_agg(u1.username) FILTER (WHERE u1.username IS NOT NULL), '[]')"

	for {
		rootIds := []string{}

		if needsScopeJoin {
			idQuery := s.getQueryBuilder().
				Select("Posts.Id").
				From("Posts").
				InnerJoin("Channels ON Posts.ChannelId = Channels.Id").
				InnerJoin("Teams ON Channels.TeamId = Teams.Id").
				Where(sq.And{
					sq.Gt{"Posts.Id": afterId},
					sq.Eq{"Posts.RootId": ""},
					sq.Eq{"Posts.DeleteAt": 0},
				}).
				Where(excludeDeletedCond).
				OrderBy("Posts.Id").
				Limit(uint64(limit))

			if err := s.GetReplica().SelectBuilder(&rootIds, idQuery); err != nil {
				return nil, errors.Wrap(err, "failed to find Posts")
			}
		} else {
			if err := s.GetReplica().Select(&rootIds,
				`SELECT
					Id
				FROM
					Posts
				WHERE
					Posts.Id > ?
					AND Posts.RootId = ''
					AND Posts.DeleteAt = 0
				ORDER BY Posts.Id
				LIMIT ?`,
				afterId, limit); err != nil {
				return nil, errors.Wrap(err, "failed to find Posts")
			}
		}

		postsForExport := []*model.PostForExport{}
		if len(rootIds) == 0 {
			return postsForExport, nil
		}

		result := []*model.PostForExport{}

		query := s.getQueryBuilder().
			Select(fmt.Sprintf("%s, Users.Username as Username, Teams.Name as TeamName, Channels.Name as ChannelName, %s as FlaggedBy", strings.Join(postSliceColumnsWithName("p1"), ", "), aggFn)).
			FromSelect(sq.Select(postSliceColumnsWithName("Posts")...).From("Posts").Where(sq.Eq{"Posts.Id": rootIds}), "p1").
			LeftJoin("Preferences ON p1.Id = Preferences.Name").
			LeftJoin("Users u1 ON Preferences.UserId = u1.Id").
			InnerJoin("Channels ON p1.ChannelId = Channels.Id").
			InnerJoin("Teams ON Channels.TeamId = Teams.Id").
			InnerJoin("Users ON p1.UserId = Users.Id").
			Where(excludeDeletedCond).
			GroupBy(fmt.Sprintf("%s, Users.Username, Teams.Name, Channels.Name", strings.Join(postSliceColumnsWithName("p1"), ", "))).
			OrderBy("p1.Id")

		if err := s.GetSearchReplicaX().SelectBuilder(&result, query); err != nil {
			return nil, errors.Wrap(err, "failed to find Posts")
		}

		if len(result) == 0 {
			// All of the posts were in channels or teams that were deleted.
			// Update the afterId and try again.
			afterId = rootIds[len(rootIds)-1]
			continue
		}

		return result, nil
	}
}

func (s *SqlPostStore) GetRepliesForExport(rootId string) ([]*model.ReplyForExport, error) {
	aggFn := "COALESCE(json_agg(u1.username) FILTER (WHERE u1.username IS NOT NULL), '[]')"
	result := []*model.ReplyForExport{}

	query := s.postsQuery.
		Column("u2.Username as Username").
		Column(fmt.Sprintf("%s as FlaggedBy", aggFn)).
		LeftJoin("Preferences ON Posts.Id = Preferences.Name").
		LeftJoin("Users u1 ON Preferences.UserId = u1.Id").
		InnerJoin("Users u2 ON Posts.UserId = u2.Id").
		Where(sq.And{sq.Eq{"Posts.RootId": rootId}, sq.Eq{"Posts.DeleteAt": 0}}).
		GroupBy("Posts.Id, u2.Username").
		OrderBy("Posts.Id")

	if err := s.GetSearchReplicaX().SelectBuilder(&result, query); err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}

	return result, nil
}

func (s *SqlPostStore) GetDirectPostParentsForExportAfter(limit int, afterId string, includeArchivedChannels bool) ([]*model.DirectPostForExport, error) {
	aggFn := "COALESCE(json_agg(u1.username) FILTER (WHERE u1.username IS NOT NULL), '[]')"
	result := []*model.DirectPostForExport{}

	query := s.getQueryBuilder().
		Select(postSliceColumnsWithName("p")...).
		Column("u2.Username as User").
		Column(fmt.Sprintf("%s as FlaggedBy", aggFn)).
		From("Posts p").
		LeftJoin("Preferences ON p.Id = Preferences.Name").
		LeftJoin("Users u1 ON Preferences.UserId = u1.Id").
		Join("Channels ON p.ChannelId = Channels.Id").
		Join("Users u2 ON p.UserId = u2.Id").
		Where(sq.And{
			sq.Gt{"p.Id": afterId},
			sq.Eq{"p.RootId": ""},
			sq.Eq{"p.DeleteAt": 0},
			sq.Eq{"Channels.Type": []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup}},
		}).
		GroupBy("p.Id, u2.Username").
		OrderBy("p.Id").
		Limit(uint64(limit))

	if !includeArchivedChannels {
		query = query.Where(
			sq.Eq{"Channels.DeleteAt": 0},
		)
	}

	if err := s.GetReplica().SelectBuilder(&result, query); err != nil {
		return nil, errors.Wrap(err, "failed to find Posts")
	}
	var channelIds []string
	for _, p := range result {
		channelIds = append(channelIds, p.ChannelId)
	}
	query = s.getQueryBuilder().
		Select("u.Username as Username, ChannelId, UserId, cm.Roles as Roles, LastViewedAt, MsgCount, MentionCount, MentionCountRoot, cm.NotifyProps as NotifyProps, LastUpdateAt, SchemeUser, SchemeAdmin, (SchemeGuest IS NOT NULL AND SchemeGuest) as SchemeGuest").
		From("ChannelMembers cm").
		Join("Users u ON ( u.Id = cm.UserId )").
		Where(sq.Eq{
			"cm.ChannelId": channelIds,
		})

	channelMembers := []*model.ChannelMemberForExport{}
	if err := s.GetReplica().SelectBuilder(&channelMembers, query); err != nil {
		return nil, errors.Wrap(err, "failed to find ChannelMembers")
	}

	// Build a map of channels and their posts
	postsChannelMap := make(map[string][]*model.DirectPostForExport)
	for _, post := range result {
		post.ChannelMembers = &[]string{}
		postsChannelMap[post.ChannelId] = append(postsChannelMap[post.ChannelId], post)
	}

	// Build a map of channels and their members
	channelMembersMap := make(map[string][]string)
	for _, member := range channelMembers {
		channelMembersMap[member.ChannelId] = append(channelMembersMap[member.ChannelId], member.Username)
	}

	// Populate each post ChannelMembers extracting it from the channelMembersMap
	for channelId := range channelMembersMap {
		for _, post := range postsChannelMap[channelId] {
			*post.ChannelMembers = channelMembersMap[channelId]
		}
	}

	return result, nil
}

//nolint:unparam
func (s *SqlPostStore) SearchPostsForUser(rctx request.CTX, paramsList []*model.SearchParams, userId, teamId string, page, perPage int) (*model.PostSearchResults, error) {
	// Since we don't support paging for DB search, we just return nothing for later pages
	if page > 0 {
		return model.MakePostSearchResults(model.NewPostList(), nil), nil
	}

	if err := model.IsSearchParamsListValid(paramsList); err != nil {
		return nil, err
	}

	var wg sync.WaitGroup

	pchan := make(chan store.StoreResult[*model.PostList], len(paramsList))

	for _, params := range paramsList {
		params.Terms = trimMentionPrefixes(params.Terms)
		params.ExcludedTerms = trimMentionPrefixes(params.ExcludedTerms)

		// remove any unquoted term that contains only non-alphanumeric chars
		// ex: abcd "**" && abc     >>     abcd "**" abc
		params.Terms = removeNonAlphaNumericUnquotedTerms(params.Terms, " ")

		wg.Add(1)

		go func(params *model.SearchParams) {
			defer wg.Done()
			postList, err := s.search(rctx.Logger(), teamId, userId, params, false, false)
			pchan <- store.StoreResult[*model.PostList]{Data: postList, NErr: err}
		}(params)
	}

	wg.Wait()
	close(pchan)

	posts := model.NewPostList()

	for result := range pchan {
		if result.NErr != nil {
			return nil, result.NErr
		}
		posts.Extend(result.Data)
	}

	posts.SortByCreateAt()

	return model.MakePostSearchResults(posts, nil), nil
}

func (s *SqlPostStore) GetOldestEntityCreationTime() (int64, error) {
	query := s.getQueryBuilder().Select("MIN(min_createat) min_createat").
		Suffix(`FROM (
					(SELECT MIN(createat) min_createat FROM Posts)
					UNION
					(SELECT MIN(createat) min_createat FROM Users)
					UNION
					(SELECT MIN(createat) min_createat FROM Channels)
				) entities`)

	var oldest int64
	if err := s.GetReplica().GetBuilder(&oldest, query); err != nil {
		return -1, errors.Wrap(err, "unable to scan oldest entity creation time")
	}
	return oldest, nil
}

// Deletes a thread and a thread membership if the postId is a root post
func (s *SqlPostStore) permanentDeleteThreads(transaction *sqlxTxWrapper, postIds []string) error {
	query := s.getQueryBuilder().
		Delete("Threads").
		Where(
			sq.Eq{"PostId": postIds},
		)
	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete Threads")
	}

	query = s.getQueryBuilder().
		Delete("ThreadMemberships").
		Where(
			sq.Eq{"PostId": postIds},
		)
	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete ThreadMemberships")
	}
	return nil
}

func (s *SqlPostStore) permanentDeleteReactions(transaction *sqlxTxWrapper, postIds []string) error {
	query := s.getQueryBuilder().
		Delete("Reactions").
		Where(
			sq.Eq{"PostId": postIds},
		)
	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete Reactions")
	}

	return nil
}

func (s *SqlPostStore) permanentDeleteReadReceipts(transaction *sqlxTxWrapper, postIds []string) error {
	query := s.getQueryBuilder().
		Delete("ReadReceipts").
		Where(
			sq.Eq{"PostId": postIds},
		)
	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete ReadReceipts")
	}
	return nil
}

func (s *SqlPostStore) permanentDeleteTemporaryPosts(transaction *sqlxTxWrapper, postIds []string) error {
	query := s.getQueryBuilder().
		Delete("TemporaryPosts").
		Where(
			sq.Eq{"PostId": postIds},
		)
	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to delete Threads")
	}
	return nil
}

// deleteThread marks a thread as deleted at the given time.
func (s *SqlPostStore) deleteThread(transaction *sqlxTxWrapper, postId string, deleteAtTime int64) error {
	query := s.getQueryBuilder().
		Update("Threads").
		Set("ThreadDeleteAt", deleteAtTime).
		Where(sq.Eq{"PostId": postId})

	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrapf(err, "failed to mark thread for root post %s as deleted", postId)
	}

	return s.deleteThreadFiles(transaction, postId, deleteAtTime)
}

func (s *SqlPostStore) deleteThreadFiles(transaction *sqlxTxWrapper, postID string, deleteAtTime int64) error {
	query := s.getQueryBuilder().Update("FileInfo").
		Set("DeleteAt", deleteAtTime).
		From("Posts").
		Where(sq.And{
			sq.Expr("FileInfo.PostId = Posts.Id"),
			sq.Eq{"Posts.RootId": postID},
		})

	_, err := transaction.ExecBuilder(query)
	if err != nil {
		return errors.Wrapf(err, "failed to mark files of thread post %s as deleted", postID)
	}

	return nil
}

// threadReplyStatsQuery selects a thread's LastReplyAt and ReplyCount in that order.
// Selecting COUNT alongside MAX keeps Postgres from rewriting MAX as a backward scan of
// idx_posts_create_at, which walks the whole index when no live reply remains.
func threadReplyStatsQuery(rootId string) sq.SelectBuilder {
	return sq.Select("COALESCE(MAX(CreateAt), 0) AS LastReplyAt", "COUNT(*) AS ReplyCount").
		From("Posts").
		Where(sq.Eq{
			"RootId":   rootId,
			"DeleteAt": 0,
		})
}

// updateThreadAfterReplyDeletion decrements the thread reply count and adjusts the participants
// list as necessary.
func (s *SqlPostStore) updateThreadAfterReplyDeletion(transaction *sqlxTxWrapper, rootId string, userId string) error {
	if rootId != "" {
		query := s.getQueryBuilder().
			Select("COUNT(Posts.Id)").
			From("Posts").
			Where(sq.And{
				sq.Eq{"Posts.RootId": rootId},
				sq.Eq{"Posts.UserId": userId},
				sq.Eq{"Posts.DeleteAt": 0},
			})

		var count int64
		if err := transaction.GetBuilder(&count, query); err != nil {
			return errors.Wrap(err, "failed to count user's posts in thread")
		}

		// Updating replyCount, and reducing participants if this was the last post in the thread for the user
		updateQuery := s.getQueryBuilder().Update("Threads")

		if count == 0 {
			updateQuery = updateQuery.Set("Participants", sq.Expr("Participants - ?", userId))
		}

		updateQuery = updateQuery.
			Set("(LastReplyAt, ReplyCount)", threadReplyStatsQuery(rootId)).
			Where(sq.And{
				sq.Eq{"PostId": rootId},
				sq.Gt{"ReplyCount": 0},
			})

		if _, err := transaction.ExecBuilder(updateQuery); err != nil {
			return errors.Wrap(err, "failed to update Threads")
		}
	}
	return nil
}

func (s *SqlPostStore) savePostsPriority(transaction *sqlxTxWrapper, posts []*model.Post) error {
	for _, post := range posts {
		if post.GetPriority() != nil {
			postPriority := &model.PostPriority{
				PostId:                  post.Id,
				ChannelId:               post.ChannelId,
				Priority:                post.Metadata.Priority.Priority,
				RequestedAck:            post.Metadata.Priority.RequestedAck,
				PersistentNotifications: post.Metadata.Priority.PersistentNotifications,
			}
			if _, err := transaction.NamedExec(`INSERT INTO PostsPriority (PostId, ChannelId, Priority, RequestedAck, PersistentNotifications) VALUES (:PostId, :ChannelId, :Priority, :RequestedAck, :PersistentNotifications)`, postPriority); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *SqlPostStore) savePostsPersistentNotifications(transaction *sqlxTxWrapper, posts []*model.Post) error {
	for _, post := range posts {
		if priority := post.GetPriority(); priority != nil && priority.PersistentNotifications != nil && *priority.PersistentNotifications {
			if _, err := transaction.NamedExec(`INSERT INTO PersistentNotifications (PostId, CreateAt, LastSentAt, DeleteAt, SentCount) VALUES (:PostId, :CreateAt, :LastSentAt, :DeleteAt, :SentCount)`, &model.PostPersistentNotifications{
				PostId:   post.Id,
				CreateAt: post.CreateAt,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *SqlPostStore) updateThreadsFromPosts(transaction *sqlxTxWrapper, posts []*model.Post) error {
	postsByRoot := map[string][]*model.Post{}
	for _, post := range posts {
		// skip if post is not a part of a thread
		if post.RootId == "" {
			continue
		}
		postsByRoot[post.RootId] = append(postsByRoot[post.RootId], post)
	}
	if len(postsByRoot) == 0 {
		return nil
	}

	// Deduplicated root IDs from map keys.
	rootIds := make([]string, 0, len(postsByRoot))
	for rootId := range postsByRoot {
		rootIds = append(rootIds, rootId)
	}

	// Query existing threads in chunks to stay under the parameter limit.
	// Each root ID uses 1 parameter in the WHERE IN clause.
	threadsByRoots := []*model.Thread{}
	idChunks := chunkSlice(rootIds, 1, s.SqlStore.getMaxInsertParams())
	for _, idChunk := range idChunks {
		query := s.getQueryBuilder().
			Select(
				"Threads.PostId",
				"Threads.ChannelId",
				"Threads.ReplyCount",
				"Threads.LastReplyAt",
				"Threads.Participants",
				"COALESCE(Threads.ThreadDeleteAt, 0) AS DeleteAt",
			).
			From("Threads").
			Where(sq.Eq{"Threads.PostId": idChunk})

		var batch []*model.Thread
		if err := transaction.SelectBuilder(&batch, query); err != nil {
			return err
		}
		threadsByRoots = append(threadsByRoots, batch...)
	}

	threadByRoot := map[string]*model.Thread{}
	for _, thread := range threadsByRoots {
		threadByRoot[thread.PostId] = thread
	}

	teamIdByChannelId := map[string]string{}

	for rootId, posts := range postsByRoot {
		if thread, found := threadByRoot[rootId]; !found {
			data := []struct {
				UserId    string
				RepliedAt int64
			}{}

			// calculate participants
			if err := transaction.Select(&data, "SELECT Posts.UserId, MAX(Posts.CreateAt) as RepliedAt FROM Posts WHERE Posts.RootId=? AND Posts.DeleteAt=0 GROUP BY Posts.UserId ORDER BY RepliedAt ASC", rootId); err != nil {
				return err
			}

			var participants model.StringArray
			for _, item := range data {
				participants = append(participants, item.UserId)
			}

			var replyStats struct {
				LastReplyAt int64
				ReplyCount  int64
			}
			err := transaction.GetBuilder(&replyStats, threadReplyStatsQuery(rootId))
			if err != nil {
				return err
			}

			channelId := posts[0].ChannelId
			teamId, ok := teamIdByChannelId[channelId]
			if !ok {
				// get teamId for channel
				err = transaction.Get(&teamId, "SELECT COALESCE(Channels.TeamId, '') FROM Channels WHERE Channels.Id=?", channelId)
				if err != nil {
					return err
				}

				// store teamId for channel for efficiency
				teamIdByChannelId[channelId] = teamId
			}
			// no metadata entry, create one
			if _, err := transaction.NamedExec(`INSERT INTO Threads
				(PostId, ChannelId, ReplyCount, LastReplyAt, Participants, ThreadTeamId)
				VALUES
				(:PostId, :ChannelId, :ReplyCount, :LastReplyAt, :Participants, :TeamId)`, &model.Thread{
				PostId:       rootId,
				ChannelId:    channelId,
				ReplyCount:   replyStats.ReplyCount,
				LastReplyAt:  replyStats.LastReplyAt,
				Participants: participants,
				TeamId:       teamId,
			}); err != nil {
				return err
			}
		} else {
			// metadata exists, update it
			for _, post := range posts {
				thread.ReplyCount += 1
				if thread.Participants.Contains(post.UserId) {
					thread.Participants = thread.Participants.Remove(post.UserId)
				}
				thread.Participants = append(thread.Participants, post.UserId)
				if post.CreateAt > thread.LastReplyAt {
					thread.LastReplyAt = post.CreateAt
				}
			}
			if _, err := transaction.NamedExec(`UPDATE Threads
				SET ChannelId = :ChannelId,
					ReplyCount = :ReplyCount,
					LastReplyAt = :LastReplyAt,
					Participants = :Participants
				WHERE PostId=:PostId`, thread); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *SqlPostStore) SetPostReminder(reminder *model.PostReminder) error {
	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(transaction, &err)

	sql := `SELECT EXISTS (SELECT 1 FROM Posts	WHERE Id=?)`
	var exist bool
	err = transaction.Get(&exist, sql, reminder.PostId)
	if err != nil {
		return errors.Wrap(err, "failed to check for post")
	}
	if !exist {
		return store.NewErrNotFound("Post", reminder.PostId)
	}

	query := s.getQueryBuilder().
		Insert("PostReminders").
		Columns("PostId", "UserId", "TargetTime").
		Values(reminder.PostId, reminder.UserId, reminder.TargetTime).
		SuffixExpr(sq.Expr("ON CONFLICT (postid, userid) DO UPDATE SET TargetTime = ?", reminder.TargetTime))

	if _, err := transaction.ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to insert post reminder")
	}
	if err := transaction.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}
	return nil
}

func (s *SqlPostStore) GetPostReminders(now int64) ([]*model.PostReminder, error) {
	reminders := []*model.PostReminder{}
	err := s.GetMaster().Select(&reminders, `DELETE FROM PostReminders WHERE TargetTime <= $1 RETURNING PostId, UserId`, now)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get and delete post reminders")
	}
	return reminders, nil
}

func (s *SqlPostStore) GetPostRemindersForPost(postId string) ([]*model.PostReminder, error) {
	reminders := []*model.PostReminder{}
	err := s.GetMaster().Select(&reminders, `SELECT PostId, UserId, TargetTime FROM PostReminders WHERE PostId = $1`, postId)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("PostUd", postId)
		}

		return nil, errors.Wrap(err, "failed to get post reminders")
	}

	return reminders, nil
}

func (s *SqlPostStore) DeleteAllPostRemindersForPost(postId string) error {
	_, err := s.GetMaster().Exec(`DELETE from PostReminders WHERE PostId = ?`, postId)
	if err != nil {
		return errors.Wrapf(err, "failed to delete post reminders for postId %s", postId)
	}
	return nil
}

func (s *SqlPostStore) PermanentDeletePostRemindersByUser(userId string) error {
	_, err := s.GetMaster().Exec(`DELETE from PostReminders WHERE UserId = ?`, userId)
	if err != nil {
		return errors.Wrapf(err, "failed to delete post reminders for userId %s", userId)
	}
	return nil
}

func (s *SqlPostStore) GetPostReminderMetadata(postID string) (*store.PostReminderMetadata, error) {
	meta := &store.PostReminderMetadata{}
	err := s.GetReplica().Get(meta, `SELECT c.id as ChannelID,
		COALESCE(t.name, '') as TeamName,
		u.locale as UserLocale, u.username as Username
	FROM Posts p
	JOIN Channels c ON p.ChannelId=c.Id
	LEFT JOIN Teams t ON c.TeamId=t.Id
	JOIN Users u ON p.UserId=u.Id
	AND p.Id=?
	AND p.DeleteAt=0`, postID)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Post", postID)
		}
		return nil, errors.Wrapf(err, "failed to get post reminder metadata: postId %s", postID)
	}

	return meta, nil
}

func (s *SqlPostStore) RefreshPostStats() error {
	// CONCURRENTLY is not used deliberately because as per Postgres docs,
	// not using CONCURRENTLY takes less resources and completes faster
	// at the expense of locking the mat view. Since viewing admin console
	// is not a very frequent activity, we accept the tradeoff to let the
	// refresh happen as fast as possible.

	postsCtx, postsCancel := s.analyticsContext(context.Background())
	defer postsCancel()

	if _, err := s.GetMaster().ExecContext(postsCtx, "REFRESH MATERIALIZED VIEW posts_by_team_day"); err != nil {
		return errors.Wrap(err, "error refreshing materialized view posts_by_team_day")
	}

	botPostsCtx, botPostsCancel := s.analyticsContext(context.Background())
	defer botPostsCancel()

	if _, err := s.GetMaster().ExecContext(botPostsCtx, "REFRESH MATERIALIZED VIEW bot_posts_by_team_day"); err != nil {
		return errors.Wrap(err, "error refreshing materialized view bot_posts_by_team_day")
	}

	return nil
}

// RestoreContentFlaggedPost restores a flagged post along with all its replies and associated files.
// When restoring replies, it does not restore posts that were intentionally deleted by a user, and
// it only restores posts deleted by the specified deletedBy user ID, which in case of Content Flagging is
// the Content Reviewer bot.
func (s *SqlPostStore) RestoreContentFlaggedPost(flaggedPost *model.Post, statusFieldId, contentFlaggingManagedFieldId string) error {
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(tx, &err)

	baseSubQuery := s.getSubQueryBuilder().
		Select("p.Id as PostId").
		From("Posts as p").
		InnerJoin("PropertyValues as pv_managed ON pv_managed.TargetId = p.Id AND pv_managed.FieldId = ? AND pv_managed.DeleteAt = 0 AND pv_managed.Value = 'true'", contentFlaggingManagedFieldId).
		LeftJoin("PropertyValues as pv_status ON pv_status.TargetId = p.Id AND pv_status.FieldId = ? AND pv_status.DeleteAt = 0", statusFieldId)

	err = s.restoreContentFlaggedRootPost(tx, baseSubQuery, flaggedPost.Id, contentFlaggingManagedFieldId)
	if err != nil {
		return err
	}

	if flaggedPost.RootId == "" {
		err = s.restoreContentFlaggedPostReplies(tx, baseSubQuery, flaggedPost.Id, contentFlaggingManagedFieldId)
		if err != nil {
			return err
		}
	} else {
		err = s.updateThreadsFromPosts(tx, []*model.Post{flaggedPost})
		if err != nil {
			return errors.Wrapf(err, "SqlPostStore.RestoreContentFlaggedPost: failed to update thread for flaggedPost %s", flaggedPost.Id)
		}
	}

	err = s.removeContentFlaggingManagedPropertyValues(tx, baseSubQuery, flaggedPost.Id, contentFlaggingManagedFieldId)
	if err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}

	return nil
}

func (s *SqlPostStore) restoreContentFlaggedRootPost(tx *sqlxTxWrapper, baseSubQuery sq.SelectBuilder, postId, contentFlaggingManagedFieldId string) error {
	postIdSubQuery := baseSubQuery.
		Where(sq.Eq{"p.Id": postId}).
		Where(sq.Or{
			sq.Eq{"pv_status.value": fmt.Sprintf("\"%s\"", model.ContentFlaggingStatusPending)},
			sq.Eq{"pv_status.value": fmt.Sprintf("\"%s\"", model.ContentFlaggingStatusAssigned)},
		})

	// Restoring the post
	queryBuilder := s.getQueryBuilder().
		Update("Posts").
		Set("DeleteAt", 0).
		Where(sq.Expr("Id IN (?)", postIdSubQuery.Where(sq.NotEq{"p.DeleteAt": 0})))

	if _, err := tx.ExecBuilder(queryBuilder); err != nil {
		return errors.Wrapf(err, "SqlPostStore.RestoreContentFlaggedPost: failed to restore post %s", postId)
	}

	return s.restoreFilesForSubQuery(tx, postIdSubQuery)
}

func (s *SqlPostStore) restoreContentFlaggedPostReplies(tx *sqlxTxWrapper, baseSubQuery sq.SelectBuilder, rootPostId, contentFlaggingManagedFieldId string) error {
	postIdSubQuery := baseSubQuery.
		Where(sq.Eq{"p.RootId": rootPostId}).
		Where(sq.NotEq{"p.DeleteAt": 0}).
		Where(sq.Or{
			sq.Expr("pv_status.id IS NULL"),
			sq.Eq{"pv_status.value": fmt.Sprintf("\"%s\"", model.ContentFlaggingStatusRetained)},
		})

	queryBuilder := s.getQueryBuilder().
		Update("Posts").
		Set("DeleteAt", 0).
		Where(sq.Expr("Id IN (?)", postIdSubQuery))

	result, err := tx.ExecBuilder(queryBuilder)
	if err != nil {
		return errors.Wrapf(err, "SqlPostStore.RestoreContentFlaggedPost: failed to restore flaggedPost replies %s", rootPostId)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return errors.Wrapf(err, "SqlPostStore.RestoreContentFlaggedPost: failed to get rows affected for restored flaggedPost replies %s", rootPostId)
	}

	if rowsAffected > 0 {
		if err := s.restoreFilesForSubQuery(tx, postIdSubQuery); err != nil {
			return err
		}
	}

	return nil
}

func (s *SqlPostStore) removeContentFlaggingManagedPropertyValues(tx *sqlxTxWrapper, baseSubQuery sq.SelectBuilder, rootId, contentFlaggingManagedFieldId string) error {
	postIdSubQuery := baseSubQuery.
		Where(sq.Or{
			sq.Eq{"p.Id": rootId},
			sq.Eq{"p.RootId": rootId},
		}).
		Where(sq.Or{
			sq.Eq{"p.Id": rootId},
			sq.Expr("pv_status.value IS NULL"),
		}).
		Where(sq.Eq{"p.DeleteAt": 0})

	queryBuilder := s.getQueryBuilder().
		Update("PropertyValues").
		Set("DeleteAt", model.GetMillis()).
		Where(sq.Eq{"FieldId": contentFlaggingManagedFieldId}).
		Where(sq.Expr("TargetId IN (?)", postIdSubQuery))

	_, err := tx.ExecBuilder(queryBuilder)
	return err
}

func (s *SqlPostStore) restoreFilesForSubQuery(tx *sqlxTxWrapper, postIdSubQuery sq.SelectBuilder) error {
	queryBuilder := s.getQueryBuilder().
		Update("FileInfo").
		Set("DeleteAt", 0).
		Where(sq.Expr("FileInfo.PostId IN (?)", postIdSubQuery))

	_, err := tx.ExecBuilder(queryBuilder)
	return err
}
