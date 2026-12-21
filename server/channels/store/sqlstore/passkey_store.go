// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"bytes"
	"database/sql"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

var passkeyColumns = []string{
	"id", "userid", "userhandle", "credentialid", "publickey", "aaguid", "transports",
	"signcount", "backupeligible", "backupstate", "name", "createat", "lastusedat",
}

type SqlPasskeyStore struct {
	*SqlStore
}

func newSqlPasskeyStore(sqlStore *SqlStore) store.PasskeyStore {
	return &SqlPasskeyStore{SqlStore: sqlStore}
}

func (s *SqlPasskeyStore) SaveIfUnderLimit(passkey *model.Passkey, limit int) (*model.Passkey, error) {
	passkey.PreSave()
	if appErr := passkey.IsValid(); appErr != nil {
		return nil, appErr
	}

	// Locking the owner's row serializes this user's saves so the limit and handle checks cannot race.
	// SERIALIZABLE would instead abort overlapping saves from different users with 40001.
	tx, err := s.GetMaster().Begin()
	if err != nil {
		return nil, errors.Wrap(err, "failed to begin transaction for passkey SaveIfUnderLimit")
	}
	defer finalizeTransactionX(tx, &err)

	lock := s.getQueryBuilder().Select("Id").From("Users").Where(sq.Eq{"Id": passkey.UserId}).Suffix("FOR UPDATE")
	if _, err = tx.ExecBuilder(lock); err != nil {
		return nil, errors.Wrapf(err, "failed to lock user for passkey SaveIfUnderLimit userId=%s", passkey.UserId)
	}

	var handles [][]byte
	handlesQuery := s.getQueryBuilder().Select("userhandle").From("passkeys").Where(sq.Eq{"userid": passkey.UserId}).OrderBy("createat ASC")
	if err = tx.SelectBuilder(&handles, handlesQuery); err != nil {
		return nil, errors.Wrapf(err, "failed to get passkey user handles for userId=%s", passkey.UserId)
	}
	if len(handles) >= limit {
		err = store.NewErrLimitExceeded("passkeys_per_user", len(handles), "userId="+passkey.UserId)
		return nil, err
	}
	// A first registration begun in two tabs draws two handles; only the first to finish keeps its own.
	if len(handles) > 0 && !bytes.Equal(handles[0], passkey.UserHandle) {
		err = store.NewErrInvalidInput("Passkey", "UserHandle", passkey.UserId)
		return nil, err
	}

	insert := s.getQueryBuilder().Insert("passkeys").SetMap(map[string]any{
		"id":             passkey.Id,
		"userid":         passkey.UserId,
		"userhandle":     passkey.UserHandle,
		"credentialid":   passkey.CredentialId,
		"publickey":      passkey.PublicKey,
		"aaguid":         passkey.AAGUID,
		"transports":     passkey.Transports,
		"signcount":      passkey.SignCount,
		"backupeligible": passkey.BackupEligible,
		"backupstate":    passkey.BackupState,
		"name":           passkey.Name,
		"createat":       passkey.CreateAt,
		"lastusedat":     passkey.LastUsedAt,
	})
	if _, err = tx.ExecBuilder(insert); err != nil {
		if IsUniqueConstraintError(err, []string{"passkeys_credentialid_key"}) {
			err = store.NewErrConflict("Passkey", err, "credentialId")
			return nil, err
		}
		return nil, errors.Wrap(err, "failed to save Passkey")
	}

	if err = tx.Commit(); err != nil {
		return nil, errors.Wrap(err, "failed to commit transaction for passkey SaveIfUnderLimit")
	}
	return passkey, nil
}

func (s *SqlPasskeyStore) GetForUser(userID string) ([]*model.Passkey, error) {
	query := s.getQueryBuilder().
		Select(passkeyColumns...).
		From("passkeys").
		Where(sq.Eq{"userid": userID}).
		OrderBy("createat ASC")

	// Read from master: registration counts and lists right after a write, and a lagging
	// replica would show a just-added or just-deleted passkey wrongly.
	passkeys := []*model.Passkey{}
	if err := s.GetMaster().SelectBuilder(&passkeys, query); err != nil {
		return nil, errors.Wrapf(err, "failed to get passkeys for userId=%s", userID)
	}
	return passkeys, nil
}

func (s *SqlPasskeyStore) GetByCredentialId(credentialID []byte) (*model.Passkey, error) {
	query := s.getQueryBuilder().
		Select(passkeyColumns...).
		From("passkeys").
		Where(sq.Eq{"credentialid": credentialID})

	// Read from master: a passkey registered or deleted a moment ago must be seen as such at sign-in.
	var passkey model.Passkey
	if err := s.GetMaster().GetBuilder(&passkey, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("Passkey", "credentialId")
		}
		return nil, errors.Wrap(err, "failed to get Passkey by credential id")
	}
	return &passkey, nil
}

