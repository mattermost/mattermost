// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/model"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestPluginV2GatewayServerLive(t *testing.T) {
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		siteURL := "https://mm.example.test"
		cfg.ServiceSettings.SiteURL = &siteURL
		if cfg.PluginSettings.Plugins == nil {
			cfg.PluginSettings.Plugins = map[string]map[string]any{}
		}
		cfg.PluginSettings.Plugins["com.mattermost.boards"] = map[string]any{
			"enablepublicsharedboards": true,
		}
	})

	ca, err := mtls.GenerateInternalCA("gw-ca", 24*time.Hour)
	require.NoError(t, err)
	coreSAN := "mm-core-gateway.mattermost.svc"
	pluginID := "com.mattermost.boards"
	pluginSAN := registry.SANForPlugin(pluginID, "mattermost")

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cliCert, cliKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour)
	require.NoError(t, err)

	coreDir, cliDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cliDir, cliCert, cliKey, ca.CertPEM))

	coreReloader, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	defer func() { _ = coreReloader.Close() }()
	cliReloader, err := mtls.NewCertReloader(cliDir)
	require.NoError(t, err)
	defer func() { _ = cliReloader.Close() }()

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  pluginID,
		Placement: registry.PlacementRemote,
		Runtime:   registry.RuntimeNative,
		Namespace: "mattermost",
	}))

	leases := contract.NewLeaseService()
	kv := contract.NewMemoryDurableKVService()
	scoped := contract.NewScopedGateway(nil, nil, nil, leases)
	scoped.RegisterGrant(contract.PluginGrant{
		PluginID: pluginID,
		Scopes: map[string]struct{}{
			"config:site":     {},
			"config:own":      {},
			"kv:own":          {},
			"leases:own":      {},
			"properties:read": {},
		},
	})

	gw := th.App.NewPluginV2GatewayServer(gateway.ServerConfig{
		Registry:      reg,
		ScopedGateway: scoped,
	}, kv, leases)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	grpcSrv := gw.NewGRPCServer(coreReloader)
	go func() { _ = grpcSrv.Serve(ln) }()
	defer grpcSrv.Stop()

	cli := sdk.NewMTLSGatewayClient(ln.Addr().String(), coreSAN, cliReloader)
	defer func() { _ = cli.Close() }()
	ctx := context.Background()

	t.Run("GetConfig live over mTLS gRPC", func(t *testing.T) {
		resp, err := cli.GetConfig(ctx)
		require.NoError(t, err)
		assert.Equal(t, "https://mm.example.test", resp.SiteURL)

		for _, show := range []bool{true, false} {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.ShowEmailAddress = show })
			resp, err = cli.GetConfig(ctx)
			require.NoError(t, err)
			assert.Equal(t, show, resp.ShowEmailAddress)
		}
	})

	t.Run("GetServerVersion live returns non-empty semver", func(t *testing.T) {
		ver, err := cli.GetServerVersion(ctx)
		require.NoError(t, err)
		assert.Regexp(t, `^\d+\.\d+\.\d+`, ver)
	})

	t.Run("GetOwnPluginConfig live", func(t *testing.T) {
		cfgMap, err := cli.GetOwnPluginConfig(ctx, "")
		require.NoError(t, err)
		assert.Equal(t, true, cfgMap["enablepublicsharedboards"])
	})

	t.Run("KVSet and KVGet live", func(t *testing.T) {
		require.NoError(t, cli.KVSet(ctx, "k1", []byte("v1"), 0))
		val, found, err := cli.KVGet(ctx, "k1")
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, []byte("v1"), val)
	})

	t.Run("LeaseAcquire and LeaseRelease live", func(t *testing.T) {
		acquired, _, err := cli.LeaseAcquire(ctx, "job-1", "pod-a", 30)
		require.NoError(t, err)
		assert.True(t, acquired)

		require.NoError(t, cli.LeaseRelease(ctx, "job-1", "pod-a"))
	})

	t.Run("V2PropertyBackend is wired (not ErrPropertiesNotConfigured)", func(t *testing.T) {
		_, err := cli.GetPropertyGroup(ctx, model.DeprecatedCPAPropertyGroupName)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "deprecated")
		assert.NotContains(t, err.Error(), gateway.ErrPropertiesNotConfigured.Error())
	})

	t.Run("ungranted scope rejected with PermissionDenied", func(t *testing.T) {
		_, err := cli.CreatePost(ctx, "", &sdk.CreatePostRequest{ChannelID: "c1", Message: "hi"})
		require.Error(t, err)
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
	})
}

