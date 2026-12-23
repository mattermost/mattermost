// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// openTestDB connects with a schema of its own, so a test shares no tables with
// packages that run at the same time.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	const dsn = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	if err = admin.Ping(); err != nil {
		t.Skipf("local PostgreSQL not reachable: %v", err)
	}
	schema := fmt.Sprintf("pluginv2_contract_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + schema + " CASCADE") })

	db, err := sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func applyMigrationFile(t *testing.T, db *sql.DB, filename string) {
	t.Helper()
	p := filepath.Join("..", "..", "..", "..", "channels", "db", "migrations", "postgres", filename)
	sqlBytes, err := os.ReadFile(p)
	require.NoError(t, err, "read migration %s", p)
	_, err = db.ExecContext(context.Background(), string(sqlBytes))
	require.NoError(t, err, "exec migration %s", filename)
}

func TestMorphMigrations_UpDownUp_PG16(t *testing.T) {
	db := openTestDB(t)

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
	for _, migration := range slices.Backward(migrations) {
		applyMigrationFile(t, db, migration+".down.sql")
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
			name: "own_tables is Standard",
			m:    ManifestPermissions{PluginID: "p1", DatabaseAccess: DatabaseAccessOwnTables, IsolationLevel: IsolationIsolated},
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
			name: "files:write_prefix outside own plugin dir is Privileged",
			m:    ManifestPermissions{PluginID: "metrics", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"mattermost-plugin-metrics/"}},
			want: TierPrivileged,
		},
		{
			name: "unknown scope defaults to Elevated",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"custom:unlisted"}},
			want: TierElevated,
		},
		{
			name: "UserWillLogIn hook is Privileged",
			m:    ManifestPermissions{PluginID: "p1", StaticHooks: []string{"UserWillLogIn"}},
			want: TierPrivileged,
		},
		{
			name: "FileWillBeUploaded hook is Elevated",
			m:    ManifestPermissions{PluginID: "p1", Scopes: []string{"files:read"}, StaticHooks: []string{"FileWillBeUploaded"}},
			want: TierElevated,
		},
		{
			name: "all_tables is Privileged",
			m:    ManifestPermissions{PluginID: "p1", DatabaseAccess: DatabaseAccessAllTables},
			want: TierPrivileged,
		},
		{
			name: "unknown database_access is Privileged",
			m:    ManifestPermissions{PluginID: "p1", DatabaseAccess: "dedicated"},
			want: TierPrivileged,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ClassifyRiskTier(tc.m))
		})
	}
}

func TestPrivilegedTierDoesNotImplyAllTables(t *testing.T) {
	m := ManifestPermissions{PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}}
	require.Equal(t, TierPrivileged, ClassifyRiskTier(m))
	require.False(t, IsPrivilegedManifest(m), "the tier alone must not count as all-table database access")
}

