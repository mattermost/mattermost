// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestBuildPluginV2Grant(t *testing.T) {
	manifest := func(scopes ...string) *model.Manifest {
		return &model.Manifest{Id: "com.example.p", ProtocolVersion: 2, Permissions: &model.ManifestPermissions{APIScopes: scopes}}
	}
	entry := func(scopes ...string) *registry.PluginEntry {
		return &registry.PluginEntry{PluginID: "com.example.p", Runtime: registry.RuntimeNative, ProtocolVersion: 2, Scopes: scopes}
	}
	scopesOf := func(m *model.Manifest, e *registry.PluginEntry) []string {
		grant := buildPluginV2Grant(m, e)
		require.ElementsMatch(t, grant.Manifest.Scopes, mapKeys(grant.Scopes), "consent covers what is enforced")
		return grant.Manifest.Scopes
	}

	require.ElementsMatch(t, []string{"posts:read", "lifecycle:register"}, scopesOf(nil, entry("posts:read")))
	require.ElementsMatch(t, []string{"posts:read", "lifecycle:register"}, scopesOf(manifest("posts:read"), entry("posts:read", "users:write")),
		"the registry can't give a plugin more than its manifest asks for")

	t.Run("a v1 plugin in the runner has the permissions of its registry entry", func(t *testing.T) {
		runner := &registry.PluginEntry{PluginID: "com.example.p", Runtime: registry.RuntimeRunner, Hooks: []string{"MessageHasBeenPosted"}}
		m := &model.Manifest{Id: "com.example.p", Permissions: &model.ManifestPermissions{APIScopes: []string{"posts:read"}}}
		require.Equal(t, manifestPermissionsFromRegistryEntry(runner), buildPluginV2Grant(m, runner).Manifest)
	})

	t.Run("wider database access in the registry needs its own approval", func(t *testing.T) {
		m, e := manifest("posts:read"), entry("posts:read")
		e.DatabaseAccess = contract.DatabaseAccessAllTables
		grant := buildPluginV2Grant(m, e)
		require.Equal(t, contract.TierPrivileged, contract.ClassifyRiskTier(grant.Manifest))
		require.NotEqual(t, ManifestPermissionsFromModel(m).PermissionsSHA256(), grant.Manifest.PermissionsSHA256())
	})

	t.Run("an entry can carry every permission in the hash", func(t *testing.T) {
		m := manifest("files:write_prefix", "commands:register")
		m.Hooks = []string{"OnSAMLLogin"}
		m.Permissions.AllowedFilestorePrefixes = []string{"plugins/com.example.p/"}
		m.Permissions.DeclaredCommandTriggers = []string{"join"}
		m.Permissions.HookFailPolicies = map[string]string{"OnSAMLLogin": model.HookFailOpen}
		m.Permissions.DatabaseAccess = contract.DatabaseAccessAllTables
		m.Permissions.Privileged = true
		e := entry("files:write_prefix", "commands:register")
		e.Hooks = []string{"OnSAMLLogin"}
		e.AllowedFilestorePrefixes = []string{"plugins/com.example.p/"}
		e.DeclaredCommandTriggers = []string{"join"}
		e.HookFailPolicies = map[string]string{"OnSAMLLogin": model.HookFailOpen}
		e.DatabaseAccess = contract.DatabaseAccessAllTables
		e.Privileged = true
		want := ManifestPermissionsFromModel(m).PermissionsSHA256()
		require.Equal(t, want, buildPluginV2Grant(nil, e).Manifest.PermissionsSHA256())
		require.Equal(t, want, buildPluginV2Grant(m, e).Manifest.PermissionsSHA256())
	})
}

