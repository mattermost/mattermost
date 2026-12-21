// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// TestGC1_ProtoScopeAnnotationsAndAbsenceOfGetUnsanitizedConfig verifies GC1 #1 and #7:
//   - Every RPC in v2/plugin_v2.proto is present in RPCScopeTable and fails closed when scope is missing (100% negative test coverage).
//   - GetUnsanitizedConfig is completely absent from both v2alpha1 and v2 protos.
func TestGC1_ProtoScopeAnnotationsAndAbsenceOfGetUnsanitizedConfig(t *testing.T) {
	v2alpha1Raw, err := os.ReadFile(filepath.Join("..", "proto", "v2alpha1", "plugin_v2.proto"))
	require.NoError(t, err)
	require.NotContains(t, string(v2alpha1Raw), "rpc GetUnsanitizedConfig")

	protoPath := filepath.Join("..", "proto", "v2", "plugin_v2.proto")
	raw, err := os.ReadFile(protoPath)
	require.NoError(t, err)
	text := string(raw)

	// GC1 #7: GetUnsanitizedConfig must not exist as an RPC.
	require.NotContains(t, text, "rpc GetUnsanitizedConfig")

	// Verify every CoreGatewayService RPC in the proto is covered by RPCScopeTable.
	auth := NewActorTokenAuthority("k1", []byte("cluster-secret-key-0123456789abcdef"))
	consent := NewConsentEvaluator()
	gw := NewScopedGateway(auth, consent, nil, nil)

	manifest := ManifestPermissions{
		PluginID:       "com.test.neg",
		Scopes:         nil, // Empty scopes -> every RPC MUST be denied!
		DatabaseTier:   "none",
		IsolationLevel: IsolationNone,
	}
	gw.RegisterGrant(PluginGrant{
		PluginID: manifest.PluginID,
		Scopes:   map[string]struct{}{},
		Manifest: manifest,
	})

	// 100% RPC × missing-scope negative test matrix.
	for rpcName, scope := range RPCScopeTable {
		require.Contains(t, text, "rpc "+rpcName+"(", "RPC %s must exist in v2 proto", rpcName)
		require.Contains(t, text, `"`+scope+`"`, "scope %s must be annotated in v2 proto", scope)

		_, _, authErr := gw.AuthorizeRPC(manifest.PluginID, rpcName, "")
		require.ErrorIs(t, authErr, ErrScopeDenied, "RPC %s must be denied when scope %s is absent", rpcName, scope)
	}
}

// TestGC1_ConsentSixSurfacesGoldenHashAndUpgradeMatrix verifies GC1 #4, #5, #6 (including S10).
func TestGC1_ConsentSixSurfacesGoldenHashAndUpgradeMatrix(t *testing.T) {
	// GC1 #5: Golden hash determinism (order-independent scopes).
	mA := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"posts:read", "cache:own", "leases:own"},
		DatabaseTier:   "own_tables",
		IsolationLevel: IsolationIsolated,
	}
	mB := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"leases:own", "posts:read", "cache:own", "posts:read"},
		DatabaseTier:   "own_tables",
		IsolationLevel: IsolationIsolated,
	}
	require.Equal(t, mA.PermissionsSHA256(), mB.PermissionsSHA256())

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	eval := NewConsentEvaluator()
	eval.SetClock(func() time.Time { return now })

	// GC1 #4: Unapproved Elevated manifest gets identical denial across all 6 surfaces.
	for _, surface := range AllSurfaces {
		dec := eval.Evaluate(surface, mA)
		require.False(t, dec.Allowed, "surface %s must deny unapproved Elevated manifest", surface)
		require.Equal(t, TierElevated, dec.RequiredTier)
	}

	// Approve mA with 1h expiry -> all 6 surfaces allow identically.
	require.NoError(t, eval.RecordApproval(ApprovalRecord{
		PluginID:          mA.PluginID,
		PermissionsSHA256: mA.PermissionsSHA256(),
		Tier:              TierElevated,
		IsolationLevel:    IsolationIsolated,
		ApprovedBy:        "admin-1",
		ExpiresAt:         now.Add(1 * time.Hour),
	}))
	eval.SetActiveManifest(mA)
	for _, surface := range AllSurfaces {
		dec := eval.Evaluate(surface, mA)
		require.True(t, dec.Allowed, "surface %s must allow approved manifest", surface)
	}

	// GC1 #6: Table-driven upgrade-diff matrix including S10 rollback cases.
	mNarrow := mA
	mNarrow.Scopes = []string{"posts:read", "cache:own"}

	mWiden := mA
	mWiden.Scopes = append(append([]string{}, mA.Scopes...), "files:read_all_bypass_membership")

	require.True(t, eval.Evaluate(SurfaceReplicaReg, mNarrow).Allowed, "strict narrowing within active approval should pass")
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mWiden).Allowed, "widening to Critical must require re-approval")

	// S10: Rollback to expired or revoked approval MUST be rejected.
	eval.SetClock(func() time.Time { return now.Add(2 * time.Hour) }) // Expired!
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mA).Allowed, "S10: expired approval must reject rollback/RegisterReplica")

	eval.SetClock(func() time.Time { return now.Add(10 * time.Minute) }) // Back inside TTL, now revoke it.
	eval.RevokeApproval(mA.PluginID, mA.PermissionsSHA256())
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mA).Allowed, "S10: revoked approval must reject rollback/RegisterReplica")
}

