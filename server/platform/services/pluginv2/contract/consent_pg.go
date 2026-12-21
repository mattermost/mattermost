// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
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
type PGApprovalStore struct {
	db *sql.DB
}

// EnsurePGPluginApprovalsTable creates the plugin_approvals table if it does not already exist.
func EnsurePGPluginApprovalsTable(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("contract/consent: nil database handle")
	}
	_, err := db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS plugin_approvals (
	plugin_id text NOT NULL,
	permissions_sha256 text NOT NULL,
	tier text NOT NULL,
	isolation_level text NOT NULL DEFAULT 'none',
	approved_by text NOT NULL DEFAULT '',
	approved_at timestamptz NOT NULL DEFAULT now(),
	expires_at timestamptz NULL,
	revoked boolean NOT NULL DEFAULT false,
	privileged_acknowledged boolean NOT NULL DEFAULT false,
	PRIMARY KEY (plugin_id, permissions_sha256)
);
CREATE INDEX IF NOT EXISTS idx_plugin_approvals_plugin_id ON plugin_approvals (plugin_id);
`)
	return err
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
	var expiresAt *time.Time
	if !rec.ExpiresAt.IsZero() {
		t := rec.ExpiresAt.UTC()
		expiresAt = &t
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO plugin_approvals (
	plugin_id, permissions_sha256, tier, isolation_level,
	approved_by, approved_at, expires_at, revoked, privileged_acknowledged
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (plugin_id, permissions_sha256) DO UPDATE SET
	tier = EXCLUDED.tier,
	isolation_level = EXCLUDED.isolation_level,
	approved_by = EXCLUDED.approved_by,
	approved_at = EXCLUDED.approved_at,
	expires_at = EXCLUDED.expires_at,
	revoked = EXCLUDED.revoked,
	privileged_acknowledged = EXCLUDED.privileged_acknowledged
`, rec.PluginID, rec.PermissionsSHA256, string(rec.Tier), string(iso),
		rec.ApprovedBy, approvedAt.UTC(), expiresAt, rec.Revoked, rec.PrivilegedAcknowledged)
	return err
}

func (s *PGApprovalStore) RevokeApproval(ctx context.Context, pluginID, sha string) error {
	if s.db == nil {
		return errors.New("contract/consent: nil database handle")
	}
	_, err := s.db.ExecContext(ctx, `
UPDATE plugin_approvals
SET revoked = true
WHERE plugin_id = $1 AND ($2 = '' OR permissions_sha256 = $2)
`, pluginID, sha)
	return err
}

func (s *PGApprovalStore) ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error) {
	if s.db == nil {
		return nil, errors.New("contract/consent: nil database handle")
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT plugin_id, permissions_sha256, tier, isolation_level,
       approved_by, approved_at, expires_at, revoked, privileged_acknowledged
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
SELECT plugin_id, permissions_sha256, tier, isolation_level,
       approved_by, approved_at, expires_at, revoked, privileged_acknowledged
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
			rec       ApprovalRecord
			tier      string
			iso       string
			expiresAt sql.NullTime
		)
		if err := rows.Scan(
			&rec.PluginID,
			&rec.PermissionsSHA256,
			&tier,
			&iso,
			&rec.ApprovedBy,
			&rec.ApprovedAt,
			&expiresAt,
			&rec.Revoked,
			&rec.PrivilegedAcknowledged,
		); err != nil {
			return nil, err
		}
		rec.Tier = RiskTier(tier)
		rec.IsolationLevel = IsolationLevel(iso)
		if expiresAt.Valid {
			rec.ExpiresAt = expiresAt.Time.UTC()
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
