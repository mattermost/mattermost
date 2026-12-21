// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	DefaultKVListPerPage  = 100
	MaxKVListPerPage      = 1000
	DatabaseTierDurableKV = "durable_kv"
)

var (
	ErrKVNotConfigured = errors.New("contract/kv: durable KV service not configured")
	ErrKVInvalidTTL    = errors.New("contract/kv: negative TTL is invalid")
)

// DurableKVService provides plugin-scoped durable key-value storage with atomic CAS,
// optional TTL (0 = no expiry), and paginated prefix key listing.
// Unlike CacheService (24h LRU), DurableKVService is suitable for encrypted OAuth tokens,
// channel subscriptions, and distributed CAS loops on DatabaseTier == "durable_kv".
type DurableKVService interface {
	Get(ctx context.Context, pgSlug, key string) ([]byte, bool, error)
	Set(ctx context.Context, pgSlug, key string, val []byte, ttl time.Duration) error
	CompareAndSet(ctx context.Context, pgSlug, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error)
	Delete(ctx context.Context, pgSlug, key string) error
	List(ctx context.Context, pgSlug, prefix string, page, perPage int) ([]string, error)
}

type durableKVEntry struct {
	val       []byte
	expiresAt time.Time // zero means durable / no expiry
}

// MemoryDurableKVService is a thread-safe in-memory DurableKVService for unit tests
// and single-node development.
type MemoryDurableKVService struct {
	mu      sync.Mutex
	buckets map[string]map[string]durableKVEntry
	nowFn   func() time.Time
}

func NewMemoryDurableKVService() *MemoryDurableKVService {
	return &MemoryDurableKVService{
		buckets: make(map[string]map[string]durableKVEntry),
		nowFn:   time.Now,
	}
}

func (m *MemoryDurableKVService) SetClock(fn func() time.Time) {
	m.mu.Lock()
	m.nowFn = fn
	m.mu.Unlock()
}

func (m *MemoryDurableKVService) bucketLocked(pgSlug string) map[string]durableKVEntry {
	b, ok := m.buckets[pgSlug]
	if !ok {
		b = make(map[string]durableKVEntry)
		m.buckets[pgSlug] = b
	}
	return b
}

func (m *MemoryDurableKVService) isExpiredLocked(e durableKVEntry, now time.Time) bool {
	return !e.expiresAt.IsZero() && !now.Before(e.expiresAt)
}

func (m *MemoryDurableKVService) Get(_ context.Context, pgSlug, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.buckets[pgSlug]
	if !ok {
		return nil, false, nil
	}
	e, exists := b[key]
	if !exists {
		return nil, false, nil
	}
	if m.isExpiredLocked(e, m.nowFn()) {
		delete(b, key)
		return nil, false, nil
	}
	cp := make([]byte, len(e.val))
	copy(cp, e.val)
	return cp, true, nil
}

func (m *MemoryDurableKVService) Set(_ context.Context, pgSlug, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		return ErrKVInvalidTTL
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.bucketLocked(pgSlug)
	cp := make([]byte, len(val))
	copy(cp, val)
	var exp time.Time
	if ttl > 0 {
		exp = m.nowFn().Add(ttl)
	}
	b[key] = durableKVEntry{val: cp, expiresAt: exp}
	return nil
}

func (m *MemoryDurableKVService) CompareAndSet(_ context.Context, pgSlug, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, ErrKVInvalidTTL
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.nowFn()
	b := m.bucketLocked(pgSlug)

	cur, exists := b[key]
	if exists && m.isExpiredLocked(cur, now) {
		delete(b, key)
		exists = false
	}

	if !hasOld {
		// Expect key to be absent.
		if exists {
			return false, nil
		}
	} else {
		// Expect key to exist and match oldVal byte-for-byte.
		if !exists || !bytes.Equal(cur.val, oldVal) {
			return false, nil
		}
	}

	if deleteOnMatch {
		delete(b, key)
		return true, nil
	}

	cp := make([]byte, len(newVal))
	copy(cp, newVal)
	var exp time.Time
	if ttl > 0 {
		exp = now.Add(ttl)
	}
	b[key] = durableKVEntry{val: cp, expiresAt: exp}
	return true, nil
}

func (m *MemoryDurableKVService) Delete(_ context.Context, pgSlug, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.buckets[pgSlug]; ok {
		delete(b, key)
	}
	return nil
}

