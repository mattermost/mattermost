// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	MaxCacheTTL            = 24 * time.Hour
	DefaultMaxKeysPerPlug  = 10_000
	DefaultMaxBytesPerPlug = 32 * 1024 * 1024 // 32 MiB (S8)
)

var (
	ErrCacheTTLExceeded   = errors.New("contract/cache: ttl exceeds 24h maximum")
	ErrCacheQuotaExceeded = errors.New("contract/cache: per-plugin key or byte quota exceeded")
)

// CacheService implements Gateway-first CacheService (cache:own) with per-plugin quotas
// (10,000 keys, 32 MiB), cluster-bus Delete invalidation on LRU, and IncrWithTTL parity
// across Redis/Valkey and the Postgres UNLOGGED primary-only counter table (S8).
type CacheService interface {
	Get(ctx context.Context, pgSlug, key string) ([]byte, bool, error)
	Set(ctx context.Context, pgSlug, key string, val []byte, ttl time.Duration) error
	Delete(ctx context.Context, pgSlug, key string) error
	IncrWithTTL(ctx context.Context, pgSlug, key string, delta int64, ttl time.Duration) (int64, error)
}

type lruEntry struct {
	val       []byte
	expiresAt time.Time
}

type pluginCacheBucket struct {
	items      map[string]lruEntry
	totalBytes int64
}

// LRUCacheService implements CacheService for CacheType == "lru" (bare Linux / airgap):
// bounded per-plugin LRU slices + cluster-bus Delete fan-out + optional Postgres UNLOGGED
// primary-only IncrWithTTL counter table.
type LRUCacheService struct {
	maxKeys   int
	maxBytes  int64
	onDelete  func(pgSlug, key string) // Cluster-bus Delete invalidation callback.
	pgPrimary *sql.DB                  // Primary DB only for UNLOGGED IncrWithTTL fallback.

	mu      sync.Mutex
	buckets map[string]*pluginCacheBucket
	nowFn   func() time.Time
}

func NewLRUCacheService(maxKeys int, maxBytes int64, pgPrimary *sql.DB, onDelete func(pgSlug, key string)) *LRUCacheService {
	if maxKeys <= 0 {
		maxKeys = DefaultMaxKeysPerPlug
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytesPerPlug
	}
	return &LRUCacheService{
		maxKeys:   maxKeys,
		maxBytes:  maxBytes,
		onDelete:  onDelete,
		pgPrimary: pgPrimary,
		buckets:   make(map[string]*pluginCacheBucket),
		nowFn:     time.Now,
	}
}

// EnsurePGCounterTable creates the UNLOGGED indexed Postgres counter table on the primary DB.
func EnsurePGCounterTable(ctx context.Context, primaryDB *sql.DB) error {
	_, err := primaryDB.ExecContext(ctx, `
CREATE UNLOGGED TABLE IF NOT EXISTS plugin_cache_counters (
    pg_slug    text        NOT NULL,
    cache_key  text        NOT NULL,
    val        bigint      NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (pg_slug, cache_key)
);
CREATE INDEX IF NOT EXISTS idx_plugin_cache_counters_exp ON plugin_cache_counters (expires_at);
`)
	return err
}

