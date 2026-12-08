// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlPendingSignInStore struct {
	*SqlStore
}

func newSqlPendingSignInStore(sqlStore *SqlStore) store.PendingSignInStore {
	return &SqlPendingSignInStore{SqlStore: sqlStore}
}

const pendingSignInColumns = "Id, UserId, SignInRecord::text AS SignInRecord, Binding, Purpose, Resume::text AS Resume, CreateAt, ExpiresAt, Attempts"

type pendingSignInRow struct {
	Id           string
	UserId       string
	SignInRecord string
	Binding      string
	Purpose      string
	Resume       string
	CreateAt     int64
	ExpiresAt    int64
	Attempts     int
}

func (row *pendingSignInRow) toModel() (*model.PendingSignIn, error) {
	pending := &model.PendingSignIn{
		Id:        row.Id,
		UserId:    row.UserId,
		Binding:   row.Binding,
		Purpose:   row.Purpose,
		CreateAt:  row.CreateAt,
		ExpiresAt: row.ExpiresAt,
		Attempts:  row.Attempts,
	}
	if err := json.Unmarshal([]byte(row.SignInRecord), &pending.SignInRecord); err != nil {
		return nil, errors.Wrap(err, "failed to decode the sign-in record of a PendingSignIn")
	}
	if err := json.Unmarshal([]byte(row.Resume), &pending.Resume); err != nil {
		return nil, errors.Wrap(err, "failed to decode the resume of a PendingSignIn")
	}
	return pending, nil
}

func (s *SqlPendingSignInStore) Save(pending *model.PendingSignIn) error {
	if err := pending.IsValid(); err != nil {
		return err
	}
	record, err := json.Marshal(pending.SignInRecord)
	if err != nil {
		return errors.Wrap(err, "failed to encode the sign-in record of a PendingSignIn")
	}
	resume, err := json.Marshal(pending.Resume)
	if err != nil {
		return errors.Wrap(err, "failed to encode the resume of a PendingSignIn")
	}
	query := s.getQueryBuilder().
		Insert("PendingSignIns").
		Columns("Id", "UserId", "SignInRecord", "Binding", "Purpose", "Resume", "CreateAt", "ExpiresAt", "Attempts").
		Values(pending.Id, pending.UserId, string(record), pending.Binding, pending.Purpose, string(resume), pending.CreateAt, pending.ExpiresAt, pending.Attempts)
	if _, err := s.GetMaster().ExecBuilder(query); err != nil {
		return errors.Wrap(err, "failed to save PendingSignIn")
	}
	return nil
}

func (s *SqlPendingSignInStore) Get(id string, now int64) (*model.PendingSignIn, error) {
	var row pendingSignInRow
	query := "SELECT " + pendingSignInColumns + " FROM PendingSignIns WHERE Id = ? AND ExpiresAt > ?"
	if err := s.GetMaster().Get(&row, query, id, now); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("PendingSignIn", "")
		}
		return nil, errors.Wrap(err, "failed to get PendingSignIn")
	}
	return row.toModel()
}

func (s *SqlPendingSignInStore) Consume(id string, now int64) (*model.PendingSignIn, error) {
	var row pendingSignInRow
	query := "DELETE FROM PendingSignIns WHERE Id = ? AND ExpiresAt > ? RETURNING " + pendingSignInColumns
	if err := s.GetMaster().Get(&row, query, id, now); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("PendingSignIn", "")
		}
		return nil, errors.Wrap(err, "failed to consume PendingSignIn")
	}
	return row.toModel()
}

func (s *SqlPendingSignInStore) CountAttempt(id string, maxAttempts int) (bool, error) {
	var attempts int
	query := "UPDATE PendingSignIns SET Attempts = Attempts + 1 WHERE Id = ? RETURNING Attempts"
	if err := s.GetMaster().Get(&attempts, query, id); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, errors.Wrap(err, "failed to count an attempt at a PendingSignIn")
	}
	if attempts < maxAttempts {
		return true, nil
	}
	if _, err := s.GetMaster().ExecBuilder(s.getQueryBuilder().Delete("PendingSignIns").Where(sq.Eq{"Id": id})); err != nil {
		return false, errors.Wrap(err, "failed to remove a PendingSignIn with too many attempts")
	}
	return false, nil
}

func (s *SqlPendingSignInStore) DeleteExpired(now int64, limit int) (int64, error) {
	expired := sq.Select("Id").
		From("PendingSignIns").
		Where(sq.LtOrEq{"ExpiresAt": now}).
		Limit(uint64(limit))
	query := s.getQueryBuilder().Delete("PendingSignIns").Where(sq.Expr("Id IN (?)", expired))
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete expired PendingSignIns")
	}
	return result.RowsAffected()
}