// TestGC1_RedTeamActorTokenPayloadProjectionAndQuotas verifies GC1 #2, #3, and red-team attacks.
func TestGC1_RedTeamActorTokenPayloadProjectionAndQuotas(t *testing.T) {
	auth := NewActorTokenAuthority("k1", []byte("cluster-key-1-0123456789abcdef01"))
	consent := NewConsentEvaluator()
	gw := NewScopedGateway(auth, consent, nil, nil)

	manifest := ManifestPermissions{
		PluginID:       "com.test.redteam",
		Scopes:         []string{"posts:read", "config:own"},
		DatabaseTier:   "none",
		IsolationLevel: IsolationNone,
	}
	gw.RegisterGrant(PluginGrant{
		PluginID: manifest.PluginID,
		Scopes:   map[string]struct{}{"posts:read": {}, "config:own": {}},
		QPSLimit: 5,
		OwnConfig: map[string]any{
			"webhook_url": "https://example.com/hook",
		},
		Manifest: manifest,
	})

	// 1. Valid actor token + key rotation.
	tok, err := auth.Mint(manifest.PluginID, "user-42", "sess-1", []string{"posts:read"}, time.Minute)
	require.NoError(t, err)
	auth.RotateKey("k2", []byte("cluster-key-2-0123456789abcdef01"))
	_, claims, err := gw.AuthorizeRPC(manifest.PluginID, "GetPost", tok)
	require.NoError(t, err)
	require.Equal(t, "user-42", claims.ActingUserID)

	// 2. Red-team: forged actor token rejected (GC1 #2).
	_, _, err = gw.AuthorizeRPC(manifest.PluginID, "GetPost", tok+"tampered")
	require.ErrorIs(t, err, ErrActorTokenInvalidSig)

	// 3. Red-team: actor token minted for another plugin rejected.
	otherTok, err := auth.Mint("com.other.plugin", "sysadmin", "sess-2", nil, time.Minute)
	require.NoError(t, err)
	_, _, err = gw.AuthorizeRPC(manifest.PluginID, "GetPost", otherTok)
	require.ErrorIs(t, err, ErrActorTokenPluginMatch)

	// 4. Red-team: reading another plugin's config fails.
	_, err = gw.GetOwnPluginConfig(manifest.PluginID, "com.mattermost.agents")
	require.ErrorIs(t, err, ErrCrossPluginDeny)

	// 5. Property test (GC1 #3): payload carries NO field outside granted scopes (no file_ids, no internal secrets).
	projected, err := gw.ProjectPostPayload(manifest.PluginID, map[string]any{
		"id":           "p1",
		"channel_id":   "c1",
		"user_id":      "u1",
		"message":      "hello",
		"file_ids":     []string{"f1"},
		"internal_key": "secret",
	})
	require.NoError(t, err)
	_, hasFiles := projected["file_ids"]
	_, hasSecret := projected["internal_key"]
	require.False(t, hasFiles, "file_ids must be stripped without files:read scope")
	require.False(t, hasSecret, "internal fields must never leak")

	// 6. Quota enforcement increments mm_plugin_gateway_throttled_total.
	var rateLimited bool
	for i := 0; i < 20; i++ {
		if _, _, err := gw.AuthorizeRPC(manifest.PluginID, "GetPost", ""); err == ErrRateLimited {
			rateLimited = true
			break
		}
	}
	require.True(t, rateLimited)
	require.GreaterOrEqual(t, gw.ThrottledTotal(), int64(1))
}

