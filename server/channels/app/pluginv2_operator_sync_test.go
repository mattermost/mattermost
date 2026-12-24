// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestPluginV2BuildOperatorDesiredPlugin(t *testing.T) {
	v2 := func(p model.ManifestPermissions, props map[string]any) *model.Manifest {
		return &model.Manifest{Id: "com.example.plugin", Version: "2.0.0", ProtocolVersion: 2, Permissions: &p, Props: props}
	}
	v1 := &model.Manifest{Id: "com.example.plugin", Version: "1.0.0"}
	elevated := model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}}
	allTables := model.ManifestPermissions{DatabaseAccess: "all_tables", Privileged: true}

	tests := []struct {
		name             string
		manifest         *model.Manifest
		pluginCfg        map[string]any
		regEntry         *registry.PluginEntry
		approve          bool
		wantProtocol     int
		wantRuntime      string
		wantAccess       string
		wantPrivApproved bool
		wantConsent      bool
		wantReplicas     int32
		wantMaxReplicas  int32
	}{
		{
			name:         "a v1 plugin runs in the runner and is not approved by default",
			manifest:     v1,
			wantProtocol: 1,
			wantRuntime:  "runner",
			wantAccess:   "all_tables",
		},
		{
			name:         "the settings of a v1 plugin do not change its database access",
			manifest:     v1,
			pluginCfg:    map[string]any{"database_access": ""},
			wantProtocol: 1,
			wantRuntime:  "runner",
			wantAccess:   "all_tables",
		},
		{
			name:             "approved v1 plugin",
			manifest:         v1,
			approve:          true,
			wantProtocol:     1,
			wantRuntime:      "runner",
			wantAccess:       "all_tables",
			wantPrivApproved: true,
			wantConsent:      true,
		},
		{
			name:            "a Standard v2 plugin needs no approval",
			manifest:        v2(model.ManifestPermissions{APIScopes: []string{"config:site"}}, map[string]any{"replicas": 2, "max_replicas": 6}),
			wantProtocol:    2,
			wantRuntime:     "native",
			wantConsent:     true,
			wantReplicas:    2,
			wantMaxReplicas: 6,
		},
		{
			name:            "approved Elevated plugin; settings override the manifest's replicas",
			manifest:        v2(elevated, map[string]any{"replicas": 1, "max_replicas": 2}),
			pluginCfg:       map[string]any{"replicas": float64(3), "max_replicas": float64(8)},
			approve:         true,
			wantProtocol:    2,
			wantRuntime:     "native",
			wantConsent:     true,
			wantReplicas:    3,
			wantMaxReplicas: 8,
		},
		{
			name:             "approved Privileged plugin",
			manifest:         v2(allTables, nil),
			approve:          true,
			wantProtocol:     2,
			wantRuntime:      "native",
			wantAccess:       "all_tables",
			wantPrivApproved: true,
			wantConsent:      true,
		},
		{
			name:         "a manifest does not approve itself",
			manifest:     v2(allTables, nil),
			wantProtocol: 2,
			wantRuntime:  "native",
			wantAccess:   "all_tables",
		},
		{
			name:         "a config key does not approve",
			manifest:     v2(allTables, nil),
			pluginCfg:    map[string]any{"consent_approved": true, "privileged_approved": true},
			wantProtocol: 2,
			wantRuntime:  "native",
			wantAccess:   "all_tables",
		},
		{
			name:     "a registry flag does not approve",
			manifest: v2(allTables, nil),
			regEntry: &registry.PluginEntry{
				PluginID: "com.example.plugin", Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative,
				ProtocolVersion: 2, Privileged: true, PrivilegedApproved: true, ConsentApproved: true,
			},
			wantProtocol: 2,
			wantRuntime:  "native",
			wantAccess:   "all_tables",
		},
		{
			name:         "settings do not widen the database access of a v2 manifest",
			manifest:     v2(model.ManifestPermissions{APIScopes: []string{"config:site"}}, nil),
			pluginCfg:    map[string]any{"database_access": "all_tables"},
			wantProtocol: 2,
			wantRuntime:  "native",
			wantConsent:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := Setup(t)
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.PluginSettings.AllowPrivilegedPlugins = new(true)
				if tc.pluginCfg != nil {
					cfg.PluginSettings.Plugins = map[string]map[string]any{tc.manifest.Id: tc.pluginCfg}
				}
			})
			require.NoError(t, th.Server.ensurePluginV2Services())
			if tc.regEntry != nil {
				reg := registry.NewOperatorRegistry()
				require.NoError(t, reg.Upsert(*tc.regEntry))
				th.Server.pluginV2Mu.Lock()
				th.Server.pluginV2Registry = reg
				th.Server.pluginV2Mu.Unlock()
			}
			if tc.approve {
				perms := th.App.ch.operatorPermissions(tc.manifest)
				require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
					PluginID:               tc.manifest.Id,
					PermissionsSHA256:      perms.PermissionsSHA256(),
					State:                  contract.ApprovalStateApproved,
					Tier:                   contract.ClassifyRiskTier(perms),
					IsolationLevel:         perms.IsolationLevel,
					ApprovedBy:             "admin",
					PrivilegedAcknowledged: true,
				}))
			}

			got := th.App.ch.buildOperatorDesiredPlugin(tc.manifest, true, nil, true)
			assert.Equal(t, tc.manifest.Id, got.PluginID)
			assert.Equal(t, tc.manifest.Version, got.Version)
			assert.True(t, got.Enabled)
			assert.Equal(t, gateway.SourceBundle, got.Source)
			assert.Equal(t, tc.wantProtocol, got.ProtocolVersion)
			assert.Equal(t, tc.wantRuntime, got.Runtime)
			assert.Equal(t, tc.wantAccess, got.DatabaseAccess)
			assert.Equal(t, tc.wantPrivApproved, got.PrivilegedApproved)
			assert.Equal(t, tc.wantConsent, got.ConsentApproved)
			assert.Equal(t, tc.wantReplicas, got.Replicas)
			assert.Equal(t, tc.wantMaxReplicas, got.MaxReplicas)
			assert.Len(t, got.PermissionsSHA256, 64)
		})
	}
}

