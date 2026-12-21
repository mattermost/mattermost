// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"
)

// LeaseStore defines the backend contract for Gateway-first LeaseService (leases:own).
type LeaseStore interface {
	Acquire(pluginID, key, holderID string, ttl time.Duration) (acquired bool, currentHolder string)
	Renew(pluginID, key, holderID string, ttl time.Duration) (renewed bool, currentHolder string)
	Release(pluginID, key, holderID string)
}

type leaseEntry struct {
	holderID  string
	expiresAt time.Time
}

// LeaseService implements an in-memory LeaseStore for unit tests and single-node fallback.
type LeaseService struct {
	mu     sync.Mutex
	leases map[string]leaseEntry
	nowFn  func() time.Time
}

var _ LeaseStore = (*LeaseService)(nil)

func NewLeaseService() *LeaseService {
	return &LeaseService{
		leases: make(map[string]leaseEntry),
		nowFn:  time.Now,
	}
}

func (l *LeaseService) Acquire(pluginID, key, holderID string, ttl time.Duration) (acquired bool, currentHolder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFn()
	fk := pluginID + ":" + key
	if cur, ok := l.leases[fk]; ok && now.Before(cur.expiresAt) && cur.holderID != holderID {
		return false, cur.holderID
	}
	l.leases[fk] = leaseEntry{holderID: holderID, expiresAt: now.Add(ttl)}
	return true, holderID
}

func (l *LeaseService) Renew(pluginID, key, holderID string, ttl time.Duration) (renewed bool, currentHolder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFn()
	fk := pluginID + ":" + key
	cur, ok := l.leases[fk]
	if !ok || !now.Before(cur.expiresAt) || cur.holderID != holderID {
		if ok && now.Before(cur.expiresAt) {
			return false, cur.holderID
		}
		return false, ""
	}
	l.leases[fk] = leaseEntry{holderID: holderID, expiresAt: now.Add(ttl)}
	return true, holderID
}

func (l *LeaseService) Release(pluginID, key, holderID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fk := pluginID + ":" + key
	if cur, ok := l.leases[fk]; ok && cur.holderID == holderID {
		delete(l.leases, fk)
	}
}

// PGLeaseService backs LeaseStore with a logged PostgreSQL table (plugin_leases) on Core's
// primary DB so leader election survives Core restarts and coordinates across HA Core nodes.
type PGLeaseService struct {
	db *sql.DB
}

var _ LeaseStore = (*PGLeaseService)(nil)

func NewPGLeaseService(primaryDB *sql.DB) *PGLeaseService {
	return &PGLeaseService{db: primaryDB}
}

// EnsurePGLeaseTable creates the plugin_leases table and expiry index.
func EnsurePGLeaseTable(ctx context.Context, primaryDB *sql.DB) error {
	_, err := primaryDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS plugin_leases (
    plugin_id  text        NOT NULL,
    lease_key  text        NOT NULL,
    holder_id  text        NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (plugin_id, lease_key)
);
CREATE INDEX IF NOT EXISTS idx_plugin_leases_exp
    ON plugin_leases (expires_at);
`)
	return err
}

// SweepExpiredPGLeases deletes expired rows from plugin_leases.
func SweepExpiredPGLeases(ctx context.Context, primaryDB *sql.DB) (int64, error) {
	res, err := primaryDB.ExecContext(ctx, `DELETE FROM plugin_leases WHERE expires_at <= now()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (p *PGLeaseService) Acquire(pluginID, key, holderID string, ttl time.Duration) (bool, string) {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var gotHolder string
	err := p.db.QueryRowContext(ctx, `
INSERT INTO plugin_leases (plugin_id, lease_key, holder_id, expires_at)
VALUES ($1, $2, $3, now() + ($4 * interval '1 millisecond'))
ON CONFLICT (plugin_id, lease_key) DO UPDATE
SET holder_id = EXCLUDED.holder_id,
    expires_at = EXCLUDED.expires_at
WHERE plugin_leases.expires_at <= now() OR plugin_leases.holder_id = EXCLUDED.holder_id
RETURNING holder_id
`, pluginID, key, holderID, ttl.Milliseconds()).Scan(&gotHolder)
	if err == nil {
		return true, gotHolder
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, ""
	}
	// Held by another non-expired holder; read current holder for diagnostics.
	var curHolder string
	if selErr := p.db.QueryRowContext(ctx, `
SELECT holder_id FROM plugin_leases
WHERE plugin_id = $1 AND lease_key = $2 AND expires_at > now()
`, pluginID, key).Scan(&curHolder); selErr == nil {
		return false, curHolder
	}
	return false, ""
}

func (p *PGLeaseService) Renew(pluginID, key, holderID string, ttl time.Duration) (bool, string) {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := p.db.ExecContext(ctx, `
UPDATE plugin_leases
SET expires_at = now() + ($4 * interval '1 millisecond')
WHERE plugin_id = $1 AND lease_key = $2 AND holder_id = $3 AND expires_at > now()
`, pluginID, key, holderID, ttl.Milliseconds())
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			return true, holderID
		}
	}
	var curHolder string
	if selErr := p.db.QueryRowContext(ctx, `
SELECT holder_id FROM plugin_leases
WHERE plugin_id = $1 AND lease_key = $2 AND expires_at > now()
`, pluginID, key).Scan(&curHolder); selErr == nil {
		return false, curHolder
	}
	return false, ""
}

func (p *PGLeaseService) Release(pluginID, key, holderID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = p.db.ExecContext(ctx, `
DELETE FROM plugin_leases
WHERE plugin_id = $1 AND lease_key = $2 AND holder_id = $3
`, pluginID, key, holderID)
}
