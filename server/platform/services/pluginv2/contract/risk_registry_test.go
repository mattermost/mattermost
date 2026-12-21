// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func applyMigrationFile(t *testing.T, db *sql.DB, filename string) {
	t.Helper()
	p := filepath.Join("..", "..", "..", "..", "channels", "db", "migrations", "postgres", filename)
	sqlBytes, err := os.ReadFile(p)
	require.NoError(t, err, "read migration %s", p)
	_, err = db.ExecContext(context.Background(), string(sqlBytes))
	require.NoError(t, err, "exec migration %s", filename)
}

func TestMorphMigrations_UpDownUp_PG16(t *testing.T) {
	pgDSN := "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"
	db, err := sql.Open("postgres", pgDSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("local PG 16 not reachable: %v", err)
	}

	migrations := []string{
		"000250_create_plugin_approvals",
		"000251_create_plugin_durable_kv",
		"000252_create_plugin_leases",
		"000253_create_plugin_cache_counters",
		"000254_create_plugin_hook_filters",
		"000255_create_plugin_operator_desired_state",
		"000256_create_plugin_webapp_assets",
	}

	// Up
	for _, m := range migrations {
		applyMigrationFile(t, db, m+".up.sql")
	}
	// Down (reverse order)
	for i := len(migrations) - 1; i >= 0; i-- {
		applyMigrationFile(t, db, migrations[i]+".down.sql")
	}
	// Up again
	for _, m := range migrations {
		applyMigrationFile(t, db, m+".up.sql")
	}

	// Verify PGApprovalStore round-trip with new schema columns.
	store := NewPGApprovalStore(db)
	ctx := context.Background()
	rec := ApprovalRecord{
		PluginID:                 "com.example.migtest",
		PermissionsSHA256:        "abc123",
		State:                    ApprovalStateApproved,
		Tier:                     TierElevated,
		IsolationLevel:           IsolationIsolated,
		ApprovedBy:               "admin-1",
		ApprovedAt:               time.Now().UTC().Truncate(time.Microsecond),
		GrantedScopes:            []string{"posts:read", "posts:write"},
		AcknowledgedCapabilities: []string{"posts:read"},
		ApprovalSource:           "system_console",
		BundleOrImageDigest:      "sha256:deadbeef",
		SignatureVerified:        true,
		Reason:                   "initial approval",
	}
	require.NoError(t, store.SaveApproval(ctx, rec))
	listed, err := store.ListApprovals(ctx, rec.PluginID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, rec.State, listed[0].State)
	require.Equal(t, rec.GrantedScopes, listed[0].GrantedScopes)
	require.Equal(t, rec.ApprovalSource, listed[0].ApprovalSource)
	require.NoError(t, store.RevokeApproval(ctx, rec.PluginID, rec.PermissionsSHA256))
	listed, err = store.ListApprovals(ctx, rec.PluginID)
	require.NoError(t, err)
	require.True(t, listed[0].Revoked)
	require.Equal(t, ApprovalStateRevoked, listed[0].State)
}

func TestScopeRiskIsComplete(t *testing.T) {
	for rpc, scope := range RPCScopeTable {
		tier, ok := ScopeRisk[scope]
		require.True(t, ok, "RPC %s uses scope %q which is missing from ScopeRisk", rpc, scope)
		require.NotEmpty(t, tier, "scope %q has empty tier", scope)
	}
	require.Equal(t, "posts:delete", RPCScopeTable["DeletePost"])
	require.Equal(t, TierElevated, ScopeTier("unknown:future_scope"))
}

func TestD1RiskTierClassification(t *testing.T) {
	cases := []struct {
		name string
		m    ManifestPermissions
		want RiskTier
	}{
		{
			name: "config:site is Standard",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"config:site", "commands:write", "websocket:write", "cluster:read", "cluster:broadcast"}},
			want: TierStandard,
		},
		{
			name: "own_tables without core views is Standard",
			m:    ManifestPermissions{PluginID: "p1", DatabaseTier: DatabaseTierOwnTables, IsolationLevel: IsolationIsolated},
			want: TierStandard,
		},
		{
			name: "posts:read is Elevated at GA",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"posts:read"}},
			want: TierElevated,
		},
		{
			name: "posts:write is Elevated at GA",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"posts:write"}},
			want: TierElevated,
		},
		{
			name: "posts:delete is Elevated",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"posts:delete"}},
			want: TierElevated,
		},
		{
			name: "commands:register_dynamic is Elevated",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"commands:register_dynamic"}},
			want: TierElevated,
		},
		{
			name: "files:write_prefix under own plugin dir is Elevated",
			m:    ManifestPermissions{PluginID: "metrics", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"plugins/metrics/exports/"}},
			want: TierElevated,
		},
		{
			name: "files:write_prefix outside own plugin dir is Critical",
			m:    ManifestPermissions{PluginID: "metrics", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"mattermost-plugin-metrics/"}},
			want: TierCritical,
		},
		{
			name: "unknown scope defaults to Elevated",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"custom:unlisted"}},
			want: TierElevated,
		},
		{
			name: "UserWillLogIn hook is Critical",
			m:    ManifestPermissions{PluginID: "p1", StaticHooks: []string{"UserWillLogIn"}},
			want: TierCritical,
		},
		{
			name: "privileged db tier is Critical",
			m:    ManifestPermissions{PluginID: "p1", DatabaseTier: DatabaseTierPrivileged},
			want: TierCritical,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ClassifyRiskTier(tc.m))
		})
	}
}

func TestStandardTierApprovalPersistsAcrossSurfacesAndSetActiveManifest(t *testing.T) {
	ev := NewConsentEvaluator()
	m := ManifestPermissions{
		PluginID:       "com.example.std",
		Scopes:         []string{"config:site", "kv:own"},
		DatabaseTier:   DatabaseTierNone,
		IsolationLevel: IsolationNone,
	}
	require.Equal(t, TierStandard, ClassifyRiskTier(m))

	// First evaluation persists an auto-standard approval.
	d1 := ev.Evaluate(SurfaceSystemConsole, m)
	require.True(t, d1.Allowed)
	require.Equal(t, "standard_tier_auto_approved", d1.Reason)

	recs, err := ev.ListApprovals(context.Background(), m.PluginID)
	require.NoError(t, err)
	require.Len(t, recs, 1)
	require.Equal(t, ApproverAutoStandard, recs[0].ApprovedBy)

	// After SetActiveManifest, every surface hits the stored approval.
	ev.SetActiveManifest(m)
	for _, surface := range AllSurfaces {
		d := ev.Evaluate(surface, m)
		require.True(t, d.Allowed, "surface %s should remain allowed after SetActiveManifest", surface)
		require.Equal(t, "approved", d.Reason)
	}

	// Revoking a Standard approval must NOT be silently re-granted.
	ev.RevokeApproval(m.PluginID, m.PermissionsSHA256())
	dRevoked := ev.Evaluate(SurfaceReplicaReg, m)
	require.False(t, dRevoked.Allowed)
	require.Contains(t, dRevoked.Reason, "expired or revoked")
}
