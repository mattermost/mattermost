// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"encoding/json"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlSignInEventStore struct {
	*SqlStore
}

func newSqlSignInEventStore(sqlStore *SqlStore) store.SignInEventStore {
	return &SqlSignInEventStore{SqlStore: sqlStore}
}

var signInEventColumns = []string{
	"Id", "CreateAt", "LastAt", "Count", "EventType", "Result", "Reason", "UserId", "SessionId", "ProviderId",
	"MfaMethod", "CredentialType", "IdTokenCheck", "ClientType", "UserAgent", "IpAddress", "PolicyId",
}

// signInEventRow is a row as read, with ReportOnly still in its stored form.
type signInEventRow struct {
	model.SignInEvent
	ReportOnlyJSON string
}

func (s *SqlSignInEventStore) Save(event *model.SignInEvent) (*model.SignInEvent, error) {
	event.PreSave()
	if err := event.IsValid(); err != nil {
		return nil, err
	}
	query := s.getQueryBuilder().
		Insert("SignInEvents").
		Columns(append(signInEventColumns, "ReportOnly")...).
		Values(event.Id, event.CreateAt, event.LastAt, event.Count, event.EventType, event.Result, event.Reason, event.UserId,
			event.SessionId, event.ProviderId, event.MfaMethod, event.CredentialType, event.IdTokenCheck, event.ClientType,
			event.UserAgent, event.IpAddress, event.PolicyId, nullIfEmpty(event.ReportOnlyJSON()))
	if _, err := s.GetMaster().ExecBuilder(query); err != nil {
		return nil, errors.Wrap(err, "failed to save SignInEvent")
	}
	return event, nil
}

func (s *SqlSignInEventStore) CountRepeat(userID, ipAddress, reason string, since, at int64) (bool, error) {
	newest := sq.Select("Id").
		From("SignInEvents").
		Where(sq.Eq{"UserId": userID, "IpAddress": ipAddress, "Reason": reason, "Result": model.SignInResultRefused}).
		Where(sq.GtOrEq{"LastAt": since, "CreateAt": since}).
		OrderBy("LastAt DESC").
		Limit(1)

	query := s.getQueryBuilder().
		Update("SignInEvents").
		Set("Count", sq.Expr("Count + 1")).
		Set("LastAt", sq.Expr("GREATEST(LastAt, ?)", at)).
		Where(sq.Expr("Id = (?)", newest))
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return false, errors.Wrap(err, "failed to count a repeated refusal")
	}
	rows, err := result.RowsAffected()
	return rows > 0, errors.Wrap(err, "failed to count a repeated refusal")
}

func (s *SqlSignInEventStore) Search(filter *model.SignInEventFilter) ([]*model.SignInEvent, error) {
	query := s.getQueryBuilder().
		Select(append(signInEventColumns, "COALESCE(ReportOnly::text, '') AS ReportOnlyJSON")...).
		From("SignInEvents")
	for column, value := range map[string]string{
		"UserId":       filter.UserId,
		"EventType":    filter.EventType,
		"Result":       filter.Result,
		"PolicyId":     filter.PolicyId,
		"ProviderId":   filter.ProviderId,
		"IdTokenCheck": filter.IdTokenCheck,
	} {
		if value != "" {
			query = query.Where(sq.Eq{column: value})
		}
	}
	if filter.Since > 0 {
		query = query.Where(sq.GtOrEq{"CreateAt": filter.Since})
	}
	if filter.Until > 0 {
		query = query.Where(sq.Lt{"CreateAt": filter.Until})
	}

	perPage := filter.PerPage
	if perPage <= 0 || perPage > model.SignInEventsPerPageMax {
		perPage = model.SignInEventsPerPageMax
	}
	page := max(filter.Page, 0)
	query = query.OrderBy("CreateAt DESC", "Id DESC").Limit(uint64(perPage)).Offset(uint64(page * perPage))

	var rows []signInEventRow
	if err := s.GetReplica().SelectBuilder(&rows, query); err != nil {
		return nil, errors.Wrap(err, "failed to search SignInEvents")
	}
	events := make([]*model.SignInEvent, 0, len(rows))
	for i := range rows {
		event := rows[i].SignInEvent
		if rows[i].ReportOnlyJSON != "" {
			if err := json.Unmarshal([]byte(rows[i].ReportOnlyJSON), &event.ReportOnly); err != nil {
				return nil, errors.Wrapf(err, "failed to decode the report-only results of SignInEvent %s", event.Id)
			}
		}
		events = append(events, &event)
	}
	return events, nil
}

func (s *SqlSignInEventStore) PermanentDeleteByUser(userID string) (int64, error) {
	query := s.getQueryBuilder().Delete("SignInEvents").Where(sq.Eq{"UserId": userID})
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete the SignInEvents of a user")
	}
	return result.RowsAffected()
}

func (s *SqlSignInEventStore) DeleteOlderThan(createAt int64, limit int) (int64, error) {
	oldest := sq.Select("Id").
		From("SignInEvents").
		Where(sq.Lt{"CreateAt": createAt}).
		Limit(uint64(limit))
	query := s.getQueryBuilder().Delete("SignInEvents").Where(sq.Expr("Id IN (?)", oldest))
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete old SignInEvents")
	}
	return result.RowsAffected()
}