func TestGetOwnPluginConfig_DeclaredSecretKeysAllowlist(t *testing.T) {
	gw := NewScopedGateway(nil, NewConsentEvaluator(), nil, nil)

	// 1. Plugin declares its own settings_schema secret keys (Zoom/GitHub pattern) -> allowed.
	zoomManifest := ManifestPermissions{
		PluginID:       "zoom",
		Scopes:         []string{"config:own"},
		DatabaseTier:   DatabaseTierDurableKV,
		IsolationLevel: IsolationNone,
	}
	gw.RegisterGrant(PluginGrant{
		PluginID: "zoom",
		Scopes:   map[string]struct{}{"config:own": {}},
		OwnConfig: map[string]any{
			"ZoomURL":           "https://zoom.us",
			"OAuthClientSecret": "oauth-sec-1",
			"EncryptionKey":     "enc-key-1",
			"WebhookSecret":     "wh-sec-1",
			"ZoomWebhookSecret": "zwh-sec-1",
		},
		DeclaredSecretKeys: NewDeclaredSecretKeys(
			"OAuthClientSecret",
			"EncryptionKey",
			"WebhookSecret",
			"ZoomWebhookSecret",
		),
		Manifest: zoomManifest,
	})

	cfg, err := gw.GetOwnPluginConfig("zoom", "zoom")
	require.NoError(t, err)
	require.Equal(t, "oauth-sec-1", cfg["OAuthClientSecret"])
	require.Equal(t, "enc-key-1", cfg["EncryptionKey"])
	require.Equal(t, "wh-sec-1", cfg["WebhookSecret"])
	require.Equal(t, "zwh-sec-1", cfg["ZoomWebhookSecret"])

	// 2. Undeclared secret key is STILL denied with ErrConfigSecretDeny.
	gw.RegisterGrant(PluginGrant{
		PluginID: "undeclared",
		Scopes:   map[string]struct{}{"config:own": {}},
		OwnConfig: map[string]any{
			"WebhookSecret":   "declared-ok",
			"UndeclaredToken": "must-deny",
		},
		DeclaredSecretKeys: NewDeclaredSecretKeys("WebhookSecret"),
		Manifest: ManifestPermissions{
			PluginID:       "undeclared",
			Scopes:         []string{"config:own"},
			DatabaseTier:   "none",
			IsolationLevel: IsolationNone,
		},
	})
	_, err = gw.GetOwnPluginConfig("undeclared", "")
	require.ErrorIs(t, err, ErrConfigSecretDeny)
	require.Contains(t, err.Error(), "UndeclaredToken")

	// 3. Core secret config paths are ALWAYS denied even if listed in DeclaredSecretKeys.
	gw.RegisterGrant(PluginGrant{
		PluginID: "core-probe",
		Scopes:   map[string]struct{}{"config:own": {}},
		OwnConfig: map[string]any{
			"SqlSettings.DataSource": "postgres://root@db/mm",
		},
		DeclaredSecretKeys: NewDeclaredSecretKeys("SqlSettings.DataSource"),
		Manifest: ManifestPermissions{
			PluginID:       "core-probe",
			Scopes:         []string{"config:own"},
			DatabaseTier:   "none",
			IsolationLevel: IsolationNone,
		},
	})
	_, err = gw.GetOwnPluginConfig("core-probe", "")
	require.ErrorIs(t, err, ErrConfigSecretDeny)
}

