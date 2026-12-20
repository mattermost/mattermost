// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package runner

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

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

// StoppableTarget is an optional interface a PluginTarget may implement to stop
// local supervised child processes cleanly during Drain/SIGTERM without invoking
// cluster-wide OnDeactivate.
type StoppableTarget interface {
	Stop() error
}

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
		scrub := false
		for _, p := range scrubbedEnvPrefixes {
			if strings.HasPrefix(upper, p) {
				scrub = true
				break
			}
		}
		if !scrub {
			out = append(out, kv)
		}
	}
	return out
}

type Config struct {
	TLSAddr        string // Default ":8443"
	ProbeAddr      string // Default ":9090"
	SchemaVersion  uint32 // Default transport.BridgeSchemaVersion
	Reloader       *mtls.CertReloader
	Target         PluginTarget
	MetricsHandler http.Handler // Optional custom Prometheus registry handler appended/served on :9090/metrics.
}

// Runner is the razor-thin Mode 2 plugin-runner host:
//   - :8443 mTLS HTTP/2+HTTP/1.1 serving Bridge v1 RPCs and plugin ServeHTTP/SSE/WS
//   - :9090 plaintext serving ONLY /livez, /readyz, and /metrics
//   - SIGTERM/Drain flips /readyz -> 503, drains in-flight calls, and exits WITHOUT calling OnDeactivate
//   - DeactivateCluster Bridge RPC explicitly invokes OnDeactivate (uninstall / cluster disable)
type Runner struct {
	cfg Config

	ready       atomic.Bool
	draining    atomic.Bool
	inFlight    atomic.Int64
	totalCalls  atomic.Int64

	tlsLn       net.Listener
	probeLn     net.Listener
	tlsServer   *http.Server
	probeServer *http.Server
	startOnce   sync.Once
	stopOnce    sync.Once
}

func NewRunner(cfg Config) *Runner {
	if cfg.TLSAddr == "" {
		cfg.TLSAddr = ":8443"
	}
	if cfg.ProbeAddr == "" {
		cfg.ProbeAddr = ":9090"
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = transport.BridgeSchemaVersion
	}
	return &Runner{cfg: cfg}
}

// Start binds both :8443 (mTLS) and :9090 (plaintext probes/metrics) and starts serving.
// /readyz remains 503 until Activate(ctx) completes successfully.
func (r *Runner) Start() error {
	var startErr error
	r.startOnce.Do(func() {
		var err error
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

		bridgeHandler := transport.NewBridgeHTTPHandler(r.cfg.SchemaVersion, func(ctx context.Context, methodID string, payload []byte) ([]byte, error) {
			if methodID == transport.MethodDeactivateCluster {
				return nil, r.cfg.Target.OnDeactivate()
			}
			return r.cfg.Target.HandleBridgeCall(ctx, methodID, payload)
		})

		tlsMux := http.NewServeMux()
		tlsMux.Handle(transport.BridgeRPCPath, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if r.draining.Load() {
				http.Error(w, "runner draining", http.StatusServiceUnavailable)
				return
			}
			r.inFlight.Add(1)
			r.totalCalls.Add(1)
			defer r.inFlight.Add(-1)
			bridgeHandler.ServeHTTP(w, req)
		}))
		tlsMux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
			if r.draining.Load() {
				http.Error(w, "runner draining", http.StatusServiceUnavailable)
				return
			}
			r.inFlight.Add(1)
			r.totalCalls.Add(1)
			defer r.inFlight.Add(-1)
			r.cfg.Target.ServeHTTP(w, req)
		})

		r.tlsServer = &http.Server{
			Handler:           tlsMux,
			TLSConfig:         r.cfg.Reloader.ServerTLSConfig(),
			ReadHeaderTimeout: 10 * time.Second,
		}

		probeMux := http.NewServeMux()
		probeMux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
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
		probeMux.HandleFunc("/metrics", func(w http.ResponseWriter, req *http.Request) {
			if r.cfg.MetricsHandler != nil {
				r.cfg.MetricsHandler.ServeHTTP(w, req)
				return
			}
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
			_ = r.tlsServer.ServeTLS(r.tlsLn, "", "")
		}()
		go func() {
			_ = r.probeServer.Serve(r.probeLn)
		}()
	})
	return startErr
}

// Activate invokes OnConfigurationChange (if implemented) before OnActivate and marks
// /readyz as 200 OK only on success.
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
	}
	return nil
}

// Drain handles SIGTERM: flips /readyz -> 503, rejects new calls with 503, drains
// in-flight calls cleanly, and shuts down WITHOUT invoking plugin OnDeactivate().
func (r *Runner) Drain(ctx context.Context) error {
	var err error
	r.stopOnce.Do(func() {
		r.draining.Store(true)
		r.ready.Store(false)
		if r.tlsServer != nil {
			r.tlsServer.SetKeepAlivesEnabled(false)
			// Close listener immediately so no new connections arrive, wait for in-flight RPCs,
			// then close any idle keep-alive/HTTP2 connections cleanly.
			_ = r.tlsLn.Close()
			deadline := time.NewTimer(5 * time.Second)
			defer deadline.Stop()
			for r.inFlight.Load() > 0 {
				select {
				case <-ctx.Done():
					err = r.tlsServer.Close()
					goto closeProbe
				case <-deadline.C:
					err = r.tlsServer.Close()
					goto closeProbe
				case <-time.After(2 * time.Millisecond):
				}
			}
			// Allow graceful HTTP/2 GOAWAY and final frame flush before force-closing idle sockets.
			shutCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
			_ = r.tlsServer.Shutdown(shutCtx)
			cancel()
			err = r.tlsServer.Close()
		}
	closeProbe:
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
