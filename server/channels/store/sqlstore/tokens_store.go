// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"fmt"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlTokenStore struct {
	*SqlStore

	tokenSelectQuery sq.SelectBuilder
}

func newSqlTokenStore(sqlStore *SqlStore) store.TokenStore {
	s := SqlTokenStore{
		SqlStore: sqlStore,
	}

	s.tokenSelectQuery = s.getQueryBuilder().
		Select("Token", "CreateAt", "Type", "Extra").
		From("Tokens")

	return &s
}

func (s SqlTokenStore) Save(token *model.Token) error {
	if err := token.IsValid(); err != nil {
		return err
	}
	query, args, err := s.getQueryBuilder().
		Insert("Tokens").
		Columns("Token", "CreateAt", "Type", "Extra").
		Values(token.Token, token.CreateAt, token.Type, token.Extra).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "token_tosql")
	}
	if _, err := s.GetMaster().Exec(query, args...); err != nil {
		return errors.Wrap(err, "failed to save Token")
	}
	return nil
}

func (s SqlTokenStore) Delete(token string) error {
	if _, err := s.GetMaster().Exec("DELETE FROM Tokens WHERE Token = ?", token); err != nil {
		return errors.Wrap(err, "failed to delete Token by value")
	}
	return nil
}

func (s SqlTokenStore) GetByToken(tokenString string) (*model.Token, error) {
	return s.getByToken(s.GetReplica(), tokenString)
}

func (s SqlTokenStore) getByToken(db *sqlxDBWrapper, tokenString string) (*model.Token, error) {
	var token model.Token

	query, args, err := s.tokenSelectQuery.
		Where(sq.Eq{"Token": tokenString}).
		ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "could not build sql query to get token store")
	}

	if err := db.Get(&token, query, args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Token", "Token=<redacted>")
		}
		return nil, errors.Wrap(err, "failed to get Token by value")
	}

	return &token, nil
}

// GetByTokenFromMaster reads the primary so a token saved by the previous
// request is visible even when replicas lag.
func (s SqlTokenStore) GetByTokenFromMaster(tokenString string) (*model.Token, error) {
	return s.getByToken(s.GetMaster(), tokenString)
}

func (s SqlTokenStore) ConsumeOnce(tokenType, tokenStr string) (*model.Token, error) {
	var token model.Token

	query := `DELETE FROM Tokens WHERE Type = ? AND Token = ? RETURNING *`

	if err := s.GetMaster().Get(&token, query, tokenType, tokenStr); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Token", "Token=<redacted>")
		}
		return nil, errors.Wrapf(err, "failed to consume token with type %s", tokenType)
	}

	return &token, nil
}

func (s SqlTokenStore) Cleanup(expiryTime int64) {
	// Every login page view can save a passkey ceremony token, and each is useless after
	// PasskeyCeremonyExpiryTime, so these types get that cutoff instead of expiryTime. The types
	// match the ones Token.IsExpired gives the ceremony expiry.
	if _, err := s.GetMaster().Exec(
		"DELETE FROM Tokens WHERE Type <> ? AND (CreateAt < ? OR (Type IN (?, ?, ?) AND CreateAt < ?))",
		model.TokenTypeCWSAccess,
		expiryTime,
		model.TokenTypePasskeyRegistration, model.TokenTypePasskeyLogin, model.TokenTypePasskeyVerification,
		model.GetMillis()-model.PasskeyCeremonyExpiryTime,
	); err != nil {
		mlog.Error("Unable to cleanup token store.", mlog.Err(err))
	}
}

func (s SqlTokenStore) GetAllTokensByType(tokenType string) ([]*model.Token, error) {
	tokens := []*model.Token{}
	query, args, err := s.tokenSelectQuery.
		Where(sq.Eq{"Type": tokenType}).
		ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "could not build sql query to get all tokens by type")
	}

	if err := s.GetReplica().Select(&tokens, query, args...); err != nil {
		return nil, errors.Wrapf(err, "failed to get all tokens of Type=%s", tokenType)
	}
	return tokens, nil
}

func (s SqlTokenStore) RemoveAllTokensByType(tokenType string) error {
	if _, err := s.GetMaster().Exec("DELETE FROM Tokens WHERE Type = ?", tokenType); err != nil {
		return errors.Wrapf(err, "failed to remove all Tokens with Type=%s", tokenType)
	}
	return nil
}

func (s SqlTokenStore) GetTokenByTypeAndEmail(tokenType string, email string) (*model.Token, error) {
	// Since we are storing the extra information as a plain string, (JSON)
	// we need to compare with the JSON string representation.
	var token model.Token
	query, args, err := s.tokenSelectQuery.
		Where(sq.Eq{"Type": tokenType, "Extra": model.MapToJSON(map[string]string{"email": email})}).
		ToSql()
	if err != nil {
		return nil, errors.Wrapf(err, "could not build sql query to get token by type and email")
	}
	if err := s.GetReplica().Get(&token, query, args...); err != nil {
		if err == sql.ErrNoRows {
			return nil, store.NewErrNotFound("Token", fmt.Sprintf("Type=%s, Email=%s", tokenType, email))
		}
		return nil, errors.Wrapf(err, "failed to get Token with Type=%s and Email=%s", tokenType, email)
	}
	return &token, nil
}
