// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	pb "github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestEndpointSliceNonEmptyGuardAndDNSResolveNow(t *testing.T) {
	// EndpointSlice non-empty guard.
	es := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice, Port: "8443"})
	defer es.Close()
	require.True(t, es.UpdateEndpoints([]string{"10.0.0.1", "10.0.0.2"}))
	require.Equal(t, []string{"10.0.0.1:8443", "10.0.0.2:8443"}, es.Endpoints())

	// Transient empty slice must be ignored.
	require.False(t, es.UpdateEndpoints(nil))
	require.Equal(t, int64(1), es.EmptyGuardDrops())
	require.Equal(t, []string{"10.0.0.1:8443", "10.0.0.2:8443"}, es.Endpoints())

	// DNS fallback mode with immediate debounced ResolveNow().
	var curIP atomic.Value
	curIP.Store([]string{"10.0.1.1"})
	dns := NewEndpointResolver(ResolverConfig{
		Mode:            ModeDNS,
		Host:            "mm-plugin-demo.mattermost.svc",
		Port:            "8443",
		RefreshInterval: 30 * time.Second,
		Debounce:        5 * time.Millisecond,
		Lookup: func(_ context.Context, _ string) ([]string, error) {
			return curIP.Load().([]string), nil
		},
	})
	defer dns.Close()
	require.Equal(t, []string{"10.0.1.1:8443"}, dns.Endpoints())

	curIP.Store([]string{"10.0.1.2"})
	dns.ResolveNow()
	require.Eventually(t, func() bool {
		eps := dns.Endpoints()
		return len(eps) == 1 && eps[0] == "10.0.1.2:8443"
	}, time.Second, 5*time.Millisecond)
}

func TestBridgeV1SchemaSkewExcludedHooksAndHeaderRule(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("test-ca", 24*time.Hour)
	require.NoError(t, err)

	pluginSAN := registry.SANForPlugin("com.mattermost.demo", "mattermost")
	coreSAN := "mm-core.mattermost.svc"

	srvCert, srvKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cliCert, cliKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour)
	require.NoError(t, err)

	srvDir, cliDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(srvDir, srvCert, srvKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cliDir, cliCert, cliKey, ca.CertPEM))

	srvReloader, err := mtls.NewCertReloader(srvDir)
	require.NoError(t, err)
	defer func() { _ = srvReloader.Close() }()
	cliReloader, err := mtls.NewCertReloader(cliDir)
	require.NoError(t, err)
	defer func() { _ = cliReloader.Close() }()

	mux := http.NewServeMux()
	mux.HandleFunc("/echo-headers", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "auth="+r.Header.Get("Authorization")+"|cookie="+r.Header.Get("Cookie")+"|uid="+r.Header.Get("Mattermost-User-Id"))
	})

	grpcSrv := grpc.NewServer(grpc.Creds(credentials.NewTLS(srvReloader.ServerTLSConfig())))
	pb.RegisterBridgeServiceServer(grpcSrv, NewBridgeGRPCService(BridgeServerConfig{
		SchemaVersion: BridgeSchemaVersion,
		Handler: func(_ context.Context, methodID string, payload []byte) ([]byte, error) {
			return append([]byte("ok:"+methodID+":"), payload...), nil
		},
		Implemented: func() []string { return []string{"MessageWillBePosted", "ServeHTTP"} },
		HTTPHandler: mux,
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = grpcSrv.Serve(ln) }()
	defer grpcSrv.Stop()

	resolver := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice})
	defer resolver.Close()
	resolver.UpdateEndpoints([]string{ln.Addr().String()})

	client := NewBridgeClient("com.mattermost.demo", pluginSAN, cliReloader, resolver)
	defer func() { _ = client.Close() }()

	// 1. Valid Bridge protobuf/gRPC call + Implemented succeeds.
	out, err := client.Call(context.Background(), "MessageWillBePosted", []byte("hello"))
	require.NoError(t, err)
	require.Equal(t, []byte("ok:MessageWillBePosted:hello"), out)

	impl, err := client.Implemented(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"MessageWillBePosted", "ServeHTTP"}, impl)

	// 2. FileWillBeUploaded is allowed over Bridge; OnSharedChannels* remains excluded.
	out, err = client.Call(context.Background(), "FileWillBeUploaded", []byte("chunk"))
	require.NoError(t, err)
	require.Equal(t, []byte("ok:FileWillBeUploaded:chunk"), out)
	_, err = client.Call(context.Background(), "OnSharedChannelsSyncMsg", nil)
	require.ErrorIs(t, err, ErrMethodExcluded)

	// 3. Schema version skew rejected cleanly without corrupting stream.
	skewClient := NewBridgeClient("com.mattermost.demo", pluginSAN, cliReloader, resolver)
	defer func() { _ = skewClient.Close() }()
	skewClient.SetSchemaVersion(BridgeSchemaVersion + 99)
	_, err = skewClient.Call(context.Background(), "MessageWillBePosted", []byte("hello"))
	require.ErrorIs(t, err, ErrSchemaMismatch)

	// Valid client keeps working right after skew rejection.
	out, err = client.Call(context.Background(), "MessageWillBePosted", []byte("still-good"))
	require.NoError(t, err)
	require.Equal(t, []byte("ok:MessageWillBePosted:still-good"), out)

	// 4. gRPC streaming ServeHTTP proxy header sanitization: strip session cookie/token, preserve non-session Bearer.
	proxy := NewPluginReverseProxy(
		pluginSAN,
		cliReloader,
		resolver,
		func(auth string) bool { return auth == "Bearer mm-session-secret" },
		func(_ *http.Request) string { return "user-123" },
	)

	// Case A: non-session Bearer preserved, MMAUTHTOKEN cookie stripped.
	reqA := httptest.NewRequest(http.MethodGet, "http://core/echo-headers", nil)
	reqA.Header.Set("Authorization", "Bearer external-oauth-token")
	reqA.Header.Set("Cookie", "MMAUTHTOKEN=secret; MMUSERID=u1; custom=keepme")
	reqA.Header.Set("Mattermost-User-Id", "spoofed-admin")
	recA := httptest.NewRecorder()
	proxy.ServeHTTP(recA, reqA)
	require.Equal(t, http.StatusOK, recA.Code)
	require.Equal(t, "auth=Bearer external-oauth-token|cookie=custom=keepme|uid=user-123", recA.Body.String())

	// Case B: Mattermost session Bearer stripped.
	reqB := httptest.NewRequest(http.MethodGet, "http://core/echo-headers", nil)
	reqB.Header.Set("Authorization", "Bearer mm-session-secret")
	recB := httptest.NewRecorder()
	proxy.ServeHTTP(recB, reqB)
	require.Equal(t, http.StatusOK, recB.Code)
	require.Equal(t, "auth=|cookie=|uid=user-123", recB.Body.String())
}