func TestOperatorDesiredPluginHasTheHooks(t *testing.T) {
	th := Setup(t)
	policies := map[string]string{"OnSAMLLogin": model.HookFailOpen}
	for name, manifest := range map[string]*model.Manifest{
		"v1": {Id: "com.example.v1", Version: "1.0.0", Hooks: []string{"OnSAMLLogin"}},
		"v2": {Id: "com.example.v2", Version: "1.0.0", ProtocolVersion: 2, Hooks: []string{"OnSAMLLogin"}, Permissions: &model.ManifestPermissions{HookFailPolicies: policies}},
	} {
		t.Run(name, func(t *testing.T) {
			got := th.App.ch.buildOperatorDesiredPlugin(manifest, true, nil, false)
			require.Equal(t, manifest.Hooks, got.Hooks)

			// Core asks for approval of the same permissions once the Operator has written the entry.
			if name == "v1" {
				entry := &registry.PluginEntry{PluginID: got.PluginID, Placement: registry.PlacementRemote, Runtime: got.Runtime, Hooks: got.Hooks, HookFailPolicies: got.HookFailPolicies}
				require.Equal(t, got.PermissionsSHA256, manifestPermissionsFromRegistryEntry(entry).PermissionsSHA256())
			} else {
				require.Equal(t, policies, got.HookFailPolicies)
			}
		})
	}
}

func TestOperatorDesiredPluginHasTheNetworkAccess(t *testing.T) {
	th := Setup(t)
	permissions := &model.ManifestPermissions{EgressHosts: []string{"api.example.com", "*.example.org"}, CoreMetrics: true}

	v2 := th.App.ch.buildOperatorDesiredPlugin(&model.Manifest{Id: "com.example.v2", ProtocolVersion: 2, Permissions: permissions}, true, nil, false)
	require.Equal(t, []string{"*.example.org", "api.example.com"}, v2.EgressHosts)
	require.True(t, v2.CoreMetrics)
	entry := &registry.PluginEntry{PluginID: v2.PluginID, Placement: registry.PlacementRemote, Runtime: v2.Runtime, EgressHosts: v2.EgressHosts, CoreMetrics: v2.CoreMetrics}
	require.Equal(t, v2.PermissionsSHA256, manifestPermissionsFromRegistryEntry(entry).PermissionsSHA256())

	v1 := th.App.ch.buildOperatorDesiredPlugin(&model.Manifest{Id: "com.example.v1", Permissions: permissions}, true, nil, false)
	require.Empty(t, v1.EgressHosts)
	require.False(t, v1.CoreMetrics)
}

// The Operator runs a plugin only with both approvals for the hash that Core sends.
func TestOperatorGetsOnlyACurrentApproval(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = new(true) })
	require.NoError(t, th.Server.ensurePluginV2Services())
	reg := registry.NewOperatorRegistry()
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()

	const id = "com.example.v1"
	manifest := &model.Manifest{Id: id, Version: "1.0.0", Hooks: []string{"MessageHasBeenPosted"}}
	desired := func() gateway.DesiredPlugin { return th.App.ch.buildOperatorDesiredPlugin(manifest, true, nil, false) }
	approve := func(sha string, expires time.Time) {
		require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
			PluginID: id, PermissionsSHA256: sha, State: contract.ApprovalStateApproved, Tier: contract.TierPrivileged,
			ApprovedBy: "admin", ExpiresAt: expires, PrivilegedAcknowledged: true,
		}))
	}
	requireApproved := func(want bool) gateway.DesiredPlugin {
		t.Helper()
		got := desired()
		require.Equal(t, want, got.ConsentApproved)
		require.Equal(t, want, got.PrivilegedApproved)
		require.Len(t, got.PermissionsSHA256, 64)
		return got
	}

	first := requireApproved(false)
	approve(first.PermissionsSHA256, time.Time{})
	requireApproved(true)

	// The entry that the Operator writes from this has the same hash.
	entry := registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: first.Runtime, Hooks: first.Hooks,
		ConsentApproved: true, PrivilegedApproved: true, PermissionsSHA256: first.PermissionsSHA256,
	}
	require.NoError(t, reg.Upsert(entry))
	require.Equal(t, first.PermissionsSHA256, manifestPermissionsFromRegistryEntry(&entry).PermissionsSHA256())
	requireApproved(true)

	// An upgrade that adds a hook needs a new approval, although the entry still has the old hooks.
	manifest = &model.Manifest{Id: id, Version: "1.1.0", Hooks: []string{"MessageHasBeenPosted", "MessageWillBePosted"}}
	second := requireApproved(false)
	require.NotEqual(t, first.PermissionsSHA256, second.PermissionsSHA256)
	require.Equal(t, manifest.Hooks, second.Hooks)
	approve(second.PermissionsSHA256, time.Now().Add(-time.Minute))
	requireApproved(false)
	approve(second.PermissionsSHA256, time.Time{})
	requireApproved(true)

	_, err := th.Server.RevokePluginV2Permissions(t.Context(), id, second.PermissionsSHA256, contract.ApprovalActor{ID: "admin"})
	require.NoError(t, err)
	requireApproved(false)
}