// SweepExpiredPGCounters prunes expired rows from the UNLOGGED counter table.
func SweepExpiredPGCounters(ctx context.Context, primaryDB *sql.DB) (int64, error) {
	res, err := primaryDB.ExecContext(ctx, `DELETE FROM plugin_cache_counters WHERE expires_at <= now()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (c *LRUCacheService) bucketLocked(pgSlug string) *pluginCacheBucket {
	b, ok := c.buckets[pgSlug]
	if !ok {
		b = &pluginCacheBucket{items: make(map[string]lruEntry)}
		c.buckets[pgSlug] = b
	}
	return b
}

func (c *LRUCacheService) Get(_ context.Context, pgSlug, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.buckets[pgSlug]
	if !ok {
		return nil, false, nil
	}
	ent, exists := b.items[key]
	if !exists {
		return nil, false, nil
	}
	if !ent.expiresAt.IsZero() && !c.nowFn().Before(ent.expiresAt) {
		b.totalBytes -= int64(len(ent.val))
		delete(b.items, key)
		return nil, false, nil
	}
	out := make([]byte, len(ent.val))
	copy(out, ent.val)
	return out, true, nil
}

func (c *LRUCacheService) Set(_ context.Context, pgSlug, key string, val []byte, ttl time.Duration) error {
	if ttl > MaxCacheTTL {
		return ErrCacheTTLExceeded
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.bucketLocked(pgSlug)
	now := c.nowFn()

	// Evict expired entries first before checking quotas.
	for k, e := range b.items {
		if !e.expiresAt.IsZero() && !now.Before(e.expiresAt) {
			b.totalBytes -= int64(len(e.val))
			delete(b.items, k)
		}
	}

	var prevBytes int64
	_, updating := b.items[key]
	if updating {
		prevBytes = int64(len(b.items[key].val))
	}
	newBytes := b.totalBytes - prevBytes + int64(len(val))
	newKeys := len(b.items)
	if !updating {
		newKeys++
	}
	if newKeys > c.maxKeys || newBytes > c.maxBytes {
		return ErrCacheQuotaExceeded
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	var exp time.Time
	if ttl > 0 {
		exp = now.Add(ttl)
	}
	b.items[key] = lruEntry{val: cp, expiresAt: exp}
	b.totalBytes = newBytes
	return nil
}

func (c *LRUCacheService) Delete(_ context.Context, pgSlug, key string) error {
	c.DeleteLocal(pgSlug, key)
	if c.onDelete != nil {
		c.onDelete(pgSlug, key)
	}
	return nil
}

// DeleteLocal removes the entry on this node (called by cluster-bus invalidation handler).
func (c *LRUCacheService) DeleteLocal(pgSlug, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if b, ok := c.buckets[pgSlug]; ok {
		if ent, exists := b.items[key]; exists {
			b.totalBytes -= int64(len(ent.val))
			delete(b.items, key)
		}
	}
}

func (c *LRUCacheService) IncrWithTTL(ctx context.Context, pgSlug, key string, delta int64, ttl time.Duration) (int64, error) {
	if ttl <= 0 || ttl > MaxCacheTTL {
		return 0, ErrCacheTTLExceeded
	}
	if c.pgPrimary != nil {
		var newVal int64
		err := c.pgPrimary.QueryRowContext(ctx, `
INSERT INTO plugin_cache_counters (pg_slug, cache_key, val, expires_at)
VALUES ($1, $2, $3, now() + ($4 * interval '1 millisecond'))
ON CONFLICT (pg_slug, cache_key) DO UPDATE
SET val = CASE
            WHEN plugin_cache_counters.expires_at <= now() THEN EXCLUDED.val
            ELSE plugin_cache_counters.val + EXCLUDED.val
          END,
    expires_at = CASE
            WHEN plugin_cache_counters.expires_at <= now() THEN EXCLUDED.expires_at
            ELSE plugin_cache_counters.expires_at
          END
RETURNING val`, pgSlug, key, delta, ttl.Milliseconds()).Scan(&newVal)
		return newVal, err
	}

	// Pure in-memory fallback when no primary DB is attached.
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.bucketLocked(pgSlug)
	now := c.nowFn()
	var cur int64
	exp := now.Add(ttl)
	if ent, ok := b.items[key]; ok && (ent.expiresAt.IsZero() || now.Before(ent.expiresAt)) {
		cur, _ = strconv.ParseInt(string(ent.val), 10, 64)
		exp = ent.expiresAt
	}
	next := cur + delta
	b.items[key] = lruEntry{val: []byte(strconv.FormatInt(next, 10)), expiresAt: exp}
	return next, nil
}

// RedisCacheService backs CacheService against Redis/Valkey under <prefix>:plug:<pgslug>:<key>
// using a lightweight zero-dependency RESP2 client.
type RedisCacheService struct {
	addr   string
	prefix string
}

func NewRedisCacheService(addr, prefix string) *RedisCacheService {
	if prefix == "" {
		prefix = "mm"
	}
	return &RedisCacheService{addr: addr, prefix: prefix}
}

func (r *RedisCacheService) fullKey(pgSlug, key string) string {
	return fmt.Sprintf("%s:plug:%s:%s", r.prefix, pgSlug, key)
}

func (r *RedisCacheService) doRESP(ctx context.Context, args ...string) (string, bool, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return "", false, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&sb, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(sb.String())); err != nil {
		return "", false, err
	}
	rd := bufio.NewReader(conn)
	line, err := rd.ReadString('\n')
	if err != nil {
		return "", false, err
	}
	line = strings.TrimRight(line, "\r\n")
	if len(line) == 0 {
		return "", false, errors.New("empty redis reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], true, nil
	case '-':
		return "", false, errors.New("redis error: " + line[1:])
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", false, nil
		}
		buf := make([]byte, n+2)
		if _, err := rd.Read(buf); err != nil {
			return "", false, err
		}
		return string(buf[:n]), true, nil
	default:
		return line, true, nil
	}
}

func (r *RedisCacheService) Get(ctx context.Context, pgSlug, key string) ([]byte, bool, error) {
	v, ok, err := r.doRESP(ctx, "GET", r.fullKey(pgSlug, key))
	if err != nil || !ok {
		return nil, false, err
	}
	return []byte(v), true, nil
}

func (r *RedisCacheService) Set(ctx context.Context, pgSlug, key string, val []byte, ttl time.Duration) error {
	if ttl > MaxCacheTTL {
		return ErrCacheTTLExceeded
	}
	if ttl > 0 {
		_, _, err := r.doRESP(ctx, "SET", r.fullKey(pgSlug, key), string(val), "PX", strconv.FormatInt(ttl.Milliseconds(), 10))
		return err
	}
	_, _, err := r.doRESP(ctx, "SET", r.fullKey(pgSlug, key), string(val))
	return err
}

func (r *RedisCacheService) Delete(ctx context.Context, pgSlug, key string) error {
	_, _, err := r.doRESP(ctx, "DEL", r.fullKey(pgSlug, key))
	return err
}

// IncrWithTTL executes an atomic Lua script on Redis/Valkey so first increment sets PX TTL
// and subsequent increments within the window preserve the window's remaining TTL — matching
// the Postgres UNLOGGED counter table semantics identically (GC5 #5).
func (r *RedisCacheService) IncrWithTTL(ctx context.Context, pgSlug, key string, delta int64, ttl time.Duration) (int64, error) {
	if ttl <= 0 || ttl > MaxCacheTTL {
		return 0, ErrCacheTTLExceeded
	}
	const script = `local v = redis.call('INCRBY', KEYS[1], ARGV[1]); if redis.call('PTTL', KEYS[1]) < 0 then redis.call('PEXPIRE', KEYS[1], ARGV[2]); end; return v`
	out, _, err := r.doRESP(ctx, "EVAL", script, "1", r.fullKey(pgSlug, key), strconv.FormatInt(delta, 10), strconv.FormatInt(ttl.Milliseconds(), 10))
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(out, 10, 64)
}
