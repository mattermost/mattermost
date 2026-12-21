// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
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

	ts := httptest.NewUnstartedServer(gw)
	ts.EnableHTTP2 = true
	ts.TLS = coreReloader.ServerTLSConfig()
	ts.StartTLS()
	defer ts.Close()

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:   cliReloader.ClientTLSConfig(coreSAN),
			ForceAttemptHTTP2: true,
		},
	}

	callRPC := func(rpc string, reqBody any) (int, []byte) {
		t.Helper()
		raw, err := json.Marshal(reqBody)
		require.NoError(t, err)
		resp, err := client.Post(ts.URL+gateway.V2RPCPathPrefix+rpc, "application/json", bytes.NewReader(raw))
		require.NoError(t, err)
		defer resp.Body.Close()
		out, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, out
	}

	t.Run("GetConfig live on /_mm/gateway.v2/rpc/", func(t *testing.T) {
		code, body := callRPC("GetConfig", map[string]any{})
		require.Equal(t, http.StatusOK, code, string(body))
		var resp gateway.V2SiteConfigResponse
		require.NoError(t, json.Unmarshal(body, &resp))
		assert.Equal(t, "https://mm.example.test", resp.SiteURL)
	})

	t.Run("GetServerVersion live returns non-empty semver", func(t *testing.T) {
		code, body := callRPC("GetServerVersion", map[string]any{})
		require.Equal(t, http.StatusOK, code, string(body))
		var resp gateway.V2ServerVersionResponse
		require.NoError(t, json.Unmarshal(body, &resp))
		assert.Regexp(t, `^\d+\.\d+\.\d+`, resp.Version)
	})

	t.Run("GetOwnPluginConfig live", func(t *testing.T) {
		code, body := callRPC("GetOwnPluginConfig", gateway.V2GetOwnPluginConfigRequest{})
		require.Equal(t, http.StatusOK, code, string(body))
		var resp gateway.V2GetOwnPluginConfigResponse
		require.NoError(t, json.Unmarshal(body, &resp))
		assert.Equal(t, true, resp.Config["enablepublicsharedboards"])
	})

	t.Run("KVSet and KVGet live", func(t *testing.T) {
		code, body := callRPC("KVSet", gateway.V2KVSetRequest{Key: "k1", Value: []byte("v1")})
		require.Equal(t, http.StatusOK, code, string(body))
		code, body = callRPC("KVGet", gateway.V2KVGetRequest{Key: "k1"})
		require.Equal(t, http.StatusOK, code, string(body))
		var resp gateway.V2KVGetResponse
		require.NoError(t, json.Unmarshal(body, &resp))
		assert.True(t, resp.Found)
		assert.Equal(t, []byte("v1"), resp.Value)
	})

	t.Run("LeaseAcquire and LeaseRelease live", func(t *testing.T) {
		code, body := callRPC("LeaseAcquire", gateway.V2LeaseRequest{Key: "job-1", HolderID: "pod-a", TTLSeconds: 30})
		require.Equal(t, http.StatusOK, code, string(body))
		var resp gateway.V2LeaseResponse
		require.NoError(t, json.Unmarshal(body, &resp))
		assert.True(t, resp.Acquired)

		code, body = callRPC("LeaseRelease", gateway.V2LeaseRequest{Key: "job-1", HolderID: "pod-a"})
		require.Equal(t, http.StatusOK, code, string(body))
	})

	t.Run("V2PropertyBackend is wired (not ErrPropertiesNotConfigured)", func(t *testing.T) {
		code, body := callRPC("GetPropertyGroup", gateway.V2GetPropertyGroupRequest{
			Name: model.DeprecatedCPAPropertyGroupName,
		})
		require.Equal(t, http.StatusInternalServerError, code)
		assert.Contains(t, string(body), "deprecated")
		assert.NotContains(t, string(body), gateway.ErrPropertiesNotConfigured.Error())
	})

	t.Run("ungranted scope rejected with 403", func(t *testing.T) {
		code, _ := callRPC("CreatePost", gateway.V2CreatePostRequest{ChannelID: "c1", Message: "hi"})
		assert.Equal(t, http.StatusForbidden, code)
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

func TestPluginV2GatewayServerStartupAndRunnerE2E(t *testing.T) {
	const (
		pluginID        = "com.mattermost.v2e2e"
		unconsentedID   = "com.mattermost.unconsented"
		namespace       = "mattermost"
		coreSAN         = "mm-core-gateway.mattermost.svc"
		expectedSiteURL = "https://core-e2e.example.test"
	)

	ca, err := mtls.GenerateInternalCA("mm-p0-gateway-e2e", 24*time.Hour)
	require.NoError(t, err)

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	pluginSAN := registry.SANForPlugin(pluginID, namespace)
	pluginCert, pluginKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	unconsentedSAN := registry.SANForPlugin(unconsentedID, namespace)
	unconsentedCert, unconsentedKey, err := ca.IssueLeafCert(unconsentedSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)

	coreTLSDir := t.TempDir()
	pluginTLSDir := t.TempDir()
	unconsentedTLSDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreTLSDir, coreCert, coreKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(pluginTLSDir, pluginCert, pluginKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(unconsentedTLSDir, unconsentedCert, unconsentedKey, ca.CertPEM))

	registryPath := filepath.Join(t.TempDir(), "registry.yaml")
	registryYAML := fmt.Sprintf(`plugins:
  - plugin_id: %s
    placement: remote
    runtime: runner
    namespace: %s
    consent_approved: true
  - plugin_id: %s
    placement: remote
    runtime: runner
    namespace: %s
    consent_approved: false
`, pluginID, namespace, unconsentedID, namespace)
	require.NoError(t, os.WriteFile(registryPath, []byte(registryYAML), 0600))

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginV2Gateway = true
		cfg.ServiceSettings.SiteURL = new(expectedSiteURL)
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
		cfg.PluginSettings.PluginV2GatewayTLSDir = new(coreTLSDir)
		cfg.PluginSettings.PluginV2RegistryPath = new(registryPath)
	}).InitBasic(t)

	require.NotNil(t, th.Server.PluginV2GatewayListenAddr)
	require.NotNil(t, th.Server.PluginV2Registry())
	entry, ok := th.Server.PluginV2Registry().Get(pluginID)
	require.True(t, ok)
	assert.Equal(t, pluginSAN, entry.SAN)

	bundleDir := t.TempDir()
	pluginBin := filepath.Join(bundleDir, "backend.exe")
	const v1PluginCode = `
package main

import (
	"fmt"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type E2EPlugin struct {
	plugin.MattermostPlugin
}

func (p *E2EPlugin) OnActivate() error {
	cfg := p.API.GetConfig()
	if cfg == nil || cfg.ServiceSettings.SiteURL == nil || *cfg.ServiceSettings.SiteURL == "" {
		return fmt.Errorf("missing SiteURL from Core gateway")
	}
	if appErr := p.API.KVSet("activated_site", []byte(*cfg.ServiceSettings.SiteURL)); appErr != nil {
		return fmt.Errorf("KVSet failed: %s", appErr.Error())
	}
	return nil
}

func (p *E2EPlugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	u, appErr := p.API.GetUser(args.UserId)
	if appErr != nil {
		return nil, appErr
	}
	return &model.CommandResponse{
		Text: fmt.Sprintf("hello:%s:%s", u.Username, args.Command),
	}, nil
}

func (p *E2EPlugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, _ *http.Request) {
	val, appErr := p.API.KVGet("activated_site")
	if appErr != nil {
		http.Error(w, appErr.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = fmt.Fprintf(w, "ok:%s", string(val))
}

func main() {
	plugin.ClientMain(&E2EPlugin{})
}
`
	utils.CompileGoVersion(t, "", v1PluginCode, pluginBin)
	manifestJSON := fmt.Sprintf(`{"id": %q, "server": {"executable": "backend.exe"}}`, pluginID)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), []byte(manifestJSON), 0600))

	pluginRel, err := mtls.NewCertReloader(pluginTLSDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pluginRel.Close() })

	gwURL := "https://" + th.Server.PluginV2GatewayListenAddr.String()
	gwClient := gateway.NewClient(gwURL, coreSAN, pluginRel)

	sup, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{
		BundleDir:     bundleDir,
		GatewayClient: gwClient,
		Logger:        th.App.Log(),
	})
	require.NoError(t, err)

	r := runner.NewRunner(runner.Config{
		TLSAddr:   "127.0.0.1:0",
		ProbeAddr: "127.0.0.1:0",
		Reloader:  pluginRel,
		Target:    sup,
	})
	require.NoError(t, r.Start())
	t.Cleanup(func() {
		drainCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = r.Drain(drainCtx)
	})

	readyResp, err := http.Get("http://" + r.ProbeAddr() + "/readyz")
	require.NoError(t, err)
	_ = readyResp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, readyResp.StatusCode)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, r.Activate(ctx))

	readyResp, err = http.Get("http://" + r.ProbeAddr() + "/readyz")
	require.NoError(t, err)
	_ = readyResp.Body.Close()
	assert.Equal(t, http.StatusOK, readyResp.StatusCode)

	kvRow, storeErr := th.App.Srv().Store().Plugin().Get(pluginID, "activated_site")
	require.NoError(t, storeErr)
	assert.Equal(t, expectedSiteURL, string(kvRow.Value))

	res := transport.NewEndpointResolver(transport.ResolverConfig{Mode: transport.ModeEndpointSlice})
	t.Cleanup(res.Close)
	res.UpdateEndpoints([]string{r.TLSAddr()})

	bridgeClient := transport.NewBridgeClient(pluginID, pluginSAN, th.Server.pluginV2CertReloader, res)
	hooks, _, hooksCloser := plugin.NewRPCClientHooks(bridgeClient.Call, th.App.Log(), nil)
	t.Cleanup(func() { _ = hooksCloser.Close() })

	cmdResp, appErr := hooks.ExecuteCommand(&plugin.Context{}, &model.CommandArgs{
		UserId:  th.BasicUser.Id,
		Command: "/v2e2e ping",
	})
	require.Nil(t, appErr)
	require.NotNil(t, cmdResp)
	assert.Equal(t, fmt.Sprintf("hello:%s:/v2e2e ping", th.BasicUser.Username), cmdResp.Text)

	proxy := transport.NewPluginReverseProxy(
		pluginSAN,
		th.Server.pluginV2CertReloader,
		res,
		func(_ string) bool { return true },
		func(_ *http.Request) string { return th.BasicUser.Id },
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	proxy.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok:"+expectedSiteURL, rec.Body.String())

	unconsentedRel, err := mtls.NewCertReloader(unconsentedTLSDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = unconsentedRel.Close() })
	unconsentedClient := gateway.NewClient(gwURL, coreSAN, unconsentedRel)
	_, err = unconsentedClient.CallLegacyAPI(ctx, "GetConfig", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}
