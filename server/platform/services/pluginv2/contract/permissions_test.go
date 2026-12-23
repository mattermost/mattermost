// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListPermissions(t *testing.T) {
	for name, tc := range map[string]struct {
		manifest ManifestPermissions
		want     []Permission
	}{
		"implicit scopes are not listed": {
			manifest: ManifestPermissions{PluginID: "p1", Scopes: []string{"kv:own", "lifecycle:register", "users:read"}},
			want:     []Permission{{Key: "users:read", Tier: TierStandard}},
		},
		"highest tier first, then by key": {
			manifest: ManifestPermissions{PluginID: "p1", Scopes: []string{"users:read", "posts:write", "files:read_all_bypass_membership", "posts:read"}},
			want: []Permission{
				{Key: "files:read_all_bypass_membership", Tier: TierPrivileged},
				{Key: "posts:read", Tier: TierElevated},
				{Key: "posts:write", Tier: TierElevated},
				{Key: "users:read", Tier: TierStandard},
			},
		},
		"full database access": {
			manifest: ManifestPermissions{PluginID: "p1", DatabaseAccess: DatabaseAccessAllTables, IsolationLevel: IsolationShared},
			want:     []Permission{{Key: PermissionDatabaseAccess, Tier: TierPrivileged, Values: []string{DatabaseAccessAllTables}}},
		},
		"login and settings hooks show their fail policy": {
			manifest: ManifestPermissions{
				PluginID: "p1", StaticHooks: []string{"OnSAMLLogin", "ConfigurationWillBeSaved"},
				HookFailPolicies: map[string]string{"OnSAMLLogin": "fail_open"},
			},
			want: []Permission{
				{Key: "hook:ConfigurationWillBeSaved", Tier: TierPrivileged, Values: []string{"fail_closed"}},
				{Key: "hook:OnSAMLLogin", Tier: TierPrivileged, Values: []string{"fail_open"}},
			},
		},
		"only high-risk hooks": {
			manifest: ManifestPermissions{PluginID: "p1", StaticHooks: []string{"MessageHasBeenPosted", "UserWillLogIn"}, FailClosed: true},
			want: []Permission{
				{Key: "hook:UserWillLogIn", Tier: TierPrivileged},
				{Key: PermissionFailClosed, Tier: TierElevated},
			},
		},
		"own folder": {
			manifest: ManifestPermissions{PluginID: "p1", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"plugins/p1/b/", "plugins/p1/a/"}},
			want:     []Permission{{Key: "files:write_prefix", Tier: TierElevated, Values: []string{"plugins/p1/a/", "plugins/p1/b/"}}},
		},
		"other folder": {
			manifest: ManifestPermissions{PluginID: "p1", Scopes: []string{"files:write_prefix"}, AllowedFilestorePrefixes: []string{"exports/"}},
			want:     []Permission{{Key: "files:write_prefix", Tier: TierPrivileged, Values: []string{"exports/"}}},
		},
		"slash commands": {
			manifest: ManifestPermissions{PluginID: "p1", Scopes: []string{"commands:write"}, DeclaredCommandTriggers: []string{"github"}},
			want:     []Permission{{Key: "commands:write", Tier: TierStandard, Values: []string{"github"}}},
		},
		"v1 plugin": {
			manifest: ManifestPermissions{PluginID: "p1", LegacyFull: true},
			want:     []Permission{{Key: PermissionLegacyFull, Tier: TierPrivileged}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := ListPermissions(tc.manifest)
			require.Equal(t, tc.want, got)

			// An admin must always see what gives the plugin its tier.
			require.Equal(t, ClassifyRiskTier(tc.manifest), got[0].Tier)
		})
	}
}

func TestListPermissionsCoversRiskRegistry(t *testing.T) {
	for scope, tier := range ScopeRisk {
		m := ManifestPermissions{PluginID: "p1", Scopes: []string{scope}}
		if tier == TierStandard {
			continue
		}
		require.NotEmpty(t, ListPermissions(m), scope)
		require.Equal(t, ClassifyRiskTier(m), ListPermissions(m)[0].Tier, scope)
	}
}

