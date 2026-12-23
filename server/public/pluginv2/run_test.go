// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

// Minimal in-memory sql/driver to verify StableDB auto-wiring in sdk.Run without external Postgres.
var registerStubDriverOnce sync.Once

type stubSQLDriver struct{}
type stubSQLConn struct{}

func (stubSQLDriver) Open(string) (driver.Conn, error)  { return stubSQLConn{}, nil }
func (stubSQLConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (stubSQLConn) Close() error                        { return nil }
func (stubSQLConn) Begin() (driver.Tx, error)           { return nil, nil }
func (stubSQLConn) Ping(_ context.Context) error        { return nil }

func registerStubSQLDriver() {
	registerStubDriverOnce.Do(func() {
		sql.Register("sdk_test_stub", stubSQLDriver{})
	})
}

type mockVersionGateway struct {
	pb.UnimplementedCoreGatewayServiceServer
	version      string
	rejectReason string

	mu       sync.Mutex
	regReqs  []*pb.RegisterReplicaRequest
	onRegReq func(*pb.RegisterReplicaRequest)
}

func (m *mockVersionGateway) GetServerVersion(_ context.Context, _ *pb.EmptyRequest) (*pb.ServerVersionResponse, error) {
	return &pb.ServerVersionResponse{Version: m.version}, nil
}

func (m *mockVersionGateway) RegisterReplica(_ context.Context, req *pb.RegisterReplicaRequest) (*pb.RegisterReplicaResponse, error) {
	m.mu.Lock()
	m.regReqs = append(m.regReqs, req)
	cb := m.onRegReq
	reject := m.rejectReason
	m.mu.Unlock()
	if cb != nil {
		cb(req)
	}
	if reject != "" {
		return &pb.RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: reject,
		}, nil
	}
	return &pb.RegisterReplicaResponse{
		Accepted:       true,
		IsolationLevel: req.GetIsolationLevel(),
	}, nil
}

func startMockGRPCGatewayWithServer(t *testing.T, gw *mockVersionGateway) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	gs := grpc.NewServer()
	pb.RegisterCoreGatewayServiceServer(gs, gw)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String()
}

func startMockGRPCGateway(t *testing.T, version string) string {
	return startMockGRPCGatewayWithServer(t, &mockVersionGateway{version: version})
}

type lifecycleTestPlugin struct {
	BasePlugin

	mu          sync.Mutex
	events      []string
	serverVer   string
	sawDB       bool
	sawLogger   bool
	sawPluginID string
}

func (p *lifecycleTestPlugin) OnConfigurationChange(_ context.Context) error {
	p.mu.Lock()
	p.events = append(p.events, "OnConfigurationChange")
	p.mu.Unlock()
	return nil
}

func (p *lifecycleTestPlugin) OnActivate(ctx context.Context) error {
	ver, err := p.Gateway().GetServerVersion(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.events = append(p.events, "OnActivate")
	p.serverVer = ver
	p.sawDB = p.DB() != nil && p.DB().Primary() != nil
	p.sawLogger = p.Logger() != nil
	p.sawPluginID = p.PluginID()
	p.mu.Unlock()
	p.Logger().Info("plugin activated", "version", ver)
	return nil
}

func (p *lifecycleTestPlugin) OnDeactivate(_ context.Context) error {
	p.mu.Lock()
	p.events = append(p.events, "OnDeactivate")
	p.mu.Unlock()
	return nil
}

func (p *lifecycleTestPlugin) OnShutdown(_ context.Context) error {
	p.mu.Lock()
	p.events = append(p.events, "OnShutdown")
	p.mu.Unlock()
	return nil
}

func (p *lifecycleTestPlugin) ExecuteCommand(_ context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error) {
	return &ExecuteCommandResponse{
		ResponseType: "ephemeral",
		Text:         "echo:" + req.Command,
	}, nil
}

func (p *lifecycleTestPlugin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok:"+r.URL.Path)
}

func (p *lifecycleTestPlugin) MetricsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "my_plugin_custom_metric 7\n")
	})
}