func (m *MemoryDurableKVService) List(_ context.Context, pgSlug, prefix string, page, perPage int) ([]string, error) {
	page, perPage = normalizeKVPage(page, perPage)
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.buckets[pgSlug]
	if !ok {
		return []string{}, nil
	}
	now := m.nowFn()
	keys := make([]string, 0, len(b))
	for k, e := range b {
		if m.isExpiredLocked(e, now) {
			delete(b, k)
			continue
		}
		if prefix == "" || strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	start := page * perPage
	if start >= len(keys) {
		return []string{}, nil
	}
	end := start + perPage
	if end > len(keys) {
		end = len(keys)
	}
	out := make([]string, end-start)
	copy(out, keys[start:end])
	return out, nil
}

func normalizeKVPage(page, perPage int) (int, int) {
	if page < 0 {
		page = 0
	}
	if perPage <= 0 {
		perPage = DefaultKVListPerPage
	}
	if perPage > MaxKVListPerPage {
		perPage = MaxKVListPerPage
	}
	return page, perPage
}

// PGDurableKVService backs DurableKVService with a logged PostgreSQL table
// (plugin_durable_kv) on the Core primary DB for plugins selecting DatabaseTier == "durable_kv".
type PGDurableKVService struct {
	db *sql.DB
}

func NewPGDurableKVService(primaryDB *sql.DB) *PGDurableKVService {
	return &PGDurableKVService{db: primaryDB}
}

// EnsurePGDurableKVTable creates the durable plugin KV table and expiry index.
func EnsurePGDurableKVTable(ctx context.Context, primaryDB *sql.DB) error {
	_, err := primaryDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS plugin_durable_kv (
    pg_slug    text        NOT NULL,
    kv_key     text        NOT NULL,
    val        bytea       NOT NULL,
    expires_at timestamptz NULL,
    PRIMARY KEY (pg_slug, kv_key)
);
CREATE INDEX IF NOT EXISTS idx_plugin_durable_kv_exp
    ON plugin_durable_kv (expires_at) WHERE expires_at IS NOT NULL;
`)
	return err
}

// SweepExpiredPGDurableKV removes expired rows from plugin_durable_kv.
func SweepExpiredPGDurableKV(ctx context.Context, primaryDB *sql.DB) (int64, error) {
	res, err := primaryDB.ExecContext(ctx,
		`DELETE FROM plugin_durable_kv WHERE expires_at IS NOT NULL AND expires_at <= now()`,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (p *PGDurableKVService) Get(ctx context.Context, pgSlug, key string) ([]byte, bool, error) {
	var val []byte
	err := p.db.QueryRowContext(ctx, `
SELECT val FROM plugin_durable_kv
WHERE pg_slug = $1 AND kv_key = $2
  AND (expires_at IS NULL OR expires_at > now())
`, pgSlug, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

func (p *PGDurableKVService) Set(ctx context.Context, pgSlug, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		return ErrKVInvalidTTL
	}
	var exp *time.Time
	if ttl > 0 {
		t := time.Now().UTC().Add(ttl)
		exp = &t
	}
	_, err := p.db.ExecContext(ctx, `
INSERT INTO plugin_durable_kv (pg_slug, kv_key, val, expires_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (pg_slug, kv_key) DO UPDATE
SET val = EXCLUDED.val, expires_at = EXCLUDED.expires_at
`, pgSlug, key, val, exp)
	return err
}

func (p *PGDurableKVService) CompareAndSet(ctx context.Context, pgSlug, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, ErrKVInvalidTTL
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// Purge expired row for this key inside the transaction so CAS sees clean state.
	if _, err := tx.ExecContext(ctx, `
DELETE FROM plugin_durable_kv
WHERE pg_slug = $1 AND kv_key = $2 AND expires_at IS NOT NULL AND expires_at <= now()
`, pgSlug, key); err != nil {
		return false, err
	}

	var exp *time.Time
	if ttl > 0 {
		t := time.Now().UTC().Add(ttl)
		exp = &t
	}

	var rows int64
	switch {
	case !hasOld && deleteOnMatch:
		// Expect absent & delete: no-op if absent, fail if present.
		var dummy int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM plugin_durable_kv WHERE pg_slug = $1 AND kv_key = $2`, pgSlug, key).Scan(&dummy)
		if errors.Is(err, sql.ErrNoRows) {
			return true, tx.Commit()
		}
		if err != nil {
			return false, err
		}
		return false, nil
	case !hasOld:
		res, err := tx.ExecContext(ctx, `
INSERT INTO plugin_durable_kv (pg_slug, kv_key, val, expires_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (pg_slug, kv_key) DO NOTHING
`, pgSlug, key, newVal, exp)
		if err != nil {
			return false, err
		}
		rows, _ = res.RowsAffected()
	case deleteOnMatch:
		res, err := tx.ExecContext(ctx, `
DELETE FROM plugin_durable_kv
WHERE pg_slug = $1 AND kv_key = $2 AND val = $3
`, pgSlug, key, oldVal)
		if err != nil {
			return false, err
		}
		rows, _ = res.RowsAffected()
	default:
		res, err := tx.ExecContext(ctx, `
UPDATE plugin_durable_kv
SET val = $4, expires_at = $5
WHERE pg_slug = $1 AND kv_key = $2 AND val = $3
`, pgSlug, key, oldVal, newVal, exp)
		if err != nil {
			return false, err
		}
		rows, _ = res.RowsAffected()
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (p *PGDurableKVService) Delete(ctx context.Context, pgSlug, key string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM plugin_durable_kv WHERE pg_slug = $1 AND kv_key = $2`, pgSlug, key)
	return err
}

func (p *PGDurableKVService) List(ctx context.Context, pgSlug, prefix string, page, perPage int) ([]string, error) {
	page, perPage = normalizeKVPage(page, perPage)
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
	rows, err := p.db.QueryContext(ctx, `
SELECT kv_key FROM plugin_durable_kv
WHERE pg_slug = $1
  AND kv_key LIKE $2 ESCAPE '\'
  AND (expires_at IS NULL OR expires_at > now())
ORDER BY kv_key ASC
LIMIT $3 OFFSET $4
`, pgSlug, escaped, perPage, page*perPage)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