func TestJustificationKeys(t *testing.T) {
	m := ManifestPermissions{
		PluginID:       "p1",
		Scopes:         []string{"posts:read", "users:read", "kv:own"},
		DatabaseAccess: DatabaseAccessAllTables,
		StaticHooks:    []string{"UserWillLogIn", "MessageHasBeenPosted"},
		FailClosed:     true,
	}
	require.Equal(t, []string{"database_access", "hook:UserWillLogIn", "fail_closed", "posts:read"}, MissingJustifications(m, map[string]string{"posts:read": "  "}))

	all := map[string]string{
		"database_access":    "Builds reports from all messages.",
		"hook:UserWillLogIn": "Checks each login against the directory.",
		"fail_closed":        "Blocks messages that can't be checked.",
		"posts:read":         "Looks up the message behind an issue.",
	}
	require.Empty(t, MissingJustifications(m, all))
	require.Empty(t, UnknownJustifications(m, all))

	all["posts:write"] = "Posts updates about an issue."
	require.Equal(t, []string{"posts:write"}, UnknownJustifications(m, all))

	runner := ManifestPermissions{PluginID: "p1", LegacyFull: true, DatabaseAccess: DatabaseAccessAllTables, IsolationLevel: IsolationShared}
	require.Empty(t, MissingJustifications(runner, nil))
}

func TestReviewDigest(t *testing.T) {
	base := func() PermissionSnapshot {
		return PermissionSnapshot{
			Name:           "GitHub",
			Version:        "1.0.0",
			Permissions:    ManifestPermissions{PluginID: "github", Scopes: []string{"posts:read", "users:read"}},
			Justifications: map[string]string{"posts:read": "Looks up a message."},
		}
	}
	digest := base().ReviewDigest()

	same := base()
	same.Permissions.Scopes = []string{"users:read", "posts:read"}
	require.Equal(t, digest, same.ReviewDigest(), "order must not matter")

	for name, change := range map[string]func(*PermissionSnapshot){
		"name":    func(s *PermissionSnapshot) { s.Name = "Github" },
		"version": func(s *PermissionSnapshot) { s.Version = "1.0.1" },
		"scopes":  func(s *PermissionSnapshot) { s.Permissions.Scopes = []string{"posts:read"} },
		"fail policy": func(s *PermissionSnapshot) {
			s.Permissions.StaticHooks = []string{"OnSAMLLogin"}
			s.Permissions.HookFailPolicies = map[string]string{"OnSAMLLogin": "fail_open"}
		},
		"justification": func(s *PermissionSnapshot) { s.Justifications["posts:read"] = "Something else." },
	} {
		s := base()
		change(&s)
		require.NotEqual(t, digest, s.ReviewDigest(), name)
	}
}

func TestNetworkPermissions(t *testing.T) {
	approved := ManifestPermissions{PluginID: "com.example.plugin", Scopes: []string{"config:site"}, EgressHosts: []string{"api.example.com", "*.example.org"}}
	require.Equal(t, TierElevated, ClassifyRiskTier(approved))
	require.Contains(t, ListPermissions(approved), Permission{Key: PermissionEgressHosts, Tier: TierElevated, Values: []string{"*.example.org", "api.example.com"}})
	require.Equal(t, []string{PermissionEgressHosts}, MissingJustifications(approved, nil))

	fewer, more, metrics := approved, approved, approved
	fewer.EgressHosts = approved.EgressHosts[:1]
	more.EgressHosts = []string{"api.example.com", "*.example.org", "example.net"}
	metrics.CoreMetrics = true
	require.True(t, isStrictNarrowing(approved, fewer))
	require.False(t, isStrictNarrowing(approved, more))
	require.False(t, isStrictNarrowing(approved, metrics))
	require.True(t, isStrictNarrowing(metrics, approved))

	require.Equal(t, TierPrivileged, ClassifyRiskTier(metrics))
	require.Equal(t, Permission{Key: PermissionCoreMetrics, Tier: TierPrivileged}, ListPermissions(metrics)[0])
}
