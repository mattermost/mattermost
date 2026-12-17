// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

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

	mu      sync.Mutex
	pingFn  func(ctx context.Context) error
	cancel  context.CancelFunc
	done    chan struct{}
	started bool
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

func (c *dbReadinessChecker) checkOnce(parentCtx context.Context) {
	c.mu.Lock()
	pingFn := c.pingFn
	c.mu.Unlock()

	if pingFn == nil {
		return
	}

	ctx, cancel := context.WithTimeout(parentCtx, c.timeout)
	defer cancel()

	err := pingFn(ctx)
	if err != nil {
		if parentCtx.Err() != nil {
			return
		}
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

// RunDBReadinessCheckForTest executes a single readiness check synchronously.
// Intended for tests.
func (s *Server) RunDBReadinessCheckForTest(ctx context.Context) {
	if s.dbReadiness != nil {
		s.dbReadiness.checkOnce(ctx)
	}
}

func (s *Server) pingMasterDB(ctx context.Context) error {
	st := s.Store()
	if st == nil {
		return errors.New("store is not initialized")
	}
	db := st.GetInternalMasterDB()
	if db == nil {
		return nil
	}
	return db.PingContext(ctx)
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
