// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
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
