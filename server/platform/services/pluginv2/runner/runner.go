// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const maxRunnerGRPCMsgSize = 64 << 20 // 64 MiB

// PluginTarget represents the plugin hosted inside the Mode 2 plugin-runner.
type PluginTarget interface {
	OnActivate(ctx context.Context) error
	OnDeactivate() error
	HandleBridgeCall(ctx context.Context, methodID string, payload []byte) ([]byte, error)
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

// ImplementedTarget is an optional interface a PluginTarget may implement to report
// the v1 hook names implemented by the supervised plugin.
type ImplementedTarget interface {
	ImplementedHooks() []string
}

// StoppableTarget is an optional interface a PluginTarget may implement to stop
// local supervised child processes cleanly during Drain, which does not call OnDeactivate.
type StoppableTarget interface {
	Stop() error
}

// HealthTarget is an optional interface a PluginTarget may implement to report that its child
// process no longer works.
type HealthTarget interface {
	PerformHealthCheck() error
}

// MetricsTarget is an optional interface for a PluginTarget with the ServeMetrics hook.
type MetricsTarget interface {
	ServeMetrics(w http.ResponseWriter, r *http.Request)
}

// UploadTarget is an optional interface for a PluginTarget with the FileWillBeUploaded hook.
type UploadTarget interface {
	FileWillBeUploaded(ctx context.Context, arguments []byte, file io.Reader, replacement io.Writer) (result []byte, err error)
}

const (
	defaultHealthInterval = 10 * time.Second
	defaultHealthTimeout  = 30 * time.Second
	defaultStayInterval   = 10 * time.Second
)

var scrubbedEnvPrefixes = []string{
	"MM_SQLSETTINGS_",
	"MM_PLUGIN_",
	"MM_CORE_GATEWAY_",
	"MM_CACHESETTINGS_",
	"REDIS_",
	"DATABASE_URL",
	"PGPASSWORD",
	"PGHOST",
	"PGPORT",
	"PGUSER",
	"PGDATABASE",
}

// SanitizeChildEnv removes the credentials of Core and the runner's own settings from the
// environment of the plugin's process.
func SanitizeChildEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(key)
		if !slices.ContainsFunc(scrubbedEnvPrefixes, func(p string) bool { return strings.HasPrefix(upper, p) }) {
			out = append(out, kv)
		}
	}
	return out
}

type Config struct {
	TLSAddr   string // Default ":9443"
	ProbeAddr string // Default ":9090"
	Reloader  *mtls.CertReloader
	Target    PluginTarget

	// CoreSAN is the DNS name in Core's certificate. Only a client with it may call the plugin.
	CoreSAN string

	HealthInterval time.Duration // Default 10 seconds
	HealthTimeout  time.Duration // How long the target may take to answer; default 30 seconds
	StayInterval   time.Duration // How often the runner asks whether it may stay active; default 10 seconds

	Logf func(format string, args ...any) // Default: no log
}

// Runner is the Mode 2 plugin-runner host:
//   - :9443 single mTLS gRPC (HTTP/2) server serving BridgeService (Call, Implemented, streaming ServeHTTP)
//     and grpc.health.v1.Health
//   - :9090 plaintext HTTP serving ONLY /livez, /readyz, and /metrics
//   - SIGTERM makes Run call OnDeactivate if Core says that no other pod runs the plugin
//   - Drain flips /readyz -> 503 and gRPC health -> NOT_SERVING, and drains in-flight calls
//   - a target that stops working flips /livez and /readyz -> 503, and Run returns, so that the
//     process exits and Kubernetes starts it again
//   - DeactivateCluster Bridge RPC explicitly invokes OnDeactivate (uninstall / cluster disable), and
//     the process exits after it
type Runner struct {
	cfg Config

	ready      atomic.Bool
	draining   atomic.Bool
	inFlight   atomic.Int64
	totalCalls atomic.Int64

	tlsLn       net.Listener
	probeLn     net.Listener
	grpcServer  *grpc.Server
	healthSrv   *health.Server
	probeServer *http.Server
	startOnce   sync.Once
	stopOnce    sync.Once

	failed   chan struct{} // closed when the target stopped working
	failure  error         // why; set before failed is closed
	stopping chan struct{} // closed when Drain starts

	mu               sync.Mutex
	state            runState
	deactivations    int
	cancelActivation context.CancelFunc
	deactivated      chan struct{} // closed after DeactivateCluster stopped the plugin
}

