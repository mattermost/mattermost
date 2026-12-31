// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"slices"
	"time"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlProductNoticesStore struct {
	*SqlStore

	selectQuery sq.SelectBuilder
}

func newSqlProductNoticesStore(sqlStore *SqlStore) store.ProductNoticesStore {
	s := &SqlProductNoticesStore{
		SqlStore: sqlStore,
	}

	s.selectQuery = s.getQueryBuilder().
		Select("UserId", "NoticeId", "Viewed", "Timestamp").
		From("ProductNoticeViewState")

	return s
}

func (s SqlProductNoticesStore) Clear(notices []string) error {
	sql, args, err := s.getQueryBuilder().Delete("ProductNoticeViewState").Where(sq.Eq{"NoticeId": notices}).ToSql()
	if err != nil {
		return errors.Wrap(err, "product_notice_view_state_tosql")
	}

	if _, err := s.GetMaster().Exec(sql, args...); err != nil {
		return errors.Wrap(err, "failed to delete records from ProductNoticeViewState")
	}
	return nil
}

func (s SqlProductNoticesStore) PermanentDeleteByUser(userId string) error {
	query := s.getQueryBuilder().
		Delete("ProductNoticeViewState").
		Where(sq.Eq{"UserId": userId})

	if _, err := s.GetMaster().ExecBuilder(query); err != nil {
		return errors.Wrapf(err, "failed to delete ProductNoticeViewState with userId=%s", userId)
	}
	return nil
}

func (s SqlProductNoticesStore) ClearOldNotices(currentNotices model.ProductNotices) error {
	var notices []string
	for _, currentNotice := range currentNotices {
		notices = append(notices, currentNotice.ID)
	}
	sql, args, err := s.getQueryBuilder().Delete("ProductNoticeViewState").Where(sq.NotEq{"NoticeId": notices}).ToSql()
	if err != nil {
		return errors.Wrap(err, "product_notice_view_state_tosql")
	}

	if _, err := s.GetMaster().Exec(sql, args...); err != nil {
		return errors.Wrapf(err, "failed to delete records from ProductNoticeViewState")
	}
	return nil
}

func (s SqlProductNoticesStore) View(userId string, notices []string) error {
	seen := make(map[string]struct{}, len(notices))
	uniqueNotices := make([]string, 0, len(notices))
	for _, noticeId := range notices {
		if _, ok := seen[noticeId]; ok {
			continue
		}
		seen[noticeId] = struct{}{}
		uniqueNotices = append(uniqueNotices, noticeId)
	}

	if len(uniqueNotices) == 0 {
		return nil
	}
	if len(uniqueNotices) > model.MaxProductNoticeViewIDs {
		return errors.Errorf("too many notice ids: %d, maximum is %d", len(uniqueNotices), model.MaxProductNoticeViewIDs)
	}

	// A fixed row order keeps concurrent upserts for the same user from deadlocking.
	slices.Sort(uniqueNotices)

	now := time.Now().UTC().Unix()
	// Duplicates were removed above because ON CONFLICT DO UPDATE cannot affect the same row twice in one statement.
	query := s.getQueryBuilder().
		Insert("ProductNoticeViewState").
		Columns("UserId", "NoticeId", "Viewed", "Timestamp").
		Suffix("ON CONFLICT (UserId, NoticeId) DO UPDATE SET Viewed = ProductNoticeViewState.Viewed + 1, Timestamp = excluded.Timestamp")
	for _, noticeId := range uniqueNotices {
		query = query.Values(userId, noticeId, 1, now)
	}

	if _, err := s.GetMaster().ExecBuilder(query); err != nil {
		return errors.Wrapf(err, "failed to upsert ProductNoticeViewState with userId=%s", userId)
	}

	return nil
}

func (s SqlProductNoticesStore) GetViews(userId string) ([]model.ProductNoticeViewState, error) {
	noticeStates := []model.ProductNoticeViewState{}
	query := s.selectQuery.Where(sq.Eq{"UserId": userId})

	if err := s.GetReplica().SelectBuilder(&noticeStates, query); err != nil {
		return nil, errors.Wrapf(err, "failed to get ProductNoticeViewState with userId=%s", userId)
	}
	return noticeStates, nil
}