func TestPluginV2GatewayServerDisabledByDefault(t *testing.T) {
	th := Setup(t)

	assert.False(t, th.App.Config().FeatureFlags.PluginV2Gateway)
	assert.Nil(t, th.Server.PluginV2GatewayListenAddr)
	assert.Nil(t, th.Server.PluginV2Registry())
	assert.Nil(t, th.Server.pluginV2GatewayServer)
}

func TestPluginV2GatewayServerStartupErrors(t *testing.T) {
	t.Run("missing tls dir fails closed", func(t *testing.T) {
		t.Setenv("MM_FEATUREFLAGS_PLUGINV2GATEWAY", "true")
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "127.0.0.1:0"
			cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
			cfg.PluginSettings.PluginV2GatewayTLSDir = new("")
		})
		require.NoError(t, err)
		t.Cleanup(s.Shutdown)

		err = s.Start()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "PluginV2GatewayTLSDir")
		assert.Nil(t, s.PluginV2GatewayListenAddr)
	})

	t.Run("missing registry file fails closed", func(t *testing.T) {
		t.Setenv("MM_FEATUREFLAGS_PLUGINV2GATEWAY", "true")
		s, err := newServerWithConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.ListenAddress = "127.0.0.1:0"
			cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
			cfg.PluginSettings.PluginV2GatewayTLSDir = new(t.TempDir())
			cfg.PluginSettings.PluginV2RegistryPath = new(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
		})
		require.NoError(t, err)
		t.Cleanup(s.Shutdown)

		err = s.Start()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "load plugin v2 registry")
		assert.Nil(t, s.PluginV2GatewayListenAddr)
	})
}

func TestPluginV2GatewayStartsBeforePluginInit(t *testing.T) {
	const (
		pluginID  = "com.mattermost.startup.remote"
		namespace = "mattermost"
		coreSAN   = "mm-core-gateway.mattermost.svc"
	)

	ca, err := mtls.GenerateInternalCA("mm-startup-order", 24*time.Hour)
	require.NoError(t, err)
	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	coreTLSDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreTLSDir, coreCert, coreKey, ca.CertPEM))

	registryPath := filepath.Join(t.TempDir(), "registry.yaml")
	registryYAML := fmt.Sprintf(`plugins:
  - plugin_id: %s
    placement: remote
    runtime: runner
    namespace: %s
    service_name: mm-plugin-startup-remote.%s.svc
    port: 8443
    endpoints:
      - 127.0.0.1:1
    consent_approved: true
`, pluginID, namespace, namespace)
	require.NoError(t, os.WriteFile(registryPath, []byte(registryYAML), 0600))

	// Place a local bundle on disk for the same plugin ID. Because registry.yaml
	// must be loaded before initPlugins runs, Core must resolve this plugin to
	// remote Mode 2 rather than starting it locally in V1PluginRuntime.
	pluginDir := t.TempDir()
	webappDir := t.TempDir()
	bundleDir := filepath.Join(pluginDir, pluginID)
	require.NoError(t, os.MkdirAll(bundleDir, 0755))
	manifestJSON := fmt.Sprintf(`{"id": %q, "name": "Startup Remote", "version": "1.0.0", "server": {"executable": "missing-local-bin"}}`, pluginID)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0600))

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginV2Gateway = true
		cfg.PluginSettings.Enable = new(true)
		cfg.PluginSettings.Directory = new(pluginDir)
		cfg.PluginSettings.ClientDirectory = new(webappDir)
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
		cfg.PluginSettings.PluginV2GatewayTLSDir = new(coreTLSDir)
		cfg.PluginSettings.PluginV2RegistryPath = new(registryPath)
		cfg.PluginSettings.PluginStates = map[string]*model.PluginState{
			pluginID: {Enable: true},
		}
	})

	require.NotNil(t, th.Server.PluginV2GatewayListenAddr)
	require.NotNil(t, th.Server.PluginV2Registry())

	// Gateway listener must be bound before initPlugins logs "Starting up plugins".
	require.NoError(t, th.TestLogger.Flush())
	entries := testlib.ParseLogEntries(t, strings.NewReader(th.LogBuffer.String()))

	gwListeningIdx, pluginInitIdx := -1, -1
	for i, e := range entries {
		if gwListeningIdx == -1 && strings.Contains(e.Msg, "Plugin v2") && strings.Contains(e.Msg, "gateway is listening") {
			gwListeningIdx = i
		}
		if pluginInitIdx == -1 && e.Msg == "Starting up plugins" {
			pluginInitIdx = i
		}
	}
	require.NotEqual(t, -1, gwListeningIdx, "expected log message for Plugin v2 gateway listening")
	require.NotEqual(t, -1, pluginInitIdx, "expected log message 'Starting up plugins'")
	require.Less(t, gwListeningIdx, pluginInitIdx, "Plugin v2 gateway must bind and load registry before plugin initialization")
}