func NewRunner(cfg Config) *Runner {
	if cfg.TLSAddr == "" {
		cfg.TLSAddr = ":9443"
	}
	if cfg.ProbeAddr == "" {
		cfg.ProbeAddr = ":9090"
	}
	if cfg.HealthInterval <= 0 {
		cfg.HealthInterval = defaultHealthInterval
	}
	if cfg.HealthTimeout <= 0 {
		cfg.HealthTimeout = defaultHealthTimeout
	}
	if cfg.StayInterval <= 0 {
		cfg.StayInterval = defaultStayInterval
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	return &Runner{cfg: cfg, failed: make(chan struct{}), stopping: make(chan struct{}), deactivated: make(chan struct{})}
}

// Start binds both :9443 (single mTLS gRPC listener) and :9090 (plaintext probes/metrics)
// and starts serving. /readyz remains 503 (and gRPC health NOT_SERVING) until Run has
// activated the plugin.
func (r *Runner) Start() error {
	var startErr error
	r.startOnce.Do(func() {
		tlsConfig, err := sdk.RequireClientName(r.cfg.Reloader.ServerTLSConfig(), r.cfg.CoreSAN)
		if err != nil {
			startErr = err
			return
		}
		r.tlsLn, err = net.Listen("tcp", r.cfg.TLSAddr)
		if err != nil {
			startErr = fmt.Errorf("listen tls %s: %w", r.cfg.TLSAddr, err)
			return
		}
		r.probeLn, err = net.Listen("tcp", r.cfg.ProbeAddr)
		if err != nil {
			_ = r.tlsLn.Close()
			startErr = fmt.Errorf("listen probe %s: %w", r.cfg.ProbeAddr, err)
			return
		}

		var implFn func() []string
		if it, ok := r.cfg.Target.(ImplementedTarget); ok {
			implFn = it.ImplementedHooks
		}

		var metrics http.Handler
		if mt, ok := r.cfg.Target.(MetricsTarget); ok {
			metrics = http.HandlerFunc(mt.ServeMetrics)
		}
		var upload transport.UploadHandler
		if ut, ok := r.cfg.Target.(UploadTarget); ok {
			upload = ut.FileWillBeUploaded
		}

		bridgeSvc := transport.NewBridgeGRPCService(transport.BridgeServerConfig{
			SchemaVersion: transport.BridgeSchemaVersion,
			Handler: func(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
				if methodID == transport.MethodDeactivateCluster {
					return nil, r.deactivate()
				}
				return r.cfg.Target.HandleBridgeCall(ctx, methodID, payload)
			},
			Implemented:    implFn,
			HTTPHandler:    http.HandlerFunc(r.cfg.Target.ServeHTTP),
			MetricsHandler: metrics,
			UploadHandler:  upload,
			OnStart: func(methodID string) bool {
				if r.draining.Load() || (!r.ready.Load() && methodID != transport.MethodDeactivateCluster) {
					return false
				}
				r.inFlight.Add(1)
				r.totalCalls.Add(1)
				return true
			},
			OnDone: func() {
				r.inFlight.Add(-1)
			},
		})

		r.healthSrv = health.NewServer()
		r.setServingStatus(grpc_health_v1.HealthCheckResponse_NOT_SERVING)

		r.grpcServer = grpc.NewServer(
			grpc.Creds(credentials.NewTLS(tlsConfig)),
			grpc.MaxRecvMsgSize(maxRunnerGRPCMsgSize),
			grpc.MaxSendMsgSize(maxRunnerGRPCMsgSize),
		)
		pb.RegisterBridgeServiceServer(r.grpcServer, bridgeSvc)
		grpc_health_v1.RegisterHealthServer(r.grpcServer, r.healthSrv)

		probeMux := http.NewServeMux()
		probeMux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
			if r.hasFailed() {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("plugin stopped\n"))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
		})
		probeMux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
			if !r.ready.Load() || r.draining.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("not ready\n"))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready\n"))
		})
		probeMux.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; version=0.0.4")
			readyVal := 0
			if r.ready.Load() && !r.draining.Load() {
				readyVal = 1
			}
			fmt.Fprintf(w, "mm_plugin_runner_ready %d\nmm_plugin_runner_inflight %d\nmm_plugin_runner_calls_total %d\n",
				readyVal, r.inFlight.Load(), r.totalCalls.Load())
		})

		r.probeServer = &http.Server{
			Handler:           probeMux,
			ReadHeaderTimeout: 5 * time.Second,
		}

		go func() {
			_ = r.grpcServer.Serve(r.tlsLn)
		}()
		go func() {
			_ = r.probeServer.Serve(r.probeLn)
		}()
	})
	return startErr
}