// The registry has the entry of the native version until the Operator has replaced it.
func TestGoingBackFromNativeToV1(t *testing.T) {
	th := Setup(t)
	reg := registry.NewOperatorRegistry()
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()
	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.EnablePluginV2 = new(true) })
	th.Server.SetPluginV2OperatorStore(store)

	const id = "com.example.back"
	manifest := &model.Manifest{Id: id, Version: "1.0.0"}
	want := th.App.ch.buildOperatorDesiredPlugin(manifest, true, nil, false)
	require.Equal(t, registry.RuntimeRunner, want.Runtime)

	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, ManagedBy: "console",
		Scopes: []string{"posts:read"}, DeclaredCommandTriggers: []string{"old"}, AllowedFilestorePrefixes: []string{"old/"},
		Hooks: []string{"MessageHasBeenPosted"}, EgressHosts: []string{"api.example.com"},
	}))
	got := th.App.ch.buildOperatorDesiredPlugin(manifest, true, nil, false)
	assert.Equal(t, want, got)

	snapshot, ok := th.App.ch.pluginV2SnapshotForReview(manifest)
	require.True(t, ok)
	assert.Equal(t, want.PermissionsSHA256, snapshot.Permissions.PermissionsSHA256(), "an approval would be for permissions that disappear")

	// The hooks of an earlier v1 version do not count either.
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner, ManagedBy: "console", Hooks: []string{"MessageHasBeenPosted"},
	}))
	assert.Equal(t, want, th.App.ch.buildOperatorDesiredPlugin(manifest, true, nil, false))
}

// The pod downloads the bundle from Core, so Core must not wait for the pod before it publishes it.
func TestTheBundleOfARemotePluginIsPublishedBeforeItsPodRuns(t *testing.T) {
	const id = "com.example.nopod"
	h := setupRunnerSwitch(t, id)
	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	h.Server.SetPluginV2OperatorStore(store)

	manifest := &model.Manifest{Id: id, Version: "2.0.0", ProtocolVersion: 2, Runtime: "native", Permissions: &model.ManifestPermissions{
		APIScopes: []string{"posts:read"}, Justifications: map[string]string{"posts:read": "It reads posts."},
	}}
	bundle := bytes.NewReader(buildTestPluginBundleBytes(t, manifest))
	published := func() bool {
		desired, listErr := store.ListDesiredPlugins(t.Context())
		require.NoError(t, listErr)
		return slices.ContainsFunc(desired.Plugins, func(p gateway.DesiredPlugin) bool { return p.PluginID == id && p.BundleSHA256 != "" })
	}
	entry := registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, Namespace: "mattermost",
		Scopes: []string{"posts:read"}, Endpoints: []string{"127.0.0.1:1"},
	}
	h.setEntry(entry)
	_, appErr := h.App.InstallPlugin(bundle, true)
	require.NotNil(t, appErr, "a plugin without an approval must not be installed as if only its pod were missing")
	require.False(t, published())

	h.approve()
	_, appErr = h.App.InstallPlugin(bundle, true)
	require.Nil(t, appErr)
	require.True(t, published())
	require.False(t, h.App.ch.GetPluginRuntime().IsActive(id))

	// A restart copies the plugin from the file store.
	store, err = gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	h.Server.SetPluginV2OperatorStore(store)
	require.Nil(t, h.App.ch.syncPlugins())
	require.True(t, published())
}

