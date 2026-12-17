// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type SqlWorkloadIdentityStore struct {
	*SqlStore
}

func newSqlWorkloadIdentityStore(sqlStore *SqlStore) store.WorkloadIdentityStore {
	return &SqlWorkloadIdentityStore{
		SqlStore: sqlStore,
	}
}

func wiNullableString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func wiNonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func wiSplitColumns(list string) []string {
	parts := strings.Split(list, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (s *SqlWorkloadIdentityStore) execRowsAffected(q sq.Sqlizer) (int64, error) {
	res, err := s.GetMaster().ExecBuilder(q)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- Issuers ---

type wiIssuerRow struct {
	ID              string `db:"id"`
	Name            string `db:"name"`
	Template        string `db:"template"`
	IssuerURL       string `db:"issuer_url"`
	KeySourceType   string `db:"key_source_type"`
	JWKSURL         string `db:"jwks_url"`
	UploadedJWKS    string `db:"uploaded_jwks"`
	AllowedAlgs     []byte `db:"allowed_algs"`
	DefaultAudience string `db:"default_audience"`
	Constraints     []byte `db:"constraints"`
	Enabled         bool   `db:"enabled"`
	LastTestedAt    int64  `db:"last_tested_at"`
	LastTestError   string `db:"last_test_error"`
	CreatedBy       string `db:"created_by"`
	CreatedAt       int64  `db:"created_at"`
	UpdatedAt       int64  `db:"updated_at"`
}

const wiIssuerColumns = "id, name, template, issuer_url, key_source_type, jwks_url, uploaded_jwks, allowed_algs, default_audience, constraints, enabled, last_tested_at, last_test_error, created_by, created_at, updated_at"

func (r *wiIssuerRow) toModel() (*model.WorkloadIssuer, error) {
	var algs []string
	if len(r.AllowedAlgs) > 0 {
		if err := json.Unmarshal(r.AllowedAlgs, &algs); err != nil {
			return nil, err
		}
	}
	var constraints []model.WorkloadClaimCondition
	if len(r.Constraints) > 0 {
		if err := json.Unmarshal(r.Constraints, &constraints); err != nil {
			return nil, err
		}
	}
	return &model.WorkloadIssuer{
		ID:              r.ID,
		Name:            r.Name,
		Template:        model.WorkloadIssuerTemplate(r.Template),
		IssuerURL:       r.IssuerURL,
		KeySourceType:   model.WorkloadKeySourceType(r.KeySourceType),
		JWKSURL:         r.JWKSURL,
		UploadedJWKS:    r.UploadedJWKS,
		AllowedAlgs:     algs,
		DefaultAudience: r.DefaultAudience,
		Constraints:     constraints,
		Enabled:         r.Enabled,
		LastTestedAt:    r.LastTestedAt,
		LastTestError:   r.LastTestError,
		CreatedBy:       r.CreatedBy,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

func (s *SqlWorkloadIdentityStore) CreateIssuer(_ request.CTX, issuer *model.WorkloadIssuer) error {
	algs, err := json.Marshal(wiNonNilSlice(issuer.AllowedAlgs))
	if err != nil {
		return err
	}
	constraints, err := json.Marshal(wiNonNilSlice(issuer.Constraints))
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_issuers").
		Columns(wiSplitColumns(wiIssuerColumns)...).
		Values(
			issuer.ID, issuer.Name, string(issuer.Template), issuer.IssuerURL,
			string(issuer.KeySourceType), issuer.JWKSURL, issuer.UploadedJWKS,
			string(algs), issuer.DefaultAudience, string(constraints), issuer.Enabled,
			issuer.LastTestedAt, issuer.LastTestError, issuer.CreatedBy,
			issuer.CreatedAt, issuer.UpdatedAt,
		)
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		if IsUniqueConstraintError(err, []string{"wi_issuers_issuer_url_key", "issuer_url"}) {
			return store.NewErrConflict("WorkloadIssuer", err, issuer.IssuerURL)
		}
		return errors.Wrap(err, "failed to create workload issuer")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) GetIssuer(_ request.CTX, id string) (*model.WorkloadIssuer, error) {
	return s.getIssuerWhere(sq.Eq{"id": id}, id)
}

func (s *SqlWorkloadIdentityStore) GetIssuerByURL(_ request.CTX, issuerURL string) (*model.WorkloadIssuer, error) {
	return s.getIssuerWhere(sq.Eq{"issuer_url": issuerURL}, issuerURL)
}

func (s *SqlWorkloadIdentityStore) getIssuerWhere(pred sq.Sqlizer, key string) (*model.WorkloadIssuer, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiIssuerColumns)...).From("wi_issuers").Where(pred)
	var row wiIssuerRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadIssuer", key)
		}
		return nil, errors.Wrap(err, "failed to get workload issuer")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) ListIssuers(_ request.CTX) ([]*model.WorkloadIssuer, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiIssuerColumns)...).From("wi_issuers").OrderBy("name ASC")
	var rows []wiIssuerRow
	if err := s.GetMaster().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload issuers")
	}
	out := make([]*model.WorkloadIssuer, 0, len(rows))
	for i := range rows {
		m, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) UpdateIssuer(_ request.CTX, issuer *model.WorkloadIssuer) error {
	algs, err := json.Marshal(wiNonNilSlice(issuer.AllowedAlgs))
	if err != nil {
		return err
	}
	constraints, err := json.Marshal(wiNonNilSlice(issuer.Constraints))
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Update("wi_issuers").
		Set("name", issuer.Name).
		Set("template", string(issuer.Template)).
		Set("issuer_url", issuer.IssuerURL).
		Set("key_source_type", string(issuer.KeySourceType)).
		Set("jwks_url", issuer.JWKSURL).
		Set("uploaded_jwks", issuer.UploadedJWKS).
		Set("allowed_algs", string(algs)).
		Set("default_audience", issuer.DefaultAudience).
		Set("constraints", string(constraints)).
		Set("enabled", issuer.Enabled).
		Set("last_tested_at", issuer.LastTestedAt).
		Set("last_test_error", issuer.LastTestError).
		Set("updated_at", issuer.UpdatedAt).
		Where(sq.Eq{"id": issuer.ID})
	n, err := s.execRowsAffected(q)
	if err != nil {
		if IsUniqueConstraintError(err, []string{"wi_issuers_issuer_url_key", "issuer_url"}) {
			return store.NewErrConflict("WorkloadIssuer", err, issuer.IssuerURL)
		}
		return errors.Wrap(err, "failed to update workload issuer")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIssuer", issuer.ID)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) DeleteIssuer(_ request.CTX, id string) error {
	n, err := s.execRowsAffected(s.getQueryBuilder().Delete("wi_issuers").Where(sq.Eq{"id": id}))
	if err != nil {
		return errors.Wrap(err, "failed to delete workload issuer")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIssuer", id)
	}
	return nil
}

// --- Identities & Owners ---

type wiIdentityRow struct {
	ID                  string         `db:"id"`
	Name                string         `db:"name"`
	Description         string         `db:"description"`
	Status              string         `db:"status"`
	StatusReason        string         `db:"status_reason"`
	DegradedSince       int64          `db:"degraded_since"`
	SuspendedByAdmin    bool           `db:"suspended_by_admin"`
	BotUserID           sql.NullString `db:"bot_user_id"`
	Labels              []byte         `db:"labels"`
	ExpiresAt           int64          `db:"expires_at"`
	TokensRevokedBefore int64          `db:"tokens_revoked_before"`
	CreatedBy           string         `db:"created_by"`
	CreatedAt           int64          `db:"created_at"`
	UpdatedAt           int64          `db:"updated_at"`
	LastAuthenticated   int64          `db:"last_authenticated"`
}

const wiIdentityColumns = "id, name, description, status, status_reason, degraded_since, suspended_by_admin, bot_user_id, labels, expires_at, tokens_revoked_before, created_by, created_at, updated_at, last_authenticated"

func (r *wiIdentityRow) toModel() (*model.WorkloadIdentity, error) {
	var labels []string
	if len(r.Labels) > 0 {
		if err := json.Unmarshal(r.Labels, &labels); err != nil {
			return nil, err
		}
	}
	return &model.WorkloadIdentity{
		ID:                  r.ID,
		Name:                r.Name,
		Description:         r.Description,
		Status:              model.WorkloadIdentityStatus(r.Status),
		StatusReason:        r.StatusReason,
		DegradedSince:       r.DegradedSince,
		SuspendedByAdmin:    r.SuspendedByAdmin,
		BotUserID:           r.BotUserID.String,
		Labels:              labels,
		ExpiresAt:           r.ExpiresAt,
		TokensRevokedBefore: r.TokensRevokedBefore,
		CreatedBy:           r.CreatedBy,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
		LastAuthenticated:   r.LastAuthenticated,
	}, nil
}

func (s *SqlWorkloadIdentityStore) CreateIdentity(_ request.CTX, id *model.WorkloadIdentity) error {
	labels, err := json.Marshal(wiNonNilSlice(id.Labels))
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_identities").
		Columns(wiSplitColumns(wiIdentityColumns)...).
		Values(
			id.ID, id.Name, id.Description, string(id.Status), id.StatusReason,
			id.DegradedSince, id.SuspendedByAdmin, wiNullableString(id.BotUserID),
			string(labels), id.ExpiresAt, id.TokensRevokedBefore, id.CreatedBy,
			id.CreatedAt, id.UpdatedAt, id.LastAuthenticated,
		)
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		if IsUniqueConstraintError(err, []string{"wi_identities_bot_user_id_key", "bot_user_id"}) {
			return store.NewErrConflict("WorkloadIdentity", err, id.BotUserID)
		}
		return errors.Wrap(err, "failed to create workload identity")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) GetIdentity(_ request.CTX, id string) (*model.WorkloadIdentity, error) {
	return s.getIdentityWhere(sq.Eq{"id": id}, id)
}

func (s *SqlWorkloadIdentityStore) GetIdentityByBotUserID(_ request.CTX, botUserID string) (*model.WorkloadIdentity, error) {
	return s.getIdentityWhere(sq.Eq{"bot_user_id": botUserID}, botUserID)
}

func (s *SqlWorkloadIdentityStore) getIdentityWhere(pred sq.Sqlizer, key string) (*model.WorkloadIdentity, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiIdentityColumns)...).From("wi_identities").Where(pred)
	var row wiIdentityRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadIdentity", key)
		}
		return nil, errors.Wrap(err, "failed to get workload identity")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) ListIdentities(_ request.CTX) ([]*model.WorkloadIdentity, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiIdentityColumns)...).From("wi_identities").OrderBy("name ASC")
	var rows []wiIdentityRow
	if err := s.GetMaster().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload identities")
	}
	out := make([]*model.WorkloadIdentity, 0, len(rows))
	for i := range rows {
		m, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) UpdateIdentity(_ request.CTX, id *model.WorkloadIdentity) error {
	labels, err := json.Marshal(wiNonNilSlice(id.Labels))
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Update("wi_identities").
		Set("name", id.Name).
		Set("description", id.Description).
		Set("status", string(id.Status)).
		Set("status_reason", id.StatusReason).
		Set("degraded_since", id.DegradedSince).
		Set("suspended_by_admin", id.SuspendedByAdmin).
		Set("bot_user_id", wiNullableString(id.BotUserID)).
		Set("labels", string(labels)).
		Set("expires_at", id.ExpiresAt).
		Set("tokens_revoked_before", id.TokensRevokedBefore).
		Set("updated_at", id.UpdatedAt).
		Set("last_authenticated", id.LastAuthenticated).
		Where(sq.Eq{"id": id.ID})
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload identity")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIdentity", id.ID)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) RecordIdentityAuthenticated(_ request.CTX, id string, authenticatedAt int64) error {
	q := s.getQueryBuilder().Update("wi_identities").
		Set("last_authenticated", authenticatedAt).
		Set("updated_at", authenticatedAt).
		Where(sq.Eq{"id": id})
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		return errors.Wrap(err, "failed to record workload identity authentication")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) UpdateIdentityStatus(_ request.CTX, id string, status model.WorkloadIdentityStatus, reason string, degradedSince, updatedAt int64) error {
	q := s.getQueryBuilder().Update("wi_identities").
		Set("status", string(status)).
		Set("status_reason", reason).
		Set("degraded_since", degradedSince).
		Set("updated_at", updatedAt).
		Where(sq.Eq{"id": id})
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload identity status")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIdentity", id)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) UpdateIdentityRevokedBefore(_ request.CTX, id string, revokedBefore, updatedAt int64) error {
	q := s.getQueryBuilder().Update("wi_identities").
		Set("tokens_revoked_before", revokedBefore).
		Set("updated_at", updatedAt).
		Where(sq.Eq{"id": id})
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload identity revocation cutoff")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIdentity", id)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) DeleteExpiredActivity(_ request.CTX, beforeMillis int64) (int64, error) {
	q := s.getQueryBuilder().Delete("wi_activity_events").Where(sq.Lt{"timestamp": beforeMillis})
	return s.execRowsAffected(q)
}

