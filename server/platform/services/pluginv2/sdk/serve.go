// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	MaxUDSSocketPathBytes = 107 // Linux sockaddr_un.sun_path is 108 bytes incl. NUL (GC5 #3).
	ServeHTTPHookMethod   = "ServeHTTP"
)

var ErrSocketPathTooLong = errors.New("sdk: UDS socket path must be < 108 bytes")

// ServerTLSProvider supplies a live-reloading mTLS server configuration (satisfied by *mtls.CertReloader).
type ServerTLSProvider interface {
	ServerTLSConfig() *tls.Config
}

// HookHandler processes an inbound v2 hook invocation and honors ctx cancellation on deadline.
type HookHandler func(ctx context.Context, method string, payload []byte) ([]byte, error)

// HTTPProxyRequest is the Mode 3 UDS ServeHTTP proxy envelope sent over /v2/hook/ServeHTTP.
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

// HTTPProxyResponse is the Mode 3 UDS ServeHTTP proxy envelope returned from /v2/hook/ServeHTTP.
type HTTPProxyResponse struct {
	StatusCode int                 `json:"status_code"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       []byte              `json:"body,omitempty"`
}

// ServerOption configures optional capabilities on sdk.Server.
type ServerOption func(*Server)

// WithHTTPHandler mounts the plugin's ServeHTTP handler on "/" (for Mode 4 mTLS & direct UDS)
// and automatically serves Mode 3 UDS HTTP proxy envelopes on /v2/hook/ServeHTTP.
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

// WithOnActivate registers the plugin's activation hook; /readyz remains 503 until Activate succeeds.
func WithOnActivate(fn func(ctx context.Context) error) ServerOption {
	return func(s *Server) {
		s.onActivate = fn
	}
}

// Server is the dual-mode Plugin v2 Go SDK server: the exact same binary serves over
// Linux UDS (Mode 3) and Kubernetes :8443 mTLS (Mode 4) (GC5 #1), with optional :9090
// probes/metrics, ServeHTTP routing + Mode 3 proxy envelope, OnConfigurationChange-before-OnActivate,
// and graceful Drain() semantics.
type Server struct {
	handler        HookHandler
	hooksMu        sync.RWMutex
	hooks          map[string]HookHandler
	httpHandler    http.Handler
	metricsHandler http.Handler
	onConfigChange func(ctx context.Context) error
	onActivate     func(ctx context.Context) error

	ready      atomic.Bool
	draining   atomic.Bool
	inFlight   atomic.Int64
	totalCalls atomic.Int64

	srv       *http.Server
	ln        net.Listener
	probeSrv  *http.Server
	probeLn   net.Listener
	drainOnce sync.Once
}

func NewServer(handler HookHandler, opts ...ServerOption) *Server {
	s := &Server{
		handler: handler,
		hooks:   make(map[string]HookHandler),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v2/hook/", s.handleHook)
	mux.HandleFunc("/v2/implemented", s.handleImplemented)
	mux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if s.ready.Load() && !s.draining.Load() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready\n"))
			return
		}
		http.Error(w, "not ready", http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/", s.handleDirectHTTP)

	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return s
}

func (s *Server) handleHook(w http.ResponseWriter, r *http.Request) {
	if s.draining.Load() {
		http.Error(w, "server draining", http.StatusServiceUnavailable)
		return
	}
	s.inFlight.Add(1)
	s.totalCalls.Add(1)
	defer s.inFlight.Add(-1)

	method := r.URL.Path[len("/v2/hook/"):]
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.hooksMu.RLock()
	httpH := s.httpHandler
	typedHandler := s.hooks[method]
	onConfigChange := s.onConfigChange
	s.hooksMu.RUnlock()

	if method == ServeHTTPHookMethod && httpH != nil {
		s.handleServeHTTPEnvelope(w, r, body, httpH)
		return
	}

	if method == HookOnConfigurationChange && typedHandler == nil && onConfigChange != nil {
		if err := onConfigChange(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
		return
	}

	fn := typedHandler
	if fn == nil {
		fn = s.handler
	}
	if fn == nil {
		http.Error(w, fmt.Sprintf("hook %q not implemented", method), http.StatusNotImplemented)
		return
	}
	out, err := fn(r.Context(), method, body)
	if err != nil {
		status := http.StatusInternalServerError
		var badReq *badRequestError
		if errors.As(err, &badReq) {
			status = http.StatusBadRequest
		} else if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			status = http.StatusGatewayTimeout
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

func (s *Server) handleDirectHTTP(w http.ResponseWriter, r *http.Request) {
	s.hooksMu.RLock()
	httpH := s.httpHandler
	s.hooksMu.RUnlock()
	if httpH == nil {
		http.NotFound(w, r)
		return
	}
	if s.draining.Load() {
		http.Error(w, "server draining", http.StatusServiceUnavailable)
		return
	}
	s.inFlight.Add(1)
	s.totalCalls.Add(1)
	defer s.inFlight.Add(-1)
	httpH.ServeHTTP(w, r)
}

// ImplementedHooks returns the sorted list of hook names registered on this Server.
func (s *Server) ImplementedHooks() []string {
	s.hooksMu.RLock()
	defer s.hooksMu.RUnlock()

	seen := make(map[string]struct{}, len(s.hooks)+3)
	for name := range s.hooks {
		seen[name] = struct{}{}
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

func (s *Server) handleImplemented(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(struct {
		Hooks []string `json:"hooks"`
	}{Hooks: s.ImplementedHooks()})
}

func (s *Server) handleServeHTTPEnvelope(w http.ResponseWriter, r *http.Request, payload []byte, httpH http.Handler) {
	var envReq HTTPProxyRequest
	if err := json.Unmarshal(payload, &envReq); err != nil {
		http.Error(w, fmt.Sprintf("decode ServeHTTP envelope: %v", err), http.StatusBadRequest)
		return
	}
	method := envReq.Method
	if method == "" {
		method = http.MethodGet
	}
	target := envReq.Path
	if target == "" {
		target = "/"
	}
	if envReq.RawQuery != "" {
		target += "?" + envReq.RawQuery
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), method, target, bytes.NewReader(envReq.Body))
	if err != nil {
		http.Error(w, fmt.Sprintf("build proxied request: %v", err), http.StatusBadRequest)
		return
	}
	for k, vals := range envReq.Headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	if envReq.UserID != "" {
		httpReq.Header.Set("Mattermost-User-Id", envReq.UserID)
	}
	if envReq.SessionID != "" {
		httpReq.Header.Set("X-Session-Id", envReq.SessionID)
	}
	if envReq.RequestID != "" {
		httpReq.Header.Set("X-Request-Id", envReq.RequestID)
	}
	if envReq.RemoteAddr != "" {
		httpReq.RemoteAddr = envReq.RemoteAddr
	}

	rec := httptest.NewRecorder()
	httpH.ServeHTTP(rec, httpReq)

	res := rec.Result()
	defer res.Body.Close()
	respBody, _ := io.ReadAll(res.Body)

	envResp := HTTPProxyResponse{
		StatusCode: res.StatusCode,
		Headers:    res.Header,
		Body:       respBody,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(&envResp)
}

// StartProbeServer binds the plaintext :9090 probe/metrics listener serving
// /livez, /healthz, /readyz, and /metrics (delegating to MetricsHandler if configured).
func (s *Server) StartProbeServer(addr string) (string, error) {
	if addr == "" {
		addr = ":9090"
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
	probeMux.HandleFunc("/metrics", func(w http.ResponseWriter, req *http.Request) {
		s.hooksMu.RLock()
		metricsH := s.metricsHandler
		s.hooksMu.RUnlock()
		if metricsH != nil {
			metricsH.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		readyVal := 0
		if s.ready.Load() && !s.draining.Load() {
			readyVal = 1
		}
		fmt.Fprintf(w, "mm_plugin_sdk_ready %d\nmm_plugin_sdk_inflight %d\nmm_plugin_sdk_calls_total %d\n",
			readyVal, s.inFlight.Load(), s.totalCalls.Load())
	})

	s.probeLn = ln
	s.probeSrv = &http.Server{
		Handler:           probeMux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = s.probeSrv.Serve(ln) }()
	return ln.Addr().String(), nil
}

// ProbeAddr returns the bound address of the probe server, or "" if not started.
func (s *Server) ProbeAddr() string {
	if s.probeLn == nil {
		return ""
	}
	return s.probeLn.Addr().String()
}

// Activate invokes OnConfigurationChange (if configured) BEFORE OnActivate (if configured),
// flipping /readyz to 200 OK only when both succeed and the server is not draining.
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
	}
	return nil
}

// Drain implements graceful SIGTERM shutdown: flips /readyz -> 503, rejects new calls with 503,
// waits for in-flight hook/HTTP calls to finish (bounded by ctx), and shuts down listeners
// WITHOUT invoking OnDeactivate.
func (s *Server) Drain(ctx context.Context) error {
	var err error
	s.drainOnce.Do(func() {
		s.draining.Store(true)
		s.ready.Store(false)
		if s.srv != nil {
			s.srv.SetKeepAlivesEnabled(false)
			if s.ln != nil {
				_ = s.ln.Close()
			}
			for s.inFlight.Load() > 0 {
				select {
				case <-ctx.Done():
					err = s.srv.Close()
					goto closeProbe
				case <-time.After(2 * time.Millisecond):
				}
			}
			shutCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
			_ = s.srv.Shutdown(shutCtx)
			cancel()
			err = s.srv.Close()
		}
	closeProbe:
		if s.probeSrv != nil {
			_ = s.probeSrv.Close()
		}
	})
	return err
}

// SocketPathForPlugin constructs a short deterministic UDS path guaranteed < 108 bytes,
// hashing baseDir if needed for long tarball fallback paths (GC5 #3).
func SocketPathForPlugin(baseDir, dnsSlug string) string {
	candidate := filepath.Join(baseDir, fmt.Sprintf("p-%s.sock", dnsSlug))
	if len(candidate) <= MaxUDSSocketPathBytes {
		return candidate
	}
	h := sha256.Sum256([]byte(baseDir + ":" + dnsSlug))
	return filepath.Join(os.TempDir(), "mm-"+hex.EncodeToString(h[:8])+".sock")
}

// ServeUDS starts the server on a Mode 3 Linux Unix Domain Socket with 0600 permissions.
func (s *Server) ServeUDS(socketPath string) error {
	if len(socketPath) > MaxUDSSocketPathBytes {
		return fmt.Errorf("%w: len=%d path=%q", ErrSocketPathTooLong, len(socketPath), socketPath)
	}
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(socketPath, 0600); err != nil {
		_ = ln.Close()
		return err
	}
	s.ln = ln
	go func() { _ = s.srv.Serve(ln) }()
	return nil
}

// ServeMTLS starts the same server over Mode 4 Kubernetes :8443 mTLS.
func (s *Server) ServeMTLS(addr string, tlsProvider ServerTLSProvider) (string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return "", err
	}
	s.ln = ln
	s.srv.TLSConfig = tlsProvider.ServerTLSConfig()
	go func() { _ = s.srv.ServeTLS(ln, "", "") }()
	return ln.Addr().String(), nil
}

func (s *Server) Close() error {
	var err error
	if s.srv != nil {
		err = s.srv.Close()
	}
	if s.probeSrv != nil {
		if pErr := s.probeSrv.Close(); pErr != nil && err == nil {
			err = pErr
		}
	}
	return err
}

// UDSClient invokes a Mode 3 plugin over its Unix Domain Socket, propagating request deadlines.
type UDSClient struct {
	httpClient *http.Client
}

func NewUDSClient(socketPath string) *UDSClient {
	return &UDSClient{
		httpClient: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", socketPath)
				},
				MaxIdleConns:        256,
				MaxIdleConnsPerHost: 256,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (c *UDSClient) Call(ctx context.Context, method string, payload []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://uds/v2/hook/"+method, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("uds status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

// ProxyHTTP sends an HTTPProxyRequest envelope over Mode 3 UDS /v2/hook/ServeHTTP and returns the decoded response.
func (c *UDSClient) ProxyHTTP(ctx context.Context, req *HTTPProxyRequest) (*HTTPProxyResponse, error) {
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	out, err := c.Call(ctx, ServeHTTPHookMethod, raw)
	if err != nil {
		return nil, err
	}
	var resp HTTPProxyResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// DoHTTP sends a direct HTTP request over Mode 3 UDS to the plugin's mounted http.Handler.
func (c *UDSClient) DoHTTP(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL = &url.URL{
		Scheme:   "http",
		Host:     "uds",
		Path:     req.URL.Path,
		RawQuery: req.URL.RawQuery,
	}
	clone.RequestURI = ""
	return c.httpClient.Do(clone)
}
