// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func buildTestPluginBundleBytes(t *testing.T, manifest *model.Manifest) []byte {
	t.Helper()
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	files := []testFile{
		{Name: "plugin.json", Body: string(raw)},
	}
	if manifest.Webapp != nil && manifest.Webapp.BundlePath != "" {
		files = append(files, testFile{Name: manifest.Webapp.BundlePath, Body: "console.log('test-plugin');"})
	}
	r := makeInMemoryGzipTarFile(t, files)
	b, err := io.ReadAll(r)
	require.NoError(t, err)
	return b
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestPluginV2BuildOperatorDesiredPlugin(t *testing.T) {
	tests := []struct {
		name             string
		manifest         *model.Manifest
		pluginCfg        map[string]any
		regEntry         *registry.PluginEntry
		enabled          bool
		wantProtocol     int
		wantRuntime      string
		wantDBTier       string
		wantPrivApproved bool
		wantConsent      bool
		wantReplicas     int32
		wantMaxReplicas  int32
	}{
		{
			name: "v1 bundle defaults to runner and none db tier",
			manifest: &model.Manifest{
				Id:      "com.example.v1",
				Name:    "V1 Plugin",
				Version: "1.0.0",
				Runtime: "go-plugin",
			},
			enabled:          false,
			wantProtocol:     1,
			wantRuntime:      "runner",
			wantDBTier:       "none",
			wantPrivApproved: false,
			wantConsent:      false, // v1 LegacyFull is Critical tier unless approved
			wantReplicas:     0,
			wantMaxReplicas:  0,
		},
		{
			name: "v2 standard bundle auto-routes to native and standard consent",
			manifest: &model.Manifest{
				Id:              "com.example.v2std",
				Name:            "V2 Standard",
				Version:         "2.0.0",
				ProtocolVersion: 2,
				Runtime:         "native",
				Permissions: &model.ManifestPermissions{
					APIScopes:    []string{"posts:read"},
					DatabaseTier: "durable_kv",
				},
				Props: map[string]any{
					"replicas":     2,
					"max_replicas": 6,
				},
			},
			enabled:          true,
			wantProtocol:     2,
			wantRuntime:      "native",
			wantDBTier:       "none",
			wantPrivApproved: false,
			wantConsent:      true,
			wantReplicas:     2,
			wantMaxReplicas:  6,
		},
		{
			name: "v2 own_tables bundle with config replica overrides",
			manifest: &model.Manifest{
				Id:              "com.example.v2db",
				Name:            "V2 Own Tables",
				Version:         "2.1.0",
				ProtocolVersion: 2,
				Permissions: &model.ManifestPermissions{
					APIScopes:    []string{"posts:read", "posts:write"},
					DatabaseTier: "own_tables",
				},
				Props: map[string]any{
					"replicas":     1,
					"max_replicas": 2,
				},
			},
			pluginCfg: map[string]any{
				"replicas":         float64(3),
				"max_replicas":     float64(8),
				"consent_approved": true,
			},
			enabled:          true,
			wantProtocol:     2,
			wantRuntime:      "native",
			wantDBTier:       "own_tables",
			wantPrivApproved: false,
			wantConsent:      true,
			wantReplicas:     3,
			wantMaxReplicas:  8,
		},
		{
			name: "privileged manifest never self-approves without admin config or registry",
			manifest: &model.Manifest{
				Id:              "com.example.priv",
				Name:            "Privileged Plugin",
				Version:         "1.2.0",
				ProtocolVersion: 2,
				Permissions: &model.ManifestPermissions{
					DatabaseTier: "privileged",
					Privileged:   true,
				},
			},
			enabled:          false,
			wantProtocol:     2,
			wantRuntime:      "native",
			wantDBTier:       "privileged",
			wantPrivApproved: false,
			wantConsent:      false,
			wantReplicas:     0,
			wantMaxReplicas:  0,
		},
		{
			name: "privileged plugin approved via registry",
			manifest: &model.Manifest{
				Id:              "com.example.priv-approved",
				Name:            "Privileged Approved",
				Version:         "1.2.0",
				ProtocolVersion: 2,
				Permissions: &model.ManifestPermissions{
					DatabaseTier: "privileged",
					Privileged:   true,
				},
			},
			regEntry: &registry.PluginEntry{
				PluginID:           "com.example.priv-approved",
				Placement:          registry.PlacementRemote,
				Runtime:            registry.RuntimeNative,
				ProtocolVersion:    2,
				Privileged:         true,
				PrivilegedApproved: true,
				ConsentApproved:    true,
			},
			enabled:          true,
			wantProtocol:     2,
			wantRuntime:      "native",
			wantDBTier:       "privileged",
			wantPrivApproved: true,
			wantConsent:      true,
			wantReplicas:     0,
			wantMaxReplicas:  0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := Setup(t)
			if tc.pluginCfg != nil {
				th.App.UpdateConfig(func(cfg *model.Config) {
					if cfg.PluginSettings.Plugins == nil {
						cfg.PluginSettings.Plugins = map[string]map[string]any{}
					}
					cfg.PluginSettings.Plugins[tc.manifest.Id] = tc.pluginCfg
				})
			}
			if tc.regEntry != nil {
				reg := registry.NewOperatorRegistry()
				require.NoError(t, reg.Upsert(*tc.regEntry))
				th.Server.pluginV2Mu.Lock()
				th.Server.pluginV2Registry = reg
				th.Server.pluginV2Mu.Unlock()
			}

			got := th.App.ch.buildOperatorDesiredPlugin(tc.manifest, tc.enabled, nil, true)
			assert.Equal(t, tc.manifest.Id, got.PluginID)
			assert.Equal(t, tc.manifest.Version, got.Version)
			assert.Equal(t, tc.enabled, got.Enabled)
			assert.Equal(t, gateway.SourceBundle, got.Source)
			assert.Equal(t, tc.wantProtocol, got.ProtocolVersion)
			assert.Equal(t, tc.wantRuntime, got.Runtime)
			assert.Equal(t, tc.wantDBTier, got.DatabaseTier)
			assert.Equal(t, tc.wantPrivApproved, got.PrivilegedApproved)
			assert.Equal(t, tc.wantConsent, got.ConsentApproved)
			assert.Equal(t, tc.wantReplicas, got.Replicas)
			assert.Equal(t, tc.wantMaxReplicas, got.MaxReplicas)
			assert.Len(t, got.PermissionsSHA256, 64)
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
		assert.Equal(t, "none", p.DatabaseTier)
		assert.False(t, p.PrivilegedApproved)
		assert.Len(t, p.PermissionsSHA256, 64)

		streamed := fetchBundle(t, p.BundleURL, v1SHA)
		assert.Equal(t, v1Bytes, streamed)

		th.App.UpdateConfig(func(cfg *model.Config) {
			if cfg.PluginSettings.Plugins == nil {
				cfg.PluginSettings.Plugins = map[string]map[string]any{}
			}
			cfg.PluginSettings.Plugins[v1ID] = map[string]any{
				"replicas":         2,
				"max_replicas":     4,
				"consent_approved": true,
			}
		})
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

	t.Run("native v2 own_tables and privileged approval propagation", func(t *testing.T) {
		v2ID := "com.example.console-v2-db"
		v2Manifest := &model.Manifest{
			Id:              v2ID,
			Name:            "Console V2 Own Tables",
			Version:         "2.0.0",
			ProtocolVersion: 2,
			Runtime:         "native",
			Permissions: &model.ManifestPermissions{
				APIScopes:    []string{"posts:read"},
				DatabaseTier: "own_tables",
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
				DatabaseTier: "privileged",
				Privileged:   true,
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
		assert.Equal(t, "own_tables", v2Got.DatabaseTier)
		assert.False(t, v2Got.PrivilegedApproved)
		assert.Equal(t, int32(2), v2Got.Replicas)
		assert.Equal(t, int32(5), v2Got.MaxReplicas)
		assert.Equal(t, v2SHA, v2Got.BundleSHA256)
		assert.Equal(t, v2Bytes, fetchBundle(t, v2Got.BundleURL, v2SHA))

		privGot := byID[privID]
		assert.Equal(t, 2, privGot.ProtocolVersion)
		assert.Equal(t, "native", privGot.Runtime)
		assert.Equal(t, "privileged", privGot.DatabaseTier)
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
		privPerms := ManifestPermissionsFromModel(privManifest)
		_, approveErr := th.App.ApprovePluginV2PermissionsFromAPI(context.Background(), privID, "sysadmin", &model.PluginV2ApproveRequest{
			PermissionsSHA256:      privPerms.PermissionsSHA256(),
			PrivilegedAcknowledged: true,
		})
		require.Nil(t, approveErr)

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

		require.Nil(t, th.App.ch.RemovePlugin(v2ID))
		require.Nil(t, th.App.ch.RemovePlugin(privID))

		desired = fetchDesired(t)
		assert.Empty(t, desired.Plugins)
	})
}
