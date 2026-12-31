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

type SqlAuthProviderStore struct {
	*SqlStore
}

func newSqlAuthProviderStore(sqlStore *SqlStore) store.AuthProviderStore {
	return &SqlAuthProviderStore{SqlStore: sqlStore}
}

const authProviderColumns = "Id, Type, Name, Enabled, BuiltIn, EmailDomains::text AS EmailDomains, MfaMapping::text AS MfaMapping, " +
	"Settings::text AS Settings, ProtectedSecrets::text AS ProtectedSecrets, UsedBy, OnSignInPage, DisplayOrder, ButtonColor, " +
	"CreateAccounts, SessionPolicyId, CreateAt, UpdateAt"

// authProviderRow is a row as read, with its JSON columns as text.
type authProviderRow struct {
	Id               string
	Type             string
	Name             string
	Enabled          bool
	BuiltIn          bool
	EmailDomains     string
	MfaMapping       string
	Settings         string
	ProtectedSecrets string
	UsedBy           string
	OnSignInPage     bool
	DisplayOrder     int
	ButtonColor      string
	CreateAccounts   bool
	SessionPolicyId  string
	CreateAt         int64
	UpdateAt         int64
}

func (row *authProviderRow) toModel() (*model.AuthProvider, error) {
	provider := &model.AuthProvider{
		Id:              row.Id,
		Type:            row.Type,
		Name:            row.Name,
		Enabled:         row.Enabled,
		BuiltIn:         row.BuiltIn,
		Settings:        json.RawMessage(row.Settings),
		UsedBy:          row.UsedBy,
		OnSignInPage:    row.OnSignInPage,
		DisplayOrder:    row.DisplayOrder,
		ButtonColor:     row.ButtonColor,
		CreateAccounts:  row.CreateAccounts,
		SessionPolicyId: row.SessionPolicyId,
		CreateAt:        row.CreateAt,
		UpdateAt:        row.UpdateAt,
	}
	for _, field := range []struct {
		text string
		dest any
	}{
		{row.EmailDomains, &provider.EmailDomains},
		{row.MfaMapping, &provider.MfaMapping},
		{row.ProtectedSecrets, &provider.ProtectedSecrets},
	} {
		if err := json.Unmarshal([]byte(field.text), field.dest); err != nil {
			return nil, errors.Wrapf(err, "failed to read the auth provider id=%s", row.Id)
		}
	}
	provider.SetDefaults()
	return provider, nil
}

// authProviderValues returns the columns an update may change.
func authProviderValues(p *model.AuthProvider) (map[string]any, error) {
	values := map[string]any{
		"Name":            p.Name,
		"Enabled":         p.Enabled,
		"Settings":        string(p.Settings),
		"UsedBy":          p.UsedBy,
		"OnSignInPage":    p.OnSignInPage,
		"DisplayOrder":    p.DisplayOrder,
		"ButtonColor":     p.ButtonColor,
		"CreateAccounts":  p.CreateAccounts,
		"SessionPolicyId": p.SessionPolicyId,
		"UpdateAt":        p.UpdateAt,
	}
	for column, v := range map[string]any{
		"EmailDomains":     p.EmailDomains,
		"MfaMapping":       p.MfaMapping,
		"ProtectedSecrets": p.ProtectedSecrets,
	} {
		text, err := jsonText(v)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to encode %s of the auth provider id=%s", column, p.Id)
		}
		values[column] = text
	}
	return values, nil
}