// The registry has the entry of the native version until Core has published the v1 bundle.
func TestUploadingTheV1VersionOfANativePlugin(t *testing.T) {
	const id = "com.example.downgrade"
	h := setupRunnerSwitch(t, id)
	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	h.Server.SetPluginV2OperatorStore(store)
	desired := func() gateway.DesiredPlugin {
		t.Helper()
		p, findErr := findDesiredPlugin(t.Context(), store, id)
		require.NoError(t, findErr)
		require.NotNil(t, p)
		return *p
	}

	reloader, err := mtls.NewCertReloader(h.podCerts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reloader.Close() })
	pod := sdk.NewServer(nil)
	addr, err := pod.ServeMTLS("127.0.0.1:0", reloader, switchTestCoreName)
	require.NoError(t, err)
	require.NoError(t, pod.Activate(t.Context()))
	t.Cleanup(func() { _ = pod.Drain(context.Background()) })

	native := &model.Manifest{Id: id, Version: "2.0.0", ProtocolVersion: 2, Runtime: registry.RuntimeNative, Permissions: &model.ManifestPermissions{
		CoreMetrics: true, Justifications: map[string]string{"core_metrics": "It reads metrics."},
	}}
	_, appErr := h.App.InstallPlugin(bytes.NewReader(buildTestPluginBundleBytes(t, native)), true)
	require.NotNil(t, appErr)
	h.approve()
	entry := registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, ManagedBy: "console",
		Namespace: "mattermost", Endpoints: []string{addr}, CoreMetrics: true, Privileged: true, PrivilegedApproved: true,
	}
	h.setEntry(approvedEntry(entry))
	_, appErr = h.App.InstallPlugin(bytes.NewReader(buildTestPluginBundleBytes(t, native)), true)
	require.Nil(t, appErr)
	mp, err := h.runtime().v2.activePlugin(id)
	require.NoError(t, err)
	require.Equal(t, PluginMode4RemoteV2, mp.mode)
	require.Equal(t, registry.RuntimeNative, desired().Runtime)

	v1, err := exec.Command("tar", "-czC", filepath.Dir(h.bundleDir), id).Output()
	require.NoError(t, err)
	_, appErr = h.App.InstallPlugin(bytes.NewReader(v1), true)
	require.Nil(t, appErr)
	h.waitForMode1()
	h.runtime().SyncRemoteRegistryPlugins()
	h.waitForMode1()
	got := desired()
	assert.Equal(t, sha256Hex(v1), got.BundleSHA256)
	assert.Equal(t, registry.RuntimeRunner, got.Runtime)
	assert.Equal(t, "1.0.0", got.Version)

	h.setEntry(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner, ManagedBy: "console",
		Namespace: "mattermost", Endpoints: []string{h.podAddr},
	})
	h.startPod()
	h.approve()
	h.waitForMode2()
	got = desired()
	assert.True(t, got.ConsentApproved)
	assert.Equal(t, registry.RuntimeRunner, got.Runtime)
	assert.Equal(t, sha256Hex(v1), got.BundleSHA256)
}

// After a restore the database and the file store have the plugin, but the Operator has not made its pod
// yet. Every server has to offer the bundle, or the pod can never start.
func TestANativePluginIsPublishedBeforeItHasAPod(t *testing.T) {
	const id = "com.example.restored"
	h := setupRunnerSwitch(t, id)
	require.False(t, *h.App.Config().PluginSettings.EnablePluginV2Mode3)

	bundle := buildTestPluginBundleBytes(t, &model.Manifest{Id: id, Version: "2.0.0", ProtocolVersion: 2, Runtime: registry.RuntimeNative})
	_, appErr := h.Server.writeFile(bytes.NewReader(bundle), getBundleStorePath(id))
	require.Nil(t, appErr)

	for name, install := range map[string]func(){
		"at startup":                  func() { require.Nil(t, h.App.ch.syncPlugins()) },
		"installed by another server": func() { h.App.ch.installPluginFromClusterMessage(id) },
	} {
		t.Run(name, func(t *testing.T) {
			store, err := gateway.NewLocalOperatorBundleStore("")
			require.NoError(t, err)
			h.Server.SetPluginV2OperatorStore(store)
			install()
			require.False(t, h.runtime().IsActive(id))

			got, err := findDesiredPlugin(t.Context(), store, id)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.True(t, got.Enabled)
			assert.Equal(t, registry.RuntimeNative, got.Runtime)
			assert.Equal(t, sha256Hex(bundle), got.BundleSHA256)
			r, _, err := store.OpenBundle(t.Context(), id, got.BundleSHA256)
			require.NoError(t, err)
			require.NoError(t, r.Close())
		})
	}

	reloader, err := mtls.NewCertReloader(h.podCerts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reloader.Close() })
	pod := sdk.NewServer(nil)
	addr, err := pod.ServeMTLS("127.0.0.1:0", reloader, switchTestCoreName)
	require.NoError(t, err)
	require.NoError(t, pod.Activate(t.Context()))
	t.Cleanup(func() { _ = pod.Drain(context.Background()) })
	h.setEntry(approvedEntry(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2, ManagedBy: "console",
		Namespace: "mattermost", Endpoints: []string{addr},
	}))
	require.Eventually(t, func() bool {
		mp, activeErr := h.runtime().v2.activePlugin(id)
		return activeErr == nil && mp.mode == PluginMode4RemoteV2
	}, 30*time.Second, 50*time.Millisecond, "the plugin does not start when its pod is ready")
}

func TestARefusedPluginIsNotPublishedAtStartup(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.EnablePluginV2 = new(true) })
	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	th.Server.SetPluginV2OperatorStore(store)

	const id = "com.example.refused"
	bundle := buildTestPluginBundleBytes(t, &model.Manifest{
		Id: id, Version: "1.0.0", ProtocolVersion: 2, Runtime: registry.RuntimeNative,
		Permissions: &model.ManifestPermissions{CoreMetrics: true}, // without a justification
	})
	_, appErr := th.Server.writeFile(bytes.NewReader(bundle), getBundleStorePath(id))
	require.Nil(t, appErr)
	require.Nil(t, th.App.ch.syncPlugins())
	th.App.ch.installPluginFromClusterMessage(id)

	got, err := findDesiredPlugin(t.Context(), store, id)
	require.NoError(t, err)
	assert.Nil(t, got)
}

