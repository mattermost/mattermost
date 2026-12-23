// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestPluginV2EnabledSwitchAndFeatureFlag(t *testing.T) {
	cfg := &model.Config{}
	cfg.SetDefaults()
	require.False(t, pluginV2Enabled(cfg), "v2 must default to off")

	cfgFlag := cfg.Clone()
	cfgFlag.FeatureFlags.PluginV2Gateway = true
	require.True(t, pluginV2Enabled(cfgFlag), "FeatureFlags.PluginV2Gateway turns v2 on")

	cfgSetting := cfg.Clone()
	cfgSetting.PluginSettings.EnablePluginV2 = model.NewPointer(true)
	require.True(t, pluginV2Enabled(cfgSetting), "PluginSettings.EnablePluginV2 turns v2 on")
}

func TestParseAndValidatePluginV2PostgresVersion(t *testing.T) {
	cases := []struct {
		ver     string
		wantMaj int
		wantErr bool
	}{
		{"15.8", 15, true},
		{"15.10 (Debian 15.10-1.pgdg120+1)", 15, true},
		{"14.12", 14, true},
		{"16.0", 16, false},
		{"16.4 (Debian 16.4-1.pgdg120+1)", 16, false},
		{"17beta2", 17, false},
		{"18.1", 18, false},
		{"", 0, true},
		{"not-a-version", 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.ver, func(t *testing.T) {
			maj, parseErr := ParsePostgresMajorVersion(tc.ver)
			if tc.wantMaj > 0 {
				require.NoError(t, parseErr)
				require.Equal(t, tc.wantMaj, maj)
			}
			err := ValidatePluginV2PostgresVersion(tc.ver)
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestSanitizeLegacyBridgeConfigStripsCredentials(t *testing.T) {
	cfg := &model.Config{}
	cfg.SetDefaults()
	cfg.SqlSettings.DataSource = model.NewPointer("postgres://mmuser:supersecret@db:5432/mattermost")
	cfg.SqlSettings.DataSourceReplicas = []string{"postgres://replica:secret@db2:5432/mattermost"}
	cfg.FileSettings.AmazonS3SecretAccessKey = model.NewPointer("s3-secret")
	cfg.EmailSettings.SMTPPassword = model.NewPointer("smtp-secret")

	sanitized := SanitizeLegacyBridgeConfig(cfg)
	require.Empty(t, model.SafeDereference(sanitized.SqlSettings.DataSource))
	require.Empty(t, sanitized.SqlSettings.DataSourceReplicas)
	require.Empty(t, model.SafeDereference(sanitized.FileSettings.AmazonS3SecretAccessKey))
	require.Empty(t, model.SafeDereference(sanitized.EmailSettings.SMTPPassword))
}

func TestConsentDecisionCacheInvalidationAcrossTwoNodes(t *testing.T) {
	node1 := &Server{pluginV2ConsentCache: NewConsentDecisionCache(time.Minute)}
	node2 := &Server{pluginV2ConsentCache: NewConsentDecisionCache(time.Minute)}

	node1.pluginV2ConsentCache.Set("com.example.p1", false, nil)
	node2.pluginV2ConsentCache.Set("com.example.p1", false, nil)

	hit, err := node2.pluginV2ConsentCache.Get("com.example.p1", false)
	require.True(t, hit)
	require.NoError(t, err)

	// Simulate cluster invalidation message arriving at node2.
	node2.clusterPluginV2ConsentInvalidateHandler(&model.ClusterMessage{
		Event: clusterEventPluginV2ConsentInvalidate,
		Props: map[string]string{"plugin_id": "com.example.p1"},
	})
	hit, _ = node2.pluginV2ConsentCache.Get("com.example.p1", false)
	require.False(t, hit, "node2 consent cache must be invalidated by cluster message")

	// Also verify cached errors are returned until invalidated.
	sentinel := errors.New("consent required")
	node1.pluginV2ConsentCache.Set("com.example.p2", true, sentinel)
	hit, gotErr := node1.pluginV2ConsentCache.Get("com.example.p2", true)
	require.True(t, hit)
	require.ErrorIs(t, gotErr, sentinel)
	node1.InvalidatePluginV2ConsentCache("com.example.p2", false)
	hit, _ = node1.pluginV2ConsentCache.Get("com.example.p2", true)
	require.False(t, hit)
}

func TestBroadcastReplicaEventDoesNotReachBrowsers(t *testing.T) {
	var gotPlugin, gotTopic string
	var gotPayload []byte

	b := &PluginV2GatewayBackend{}
	// Without broadcaster and without app/cluster, BroadcastReplicaEvent must NOT panic or call PublishWebSocketEvent.
	require.NoError(t, b.BroadcastReplicaEvent(context.Background(), "com.example.p", &gateway.V2ReplicaEvent{
		Topic:   "sync",
		Payload: []byte("hello"),
	}))

	// With SetReplicaBroadcaster, delivers to the callback directly.
	b.SetReplicaBroadcaster(func(_ context.Context, pluginID, topic string, payload []byte) error {
		gotPlugin = pluginID
		gotTopic = topic
		gotPayload = payload
		return nil
	})
	require.NoError(t, b.BroadcastReplicaEvent(context.Background(), "com.example.p", &gateway.V2ReplicaEvent{
		Topic:   "sync",
		Payload: []byte("payload-1"),
	}))
	require.Equal(t, "com.example.p", gotPlugin)
	require.Equal(t, "sync", gotTopic)
	require.Equal(t, []byte("payload-1"), gotPayload)
}

func TestManifestPermissionsDatabaseAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		access     string
		privileged bool
		isolation  contract.IsolationLevel
		tier       contract.RiskTier
	}{
		"none":                    {"", false, contract.IsolationNone, contract.TierStandard},
		"own tables":              {"own_tables", false, contract.IsolationIsolated, contract.TierStandard},
		"all tables":              {"all_tables", false, contract.IsolationShared, contract.TierPrivileged},
		"privileged, no database": {"", true, contract.IsolationShared, contract.TierPrivileged},
	} {
		t.Run(name, func(t *testing.T) {
			fromManifest := ManifestPermissionsFromModel(&model.Manifest{
				Id:          "com.example.p",
				Permissions: &model.ManifestPermissions{DatabaseAccess: tc.access, Privileged: tc.privileged},
			})
			fromRegistry := manifestPermissionsFromRegistryEntry(&registry.PluginEntry{
				PluginID: "com.example.p", DatabaseAccess: tc.access, Privileged: tc.privileged,
			})
			for _, got := range []contract.ManifestPermissions{fromManifest, fromRegistry} {
				require.Equal(t, tc.access, got.DatabaseAccess)
				require.Equal(t, tc.isolation, got.IsolationLevel)
				require.Equal(t, tc.tier, contract.ClassifyRiskTier(got))
			}
			require.Equal(t, fromManifest.PermissionsSHA256(), fromRegistry.PermissionsSHA256())
		})
	}
}

func TestManifestPermissionsCoverPrefixesTriggersAndHooks(t *testing.T) {
	manifest := func(change func(*model.Manifest)) *model.Manifest {
		m := &model.Manifest{Id: "com.example.p", ProtocolVersion: 2, Permissions: &model.ManifestPermissions{
			APIScopes:                []string{"files:write_prefix"},
			AllowedFilestorePrefixes: []string{"plugins/com.example.p/export/"},
		}}
		if change != nil {
			change(m)
		}
		return m
	}
	ce := contract.NewConsentEvaluator()
	approved := ManifestPermissionsFromModel(manifest(nil))
	require.Equal(t, contract.TierElevated, contract.ClassifyRiskTier(approved))
	require.NoError(t, ce.RecordApproval(contract.ApprovalRecord{
		PluginID: "com.example.p", PermissionsSHA256: approved.PermissionsSHA256(), Tier: contract.TierElevated, ApprovedBy: "admin",
	}))
	require.True(t, ce.Evaluate(contract.SurfaceSystemConsole, approved).Allowed)

	for name, tc := range map[string]struct {
		change func(*model.Manifest)
		tier   contract.RiskTier
	}{
		"another prefix of its own": {func(m *model.Manifest) {
			m.Permissions.AllowedFilestorePrefixes = []string{"plugins/com.example.p/"}
		}, contract.TierElevated},
		"another plugin's prefix": {func(m *model.Manifest) {
			m.Permissions.AllowedFilestorePrefixes = append(m.Permissions.AllowedFilestorePrefixes, "plugins/com.example.other/")
		}, contract.TierPrivileged},
		"the whole filestore": {func(m *model.Manifest) {
			m.Permissions.AllowedFilestorePrefixes = []string{"/"}
		}, contract.TierPrivileged},
		"command trigger": {func(m *model.Manifest) { m.Permissions.DeclaredCommandTriggers = []string{"join"} }, contract.TierElevated},
		"login hook":      {func(m *model.Manifest) { m.Hooks = []string{"UserWillLogIn"} }, contract.TierPrivileged},
	} {
		t.Run(name, func(t *testing.T) {
			next := ManifestPermissionsFromModel(manifest(tc.change))
			require.Equal(t, tc.tier, contract.ClassifyRiskTier(next))
			require.False(t, ce.Evaluate(contract.SurfaceSystemConsole, next).Allowed, "needs a new approval")
		})
	}
}

func TestHookFailPolicyOnlyComesFromTheApprovedPermissions(t *testing.T) {
	policies := map[string]string{"OnSAMLLogin": model.HookFailOpen}
	fromManifest := ManifestPermissionsFromModel(&model.Manifest{
		Id: "com.example.saml", Hooks: []string{"OnSAMLLogin"}, Permissions: &model.ManifestPermissions{HookFailPolicies: policies},
	})
	fromRegistry := manifestPermissionsFromRegistryEntry(&registry.PluginEntry{
		PluginID: "com.example.saml", Hooks: []string{"OnSAMLLogin"}, HookFailPolicies: policies,
	})
	require.Equal(t, []string{"OnSAMLLogin"}, fromManifest.FailOpenHooks())
	require.Equal(t, fromManifest.PermissionsSHA256(), fromRegistry.PermissionsSHA256())

	b := &PluginV2GatewayBackend{filterStore: filters.NewFilterStore(0)}
	for _, hook := range []string{"OnSAMLLogin", "ConfigurationWillBeSaved"} {
		_, err := b.UpdateHookFilter(t.Context(), "com.example.saml", &gateway.V2UpdateHookFilterRequest{HookName: hook, FailPolicy: "fail_open"})
		require.ErrorContains(t, err, "hook_fail_policies")
	}
}

func TestRegistryApprovalOfAPrivilegedPluginNeedsPrivilegedApproved(t *testing.T) {
	for name, entry := range map[string]registry.PluginEntry{
		"scope":       {Runtime: registry.RuntimeNative, Scopes: []string{"files:read_all_bypass_membership"}},
		"legacy full": {Runtime: registry.RuntimeRunner},
		"all_tables":  {Runtime: registry.RuntimeRunner, LegacySharedDBOptIn: true},
		"declared":    {Runtime: registry.RuntimeNative, Scopes: []string{"files:read_all_bypass_membership"}, Privileged: true},
	} {
		t.Run(name, func(t *testing.T) {
			entry.PluginID, entry.ConsentApproved = "com.example.p", true
			for _, approved := range []bool{false, true} {
				ce := contract.NewConsentEvaluator()
				scoped := contract.NewScopedGateway(nil, ce, nil, nil)
				s := &Server{pluginV2ScopedGateway: scoped, pluginV2Consent: ce}
				entry.PrivilegedApproved = approved
				s.registerGrantFromRegistryEntryLocked(&entry)

				grant, ok := scoped.GetGrant(entry.PluginID)
				require.True(t, ok)
				require.Equal(t, contract.TierPrivileged, contract.ClassifyRiskTier(grant.Manifest))
				require.Equal(t, approved, ce.Evaluate(contract.SurfaceReplicaReg, grant.Manifest).Allowed)
			}
		})
	}
}

func TestDeleteAllExpiredPluginKeysSweepsPluginV2Tables(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	db := th.App.Srv().Store().GetInternalMasterDB()

	_, err := db.Exec(`
		INSERT INTO plugin_durable_kv (pg_slug, kv_key, val, expires_at) VALUES
			('p', 'old', 'x', now() - interval '1 hour'), ('p', 'live', 'x', now() + interval '1 hour'), ('p', 'forever', 'x', NULL);
		INSERT INTO plugin_leases (plugin_id, lease_key, holder_id, expires_at) VALUES
			('p', 'old', 'h', now() - interval '1 hour'), ('p', 'live', 'h', now() + interval '1 hour');
		INSERT INTO plugin_cache_counters (pg_slug, cache_key, val, expires_at) VALUES
			('p', 'old', 1, now() - interval '1 hour'), ('p', 'live', 1, now() + interval '1 hour');`)
	require.NoError(t, err)

	count := func(table string) (n int) {
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM `+table).Scan(&n))
		return n
	}

	require.NoError(t, th.App.DeleteAllExpiredPluginKeys())
	require.Equal(t, 3, count("plugin_durable_kv"), "nothing is swept while Plugin v2 is off")

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.EnablePluginV2 = true })
	require.NoError(t, th.App.DeleteAllExpiredPluginKeys())
	require.Equal(t, 2, count("plugin_durable_kv"))
	require.Equal(t, 1, count("plugin_leases"))
	require.Equal(t, 1, count("plugin_cache_counters"))
}
