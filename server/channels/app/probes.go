// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pkgerrors "github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	dbReadinessCheckInterval    = 5 * time.Second
	dbReadinessCheckTimeout     = 2 * time.Second
	dbReadinessFailureThreshold = 3
)

type probeResponse struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type dbReadinessChecker struct {
	interval         time.Duration
	timeout          time.Duration
	failureThreshold int
	logger           mlog.LoggerIFace

	healthy             atomic.Bool
	consecutiveFailures atomic.Int32

	mu         sync.Mutex
	pingFn     func(ctx context.Context) error
	inFlightCh chan error
	cancel     context.CancelFunc
	done       chan struct{}
	started    bool
}

func newDBReadinessChecker(
	pingFn func(ctx context.Context) error,
	interval time.Duration,
	timeout time.Duration,
	failureThreshold int,
	logger mlog.LoggerIFace,
) *dbReadinessChecker {
	if failureThreshold <= 0 {
		failureThreshold = 1
	}
	c := &dbReadinessChecker{
		pingFn:           pingFn,
		interval:         interval,
		timeout:          timeout,
		failureThreshold: failureThreshold,
		logger:           logger,
	}
	// The server has already connected to the database during NewServer; start healthy
	// so readiness succeeds immediately once Start() completes.
	c.healthy.Store(true)
	return c
}

func (c *dbReadinessChecker) Healthy() bool {
	return c.healthy.Load()
}

func (c *dbReadinessChecker) SetPingFn(fn func(ctx context.Context) error) {
	c.mu.Lock()
	c.pingFn = fn
	c.mu.Unlock()
}

func (c *dbReadinessChecker) recordResult(err error) {
	if err != nil {
		failures := c.consecutiveFailures.Add(1)
		if int(failures) >= c.failureThreshold {
			wasHealthy := c.healthy.Swap(false)
			if wasHealthy && c.logger != nil {
				c.logger.Warn("Master database readiness check failed; marking server not ready",
					mlog.Int("consecutive_failures", int(failures)),
					mlog.Err(err),
				)
			}
		}
		return
	}

	c.consecutiveFailures.Store(0)
	wasHealthy := c.healthy.Swap(true)
	if !wasHealthy && c.logger != nil {
		c.logger.Info("Master database readiness check recovered; marking server ready")
	}
}

func (c *dbReadinessChecker) checkOnce(parentCtx context.Context) {
	c.mu.Lock()
	pingFn := c.pingFn
	ch := c.inFlightCh
	if ch == nil && pingFn != nil {
		ch = make(chan error, 1)
		c.inFlightCh = ch
		// Run at most one ping goroutine at a time so a driver call that ignores
		// context cancellation (e.g. a blackholed TCP socket in lib/pq) cannot
		// block the readiness deadline, hang Stop(), or accumulate goroutines.
		go func(fn func(context.Context) error, resultCh chan error) {
			pingCtx, pingCancel := context.WithTimeout(context.Background(), c.timeout)
			defer pingCancel()
			err := fn(pingCtx)
			c.mu.Lock()
			if c.inFlightCh == resultCh {
				c.inFlightCh = nil
			}
			c.mu.Unlock()
			resultCh <- err
		}(pingFn, ch)
	}
	c.mu.Unlock()

	if ch == nil {
		return
	}

	timer := time.NewTimer(c.timeout)
	defer timer.Stop()

	select {
	case err := <-ch:
		if parentCtx.Err() != nil {
			return
		}
		c.recordResult(err)
	case <-timer.C:
		if parentCtx.Err() != nil {
			return
		}
		c.recordResult(context.DeadlineExceeded)
	case <-parentCtx.Done():
		return
	}
}

func (c *dbReadinessChecker) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.started {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.cancel = cancel
	c.done = done
	c.started = true

	go func() {
		defer close(done)
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.checkOnce(ctx)
			}
		}
	}()
}

func (c *dbReadinessChecker) Stop() {
	c.mu.Lock()
	if !c.started {
		c.mu.Unlock()
		return
	}
	cancel := c.cancel
	done := c.done
	c.started = false
	c.cancel = nil
	c.done = nil
	c.mu.Unlock()

	cancel()
	<-done
}

// SetDraining sets whether the server is draining traffic for shutdown.
// While draining, readiness probes (/readyz) report 503 Service Unavailable.
func (s *Server) SetDraining(draining bool) {
	s.draining.Store(draining)
	if s.platform != nil {
		s.platform.SetDraining(draining)
	}
}

// IsDraining reports whether the server is currently draining traffic for shutdown.
func (s *Server) IsDraining() bool {
	return s.draining.Load()
}

// IsStarted reports whether Server.Start() has completed.
func (s *Server) IsStarted() bool {
	return s.started.Load()
}

// SetDBReadinessPingForTest replaces the master database ping function used by the
// background readiness checker. Intended for tests.
func (s *Server) SetDBReadinessPingForTest(fn func(ctx context.Context) error) {
	if s.dbReadiness != nil {
		s.dbReadiness.SetPingFn(fn)
	}
}