// changingOperatorStore changes the plugin, as another server does, just before the first write.
type changingOperatorStore struct {
	gateway.OperatorBundleStore
	change func()
}

func (s *changingOperatorStore) UpsertPlugin(ctx context.Context, p gateway.DesiredPlugin, bundle []byte) (gateway.DesiredPlugin, error) {
	if change := s.change; change != nil {
		s.change = nil
		change()
	}
	return s.OperatorBundleStore.UpsertPlugin(ctx, p, bundle)
}

// An approval or a changed setting can reach a server that still has the version from before the update.
func TestTheOperatorNeverGetsAMixOfTwoVersions(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.EnablePluginV2 = new(true) })
	const id = "com.example.mix"
	native := &model.Manifest{Id: id, Version: "2.0.0", ProtocolVersion: 2, Runtime: registry.RuntimeNative}
	v1 := &model.Manifest{Id: id, Version: "1.0.0"}
	v1Bundle := buildTestPluginBundleBytes(t, v1)
	publish := func(bundle []byte) {
		t.Helper()
		_, appErr := th.Server.writeFile(bytes.NewReader(bundle), getBundleStorePath(id))
		require.Nil(t, appErr)
	}

	for name, sync := range map[string]func(){
		"approval": func() { th.App.ch.syncPluginV2OperatorOnApprovalChange(id) },
		"enable":   func() { require.Nil(t, th.App.EnablePlugin(id)) },
		"disable":  func() { require.Nil(t, th.App.DisablePlugin(id)) },
	} {
		t.Run(name, func(t *testing.T) {
			enabled := name == "enable"
			local, err := gateway.NewLocalOperatorBundleStore("")
			require.NoError(t, err)
			th.Server.SetPluginV2OperatorStore(local)
			_, appErr := th.App.InstallPlugin(bytes.NewReader(buildTestPluginBundleBytes(t, native)), true)
			require.Nil(t, appErr)
			t.Cleanup(func() { require.Nil(t, th.App.DisablePlugin(id)) })
			check := func() {
				t.Helper()
				got, findErr := findDesiredPlugin(t.Context(), local, id)
				require.NoError(t, findErr)
				require.NotNil(t, got)
				want := th.App.ch.buildOperatorDesiredPlugin(v1, enabled, got, true)
				assert.Equal(t, enabled, got.Enabled)
				assert.Equal(t, sha256Hex(v1Bundle), got.BundleSHA256)
				assert.Equal(t, "1.0.0", got.Version)
				assert.Equal(t, registry.RuntimeRunner, got.Runtime)
				assert.Equal(t, want.PermissionsSHA256, got.PermissionsSHA256)
			}

			// Another server publishes v1 while this one is about to write.
			th.Server.SetPluginV2OperatorStore(&changingOperatorStore{OperatorBundleStore: local, change: func() {
				publish(v1Bundle)
				current, findErr := findDesiredPlugin(t.Context(), local, id)
				require.NoError(t, findErr)
				next := th.App.ch.buildOperatorDesiredPlugin(v1, !enabled, current, true)
				next.Revision = current.Revision
				_, upsertErr := local.UpsertPlugin(t.Context(), next, v1Bundle)
				require.NoError(t, upsertErr)
			}})
			sync()
			check()

			// This server has still not installed it.
			sync()
			check()
		})
	}
}

func TestManifestFromBundle(t *testing.T) {
	manifest := func(id string) string { return fmt.Sprintf(`{"id": %q}`, id) }
	for name, tc := range map[string]struct {
		files []testFile
		want  string
	}{
		"at the top":                {files: []testFile{{Name: "plugin.json", Body: manifest("top")}}, want: "top"},
		"in the only folder":        {files: []testFile{{Name: "a/plugin.json", Body: manifest("folder")}, {Name: "a/server/x", Body: "x"}}, want: "folder"},
		"at the top and in one":     {files: []testFile{{Name: "a/plugin.json", Body: manifest("folder")}, {Name: "./plugin.json", Body: manifest("top")}}, want: "top"},
		"YAML wins":                 {files: []testFile{{Name: "plugin.json", Body: manifest("json")}, {Name: "plugin.yaml", Body: "id: yaml"}}, want: "yaml"},
		"in one of two folders":     {files: []testFile{{Name: "a/plugin.json", Body: manifest("folder")}, {Name: "b/x", Body: "x"}}},
		"in a folder of the folder": {files: []testFile{{Name: "a/b/plugin.json", Body: manifest("deep")}}},
	} {
		t.Run(name, func(t *testing.T) {
			bundle, err := io.ReadAll(makeInMemoryGzipTarFile(t, tc.files))
			require.NoError(t, err)
			got, err := manifestFromBundle(bundle)
			extracted, _, appErr := extractPlugin(bytes.NewReader(bundle), t.TempDir())
			if tc.want == "" {
				require.Error(t, err)
				require.NotNil(t, appErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Id)
			if appErr == nil {
				assert.Equal(t, extracted, got)
			}
		})
	}
}

func TestPluginV2OperatorSyncDisabledWhenGatewayOff(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginV2Gateway = false
		cfg.PluginSettings.Enable = new(true)
		cfg.PluginSettings.EnableUploads = new(true)
		cfg.PluginSettings.Directory = new(t.TempDir())
		cfg.PluginSettings.ClientDirectory = new(t.TempDir())
		cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
		cfg.FileSettings.Directory = new(t.TempDir())
	})

	assert.False(t, th.App.Config().FeatureFlags.PluginV2Gateway)
	assert.Nil(t, th.Server.PluginV2OperatorStore())

	// Even if a store is manually injected, PluginV2Gateway=false must keep Mode 1 flows untouched.
	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	th.Server.SetPluginV2OperatorStore(store)

	manifest := &model.Manifest{
		Id:      "com.example.mode1-only",
		Name:    "Mode 1 Only",
		Version: "1.0.0",
	}
	bundleBytes := buildTestPluginBundleBytes(t, manifest)

	installed, appErr := th.App.InstallPlugin(bytes.NewReader(bundleBytes), false)
	require.Nil(t, appErr)
	require.Equal(t, manifest.Id, installed.Id)

	require.Nil(t, th.App.EnablePlugin(manifest.Id))
	require.Nil(t, th.App.DisablePlugin(manifest.Id))
	require.Nil(t, th.App.ch.RemovePlugin(manifest.Id))

	desired, err := store.ListDesiredPlugins(context.Background())
	require.NoError(t, err)
	assert.Empty(t, desired.Plugins)
	assert.Equal(t, int64(0), desired.Revision)
}