func mapKeys(m map[string]struct{}) []string {
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestRegistryApprovalIsBoundToTheHashAndNeverOverridesAnAdmin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	s := th.Server
	require.NoError(t, s.ensurePluginV2Services())
	consent := s.PluginV2ConsentEvaluator()
	store := &pluginV2ConsentStore{scoped: s.pluginV2ScopedGateway, consent: consent}
	allowPrivileged := func(allow bool) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(allow) })
	}

	v1 := func(id string) registry.PluginEntry {
		return registry.PluginEntry{PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner, Namespace: "mm", ConsentApproved: true, PrivilegedApproved: true}
	}
	native := func(id string, scopes ...string) registry.PluginEntry {
		return registry.PluginEntry{PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, Namespace: "mm", ConsentApproved: true, Scopes: scopes}
	}
	hash := func(e registry.PluginEntry) string {
		return manifestPermissionsFromRegistryEntry(&e).PermissionsSHA256()
	}
	reg := registry.NewOperatorRegistry()
	call := func(e registry.PluginEntry) error {
		require.NoError(t, reg.Upsert(e))
		s.refreshPluginV2Grant(reg, e.PluginID)
		return store.Check(e.PluginID)
	}
	approve := func(id, sha string) {
		require.NoError(t, s.ApprovePluginV2Permissions(contract.ApprovalRecord{
			PluginID: id, PermissionsSHA256: sha, Tier: contract.TierPrivileged, ApprovedBy: "admin", PrivilegedAcknowledged: true,
		}))
	}
	revoke := func(id string) error {
		_, err := s.RevokePluginV2Permissions(t.Context(), id, "", contract.ApprovalActor{ID: "admin"})
		return err
	}
	allowPrivileged(true)

	t.Run("hash", func(t *testing.T) {
		e := v1("com.example.hash")
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired, "no hash")
		e.PermissionsSHA256 = strings.Repeat("a", 64)
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired, "another hash")
		recs, err := consent.ListApprovals(t.Context(), e.PluginID)
		require.NoError(t, err)
		require.Empty(t, recs)
		e.PermissionsSHA256 = hash(e)
		require.NoError(t, call(e))
	})

	t.Run("without consent_approved or privileged_approved", func(t *testing.T) {
		e := v1("com.example.flags")
		e.PermissionsSHA256 = hash(e)
		e.ConsentApproved = false
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired)
		e.ConsentApproved, e.PrivilegedApproved = true, false
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired)
		e.PrivilegedApproved = true
		require.NoError(t, call(e))
	})

	t.Run("a revoke lasts for every hash until an admin approves again", func(t *testing.T) {
		e := native("com.example.revoked", "users:read_email")
		e.PermissionsSHA256 = hash(e)
		require.NoError(t, call(e))
		require.NoError(t, revoke(e.PluginID))
		require.ErrorIs(t, store.Check(e.PluginID), gateway.ErrConsentRequired)
		s.pluginV2GrantEntries = nil // as after a restart
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired)

		e.Scopes = append(e.Scopes, "posts:write")
		e.PermissionsSHA256 = hash(e)
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired, "a new version")

		approve(e.PluginID, e.PermissionsSHA256)
		require.NoError(t, store.Check(e.PluginID))
		e.Scopes = append(e.Scopes, "users:write")
		e.PermissionsSHA256 = hash(e)
		require.NoError(t, call(e), "an admin approved the plugin after the revoke")
	})

	t.Run("a registry that was reloaded with fewer scopes takes them away", func(t *testing.T) {
		e := native("com.example.narrow", "posts:write", "users:read_email")
		e.PermissionsSHA256 = hash(e)
		require.NoError(t, call(e))
		e.Scopes = e.Scopes[:1]
		e.PermissionsSHA256 = hash(e)
		require.NoError(t, call(e))
		grant, _ := s.pluginV2ScopedGateway.GetGrant(e.PluginID)
		require.NotContains(t, grant.Scopes, "users:read_email")
	})

	t.Run("AllowPrivilegedPlugins", func(t *testing.T) {
		allowPrivileged(false)
		e := v1("com.example.switch")
		e.PermissionsSHA256 = hash(e)
		require.ErrorIs(t, call(e), gateway.ErrConsentRequired)
		recs, err := consent.ListApprovals(t.Context(), e.PluginID)
		require.NoError(t, err)
		require.Empty(t, recs)
		allowPrivileged(true)
		require.NoError(t, call(e))
		allowPrivileged(false)
		require.ErrorIs(t, store.Check(e.PluginID), gateway.ErrConsentRequired)
		allowPrivileged(true)
	})
}

func TestRevokeReachesOtherNodesThroughTheClusterMessage(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	require.NoError(t, th.Server.ensurePluginV2Services())
	node1 := th.Server.PluginV2ConsentEvaluator()
	node2 := &Server{pluginV2Consent: contract.NewConsentEvaluator()}
	require.NoError(t, node2.pluginV2Consent.SetStore(t.Context(), contract.NewPGApprovalStore(th.Server.Store().GetInternalMasterDB())))

	mp := contract.ManifestPermissions{PluginID: "com.example.p", Scopes: []string{"posts:write"}}
	sha := mp.PermissionsSHA256()
	require.NoError(t, node1.RecordApproval(contract.ApprovalRecord{PluginID: mp.PluginID, PermissionsSHA256: sha, Tier: contract.ClassifyRiskTier(mp), ApprovedBy: "admin"}))
	require.True(t, node2.pluginV2Consent.EvaluateCall(mp, sha).Allowed)

	_, err := th.Server.RevokePluginV2Permissions(t.Context(), mp.PluginID, sha, contract.ApprovalActor{ID: "admin"})
	require.NoError(t, err)
	require.False(t, node1.EvaluateCall(mp, sha).Allowed)
	node2.clusterPluginV2ApprovalChangedHandler(&model.ClusterMessage{
		Event: clusterEventPluginV2ApprovalChanged, Props: map[string]string{"plugin_id": mp.PluginID},
	})
	require.False(t, node2.pluginV2Consent.EvaluateCall(mp, sha).Allowed)
}

