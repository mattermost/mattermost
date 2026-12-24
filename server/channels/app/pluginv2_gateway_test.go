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
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.PrivacySettings.ShowEmailAddress = show
				*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "jira.internal 10.0.0.0/8"
				*cfg.ServiceSettings.EnableInsecureOutgoingConnections = show
			})
			resp, err = cli.GetConfig(ctx)
			require.NoError(t, err)
			assert.Equal(t, show, resp.ShowEmailAddress)
			assert.Equal(t, "jira.internal 10.0.0.0/8", resp.AllowedUntrustedInternalConnections)
			assert.Equal(t, show, resp.EnableInsecureOutgoingConnections)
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
		assert.Equal(t, codes.PermissionDenied, status.Code(err))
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

// A plugin that moves from v1 to v2 and back keeps its data, because both APIs use the same rows.
func TestV1AndV2ShareStoredKeys(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	const id = "com.example.kv"
	kv := contract.NewPGDurableKVService(th.App.Srv().Store().GetInternalMasterDB())
	v2 := NewPluginV2GatewayBackend(th.App, nil, kv, nil)
	ctx := t.Context()

	v1Set := func(key, value string, options model.PluginKVSetOptions) bool {
		t.Helper()
		ok, appErr := th.App.SetPluginKeyWithOptions(id, key, []byte(value), options)
		require.Nil(t, appErr)
		return ok
	}
	requireV1 := func(key string, want []byte) {
		t.Helper()
		got, err := th.App.GetPluginKey(id, key)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	requireV2 := func(key string, want []byte) {
		t.Helper()
		got, err := v2.KVGet(ctx, id, &gateway.V2KVGetRequest{Key: key})
		require.NoError(t, err)
		require.Equal(t, want != nil, got.Found)
		require.Equal(t, want, got.Value)
	}
	v2CAS := func(req gateway.V2KVCompareAndSetRequest) bool {
		t.Helper()
		resp, err := v2.KVCompareAndSet(ctx, id, &req)
		require.NoError(t, err)
		return resp.Swapped
	}
	storeRow := func(key, value string, expireAt int64) {
		t.Helper()
		_, err := th.App.Srv().Store().Plugin().SaveOrUpdate(&model.PluginKeyValue{PluginId: id, Key: key, Value: []byte(value), ExpireAt: expireAt})
		require.NoError(t, err)
	}
	expireAt := func(key string) int64 {
		t.Helper()
		row, err := th.App.Srv().Store().Plugin().Get(id, key)
		require.NoError(t, err)
		return row.ExpireAt
	}

	t.Run("v1, v2, v1", func(t *testing.T) {
		v1Set("token", "one", model.PluginKVSetOptions{})
		requireV2("token", []byte("one"))
		require.True(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "token", HasOldValue: true, OldValue: []byte("one"), NewValue: []byte("two")}))
		require.NoError(t, v2.KVSet(ctx, id, &gateway.V2KVSetRequest{Key: "new", Value: []byte("n")}))
		requireV1("token", []byte("two"))
		require.True(t, v1Set("token", "three", model.PluginKVSetOptions{Atomic: true, OldValue: []byte("two")}))
		require.False(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "token", HasOldValue: true, OldValue: []byte("two"), DeleteOnMatch: true}))

		list, err := v2.KVList(ctx, id, &gateway.V2KVListRequest{})
		require.NoError(t, err)
		require.Equal(t, []string{"new", "token"}, list.Keys)
		keys, appErr := th.App.ListPluginKeys(id, 0, 10)
		require.Nil(t, appErr)
		require.Equal(t, list.Keys, keys)

		other, err := v2.KVGet(ctx, "com.example.other", &gateway.V2KVGetRequest{Key: "token"})
		require.NoError(t, err)
		require.False(t, other.Found)

		require.NoError(t, v2.KVDelete(ctx, id, &gateway.V2KVDeleteRequest{Key: "token"}))
		requireV1("token", nil)
		require.Nil(t, th.App.DeletePluginKey(id, "new"))
		requireV2("new", nil)
	})

	t.Run("expiry", func(t *testing.T) {
		v1Set("later", "x", model.PluginKVSetOptions{ExpireInSeconds: 3600})
		requireV2("later", []byte("x"))
		storeRow("gone", "x", model.GetMillis()-1)
		requireV2("gone", nil)
		require.True(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "gone", NewValue: []byte("y"), TTLSeconds: 3600}))
		requireV1("gone", []byte("y"))
		require.InDelta(t, expireAt("later"), expireAt("gone"), float64(time.Minute.Milliseconds()))

		// Setting a value without an expiry removes the one that v1 set.
		require.NoError(t, v2.KVSet(ctx, id, &gateway.V2KVSetRequest{Key: "later", Value: []byte("z")}))
		require.Zero(t, expireAt("later"))

		storeRow("swept", "x", model.GetMillis()-1000)
		require.NoError(t, th.App.DeleteAllExpiredPluginKeys())
		var left int
		require.NoError(t, th.App.Srv().Store().GetInternalMasterDB().QueryRow("SELECT count(*) FROM PluginKeyValueStore WHERE PluginId = $1 AND PKey = 'swept'", id).Scan(&left))
		require.Zero(t, left)
	})

	t.Run("keys that were hashed before 5.6", func(t *testing.T) {
		for _, key := range []string{"get", "set", "delete", "cas", "cas-delete", "create"} {
			storeRow(getKeyHash(key), "old", 0)
			requireV1(key, []byte("old"))
			requireV2(key, []byte("old"))
		}
		require.NoError(t, v2.KVSet(ctx, id, &gateway.V2KVSetRequest{Key: "set", Value: []byte("new")}))
		require.NoError(t, v2.KVDelete(ctx, id, &gateway.V2KVDeleteRequest{Key: "delete"}))
		require.True(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "cas", HasOldValue: true, OldValue: []byte("old"), NewValue: []byte("new")}))
		require.True(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "cas-delete", HasOldValue: true, OldValue: []byte("old"), DeleteOnMatch: true}))
		require.False(t, v2CAS(gateway.V2KVCompareAndSetRequest{Key: "create", NewValue: []byte("new")}), "the key exists")
		for key, want := range map[string][]byte{"set": []byte("new"), "delete": nil, "cas": []byte("new"), "cas-delete": nil, "create": []byte("old")} {
			requireV1(key, want)
			requireV2(key, want)
			_, err := th.App.Srv().Store().Plugin().Get(id, getKeyHash(key))
			require.Error(t, err, "the hashed row of %q would come back", key)
		}
		// A row with the plain key wins, as in v1.
		storeRow(getKeyHash("set"), "older", 0)
		requireV1("set", []byte("new"))
		requireV2("set", []byte("new"))
	})

	t.Run("a key that is too long is refused", func(t *testing.T) {
		err := v2.KVSet(ctx, id, &gateway.V2KVSetRequest{Key: strings.Repeat("k", model.KeyValueKeyMaxRunes+1)})
		require.ErrorIs(t, err, contract.ErrKVInvalidKey)
	})
}
