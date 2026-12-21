// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func newMTLSClient(t *testing.T, ca *mtls.InternalCA, clientSAN, serverSAN string) *http.Client {
	t.Helper()
	certPEM, keyPEM, err := ca.IssueLeafCert(clientSAN, time.Hour)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(dir, certPEM, keyPEM, ca.CertPEM))
	reloader, err := mtls.NewCertReloader(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reloader.Close() })

	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:   reloader.ClientTLSConfig(serverSAN),
			ForceAttemptHTTP2: true,
		},
	}
}

func TestOperatorDesiredPluginsAndBundlesMTLS(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("mm-test-ca", 24*time.Hour)
	require.NoError(t, err)

	const (
		coreSAN     = "mm-core-gateway.mm.svc.cluster.local"
		operatorSAN = "mm-operator.mm-system.svc.cluster.local"
		rogueSAN    = "rogue-pod.default.svc.cluster.local"
	)
	pluginASAN := registry.SANForPlugin("com.example.alpha", "mm")
	pluginBSAN := registry.SANForPlugin("com.example.beta", "mm")

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	coreDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	coreReloader, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = coreReloader.Close() })

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  "com.example.alpha",
		Placement: registry.PlacementRemote,
		Namespace: "mm",
	}))
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:  "com.example.beta",
		Placement: registry.PlacementRemote,
		Namespace: "mm",
	}))

	bundleDir := t.TempDir()
	store, err := gateway.NewLocalOperatorBundleStore(bundleDir)
	require.NoError(t, err)

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry:            reg,
		OperatorStore:       store,
		OperatorAllowedSANs: []string{operatorSAN},
		LongPollTimeout:     2 * time.Second,
	})

	srv := httptest.NewUnstartedServer(gw)
	srv.TLS = coreReloader.ServerTLSConfig()
	srv.StartTLS()
	t.Cleanup(srv.Close)

	opClient := newMTLSClient(t, ca, operatorSAN, coreSAN)
	pluginAClient := newMTLSClient(t, ca, pluginASAN, coreSAN)
	pluginBClient := newMTLSClient(t, ca, pluginBSAN, coreSAN)
	rogueClient := newMTLSClient(t, ca, rogueSAN, coreSAN)

	// 1. Dynamic install of a bundle plugin + an OCI plugin.
	bundlePayload := []byte("fake-tar-gz-bytes-for-alpha-v1")
	sum := sha256.Sum256(bundlePayload)
	alphaSHA := hex.EncodeToString(sum[:])

	ctx := context.Background()
	alpha, err := store.UpsertPlugin(ctx, gateway.DesiredPlugin{
		PluginID:           "com.example.alpha",
		Version:            "1.2.3",
		Enabled:            true,
		Source:             gateway.SourceBundle,
		PermissionsSHA256:  "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ConsentApproved:    true,
		ProtocolVersion:    1,
		DatabaseTier:       "none",
		PrivilegedApproved: false,
		Replicas:           2,
		MaxReplicas:        4,
	}, bundlePayload)
	require.NoError(t, err)
	require.Equal(t, alphaSHA, alpha.BundleSHA256)
	require.Equal(t, int64(1), alpha.Revision)
	require.Equal(t, "runner", alpha.Runtime)
	require.Equal(t, 1, alpha.ProtocolVersion)

	ociPlugin, err := store.UpsertPlugin(ctx, gateway.DesiredPlugin{
		PluginID:           "com.example.oci",
		Version:            "2.0.0",
		Enabled:            true,
		Source:             gateway.SourceOCI,
		Image:              "registry.example.com/plugins/oci@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		PermissionsSHA256:  "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
		ConsentApproved:    true,
		Runtime:            "native",
		DatabaseTier:       "privileged",
		PrivilegedApproved: true,
		Replicas:           1,
		MaxReplicas:        3,
	}, nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), ociPlugin.Revision)
	require.Equal(t, 2, ociPlugin.ProtocolVersion)

	// Narrowed DB tier validation rejects legacy compliance_views / all_tables values.
	for _, badTier := range []string{"compliance_views", "all_tables", "invalid_tier"} {
		_, badErr := store.UpsertPlugin(ctx, gateway.DesiredPlugin{
			PluginID:     "com.example.badtier",
			Source:       gateway.SourceOCI,
			DatabaseTier: badTier,
		}, nil)
		require.ErrorIs(t, badErr, gateway.ErrInvalidInput)
	}

	// 2. Operator fetches GET /v2/operator/desired-plugins.
	resp, err := opClient.Get(srv.URL + gateway.OperatorDesiredPluginsPath)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "2", resp.Header.Get("X-MM-Plugin-Revision"))

	var desired gateway.DesiredPluginsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&desired))
	require.Equal(t, int64(2), desired.Revision)
	require.Len(t, desired.Plugins, 2)
	require.Equal(t, "com.example.alpha", desired.Plugins[0].PluginID)
	require.Equal(t, gateway.SourceBundle, desired.Plugins[0].Source)
	require.Equal(t, alphaSHA, desired.Plugins[0].BundleSHA256)
	require.Equal(t, "/v2/operator/bundles/com.example.alpha/"+alphaSHA, desired.Plugins[0].BundleURL)
	require.True(t, desired.Plugins[0].ConsentApproved)
	require.Equal(t, 1, desired.Plugins[0].ProtocolVersion)
	require.Equal(t, "runner", desired.Plugins[0].Runtime)
	require.Equal(t, "none", desired.Plugins[0].DatabaseTier)
	require.False(t, desired.Plugins[0].PrivilegedApproved)
	require.Equal(t, int32(2), desired.Plugins[0].Replicas)
	require.Equal(t, int32(4), desired.Plugins[0].MaxReplicas)
	require.Equal(t, "com.example.oci", desired.Plugins[1].PluginID)
	require.Equal(t, gateway.SourceOCI, desired.Plugins[1].Source)
	require.Equal(t, ociPlugin.Image, desired.Plugins[1].Image)
	require.Equal(t, 2, desired.Plugins[1].ProtocolVersion)
	require.Equal(t, "native", desired.Plugins[1].Runtime)
	require.Equal(t, "privileged", desired.Plugins[1].DatabaseTier)
	require.True(t, desired.Plugins[1].PrivilegedApproved)
	require.Equal(t, int32(1), desired.Plugins[1].Replicas)
	require.Equal(t, int32(3), desired.Plugins[1].MaxReplicas)

	// 3. Long-poll with since_revision=2 & short timeout_ms=80 returns 304 Not Modified when unchanged.
	resp304, err := opClient.Get(srv.URL + gateway.OperatorDesiredPluginsPath + "?since_revision=2&timeout_ms=80")
	require.NoError(t, err)
	_ = resp304.Body.Close()
	require.Equal(t, http.StatusNotModified, resp304.StatusCode)

	// 4. Long-poll wakes immediately when a new revision is written concurrently.
	pollDone := make(chan *http.Response, 1)
	go func() {
		r, getErr := opClient.Get(srv.URL + gateway.OperatorDesiredPluginsPath + "?since_revision=2&timeout_ms=2000")
		if getErr == nil {
			pollDone <- r
		}
	}()
	time.Sleep(30 * time.Millisecond)
	_, err = store.UpsertPlugin(ctx, gateway.DesiredPlugin{
		PluginID:          "com.example.alpha",
		Version:           "1.2.4",
		Enabled:           true,
		Source:            gateway.SourceBundle,
		PermissionsSHA256: alpha.PermissionsSHA256,
		ConsentApproved:   true,
	}, bundlePayload)
	require.NoError(t, err)

	select {
	case r := <-pollDone:
		defer r.Body.Close()
		require.Equal(t, http.StatusOK, r.StatusCode)
		var woke gateway.DesiredPluginsResponse
		require.NoError(t, json.NewDecoder(r.Body).Decode(&woke))
		require.Equal(t, int64(3), woke.Revision)
		require.Equal(t, "1.2.4", woke.Plugins[0].Version)
	case <-time.After(2 * time.Second):
		t.Fatal("long-poll did not wake on revision update")
	}

	// 5. Bundle download succeeds for Operator SAN and for plugin-alpha's own SAN.
	bundleURL := srv.URL + alpha.BundleURL
	for name, cli := range map[string]*http.Client{"operator": opClient, "plugin-alpha": pluginAClient} {
		t.Run("bundle_fetch_"+name, func(t *testing.T) {
			r, getErr := cli.Get(bundleURL)
			require.NoError(t, getErr)
			defer r.Body.Close()
			require.Equal(t, http.StatusOK, r.StatusCode)
			require.Equal(t, alphaSHA, r.Header.Get("X-Bundle-SHA256"))
			got, readErr := io.ReadAll(r.Body)
			require.NoError(t, readErr)
			require.True(t, bytes.Equal(bundlePayload, got))
		})
	}

	// 6. Unauthorized SAN rejections (403 Forbidden).
	for name, reqFn := range map[string]func() (*http.Response, error){
		"rogue_desired_plugins":   func() (*http.Response, error) { return rogueClient.Get(srv.URL + gateway.OperatorDesiredPluginsPath) },
		"pluginA_desired_plugins": func() (*http.Response, error) { return pluginAClient.Get(srv.URL + gateway.OperatorDesiredPluginsPath) },
		"rogue_bundle":            func() (*http.Response, error) { return rogueClient.Get(bundleURL) },
		"pluginB_cross_plugin":    func() (*http.Response, error) { return pluginBClient.Get(bundleURL) },
	} {
		t.Run("unauthorized_"+name, func(t *testing.T) {
			r, getErr := reqFn()
			require.NoError(t, getErr)
			_ = r.Body.Close()
			require.Equal(t, http.StatusForbidden, r.StatusCode)
		})
	}

	// 7. Missing bundle -> 404 Not Found.
	missingURL := srv.URL + gateway.OperatorBundlesPathPrefix + "com.example.alpha/0000000000000000000000000000000000000000000000000000000000000000"
	r404, err := opClient.Get(missingURL)
	require.NoError(t, err)
	_ = r404.Body.Close()
	require.Equal(t, http.StatusNotFound, r404.StatusCode)

	// 8. Tampered on-disk bundle -> 409 Conflict (SHA-256 verified before serving).
	onDiskPath := filepath.Join(bundleDir, "com.example.alpha", alphaSHA+".tar.gz")
	require.NoError(t, os.WriteFile(onDiskPath, []byte("TAMPERED-CONTENT"), 0600))
	r409, err := opClient.Get(bundleURL)
	require.NoError(t, err)
	_ = r409.Body.Close()
	require.Equal(t, http.StatusConflict, r409.StatusCode)
}