func (s *SqlWorkloadIdentityStore) DeleteIdentity(_ request.CTX, id string) error {
	n, err := s.execRowsAffected(s.getQueryBuilder().Delete("wi_identities").Where(sq.Eq{"id": id}))
	if err != nil {
		return errors.Wrap(err, "failed to delete workload identity")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadIdentity", id)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) AddOwner(_ request.CTX, owner *model.WorkloadOwner) error {
	q := s.getQueryBuilder().Insert("wi_owners").
		Columns("identity_id", "user_id", "added_by", "added_at").
		Values(owner.IdentityID, owner.UserID, owner.AddedBy, owner.AddedAt).
		Suffix("ON CONFLICT (identity_id, user_id) DO NOTHING")
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		return errors.Wrap(err, "failed to add workload identity owner")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) RemoveOwner(_ request.CTX, identityID, userID string) error {
	q := s.getQueryBuilder().Delete("wi_owners").Where(sq.Eq{"identity_id": identityID, "user_id": userID})
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		return errors.Wrap(err, "failed to remove workload identity owner")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) ListOwners(_ request.CTX, identityID string) ([]*model.WorkloadOwner, error) {
	q := s.getQueryBuilder().Select("identity_id", "user_id", "added_by", "added_at").
		From("wi_owners").Where(sq.Eq{"identity_id": identityID}).OrderBy("added_at ASC")
	out := []*model.WorkloadOwner{}
	if err := s.GetMaster().SelectBuilder(&out, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload identity owners")
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) ListIdentitiesByOwner(_ request.CTX, userID string) ([]string, error) {
	q := s.getQueryBuilder().Select("identity_id").From("wi_owners").Where(sq.Eq{"user_id": userID})
	ids := []string{}
	if err := s.GetMaster().SelectBuilder(&ids, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload identities by owner")
	}
	return ids, nil
}

// --- Auth Methods ---

type wiMethodRow struct {
	ID          string         `db:"id"`
	IdentityID  string         `db:"identity_id"`
	Type        string         `db:"type"`
	Name        string         `db:"name"`
	Enabled     bool           `db:"enabled"`
	ExpiresAt   int64          `db:"expires_at"`
	CreatedBy   string         `db:"created_by"`
	CreatedAt   int64          `db:"created_at"`
	UpdatedAt   int64          `db:"updated_at"`
	LastUsedAt  int64          `db:"last_used_at"`
	LastAddress string         `db:"last_address"`
	LastError   string         `db:"last_error"`
	UseCount    int64          `db:"use_count"`
	IssuerID    sql.NullString `db:"issuer_id"`
	Config      []byte         `db:"config"`
}

const wiMethodColumns = "id, identity_id, type, name, enabled, expires_at, created_by, created_at, updated_at, last_used_at, last_address, last_error, use_count, issuer_id, config"

type wiClientCredsStorage struct {
	ClientID                string `json:"client_id"`
	SecretPrefix            string `json:"secret_prefix,omitempty"`
	SecretHash              string `json:"secret_hash,omitempty"`
	PreviousSecretHash      string `json:"previous_secret_hash,omitempty"`
	PreviousSecretExpiresAt int64  `json:"previous_secret_expires_at,omitempty"`
}

func (r *wiMethodRow) toModel() (*model.WorkloadAuthMethod, error) {
	m := &model.WorkloadAuthMethod{
		ID:          r.ID,
		IdentityID:  r.IdentityID,
		Type:        model.WorkloadAuthMethodType(r.Type),
		Name:        r.Name,
		Enabled:     r.Enabled,
		ExpiresAt:   r.ExpiresAt,
		CreatedBy:   r.CreatedBy,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
		LastUsedAt:  r.LastUsedAt,
		LastAddress: r.LastAddress,
		LastError:   r.LastError,
		UseCount:    r.UseCount,
	}
	if len(r.Config) > 0 {
		switch m.Type {
		case model.WorkloadAuthMethodOIDCFederation:
			var cfg model.WorkloadOIDCMethodConfig
			if err := json.Unmarshal(r.Config, &cfg); err != nil {
				return nil, err
			}
			m.OIDCConfig = &cfg
		case model.WorkloadAuthMethodStaticToken, model.WorkloadAuthMethodWebhookSecret:
			var cfg model.WorkloadStaticTokenConfig
			if err := json.Unmarshal(r.Config, &cfg); err != nil {
				return nil, err
			}
			m.StaticConfig = &cfg
		case model.WorkloadAuthMethodClientCredentials:
			var raw wiClientCredsStorage
			if err := json.Unmarshal(r.Config, &raw); err != nil {
				return nil, err
			}
			m.ClientCredentialsConfig = &model.WorkloadClientCredentialsConfig{
				ClientID:                raw.ClientID,
				SecretPrefix:            raw.SecretPrefix,
				SecretHash:              raw.SecretHash,
				PreviousSecretHash:      raw.PreviousSecretHash,
				PreviousSecretExpiresAt: raw.PreviousSecretExpiresAt,
			}
		}
	}
	return m, nil
}

func marshalWIMethodConfig(m *model.WorkloadAuthMethod) ([]byte, sql.NullString, error) {
	var issuerID sql.NullString
	var cfg any = map[string]any{}
	switch {
	case m.Type == model.WorkloadAuthMethodOIDCFederation && m.OIDCConfig != nil:
		cfg = m.OIDCConfig
		issuerID = wiNullableString(m.OIDCConfig.IssuerID)
	case (m.Type == model.WorkloadAuthMethodStaticToken || m.Type == model.WorkloadAuthMethodWebhookSecret) && m.StaticConfig != nil:
		cfg = m.StaticConfig
	case m.Type == model.WorkloadAuthMethodClientCredentials && m.ClientCredentialsConfig != nil:
		cfg = wiClientCredsStorage{
			ClientID:                m.ClientCredentialsConfig.ClientID,
			SecretPrefix:            m.ClientCredentialsConfig.SecretPrefix,
			SecretHash:              m.ClientCredentialsConfig.SecretHash,
			PreviousSecretHash:      m.ClientCredentialsConfig.PreviousSecretHash,
			PreviousSecretExpiresAt: m.ClientCredentialsConfig.PreviousSecretExpiresAt,
		}
	}
	b, err := json.Marshal(cfg)
	return b, issuerID, err
}

func (s *SqlWorkloadIdentityStore) CreateMethod(_ request.CTX, m *model.WorkloadAuthMethod) error {
	cfg, issuerID, err := marshalWIMethodConfig(m)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_auth_methods").
		Columns(wiSplitColumns(wiMethodColumns)...).
		Values(
			m.ID, m.IdentityID, string(m.Type), m.Name, m.Enabled, m.ExpiresAt,
			m.CreatedBy, m.CreatedAt, m.UpdatedAt, m.LastUsedAt, m.LastAddress,
			m.LastError, m.UseCount, issuerID, string(cfg),
		)
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		return errors.Wrap(err, "failed to create workload auth method")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) GetMethod(_ request.CTX, id string) (*model.WorkloadAuthMethod, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiMethodColumns)...).
		From("wi_auth_methods").Where(sq.Eq{"id": id})
	var row wiMethodRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadAuthMethod", id)
		}
		return nil, errors.Wrap(err, "failed to get workload auth method")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) GetMethodByClientID(_ request.CTX, clientID string) (*model.WorkloadAuthMethod, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiMethodColumns)...).
		From("wi_auth_methods").
		Where("type = 'client_credentials'").
		Where(sq.Expr("config->>'client_id' = ?", clientID)).
		Limit(1)
	var row wiMethodRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadAuthMethod", clientID)
		}
		return nil, errors.Wrap(err, "failed to get workload auth method by client_id")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) ListMethodsByIdentity(_ request.CTX, identityID string) ([]*model.WorkloadAuthMethod, error) {
	return s.listMethodsWhere(sq.Eq{"identity_id": identityID})
}