// StopDBReadinessCheckerForTest stops the background readiness checker goroutine
// so tests can drive checks deterministically via RunDBReadinessCheckForTest.
func (s *Server) StopDBReadinessCheckerForTest() {
	if s.dbReadiness != nil {
		s.dbReadiness.Stop()
	}
}

// RunDBReadinessCheckForTest executes a single readiness check synchronously.
// Intended for tests.
func (s *Server) RunDBReadinessCheckForTest(ctx context.Context) {
	if s.dbReadiness != nil {
		s.dbReadiness.checkOnce(ctx)
	}
}

func (s *Server) pingMasterDB(ctx context.Context) error {
	if s.platform == nil {
		return errors.New("platform is not initialized")
	}
	return s.platform.PingMasterDB(ctx)
}

func (s *Server) probeListenAddress() string {
	if s.platform == nil || s.platform.Config() == nil || s.platform.Config().ServiceSettings.ProbeListenAddress == nil {
		return ""
	}
	return strings.TrimSpace(*s.platform.Config().ServiceSettings.ProbeListenAddress)
}

func writeProbeResponse(w http.ResponseWriter, statusCode int, status, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(probeResponse{
		Status: status,
		Reason: reason,
	})
}

func (s *Server) handleLivez(w http.ResponseWriter, _ *http.Request) {
	writeProbeResponse(w, http.StatusOK, model.StatusOk, "")
}

func (s *Server) handleStartupz(w http.ResponseWriter, _ *http.Request) {
	if !s.IsStarted() {
		writeProbeResponse(w, http.StatusServiceUnavailable, model.StatusUnhealthy, "starting")
		return
	}
	writeProbeResponse(w, http.StatusOK, model.StatusOk, "")
}

func (s *Server) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if !s.IsStarted() {
		writeProbeResponse(w, http.StatusServiceUnavailable, model.StatusUnhealthy, "starting")
		return
	}
	if s.IsDraining() {
		writeProbeResponse(w, http.StatusServiceUnavailable, model.StatusUnhealthy, "draining")
		return
	}
	if s.dbReadiness != nil && !s.dbReadiness.Healthy() {
		writeProbeResponse(w, http.StatusServiceUnavailable, model.StatusUnhealthy, "database")
		return
	}
	writeProbeResponse(w, http.StatusOK, model.StatusOk, "")
}

func (s *Server) registerProbeRoutes() {
	s.RootRouter.HandleFunc("/livez", s.handleLivez).Methods(http.MethodGet)
	s.RootRouter.HandleFunc("/readyz", s.handleReadyz).Methods(http.MethodGet)
	s.RootRouter.HandleFunc("/startupz", s.handleStartupz).Methods(http.MethodGet)
}

// registerDisabledProbeRoutes shadows /livez, /readyz, and /startupz on the main
// listener with explicit 404 responses so requests do not fall through to the
// SPA catch-all route and falsely return 200 OK.
func (s *Server) registerDisabledProbeRoutes() {
	s.RootRouter.HandleFunc("/livez", http.NotFound)
	s.RootRouter.HandleFunc("/readyz", http.NotFound)
	s.RootRouter.HandleFunc("/startupz", http.NotFound)
}

func (s *Server) newProbeMux() http.Handler {
	getOnly := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			h(w, r)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/livez", getOnly(s.handleLivez))
	mux.HandleFunc("/readyz", getOnly(s.handleReadyz))
	mux.HandleFunc("/startupz", getOnly(s.handleStartupz))
	return mux
}

func (s *Server) startProbeServer(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return pkgerrors.Wrapf(err, "failed to listen on probe address %q", addr)
	}
	s.ProbeListenAddr = ln.Addr().(*net.TCPAddr)

	srv := &http.Server{
		Handler:           s.newProbeMux(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          s.Log().With(mlog.String("source", "probeserver")).StdLogger(mlog.LvlError),
	}

	done := make(chan struct{})
	s.probeServer = srv
	s.probeDidFinishListen = done

	s.Log().Info("Probe server is listening", mlog.String("address", ln.Addr().String()))

	go func() {
		defer close(done)
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			s.Log().Error("Error serving probe server", mlog.Err(serveErr))
		}
	}()

	return nil
}

func (s *Server) stopProbeServer() {
	if s.probeServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), TimeToWaitForConnectionsToCloseOnServerShutdown)
		defer cancel()
		if err := s.probeServer.Shutdown(ctx); err != nil {
			s.Log().Warn("Unable to shutdown probe server", mlog.Err(err))
		}
		if s.probeDidFinishListen != nil {
			<-s.probeDidFinishListen
		}
		s.probeServer.Close()
		s.probeServer = nil
		s.probeDidFinishListen = nil
	}
}

func isProbePath(p string) bool {
	return p == "/livez" || p == "/readyz" || p == "/startupz"
}

func bypassRateLimitForProbes(rateLimited, direct http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && isProbePath(r.URL.Path) {
			direct.ServeHTTP(w, r)
			return
		}
		rateLimited.ServeHTTP(w, r)
	})
}
