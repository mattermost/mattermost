// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"
)

type SqlDesktopTokensStore struct {
	*SqlStore
	metrics einterfaces.MetricsInterface
}

func newSqlDesktopTokensStore(sqlStore *SqlStore, metrics einterfaces.MetricsInterface) store.DesktopTokensStore {
	return &SqlDesktopTokensStore{
		SqlStore: sqlStore,
		metrics:  metrics,
	}
}

func (s *SqlDesktopTokensStore) GetUserId(token string, minCreateAt int64) (*string, error) {
	query := s.getQueryBuilder().
		Select("UserId").
		From("DesktopTokens").
		Where(sq.And{
			sq.Eq{"Token": token},
			sq.GtOrEq{"CreateAt": minCreateAt},
		})

	dt := struct{ UserId string }{}
	err := s.GetReplica().GetBuilder(&dt, query)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("DesktopTokens", "Token=<redacted>")
		}
		return nil, errors.Wrap(err, "failed to get DesktopTokens by token")
	}

	return &dt.UserId, nil
}

func (s *SqlDesktopTokensStore) ConsumeToken(token string, minCreateAt int64) (*string, *model.SignInRecord, error) {
	var dt struct {
		UserId            string
		IdentityId        string
		ProviderId        string
		MfaMethod         string
		SignedInAt        int64
		CredentialType    string
		IdTokenCheck      string
		ProviderSessionId string
	}

	query := `DELETE FROM DesktopTokens WHERE Token = ? AND CreateAt >= ? RETURNING UserId,
		COALESCE(IdentityId, '') AS IdentityId, COALESCE(ProviderId, '') AS ProviderId,
		COALESCE(MfaMethod, '') AS MfaMethod, COALESCE(SignedInAt, 0) AS SignedInAt,
		COALESCE(CredentialType, '') AS CredentialType, COALESCE(IdTokenCheck, '') AS IdTokenCheck,
		COALESCE(ProviderSessionId, '') AS ProviderSessionId`

	err := s.GetMaster().Get(&dt, query, token, minCreateAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil, nil
		}
		return nil, nil, errors.Wrap(err, "failed to consume desktop token")
	}

	if dt.ProviderId == "" {
		return &dt.UserId, nil, nil
	}
	return &dt.UserId, &model.SignInRecord{
		IdentityId:        dt.IdentityId,
		ProviderId:        dt.ProviderId,
		CredentialType:    dt.CredentialType,
		MfaMethod:         dt.MfaMethod,
		IdTokenCheck:      dt.IdTokenCheck,
		ProviderSessionId: dt.ProviderSessionId,
		SignedInAt:        dt.SignedInAt,
	}, nil
}

func (s *SqlDesktopTokensStore) Insert(token string, createAt int64, userId string, signIn *model.SignInRecord) error {
	columns := []string{"Token", "CreateAt", "UserId"}
	values := []any{token, createAt, userId}
	if signIn != nil {
		columns = append(columns, "IdentityId", "ProviderId", "MfaMethod", "SignedInAt", "CredentialType", "IdTokenCheck", "ProviderSessionId")
		values = append(values,
			nullIfEmpty(signIn.IdentityId), nullIfEmpty(signIn.ProviderId), nullIfEmpty(signIn.MfaMethod), nullIfZero(signIn.SignedInAt),
			nullIfEmpty(signIn.CredentialType), nullIfEmpty(signIn.IdTokenCheck), nullIfEmpty(signIn.ProviderSessionId))
	}
	builder := s.getQueryBuilder().
		Insert("DesktopTokens").
		Columns(columns...).
		Values(values...)

	query, args, err := builder.ToSql()

	if err != nil {
		return errors.Wrap(err, "insert_desktoptokens_tosql")
	}

	if _, err = s.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrap(err, "failed to insert token row")
	}

	return nil
}

func (s *SqlDesktopTokensStore) Delete(token string) error {
	builder := s.getQueryBuilder().
		Delete("DesktopTokens").
		Where(sq.Eq{
			"Token": token,
		})

	query, args, err := builder.ToSql()

	if err != nil {
		return errors.Wrap(err, "delete_desktoptokens_tosql")
	}

	if _, err = s.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrap(err, "failed to delete token row")
	}
	return nil
}

func (s *SqlDesktopTokensStore) DeleteByUserId(userId string) error {
	builder := s.getQueryBuilder().
		Delete("DesktopTokens").
		Where(sq.Eq{
			"UserId": userId,
		})

	query, args, err := builder.ToSql()

	if err != nil {
		return errors.Wrap(err, "delete_by_userid_desktoptokens_tosql")
	}

	if _, err = s.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrap(err, "failed to delete token row")
	}
	return nil
}

func (s *SqlDesktopTokensStore) DeleteOlderThan(minCreateAt int64) error {
	builder := s.getQueryBuilder().
		Delete("DesktopTokens").
		Where(sq.Lt{
			"CreateAt": minCreateAt,
		})

	query, args, err := builder.ToSql()

	if err != nil {
		return errors.Wrap(err, "delete_old_desktoptokens_tosql")
	}

	if _, err = s.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrap(err, "failed to delete token row")
	}
	return nil
}
