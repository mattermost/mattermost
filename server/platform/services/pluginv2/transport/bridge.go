// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
)

const (
	// BridgeSchemaVersion is the strict wire schema version for Mode 2 Bridge RPC payloads.
	BridgeSchemaVersion uint32 = 1

	// MethodDeactivateCluster invokes plugin OnDeactivate on uninstall / cluster disable.
	// A pod that stops asks Core first; see MethodRunnerStopping.
	MethodDeactivateCluster = "DeactivateCluster"

	maxBridgeGRPCMsgSize = 64 << 20 // 64 MiB
)

var ErrSchemaMismatch = errors.New("pluginv2/bridge: schema version mismatch")

// BridgeHandler handles an inbound Mode 2 Bridge RPC on the plugin-runner side.
type BridgeHandler func(ctx context.Context, methodID string, payload []byte) ([]byte, error)

// BridgeServerConfig configures a protobuf/gRPC BridgeServiceServer.
type BridgeServerConfig struct {
	SchemaVersion uint32
	Handler       BridgeHandler
	Implemented   func() []string
	HTTPHandler   http.Handler
	// MetricsHandler answers ServeMetrics.
	MetricsHandler http.Handler
	UploadHandler  UploadHandler
	// OnStart is called before each RPC with the method of a Call, else "". Returning false rejects the
	// call with codes.Unavailable, and the client tries another replica.
	OnStart func(methodID string) bool
	// OnDone is called after an accepted RPC finishes.
	OnDone func()
}

type bridgeGRPCServer struct {
	pb.UnimplementedBridgeServiceServer
	cfg BridgeServerConfig
}

// NewBridgeGRPCService returns a pb.BridgeServiceServer that rejects
// mismatched schema versions, defaulting to BridgeSchemaVersion.
func NewBridgeGRPCService(cfg BridgeServerConfig) pb.BridgeServiceServer {
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = BridgeSchemaVersion
	}
	return &bridgeGRPCServer{cfg: cfg}
}

func (s *bridgeGRPCServer) enter(methodID string) error {
	if s.cfg.OnStart != nil && !s.cfg.OnStart(methodID) {
		return status.Error(codes.Unavailable, "the plugin is not active")
	}
	return nil
}

func (s *bridgeGRPCServer) leave() {
	if s.cfg.OnDone != nil {
		s.cfg.OnDone()
	}
}

func (s *bridgeGRPCServer) Call(ctx context.Context, req *pb.BridgeCallRequest) (*pb.BridgeCallResponse, error) {
	if err := s.enter(req.GetMethodId()); err != nil {
		return nil, err
	}
	defer s.leave()

	methodID := req.GetMethodId()
	if req.GetSchemaVersion() != s.cfg.SchemaVersion {
		return &pb.BridgeCallResponse{
			Error:          fmt.Sprintf("%s: client=%d server=%d", ErrSchemaMismatch.Error(), req.GetSchemaVersion(), s.cfg.SchemaVersion),
			SchemaMismatch: true,
		}, nil
	}

	if dlMs := req.GetDeadlineMs(); dlMs > 0 {
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(dlMs)*time.Millisecond)
			defer cancel()
		}
	}

	if s.cfg.Handler == nil {
		return nil, status.Error(codes.Unimplemented, "bridge handler not configured")
	}
	respPayload, err := s.cfg.Handler(ctx, methodID, req.GetPayload())
	resp := &pb.BridgeCallResponse{Payload: respPayload}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, status.Error(codes.DeadlineExceeded, err.Error())
		}
		if errors.Is(err, context.Canceled) {
			return nil, status.Error(codes.Canceled, err.Error())
		}
		resp.Error = err.Error()
	}
	return resp, nil
}

func (s *bridgeGRPCServer) Implemented(_ context.Context, _ *pb.EmptyRequest) (*pb.ImplementedResponse, error) {
	if err := s.enter(""); err != nil {
		return nil, err
	}
	defer s.leave()

	var hooks []string
	if s.cfg.Implemented != nil {
		hooks = s.cfg.Implemented()
	}
	return &pb.ImplementedResponse{Hooks: hooks}, nil
}