func TestRun_UDS_FullLifecycle_FromEnv(t *testing.T) {
	registerStubSQLDriver()

	gwAddr := startMockGRPCGateway(t, "10.8.0")

	dsnFile := filepath.Join(t.TempDir(), "plugin.dsn")
	require.NoError(t, WriteDSNFile0600(dsnFile, "stub://primary"))
	udsPath := SocketPathForPlugin(t.TempDir(), "run-uds")

	t.Setenv("MM_PLUGIN_ID", "com.example.demo")
	t.Setenv("MM_PLUGIN_SOCKET_PATH", udsPath)
	t.Setenv("MM_PLUGIN_PROBE_ADDR", "127.0.0.1:0")
	t.Setenv("MM_CORE_GATEWAY_URL", "http://"+gwAddr)
	t.Setenv("MM_PLUGIN_DB_DSN_FILE", dsnFile)
	t.Setenv("MM_PLUGIN_DB_DRIVER", "sdk_test_stub")
	t.Setenv("MM_PLUGIN_DRAIN_TIMEOUT", "2s")

	plugin := &lifecycleTestPlugin{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan *Runtime, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, plugin,
			WithLogger(slog.New(slog.DiscardHandler)),
			WithOnReady(func(rt *Runtime) { readyCh <- rt }),
		)
	}()

	var rt *Runtime
	select {
	case rt = <-readyCh:
	case err := <-errCh:
		t.Fatalf("Run exited unexpectedly: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for sdk.Run ready")
	}

	require.Equal(t, ModeLocal, rt.Mode)
	require.Equal(t, udsPath, rt.ListenAddr)
	require.NotEmpty(t, rt.ProbeAddr)

	// Verify BasePlugin runtime injection & lifecycle ordering.
	plugin.mu.Lock()
	require.Equal(t, []string{"OnConfigurationChange", "OnActivate"}, plugin.events)
	require.Equal(t, "10.8.0", plugin.serverVer)
	require.True(t, plugin.sawDB)
	require.True(t, plugin.sawLogger)
	require.Equal(t, "com.example.demo", plugin.sawPluginID)
	plugin.mu.Unlock()

	// Probe server: /readyz=200 and custom /metrics from MetricsProvider.
	resp, err := http.Get("http://" + rt.ProbeAddr + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = http.Get("http://" + rt.ProbeAddr + "/metrics")
	require.NoError(t, err)
	metricsBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Contains(t, string(metricsBody), "my_plugin_custom_metric 7")

	// Typed gRPC hook invocation + gRPC health check over UDS.
	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()

	ready, err := cli.CheckReady(context.Background())
	require.NoError(t, err)
	require.True(t, ready)

	cmdResp, err := cli.ExecuteCommand(context.Background(), &ExecuteCommandRequest{Command: "/hello"})
	require.NoError(t, err)
	require.Equal(t, "echo:/hello", cmdResp.Text)

	// Graceful shutdown (SIGTERM/SIGINT) drains and calls OnShutdown, NEVER OnDeactivate.
	cancel()
	require.NoError(t, <-errCh)

	plugin.mu.Lock()
	require.Equal(t, []string{"OnConfigurationChange", "OnActivate", "OnShutdown"}, plugin.events)
	plugin.mu.Unlock()
}

func TestRun_SIGTERM_DoesNotCallOnDeactivate_OnlyExplicitDeactivateDoes(t *testing.T) {
	udsPath := SocketPathForPlugin(t.TempDir(), "deact-regression")
	gwAddr := startMockGRPCGateway(t, "10.8.0")

	t.Setenv("MM_PLUGIN_ID", "com.example.deact")
	t.Setenv("MM_PLUGIN_MODE", ModeLocal)
	t.Setenv("MM_PLUGIN_SOCKET_PATH", udsPath)
	t.Setenv("MM_PLUGIN_DRAIN_TIMEOUT", "2s")
	t.Setenv("MM_CORE_GATEWAY_URL", "http://"+gwAddr)

	plugin := &lifecycleTestPlugin{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan *Runtime, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, plugin,
			WithLogger(slog.New(slog.DiscardHandler)),
			WithOnReady(func(rt *Runtime) { readyCh <- rt }),
		)
	}()

	var rt *Runtime
	select {
	case rt = <-readyCh:
	case err := <-errCh:
		t.Fatalf("Run exited unexpectedly: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for sdk.Run ready")
	}

	// Default probe server in local mode is disabled to avoid :9090 collisions.
	require.Empty(t, rt.ProbeAddr)

	// Explicitly dispatching PluginHooksService.OnDeactivate runs OnDeactivate.
	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()
	require.NoError(t, cli.OnDeactivate(context.Background()))

	plugin.mu.Lock()
	require.Equal(t, []string{"OnConfigurationChange", "OnActivate", "OnDeactivate"}, plugin.events)
	plugin.mu.Unlock()

	// SIGTERM afterward must NOT run OnDeactivate a second time; it runs OnShutdown only.
	cancel()
	require.NoError(t, <-errCh)

	plugin.mu.Lock()
	require.Equal(t, []string{"OnConfigurationChange", "OnActivate", "OnDeactivate", "OnShutdown"}, plugin.events)
	plugin.mu.Unlock()
}

