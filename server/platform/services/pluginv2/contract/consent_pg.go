// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// PGApprovalStore stores approvals in plugin_approvals and their history in plugin_approval_events.
type PGApprovalStore struct {
	db *sql.DB
}

var _ ApprovalStore = (*PGApprovalStore)(nil)

func NewPGApprovalStore(db *sql.DB) *PGApprovalStore {
	return &PGApprovalStore{db: db}
}

var errNilApprovalDB = errors.New("contract/consent: nil database handle")

// inPluginTx runs fn in a transaction that holds a lock for the plugin. A row lock is not
// enough, because the first approval of a plugin has no row to lock.
func (s *PGApprovalStore) inPluginTx(ctx context.Context, pluginID string, fn func(tx *sql.Tx) error) error {
	if s.db == nil {
		return errNilApprovalDB
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('plugin_approvals:' || $1, 0))`, pluginID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PGApprovalStore) UpdateApproval(ctx context.Context, pluginID, sha string, fn func(*ApprovalRecord) (ApprovalRecord, error)) (ApprovalRecord, *ApprovalEvent, error) {
	if err := checkApprovalKey(pluginID, sha); err != nil {
		return ApprovalRecord{}, nil, err
	}
	var (
		next  ApprovalRecord
		event *ApprovalEvent
	)
	err := s.inPluginTx(ctx, pluginID, func(tx *sql.Tx) error {
		recs, err := queryApprovals(ctx, tx, `WHERE plugin_id = $1 AND permissions_sha256 = $2`, pluginID, sha)
		if err != nil {
			return err
		}
		var current *ApprovalRecord
		if len(recs) > 0 {
			current = &recs[0]
		}
		next, err = fn(current)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		next = normalizeApproval(next, now)
		if err := upsertApproval(ctx, tx, next); err != nil {
			return err
		}
		if !approvalChanged(current, next, now) {
			return nil
		}
		ev := approvalEventFromRecord(next, now)
		event = &ev
		return insertApprovalEvent(ctx, tx, ev)
	})
	if err != nil {
		return ApprovalRecord{}, nil, err
	}
	return next, event, nil
}

func upsertApproval(ctx context.Context, tx *sql.Tx, rec ApprovalRecord) error {
	permissions, justifications, err := marshalSnapshot(rec.Permissions, rec.Justifications)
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
	_, err = tx.ExecContext(ctx, `
INSERT INTO plugin_approvals (
	plugin_id, permissions_sha256, plugin_name, plugin_version, state, tier, isolation_level,
	approved_by, approved_at, expires_at, requested_at, revoked, privileged_acknowledged,
	permissions, justifications, acknowledged_capabilities, approval_source,
	bundle_or_image_digest, signature_verified
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::jsonb, $15::jsonb, $16::jsonb, $17, $18, $19)
ON CONFLICT (plugin_id, permissions_sha256) DO UPDATE SET
	plugin_name = EXCLUDED.plugin_name,
	plugin_version = EXCLUDED.plugin_version,
	state = EXCLUDED.state,
	tier = EXCLUDED.tier,
	isolation_level = EXCLUDED.isolation_level,
	approved_by = EXCLUDED.approved_by,
	approved_at = EXCLUDED.approved_at,
	expires_at = EXCLUDED.expires_at,
	requested_at = EXCLUDED.requested_at,
	revoked = EXCLUDED.revoked,
	privileged_acknowledged = EXCLUDED.privileged_acknowledged,
	permissions = EXCLUDED.permissions,
	justifications = EXCLUDED.justifications,
	acknowledged_capabilities = EXCLUDED.acknowledged_capabilities,
	approval_source = EXCLUDED.approval_source,
	bundle_or_image_digest = EXCLUDED.bundle_or_image_digest,
	signature_verified = EXCLUDED.signature_verified
`, rec.PluginID, rec.PermissionsSHA256, rec.PluginName, rec.PluginVersion, rec.State, string(rec.Tier), string(rec.IsolationLevel),
		rec.ApprovedBy, nullTime(rec.ApprovedAt), nullTime(rec.ExpiresAt), nullTime(rec.RequestedAt), rec.Revoked, rec.PrivilegedAcknowledged,
		permissions, justifications, string(capsJSON), rec.ApprovalSource,
		rec.BundleOrImageDigest, rec.SignatureVerified)
	return err
}

func (s *PGApprovalStore) SaveRequest(ctx context.Context, rec ApprovalRecord) error {
	if err := checkApprovalKey(rec.PluginID, rec.PermissionsSHA256); err != nil {
		return err
	}
	permissions, justifications, err := marshalSnapshot(rec.Permissions, rec.Justifications)
	if err != nil {
		return err
	}
	return s.inPluginTx(ctx, rec.PluginID, func(tx *sql.Tx) error {
		if err := clearRequests(ctx, tx, rec.PluginID); err != nil {
			return err
		}
		iso := rec.IsolationLevel
		if iso == "" {
			iso = IsolationNone
		}
		_, err := tx.ExecContext(ctx, `
INSERT INTO plugin_approvals (
	plugin_id, permissions_sha256, plugin_name, plugin_version, state, tier, isolation_level,
	requested_at, permissions, justifications
) VALUES ($1, $2, $3, $4, 'pending', $5, $6, now(), $7::jsonb, $8::jsonb)
ON CONFLICT (plugin_id, permissions_sha256) DO UPDATE SET
	plugin_name = EXCLUDED.plugin_name,
	plugin_version = EXCLUDED.plugin_version,
	requested_at = EXCLUDED.requested_at,
	permissions = EXCLUDED.permissions,
	justifications = EXCLUDED.justifications
WHERE plugin_approvals.revoked OR plugin_approvals.expires_at <= now()
`, rec.PluginID, rec.PermissionsSHA256, rec.PluginName, rec.PluginVersion, string(rec.Tier), string(iso), permissions, justifications)
		return err
	})
}

func (s *PGApprovalStore) ClearRequests(ctx context.Context, pluginID string) error {
	return s.inPluginTx(ctx, pluginID, func(tx *sql.Tx) error {
		return clearRequests(ctx, tx, pluginID)
	})
}

func clearRequests(ctx context.Context, tx *sql.Tx, pluginID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM plugin_approvals WHERE plugin_id = $1 AND state = 'pending'`, pluginID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE plugin_approvals SET requested_at = NULL WHERE plugin_id = $1 AND requested_at IS NOT NULL`, pluginID)
	return err
}

func (s *PGApprovalStore) RevokeApproval(ctx context.Context, pluginID, sha string, actor ApprovalActor) ([]ApprovalEvent, error) {
	var events []ApprovalEvent
	err := s.inPluginTx(ctx, pluginID, func(tx *sql.Tx) error {
		const active = `WHERE plugin_id = $1 AND ($2 = '' OR permissions_sha256 = $2) AND state = 'approved' AND NOT revoked`
		recs, err := queryApprovals(ctx, tx, active, pluginID, sha)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE plugin_approvals SET revoked = true, state = 'revoked' `+active, pluginID, sha); err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, rec := range recs {
			ev := newApprovalEvent(rec, ApprovalEventRevoked, actor, "", now)
			if err := insertApprovalEvent(ctx, tx, ev); err != nil {
				return err
			}
			events = append(events, ev)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

type approvalQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *PGApprovalStore) ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error) {
	if s.db == nil {
		return nil, errNilApprovalDB
	}
	return queryApprovals(ctx, s.db, `WHERE plugin_id = $1`, pluginID)
}