func (s *bridgeGRPCServer) ServeHTTP(stream pb.BridgeService_ServeHTTPServer) error {
	if err := s.enter(""); err != nil {
		return err
	}
	defer s.leave()

	return sdk.ServeHTTPStream(stream, s.cfg.HTTPHandler)
}

func (s *bridgeGRPCServer) ServeMetrics(stream pb.BridgeService_ServeMetricsServer) error {
	if err := s.enter(""); err != nil {
		return err
	}
	defer s.leave()

	return sdk.ServeHTTPStream(stream, s.cfg.MetricsHandler)
}

// BridgeClient invokes Mode 2 BridgeService RPCs over :8443 mTLS gRPC (HTTP/2) using
// an EndpointResolver with connection pooling and automatic failover across healthy replicas.
type BridgeClient struct {
	pluginID      string
	serverSAN     string
	schemaVersion uint32
	reloader      *mtls.CertReloader
	resolver      *EndpointResolver

	mu    sync.RWMutex
	conns map[string]*grpc.ClientConn
}

func NewBridgeClient(pluginID, serverSAN string, reloader *mtls.CertReloader, resolver *EndpointResolver) *BridgeClient {
	return &BridgeClient{
		pluginID:      pluginID,
		serverSAN:     serverSAN,
		schemaVersion: BridgeSchemaVersion,
		reloader:      reloader,
		resolver:      resolver,
		conns:         make(map[string]*grpc.ClientConn),
	}
}