func (s *SqlWorkloadIdentityStore) ListMethodsByIssuer(_ request.CTX, issuerID string) ([]*model.WorkloadAuthMethod, error) {
	return s.listMethodsWhere(sq.Eq{"issuer_id": issuerID})
}

func (s *SqlWorkloadIdentityStore) listMethodsWhere(pred sq.Sqlizer) ([]*model.WorkloadAuthMethod, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiMethodColumns)...).
		From("wi_auth_methods").Where(pred).OrderBy("created_at ASC")
	var rows []wiMethodRow
	if err := s.GetMaster().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload auth methods")
	}
	out := make([]*model.WorkloadAuthMethod, 0, len(rows))
	for i := range rows {
		m, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) UpdateMethod(_ request.CTX, m *model.WorkloadAuthMethod) error {
	cfg, issuerID, err := marshalWIMethodConfig(m)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Update("wi_auth_methods").
		Set("name", m.Name).
		Set("enabled", m.Enabled).
		Set("expires_at", m.ExpiresAt).
		Set("updated_at", m.UpdatedAt).
		Set("issuer_id", issuerID).
		Set("config", string(cfg)).
		Where(sq.Eq{"id": m.ID})
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload auth method")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadAuthMethod", m.ID)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) RecordMethodUse(_ request.CTX, id string, usedAt int64, address string) error {
	q := s.getQueryBuilder().Update("wi_auth_methods").
		Set("last_used_at", usedAt).
		Set("last_address", address).
		Set("last_error", "").
		Set("use_count", sq.Expr("use_count + 1")).
		Where(sq.Eq{"id": id})
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to record workload auth method use")
}