func (s *PGApprovalStore) ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error) {
	if s.db == nil {
		return nil, errNilApprovalDB
	}
	return queryApprovals(ctx, s.db, ``)
}

func queryApprovals(ctx context.Context, q approvalQuerier, where string, args ...any) ([]ApprovalRecord, error) {
	rows, err := q.QueryContext(ctx, `
SELECT plugin_id, permissions_sha256, plugin_name, plugin_version, state, tier, isolation_level,
       approved_by, approved_at, expires_at, requested_at, revoked, privileged_acknowledged,
       permissions, justifications, acknowledged_capabilities, approval_source,
       bundle_or_image_digest, signature_verified
FROM plugin_approvals `+where+`
ORDER BY plugin_id ASC, approved_at ASC NULLS LAST, permissions_sha256 ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ApprovalRecord
	for rows.Next() {
		var (
			rec                               ApprovalRecord
			approvedAt, expiresAt, requested  sql.NullTime
			permissions, justifications, caps []byte
		)
		if err := rows.Scan(
			&rec.PluginID, &rec.PermissionsSHA256, &rec.PluginName, &rec.PluginVersion, &rec.State, &rec.Tier, &rec.IsolationLevel,
			&rec.ApprovedBy, &approvedAt, &expiresAt, &requested, &rec.Revoked, &rec.PrivilegedAcknowledged,
			&permissions, &justifications, &caps, &rec.ApprovalSource,
			&rec.BundleOrImageDigest, &rec.SignatureVerified,
		); err != nil {
			return nil, err
		}
		rec.ApprovedAt = fromNullTime(approvedAt)
		rec.ExpiresAt = fromNullTime(expiresAt)
		rec.RequestedAt = fromNullTime(requested)
		if err := unmarshalSnapshot(permissions, justifications, &rec.Permissions, &rec.Justifications); err != nil {
			return nil, fmt.Errorf("approval of %q: %w", rec.PluginID, err)
		}
		if err := json.Unmarshal(caps, &rec.AcknowledgedCapabilities); err != nil {
			return nil, fmt.Errorf("approval of %q: %w", rec.PluginID, err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func insertApprovalEvent(ctx context.Context, tx *sql.Tx, ev ApprovalEvent) error {
	permissions, justifications, err := marshalSnapshot(ev.Permissions, ev.Justifications)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO plugin_approval_events (
	id, plugin_id, permissions_sha256, plugin_name, plugin_version, event, source, sign_off,
	actor_id, actor_username, created_at, expires_at, tier, permissions, justifications
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::jsonb, $15::jsonb)
`, ev.ID, ev.PluginID, ev.PermissionsSHA256, ev.PluginName, ev.PluginVersion, ev.Event, ev.Source, ev.SignOff,
		ev.ActorID, ev.ActorUsername, ev.CreatedAt, nullTime(ev.ExpiresAt), string(ev.Tier), permissions, justifications)
	return err
}