func TestPluginV2OperatorConsoleSyncLifecycleE2E(t *testing.T) {
	const (
		namespace = "mattermost"
		coreSAN   = "mm-core-gateway.mattermost.svc"
		opSAN     = "mm-operator.mattermost.svc"
	)

	ca, err := mtls.GenerateInternalCA("mm-operator-console-sync-e2e", 24*time.Hour)
	require.NoError(t, err)

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	opCert, opKey, err := ca.IssueLeafCert(opSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	coreTLSDir := t.TempDir()
	opTLSDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreTLSDir, coreCert, coreKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(opTLSDir, opCert, opKey, ca.CertPEM))

	registryPath := filepath.Join(t.TempDir(), "registry.yaml")
	require.NoError(t, os.WriteFile(registryPath, []byte("plugins: []\n"), 0600))

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginV2Gateway = true
		cfg.PluginSettings.Enable = new(true)
		cfg.PluginSettings.EnableUploads = new(true)
		cfg.PluginSettings.Directory = new(t.TempDir())
		cfg.PluginSettings.ClientDirectory = new(t.TempDir())
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
		cfg.PluginSettings.PluginV2GatewayTLSDir = new(coreTLSDir)
		cfg.PluginSettings.PluginV2RegistryPath = new(registryPath)
		cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
		cfg.FileSettings.Directory = new(t.TempDir())
	})

	require.NotNil(t, th.Server.PluginV2GatewayListenAddr)
	require.NotNil(t, th.Server.PluginV2OperatorStore())

	opRel, err := mtls.NewCertReloader(opTLSDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = opRel.Close() })

	opHTTPClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:   opRel.ClientTLSConfig(coreSAN),
			ForceAttemptHTTP2: true,
		},
	}
	gwURL := "https://" + th.Server.PluginV2GatewayListenAddr.String()

	fetchDesired := func(t *testing.T) gateway.DesiredPluginsResponse {
		t.Helper()
		resp, reqErr := opHTTPClient.Get(gwURL + gateway.OperatorDesiredPluginsPath)
		require.NoError(t, reqErr)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var out gateway.DesiredPluginsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
		return out
	}

	fetchBundle := func(t *testing.T, bundleURL, expectedSHA string) []byte {
		t.Helper()
		resp, reqErr := opHTTPClient.Get(gwURL + bundleURL)
		require.NoError(t, reqErr)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, expectedSHA, resp.Header.Get("X-Bundle-SHA256"))
		body, readErr := io.ReadAll(resp.Body)
		require.NoError(t, readErr)
		return body
	}

	t.Run("v1 Console install -> enable -> upgrade -> disable -> remove lifecycle", func(t *testing.T) {
		v1ID := "com.example.console-v1"
		v1Manifest := &model.Manifest{
			Id:      v1ID,
			Name:    "Console V1 Plugin",
			Version: "1.0.0",
			Webapp:  &model.ManifestWebapp{BundlePath: "webapp/dist/main.js"},
		}
		v1Bytes := buildTestPluginBundleBytes(t, v1Manifest)
		v1SHA := sha256Hex(v1Bytes)

		installed, appErr := th.App.InstallPlugin(bytes.NewReader(v1Bytes), false)
		require.Nil(t, appErr)
		require.Equal(t, v1ID, installed.Id)

		desired := fetchDesired(t)
		require.Len(t, desired.Plugins, 1)
		revAfterInstall := desired.Revision
		require.Greater(t, revAfterInstall, int64(0))

		p := desired.Plugins[0]
		assert.Equal(t, v1ID, p.PluginID)
		assert.Equal(t, "1.0.0", p.Version)
		assert.False(t, p.Enabled)
		assert.Equal(t, gateway.SourceBundle, p.Source)
		assert.Equal(t, v1SHA, p.BundleSHA256)
		assert.Equal(t, gateway.OperatorBundlesPathPrefix+v1ID+"/"+v1SHA, p.BundleURL)
		assert.Equal(t, 1, p.ProtocolVersion)
		assert.Equal(t, "runner", p.Runtime)
		assert.Equal(t, "all_tables", p.DatabaseAccess)
		assert.False(t, p.PrivilegedApproved)
		assert.Len(t, p.PermissionsSHA256, 64)

		streamed := fetchBundle(t, p.BundleURL, v1SHA)
		assert.Equal(t, v1Bytes, streamed)

		th.App.UpdateConfig(func(cfg *model.Config) {
			if cfg.PluginSettings.Plugins == nil {
				cfg.PluginSettings.Plugins = map[string]map[string]any{}
			}
			cfg.PluginSettings.Plugins[v1ID] = map[string]any{
				"replicas":     2,
				"max_replicas": 4,
			}
			cfg.PluginSettings.AllowPrivilegedPlugins = new(true)
		})
		// The Operator runs this v1 plugin, so an admin has to review it like a v2 plugin.
		statuses, listErr := th.App.ListPluginV2Approvals(context.Background())
		require.NoError(t, listErr)
		require.Len(t, statuses, 1)
		require.Equal(t, p.PermissionsSHA256, statuses[0].PermissionsSHA256)
		var keys []string
		for _, permission := range statuses[0].Permissions {
			keys = append(keys, permission.Key)
		}
		require.ElementsMatch(t, []string{contract.PermissionLegacyFull, contract.PermissionDatabaseAccess}, keys)
		_, _, approveErr := th.App.ApprovePluginV2PermissionsFromAPI(context.Background(), v1ID, contract.ApprovalActor{ID: "sysadmin", Source: contract.ApprovalSourceAdmin}, &model.PluginV2ApproveRequest{
			PermissionsSHA256: p.PermissionsSHA256,
			ReviewDigest:      statuses[0].ReviewDigest,
			ConfirmPluginID:   v1ID,
		})
		require.NoError(t, approveErr)
		require.Nil(t, th.App.EnablePlugin(v1ID))

		desired = fetchDesired(t)
		require.Len(t, desired.Plugins, 1)
		assert.Greater(t, desired.Revision, revAfterInstall)
		revAfterEnable := desired.Revision
		p = desired.Plugins[0]
		assert.True(t, p.Enabled)
		assert.True(t, p.ConsentApproved)
		assert.Equal(t, int32(2), p.Replicas)
		assert.Equal(t, int32(4), p.MaxReplicas)
		assert.Equal(t, v1SHA, p.BundleSHA256)
		assert.Equal(t, gateway.OperatorBundlesPathPrefix+v1ID+"/"+v1SHA, p.BundleURL)

		v1UpgradeManifest := &model.Manifest{
			Id:      v1ID,
			Name:    "Console V1 Plugin",
			Version: "1.1.0",
			Webapp:  &model.ManifestWebapp{BundlePath: "webapp/dist/main.js"},
		}
		v1UpgradeBytes := buildTestPluginBundleBytes(t, v1UpgradeManifest)
		v1UpgradeSHA := sha256Hex(v1UpgradeBytes)
		require.NotEqual(t, v1SHA, v1UpgradeSHA)

		_, appErr = th.App.InstallPlugin(bytes.NewReader(v1UpgradeBytes), true)
		require.Nil(t, appErr)

		desired = fetchDesired(t)
		require.Len(t, desired.Plugins, 1)
		assert.Greater(t, desired.Revision, revAfterEnable)
		revAfterUpgrade := desired.Revision
		p = desired.Plugins[0]
		assert.Equal(t, "1.1.0", p.Version)
		assert.True(t, p.Enabled)
		assert.Equal(t, v1UpgradeSHA, p.BundleSHA256)
		assert.Equal(t, gateway.OperatorBundlesPathPrefix+v1ID+"/"+v1UpgradeSHA, p.BundleURL)
		assert.Equal(t, v1UpgradeBytes, fetchBundle(t, p.BundleURL, v1UpgradeSHA))

		require.Nil(t, th.App.DisablePlugin(v1ID))

		desired = fetchDesired(t)
		require.Len(t, desired.Plugins, 1)
		assert.Greater(t, desired.Revision, revAfterUpgrade)
		revAfterDisable := desired.Revision
		p = desired.Plugins[0]
		assert.False(t, p.Enabled)
		assert.Equal(t, v1UpgradeSHA, p.BundleSHA256)

		require.Nil(t, th.App.ch.RemovePlugin(v1ID))

		desired = fetchDesired(t)
		assert.Empty(t, desired.Plugins)
		assert.Greater(t, desired.Revision, revAfterDisable)
	})

	t.Run("native v2 elevated and privileged plugins", func(t *testing.T) {
		v2ID := "com.example.console-v2-elevated"
		v2Manifest := &model.Manifest{
			Id:              v2ID,
			Name:            "Console V2 Elevated",
			Version:         "2.0.0",
			ProtocolVersion: 2,
			Runtime:         "native",
			Permissions: &model.ManifestPermissions{
				APIScopes:      []string{"posts:read"},
				Justifications: map[string]string{"posts:read": "Looks up a message for an issue."},
			},
			Props: map[string]any{
				"replicas":     2,
				"max_replicas": 5,
			},
		}
		v2Bytes := buildTestPluginBundleBytes(t, v2Manifest)
		v2SHA := sha256Hex(v2Bytes)

		_, appErr := th.App.InstallPlugin(bytes.NewReader(v2Bytes), false)
		require.Nil(t, appErr)

		privID := "com.example.console-v2-priv"
		privManifest := &model.Manifest{
			Id:              privID,
			Name:            "Console V2 Privileged",
			Version:         "2.1.0",
			ProtocolVersion: 2,
			Permissions: &model.ManifestPermissions{
				DatabaseAccess: "all_tables",
				Privileged:     true,
				Justifications: map[string]string{"database_access": "Builds reports from message history."},
			},
		}
		privBytes := buildTestPluginBundleBytes(t, privManifest)
		privSHA := sha256Hex(privBytes)

		_, appErr = th.App.InstallPlugin(bytes.NewReader(privBytes), false)
		require.Nil(t, appErr)

		desired := fetchDesired(t)
		require.Len(t, desired.Plugins, 2)

		byID := make(map[string]gateway.DesiredPlugin, len(desired.Plugins))
		for _, p := range desired.Plugins {
			byID[p.PluginID] = p
		}

		v2Got := byID[v2ID]
		assert.Equal(t, 2, v2Got.ProtocolVersion)
		assert.Equal(t, "native", v2Got.Runtime)
		assert.Empty(t, v2Got.DatabaseAccess)
		assert.False(t, v2Got.PrivilegedApproved)
		assert.Equal(t, int32(2), v2Got.Replicas)
		assert.Equal(t, int32(5), v2Got.MaxReplicas)
		assert.Equal(t, v2SHA, v2Got.BundleSHA256)
		assert.Equal(t, v2Bytes, fetchBundle(t, v2Got.BundleURL, v2SHA))

		privGot := byID[privID]
		assert.Equal(t, 2, privGot.ProtocolVersion)
		assert.Equal(t, "native", privGot.Runtime)
		assert.Equal(t, "all_tables", privGot.DatabaseAccess)
		assert.False(t, privGot.PrivilegedApproved)
		assert.False(t, privGot.ConsentApproved)
		assert.Equal(t, privSHA, privGot.BundleSHA256)
		assert.Equal(t, privBytes, fetchBundle(t, privGot.BundleURL, privSHA))

		// Config keys alone MUST NOT self-approve privileged or consent permissions.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true)
			if cfg.PluginSettings.Plugins == nil {
				cfg.PluginSettings.Plugins = map[string]map[string]any{}
			}
			cfg.PluginSettings.Plugins[privID] = map[string]any{
				"privileged_approved": true,
				"consent_approved":    true,
				"replicas":            1,
				"max_replicas":        3,
			}
		})
		// Attempting to enable without a plugin_approvals record must be refused (self-approval refused).
		require.NotNil(t, th.App.EnablePlugin(privID))

		// Admin approves the privileged plugin via System Console approvals API, which immediately updates desired state.
		privSnapshot := pluginV2SnapshotFromManifest(privManifest)
		_, _, approveErr := th.App.ApprovePluginV2PermissionsFromAPI(context.Background(), privID, contract.ApprovalActor{ID: "sysadmin", Source: contract.ApprovalSourceAdmin}, &model.PluginV2ApproveRequest{
			PermissionsSHA256: privSnapshot.Permissions.PermissionsSHA256(),
			ReviewDigest:      privSnapshot.ReviewDigest(),
			ConfirmPluginID:   privID,
		})
		require.NoError(t, approveErr)

		// Desired state reflects Console approval immediately, even before EnablePlugin.
		desiredAfterApprove := fetchDesired(t)
		for _, p := range desiredAfterApprove.Plugins {
			byID[p.PluginID] = p
		}
		assert.True(t, byID[privID].ConsentApproved)
		assert.True(t, byID[privID].PrivilegedApproved)

		require.Nil(t, th.App.EnablePlugin(privID))

		desired = fetchDesired(t)
		for _, p := range desired.Plugins {
			byID[p.PluginID] = p
		}
		privGot = byID[privID]
		assert.True(t, privGot.Enabled)
		assert.True(t, privGot.PrivilegedApproved)
		assert.True(t, privGot.ConsentApproved)
		assert.Equal(t, int32(1), privGot.Replicas)
		assert.Equal(t, int32(3), privGot.MaxReplicas)

		// Revoking the approval also updates the desired state.
		_, revokeErr := th.Server.RevokePluginV2Permissions(context.Background(), privID, "", contract.ApprovalActor{Source: contract.ApprovalSourceAdmin})
		require.NoError(t, revokeErr)
		for _, p := range fetchDesired(t).Plugins {
			byID[p.PluginID] = p
		}
		assert.False(t, byID[privID].ConsentApproved)
		assert.False(t, byID[privID].PrivilegedApproved)

		require.Nil(t, th.App.ch.RemovePlugin(v2ID))
		require.Nil(t, th.App.ch.RemovePlugin(privID))

		desired = fetchDesired(t)
		assert.Empty(t, desired.Plugins)
	})
}
