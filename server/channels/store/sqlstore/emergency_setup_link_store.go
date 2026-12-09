// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlEmergencySetupLinkStore struct {
	*SqlStore
}

func newSqlEmergencySetupLinkStore(sqlStore *SqlStore) store.EmergencySetupLinkStore {
	return &SqlEmergencySetupLinkStore{SqlStore: sqlStore}
}

const emergencySetupLinkColumns = "Id, UserId, IssuedBy, CreateAt, ExpiresAt, UsedAt, ConfirmDigest, ConfirmExpiresAt"

func (s *SqlEmergencySetupLinkStore) Save(link *model.EmergencySetupLink) (err error) {
	if appErr := link.IsValid(); appErr != nil {
		return appErr
	}
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "begin_transaction")
	}
	defer finalizeTransactionX(tx, &err)

	unredeemed := s.getQueryBuilder().Delete("EmergencySetupLinks").Where(sq.Eq{"UserId": link.UserId, "UsedAt": 0})
	if _, err = tx.ExecBuilder(unredeemed); err != nil {
		return errors.Wrap(err, "failed to remove unredeemed EmergencySetupLinks")
	}
	insert := s.getQueryBuilder().
		Insert("EmergencySetupLinks").
		Columns("Id", "UserId", "IssuedBy", "CreateAt", "ExpiresAt", "UsedAt", "ConfirmDigest", "ConfirmExpiresAt").
		Values(link.Id, link.UserId, link.IssuedBy, link.CreateAt, link.ExpiresAt, 0, "", 0)
	if _, err = tx.ExecBuilder(insert); err != nil {
		return errors.Wrap(err, "failed to save EmergencySetupLink")
	}
	if err = tx.Commit(); err != nil {
		return errors.Wrap(err, "commit_transaction")
	}
	return nil
}

func (s *SqlEmergencySetupLinkStore) Redeem(id string, now int64, confirmDigest string, confirmExpiresAt int64) (*model.EmergencySetupLink, error) {
	var link model.EmergencySetupLink
	query := "UPDATE EmergencySetupLinks SET UsedAt = ?, ConfirmDigest = ?, ConfirmExpiresAt = ? " +
		"WHERE Id = ? AND UsedAt = 0 AND ExpiresAt > ? RETURNING " + emergencySetupLinkColumns
	if err := s.GetMaster().Get(&link, query, now, confirmDigest, confirmExpiresAt, id, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("EmergencySetupLink", "")
		}
		return nil, errors.Wrap(err, "failed to redeem EmergencySetupLink")
	}
	return &link, nil
}

func (s *SqlEmergencySetupLinkStore) GetByConfirmDigest(confirmDigest string, now int64) (*model.EmergencySetupLink, error) {
	if confirmDigest == "" {
		return nil, store.NewErrNotFound("EmergencySetupLink", "")
	}
	var link model.EmergencySetupLink
	query := "SELECT " + emergencySetupLinkColumns + " FROM EmergencySetupLinks WHERE ConfirmDigest = ? AND ConfirmExpiresAt > ?"
	if err := s.GetMaster().Get(&link, query, confirmDigest, now); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("EmergencySetupLink", "")
		}
		return nil, errors.Wrap(err, "failed to get EmergencySetupLink")
	}
	return &link, nil
}

func (s *SqlEmergencySetupLinkStore) Complete(id, confirmDigest string) error {
	query := s.getQueryBuilder().
		Update("EmergencySetupLinks").
		Set("ConfirmDigest", "").
		Set("ConfirmExpiresAt", 0).
		Where(sq.Eq{"Id": id, "ConfirmDigest": confirmDigest}).
		Where(sq.NotEq{"ConfirmDigest": ""})
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return errors.Wrap(err, "failed to complete EmergencySetupLink")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "failed to complete EmergencySetupLink")
	}
	if rows != 1 {
		return store.NewErrNotFound("EmergencySetupLink", "")
	}
	return nil
}

func (s *SqlEmergencySetupLinkStore) DeleteExpired(now int64, limit int) (int64, error) {
	expired := sq.Select("Id").
		From("EmergencySetupLinks").
		Where(sq.LtOrEq{"ExpiresAt": now}).
		Where(sq.LtOrEq{"ConfirmExpiresAt": now}).
		Limit(uint64(limit))
	query := s.getQueryBuilder().Delete("EmergencySetupLinks").Where(sq.Expr("Id IN (?)", expired))
	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return 0, errors.Wrap(err, "failed to delete expired EmergencySetupLinks")
	}
	return result.RowsAffected()
}
