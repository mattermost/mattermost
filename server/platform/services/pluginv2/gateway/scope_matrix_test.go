// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestGateway_RPCScopeNegativeMatrix_All74RPCs(t *testing.T) {
	svc := pb.File_gateway_proto.Services().ByName("CoreGatewayService")
	require.NotNil(t, svc)

	auth := contract.NewActorTokenAuthority("k1", []byte("cluster-secret-key-0123456789abcdef"))
	consent := contract.NewConsentEvaluator()
	gw := contract.NewScopedGateway(auth, consent, nil, nil)

	m := contract.ManifestPermissions{
		PluginID:       "com.test.zero_scopes",
		Scopes:         nil,
		IsolationLevel: contract.IsolationNone,
	}
	gw.RegisterGrant(contract.PluginGrant{
		PluginID: m.PluginID,
		Scopes:   map[string]struct{}{},
		Manifest: m,
	})

	methods := svc.Methods()
	require.GreaterOrEqual(t, methods.Len(), 74)
	for i := range methods.Len() {
		meth := methods.Get(i)
		rpcName := string(meth.Name())
		protoScope, ok := proto.GetExtension(meth.Options(), pb.E_RequiredScope).(string)
		require.True(t, ok && protoScope != "", "RPC %s missing required_scope", rpcName)

		tableScope, exists := contract.RPCScopeTable[rpcName]
		require.True(t, exists, "RPC %s missing from contract.RPCScopeTable", rpcName)
		require.Equal(t, protoScope, tableScope, "RPC %s proto scope != RPCScopeTable", rpcName)

		_, _, err := gw.AuthorizeRPC(m.PluginID, rpcName, "")
		if protoScope == contract.ScopeKVOwn {
			require.NoError(t, err, "KV is available to every plugin")
			continue
		}
		require.ErrorIs(t, err, contract.ErrScopeDenied, "RPC %s must deny when scope %s is absent", rpcName, protoScope)
	}
}

func TestGateway_MetricsInterceptorRecordsPluginMethodAndCode(t *testing.T) {
	before := testutil.ToFloat64(GatewayRPCRequestsTotal.WithLabelValues("com.test.metrics", "GetPost", codes.PermissionDenied.String()))
	observeGatewayRPC("com.test.metrics", "/mattermost.plugin.v2.CoreGatewayService/GetPost", status.Error(codes.PermissionDenied, "denied"), 5*time.Millisecond)
	after := testutil.ToFloat64(GatewayRPCRequestsTotal.WithLabelValues("com.test.metrics", "GetPost", codes.PermissionDenied.String()))
	require.Equal(t, before+1, after)
}

// gatewayClients starts the mTLS gateway and returns a connection for each plugin ID.
func gatewayClients(t *testing.T, cfg ServerConfig, pluginIDs ...string) map[string]*grpc.ClientConn {
	t.Helper()
	const coreSAN = "mm-core-gateway.mattermost.svc"
	ca, err := mtls.GenerateInternalCA("gw-ca", time.Hour)
	require.NoError(t, err)
	reloader := func(san string, ips ...net.IP) *mtls.CertReloader {
		cert, key, issueErr := ca.IssueLeafCert(san, time.Hour, ips...)
		require.NoError(t, issueErr)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		r, issueErr := mtls.NewCertReloader(dir)
		require.NoError(t, issueErr)
		t.Cleanup(func() { _ = r.Close() })
		return r
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := NewServer(cfg).NewGRPCServer(reloader(coreSAN, net.ParseIP("127.0.0.1")))
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)

	conns := map[string]*grpc.ClientConn{}
	for _, id := range pluginIDs {
		creds := credentials.NewTLS(reloader(registry.SANForPlugin(id, "mattermost")).ClientTLSConfig(coreSAN, "h2"))
		conn, dialErr := grpc.NewClient("passthrough:///"+ln.Addr().String(), grpc.WithTransportCredentials(creds))
		require.NoError(t, dialErr)
		t.Cleanup(func() { _ = conn.Close() })
		conns[id] = conn
	}
	return conns
}