func (s *SqlWorkloadIdentityStore) RecordMethodError(_ request.CTX, id string, errMsg string) error {
	q := s.getQueryBuilder().Update("wi_auth_methods").
		Set("last_error", errMsg).
		Where(sq.Eq{"id": id})
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to record workload auth method error")
}

func (s *SqlWorkloadIdentityStore) DeleteMethod(_ request.CTX, id string) error {
	n, err := s.execRowsAffected(s.getQueryBuilder().Delete("wi_auth_methods").Where(sq.Eq{"id": id}))
	if err != nil {
		return errors.Wrap(err, "failed to delete workload auth method")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadAuthMethod", id)
	}
	return nil
}

// --- Target Bindings ---

type wiBindingRow struct {
	ID                  string `db:"id"`
	IdentityID          string `db:"identity_id"`
	Kind                string `db:"kind"`
	TargetRef           string `db:"target_ref"`
	PluginID            string `db:"plugin_id"`
	DisplayName         string `db:"display_name"`
	Constraints         []byte `db:"constraints"`
	Enabled             bool   `db:"enabled"`
	CreatedBy           string `db:"created_by"`
	CreatedAt           int64  `db:"created_at"`
	UpdatedAt           int64  `db:"updated_at"`
	LegacyLastUsedAt    int64  `db:"legacy_last_used_at"`
	FederatedLastUsedAt int64  `db:"federated_last_used_at"`
}

