// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	DefaultKVListPerPage = 100
	MaxKVListPerPage     = 1000
)

var (
	ErrKVNotConfigured = errors.New("contract/kv: durable KV service not configured")
	ErrKVInvalidTTL    = errors.New("contract/kv: negative TTL is invalid")
	ErrKVInvalidKey    = fmt.Errorf("contract/kv: a key must have 1 to %d characters", model.KeyValueKeyMaxRunes)
)

func checkKVWrite(key string, ttl time.Duration) error {
	if key == "" || utf8.RuneCountInString(key) > model.KeyValueKeyMaxRunes {
		return ErrKVInvalidKey
	}
	if ttl < 0 {
		return ErrKVInvalidTTL
	}
	return nil
}

// DurableKVService provides plugin-scoped durable key-value storage with atomic CAS,
// optional TTL (0 = no expiry), and paginated prefix key listing.
// Unlike CacheService (24h LRU), DurableKVService is suitable for encrypted OAuth tokens,
// channel subscriptions, and distributed CAS loops.
type DurableKVService interface {
	Get(ctx context.Context, pluginID, key string) ([]byte, bool, error)
	Set(ctx context.Context, pluginID, key string, val []byte, ttl time.Duration) error
	CompareAndSet(ctx context.Context, pluginID, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error)
	Delete(ctx context.Context, pluginID, key string) error
	List(ctx context.Context, pluginID, prefix string, page, perPage int) ([]string, error)
}

type durableKVEntry struct {
	val       []byte
	expiresAt time.Time // zero means durable / no expiry
}

