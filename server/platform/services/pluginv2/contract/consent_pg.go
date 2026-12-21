// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ApprovalStore persists Plugin v2 consent approvals across restarts and HA Core nodes.
type ApprovalStore interface {
	SaveApproval(ctx context.Context, rec ApprovalRecord) error
	RevokeApproval(ctx context.Context, pluginID, sha string) error
	ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error)
	ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error)
}

// PGApprovalStore is a PostgreSQL-backed ApprovalStore storing rows in plugin_approvals.
// The schema is managed by Morph migration 000250_create_plugin_approvals.
type PGApprovalStore struct {
	db *sql.DB
}

// NewPGApprovalStore constructs a PostgreSQL-backed ApprovalStore.
func NewPGApprovalStore(db *sql.DB) *PGApprovalStore {
	return &PGApprovalStore{db: db}
}

func (s *PGApprovalStore) SaveApproval(ctx context.Context, rec ApprovalRecord) error {
	if s.db == nil {
		return errors.New("contract/consent: nil database handle")
	}
	approvedAt := rec.ApprovedAt
	if approvedAt.IsZero() {
		approvedAt = time.Now().UTC()
	}
	iso := rec.IsolationLevel
	if iso == "" {
		iso = IsolationNone
	}
	state := rec.State
	if state == "" {
		if rec.Revoked {
			state = ApprovalStateRevoked
		} else {
			state = ApprovalStateApproved
		}
	}
	var expiresAt *time.Time
	if !rec.ExpiresAt.IsZero() {
		t := rec.ExpiresAt.UTC()
		expiresAt = &t
	}
	scopes := rec.GrantedScopes
	if scopes == nil {
		scopes = []string{}
	}
	scopesJSON, err := json.Marshal(scopes)
	if err != nil {
		return err
	}
	caps := rec.AcknowledgedCapabilities
	if caps == nil {
		caps = []string{}
	}
	capsJSON, err := json.Marshal(caps)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO plugin_approvals (
	plugin_id, permissions_sha256, state, tier, isolation_level,
	approved_by, approved_at, expires_at, revoked, privileged_acknowledged,
	granted_scopes, acknowledged_capabilities, approval_source,
	bundle_or_image_digest, signature_verified, reason
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::jsonb, $12::jsonb, $13, $14, $15, $16)
ON CONFLICT (plugin_id, permissions_sha256) DO UPDATE SET
	state = EXCLUDED.state,
	tier = EXCLUDED.tier,
	isolation_level = EXCLUDED.isolation_level,
	approved_by = EXCLUDED.approved_by,
	approved_at = EXCLUDED.approved_at,
	expires_at = EXCLUDED.expires_at,
	revoked = EXCLUDED.revoked,
	privileged_acknowledged = EXCLUDED.privileged_acknowledged,
	granted_scopes = EXCLUDED.granted_scopes,
	acknowledged_capabilities = EXCLUDED.acknowledged_capabilities,
	approval_source = EXCLUDED.approval_source,
	bundle_or_image_digest = EXCLUDED.bundle_or_image_digest,
	signature_verified = EXCLUDED.signature_verified,
	reason = EXCLUDED.reason
`, rec.PluginID, rec.PermissionsSHA256, state, string(rec.Tier), string(iso),
		rec.ApprovedBy, approvedAt.UTC(), expiresAt, rec.Revoked, rec.PrivilegedAcknowledged,
		string(scopesJSON), string(capsJSON), rec.ApprovalSource,
		rec.BundleOrImageDigest, rec.SignatureVerified, rec.Reason)
	return err
}

func (s *PGApprovalStore) RevokeApproval(ctx context.Context, pluginID, sha string) error {
	if s.db == nil {
		return errors.New("contract/consent: nil database handle")
	}
	_, err := s.db.ExecContext(ctx, `
UPDATE plugin_approvals
SET revoked = true, state = 'revoked'
WHERE plugin_id = $1 AND ($2 = '' OR permissions_sha256 = $2)
`, pluginID, sha)
	return err
}

func (s *PGApprovalStore) ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error) {
	if s.db == nil {
		return nil, errors.New("contract/consent: nil database handle")
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT plugin_id, permissions_sha256, state, tier, isolation_level,
       approved_by, approved_at, expires_at, revoked, privileged_acknowledged,
       granted_scopes, acknowledged_capabilities, approval_source,
       bundle_or_image_digest, signature_verified, reason
FROM plugin_approvals
WHERE plugin_id = $1
ORDER BY approved_at ASC
`, pluginID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanApprovalRows(rows)
}

func (s *PGApprovalStore) ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error) {
	if s.db == nil {
		return nil, errors.New("contract/consent: nil database handle")
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT plugin_id, permissions_sha256, state, tier, isolation_level,
       approved_by, approved_at, expires_at, revoked, privileged_acknowledged,
       granted_scopes, acknowledged_capabilities, approval_source,
       bundle_or_image_digest, signature_verified, reason
FROM plugin_approvals
ORDER BY plugin_id ASC, approved_at ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanApprovalRows(rows)
}

func scanApprovalRows(rows *sql.Rows) ([]ApprovalRecord, error) {
	var out []ApprovalRecord
	for rows.Next() {
		var (
			rec        ApprovalRecord
			tier       string
			iso        string
			expiresAt  sql.NullTime
			scopesJSON []byte
			capsJSON   []byte
		)
		if err := rows.Scan(
			&rec.PluginID,
			&rec.PermissionsSHA256,
			&rec.State,
			&tier,
			&iso,
			&rec.ApprovedBy,
			&rec.ApprovedAt,
			&expiresAt,
			&rec.Revoked,
			&rec.PrivilegedAcknowledged,
			&scopesJSON,
			&capsJSON,
			&rec.ApprovalSource,
			&rec.BundleOrImageDigest,
			&rec.SignatureVerified,
			&rec.Reason,
		); err != nil {
			return nil, err
		}
		rec.Tier = RiskTier(tier)
		rec.IsolationLevel = IsolationLevel(iso)
		if expiresAt.Valid {
			rec.ExpiresAt = expiresAt.Time.UTC()
		}
		if len(scopesJSON) > 0 {
			_ = json.Unmarshal(scopesJSON, &rec.GrantedScopes)
		}
		if len(capsJSON) > 0 {
			_ = json.Unmarshal(capsJSON, &rec.AcknowledgedCapabilities)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