const wiBindingColumns = "id, identity_id, kind, target_ref, plugin_id, display_name, constraints, enabled, created_by, created_at, updated_at, legacy_last_used_at, federated_last_used_at"

func (r *wiBindingRow) toModel() (*model.WorkloadTargetBinding, error) {
	var c model.WorkloadTargetConstraints
	if len(r.Constraints) > 0 {
		if err := json.Unmarshal(r.Constraints, &c); err != nil {
			return nil, err
		}
	}
	return &model.WorkloadTargetBinding{
		ID:                  r.ID,
		IdentityID:          r.IdentityID,
		Kind:                model.TargetKind(r.Kind),
		TargetRef:           r.TargetRef,
		PluginID:            r.PluginID,
		DisplayName:         r.DisplayName,
		Constraints:         c,
		Enabled:             r.Enabled,
		CreatedBy:           r.CreatedBy,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
		LegacyLastUsedAt:    r.LegacyLastUsedAt,
		FederatedLastUsedAt: r.FederatedLastUsedAt,
	}, nil
}

func (s *SqlWorkloadIdentityStore) CreateBinding(_ request.CTX, b *model.WorkloadTargetBinding) error {
	c, err := json.Marshal(b.Constraints)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_target_bindings").
		Columns(wiSplitColumns(wiBindingColumns)...).
		Values(
			b.ID, b.IdentityID, string(b.Kind), b.TargetRef, b.PluginID,
			b.DisplayName, string(c), b.Enabled, b.CreatedBy, b.CreatedAt, b.UpdatedAt,
			b.LegacyLastUsedAt, b.FederatedLastUsedAt,
		)
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		if IsUniqueConstraintError(err, []string{"idx_wi_target_bindings_unique_webhook", "wi_target_bindings"}) {
			return store.NewErrConflict("WorkloadTargetBinding", err, b.TargetRef)
		}
		return errors.Wrap(err, "failed to create workload target binding")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) GetBinding(_ request.CTX, id string) (*model.WorkloadTargetBinding, error) {
	return s.getBindingWhere(sq.Eq{"id": id}, id)
}

func (s *SqlWorkloadIdentityStore) GetBindingByTargetRef(_ request.CTX, kind model.TargetKind, targetRef string) (*model.WorkloadTargetBinding, error) {
	return s.getBindingWhere(sq.Eq{"kind": string(kind), "target_ref": targetRef}, targetRef)
}

func (s *SqlWorkloadIdentityStore) getBindingWhere(pred sq.Sqlizer, key string) (*model.WorkloadTargetBinding, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiBindingColumns)...).
		From("wi_target_bindings").Where(pred).Limit(1)
	var row wiBindingRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadTargetBinding", key)
		}
		return nil, errors.Wrap(err, "failed to get workload target binding")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) ListBindingsByIdentity(_ request.CTX, identityID string) ([]*model.WorkloadTargetBinding, error) {
	return s.listBindingsWhere(sq.Eq{"identity_id": identityID})
}

func (s *SqlWorkloadIdentityStore) ListBindingsByKind(_ request.CTX, kind model.TargetKind) ([]*model.WorkloadTargetBinding, error) {
	return s.listBindingsWhere(sq.Eq{"kind": string(kind)})
}

func (s *SqlWorkloadIdentityStore) listBindingsWhere(pred sq.Sqlizer) ([]*model.WorkloadTargetBinding, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiBindingColumns)...).
		From("wi_target_bindings").Where(pred).OrderBy("created_at ASC")
	var rows []wiBindingRow
	if err := s.GetMaster().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload target bindings")
	}
	out := make([]*model.WorkloadTargetBinding, 0, len(rows))
	for i := range rows {
		m, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) UpdateBinding(_ request.CTX, b *model.WorkloadTargetBinding) error {
	c, err := json.Marshal(b.Constraints)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Update("wi_target_bindings").
		Set("target_ref", b.TargetRef).
		Set("display_name", b.DisplayName).
		Set("constraints", string(c)).
		Set("enabled", b.Enabled).
		Set("updated_at", b.UpdatedAt).
		Where(sq.Eq{"id": b.ID})
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload target binding")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadTargetBinding", b.ID)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) RecordBindingUse(_ request.CTX, id string, legacy bool, usedAt int64) error {
	col := "federated_last_used_at"
	if legacy {
		col = "legacy_last_used_at"
	}
	q := s.getQueryBuilder().Update("wi_target_bindings").
		Set(col, usedAt).
		Where(sq.Eq{"id": id})
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to record workload target binding use")
}

func (s *SqlWorkloadIdentityStore) DeleteBinding(_ request.CTX, id string) error {
	n, err := s.execRowsAffected(s.getQueryBuilder().Delete("wi_target_bindings").Where(sq.Eq{"id": id}))
	if err != nil {
		return errors.Wrap(err, "failed to delete workload target binding")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadTargetBinding", id)
	}
	return nil
}