func (s *SqlPasskeyStore) UpdateUsage(id string, prevSignCount, signCount, lastUsedAt int64) error {
	// The signcount condition is a compare-and-swap: of two sign-ins presenting the same counter, only one matches.
	query := s.getQueryBuilder().
		Update("passkeys").
		SetMap(map[string]any{"signcount": signCount, "lastusedat": lastUsedAt}).
		Where(sq.Eq{"id": id, "signcount": prevSignCount})

	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return errors.Wrapf(err, "failed to update usage of Passkey with id=%s", id)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "failed to retrieve affected rows for Passkey usage update")
	}
	if n == 0 {
		return store.NewErrNotFound("Passkey", id)
	}
	return nil
}

func (s *SqlPasskeyStore) UpdateName(userID, passkeyID, name string) error {
	query := s.getQueryBuilder().
		Update("passkeys").
		Set("name", name).
		Where(sq.Eq{"id": passkeyID, "userid": userID})

	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return errors.Wrapf(err, "failed to update name of Passkey with id=%s", passkeyID)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "failed to retrieve affected rows for Passkey name update")
	}
	if n == 0 {
		return store.NewErrNotFound("Passkey", passkeyID)
	}
	return nil
}

func (s *SqlPasskeyStore) Delete(userID, passkeyID string) error {
	query := s.getQueryBuilder().
		Delete("passkeys").
		Where(sq.Eq{"id": passkeyID, "userid": userID})

	result, err := s.GetMaster().ExecBuilder(query)
	if err != nil {
		return errors.Wrapf(err, "failed to delete Passkey with id=%s", passkeyID)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "failed to retrieve affected rows for Passkey delete")
	}
	if n == 0 {
		return store.NewErrNotFound("Passkey", passkeyID)
	}
	return nil
}

func (s *SqlPasskeyStore) PermanentDeleteByUser(userID string) error {
	query := s.getQueryBuilder().Delete("passkeys").Where(sq.Eq{"userid": userID})
	if _, err := s.GetMaster().ExecBuilder(query); err != nil {
		return errors.Wrapf(err, "failed to delete passkeys with userId=%s", userID)
	}
	return nil
}

// passkeyCoverageUsers selects the users who could add a passkey: active, not bots, not remote users.
func (s *SqlPasskeyStore) passkeyCoverageUsers(columns ...string) sq.SelectBuilder {
	return s.getQueryBuilder().
		Select(columns...).
		From("Users u").
		LeftJoin("Bots b ON b.UserId = u.Id").
		Where(sq.Eq{"b.UserId": nil, "u.DeleteAt": 0}).
		Where(sq.Or{sq.Eq{"u.RemoteId": ""}, sq.Eq{"u.RemoteId": nil}})
}

func (s *SqlPasskeyStore) GetCoverage() (*model.PasskeyCoverage, error) {
	query := s.passkeyCoverageUsers(
		"COUNT(*) AS users",
		"COUNT(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM passkeys p WHERE p.userid = u.Id)) AS userswithoutpasskey",
	)

	var coverage model.PasskeyCoverage
	if err := s.GetReplica().GetBuilder(&coverage, query); err != nil {
		return nil, errors.Wrap(err, "failed to count passkey coverage")
	}
	return &coverage, nil
}

func (s *SqlPasskeyStore) GetCoveragePage(afterUsername string, limit int) ([]*model.PasskeyCoverageRow, error) {
	// The lateral aggregate runs once per user on the passkeys user index, so the page walks the
	// username index and stops at limit instead of grouping every user first.
	query := s.passkeyCoverageUsers(
		"u.Username", "u.FirstName", "u.LastName", "u.Email", "u.AuthService",
		"pk.passkeycount", "pk.lastusedat",
	).
		JoinClause("CROSS JOIN LATERAL (SELECT COUNT(*) AS passkeycount, COALESCE(MAX(p.lastusedat), 0) AS lastusedat FROM passkeys p WHERE p.userid = u.Id) pk").
		Where(sq.Gt{"u.Username": afterUsername}).
		OrderBy("u.Username").
		Limit(uint64(limit))

	rows := []*model.PasskeyCoverageRow{}
	if err := s.GetReplica().SelectBuilder(&rows, query); err != nil {
		return nil, errors.Wrapf(err, "failed to get passkey coverage after username=%s", afterUsername)
	}
	return rows, nil
}
