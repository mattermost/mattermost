// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
)

const (
	ServeHTTPHookMethod = "ServeHTTP"
)

var ErrSocketPathTooLong = errors.New("sdk: UDS socket path must be < 108 bytes")

// ServerTLSProvider supplies a live-reloading mTLS server configuration (satisfied by *CertReloader).
type ServerTLSProvider interface {
	ServerTLSConfig() *tls.Config
}

// HookHandler processes an inbound v2 raw hook invocation and honors ctx cancellation on deadline.
type HookHandler func(ctx context.Context, method string, payload []byte) ([]byte, error)

// HTTPProxyRequest is a convenience request struct for ProxyHTTP.
type HTTPProxyRequest struct {
	Method     string              `json:"method"`
	Path       string              `json:"path"`
	RawQuery   string              `json:"raw_query,omitempty"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       []byte              `json:"body,omitempty"`
	UserID     string              `json:"user_id,omitempty"`
	SessionID  string              `json:"session_id,omitempty"`
	RequestID  string              `json:"request_id,omitempty"`
	RemoteAddr string              `json:"remote_addr,omitempty"`
}

// HTTPProxyResponse is a convenience response struct returned from ProxyHTTP.
type HTTPProxyResponse struct {
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       []byte              `json:"body,omitempty"`
}

// ServerOption configures optional capabilities on sdk.Server.
type ServerOption func(*Server)

// WithHTTPHandler mounts the plugin's ServeHTTP handler for gRPC bidi-streaming ServeHTTP.
func WithHTTPHandler(h http.Handler) ServerOption {
	return func(s *Server) {
		s.httpHandler = h
	}
}

// WithMetricsHandler attaches a custom Prometheus/metrics http.Handler to :9090/metrics.
func WithMetricsHandler(h http.Handler) ServerOption {
	return func(s *Server) {
		s.metricsHandler = h
	}
}

// WithOnConfigurationChange registers the plugin's configuration-load hook, which Activate
// invokes BEFORE OnActivate (matching Mode 1 Core activation ordering).
func WithOnConfigurationChange(fn func(ctx context.Context) error) ServerOption {
	return func(s *Server) {
		s.onConfigChange = fn
	}
}

// WithOnActivate registers the plugin's activation hook; /readyz and gRPC health remain
// NOT_SERVING until Activate succeeds.
func WithOnActivate(fn func(ctx context.Context) error) ServerOption {
	return func(s *Server) {
		s.onActivate = fn
	}
}

// Server is the Plugin v2 Go SDK gRPC server. The same binary serves a single listener, either a
// Linux UDS (Mode 3) or Kubernetes mTLS on :8443 (Mode 4), plus an optional plaintext HTTP
// server on :9090 for probes and metrics.
type Server struct {
	handler        HookHandler
	hooksMu        sync.RWMutex
	rawHooks       map[string]HookHandler
	httpHandler    http.Handler
	metricsHandler http.Handler
	onConfigChange func(ctx context.Context) error
	onActivate     func(ctx context.Context) error

	// Typed hooks take precedence over the raw handlers and skip JSON marshaling.
	onMessageWillBePosted           func(context.Context, *MessageHookRequest) (*MessageHookResponse, error)
	onMessageWillBeUpdated          func(context.Context, *MessageHookRequest) (*MessageHookResponse, error)
	onMessageHasBeenPosted          func(context.Context, *MessageHookRequest) error
	onMessageHasBeenUpdated         func(context.Context, *MessageHookRequest) error
	onValidateMessage               func(context.Context, *MessageHookRequest) (*ValidationResponse, error)
	onExecuteCommand                func(context.Context, *ExecuteCommandRequest) (*ExecuteCommandResponse, error)
	onEntityLookup                  func(context.Context, *EntityLookupRequest) (*EntityLookupResponse, error)
	onDeliverEvent                  func(context.Context, *DeliverEventRequest) (*DeliverEventResponse, error)
	onReceiveReplicaEvent           func(context.Context, *ReplicaEvent) error
	onChannelWillBeArchived         func(context.Context, *ChannelHookRequest) (*ChannelHookResponse, error)
	onChannelWillBeRestored         func(context.Context, *ChannelHookRequest) (*ChannelHookResponse, error)
	onPropertyValuesHaveBeenUpdated func(context.Context, *PropertyValuesUpdatedRequest) error
	onGenerateSupportData           func(context.Context) (*SupportDataResponse, error)
	onInstall                       func(context.Context, *LifecycleRequest) error
	onDeactivate                    func(context.Context) error
	onFileWillBeUploaded            func(context.Context, *FileUploadRequest) (*FileUploadResponse, error)

	ready      atomic.Bool
	draining   atomic.Bool
	inFlight   atomic.Int64
	totalCalls atomic.Int64
	metrics    *SDKMetrics

	srvMu           sync.Mutex
	grpcSrv         *grpc.Server
	healthSrv       *health.Server
	udsPeerLn       *PeerCredListener
	probeSrv        *http.Server
	probeLn         net.Listener
	drainOnce       sync.Once
	spawnToken      string
	expectedPeerPID int32
}

// SetSpawnToken configures the per-spawn 256-bit authentication token required on all
// incoming gRPC requests (including Health/Check) in Mode 3 UDS.
func (s *Server) SetSpawnToken(token string) {
	s.srvMu.Lock()
	s.spawnToken = token
	s.srvMu.Unlock()
}

// SetExpectedPeerPID restricts Mode 3 UDS SO_PEERCRED acceptance to an exact peer PID
// (in addition to os.Getuid()). A value <= 0 allows any PID running as os.Getuid().
func (s *Server) SetExpectedPeerPID(pid int32) {
	s.srvMu.Lock()
	defer s.srvMu.Unlock()
	s.expectedPeerPID = pid
	if s.udsPeerLn != nil {
		s.udsPeerLn.SetAllowedPID(pid)
	}
}

// UDSPeerCredRejectedCount returns the number of UDS connections rejected by SO_PEERCRED.
func (s *Server) UDSPeerCredRejectedCount() int64 {
	s.srvMu.Lock()
	pl := s.udsPeerLn
	s.srvMu.Unlock()
	return pl.RejectedCount()
}

// WithServerPluginID sets the plugin_id label attached to SDK metrics.
func WithServerPluginID(pluginID string) ServerOption {
	return func(s *Server) {
		s.metrics.SetPluginID(pluginID)
	}
}

// Metrics returns the SDK metrics recorder labeled with plugin_id.
func (s *Server) Metrics() *SDKMetrics {
	return s.metrics
}

func NewServer(handler HookHandler, opts ...ServerOption) *Server {
	s := &Server{
		handler:   handler,
		rawHooks:  make(map[string]HookHandler),
		healthSrv: health.NewServer(),
		metrics:   NewSDKMetrics(os.Getenv("MM_PLUGIN_ID")),
	}
	s.setHealth(grpc_health_v1.HealthCheckResponse_NOT_SERVING)
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *Server) setHealth(st grpc_health_v1.HealthCheckResponse_ServingStatus) {
	s.healthSrv.SetServingStatus("", st)
	s.healthSrv.SetServingStatus(pb.PluginHooksService_ServiceDesc.ServiceName, st)
}

func (s *Server) buildGRPCServer(extraOpts ...grpc.ServerOption) *grpc.Server {
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxGRPCMsgSize),
		grpc.MaxSendMsgSize(maxGRPCMsgSize),
		grpc.UnaryInterceptor(s.unaryInterceptor),
		grpc.StreamInterceptor(s.streamInterceptor),
	}
	opts = append(opts, extraOpts...)
	gs := grpc.NewServer(opts...)
	pb.RegisterPluginHooksServiceServer(gs, &grpcHooksAdapter{s: s})
	grpc_health_v1.RegisterHealthServer(gs, s.healthSrv)
	return gs
}

func (s *Server) currentSpawnToken() string {
	s.srvMu.Lock()
	tok := s.spawnToken
	s.srvMu.Unlock()
	return tok
}

// intercept applies the checks common to unary and stream RPCs around call. Health RPCs require
// the spawn token too, but are not counted and stay available while draining.
func (s *Server) intercept(ctx context.Context, method string, call func() error) (err error) {
	if err = ValidateSpawnToken(ctx, s.currentSpawnToken()); err != nil {
		return err
	}
	if strings.HasPrefix(method, "/grpc.health.v1.Health/") {
		return call()
	}
	if s.draining.Load() {
		return status.Error(codes.Unavailable, "server draining")
	}
	start := time.Now()
	s.inFlight.Add(1)
	s.totalCalls.Add(1)
	defer s.inFlight.Add(-1)
	defer func() {
		s.metrics.ObserveRequest(method, status.Code(err).String(), time.Since(start))
	}()
	defer recoverHookPanic(method, s.metrics, &err)
	return call()
}

func (s *Server) unaryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	err = s.intercept(ctx, info.FullMethod, func() error {
		resp, err = handler(ctx, req)
		return err
	})
	return resp, err
}

func (s *Server) streamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	return s.intercept(ss.Context(), info.FullMethod, func() error {
		return handler(srv, ss)
	})
}

func hookErrorToStatus(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	if _, ok := errors.AsType[*badRequestError](err); ok {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, err.Error())
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}

// ImplementedHooks returns the sorted list of hook names registered on this Server.
func (s *Server) ImplementedHooks() []string {
	s.hooksMu.RLock()
	defer s.hooksMu.RUnlock()

	seen := make(map[string]struct{}, len(s.rawHooks)+16)
	for name := range s.rawHooks {
		seen[name] = struct{}{}
	}
	if s.onMessageWillBePosted != nil {
		seen[HookMessageWillBePosted] = struct{}{}
	}
	if s.onMessageWillBeUpdated != nil {
		seen[HookMessageWillBeUpdated] = struct{}{}
	}
	if s.onMessageHasBeenPosted != nil {
		seen[HookMessageHasBeenPosted] = struct{}{}
	}
	if s.onMessageHasBeenUpdated != nil {
		seen[HookMessageHasBeenUpdated] = struct{}{}
	}
	if s.onValidateMessage != nil {
		seen[HookValidateMessage] = struct{}{}
	}
	if s.onExecuteCommand != nil {
		seen[HookExecuteCommand] = struct{}{}
	}
	if s.onEntityLookup != nil {
		seen[HookEntityLookup] = struct{}{}
	}
	if s.onDeliverEvent != nil {
		seen[HookDeliverEvent] = struct{}{}
	}
	if s.onReceiveReplicaEvent != nil {
		seen[HookReceiveReplicaEvent] = struct{}{}
	}
	if s.onChannelWillBeArchived != nil {
		seen[HookChannelWillBeArchived] = struct{}{}
	}
	if s.onFileWillBeUploaded != nil {
		seen[HookFileWillBeUploaded] = struct{}{}
	}
	if s.onChannelWillBeRestored != nil {
		seen[HookChannelWillBeRestored] = struct{}{}
	}
	if s.onPropertyValuesHaveBeenUpdated != nil {
		seen[HookPropertyValuesHaveBeenUpdated] = struct{}{}
	}
	if s.onGenerateSupportData != nil {
		seen[HookGenerateSupportData] = struct{}{}
	}
	if s.onInstall != nil {
		seen[HookOnInstall] = struct{}{}
	}
	if s.onDeactivate != nil {
		seen[HookOnDeactivate] = struct{}{}
	}
	if s.httpHandler != nil {
		seen[ServeHTTPHookMethod] = struct{}{}
	}
	if s.onConfigChange != nil {
		seen[HookOnConfigurationChange] = struct{}{}
	}
	if s.onActivate != nil {
		seen["OnActivate"] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// serveMetrics writes the SDK's metrics, after the plugin's own if it has a metrics handler.
func (s *Server) serveMetrics(w http.ResponseWriter, req *http.Request) {
	if metricsH := registered(s, &s.metricsHandler); metricsH != nil {
		// Only the plain text format can be extended after the plugin wrote its part.
		req = req.Clone(req.Context())
		req.Header.Del("Accept")
		req.Header.Del("Accept-Encoding")
		metricsH.ServeHTTP(w, req)
		_, _ = io.WriteString(w, "\n")
	} else {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	}
	readyVal := 0
	if s.ready.Load() && !s.draining.Load() {
		readyVal = 1
	}
	fmt.Fprintf(w, "mm_plugin_sdk_ready %d\nmm_plugin_sdk_inflight %d\nmm_plugin_sdk_calls_total %d\n",
		readyVal, s.inFlight.Load(), s.totalCalls.Load())
	_ = s.metrics.WritePrometheus(w)
}

// StartProbeServer binds the plaintext :9090 probe/metrics listener serving
// /livez, /healthz, /readyz, and /metrics.
func (s *Server) StartProbeServer(addr string) (string, error) {
	if addr == "" {
		addr = DefaultProbeAddr
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	probeMux := http.NewServeMux()
	okHandler := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	}
	probeMux.HandleFunc("/livez", okHandler)
	probeMux.HandleFunc("/healthz", okHandler)
	probeMux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !s.ready.Load() || s.draining.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready\n"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready\n"))
	})
	probeMux.HandleFunc("/metrics", s.serveMetrics)

	s.srvMu.Lock()
	s.probeLn = ln
	s.probeSrv = &http.Server{
		Handler:           probeMux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	ps := s.probeSrv
	s.srvMu.Unlock()
	go func() { _ = ps.Serve(ln) }()
	return ln.Addr().String(), nil
}

// ProbeAddr returns the bound address of the probe server, or "" if not started.
func (s *Server) ProbeAddr() string {
	s.srvMu.Lock()
	defer s.srvMu.Unlock()
	if s.probeLn == nil {
		return ""
	}
	return s.probeLn.Addr().String()
}

// Activate invokes OnConfigurationChange (if configured) BEFORE OnActivate (if configured),
// flipping /readyz and gRPC health to SERVING only when both succeed and the server is not draining.
func (s *Server) Activate(ctx context.Context) error {
	s.hooksMu.RLock()
	onConfigChange := s.onConfigChange
	onActivate := s.onActivate
	s.hooksMu.RUnlock()

	if onConfigChange != nil {
		if err := onConfigChange(ctx); err != nil {
			return err
		}
	}
	if onActivate != nil {
		if err := onActivate(ctx); err != nil {
			return err
		}
	}
	if !s.draining.Load() {
		s.ready.Store(true)
		s.setHealth(grpc_health_v1.HealthCheckResponse_SERVING)
	}
	return nil
}

// Drain implements graceful SIGTERM shutdown: flips /readyz and gRPC health to NOT_SERVING,
// rejects new calls with codes.Unavailable, waits for in-flight RPCs/streams to finish
// (bounded by ctx), and shuts down listeners WITHOUT invoking OnDeactivate.
func (s *Server) Drain(ctx context.Context) error {
	var err error
	s.drainOnce.Do(func() {
		s.draining.Store(true)
		s.ready.Store(false)
		s.setHealth(grpc_health_v1.HealthCheckResponse_NOT_SERVING)

		s.srvMu.Lock()
		gs := s.grpcSrv
		ps := s.probeSrv
		s.srvMu.Unlock()

		if gs != nil {
			stopped := make(chan struct{})
			go func() {
				gs.GracefulStop()
				close(stopped)
			}()
			select {
			case <-stopped:
			case <-ctx.Done():
				gs.Stop()
				<-stopped
				err = ctx.Err()
			}
		}
		if ps != nil {
			_ = ps.Close()
		}
	})
	return err
}

// ServeUDS starts the single gRPC server on a Mode 3 Linux Unix Domain Socket with 0600 permissions
// and kernel SO_PEERCRED peer credential verification.
func (s *Server) ServeUDS(socketPath string) error {
	if len(socketPath) > MaxUDSSocketPathBytes {
		return fmt.Errorf("%w: len=%d path=%q", ErrSocketPathTooLong, len(socketPath), socketPath)
	}
	_ = os.Remove(socketPath)
	rawLn, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(socketPath, 0600); err != nil {
		_ = rawLn.Close()
		return err
	}
	s.srvMu.Lock()
	expectedPID := s.expectedPeerPID
	s.srvMu.Unlock()
	peerLn := WrapUDSPeerCredListener(rawLn, os.Getuid(), expectedPID)
	gs := s.buildGRPCServer()
	s.srvMu.Lock()
	s.udsPeerLn = peerLn
	s.grpcSrv = gs
	s.srvMu.Unlock()
	go func() { _ = gs.Serve(peerLn) }()
	return nil
}

// ServeMTLS starts the single gRPC server over Mode 4 Kubernetes :8443 mTLS. Only a client whose
// certificate has the DNS name coreSAN may connect.
func (s *Server) ServeMTLS(addr string, tlsProvider ServerTLSProvider, coreSAN string) (string, error) {
	tlsConfig, err := RequireClientName(tlsProvider.ServerTLSConfig(), coreSAN)
	if err != nil {
		return "", err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	gs := s.buildGRPCServer(grpc.Creds(credentials.NewTLS(tlsConfig)))
	s.srvMu.Lock()
	s.grpcSrv = gs
	s.srvMu.Unlock()
	go func() { _ = gs.Serve(ln) }()
	return ln.Addr().String(), nil
}

// ServeListener starts the gRPC server on a caller-provided net.Listener (for example,
// an in-memory bufconn.Listener used by sdk/testing).
func (s *Server) ServeListener(ln net.Listener, extraOpts ...grpc.ServerOption) error {
	if ln == nil {
		return errors.New("sdk: listener must not be nil")
	}
	gs := s.buildGRPCServer(extraOpts...)
	s.srvMu.Lock()
	s.grpcSrv = gs
	s.srvMu.Unlock()
	go func() { _ = gs.Serve(ln) }()
	return nil
}

func (s *Server) Close() error {
	s.srvMu.Lock()
	gs := s.grpcSrv
	ps := s.probeSrv
	s.srvMu.Unlock()

	if gs != nil {
		gs.Stop()
	}
	var err error
	if ps != nil {
		err = ps.Close()
	}
	return err
}

// UDSClient calls a Plugin v2 server's PluginHooksService over a Linux UDS (Mode 3) or mTLS
// (Mode 4). Request deadlines propagate over gRPC. A client that failed to construct returns that
// error from its calls.
type UDSClient struct {
	conn    *grpc.ClientConn
	hooks   pb.PluginHooksServiceClient
	health  grpc_health_v1.HealthClient
	dialErr error
}

func NewUDSClient(socketPath string) *UDSClient {
	return NewUDSClientWithSpawnToken(socketPath, "")
}

// NewUDSClientWithSpawnToken creates a Mode 3 UDS gRPC client that sends spawnToken in
// x-mm-spawn-token metadata on every outgoing unary and streaming RPC.
func NewUDSClientWithSpawnToken(socketPath, spawnToken string) *UDSClient {
	dialOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxGRPCMsgSize),
			grpc.MaxCallSendMsgSize(maxGRPCMsgSize),
		),
	}
	if spawnToken != "" {
		dialOpts = append(dialOpts,
			grpc.WithUnaryInterceptor(SpawnTokenUnaryClientInterceptor(spawnToken)),
			grpc.WithStreamInterceptor(SpawnTokenStreamClientInterceptor(spawnToken)),
		)
	}
	conn, err := grpc.NewClient("passthrough:///unix", dialOpts...)
	if err != nil {
		return &UDSClient{dialErr: err}
	}
	return NewGRPCPluginClient(conn)
}

// NewMTLSPluginClient creates a gRPC client for a Mode 4 mTLS native v2 plugin endpoint.
func NewMTLSPluginClient(endpoint, serverSAN string, tlsProvider ClientTLSProvider) *UDSClient {
	target := normalizeGRPCTarget(endpoint)
	creds := credentials.NewTLS(tlsProvider.ClientTLSConfig(serverSAN, "h2"))
	conn, err := grpc.NewClient(
		"passthrough:///"+target,
		grpc.WithTransportCredentials(creds),
		// The proxy in the environment is for the plugin's requests to the internet.
		grpc.WithNoProxy(),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxGRPCMsgSize),
			grpc.MaxCallSendMsgSize(maxGRPCMsgSize),
		),
	)
	if err != nil {
		return &UDSClient{dialErr: err}
	}
	return NewGRPCPluginClient(conn)
}

// NewGRPCPluginClient wraps an existing *grpc.ClientConn.
func NewGRPCPluginClient(conn *grpc.ClientConn) *UDSClient {
	return &UDSClient{
		conn:   conn,
		hooks:  pb.NewPluginHooksServiceClient(conn),
		health: grpc_health_v1.NewHealthClient(conn),
	}
}

func (c *UDSClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// HooksClient exposes the underlying generated PluginHooksServiceClient.
func (c *UDSClient) HooksClient() pb.PluginHooksServiceClient {
	return c.hooks
}

// CheckReady queries grpc.health.v1.Health/Check and returns true iff status == SERVING.
func (c *UDSClient) CheckReady(ctx context.Context) (bool, error) {
	if c.dialErr != nil {
		return false, c.dialErr
	}
	resp, err := c.health.Check(ctx, &grpc_health_v1.HealthCheckRequest{
		Service: pb.PluginHooksService_ServiceDesc.ServiceName,
	})
	if err != nil {
		return false, mapGRPCError(err)
	}
	return resp.GetStatus() == grpc_health_v1.HealthCheckResponse_SERVING, nil
}

func (c *UDSClient) GetImplemented(ctx context.Context) ([]string, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.GetImplemented(ctx, &pb.EmptyRequest{})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetHooks(), nil
}

func (c *UDSClient) MessageWillBePosted(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.MessageWillBePosted(ctx, messageHookReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return messageHookRespFromProto(resp), nil
}

func (c *UDSClient) MessageWillBeUpdated(ctx context.Context, req *MessageHookRequest) (*MessageHookResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.MessageWillBeUpdated(ctx, messageHookReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return messageHookRespFromProto(resp), nil
}

func (c *UDSClient) MessageHasBeenPosted(ctx context.Context, req *MessageHookRequest) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	_, err := c.hooks.MessageHasBeenPosted(ctx, messageHookReqToProto(req))
	return mapGRPCError(err)
}

func (c *UDSClient) MessageHasBeenUpdated(ctx context.Context, req *MessageHookRequest) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	_, err := c.hooks.MessageHasBeenUpdated(ctx, messageHookReqToProto(req))
	return mapGRPCError(err)
}

func (c *UDSClient) ValidateMessage(ctx context.Context, req *MessageHookRequest) (*ValidationResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.ValidateMessage(ctx, messageHookReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &ValidationResponse{Allow: resp.GetAllow(), RejectReason: resp.GetRejectReason()}, nil
}

func (c *UDSClient) ExecuteCommand(ctx context.Context, req *ExecuteCommandRequest) (*ExecuteCommandResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.ExecuteCommand(ctx, executeCommandReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return executeCommandRespFromProto(resp), nil
}

func (c *UDSClient) EntityLookup(ctx context.Context, req *EntityLookupRequest) (*EntityLookupResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.EntityLookup(ctx, &pb.EntityLookupRequest{
		EntityRef:  req.EntityRef,
		UserId:     req.UserID,
		ActorToken: makeProtoActorToken(req.ActorToken),
		Provider:   req.Provider,
		Type:       req.Type,
		PostId:     req.PostID,
		CreateAtMs: req.CreateAtMS,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &EntityLookupResponse{
		Found:    resp.GetFound(),
		Title:    resp.GetTitle(),
		Subtitle: resp.GetSubtitle(),
		URL:      resp.GetUrl(),
	}, nil
}

func (c *UDSClient) DeliverEvent(ctx context.Context, req *DeliverEventRequest) (*DeliverEventResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.DeliverEvent(ctx, &pb.DeliverEventRequest{
		EventId:     req.EventID,
		EventType:   req.EventType,
		OrderingKey: req.OrderingKey,
		PayloadJson: req.PayloadJSON,
		CreatedAtMs: req.CreatedAtMS,
	})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &DeliverEventResponse{Ack: resp.GetAck(), ErrorMessage: resp.GetErrorMessage()}, nil
}

func (c *UDSClient) ReceiveReplicaEvent(ctx context.Context, ev *ReplicaEvent) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	_, err := c.hooks.ReceiveReplicaEvent(ctx, &pb.ReplicaEvent{Topic: ev.Topic, Payload: ev.Payload})
	return mapGRPCError(err)
}

func (c *UDSClient) ChannelWillBeArchived(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.ChannelWillBeArchived(ctx, channelHookReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &ChannelHookResponse{RejectReason: resp.GetRejectReason()}, nil
}

func (c *UDSClient) ChannelWillBeRestored(ctx context.Context, req *ChannelHookRequest) (*ChannelHookResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.ChannelWillBeRestored(ctx, channelHookReqToProto(req))
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &ChannelHookResponse{RejectReason: resp.GetRejectReason()}, nil
}

func (c *UDSClient) PropertyValuesHaveBeenUpdated(ctx context.Context, req *PropertyValuesUpdatedRequest) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	_, err := c.hooks.PropertyValuesHaveBeenUpdated(ctx, &pb.PropertyValuesUpdatedRequest{
		TargetType: req.TargetType,
		TargetId:   req.TargetID,
		GroupId:    req.GroupID,
		FieldIds:   req.FieldIDs,
		ValuesJson: req.ValuesJSON,
	})
	return mapGRPCError(err)
}

func (c *UDSClient) GenerateSupportData(ctx context.Context) (*SupportDataResponse, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.GenerateSupportData(ctx, &pb.EmptyRequest{})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return &SupportDataResponse{Filename: resp.GetFilename(), Content: resp.GetContent()}, nil
}

// lifecycleError converts a lifecycle RPC result, including a plugin-reported error_message.
func lifecycleError(resp *pb.LifecycleResponse, err error) error {
	if err != nil {
		return mapGRPCError(err)
	}
	if msg := resp.GetErrorMessage(); msg != "" {
		return errors.New(msg)
	}
	return nil
}

func (c *UDSClient) OnInstall(ctx context.Context, req *LifecycleRequest) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	return lifecycleError(c.hooks.OnInstall(ctx, &pb.LifecycleRequest{PluginId: req.PluginID, Version: req.Version, UserId: req.UserID}))
}

func (c *UDSClient) OnConfigurationChange(ctx context.Context, req *ConfigurationChangeRequest) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	var pbReq pb.ConfigurationChangeRequest
	if req != nil {
		pbReq.PluginId = req.PluginID
		pbReq.ConfigJson = req.ConfigJSON
	}
	return lifecycleError(c.hooks.OnConfigurationChange(ctx, &pbReq))
}

func (c *UDSClient) OnDeactivate(ctx context.Context) error {
	if c.dialErr != nil {
		return c.dialErr
	}
	return lifecycleError(c.hooks.OnDeactivate(ctx, &pb.LifecycleRequest{}))
}

// Call invokes a hook by method name over protobuf/gRPC InvokeRawHook.
// Typed callers should prefer the direct protobuf methods (MessageWillBePosted, ExecuteCommand, etc.).
func (c *UDSClient) Call(ctx context.Context, method string, payload []byte) ([]byte, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.hooks.InvokeRawHook(ctx, &pb.RawHookRequest{Method: method, Payload: payload})
	if err != nil {
		return nil, mapGRPCError(err)
	}
	return resp.GetPayload(), nil
}

func (c *UDSClient) openHTTPStream(ctx context.Context) (context.CancelFunc, HTTPClientStream, error) {
	if c.dialErr != nil {
		return nil, nil, c.dialErr
	}
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := c.hooks.ServeHTTP(streamCtx)
	if err != nil {
		cancel()
		return nil, nil, mapGRPCError(err)
	}
	return cancel, stream, nil
}

// ServeHTTP streams an *http.Request over PluginHooksService.ServeHTTP bidi gRPC directly into w.
func (c *UDSClient) ServeHTTP(ctx context.Context, w http.ResponseWriter, req *http.Request) error {
	cancel, stream, err := c.openHTTPStream(ctx)
	if err != nil {
		return err
	}
	return ProxyHTTPViaStream(cancel, stream, RequestHeadFromHTTP(req, ""), req.Body, w)
}

// ProxyHTTP sends an HTTPProxyRequest over gRPC streaming PluginHooksService.ServeHTTP.
func (c *UDSClient) ProxyHTTP(ctx context.Context, req *HTTPProxyRequest) (*HTTPProxyResponse, error) {
	cancel, stream, err := c.openHTTPStream(ctx)
	if err != nil {
		return nil, err
	}
	return ReadStreamedHTTPResponse(cancel, stream, req)
}

// DoHTTP sends an *http.Request over gRPC streaming PluginHooksService.ServeHTTP and returns a streaming *http.Response.
func (c *UDSClient) DoHTTP(req *http.Request) (*http.Response, error) {
	cancel, stream, err := c.openHTTPStream(req.Context())
	if err != nil {
		return nil, err
	}
	return DoHTTPViaStream(cancel, stream, req, "")
}