func TestPluginReverseProxy_AuditContextForwarding(t *testing.T) {
	ca, err := mtls.GenerateInternalCA("audit-ca", 24*time.Hour)
	require.NoError(t, err)
	pluginSAN := registry.SANForPlugin("com.mattermost.audit", "mattermost")
	coreSAN := "mm-core.mattermost.svc"

	srvCert, srvKey, err := ca.IssueLeafCert(pluginSAN, 24*time.Hour, net.ParseIP("127.0.0.1"))
	require.NoError(t, err)
	cliCert, cliKey, err := ca.IssueLeafCert(coreSAN, 24*time.Hour)
	require.NoError(t, err)

	srvDir, cliDir := t.TempDir(), t.TempDir()
	require.NoError(t, mtls.WriteCertDir(srvDir, srvCert, srvKey, ca.CertPEM))
	require.NoError(t, mtls.WriteCertDir(cliDir, cliCert, cliKey, ca.CertPEM))

	srvReloader, err := mtls.NewCertReloader(srvDir)
	require.NoError(t, err)
	defer func() { _ = srvReloader.Close() }()
	cliReloader, err := mtls.NewCertReloader(cliDir)
	require.NoError(t, err)
	defer func() { _ = cliReloader.Close() }()

	mux := http.NewServeMux()
	mux.HandleFunc("/audit-echo", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "uid="+r.Header.Get(HeaderMattermostUserID)+
			"|sid="+r.Header.Get(HeaderMattermostSessionID)+
			"|rid="+r.Header.Get(HeaderRequestID)+
			"|rip="+r.Header.Get(HeaderRealIP)+
			"|xff="+r.Header.Get(HeaderForwardedFor))
	})

	grpcSrv := grpc.NewServer(grpc.Creds(credentials.NewTLS(srvReloader.ServerTLSConfig())))
	pb.RegisterBridgeServiceServer(grpcSrv, NewBridgeGRPCService(BridgeServerConfig{
		HTTPHandler: mux,
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = grpcSrv.Serve(ln) }()
	defer grpcSrv.Stop()

	resolver := NewEndpointResolver(ResolverConfig{Mode: ModeEndpointSlice})
	defer resolver.Close()
	resolver.UpdateEndpoints([]string{ln.Addr().String()})

	proxy := NewPluginReverseProxyWithAuditContext(
		pluginSAN,
		cliReloader,
		resolver,
		nil,
		func(_ *http.Request) AuditContext {
			return AuditContext{
				UserID:    "u-real",
				SessionID: "sess-trusted-42",
				RequestID: "req-trusted-99",
				ClientIP:  "203.0.113.7",
			}
		},
	)

	req := httptest.NewRequest(http.MethodGet, "http://core/audit-echo", nil)
	req.RemoteAddr = "198.51.100.2:54321"
	req.Header.Set(HeaderMattermostUserID, "u-spoofed")
	req.Header.Set(HeaderMattermostSessionID, "sess-spoofed")
	req.Header.Set(HeaderRequestID, "req-spoofed")
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "uid=u-real|sid=sess-trusted-42|rid=req-trusted-99|rip=203.0.113.7|xff=203.0.113.7, 198.51.100.2", rec.Body.String())

	// Default NewPluginReverseProxy also forwards SessionId, RequestId, and RemoteAddr IP.
	defaultProxy := NewPluginReverseProxy(pluginSAN, cliReloader, resolver, nil, func(_ *http.Request) string { return "u-def" })
	req2 := httptest.NewRequest(http.MethodGet, "http://core/audit-echo", nil)
	req2.RemoteAddr = "198.51.100.9:12345"
	req2.Header.Set(HeaderMattermostSessionID, "sess-def")
	req2.Header.Set(HeaderRequestID, "req-def")
	rec2 := httptest.NewRecorder()
	defaultProxy.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)
	require.Equal(t, "uid=u-def|sid=sess-def|rid=req-def|rip=198.51.100.9|xff=198.51.100.9", rec2.Body.String())
}