func TestRun_ModeLocalAndUDSAlias_AndListenAddrConflict(t *testing.T) {
	mode, err := NormalizeMode("local")
	require.NoError(t, err)
	require.Equal(t, ModeLocal, mode)

	mode, err = NormalizeMode("uds")
	require.NoError(t, err)
	require.Equal(t, ModeLocal, mode)

	mode, err = NormalizeMode("mtls")
	require.NoError(t, err)
	require.Equal(t, ModeMTLS, mode)

	_, err = NormalizeMode("bogus")
	require.Error(t, err)

	// MM_PLUGIN_LISTEN_ADDR set alongside local mode must fail fast.
	udsPath := SocketPathForPlugin(t.TempDir(), "conflict-uds")
	err = Run(context.Background(), &minimalMTLSPlugin{}, WithRunConfig(RunConfig{
		Mode:       ModeLocal,
		SocketPath: udsPath,
		ListenAddr: ":8443",
		ProbeAddr:  "disabled",
	}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "MM_PLUGIN_LISTEN_ADDR")

	// MM_PLUGIN_METRICS_ADDR is picked up by RunConfigFromEnv.
	t.Setenv("MM_PLUGIN_METRICS_ADDR", "127.0.0.1:19091")
	t.Setenv("MM_PLUGIN_PROBE_ADDR", "127.0.0.1:19092")
	cfg := RunConfigFromEnv()
	require.Equal(t, "127.0.0.1:19091", cfg.ProbeAddr)
}

func generateTestMTLSBundle(t *testing.T, serverSAN, clientSAN string) (serverDir, clientDir string) {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	require.NoError(t, err)
	caCert, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})

	writeLeaf := func(dir, san string, serial int64) {
		key, kErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, kErr)
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(serial),
			Subject:      pkix.Name{CommonName: san},
			DNSNames:     []string{san},
			IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		}
		der, cErr := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
		require.NoError(t, cErr)
		keyDER, mErr := x509.MarshalECPrivateKey(key)
		require.NoError(t, mErr)

		require.NoError(t, os.WriteFile(filepath.Join(dir, CertFileName), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, KeyFileName), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, CAFileName), caPEM, 0600))
	}

	serverDir = t.TempDir()
	clientDir = t.TempDir()
	writeLeaf(serverDir, serverSAN, 2)
	writeLeaf(clientDir, clientSAN, 3)
	return serverDir, clientDir
}

type minimalMTLSPlugin struct{}

func (p *minimalMTLSPlugin) MessageWillBePosted(_ context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
	return &MessageHookResponse{ModifiedMessage: "mtls:" + req.Message}, nil
}

