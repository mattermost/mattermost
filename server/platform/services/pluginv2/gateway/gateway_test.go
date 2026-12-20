// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestGatewayMTLSAuthConsentAndRelay(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("gw-ca", 24*time.Hour)
	require.NoError(t, err)

	coreSAN := "mm-core-gateway.mattermost.svc"
	pluginID := "com.mattermost.demo"
	pluginSAN := registry.SANForPlugin(pluginID, "mattermost")
	unknownSAN := registry.SANForPlugin("com.evil.unregistered", "mattermost")

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	pluginCert, pluginKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour)
	require.NoError(t, err)
	unknownCert, unknownKey, err := ca.IssueLeafCert(unknownSAN, 24*time.Hour)
	require.NoError(t, err)

	coreDir, pluginDir, unknownDir := t.TempDir(), t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(pluginDir, pluginCert, pluginKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(unknownDir, unknownCert, unknownKey, ca.CertPEM))

	coreReloader, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	defer func() { _ = coreReloader.Close() }()
	pluginReloader, err := mtls.NewCertReloader(pluginDir)
	require.NoError(t, err)
	defer func() { _ = pluginReloader.Close() }()
	unknownReloader, err := mtls.NewCertReloader(unknownDir)
	require.NoError(t, err)
	defer func() { _ = unknownReloader.Close() }()

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  pluginID,
		Placement: registry.PlacementRemote,
		Namespace: "mattermost",
	}))

	consent := NewMemoryConsentStore()
	gw := NewServer(ServerConfig{
		Registry:      reg,
		Consent:       consent,
		MaxConcurrent: 1,
		LegacyHandler: func(_ context.Context, pid, method string, payload []byte) ([]byte, error) {
			return []byte(pid + ":" + method + ":" + string(payload)), nil
		},
		RelayHandler: func(_ context.Context, caller, target string, r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"X-Caller": []string{r.Header.Get("Mattermost-Plugin-ID")}},
				Body:       io.NopCloser(strings.NewReader(caller + "->" + target)),
			}, nil
		},
	})

	srv := httptest.NewUnstartedServer(gw)
	srv.EnableHTTP2 = true
	srv.TLS = coreReloader.ServerTLSConfig()
	srv.StartTLS()
	defer srv.Close()

	pluginClient := NewClient(srv.URL, coreSAN, pluginReloader)
	unknownClient := NewClient(srv.URL, coreSAN, unknownReloader)

	// 1. Unconsented plugin is rejected (403).
	_, err = pluginClient.CallLegacyAPI(context.Background(), "GetPost", []byte("p1"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "403")

	// 2. Grant Critical consent -> legacy-full call succeeds!
	require.NoError(t, consent.Approve(ConsentRecord{
		PluginID:           pluginID,
		ApprovedByUserID:   "admin-1",
		LegacyFullApproved: true,
	}))
	out, err := pluginClient.CallLegacyAPI(context.Background(), "GetPost", []byte("p1"))
	require.NoError(t, err)
	require.Equal(t, []byte("com.mattermost.demo:GetPost:p1"), out)

	// 3. Unknown SAN (even signed by same CA!) is rejected (403).
	_, err = unknownClient.CallLegacyAPI(context.Background(), "GetPost", []byte("p1"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "403")

	// 4. Inter-plugin HTTP relay stamps verified Mattermost-Plugin-ID.
	req, err := http.NewRequest(http.MethodGet, srv.URL+PluginHTTPRelayPath+"com.mattermost.target/ping", nil)
	require.NoError(t, err)
	req.Header.Set("Mattermost-Plugin-ID", "spoofed-caller")
	resp, err := pluginClient.httpClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "com.mattermost.demo->com.mattermost.target", string(body))
	require.Equal(t, pluginID, resp.Header.Get("X-Caller"))

	// 5. Enabling LegacySharedDBOptIn without shared-DB consent rejects until approved.
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:            pluginID,
		Placement:           registry.PlacementRemote,
		Namespace:           "mattermost",
		LegacySharedDBOptIn: true,
	}))
	_, err = pluginClient.CallLegacyAPI(context.Background(), "GetPost", []byte("p1"))
	require.Error(t, err)
	require.Contains(t, err.Error(), "legacySharedDBOptIn")
}
