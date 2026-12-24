// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	ActorTokenHeader      = sdk.ActorTokenHeader
	ActorTokenMetadataKey = sdk.ActorTokenMetadataKey
	DefaultMaxConcurrent  = 64
	maxGRPCMsgSize        = 64 << 20 // 64 MiB
)

// LegacyAPIHandler dispatches a verified Mode 2 plugin's legacy-full API call inside Core.
type LegacyAPIHandler func(ctx context.Context, pluginID, method string, payload []byte) ([]byte, error)

// PluginHTTPRelayHandler relays an inter-plugin HTTP request from callerPluginID to targetPluginID.
type PluginHTTPRelayHandler func(ctx context.Context, callerPluginID, targetPluginID string, r *http.Request) (*http.Response, error)

// Server implements the :8444 mTLS gRPC Gateway (CoreGatewayService + LegacyBridgeGatewayService
// + grpc.health.v1.Health) and also serves the Operator/Loader mTLS HTTP endpoints when invoked via ServeHTTP.
// Every plugin RPC is authenticated via mTLS client certificate DNS SAN -> exact
// PluginRegistry.LookupBySAN(san), gated by ConsentStore / ScopedGateway, and bounded
// by per-plugin concurrency guardrails.
type Server struct {
	reg               registry.PluginRegistry
	consent           ConsentStore
	scopedGateway     *contract.ScopedGateway
	legacyHandler     LegacyAPIHandler
	v2Backend         V2CoreBackend
	onBeforeAuthorize func(pluginID string)
	relayHandler      PluginHTTPRelayHandler
	maxConcurrent     int
	operatorStore     OperatorBundleStore
	operatorSANs      map[string]struct{}
	loaderSANs        map[string]struct{}
	longPollTimeout   time.Duration
	logger            mlog.LoggerIFace

	semMu sync.Mutex
	sems  map[string]chan struct{}
}

type ServerConfig struct {
	Registry            registry.PluginRegistry
	Consent             ConsentStore
	ScopedGateway       *contract.ScopedGateway
	LegacyHandler       LegacyAPIHandler
	V2Backend           V2CoreBackend
	OnBeforeAuthorize   func(pluginID string)
	RelayHandler        PluginHTTPRelayHandler
	MaxConcurrent       int
	OperatorStore       OperatorBundleStore
	OperatorAllowedSANs []string
	LoaderAllowedSANs   []string
	LongPollTimeout     time.Duration
	Logger              mlog.LoggerIFace
}

func NewServer(cfg ServerConfig) *Server {
	maxC := cfg.MaxConcurrent
	if maxC <= 0 {
		maxC = DefaultMaxConcurrent
	}
	lpTimeout := cfg.LongPollTimeout
	if lpTimeout <= 0 {
		lpTimeout = DefaultLongPollTimeout
	}
	return &Server{
		reg:               cfg.Registry,
		consent:           cfg.Consent,
		scopedGateway:     cfg.ScopedGateway,
		legacyHandler:     cfg.LegacyHandler,
		v2Backend:         cfg.V2Backend,
		onBeforeAuthorize: cfg.OnBeforeAuthorize,
		relayHandler:      cfg.RelayHandler,
		maxConcurrent:     maxC,
		operatorStore:     cfg.OperatorStore,
		operatorSANs:      sanSet(cfg.OperatorAllowedSANs),
		loaderSANs:        sanSet(cfg.LoaderAllowedSANs),
		longPollTimeout:   lpTimeout,
		logger:            cfg.Logger,
		sems:              make(map[string]chan struct{}),
	}
}

func sanSet(sans []string) map[string]struct{} {
	set := make(map[string]struct{}, len(sans))
	for _, san := range sans {
		if san != "" {
			set[san] = struct{}{}
		}
	}
	return set
}

func (s *Server) acquireSlot(pluginID string) (func(), bool) {
	s.semMu.Lock()
	sem, ok := s.sems[pluginID]
	if !ok {
		sem = make(chan struct{}, s.maxConcurrent)
		s.sems[pluginID] = sem
	}
	s.semMu.Unlock()

	select {
	case sem <- struct{}{}:
		return func() { <-sem }, true
	default:
		return nil, false
	}
}

type pluginIDContextKey struct{}

// PluginIDFromContext extracts the mTLS-verified or UDS-bound pluginID from ctx.
func PluginIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(pluginIDContextKey{}).(string)
	return v
}

