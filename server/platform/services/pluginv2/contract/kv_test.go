// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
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
	for i := range 5 {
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
	for range 8 {
		wg.Go(func() {
			for range 25 {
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
		})
	}
	wg.Wait()
	finalVal, ok, err := kvLive.Get(ctx, "zoom", "counter")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "200", string(finalVal))
}

func TestKVNeedsNoScopeAndIsPerPlugin(t *testing.T) {
	ctx := context.Background()
	gw := NewScopedGateway(nil, NewConsentEvaluator(), nil, nil)
	gw.SetDurableKV(NewMemoryDurableKVService())
	for _, id := range []string{"plugin-a", "plugin-b"} {
		gw.RegisterGrant(PluginGrant{PluginID: id, Manifest: ManifestPermissions{PluginID: id}})
	}

	require.NoError(t, gw.CallKVSet(ctx, "plugin-a", "a", "k1", []byte("v1"), 0))
	got, found, err := gw.CallKVGet(ctx, "plugin-a", "a", "k1")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []byte("v1"), got)

	_, found, err = gw.CallKVGet(ctx, "plugin-b", "b", "k1")
	require.NoError(t, err)
	require.False(t, found)

	_, _, err = gw.CallKVGet(ctx, "unregistered", "a", "k1")
	require.ErrorIs(t, err, ErrScopeDenied)
	_, _, err = gw.AuthorizeRPC("plugin-a", "CacheGet", "")
	require.ErrorIs(t, err, ErrScopeDenied, "only KV is implicit")
}

func TestDurableKV_PostgresBacked(t *testing.T) {
	db := openTestDB(t)
	applyMigrationFile(t, db, "000045_create_plugin_key_value_store.up.sql")
	applyMigrationFile(t, db, "000073_upgrade_plugin_key_value_store_v6.3.up.sql")

	for name, kv := range map[string]DurableKVService{"postgres": NewPGDurableKVService(db), "memory": NewMemoryDurableKVService()} {
		t.Run(name, func(t *testing.T) { testDurableKV(t, kv) })
	}
}

func testDurableKV(t *testing.T, kv DurableKVService) {
	const id = "com.example.kv"
	ctx := t.Context()
	cas := func(key string, hasOld bool, old string, deleteOnMatch bool, next string, ttl time.Duration) bool {
		t.Helper()
		swapped, err := kv.CompareAndSet(ctx, id, key, hasOld, []byte(old), deleteOnMatch, []byte(next), ttl)
		require.NoError(t, err)
		return swapped
	}
	requireValue := func(key, want string) {
		t.Helper()
		val, found, err := kv.Get(ctx, id, key)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, want, string(val))
	}
	requireAbsent := func(key string) {
		t.Helper()
		_, found, err := kv.Get(ctx, id, key)
		require.NoError(t, err)
		require.False(t, found)
	}

	require.True(t, cas("k", false, "", false, "1", 0))
	require.False(t, cas("k", false, "", false, "2", 0))
	require.False(t, cas("k", true, "2", false, "3", 0))
	require.True(t, cas("k", true, "1", false, "2", 0))
	require.False(t, cas("k", false, "", true, "", 0), "expected no key")
	require.False(t, cas("k", true, "1", true, "", 0))
	requireValue("k", "2")
	require.True(t, cas("k", true, "2", true, "", 0))
	requireAbsent("k")
	require.True(t, cas("k", false, "", true, "", 0))

	// An empty value is a value.
	require.NoError(t, kv.Set(ctx, id, "empty", nil, 0))
	requireValue("empty", "")
	require.True(t, cas("empty", true, "", true, "", 0))

	const short = 50 * time.Millisecond
	for _, key := range []string{"set", "create", "replace", "delete", "update"} {
		require.NoError(t, kv.Set(ctx, id, key, []byte("old"), short))
	}
	require.NoError(t, kv.Set(ctx, id, "forever", []byte("old"), short))
	require.NoError(t, kv.Set(ctx, id, "forever", []byte("new"), 0))
	require.NoError(t, kv.Set(ctx, id, "hour", []byte("x"), time.Hour))
	require.True(t, cas("cas", false, "", false, "x", short))
	time.Sleep(2 * short)
	requireAbsent("set")
	requireAbsent("cas")
	requireValue("forever", "new")
	requireValue("hour", "x")
	require.False(t, cas("update", true, "old", false, "new", 0), "an expired value does not match")
	require.False(t, cas("delete", true, "old", true, "", 0))
	require.True(t, cas("replace", false, "", true, "", 0))
	require.True(t, cas("create", false, "", false, "new", 0))
	keys, err := kv.List(ctx, id, "", 0, 10)
	require.NoError(t, err)
	require.Equal(t, []string{"create", "forever", "hour"}, keys)

	for _, key := range []string{"a_1", "a_2", "ab3", "a%4", `a\5`} {
		require.NoError(t, kv.Set(ctx, id, key, []byte("x"), 0))
	}
	for prefix, want := range map[string][]string{"a_": {"a_1", "a_2"}, "a%": {"a%4"}, `a\`: {`a\5`}} {
		keys, err = kv.List(ctx, id, prefix, 0, 10)
		require.NoError(t, err)
		require.Equal(t, want, keys)
	}

	longest := strings.Repeat("é", model.KeyValueKeyMaxRunes)
	require.NoError(t, kv.Set(ctx, id, longest, []byte("x"), 0))
	requireValue(longest, "x")
	for _, key := range []string{"", longest + "x"} {
		require.ErrorIs(t, kv.Set(ctx, id, key, []byte("x"), 0), ErrKVInvalidKey)
		_, err = kv.CompareAndSet(ctx, id, key, false, nil, false, []byte("x"), 0)
		require.ErrorIs(t, err, ErrKVInvalidKey)
	}
	require.ErrorIs(t, kv.Set(ctx, id, "k", nil, -1), ErrKVInvalidTTL)
}