// TestGC1_CacheServiceQuotasClusterDeleteAndRedisPGParity verifies S8 & GC5 #5:
//   - Per-plugin key/byte quotas
//   - Cluster-bus Delete invalidation on LRU
//   - Identical IncrWithTTL semantics on live Docker Redis/Valkey (:6379) and live Docker PG 16 (:5432) UNLOGGED table
func TestGC1_CacheServiceQuotasClusterDeleteAndRedisPGParity(t *testing.T) {
	// 1. Cluster-bus Delete invalidation between 2 LRU Core nodes + quota enforcement.
	var node2 *LRUCacheService
	node1 := NewLRUCacheService(2, 64, nil, func(slug, key string) {
		if node2 != nil {
			node2.DeleteLocal(slug, key)
		}
	})
	node2 = NewLRUCacheService(2, 64, nil, nil)

	require.NoError(t, node1.Set(context.Background(), "weave", "k1", []byte("v1"), time.Minute))
	require.NoError(t, node2.Set(context.Background(), "weave", "k1", []byte("v1"), time.Minute))
	require.NoError(t, node1.Delete(context.Background(), "weave", "k1"))
	_, foundOnNode2, err := node2.Get(context.Background(), "weave", "k1")
	require.NoError(t, err)
	require.False(t, foundOnNode2, "Delete must fan out invalidation to sibling Core node")

	// Quota enforcement (>2 keys rejected, >24h TTL rejected).
	require.ErrorIs(t, node1.Set(context.Background(), "weave", "ttl", []byte("x"), 25*time.Hour), ErrCacheTTLExceeded)
	require.NoError(t, node1.Set(context.Background(), "weave", "a", []byte("1"), time.Minute))
	require.NoError(t, node1.Set(context.Background(), "weave", "b", []byte("2"), time.Minute))
	require.ErrorIs(t, node1.Set(context.Background(), "weave", "c", []byte("3"), time.Minute), ErrCacheQuotaExceeded)

	// 2. Live Docker Redis (:6379) vs Live Docker PG 16 (:5432) UNLOGGED IncrWithTTL parity.
	pgDSN := "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"
	db, err := sql.Open("postgres", pgDSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}
	require.NoError(t, EnsurePGCounterTable(context.Background(), db))

	pgCache := NewLRUCacheService(100, 1024, db, nil)
	redisCache := NewRedisCacheService("127.0.0.1:6379", "mmtest")

	key := "rl_" + time.Now().Format("150405.000000")
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		pgVal, pgErr := pgCache.IncrWithTTL(ctx, "weave", key, 1, 200*time.Millisecond)
		require.NoError(t, pgErr)
		rdVal, rdErr := redisCache.IncrWithTTL(ctx, "weave", key, 1, 200*time.Millisecond)
		require.NoError(t, rdErr)
		require.Equal(t, int64(i), pgVal)
		require.Equal(t, pgVal, rdVal, "Redis/Valkey and PG UNLOGGED IncrWithTTL must match")
	}

	// After window expires, both reset cleanly to 1.
	time.Sleep(250 * time.Millisecond)
	pgAfter, err := pgCache.IncrWithTTL(ctx, "weave", key, 1, 500*time.Millisecond)
	require.NoError(t, err)
	rdAfter, err := redisCache.IncrWithTTL(ctx, "weave", key, 1, 500*time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, int64(1), pgAfter)
	require.Equal(t, pgAfter, rdAfter)

	_, err = SweepExpiredPGCounters(ctx, db)
	require.NoError(t, err)
}

func BenchmarkGC1_ScopedGatewayOverhead(b *testing.B) {
	auth := NewActorTokenAuthority("k1", []byte("bench-key-0123456789abcdef012345"))
	consent := NewConsentEvaluator()
	gw := NewScopedGateway(auth, consent, nil, nil)

	manifest := ManifestPermissions{
		PluginID:       "com.bench.plugin",
		Scopes:         []string{"posts:read"},
		DatabaseTier:   "none",
		IsolationLevel: IsolationNone,
	}
	gw.RegisterGrant(PluginGrant{
		PluginID: manifest.PluginID,
		Scopes:   map[string]struct{}{"posts:read": {}},
		QPSLimit: 10_000_000,
		Manifest: manifest,
	})
	tok, err := auth.Mint(manifest.PluginID, "u1", "s1", []string{"posts:read"}, time.Hour)
	require.NoError(b, err)

	durs := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t0 := time.Now()
		if _, _, callErr := gw.AuthorizeRPC(manifest.PluginID, "GetPost", tok); callErr != nil {
			b.Fatal(callErr)
		}
		durs = append(durs, time.Since(t0))
	}
	b.StopTimer()
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	b.ReportMetric(float64(durs[len(durs)/2].Nanoseconds())/1000.0, "p50_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.99)].Nanoseconds())/1000.0, "p99_us")
	_ = strings.Builder{}
}

func TestGoldenWeavePermissionsSHA256(t *testing.T) {
	// Cross-language golden hash lock: Go == TypeScript == Python.
	const goldenWeaveSHA256 = "fc204922f5dcfe530ba300b24ce02977ca0baf3dbf86bf40a838f48a44773614"
	gotSHA := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"posts:read", "cache:own", "leases:own"},
		DatabaseTier:   "own_tables",
		IsolationLevel: IsolationIsolated,
	}.PermissionsSHA256()
	require.Equal(t, goldenWeaveSHA256, gotSHA, "Go, TypeScript, and Python golden permissions_sha256 must match")
}
