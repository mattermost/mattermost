// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"context"
	"fmt"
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

// ConfigurableTarget is an optional interface a PluginTarget may implement to receive
// OnConfigurationChange before OnActivate (matching Mode 1 Core activation ordering).
type ConfigurableTarget interface {
	OnConfigurationChange() error
}

// ImplementedTarget is an optional interface a PluginTarget may implement to report
// the v1 hook names implemented by the supervised plugin.
type ImplementedTarget interface {
	ImplementedHooks() []string
}

// StoppableTarget is an optional interface a PluginTarget may implement to stop
// local supervised child processes cleanly during Drain/SIGTERM without invoking
// cluster-wide OnDeactivate.
type StoppableTarget interface {
	Stop() error
}

// HealthTarget is an optional interface a PluginTarget may implement to report that its child
// process no longer works.
type HealthTarget interface {
	PerformHealthCheck() error
}

const (
	defaultHealthInterval = 10 * time.Second
	defaultHealthTimeout  = 30 * time.Second
)

var scrubbedEnvPrefixes = []string{
	"MM_SQLSETTINGS_",
	"MM_PLUGIN_DB_DSN",
	"MM_CACHESETTINGS_",
	"REDIS_",
	"DATABASE_URL",
	"PGPASSWORD",
	"PGHOST",
	"PGPORT",
	"PGUSER",
	"PGDATABASE",
}

// SanitizeChildEnv strips all Mattermost Core database and Redis credentials from the
// child plugin process environment unless legacySharedOptIn is explicitly true.
func SanitizeChildEnv(env []string, legacySharedOptIn bool) []string {
	if legacySharedOptIn {
		out := make([]string, len(env))
		copy(out, env)
		return out
	}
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
	TLSAddr   string // Default ":8443"
	ProbeAddr string // Default ":9090"
	Reloader  *mtls.CertReloader
	Target    PluginTarget

	// CoreSAN is the DNS name in Core's certificate. Only a client with it may call the plugin.
	CoreSAN string

	HealthInterval time.Duration // Default 10 seconds
	HealthTimeout  time.Duration // How long the target may take to answer; default 30 seconds
}

// Runner is the Mode 2 plugin-runner host:
//   - :8443 single mTLS gRPC (HTTP/2) server serving BridgeService (Call, Implemented, streaming ServeHTTP)
//     and grpc.health.v1.Health
//   - :9090 plaintext HTTP serving ONLY /livez, /readyz, and /metrics
//   - SIGTERM/Drain flips /readyz -> 503 and gRPC health -> NOT_SERVING, drains in-flight calls,
//     and exits WITHOUT calling OnDeactivate
//   - a target that stops working flips /livez and /readyz -> 503 and closes Failed(), so that the
//     process exits and Kubernetes starts it again
//   - DeactivateCluster Bridge RPC explicitly invokes OnDeactivate (uninstall / cluster disable)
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
}

func NewRunner(cfg Config) *Runner {
	if cfg.TLSAddr == "" {
		cfg.TLSAddr = ":8443"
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
	return &Runner{cfg: cfg, failed: make(chan struct{}), stopping: make(chan struct{})}
}

// Start binds both :8443 (single mTLS gRPC listener) and :9090 (plaintext probes/metrics)
// and starts serving. /readyz remains 503 (and gRPC health NOT_SERVING) until Activate(ctx)
// completes successfully.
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

		bridgeSvc := transport.NewBridgeGRPCService(transport.BridgeServerConfig{
			SchemaVersion: transport.BridgeSchemaVersion,
			Handler: func(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
				if methodID == transport.MethodDeactivateCluster {
					return nil, r.cfg.Target.OnDeactivate()
				}
				return r.cfg.Target.HandleBridgeCall(ctx, methodID, payload)
			},
			Implemented: implFn,
			HTTPHandler: http.HandlerFunc(r.cfg.Target.ServeHTTP),
			OnStart: func() bool {
				if r.draining.Load() {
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

// Activate invokes OnConfigurationChange (if implemented) before OnActivate and marks
// /readyz as 200 OK and gRPC health as SERVING only on success.
func (r *Runner) Activate(ctx context.Context) error {
	if ct, ok := r.cfg.Target.(ConfigurableTarget); ok {
		if err := ct.OnConfigurationChange(); err != nil {
			return err
		}
	}
	if err := r.cfg.Target.OnActivate(ctx); err != nil {
		return err
	}
	if !r.draining.Load() {
		r.ready.Store(true)
		r.setServingStatus(grpc_health_v1.HealthCheckResponse_SERVING)
	}
	if ht, ok := r.cfg.Target.(HealthTarget); ok {
		go r.watch(ht)
	}
	return nil
}

// Failed is closed when the activated plugin stopped working. The process should then exit.
func (r *Runner) Failed() <-chan struct{} { return r.failed }

// Err returns why Failed is closed.
func (r *Runner) Err() error {
	if !r.hasFailed() {
		return nil
	}
	return r.failure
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
		r.ready.Store(false)
		r.setServingStatus(grpc_health_v1.HealthCheckResponse_NOT_SERVING)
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

// Drain handles SIGTERM: flips /readyz -> 503 and gRPC health -> NOT_SERVING, rejects new
// calls with codes.Unavailable, drains in-flight calls via GracefulStop, and shuts down
// WITHOUT invoking plugin OnDeactivate().
func (r *Runner) Drain(ctx context.Context) error {
	var err error
	r.stopOnce.Do(func() {
		r.draining.Store(true)
		close(r.stopping)
		r.ready.Store(false)
		r.setServingStatus(grpc_health_v1.HealthCheckResponse_NOT_SERVING)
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