// --- Policies ---

const wiPolicyColumns = "id, name, description, position, mode, built_in, applies_to, allowed_method_types, allowed_issuer_ids, allowed_cidrs, static_rules, token_rules, owner_rules, allowed_target_kinds, created_by, created_at, updated_at"

type wiPolicyRow struct {
	ID                 string `db:"id"`
	Name               string `db:"name"`
	Description        string `db:"description"`
	Position           int    `db:"position"`
	Mode               string `db:"mode"`
	BuiltIn            bool   `db:"built_in"`
	AppliesTo          []byte `db:"applies_to"`
	AllowedMethodTypes []byte `db:"allowed_method_types"`
	AllowedIssuerIDs   []byte `db:"allowed_issuer_ids"`
	AllowedCIDRs       []byte `db:"allowed_cidrs"`
	StaticRules        []byte `db:"static_rules"`
	TokenRules         []byte `db:"token_rules"`
	OwnerRules         []byte `db:"owner_rules"`
	AllowedTargetKinds []byte `db:"allowed_target_kinds"`
	CreatedBy          string `db:"created_by"`
	CreatedAt          int64  `db:"created_at"`
	UpdatedAt          int64  `db:"updated_at"`
}

func (r *wiPolicyRow) toModel() (*model.WorkloadPolicy, error) {
	p := &model.WorkloadPolicy{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		Position:    r.Position,
		Mode:        model.WorkloadPolicyMode(r.Mode),
		BuiltIn:     r.BuiltIn,
		CreatedBy:   r.CreatedBy,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	for _, f := range []struct {
		raw []byte
		dst any
	}{
		{r.AppliesTo, &p.AppliesTo},
		{r.AllowedMethodTypes, &p.AllowedMethodTypes},
		{r.AllowedIssuerIDs, &p.AllowedIssuerIDs},
		{r.AllowedCIDRs, &p.AllowedCIDRs},
		{r.StaticRules, &p.StaticRules},
		{r.TokenRules, &p.TokenRules},
		{r.OwnerRules, &p.OwnerRules},
		{r.AllowedTargetKinds, &p.AllowedTargetKinds},
	} {
		if len(f.raw) == 0 {
			continue
		}
		if err := json.Unmarshal(f.raw, f.dst); err != nil {
			return nil, fmt.Errorf("failed to decode workload policy: %w", err)
		}
	}
	return p, nil
}

func wiPolicyValues(p *model.WorkloadPolicy) ([]any, error) {
	encode := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}
	applies, err := encode(p.AppliesTo)
	if err != nil {
		return nil, err
	}
	methods, err := encode(wiNonNilSlice(p.AllowedMethodTypes))
	if err != nil {
		return nil, err
	}
	issuers, err := encode(wiNonNilSlice(p.AllowedIssuerIDs))
	if err != nil {
		return nil, err
	}
	cidrs, err := encode(wiNonNilSlice(p.AllowedCIDRs))
	if err != nil {
		return nil, err
	}
	static, err := encode(p.StaticRules)
	if err != nil {
		return nil, err
	}
	token, err := encode(p.TokenRules)
	if err != nil {
		return nil, err
	}
	owner, err := encode(p.OwnerRules)
	if err != nil {
		return nil, err
	}
	targets, err := encode(wiNonNilSlice(p.AllowedTargetKinds))
	if err != nil {
		return nil, err
	}
	return []any{
		p.ID, p.Name, p.Description, p.Position, string(p.Mode), p.BuiltIn,
		applies, methods, issuers, cidrs, static, token, owner, targets,
		p.CreatedBy, p.CreatedAt, p.UpdatedAt,
	}, nil
}

func (s *SqlWorkloadIdentityStore) EnsureDefaultPolicy(_ request.CTX) error {
	def := &model.WorkloadPolicy{
		ID:          "default-workload-policy",
		Name:        "Default",
		Description: "Built-in fallback policy. Always evaluated last and allows existing methods.",
		Position:    1000000,
		Mode:        model.WorkloadPolicyModeEnforce,
		BuiltIn:     true,
		AppliesTo:   model.WorkloadPolicySelector{All: true},
		AllowedMethodTypes: []model.WorkloadAuthMethodType{
			model.WorkloadAuthMethodOIDCFederation,
			model.WorkloadAuthMethodClientCredentials,
			model.WorkloadAuthMethodStaticToken,
			model.WorkloadAuthMethodWebhookSecret,
		},
		StaticRules:        model.WorkloadStaticCredentialRules{ExpiryRequired: false},
		TokenRules:         model.WorkloadTokenRules{DefaultLifetimeSecs: 900, MaxLifetimeSecs: 3600},
		OwnerRules:         model.WorkloadOwnerRules{MinOwners: 1, GracePeriodDays: 14},
		AllowedTargetKinds: []model.TargetKind{model.TargetKindIncomingWebhook, model.TargetKindBotLogin, model.TargetKindPluginTrigger},
		CreatedBy:          "system",
	}
	vals, err := wiPolicyValues(def)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_policies").
		Columns(wiSplitColumns(wiPolicyColumns)...).
		Values(vals...).
		Suffix("ON CONFLICT (id) DO NOTHING")
	_, err = s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to ensure default workload policy")
}