// Close closes all pooled mTLS gRPC connections held by this BridgeClient.
func (c *BridgeClient) Close() error {
	c.mu.Lock()
	conns := c.conns
	c.conns = make(map[string]*grpc.ClientConn)
	c.mu.Unlock()

	var firstErr error
	for _, conn := range conns {
		if err := conn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SetSchemaVersion overrides the client's wire schema version (for skew tests).
func (c *BridgeClient) SetSchemaVersion(v uint32) {
	c.schemaVersion = v
}

func (c *BridgeClient) getConn(endpoint string) (*grpc.ClientConn, error) {
	c.mu.RLock()
	conn := c.conns[endpoint]
	c.mu.RUnlock()
	if conn != nil {
		return conn, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if existing := c.conns[endpoint]; existing != nil {
		return existing, nil
	}

	creds := credentials.NewTLS(c.reloader.ClientTLSConfig(c.serverSAN, "h2"))
	created, err := grpc.NewClient(
		"passthrough:///"+endpoint,
		grpc.WithTransportCredentials(creds),
		// The proxy in the environment is for the plugin's requests to the internet.
		grpc.WithNoProxy(),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxBridgeGRPCMsgSize),
			grpc.MaxCallSendMsgSize(maxBridgeGRPCMsgSize),
		),
	)
	if err != nil {
		return nil, err
	}
	c.conns[endpoint] = created

	// Opportunistically prune stale endpoint connections that are no longer in the resolver.
	if len(c.conns) > 8 {
		active := make(map[string]struct{})
		for _, ep := range c.resolver.Endpoints() {
			active[ep] = struct{}{}
		}
		active[endpoint] = struct{}{}
		for ep, old := range c.conns {
			if _, ok := active[ep]; !ok {
				delete(c.conns, ep)
				go func(cc *grpc.ClientConn) { _ = cc.Close() }(old)
			}
		}
	}

	return created, nil
}

// evictConn drops a failed pooled connection and asks the resolver to re-resolve.
func (c *BridgeClient) evictConn(endpoint string, failed *grpc.ClientConn) {
	c.mu.Lock()
	pooled := c.conns[endpoint] == failed
	if pooled {
		delete(c.conns, endpoint)
	}
	c.mu.Unlock()
	if pooled {
		go func() { _ = failed.Close() }()
	}
	c.resolver.ResolveNow()
}

// failover runs call against the ready replicas until it succeeds or fails with a
// non-retryable error, re-resolving between rounds. prevErr is the error of the previous
// try and nil on the first.
func (c *BridgeClient) failover(ctx context.Context, rounds int, call func(endpoint string, prevErr error) (retryable bool, err error)) error {
	var lastErr error
	for range rounds {
		endpoints, err := c.resolver.NextEndpoints()
		if err != nil {
			return err
		}
		for _, ep := range endpoints {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			retryable, callErr := call(ep, lastErr)
			if callErr == nil || !retryable {
				return callErr
			}
			lastErr = callErr
		}
		_ = c.resolver.ResolveNowSync(ctx)
	}
	return lastErr
}

// Call executes a Mode 2 Bridge RPC over protobuf/gRPC with deadline propagation and automatic
// failover across ready replicas if a pod is terminating or unreachable.
func (c *BridgeClient) Call(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
	var deadlineMs int64
	if dl, ok := ctx.Deadline(); ok {
		rem := time.Until(dl).Milliseconds()
		if rem <= 0 {
			return nil, context.DeadlineExceeded
		}
		deadlineMs = rem
	}

	req := &pb.BridgeCallRequest{
		MethodId:      methodID,
		PluginId:      c.pluginID,
		SchemaVersion: c.schemaVersion,
		DeadlineMs:    deadlineMs,
		Payload:       payload,
	}

	var respPayload []byte
	err := c.failover(ctx, 4, func(endpoint string, _ error) (bool, error) {
		var retryable bool
		var callErr error
		respPayload, retryable, callErr = c.callOne(ctx, endpoint, req)
		return retryable, callErr
	})
	return respPayload, err
}

// DeactivateAll calls OnDeactivate of the plugin on every replica and makes the replicas stop. A
// replica that cannot be reached counts as stopped.
func (c *BridgeClient) DeactivateAll(ctx context.Context) error {
	req := &pb.BridgeCallRequest{MethodId: MethodDeactivateCluster, PluginId: c.pluginID, SchemaVersion: c.schemaVersion}
	endpoints := c.resolver.Endpoints()
	errs := make([]error, len(endpoints))
	var wg sync.WaitGroup
	for i, endpoint := range endpoints {
		wg.Go(func() {
			_, unreachable, err := c.callOne(ctx, endpoint, req)
			if !unreachable {
				errs[i] = err
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// CallOthers calls every replica except the one at senderIP, and returns the errors of those that did
// not get the call.
func (c *BridgeClient) CallOthers(ctx context.Context, senderIP, methodID string, payload []byte) error {
	req := &pb.BridgeCallRequest{MethodId: methodID, PluginId: c.pluginID, SchemaVersion: c.schemaVersion, Payload: payload}
	endpoints := c.resolver.Endpoints()
	errs := make([]error, len(endpoints))
	var wg sync.WaitGroup
	for i, endpoint := range endpoints {
		if host, _, err := net.SplitHostPort(endpoint); err == nil && host == senderIP {
			continue
		}
		wg.Go(func() { _, _, errs[i] = c.callOne(ctx, endpoint, req) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (c *BridgeClient) callOne(ctx context.Context, endpoint string, req *pb.BridgeCallRequest) ([]byte, bool, error) {
	conn, err := c.getConn(endpoint)
	if err != nil {
		return nil, true, err
	}

	resp, err := pb.NewBridgeServiceClient(conn).Call(ctx, req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		st := status.Convert(err)
		switch st.Code() {
		case codes.DeadlineExceeded:
			return nil, false, fmt.Errorf("%w: %s", context.DeadlineExceeded, st.Message())
		case codes.Canceled:
			// The caller can cancel between the check above and here.
			if ctx.Err() != nil {
				return nil, false, fmt.Errorf("%w: %s", context.Canceled, st.Message())
			}
			// Otherwise the pooled conn was closed or evicted concurrently (rolling
			// restart), so another replica can serve the call.
			c.evictConn(endpoint, conn)
			return nil, true, err
		case codes.Unavailable:
			c.evictConn(endpoint, conn)
			return nil, true, err
		}
		return nil, false, err
	}

	if resp.GetSchemaMismatch() {
		return nil, false, fmt.Errorf("%w: %s", ErrSchemaMismatch, resp.GetError())
	}
	if resp.GetError() != "" {
		return nil, false, errors.New(resp.GetError())
	}
	return resp.GetPayload(), false, nil
}

// Implemented queries the plugin-runner's implemented v1 hooks over protobuf/gRPC with failover.
func (c *BridgeClient) Implemented(ctx context.Context) ([]string, error) {
	var hooks []string
	err := c.failover(ctx, 4, func(endpoint string, _ error) (bool, error) {
		conn, err := c.getConn(endpoint)
		if err != nil {
			return true, err
		}
		resp, err := pb.NewBridgeServiceClient(conn).Implemented(ctx, &pb.EmptyRequest{})
		if err == nil {
			hooks = resp.GetHooks()
			return false, nil
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if code := status.Code(err); code == codes.Unavailable || (code == codes.Canceled && ctx.Err() == nil) {
			c.evictConn(endpoint, conn)
			return true, err
		}
		return false, err
	})
	return hooks, err
}

type headerTrackingWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *headerTrackingWriter) WriteHeader(code int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *headerTrackingWriter) Write(p []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(p)
}

func (w *headerTrackingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func isRetryableStreamErr(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	code := status.Code(err)
	return code == codes.Unavailable || code == codes.Canceled || errors.Is(err, context.Canceled)
}

// ServeHTTP proxies an HTTP request (including streaming SSE responses) to a healthy
// Mode 2 plugin-runner replica over BridgeService.ServeHTTP bidi gRPC streaming.
func (c *BridgeClient) ServeHTTP(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	return c.serveHTTP(ctx, w, r, func(ctx context.Context, cli pb.BridgeServiceClient) (sdk.HTTPClientStream, error) {
		return cli.ServeHTTP(ctx)
	})
}

// ServeMetrics asks one replica for the plugin's metrics.
func (c *BridgeClient) ServeMetrics(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	return c.serveHTTP(ctx, w, r, func(ctx context.Context, cli pb.BridgeServiceClient) (sdk.HTTPClientStream, error) {
		return cli.ServeMetrics(ctx)
	})
}

func (c *BridgeClient) serveHTTP(ctx context.Context, w http.ResponseWriter, r *http.Request, open func(context.Context, pb.BridgeServiceClient) (sdk.HTTPClientStream, error)) error {
	return c.failover(ctx, 2, func(endpoint string, prevErr error) (bool, error) {
		body := r.Body
		// A retry needs a fresh body; without one the previous error stands.
		if prevErr != nil && body != nil && body != http.NoBody {
			if r.GetBody == nil {
				return false, prevErr
			}
			replayed, err := r.GetBody()
			if err != nil {
				return false, prevErr
			}
			body = replayed
		}
		conn, err := c.getConn(endpoint)
		if err != nil {
			return true, err
		}
		streamCtx, cancel := context.WithCancel(ctx)
		stream, err := open(streamCtx, pb.NewBridgeServiceClient(conn))
		if err != nil {
			cancel()
			if isRetryableStreamErr(ctx, err) {
				c.evictConn(endpoint, conn)
				return true, err
			}
			return false, err
		}
		tw := &headerTrackingWriter{ResponseWriter: w}
		err = sdk.ProxyHTTPViaStream(cancel, stream, sdk.RequestHeadFromHTTP(r, ""), body, tw)
		// Once the response has started it cannot be replayed on another replica.
		if err != nil && !tw.wroteHeader && isRetryableStreamErr(ctx, err) {
			c.evictConn(endpoint, conn)
			return true, err
		}
		return false, err
	})
}