func TestRun_MTLS_AutoConfigAndServe(t *testing.T) {
	serverSAN := "demo-plugin.mattermost.svc"
	serverDir, clientDir := generateTestMTLSBundle(t, serverSAN, "mm-core.mattermost.svc")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	readyCh := make(chan *Runtime, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, &minimalMTLSPlugin{},
			WithRunConfig(RunConfig{
				TLSDir:     serverDir,
				ListenAddr: "127.0.0.1:0",
				ProbeAddr:  "disabled",
				GatewaySAN: "mm-core.mattermost.svc",
				Logger:     slog.New(slog.DiscardHandler),
				OnReady:    func(rt *Runtime) { readyCh <- rt },
			}),
		)
	}()

	var rt *Runtime
	select {
	case rt = <-readyCh:
	case err := <-errCh:
		t.Fatalf("Run exited unexpectedly: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for mTLS sdk.Run ready")
	}

	require.Equal(t, ModeMTLS, rt.Mode)
	require.Empty(t, rt.ProbeAddr)

	clientRel, err := NewCertReloader(clientDir)
	require.NoError(t, err)
	defer func() { _ = clientRel.Close() }()

	grpcCli := NewMTLSPluginClient(rt.ListenAddr, serverSAN, clientRel)
	defer func() { _ = grpcCli.Close() }()

	ready, err := grpcCli.CheckReady(context.Background())
	require.NoError(t, err)
	require.True(t, ready)

	msgResp, err := grpcCli.MessageWillBePosted(context.Background(), &MessageHookRequest{Message: "secure"})
	require.NoError(t, err)
	require.Equal(t, "mtls:secure", msgResp.ModifiedMessage)

	cancel()
	require.NoError(t, <-errCh)
}

// A certificate of another plugin comes from the same CA, so only the name tells it apart from Core.
func TestServeMTLSAcceptsOnlyCore(t *testing.T) {
	const serverSAN, coreSAN = "victim-plugin.mattermost.svc", "mm-core.mattermost.svc"
	for name, tc := range map[string]struct {
		clientSAN string
		allowed   bool
	}{
		"Core":                    {clientSAN: coreSAN, allowed: true},
		"another plugin":          {clientSAN: "attacker-plugin.mattermost.svc"},
		"the plugin itself":       {clientSAN: serverSAN},
		"a wildcard":              {clientSAN: "*.mattermost.svc"},
		"a name that contains it": {clientSAN: "x." + coreSAN},
	} {
		t.Run(name, func(t *testing.T) {
			serverDir, clientDir := generateTestMTLSBundle(t, serverSAN, tc.clientSAN)
			serverRel, err := NewCertReloader(serverDir)
			require.NoError(t, err)
			defer func() { _ = serverRel.Close() }()
			clientRel, err := NewCertReloader(clientDir)
			require.NoError(t, err)
			defer func() { _ = clientRel.Close() }()

			called := false
			srv := NewServer(nil)
			srv.OnMessageWillBePosted(func(context.Context, *MessageHookRequest) (*MessageHookResponse, error) {
				called = true
				return &MessageHookResponse{}, nil
			})
			addr, err := srv.ServeMTLS("127.0.0.1:0", serverRel, coreSAN)
			require.NoError(t, err)
			defer func() { _ = srv.Close() }()

			cli := NewMTLSPluginClient(addr, serverSAN, clientRel)
			defer func() { _ = cli.Close() }()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err = cli.MessageWillBePosted(ctx, &MessageHookRequest{UserID: "admin"})
			require.Equal(t, tc.allowed, err == nil, "%v", err)
			require.Equal(t, tc.allowed, called)
		})
	}
}