func (s *SqlWorkloadIdentityStore) CreatePolicy(_ request.CTX, p *model.WorkloadPolicy) error {
	vals, err := wiPolicyValues(p)
	if err != nil {
		return err
	}
	q := s.getQueryBuilder().Insert("wi_policies").Columns(wiSplitColumns(wiPolicyColumns)...).Values(vals...)
	if _, err := s.GetMaster().ExecBuilder(q); err != nil {
		return errors.Wrap(err, "failed to create workload policy")
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) GetPolicy(_ request.CTX, id string) (*model.WorkloadPolicy, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiPolicyColumns)...).From("wi_policies").Where(sq.Eq{"id": id})
	var row wiPolicyRow
	if err := s.GetMaster().GetBuilder(&row, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, store.NewErrNotFound("WorkloadPolicy", id)
		}
		return nil, errors.Wrap(err, "failed to get workload policy")
	}
	return row.toModel()
}

func (s *SqlWorkloadIdentityStore) ListPolicies(_ request.CTX) ([]*model.WorkloadPolicy, error) {
	q := s.getQueryBuilder().Select(wiSplitColumns(wiPolicyColumns)...).From("wi_policies").OrderBy("position ASC")
	var rows []wiPolicyRow
	if err := s.GetMaster().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload policies")
	}
	out := make([]*model.WorkloadPolicy, 0, len(rows))
	for i := range rows {
		p, err := rows[i].toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) UpdatePolicy(_ request.CTX, p *model.WorkloadPolicy) error {
	vals, err := wiPolicyValues(p)
	if err != nil {
		return err
	}
	cols := wiSplitColumns(wiPolicyColumns)
	q := s.getQueryBuilder().Update("wi_policies").Where(sq.Eq{"id": p.ID})
	for i := 1; i < len(cols); i++ {
		q = q.Set(cols[i], vals[i])
	}
	n, err := s.execRowsAffected(q)
	if err != nil {
		return errors.Wrap(err, "failed to update workload policy")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadPolicy", p.ID)
	}
	return nil
}

func (s *SqlWorkloadIdentityStore) DeletePolicy(_ request.CTX, id string) error {
	n, err := s.execRowsAffected(s.getQueryBuilder().Delete("wi_policies").Where(sq.Eq{"id": id}))
	if err != nil {
		return errors.Wrap(err, "failed to delete workload policy")
	}
	if n == 0 {
		return store.NewErrNotFound("WorkloadPolicy", id)
	}
	return nil
}

// --- Issued Tokens ---

func (s *SqlWorkloadIdentityStore) CreateIssuedToken(_ request.CTX, tok *model.WorkloadIssuedToken) error {
	q := s.getQueryBuilder().Insert("wi_issued_tokens").
		Columns("id", "identity_id", "method_id", "target_binding_id", "external_token_id", "bot_user_id", "issued_at", "expires_at", "revoked_at").
		Values(tok.ID, tok.IdentityID, tok.MethodID, tok.TargetBindingID, tok.ExternalTokenID, tok.BotUserID, tok.IssuedAt, tok.ExpiresAt, tok.RevokedAt)
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to create workload issued token")
}

func (s *SqlWorkloadIdentityStore) ListActiveTokensByIdentity(_ request.CTX, identityID string, nowMillis int64) ([]*model.WorkloadIssuedToken, error) {
	q := s.getQueryBuilder().Select("id", "identity_id", "method_id", "target_binding_id", "external_token_id", "bot_user_id", "issued_at", "expires_at", "revoked_at").
		From("wi_issued_tokens").
		Where(sq.Eq{"identity_id": identityID, "revoked_at": 0}).
		Where(sq.Gt{"expires_at": nowMillis})
	out := []*model.WorkloadIssuedToken{}
	if err := s.GetMaster().SelectBuilder(&out, q); err != nil {
		return nil, errors.Wrap(err, "failed to list active workload issued tokens")
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) MarkTokenRevoked(_ request.CTX, id string, revokedAt int64) error {
	q := s.getQueryBuilder().Update("wi_issued_tokens").Set("revoked_at", revokedAt).Where(sq.Eq{"id": id})
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to mark workload issued token revoked")
}

func (s *SqlWorkloadIdentityStore) MarkAllIdentityTokensRevoked(_ request.CTX, identityID string, revokedAt int64) error {
	q := s.getQueryBuilder().Update("wi_issued_tokens").Set("revoked_at", revokedAt).Where(sq.Eq{"identity_id": identityID, "revoked_at": 0})
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to mark identity tokens revoked")
}

func (s *SqlWorkloadIdentityStore) DeleteExpiredTokens(_ request.CTX, beforeMillis int64) (int64, error) {
	q := s.getQueryBuilder().Delete("wi_issued_tokens").Where(sq.Lt{"expires_at": beforeMillis})
	n, err := s.execRowsAffected(q)
	return n, errors.Wrap(err, "failed to delete expired workload issued tokens")
}

// --- Activity Events ---

const wiActivityColumns = "id, timestamp, identity_id, identity_name, method_id, method_name, issuer_id, issuer_name, subject_truncated, target_kind, target_ref, result, reason, policy_id, policy_name, address, count, report_only_result, report_only_reason"

func (s *SqlWorkloadIdentityStore) RecordActivity(_ request.CTX, e *model.WorkloadActivityEvent) error {
	if e.Count <= 0 {
		e.Count = 1
	}
	q := s.getQueryBuilder().Insert("wi_activity_events").
		Columns(wiSplitColumns(wiActivityColumns)...).
		Values(
			e.ID, e.Timestamp, e.IdentityID, e.IdentityName, e.MethodID, e.MethodName,
			e.IssuerID, e.IssuerName, model.TruncateWorkloadSubject(e.SubjectTruncated),
			string(e.TargetKind), e.TargetRef, string(e.Result), e.Reason,
			e.PolicyID, e.PolicyName, e.Address, e.Count, e.ReportOnlyResult, e.ReportOnlyReason,
		)
	_, err := s.GetMaster().ExecBuilder(q)
	return errors.Wrap(err, "failed to record workload activity event")
}

func (s *SqlWorkloadIdentityStore) RecordActivityGrouped(rctx request.CTX, e *model.WorkloadActivityEvent, windowMillis int64) error {
	q := s.getQueryBuilder().Select("id", "count").From("wi_activity_events").
		Where(sq.Eq{
			"identity_id":        e.IdentityID,
			"target_kind":        string(e.TargetKind),
			"target_ref":         e.TargetRef,
			"result":             string(e.Result),
			"reason":             e.Reason,
			"policy_id":          e.PolicyID,
			"report_only_result": e.ReportOnlyResult,
		}).
		Where(sq.GtOrEq{"timestamp": e.Timestamp - windowMillis}).
		OrderBy("timestamp DESC").
		Limit(1)
	var prev struct {
		ID    string `db:"id"`
		Count int64  `db:"count"`
	}
	if err := s.GetMaster().GetBuilder(&prev, q); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return s.RecordActivity(rctx, e)
		}
		return errors.Wrap(err, "failed to find workload activity group")
	}
	upd := s.getQueryBuilder().Update("wi_activity_events").
		Set("count", sq.Expr("count + 1")).
		Set("timestamp", e.Timestamp).
		Set("method_id", e.MethodID).
		Set("method_name", e.MethodName).
		Set("subject_truncated", model.TruncateWorkloadSubject(e.SubjectTruncated)).
		Where(sq.Eq{"id": prev.ID})
	_, err := s.GetMaster().ExecBuilder(upd)
	return errors.Wrap(err, "failed to group workload activity event")
}