func TestMultiplexedServerGRPCAndOperatorHTTP(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("mm-mux-ca", 24*time.Hour)
	require.NoError(t, err)

	const (
		coreSAN     = "mm-core-gateway.mm.svc"
		operatorSAN = "mm-operator.mm.svc"
	)

	coreCert, coreKey, err := ca.IssueLeafCert(coreSAN, time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	coreDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(coreDir, coreCert, coreKey, ca.CertPEM))
	coreReloader, err := mtls.NewCertReloader(coreDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = coreReloader.Close() })

	store, err := gateway.NewLocalOperatorBundleStore("")
	require.NoError(t, err)
	_, err = store.UpsertPlugin(context.Background(), gateway.DesiredPlugin{
		PluginID:           "com.example.mux",
		Version:            "1.0.0",
		Enabled:            true,
		Source:             gateway.SourceBundle,
		ProtocolVersion:    1,
		Runtime:            "runner",
		DatabaseTier:       "own_tables",
		PrivilegedApproved: false,
		Replicas:           2,
		MaxReplicas:        5,
		PermissionsSHA256:  "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		ConsentApproved:    true,
	}, []byte("mux-bundle-bytes"))
	require.NoError(t, err)

	gw := gateway.NewServer(gateway.ServerConfig{
		Registry:            registry.NewOperatorRegistry(),
		OperatorStore:       store,
		OperatorAllowedSANs: []string{operatorSAN},
	})
	httpSrv, grpcSrv := gw.NewMultiplexedServer(coreReloader)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = httpSrv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
		grpcSrv.Stop()
	})

	// 1. Operator HTTP GET /v2/operator/desired-plugins succeeds on the multiplexed listener.
	opClient := newMTLSClient(t, ca, operatorSAN, coreSAN)
	resp, err := opClient.Get("https://" + ln.Addr().String() + gateway.OperatorDesiredPluginsPath)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var desired gateway.DesiredPluginsResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&desired))
	require.Len(t, desired.Plugins, 1)
	require.Equal(t, "runner", desired.Plugins[0].Runtime)
	require.Equal(t, 1, desired.Plugins[0].ProtocolVersion)
	require.Equal(t, "own_tables", desired.Plugins[0].DatabaseTier)
	require.Equal(t, int32(2), desired.Plugins[0].Replicas)
	require.Equal(t, int32(5), desired.Plugins[0].MaxReplicas)

	// 2. gRPC Health check succeeds over mTLS on the exact same listener.
	opCert, opKey, err := ca.IssueLeafCert(operatorSAN, time.Hour)
	require.NoError(t, err)
	opDir := t.TempDir()
	require.NoError(t, mtls.WriteCertDir(opDir, opCert, opKey, ca.CertPEM))
	opReloader, err := mtls.NewCertReloader(opDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = opReloader.Close() })

	conn, err := grpc.NewClient(
		"passthrough:///"+ln.Addr().String(),
		grpc.WithTransportCredentials(credentials.NewTLS(opReloader.ClientTLSConfig(coreSAN, "h2"))),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	healthResp, err := grpc_health_v1.NewHealthClient(conn).Check(context.Background(), &grpc_health_v1.HealthCheckRequest{})
	require.NoError(t, err)
	require.Equal(t, grpc_health_v1.HealthCheckResponse_SERVING, healthResp.GetStatus())
}