func contextWithPluginID(ctx context.Context, pluginID string) context.Context {
	return context.WithValue(ctx, pluginIDContextKey{}, pluginID)
}

func extractIncomingActorToken(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	if vals := md.Get(ActorTokenMetadataKey); len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func extractRPCName(fullMethod string) (serviceName, rpcName string) {
	trimmed := strings.TrimPrefix(fullMethod, "/")
	serviceName, rpcName, _ = strings.Cut(trimmed, "/")
	return serviceName, rpcName
}

func (s *Server) authenticateAndAuthorize(ctx context.Context, fullMethod string) (context.Context, func(), error) {
	serviceName, rpcName := extractRPCName(fullMethod)
	if serviceName == "grpc.health.v1.Health" {
		return ctx, func() {}, nil
	}

	p, ok := peer.FromContext(ctx)
	if !ok || p == nil {
		return ctx, nil, status.Error(codes.PermissionDenied, "missing mTLS peer identity")
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return ctx, nil, status.Error(codes.PermissionDenied, "missing mTLS TLSInfo")
	}
	san, err := mtls.ExtractClientSAN(&tlsInfo.State)
	if err != nil {
		return ctx, nil, status.Error(codes.PermissionDenied, err.Error())
	}

	if s.reg == nil {
		return ctx, nil, status.Error(codes.PermissionDenied, "plugin registry not configured")
	}
	entry, ok := s.reg.LookupBySAN(san)
	if !ok || entry.Placement != registry.PlacementRemote {
		return ctx, nil, status.Error(codes.PermissionDenied, "plugin not registered or not remote for SAN")
	}
	ctx = contextWithPluginID(ctx, entry.PluginID)

	switch serviceName {
	case pb.CoreGatewayService_ServiceDesc.ServiceName:
	case pb.LegacyBridgeGatewayService_ServiceDesc.ServiceName:
		// The bridge is the whole v1 API and checks no scopes, so only v1 plugins may call it.
		if !entry.IsRunner() {
			return ctx, nil, status.Error(codes.PermissionDenied, "only a v1 plugin in the plugin runner can use the v1 API")
		}
	default:
		return ctx, nil, status.Errorf(codes.PermissionDenied, "plugins cannot call %s", serviceName)
	}

	if s.onBeforeAuthorize != nil {
		s.onBeforeAuthorize(entry.PluginID)
	}
	if s.consent != nil {
		if consentErr := s.consent.Check(entry.PluginID); consentErr != nil {
			return ctx, nil, status.Error(codes.PermissionDenied, consentErr.Error())
		}
	}

	release, acquired := s.acquireSlot(entry.PluginID)
	if !acquired {
		return ctx, nil, status.Error(codes.ResourceExhausted, "per-plugin concurrency limit exceeded")
	}

	if serviceName == pb.CoreGatewayService_ServiceDesc.ServiceName {
		ctx, err = authorizeCoreRPC(ctx, s.scopedGateway, entry.PluginID, rpcName)
		if err != nil {
			release()
			return ctx, nil, err
		}
	}

	return ctx, release, nil
}

// authorizeCoreRPC attaches the caller's actor token to ctx and, when scoped is set,
// authorizes rpcName for pluginID and attaches the verified actor claims.
func authorizeCoreRPC(ctx context.Context, scoped *contract.ScopedGateway, pluginID, rpcName string) (context.Context, error) {
	actorToken := extractIncomingActorToken(ctx)
	if actorToken != "" {
		ctx = context.WithValue(ctx, actorTokenContextKey{}, actorToken)
	}
	if scoped == nil {
		return ctx, nil
	}
	_, claims, err := scoped.AuthorizeRPC(pluginID, rpcName, actorToken)
	if err != nil {
		return ctx, mapGatewayErrorToGRPC(err)
	}
	if claims != nil {
		ctx = ContextWithActorClaims(ctx, claims)
	}
	return ctx, nil
}

type wrappedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedServerStream) Context() context.Context { return w.ctx }