func TestPluginHTTPFromTheRunnerReachesAnotherPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	tearDown, ids, errs := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"io"
			"net/http"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusTeapot)
			_, _ = io.WriteString(w, r.Header.Get("Mattermost-Plugin-ID")+" "+r.URL.Path+" "+r.URL.RawQuery+" "+string(body))
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) })
	defer tearDown()
	require.NoError(t, errs[0])

	const callerID, coreSAN = "com.example.caller", "mm-core-gateway.mm.svc"
	ca, err := mtls.GenerateInternalCA("ca", time.Hour)
	require.NoError(t, err)
	reloader := func(san string, ips ...net.IP) *mtls.CertReloader {
		cert, key, issueErr := ca.IssueLeafCert(san, time.Hour, ips...)
		require.NoError(t, issueErr)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		r, reloadErr := mtls.NewCertReloader(dir)
		require.NoError(t, reloadErr)
		t.Cleanup(func() { _ = r.Close() })
		return r
	}
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{PluginID: callerID, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner, Namespace: "mm"}))
	gw := th.App.NewPluginV2GatewayServer(gateway.ServerConfig{Registry: reg, Logger: th.Server.Log()}, contract.NewMemoryDurableKVService(), contract.NewLeaseService())
	srv := gw.NewGRPCServer(reloader(coreSAN, net.ParseIP("127.0.0.1")))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()
	cli := gateway.NewClient(ln.Addr().String(), coreSAN, reloader(registry.SANForPlugin(callerID, "mm")))
	defer func() { _ = cli.Close() }()

	get := func(path string) (int, string) {
		req, reqErr := http.NewRequest(http.MethodPost, "http://plugin.local"+path, strings.NewReader("hello"))
		require.NoError(t, reqErr)
		req.Header.Set("Mattermost-Plugin-ID", "spoofed")
		resp, relayErr := cli.RelayPluginHTTP(t.Context(), req)
		require.NoError(t, relayErr)
		defer resp.Body.Close()
		body, readErr := io.ReadAll(resp.Body)
		require.NoError(t, readErr)
		return resp.StatusCode, string(body)
	}
	status, body := get("/" + ids[0] + "/api/v1/100%25?a=b")
	require.Equal(t, http.StatusTeapot, status)
	require.Equal(t, callerID+" /api/v1/100% a=b hello", body)

	status, _ = get("/com.example.missing/api")
	require.Equal(t, http.StatusNotFound, status)
}

func TestPluginV2GatewayStartsWithAnEmptyRegistry(t *testing.T) {
	for name, content := range map[string]string{"empty file": "", "no plugins": "schema_version: 1\nplugins: []\n"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.yaml")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
			ca, err := mtls.GenerateInternalCA("ca", time.Hour)
			require.NoError(t, err)
			cert, key, err := ca.IssueLeafCert("mm-core-gateway.mm.svc", time.Hour, net.ParseIP("127.0.0.1"))
			require.NoError(t, err)
			tlsDir := t.TempDir()
			require.NoError(t, mtls.WriteCertDir(tlsDir, cert, key, ca.CertPEM))

			th := SetupConfig(t, func(cfg *model.Config) {
				cfg.PluginSettings.EnablePluginV2 = new(true)
				cfg.PluginSettings.PluginV2GatewayListenAddress = new(":0")
				cfg.PluginSettings.PluginV2GatewayTLSDir = new(tlsDir)
				cfg.PluginSettings.PluginV2RegistryPath = new(path)
			})
			require.NotNil(t, th.Server.PluginV2GatewayListenAddr)
			require.Empty(t, th.Server.PluginV2Registry().List())

			entry := "plugins:\n- plugin_id: com.example.p\n  placement: remote\n  runtime: native\n  namespace: mm\n"
			require.NoError(t, os.WriteFile(path, []byte(entry), 0o600))
			require.Eventually(t, func() bool {
				_, ok := th.Server.PluginV2Registry().Get("com.example.p")
				return ok
			}, 5*time.Second, 20*time.Millisecond, "a plugin that the Operator adds later is picked up")
		})
	}
}
