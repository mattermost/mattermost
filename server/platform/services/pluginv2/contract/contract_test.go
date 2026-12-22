// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// TestGC1_ProtoScopeAnnotationsAndAbsenceOfGetUnsanitizedConfig checks that every RPC in
// RPCScopeTable exists in gateway.proto and fails closed without its scope, and that the
// proto has no GetUnsanitizedConfig.
func TestGC1_ProtoScopeAnnotationsAndAbsenceOfGetUnsanitizedConfig(t *testing.T) {
	protoPath := filepath.Join("..", "..", "..", "..", "public", "pluginv2", "proto", "v2", "gateway.proto")
	raw, err := os.ReadFile(protoPath)
	require.NoError(t, err)
	text := string(raw)

	require.NotContains(t, text, "rpc GetUnsanitizedConfig")

	auth := NewActorTokenAuthority("k1", []byte("cluster-secret-key-0123456789abcdef"))
	consent := NewConsentEvaluator()
	gw := NewScopedGateway(auth, consent, nil, nil)

	manifest := ManifestPermissions{
		PluginID:       "com.test.neg",
		Scopes:         nil, // Every RPC except KV must be denied.
		IsolationLevel: IsolationNone,
	}
	gw.RegisterGrant(PluginGrant{
		PluginID: manifest.PluginID,
		Scopes:   map[string]struct{}{},
		Manifest: manifest,
	})

	for rpcName, scope := range RPCScopeTable {
		require.Contains(t, text, "rpc "+rpcName+"(", "RPC %s must exist in v2 proto", rpcName)
		require.Contains(t, text, `"`+scope+`"`, "scope %s must be annotated in v2 proto", scope)

		_, _, authErr := gw.AuthorizeRPC(manifest.PluginID, rpcName, "")
		if scope == ScopeKVOwn {
			require.NoError(t, authErr, "%s needs no declared scope", rpcName)
			continue
		}
		require.ErrorIs(t, authErr, ErrScopeDenied, "RPC %s must be denied when scope %s is absent", rpcName, scope)
	}
}

func TestGC1_ConsentSixSurfacesGoldenHashAndUpgradeMatrix(t *testing.T) {
	// The hash is independent of scope order and duplicates.
	mA := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"posts:read", "cache:own", "leases:own"},
		DatabaseAccess: DatabaseAccessOwnTables,
		IsolationLevel: IsolationIsolated,
	}
	mB := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"leases:own", "posts:read", "cache:own", "posts:read"},
		DatabaseAccess: DatabaseAccessOwnTables,
		IsolationLevel: IsolationIsolated,
	}
	require.Equal(t, mA.PermissionsSHA256(), mB.PermissionsSHA256())

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	eval := NewConsentEvaluator()
	eval.SetClock(func() time.Time { return now })

	// An unapproved Elevated manifest is denied identically on every surface.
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

	// Upgrade-diff and rollback cases.
	mNarrow := mA
	mNarrow.Scopes = []string{"posts:read", "cache:own"}

	mWiden := mA
	mWiden.Scopes = append(append([]string{}, mA.Scopes...), "files:read_all_bypass_membership")

	require.True(t, eval.Evaluate(SurfaceReplicaReg, mNarrow).Allowed, "strict narrowing within active approval should pass")
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mWiden).Allowed, "widening to Privileged must require re-approval")

	// Rollback to an expired or revoked approval must be rejected.
	eval.SetClock(func() time.Time { return now.Add(2 * time.Hour) }) // Expired!
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mA).Allowed, "S10: expired approval must reject rollback/RegisterReplica")

	eval.SetClock(func() time.Time { return now.Add(10 * time.Minute) }) // Back inside TTL, now revoke it.
	eval.RevokeApproval(mA.PluginID, mA.PermissionsSHA256())
	require.False(t, eval.Evaluate(SurfaceReplicaReg, mA).Allowed, "S10: revoked approval must reject rollback/RegisterReplica")
}