// NewGRPCServer builds the consolidated single mTLS *grpc.Server serving CoreGatewayService,
// LegacyBridgeGatewayService, and grpc.health.v1.Health on :8444.
func (s *Server) NewGRPCServer(tlsProvider sdk.ServerTLSProvider, extraOpts ...grpc.ServerOption) *grpc.Server {
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxGRPCMsgSize),
		grpc.MaxSendMsgSize(maxGRPCMsgSize),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			start := time.Now()
			authCtx, release, err := s.authenticateAndAuthorize(ctx, info.FullMethod)
			if err != nil {
				observeGatewayRPC(PluginIDFromContext(authCtx), info.FullMethod, err, time.Since(start))
				return nil, err
			}
			defer release()
			var resp any
			err = guard(authCtx, s.logger, info.FullMethod, func() (err error) {
				resp, err = handler(authCtx, req)
				return err
			})
			observeGatewayRPC(PluginIDFromContext(authCtx), info.FullMethod, err, time.Since(start))
			if err != nil {
				return nil, err
			}
			return resp, nil
		}),
		grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			start := time.Now()
			authCtx, release, err := s.authenticateAndAuthorize(ss.Context(), info.FullMethod)
			if err != nil {
				observeGatewayRPC(PluginIDFromContext(authCtx), info.FullMethod, err, time.Since(start))
				return err
			}
			defer release()
			err = guard(authCtx, s.logger, info.FullMethod, func() error {
				return handler(srv, &wrappedServerStream{ServerStream: ss, ctx: authCtx})
			})
			observeGatewayRPC(PluginIDFromContext(authCtx), info.FullMethod, err, time.Since(start))
			return err
		}),
	}
	if tlsProvider != nil {
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsProvider.ServerTLSConfig())))
	}
	opts = append(opts, extraOpts...)

	gs := grpc.NewServer(opts...)
	pb.RegisterCoreGatewayServiceServer(gs, newCoreGatewayGRPCServer(s.v2Backend))
	pb.RegisterLegacyBridgeGatewayServiceServer(gs, &legacyGatewayGRPCServer{s: s})
	registerHealth(gs, pb.CoreGatewayService_ServiceDesc.ServiceName, pb.LegacyBridgeGatewayService_ServiceDesc.ServiceName)
	return gs
}

// registerHealth registers grpc.health.v1.Health reporting the server and services as serving.
func registerHealth(gs *grpc.Server, services ...string) {
	hs := health.NewServer()
	hs.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	for _, service := range services {
		hs.SetServingStatus(service, grpc_health_v1.HealthCheckResponse_SERVING)
	}
	grpc_health_v1.RegisterHealthServer(gs, hs)
}

// NewMultiplexedServer builds an mTLS HTTP/2 *http.Server and its backing *grpc.Server
// so a single :8444 listener serves both gRPC (CoreGatewayService, LegacyBridgeGatewayService,
// grpc.health.v1.Health) and Operator/Loader HTTP endpoints (/v2/operator/desired-plugins,
// /v2/operator/bundles/...).
func (s *Server) NewMultiplexedServer(tlsProvider sdk.ServerTLSProvider, extraOpts ...grpc.ServerOption) (*http.Server, *grpc.Server) {
	// Pass nil tlsProvider to NewGRPCServer because http.Server terminates mTLS and
	// grpc.Server.ServeHTTP populates peer.TLSInfo from r.TLS.
	gs := s.NewGRPCServer(nil, extraOpts...)
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			gs.ServeHTTP(w, r)
			return
		}
		s.ServeHTTP(w, r)
	})
	httpSrv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if tlsProvider != nil {
		httpSrv.TLSConfig = tlsProvider.ServerTLSConfig()
	}
	_ = http2.ConfigureServer(httpSrv, &http2.Server{})
	return httpSrv, gs
}

// NewMode3V2GatewayGRPCServer returns a single *grpc.Server suitable for serving CoreGatewayService
// v2 RPCs over a Mode 3 0600 Linux Unix Domain Socket (or test TCP listener) bound to pluginID.
func NewMode3V2GatewayGRPCServer(pluginID string, scoped *contract.ScopedGateway, backend V2CoreBackend, extraOpts ...grpc.ServerOption) *grpc.Server {
	return NewMode3V2GatewayGRPCServerWithToken(pluginID, "", scoped, backend, nil, extraOpts...)
}