func TestRunNeedsTheNameOfCore(t *testing.T) {
	serverDir, _ := generateTestMTLSBundle(t, "demo-plugin.mattermost.svc", "mm-core.mattermost.svc")
	err := Run(context.Background(), &minimalMTLSPlugin{}, WithRunConfig(RunConfig{TLSDir: serverDir, ListenAddr: "127.0.0.1:0", ProbeAddr: "disabled"}))
	require.ErrorContains(t, err, "MM_CORE_GATEWAY_SAN")

	for name, tc := range map[string]struct {
		cfg  RunConfig
		want string
	}{
		"explicit name": {RunConfig{GatewaySAN: "core.svc", GatewayURL: "https://10.0.0.1:8444"}, "core.svc"},
		"from the URL":  {RunConfig{GatewayURL: "https://core.svc:8444"}, "core.svc"},
		"no scheme":     {RunConfig{GatewayURL: "core.svc:8444"}, "core.svc"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := gatewayName(tc.cfg)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestRun_ValidationErrors(t *testing.T) {
	require.Error(t, Run(context.Background(), nil))

	err := Run(context.Background(), &minimalMTLSPlugin{}, WithRunConfig(RunConfig{ProbeAddr: "disabled"}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "MM_PLUGIN_SOCKET_PATH")
}

func TestRun_RegisterReplica_BeforeReadyAndRejectsMismatch(t *testing.T) {
	// 1. RegisterReplica is called before OnReady.
	var sawReadyDuringRegister bool
	var eventsMu sync.Mutex
	var events []string

	gw := &mockVersionGateway{version: "10.8.0"}
	gw.onRegReq = func(*pb.RegisterReplicaRequest) {
		eventsMu.Lock()
		events = append(events, "RegisterReplica")
		eventsMu.Unlock()
	}
	gwAddr := startMockGRPCGatewayWithServer(t, gw)

	plugin := &lifecycleTestPlugin{}
	udsPath := SocketPathForPlugin(t.TempDir(), "reg-ok")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	readyCh := make(chan *Runtime, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, plugin,
			WithRunConfig(RunConfig{
				PluginID:          "com.example.reg",
				Version:           "2.1.0",
				PermissionsSHA256: "abc123sha",
				Mode:              ModeLocal,
				SocketPath:        udsPath,
				ProbeAddr:         "127.0.0.1:0",
				GatewayURL:        "http://" + gwAddr,
				DBIsolation:       "isolated",
				Logger:            slog.New(slog.DiscardHandler),
				OnReady: func(rt *Runtime) {
					eventsMu.Lock()
					events = append(events, "OnReady")
					eventsMu.Unlock()
					readyCh <- rt
				},
			}),
		)
	}()

	select {
	case <-readyCh:
	case err := <-errCh:
		t.Fatalf("Run exited unexpectedly: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for sdk.Run ready")
	}

	require.False(t, sawReadyDuringRegister)
	eventsMu.Lock()
	require.Equal(t, []string{"RegisterReplica", "OnReady"}, events)
	eventsMu.Unlock()

	gw.mu.Lock()
	require.Len(t, gw.regReqs, 1)
	require.Equal(t, "com.example.reg", gw.regReqs[0].GetPluginId())
	require.Equal(t, "2.1.0", gw.regReqs[0].GetVersion())
	require.Equal(t, "abc123sha", gw.regReqs[0].GetPermissionsSha256())
	require.Equal(t, "isolated", gw.regReqs[0].GetIsolationLevel())
	gw.mu.Unlock()

	cancel()
	require.NoError(t, <-errCh)

	// 2. When RegisterReplica returns Accepted=false, Run fails closed and NEVER calls OnActivate/OnReady.
	rejectGW := &mockVersionGateway{
		version:      "10.8.0",
		rejectReason: "permissions_sha256 mismatch",
	}
	rejectAddr := startMockGRPCGatewayWithServer(t, rejectGW)

	rejectedPlugin := &lifecycleTestPlugin{}
	onReadyCalled := false
	err := Run(context.Background(), rejectedPlugin,
		WithRunConfig(RunConfig{
			PluginID:          "com.example.reg",
			Version:           "2.1.0",
			PermissionsSHA256: "wrong-sha",
			Mode:              ModeLocal,
			SocketPath:        SocketPathForPlugin(t.TempDir(), "reg-fail"),
			ProbeAddr:         "disabled",
			GatewayURL:        "http://" + rejectAddr,
			Logger:            slog.New(slog.DiscardHandler),
			OnReady:           func(*Runtime) { onReadyCalled = true },
		}),
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "permissions_sha256 mismatch")
	require.False(t, onReadyCalled)
	rejectedPlugin.mu.Lock()
	require.Empty(t, rejectedPlugin.events, "OnActivate must not run when RegisterReplica is rejected")
	rejectedPlugin.mu.Unlock()
}

func TestRunConfigFromEnv_DatabaseIsolation(t *testing.T) {
	for access, want := range map[string]string{"": DefaultDBIsolation, "own_tables": "isolated", "all_tables": "shared"} {
		t.Setenv("MM_PLUGIN_DB_ACCESS", access)
		require.Equal(t, want, RunConfigFromEnv().DBIsolation, access)
	}
}