func (r *Runner) startWatch() {
	if ht, ok := r.cfg.Target.(HealthTarget); ok {
		go r.watch(ht)
	}
}

func (r *Runner) hasFailed() bool {
	select {
	case <-r.failed:
		return true
	default:
		return false
	}
}

// watch checks the target until it fails or the runner stops.
func (r *Runner) watch(target HealthTarget) {
	ticker := time.NewTicker(r.cfg.HealthInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopping:
			return
		case <-ticker.C:
		}
		result := make(chan error, 1)
		go func() { result <- target.PerformHealthCheck() }()
		var err error
		select {
		case <-r.stopping:
			return
		case err = <-result:
		case <-time.After(r.cfg.HealthTimeout):
			err = fmt.Errorf("no answer within %s", r.cfg.HealthTimeout)
		}
		if err == nil || r.draining.Load() {
			continue
		}
		r.setNotReady()
		r.failure = fmt.Errorf("the plugin stopped working: %w", err)
		close(r.failed)
		return
	}
}

// setServingStatus reports status for the server as a whole and for BridgeService.
// It does nothing before Start.
func (r *Runner) setServingStatus(status grpc_health_v1.HealthCheckResponse_ServingStatus) {
	if r.healthSrv == nil {
		return
	}
	r.healthSrv.SetServingStatus("", status)
	r.healthSrv.SetServingStatus(pb.BridgeService_ServiceDesc.ServiceName, status)
}

// Drain flips /readyz -> 503 and gRPC health -> NOT_SERVING, rejects new calls with
// codes.Unavailable, drains in-flight calls via GracefulStop, and shuts down. Run has called
// OnDeactivate before if it had to.
func (r *Runner) Drain(ctx context.Context) error {
	var err error
	r.stopOnce.Do(func() {
		r.draining.Store(true)
		close(r.stopping)
		r.setNotReady()
		if r.grpcServer != nil {
			done := make(chan struct{})
			go func() {
				r.grpcServer.GracefulStop()
				close(done)
			}()
			timer := time.NewTimer(5 * time.Second)
			defer timer.Stop()
			select {
			case <-done:
			case <-ctx.Done():
				r.grpcServer.Stop()
				<-done
			case <-timer.C:
				r.grpcServer.Stop()
				<-done
			}
		}
		if r.probeServer != nil {
			_ = r.probeServer.Close()
		}
		if st, ok := r.cfg.Target.(StoppableTarget); ok {
			if stopErr := st.Stop(); stopErr != nil && err == nil {
				err = stopErr
			}
		}
	})
	return err
}

func (r *Runner) TLSAddr() string {
	if r.tlsLn == nil {
		return ""
	}
	return r.tlsLn.Addr().String()
}

func (r *Runner) ProbeAddr() string {
	if r.probeLn == nil {
		return ""
	}
	return r.probeLn.Addr().String()
}