// NewMode3V2GatewayGRPCServerWithToken returns a Mode 3 UDS CoreGatewayService *grpc.Server
// that requires spawnToken in x-mm-spawn-token gRPC metadata on every incoming unary and
// streaming RPC (including grpc.health.v1.Health) when spawnToken is non-empty.
func NewMode3V2GatewayGRPCServerWithToken(pluginID, spawnToken string, scoped *contract.ScopedGateway, backend V2CoreBackend, logger mlog.LoggerIFace, extraOpts ...grpc.ServerOption) *grpc.Server {
	authMode3 := func(ctx context.Context, fullMethod string) (context.Context, error) {
		if err := sdk.ValidateSpawnToken(ctx, spawnToken); err != nil {
			return ctx, err
		}
		serviceName, rpcName := extractRPCName(fullMethod)
		switch serviceName {
		case "grpc.health.v1.Health":
			return ctx, nil
		case pb.CoreGatewayService_ServiceDesc.ServiceName:
			return authorizeCoreRPC(contextWithPluginID(ctx, pluginID), scoped, pluginID, rpcName)
		default:
			return ctx, status.Errorf(codes.PermissionDenied, "plugins cannot call %s", serviceName)
		}
	}

	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxGRPCMsgSize),
		grpc.MaxSendMsgSize(maxGRPCMsgSize),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			authCtx, err := authMode3(ctx, info.FullMethod)
			if err != nil {
				return nil, err
			}
			var resp any
			err = guard(authCtx, logger, info.FullMethod, func() (err error) {
				resp, err = handler(authCtx, req)
				return err
			})
			if err != nil {
				return nil, err
			}
			return resp, nil
		}),
		grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			authCtx, err := authMode3(ss.Context(), info.FullMethod)
			if err != nil {
				return err
			}
			return guard(authCtx, logger, info.FullMethod, func() error {
				return handler(srv, &wrappedServerStream{ServerStream: ss, ctx: authCtx})
			})
		}),
	}
	opts = append(opts, extraOpts...)

	gs := grpc.NewServer(opts...)
	pb.RegisterCoreGatewayServiceServer(gs, newCoreGatewayGRPCServer(backend))
	registerHealth(gs, pb.CoreGatewayService_ServiceDesc.ServiceName)
	return gs
}

// guard runs one RPC. A panic in it fails that call only: gRPC does not recover panics, so without
// this a plugin's request could end the Mattermost process.
func guard(ctx context.Context, logger mlog.LoggerIFace, fullMethod string, call func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if logger != nil {
				logger.Error("A call from a plugin panicked", mlog.String("plugin_id", PluginIDFromContext(ctx)),
					mlog.String("method", fullMethod), mlog.Any("panic", p), mlog.String("stack", string(debug.Stack())))
			}
			err = status.Error(codes.Internal, "the server failed to handle the call")
		}
	}()
	return mapGatewayErrorToGRPC(call())
}

func mapGatewayErrorToGRPC(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, contract.ErrScopeDenied),
		errors.Is(err, contract.ErrCrossPluginDeny),
		errors.Is(err, contract.ErrConfigSecretDeny),
		errors.Is(err, contract.ErrFilestorePrefixDenied),
		errors.Is(err, contract.ErrActorTokenRequired),
		errors.Is(err, contract.ErrActorTokenMalformed),
		errors.Is(err, contract.ErrActorTokenInvalidSig),
		errors.Is(err, contract.ErrActorTokenExpired),
		errors.Is(err, contract.ErrActorTokenPluginMatch),
		errors.Is(err, ErrConsentRequired):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, contract.ErrRateLimited),
		errors.Is(err, contract.ErrCacheQuotaExceeded):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, contract.ErrCacheTTLExceeded),
		errors.Is(err, contract.ErrKVInvalidKey),
		errors.Is(err, contract.ErrKVInvalidTTL):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrUnknownV2RPC),
		errors.Is(err, ErrPropertiesNotConfigured),
		errors.Is(err, contract.ErrKVNotConfigured):
		return status.Error(codes.Unimplemented, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// ServeHTTP serves the Operator & Loader mTLS HTTP endpoints (/v2/operator/desired-plugins
// and /v2/operator/bundles/...). Plugin RPCs (CoreGatewayService and LegacyBridgeGatewayService)
// are served exclusively via protobuf/gRPC on NewGRPCServer.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	san, err := mtls.ExtractClientSAN(r.TLS)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	switch {
	case r.URL.Path == OperatorDesiredPluginsPath:
		s.handleOperatorDesiredPlugins(w, r, san)
	case strings.HasPrefix(r.URL.Path, OperatorBundlesPathPrefix):
		s.handleOperatorBundleDownload(w, r, san)
	default:
		http.NotFound(w, r)
	}
}