func newDurableKVEntry(val []byte, now time.Time, ttl time.Duration) durableKVEntry {
	e := durableKVEntry{val: make([]byte, len(val))}
	copy(e.val, val)
	if ttl > 0 {
		e.expiresAt = now.Add(ttl)
	}
	return e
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

func (m *MemoryDurableKVService) bucketLocked(pluginID string) map[string]durableKVEntry {
	b, ok := m.buckets[pluginID]
	if !ok {
		b = make(map[string]durableKVEntry)
		m.buckets[pluginID] = b
	}
	return b
}

func (m *MemoryDurableKVService) isExpiredLocked(e durableKVEntry, now time.Time) bool {
	return !e.expiresAt.IsZero() && !now.Before(e.expiresAt)
}

func (m *MemoryDurableKVService) Get(_ context.Context, pluginID, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.buckets[pluginID]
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

func (m *MemoryDurableKVService) Set(_ context.Context, pluginID, key string, val []byte, ttl time.Duration) error {
	if err := checkKVWrite(key, ttl); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bucketLocked(pluginID)[key] = newDurableKVEntry(val, m.nowFn(), ttl)
	return nil
}

func (m *MemoryDurableKVService) CompareAndSet(_ context.Context, pluginID, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error) {
	if err := checkKVWrite(key, ttl); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.nowFn()
	b := m.bucketLocked(pluginID)

	cur, exists := b[key]
	if exists && m.isExpiredLocked(cur, now) {
		delete(b, key)
		exists = false
	}

	if !hasOld && exists {
		return false, nil
	}
	if hasOld && (!exists || !bytes.Equal(cur.val, oldVal)) {
		return false, nil
	}

	if deleteOnMatch {
		delete(b, key)
		return true, nil
	}

	b[key] = newDurableKVEntry(newVal, now, ttl)
	return true, nil
}

func (m *MemoryDurableKVService) Delete(_ context.Context, pluginID, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.buckets[pluginID]; ok {
		delete(b, key)
	}
	return nil
}

func (m *MemoryDurableKVService) List(_ context.Context, pluginID, prefix string, page, perPage int) ([]string, error) {
	page, perPage = normalizeKVPage(page, perPage)
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.buckets[pluginID]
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
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	start := page * perPage
	if start >= len(keys) {
		return []string{}, nil
	}
	end := min(start+perPage, len(keys))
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

// PGDurableKVService keeps the keys in PluginKeyValueStore, the table of the v1 API, so that a plugin
// finds its data again when it moves from v1 to v2 or back. The rows must be the ones that
// SqlPluginStore and PlatformService would read and write.
type PGDurableKVService struct {
	db *sql.DB
}

func NewPGDurableKVService(primaryDB *sql.DB) *PGDurableKVService {
	return &PGDurableKVService{db: primaryDB}
}

// kvLive is the condition for a row that has not expired at $1.
const kvLive = `(expireat = 0 OR expireat > $1)`

func kvExpireAt(now int64, ttl time.Duration) int64 {
	if ttl == 0 {
		return 0
	}
	return now + ttl.Milliseconds()
}

// hashedKVKey is how Mattermost stored a key before 5.6. The v1 API still finds such a row, and
// removes it when it writes the key.
func hashedKVKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// kvValue keeps an empty value from becoming NULL.
func kvValue(val []byte) []byte {
	if val == nil {
		return []byte{}
	}
	return val
}

func (p *PGDurableKVService) Get(ctx context.Context, pluginID, key string) ([]byte, bool, error) {
	var val []byte
	err := p.db.QueryRowContext(ctx, `
SELECT pvalue FROM pluginkeyvaluestore
WHERE `+kvLive+` AND pluginid = $2 AND pkey IN ($3, $4)
ORDER BY pkey = $3 DESC LIMIT 1
`, model.GetMillis(), pluginID, key, hashedKVKey(key)).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return val, true, nil
}

func (p *PGDurableKVService) Set(ctx context.Context, pluginID, key string, val []byte, ttl time.Duration) error {
	if err := checkKVWrite(key, ttl); err != nil {
		return err
	}
	_, err := p.db.ExecContext(ctx, `
WITH hashed AS (DELETE FROM pluginkeyvaluestore WHERE pluginid = $1 AND pkey = $5)
INSERT INTO pluginkeyvaluestore (pluginid, pkey, pvalue, expireat)
VALUES ($1, $2, $3, $4)
ON CONFLICT (pluginid, pkey) DO UPDATE
SET pvalue = EXCLUDED.pvalue, expireat = EXCLUDED.expireat
`, pluginID, key, kvValue(val), kvExpireAt(model.GetMillis(), ttl), hashedKVKey(key))
	return err
}

func (p *PGDurableKVService) CompareAndSet(ctx context.Context, pluginID, key string, hasOld bool, oldVal []byte, deleteOnMatch bool, newVal []byte, ttl time.Duration) (bool, error) {
	if err := checkKVWrite(key, ttl); err != nil {
		return false, err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	// Afterwards, a row for the key has not expired and does not have the hashed name.
	now := model.GetMillis()
	if _, err := tx.ExecContext(ctx, `
DELETE FROM pluginkeyvaluestore
WHERE NOT `+kvLive+` AND pluginid = $2 AND pkey IN ($3, $4)
`, now, pluginID, key, hashedKVKey(key)); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
WITH hashed AS (DELETE FROM pluginkeyvaluestore WHERE pluginid = $1 AND pkey = $3 RETURNING pvalue, expireat)
INSERT INTO pluginkeyvaluestore (pluginid, pkey, pvalue, expireat)
SELECT $1, $2, pvalue, expireat FROM hashed
ON CONFLICT (pluginid, pkey) DO NOTHING
`, pluginID, key, hashedKVKey(key)); err != nil {
		return false, err
	}

	exp := kvExpireAt(now, ttl)
	var res sql.Result
	switch {
	case !hasOld && deleteOnMatch:
		// Expect absent & delete: no-op if absent, fail if present.
		var exists bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pluginkeyvaluestore WHERE pluginid = $1 AND pkey = $2)`, pluginID, key).Scan(&exists)
		if err != nil {
			return false, err
		}
		return !exists, tx.Commit()
	case !hasOld:
		res, err = tx.ExecContext(ctx, `
INSERT INTO pluginkeyvaluestore (pluginid, pkey, pvalue, expireat)
VALUES ($1, $2, $3, $4)
ON CONFLICT (pluginid, pkey) DO NOTHING
`, pluginID, key, kvValue(newVal), exp)
	case deleteOnMatch:
		res, err = tx.ExecContext(ctx, `
DELETE FROM pluginkeyvaluestore
WHERE pluginid = $1 AND pkey = $2 AND pvalue = $3
`, pluginID, key, kvValue(oldVal))
	default:
		res, err = tx.ExecContext(ctx, `
UPDATE pluginkeyvaluestore
SET pvalue = $4, expireat = $5
WHERE pluginid = $1 AND pkey = $2 AND pvalue = $3
`, pluginID, key, kvValue(oldVal), kvValue(newVal), exp)
	}
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (p *PGDurableKVService) Delete(ctx context.Context, pluginID, key string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM pluginkeyvaluestore WHERE pluginid = $1 AND pkey IN ($2, $3)`, pluginID, key, hashedKVKey(key))
	return err
}

func (p *PGDurableKVService) List(ctx context.Context, pluginID, prefix string, page, perPage int) ([]string, error) {
	page, perPage = normalizeKVPage(page, perPage)
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
	rows, err := p.db.QueryContext(ctx, `
SELECT pkey FROM pluginkeyvaluestore
WHERE `+kvLive+` AND pluginid = $2 AND pkey LIKE $3 ESCAPE '\'
ORDER BY pkey ASC
LIMIT $4 OFFSET $5
`, model.GetMillis(), pluginID, escaped, perPage, page*perPage)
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