func TestGC1_RedTeamActorTokenPayloadProjectionAndQuotas(t *testing.T) {
	auth := NewActorTokenAuthority("k1", []byte("cluster-key-1-0123456789abcdef01"))
	consent := NewConsentEvaluator()
	gw := NewScopedGateway(auth, consent, nil, nil)

	manifest := ManifestPermissions{
		PluginID:       "com.test.redteam",
		Scopes:         []string{"posts:read", "config:own"},
		IsolationLevel: IsolationNone,
	}
	require.NoError(t, consent.RecordApproval(ApprovalRecord{
		PluginID:          manifest.PluginID,
		PermissionsSHA256: manifest.PermissionsSHA256(),
		Tier:              TierElevated,
		IsolationLevel:    manifest.IsolationLevel,
		ApprovedBy:        "sysadmin-1",
		ApprovedAt:        time.Now().UTC(),
		GrantedScopes:     manifest.Scopes,
	}))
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

	// 2. Red-team: forged actor token rejected.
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

	// 5. The payload carries no field outside the granted scopes.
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
	for range 20 {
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
			IsolationLevel: IsolationNone,
		},
	})
	_, err = gw.GetOwnPluginConfig("core-probe", "")
	require.ErrorIs(t, err, ErrConfigSecretDeny)
}

// TestGC1_CacheServiceQuotasClusterDeleteAndPGCounters verifies:
//   - Per-plugin key/byte quotas
//   - Cluster-bus Delete invalidation on LRU
//   - IncrWithTTL windows on a live PG 16 (:5432) UNLOGGED table
func TestGC1_CacheServiceQuotasClusterDeleteAndPGCounters(t *testing.T) {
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

	// 2. IncrWithTTL on the UNLOGGED PG counter table.
	db := openTestDB(t)
	applyMigrationFile(t, db, "000253_create_plugin_cache_counters.up.sql")

	pgCache := NewLRUCacheService(100, 1024, db, nil)

	key := "rl_" + time.Now().Format("150405.000000")
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		pgVal, pgErr := pgCache.IncrWithTTL(ctx, "weave", key, 1, 200*time.Millisecond)
		require.NoError(t, pgErr)
		require.Equal(t, int64(i), pgVal)
	}

	// After window expires, the counter resets to 1.
	time.Sleep(250 * time.Millisecond)
	pgAfter, err := pgCache.IncrWithTTL(ctx, "weave", key, 1, 500*time.Millisecond)
	require.NoError(t, err)
	require.Equal(t, int64(1), pgAfter)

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
	for range b.N {
		t0 := time.Now()
		if _, _, callErr := gw.AuthorizeRPC(manifest.PluginID, "GetPost", tok); callErr != nil {
			b.Fatal(callErr)
		}
		durs = append(durs, time.Since(t0))
	}
	b.StopTimer()
	slices.Sort(durs)
	b.ReportMetric(float64(durs[len(durs)/2].Nanoseconds())/1000.0, "p50_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.99)].Nanoseconds())/1000.0, "p99_us")
}

func TestGoldenWeavePermissionsSHA256(t *testing.T) {
	// Locks the hash other implementations must reproduce.
	const goldenWeaveSHA256 = "67ce937fea9149bc3ff31eefeae2faff581ff65a915b49f642abfce75cb00c75"
	gotSHA := ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"posts:read", "cache:own", "leases:own"},
		DatabaseAccess: DatabaseAccessOwnTables,
		IsolationLevel: IsolationIsolated,
	}.PermissionsSHA256()
	require.Equal(t, goldenWeaveSHA256, gotSHA, "permissions_sha256 changed")
}

// Two valid states alternate: the parent manifest is active but revoked, or approved but not
// active. The narrowed candidate is not covered by either.
func TestConsentEvaluator_SnapshotIsConsistent(t *testing.T) {
	e := NewConsentEvaluator()
	parent := ManifestPermissions{PluginID: "com.example.race", Scopes: []string{"posts:read", "posts:write"}}
	other := ManifestPermissions{PluginID: "com.example.race", Scopes: []string{"users:read"}}
	candidate := ManifestPermissions{PluginID: "com.example.race", Scopes: []string{"posts:read"}}
	parentSHA := parent.PermissionsSHA256()

	e.SetActiveManifest(parent)
	require.NoError(t, e.RecordApproval(ApprovalRecord{PluginID: parent.PluginID, PermissionsSHA256: parentSHA}))
	require.True(t, e.Evaluate(SurfaceMMCTL, candidate).Allowed, "an approved, active parent covers the candidate")
	e.RevokeApproval(parent.PluginID, parentSHA)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 20000 {
			e.SetActiveManifest(other)
			_ = e.RecordApproval(ApprovalRecord{PluginID: parent.PluginID, PermissionsSHA256: parentSHA})
			e.RevokeApproval(parent.PluginID, parentSHA)
			e.SetActiveManifest(parent)
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
			require.False(t, e.Evaluate(SurfaceMMCTL, candidate).Allowed)
		}
	}
}