type legacyGatewayGRPCServer struct {
	pb.UnimplementedLegacyBridgeGatewayServiceServer
	s *Server
}

func (l *legacyGatewayGRPCServer) CallLegacyAPI(ctx context.Context, req *pb.LegacyCallRequest) (*pb.LegacyCallResponse, error) {
	if l.s.legacyHandler == nil {
		return nil, status.Error(codes.Unimplemented, "legacy API handler not configured")
	}
	pluginID := PluginIDFromContext(ctx)
	out, err := l.s.legacyHandler(ctx, pluginID, req.GetMethod(), req.GetPayload())
	resp := &pb.LegacyCallResponse{Payload: out}
	if err != nil {
		resp.Error = err.Error()
	}
	return resp, nil
}

func (l *legacyGatewayGRPCServer) RelayPluginHTTP(stream pb.LegacyBridgeGatewayService_RelayPluginHTTPServer) error {
	if l.s.relayHandler == nil {
		return status.Error(codes.Unimplemented, "plugin HTTP relay not configured")
	}
	callerPluginID := PluginIDFromContext(stream.Context())

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetID, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if targetID == "" {
			http.Error(w, "target plugin id is required", http.StatusBadRequest)
			return
		}
		r.URL.Path = "/" + rest
		// Stamp verified caller plugin ID; never trust client-supplied header.
		r.Header.Set("Mattermost-Plugin-ID", callerPluginID)

		resp, err := l.s.relayHandler(r.Context(), callerPluginID, targetID, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		for k, vals := range resp.Header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		buf := make([]byte, 32*1024)
		flusher, canFlush := w.(http.Flusher)
		for {
			n, rErr := resp.Body.Read(buf)
			if n > 0 {
				if _, wErr := w.Write(buf[:n]); wErr != nil {
					return
				}
				if canFlush {
					flusher.Flush()
				}
			}
			if rErr != nil {
				return
			}
		}
	})

	return sdk.ServeHTTPStream(stream, handler)
}

// Client calls the Core :8444 mTLS gRPC Gateway from a Mode 2 plugin-runner.
type Client struct {
	conn    *grpc.ClientConn
	client  pb.LegacyBridgeGatewayServiceClient
	dialErr error
}

func normalizeTarget(endpoint string) string {
	ep := strings.TrimSpace(endpoint)
	for _, prefix := range []string{"https://", "http://", "grpcs://", "grpc://"} {
		if strings.HasPrefix(strings.ToLower(ep), prefix) {
			ep = ep[len(prefix):]
			break
		}
	}
	return strings.TrimRight(ep, "/")
}

func NewClient(endpoint, coreServerSAN string, reloader *mtls.CertReloader) *Client {
	target := normalizeTarget(endpoint)
	creds := credentials.NewTLS(reloader.ClientTLSConfig(coreServerSAN, "h2"))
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
		return &Client{dialErr: err}
	}
	return &Client{
		conn:   conn,
		client: pb.NewLegacyBridgeGatewayServiceClient(conn),
	}
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) CallLegacyAPI(ctx context.Context, method string, payload []byte) ([]byte, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	resp, err := c.client.CallLegacyAPI(ctx, &pb.LegacyCallRequest{
		Method:  method,
		Payload: payload,
	})
	if err != nil {
		st, ok := status.FromError(err)
		if ok && st.Code() == codes.DeadlineExceeded {
			return nil, fmt.Errorf("%w: %s", context.DeadlineExceeded, st.Message())
		}
		return nil, err
	}
	if resp.GetError() != "" {
		return nil, errors.New(resp.GetError())
	}
	return resp.GetPayload(), nil
}

// RelayPluginHTTP forwards an inter-plugin PluginHTTP request over mTLS gRPC streaming
// to Core's :8444 LegacyBridgeGatewayService.RelayPluginHTTP, preserving method, path,
// query, headers, and streaming body.
func (c *Client) RelayPluginHTTP(ctx context.Context, req *http.Request) (*http.Response, error) {
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := c.client.RelayPluginHTTP(streamCtx)
	if err != nil {
		cancel()
		return nil, err
	}
	return sdk.DoHTTPViaStream(cancel, stream, req, "")
}