func (s *SqlWorkloadIdentityStore) ListActivity(_ request.CTX, filter model.WorkloadActivityFilter) ([]*model.WorkloadActivityEvent, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := max(filter.Offset, 0)
	q := s.getQueryBuilder().Select(wiSplitColumns(wiActivityColumns)...).
		From("wi_activity_events").
		OrderBy("timestamp DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset))

	if filter.IdentityID != "" {
		q = q.Where(sq.Eq{"identity_id": filter.IdentityID})
	}
	if filter.IssuerID != "" {
		q = q.Where(sq.Eq{"issuer_id": filter.IssuerID})
	}
	if filter.Result != "" {
		q = q.Where(sq.Eq{"result": string(filter.Result)})
	}
	if filter.ReportOnly {
		q = q.Where(sq.NotEq{"report_only_result": ""})
	}

	out := []*model.WorkloadActivityEvent{}
	if err := s.GetReplica().SelectBuilder(&out, q); err != nil {
		return nil, errors.Wrap(err, "failed to list workload activity events")
	}
	return out, nil
}

func (s *SqlWorkloadIdentityStore) CountReportOnlyRefusalsByPolicy(_ request.CTX, sinceMillis int64) (map[string]int64, error) {
	q := s.getQueryBuilder().Select("policy_id", "SUM(count) AS total").
		From("wi_activity_events").
		Where(sq.Eq{"report_only_result": "would_refuse"}).
		Where(sq.GtOrEq{"timestamp": sinceMillis}).
		GroupBy("policy_id")
	type row struct {
		PolicyID string `db:"policy_id"`
		Total    int64  `db:"total"`
	}
	var rows []row
	if err := s.GetReplica().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to count report-only refusals")
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.PolicyID] = r.Total
	}
	return out, nil
}

// --- Replay Protection ---

func (s *SqlWorkloadIdentityStore) ClaimReplayJTI(_ request.CTX, issuerID, tokenID string, nowMillis, expiresAtMillis int64) (bool, error) {
	res, err := s.GetMaster().Exec(
		`INSERT INTO wi_replay_jti (issuer_id, token_id, expires_at)
		 VALUES (?, ?, ?)
		 ON CONFLICT (issuer_id, token_id) DO UPDATE
		 SET expires_at = EXCLUDED.expires_at
		 WHERE wi_replay_jti.expires_at < ?`,
		issuerID, tokenID, expiresAtMillis, nowMillis,
	)
	if err != nil {
		return false, errors.Wrap(err, "failed to claim replay jti")
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *SqlWorkloadIdentityStore) DeleteExpiredReplayJTIs(_ request.CTX, beforeMillis int64) (int64, error) {
	q := s.getQueryBuilder().Delete("wi_replay_jti").Where(sq.Lt{"expires_at": beforeMillis})
	n, err := s.execRowsAffected(q)
	return n, errors.Wrap(err, "failed to delete expired replay jtis")
}

// --- Session Activity for Static Tokens ---

func (s *SqlWorkloadIdentityStore) LastUsedByToken(_ request.CTX, tokenIDs []string) (map[string]int64, error) {
	out := make(map[string]int64)
	if len(tokenIDs) == 0 {
		return out, nil
	}
	var userIDs []string
	uq := s.getQueryBuilder().Select("DISTINCT userid").
		From("UserAccessTokens").
		Where(sq.Eq{"id": tokenIDs})
	if err := s.GetReplica().SelectBuilder(&userIDs, uq); err != nil {
		return nil, errors.Wrap(err, "failed to resolve token owners for last-used query")
	}
	if len(userIDs) == 0 {
		return out, nil
	}
	q := s.getQueryBuilder().Select("props->>'user_access_token_id' AS token_id", "MAX(lastactivityat) AS last_used").
		From("Sessions").
		Where(sq.Eq{"userid": userIDs}).
		Where(sq.Eq{"props->>'user_access_token_id'": tokenIDs}).
		GroupBy("token_id")
	var rows []struct {
		TokenID  string `db:"token_id"`
		LastUsed int64  `db:"last_used"`
	}
	if err := s.GetReplica().SelectBuilder(&rows, q); err != nil {
		return nil, errors.Wrap(err, "failed to query token last-used timestamps")
	}
	for _, r := range rows {
		out[r.TokenID] = r.LastUsed
	}
	return out, nil
}