func TestStandardTierApprovalPersistsAcrossSurfacesAndSetActiveManifest(t *testing.T) {
	ev := NewConsentEvaluator()
	m := ManifestPermissions{
		PluginID:       "com.example.std",
		Scopes:         []string{"config:site", "kv:own"},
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

func TestUpgradeApproval(t *testing.T) {
	base := ManifestPermissions{
		PluginID:                 "p1",
		Scopes:                   []string{"posts:read", "files:write_prefix"},
		DatabaseAccess:           DatabaseAccessOwnTables,
		IsolationLevel:           IsolationIsolated,
		AllowedFilestorePrefixes: []string{"plugins/p1/a/"},
		DeclaredCommandTriggers:  []string{"p1"},
	}
	with := func(m ManifestPermissions, change func(*ManifestPermissions)) ManifestPermissions {
		change(&m)
		return m
	}
	noDatabase := func(m *ManifestPermissions) { m.DatabaseAccess, m.IsolationLevel = "", IsolationNone }
	allTables := func(m *ManifestPermissions) {
		m.DatabaseAccess, m.IsolationLevel = DatabaseAccessAllTables, IsolationShared
	}
	legacyFull := func(m *ManifestPermissions) { m.LegacyFull = true }
	prefixes := func(p ...string) func(*ManifestPermissions) {
		return func(m *ManifestPermissions) { m.AllowedFilestorePrefixes = p }
	}
	triggers := func(c ...string) func(*ManifestPermissions) {
		return func(m *ManifestPermissions) { m.DeclaredCommandTriggers = c }
	}
	scopeOnly := with(base, func(m *ManifestPermissions) {
		noDatabase(m)
		m.Scopes = []string{"posts:read", "files:write_prefix", "files:read_all_bypass_membership"}
	})
	require.Equal(t, TierElevated, ClassifyRiskTier(base))
	require.Equal(t, TierPrivileged, ClassifyRiskTier(scopeOnly))

	cases := []struct {
		name       string
		prev, next ManifestPermissions
		want       bool
	}{
		{"own_tables to all_tables", base, with(base, allTables), false},
		{"all_tables to own_tables", with(base, allTables), base, true},
		{"own_tables to none", base, with(base, noDatabase), true},
		{"none to own_tables", with(base, noDatabase), base, false},
		{"listing kv:own", base, with(base, func(m *ManifestPermissions) { m.Scopes = append([]string{ScopeKVOwn}, m.Scopes...) }), true},
		{"another filestore prefix", base, with(base, prefixes("plugins/p1/b/")), false},
		{"an extra filestore prefix", base, with(base, prefixes("plugins/p1/a/", "plugins/p1/b/")), false},
		{"another command trigger", base, with(base, triggers("p2")), false},
		{"an extra command trigger", base, with(base, triggers("p1", "p2")), false},
		{"no filestore prefix and no command trigger", base, with(with(base, prefixes()), triggers()), true},
		{"legacy_full", base, with(base, legacyFull), false},

		{"Privileged by scope to Elevated", scopeOnly, with(base, noDatabase), true},
		{"Privileged by scope to legacy_full", scopeOnly, with(scopeOnly, legacyFull), false},
		{"Privileged by scope to all_tables", scopeOnly, with(scopeOnly, allTables), false},
		{"Privileged by scope with fewer scopes", scopeOnly, with(scopeOnly, func(m *ManifestPermissions) { m.Scopes = []string{"files:read_all_bypass_membership"} }), false},
		{"all_tables to own_tables, still Privileged by scope", with(scopeOnly, allTables), with(scopeOnly, func(m *ManifestPermissions) {
			m.DatabaseAccess, m.IsolationLevel = DatabaseAccessOwnTables, IsolationIsolated
		}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := NewConsentEvaluator()
			require.NoError(t, ev.RecordApproval(ApprovalRecord{
				PluginID:               "p1",
				PermissionsSHA256:      tc.prev.PermissionsSHA256(),
				Tier:                   ClassifyRiskTier(tc.prev),
				PrivilegedAcknowledged: true,
			}))
			ev.SetActiveManifest(tc.prev)
			require.True(t, ev.Evaluate(SurfaceMMCTL, tc.prev).Allowed)
			require.Equal(t, tc.want, ev.Evaluate(SurfaceMMCTL, tc.next).Allowed)
		})
	}
}

func TestIsStrictNarrowingComparesLegacyFull(t *testing.T) {
	prev := ManifestPermissions{PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}}
	next := prev
	next.LegacyFull = true
	require.Equal(t, ClassifyRiskTier(prev), ClassifyRiskTier(next), "the tier alone does not catch this")
	require.False(t, isStrictNarrowing(prev, next))
	require.True(t, isStrictNarrowing(next, prev))
}

func TestChangedHookFailPolicyNeedsApproval(t *testing.T) {
	closed := ManifestPermissions{PluginID: "p1", StaticHooks: []string{"OnSAMLLogin"}}
	open := closed
	open.HookFailPolicies = map[string]string{"OnSAMLLogin": "fail_open"}
	require.NotEqual(t, closed.PermissionsSHA256(), open.PermissionsSHA256())
	require.False(t, isStrictNarrowing(closed, open))
	require.False(t, isStrictNarrowing(open, closed))

	explicit := closed
	explicit.HookFailPolicies = map[string]string{"OnSAMLLogin": "fail_closed"}
	require.Equal(t, closed.PermissionsSHA256(), explicit.PermissionsSHA256())
}

func TestPrivilegedTierNeedsAcknowledgement(t *testing.T) {
	for name, m := range map[string]ManifestPermissions{
		"scope":           {PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}},
		"filestore":       {PluginID: "p1", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"exports/"}},
		"hook":            {PluginID: "p1", StaticHooks: []string{"UserWillLogIn"}},
		"legacy_full":     {PluginID: "p1", LegacyFull: true},
		"all_tables":      {PluginID: "p1", DatabaseAccess: DatabaseAccessAllTables, IsolationLevel: IsolationShared},
		"shared database": {PluginID: "p1", IsolationLevel: IsolationShared},
	} {
		t.Run(name, func(t *testing.T) {
			ev := NewConsentEvaluator()
			rec := ApprovalRecord{PluginID: "p1", PermissionsSHA256: m.PermissionsSHA256(), Tier: TierPrivileged, ApprovedBy: "admin"}
			require.NoError(t, ev.RecordApproval(rec))
			for _, surface := range AllSurfaces {
				dec := ev.Evaluate(surface, m)
				require.False(t, dec.Allowed)
				require.Equal(t, ReasonPrivilegedNotAcknowledged, dec.Reason)
			}

			rec.PrivilegedAcknowledged = true
			require.NoError(t, ev.RecordApproval(rec))
			require.True(t, ev.Evaluate(SurfaceReplicaReg, m).Allowed)
		})
	}
}