const approvalEventColumns = `id, plugin_id, permissions_sha256, plugin_name, plugin_version, event, source, sign_off,
	actor_id, actor_username, created_at, expires_at, tier, permissions, justifications`

func (s *PGApprovalStore) ListEvents(ctx context.Context, pluginID, before string, limit int) ([]ApprovalEvent, error) {
	return s.queryEvents(ctx, `
SELECT `+approvalEventColumns+`
FROM plugin_approval_events
WHERE plugin_id = $1
  AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM plugin_approval_events WHERE plugin_id = $1 AND id = $2))
ORDER BY created_at DESC, id DESC
LIMIT $3`, pluginID, before, limit)
}

func (s *PGApprovalStore) ListLatestEvents(ctx context.Context) ([]ApprovalEvent, error) {
	return s.queryEvents(ctx, `
SELECT DISTINCT ON (plugin_id, permissions_sha256, event) `+approvalEventColumns+`
FROM plugin_approval_events
ORDER BY plugin_id, permissions_sha256, event, created_at DESC, id DESC`)
}

func (s *PGApprovalStore) queryEvents(ctx context.Context, query string, args ...any) ([]ApprovalEvent, error) {
	if s.db == nil {
		return nil, errNilApprovalDB
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ApprovalEvent
	for rows.Next() {
		var (
			ev                          ApprovalEvent
			expiresAt                   sql.NullTime
			permissions, justifications []byte
		)
		if err := rows.Scan(
			&ev.ID, &ev.PluginID, &ev.PermissionsSHA256, &ev.PluginName, &ev.PluginVersion, &ev.Event, &ev.Source, &ev.SignOff,
			&ev.ActorID, &ev.ActorUsername, &ev.CreatedAt, &expiresAt, &ev.Tier, &permissions, &justifications,
		); err != nil {
			return nil, err
		}
		ev.CreatedAt = ev.CreatedAt.UTC()
		ev.ExpiresAt = fromNullTime(expiresAt)
		if err := unmarshalSnapshot(permissions, justifications, &ev.Permissions, &ev.Justifications); err != nil {
			return nil, fmt.Errorf("approval event %q: %w", ev.ID, err)
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *PGApprovalStore) CountEvents(ctx context.Context) (map[string]int, error) {
	if s.db == nil {
		return nil, errNilApprovalDB
	}
	rows, err := s.db.QueryContext(ctx, `SELECT plugin_id, count(*) FROM plugin_approval_events GROUP BY plugin_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var (
			pluginID string
			count    int
		)
		if err := rows.Scan(&pluginID, &count); err != nil {
			return nil, err
		}
		out[pluginID] = count
	}
	return out, rows.Err()
}

func marshalSnapshot(permissions ManifestPermissions, justifications map[string]string) (string, string, error) {
	p, err := json.Marshal(permissions)
	if err != nil {
		return "", "", err
	}
	if justifications == nil {
		justifications = map[string]string{}
	}
	j, err := json.Marshal(justifications)
	if err != nil {
		return "", "", err
	}
	return string(p), string(j), nil
}

func unmarshalSnapshot(permissions, justifications []byte, p *ManifestPermissions, j *map[string]string) error {
	if err := json.Unmarshal(permissions, p); err != nil {
		return err
	}
	return json.Unmarshal(justifications, j)
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.UTC(), Valid: !t.IsZero()}
}

func fromNullTime(t sql.NullTime) time.Time {
	if !t.Valid {
		return time.Time{}
	}
	return t.Time.UTC()
}