// The bridge gives the whole v1 API and checks no scopes, so a v2 plugin must never reach it.
func TestGatewayOnlyV1PluginsReachTheLegacyBridge(t *testing.T) {
	const native, runner = "com.example.native", "com.example.runner"
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: native, Placement: registry.PlacementRemote, Namespace: "mattermost",
		Runtime: registry.RuntimeNative, ProtocolVersion: 2, Scopes: []string{"config:site"},
	}))
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: runner, Placement: registry.PlacementRemote, Namespace: "mattermost", Runtime: registry.RuntimeRunner,
	}))

	var legacyCallers, relayCallers []string
	conns := gatewayClients(t, ServerConfig{
		Registry: reg,
		LegacyHandler: func(_ context.Context, pluginID, _ string, _ []byte) ([]byte, error) {
			legacyCallers = append(legacyCallers, pluginID)
			return nil, nil
		},
		RelayHandler: func(_ context.Context, caller, _ string, _ *http.Request) (*http.Response, error) {
			relayCallers = append(relayCallers, caller)
			return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
		},
	}, native, runner)

	for id, want := range map[string]codes.Code{native: codes.PermissionDenied, runner: codes.OK} {
		_, err := pb.NewLegacyBridgeGatewayServiceClient(conns[id]).CallLegacyAPI(context.Background(), &pb.LegacyCallRequest{Method: "UpdateUserRoles"})
		require.Equal(t, want, status.Code(err), "%s: %v", id, err)

		relay := &Client{conn: conns[id], client: pb.NewLegacyBridgeGatewayServiceClient(conns[id])}
		req, err := http.NewRequest(http.MethodGet, "http://plugin.local/com.example.target/ping", nil)
		require.NoError(t, err)
		resp, err := relay.RelayPluginHTTP(context.Background(), req)
		require.Equal(t, want, status.Code(err), "%s: %v", id, err)
		if err == nil {
			require.NoError(t, resp.Body.Close())
		}
	}
	require.Equal(t, []string{runner}, legacyCallers)
	require.Equal(t, []string{runner}, relayCallers)
}

func TestGatewayRefusesServicesItDoesNotKnow(t *testing.T) {
	const runner = "com.example.runner"
	reg := registry.NewOperatorRegistry()
	entry := registry.PluginEntry{PluginID: runner, Placement: registry.PlacementRemote, Namespace: "mattermost", Runtime: registry.RuntimeRunner}
	require.NoError(t, reg.Upsert(entry))
	cert := &x509.Certificate{DNSNames: []string{registry.SANForPlugin(runner, "mattermost")}}
	ctx := peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{
		VerifiedChains: [][]*x509.Certificate{{cert}},
	}}})

	gw := NewServer(ServerConfig{Registry: reg})
	_, _, err := gw.authenticateAndAuthorize(ctx, "/mattermost.plugin.v2.NewService/Call")
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, release, err := gw.authenticateAndAuthorize(ctx, "/"+pb.LegacyBridgeGatewayService_ServiceDesc.ServiceName+"/CallLegacyAPI")
	require.NoError(t, err)
	release()
}

type panickingBackend struct{ V2CoreBackend }

func TestGatewaySurvivesAPanickingCall(t *testing.T) {
	const runner, native = "com.example.runner", "com.example.native"
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{PluginID: runner, Placement: registry.PlacementRemote, Namespace: "mattermost", Runtime: registry.RuntimeRunner}))
	logger := mlog.CreateConsoleTestLogger(t)
	conns := gatewayClients(t, ServerConfig{
		Registry: reg,
		Logger:   logger,
		LegacyHandler: func(context.Context, string, string, []byte) ([]byte, error) {
			panic("secret detail")
		},
		RelayHandler: func(context.Context, string, string, *http.Request) (*http.Response, error) {
			panic("secret detail")
		},
	}, runner)

	client := pb.NewLegacyBridgeGatewayServiceClient(conns[runner])
	for range 2 {
		_, err := client.CallLegacyAPI(context.Background(), &pb.LegacyCallRequest{Method: "InstallPlugin"})
		require.Equal(t, codes.Internal, status.Code(err))
		require.NotContains(t, err.Error(), "secret detail")
	}
	relay := &Client{conn: conns[runner], client: client}
	req, err := http.NewRequest(http.MethodGet, "http://plugin.local/com.example.target/ping", nil)
	require.NoError(t, err)
	resp, err := relay.RelayPluginHTTP(context.Background(), req)
	if err == nil {
		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		require.NoError(t, resp.Body.Close())
	}

	// The same for a local v2 plugin on its socket.
	sock := filepath.Join(t.TempDir(), "gw.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	srv := NewMode3V2GatewayGRPCServerWithToken(native, "", nil, panickingBackend{}, logger)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()
	conn, err := grpc.NewClient("unix://"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()
	for range 2 {
		_, err = pb.NewCoreGatewayServiceClient(conn).GetPost(context.Background(), &pb.GetPostRequest{PostId: "p1"})
		require.Equal(t, codes.Internal, status.Code(err))
	}
}