func TestNarrowingNeedsAParentApprovalThatCounts(t *testing.T) {
	parent := ManifestPermissions{PluginID: "p1", Scopes: []string{"posts:read", "files:read_all_bypass_membership"}}
	next := ManifestPermissions{PluginID: "p1", Scopes: []string{"posts:read"}}
	for name, tc := range map[string]struct {
		rec  ApprovalRecord
		want bool
	}{
		"acknowledged":     {ApprovalRecord{Tier: TierPrivileged, PrivilegedAcknowledged: true}, true},
		"not acknowledged": {ApprovalRecord{Tier: TierPrivileged}, false},
		"lower tier":       {ApprovalRecord{Tier: TierElevated, PrivilegedAcknowledged: true}, false},
	} {
		t.Run(name, func(t *testing.T) {
			ev := NewConsentEvaluator()
			tc.rec.PluginID, tc.rec.PermissionsSHA256 = "p1", parent.PermissionsSHA256()
			require.NoError(t, ev.RecordApproval(tc.rec))
			ev.SetActiveManifest(parent)
			require.Equal(t, tc.want, ev.Evaluate(SurfaceMMCTL, next).Allowed)
		})
	}
}

func TestPrivilegedPluginsTurnedOff(t *testing.T) {
	scopeOnly := ManifestPermissions{PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}, IsolationLevel: IsolationNone}
	allTables := ManifestPermissions{PluginID: "p2", DatabaseAccess: DatabaseAccessAllTables, IsolationLevel: IsolationShared}
	elevated := ManifestPermissions{PluginID: "p3", Scopes: []string{"posts:read"}, IsolationLevel: IsolationNone}

	ce := NewConsentEvaluator()
	allowed := true
	ce.SetPrivilegedAllowed(func() bool { return allowed })
	for _, m := range []ManifestPermissions{scopeOnly, allTables, elevated} {
		require.NoError(t, ce.RecordApproval(ApprovalRecord{
			PluginID: m.PluginID, PermissionsSHA256: m.PermissionsSHA256(), Tier: ClassifyRiskTier(m), ApprovedBy: "admin", PrivilegedAcknowledged: true,
		}))
		require.True(t, ce.Evaluate(SurfaceSystemConsole, m).Allowed)
	}

	allowed = false
	for _, m := range []ManifestPermissions{scopeOnly, allTables} {
		dec := ce.Evaluate(SurfaceReplicaReg, m)
		require.False(t, dec.Allowed)
		require.Equal(t, ReasonPrivilegedDisabled, dec.Reason)
	}
	require.True(t, ce.Evaluate(SurfaceReplicaReg, elevated).Allowed)
}

func TestApprovalForALowerTierDoesNotCount(t *testing.T) {
	m := ManifestPermissions{PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}, IsolationLevel: IsolationNone}
	ce := NewConsentEvaluator()
	require.NoError(t, ce.RecordApproval(ApprovalRecord{PluginID: "p1", PermissionsSHA256: m.PermissionsSHA256(), Tier: TierElevated, ApprovedBy: "admin"}))
	require.False(t, ce.Evaluate(SurfaceSystemConsole, m).Allowed)
}