func (s *SqlAuthProviderStore) Save(provider *model.AuthProvider) (*model.AuthProvider, error) {
	provider = provider.Clone()
	provider.SetDefaults()
	provider.CreateAt = model.GetMillis()
	provider.UpdateAt = provider.CreateAt
	if appErr := provider.IsValid(); appErr != nil {
		return nil, appErr
	}
	values, err := authProviderValues(provider)
	if err != nil {
		return nil, err
	}
	values["Id"] = provider.Id
	values["Type"] = provider.Type
	values["BuiltIn"] = provider.BuiltIn
	values["CreateAt"] = provider.CreateAt

	var row authProviderRow
	insert := s.getQueryBuilder().Insert("AuthProviders").SetMap(values).Suffix("RETURNING " + authProviderColumns)
	if err := s.GetMaster().GetBuilder(&row, insert); err != nil {
		if IsUniqueConstraintError(err, []string{"authproviders_pkey"}) {
			return nil, store.NewErrConflict("AuthProvider", err, "id="+provider.Id)
		}
		return nil, errors.Wrapf(err, "failed to save the auth provider id=%s", provider.Id)
	}
	return row.toModel()
}

func (s *SqlAuthProviderStore) Update(provider *model.AuthProvider, expectedUpdateAt int64) (*model.AuthProvider, error) {
	provider = provider.Clone()
	provider.SetDefaults()
	// Always later than the version it replaces, so that a second update from
	// that version conflicts even within the same millisecond.
	provider.UpdateAt = max(model.GetMillis(), expectedUpdateAt+1)
	if appErr := provider.IsValid(); appErr != nil {
		return nil, appErr
	}
	values, err := authProviderValues(provider)
	if err != nil {
		return nil, err
	}

	var row authProviderRow
	update := s.getQueryBuilder().Update("AuthProviders").SetMap(values).
		Where(sq.Eq{"Id": provider.Id, "Type": provider.Type, "UpdateAt": expectedUpdateAt}).
		Suffix("RETURNING " + authProviderColumns)
	err = s.GetMaster().GetBuilder(&row, update)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, s.updateRefusal(provider)
	}
	if err != nil {
		return nil, errors.Wrapf(err, "failed to update the auth provider id=%s", provider.Id)
	}
	return row.toModel()
}

// updateRefusal says why an update matched no row.
func (s *SqlAuthProviderStore) updateRefusal(provider *model.AuthProvider) error {
	stored, err := s.Get(provider.Id)
	if err != nil {
		return err
	}
	if stored.Type != provider.Type {
		return store.NewErrInvalidInput("AuthProvider", "Type", provider.Type)
	}
	return store.NewErrConflict("AuthProvider", errors.New("changed since it was read"), "id="+provider.Id)
}

func (s *SqlAuthProviderStore) Get(id string) (*model.AuthProvider, error) {
	var row authProviderRow
	query := s.getQueryBuilder().Select(authProviderColumns).From("AuthProviders").Where(sq.Eq{"Id": id})
	if err := s.GetMaster().GetBuilder(&row, query); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("AuthProvider", id)
		}
		return nil, errors.Wrapf(err, "failed to get the auth provider id=%s", id)
	}
	return row.toModel()
}

func (s *SqlAuthProviderStore) GetAll() ([]*model.AuthProvider, error) {
	var rows []authProviderRow
	query := s.getQueryBuilder().Select(authProviderColumns).From("AuthProviders").OrderBy("DisplayOrder", "Id")
	if err := s.GetMaster().SelectBuilder(&rows, query); err != nil {
		return nil, errors.Wrap(err, "failed to get the auth providers")
	}
	providers := make([]*model.AuthProvider, 0, len(rows))
	for i := range rows {
		provider, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		providers = append(providers, provider)
	}
	return providers, nil
}

func (s *SqlAuthProviderStore) Delete(id string) error {
	if model.IsBuiltInAuthProviderId(id) {
		return store.NewErrInvalidInput("AuthProvider", "Id", id)
	}
	result, err := s.GetMaster().ExecBuilder(s.getQueryBuilder().Delete("AuthProviders").Where(sq.Eq{"Id": id}))
	if err != nil {
		return errors.Wrapf(err, "failed to delete the auth provider id=%s", id)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return errors.Wrapf(err, "failed to delete the auth provider id=%s", id)
	}
	if deleted == 0 {
		return store.NewErrNotFound("AuthProvider", id)
	}
	return nil
}
