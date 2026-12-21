// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestDurableKV_MemoryCAS_TTL_Pagination_AndScope(t *testing.T) {
	kv := NewMemoryDurableKVService()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	kv.SetClock(func() time.Time { return now })

	ctx := context.Background()

	// 1. Durable storage (ttl == 0 survives > 24h, unlike CacheService).
	require.NoError(t, kv.Set(ctx, "github", "u1_githubtoken", []byte("enc-oauth-tok"), 0))
	now = now.Add(72 * time.Hour)
	val, found, err := kv.Get(ctx, "github", "u1_githubtoken")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []byte("enc-oauth-tok"), val)

	// 2. TTL expiry (e.g. OAuth CSRF state).
	require.NoError(t, kv.Set(ctx, "github", "oauth_state_1", []byte("nonce"), 5*time.Minute))
	_, found, err = kv.Get(ctx, "github", "oauth_state_1")
	require.NoError(t, err)
	require.True(t, found)

	now = now.Add(6 * time.Minute)
	_, found, err = kv.Get(ctx, "github", "oauth_state_1")
	require.NoError(t, err)
	require.False(t, found, "expired KV key must not be returned")

	// 3. Atomic CAS: create-if-absent, update-on-match, reject-on-mismatch, delete-on-match.
	swapped, err := kv.CompareAndSet(ctx, "zoom", "sub_idx", false, nil, false, []byte("v1"), 0)
	require.NoError(t, err)
	require.True(t, swapped)

	swapped, err = kv.CompareAndSet(ctx, "zoom", "sub_idx", false, nil, false, []byte("v2"), 0)
	require.NoError(t, err)
	require.False(t, swapped, "create-if-absent must fail when key exists")

	swapped, err = kv.CompareAndSet(ctx, "zoom", "sub_idx", true, []byte("wrong"), false, []byte("v2"), 0)
	require.NoError(t, err)
	require.False(t, swapped)

	swapped, err = kv.CompareAndSet(ctx, "zoom", "sub_idx", true, []byte("v1"), false, []byte("v2"), 0)
	require.NoError(t, err)
	require.True(t, swapped)

	swapped, err = kv.CompareAndSet(ctx, "zoom", "sub_idx", true, []byte("v2"), true, nil, 0)
	require.NoError(t, err)
	require.True(t, swapped)
	_, found, err = kv.Get(ctx, "zoom", "sub_idx")
	require.NoError(t, err)
	require.False(t, found)

	// 4. Prefix listing with deterministic pagination and plugin namespace isolation.
	for i := 0; i < 5; i++ {
		require.NoError(t, kv.Set(ctx, "boards", fmt.Sprintf("notify_card_%02d", i), []byte("x"), 0))
	}
	require.NoError(t, kv.Set(ctx, "boards", "other_key", []byte("y"), 0))
	require.NoError(t, kv.Set(ctx, "zoom", "notify_card_99", []byte("z"), 0))

	p0, err := kv.List(ctx, "boards", "notify_card_", 0, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"notify_card_00", "notify_card_01"}, p0)

	p1, err := kv.List(ctx, "boards", "notify_card_", 1, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"notify_card_02", "notify_card_03"}, p1)

	p2, err := kv.List(ctx, "boards", "notify_card_", 2, 2)
	require.NoError(t, err)
	require.Equal(t, []string{"notify_card_04"}, p2)

	p3, err := kv.List(ctx, "boards", "notify_card_", 3, 2)
	require.NoError(t, err)
	require.Empty(t, p3)

	// 5. Concurrent CAS loop under -race (8 goroutines x 25 increments = 200).
	kvLive := NewMemoryDurableKVService()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				for {
					cur, ok, getErr := kvLive.Get(ctx, "zoom", "counter")
					require.NoError(t, getErr)
					n := 0
					if ok {
						n, _ = strconv.Atoi(string(cur))
					}
					next := []byte(strconv.Itoa(n + 1))
					sw, casErr := kvLive.CompareAndSet(ctx, "zoom", "counter", ok, cur, false, next, 0)
					require.NoError(t, casErr)
					if sw {
						break
					}
				}
			}
		}()
	}
	wg.Wait()
	finalVal, ok, err := kvLive.Get(ctx, "zoom", "counter")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "200", string(finalVal))

	// 6. ScopedGateway kv:own enforcement + DatabaseTier == "durable_kv" tier model.
	manifest := ManifestPermissions{
		PluginID:       "com.mattermost.zoom",
		Scopes:         []string{"kv:own"},
		DatabaseTier:   DatabaseTierDurableKV,
		IsolationLevel: IsolationNone,
	}
	require.Equal(t, TierStandard, ClassifyRiskTier(manifest))

	gw := NewScopedGateway(nil, NewConsentEvaluator(), nil, nil)
	gw.SetDurableKV(kvLive)
	gw.RegisterGrant(PluginGrant{
		PluginID: manifest.PluginID,
		Scopes:   map[string]struct{}{"kv:own": {}},
		Manifest: manifest,
	})
	require.NoError(t, gw.CallKVSet(ctx, manifest.PluginID, "zoom", "k1", []byte("v1"), 0))
	got, found, err := gw.CallKVGet(ctx, manifest.PluginID, "zoom", "k1")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []byte("v1"), got)
}

func TestDurableKV_PostgresBacked(t *testing.T) {
	pgDSN := "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"
	db, err := sql.Open("postgres", pgDSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}

	ctx := context.Background()
	applyMigrationFile(t, db, "000251_create_plugin_durable_kv.up.sql")

	pgKV := NewPGDurableKVService(db)
	slug := "kvtest_" + time.Now().Format("150405000000")

	require.NoError(t, pgKV.Set(ctx, slug, "tok_a", []byte("secret-a"), 0))
	require.NoError(t, pgKV.Set(ctx, slug, "tok_b", []byte("secret-b"), 0))
	require.NoError(t, pgKV.Set(ctx, slug, "tok_exp", []byte("gone"), 100*time.Millisecond))

	val, found, err := pgKV.Get(ctx, slug, "tok_a")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []byte("secret-a"), val)

	sw, err := pgKV.CompareAndSet(ctx, slug, "tok_a", true, []byte("secret-a"), false, []byte("secret-a2"), 0)
	require.NoError(t, err)
	require.True(t, sw)

	sw, err = pgKV.CompareAndSet(ctx, slug, "tok_a", true, []byte("secret-a"), false, []byte("secret-a3"), 0)
	require.NoError(t, err)
	require.False(t, sw)

	time.Sleep(150 * time.Millisecond)
	_, found, err = pgKV.Get(ctx, slug, "tok_exp")
	require.NoError(t, err)
	require.False(t, found)

	keys, err := pgKV.List(ctx, slug, "tok_", 0, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"tok_a", "tok_b"}, keys)

	require.NoError(t, pgKV.Delete(ctx, slug, "tok_a"))
	require.NoError(t, pgKV.Delete(ctx, slug, "tok_b"))
	_, err = SweepExpiredPGDurableKV(ctx, db)
	require.NoError(t, err)
}
