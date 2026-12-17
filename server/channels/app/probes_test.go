// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestDBReadinessChecker(t *testing.T) {
	t.Run("fails after three consecutive errors and recovers on first success", func(t *testing.T) {
		var shouldFail atomic.Bool
		checker := newDBReadinessChecker(
			func(_ context.Context) error {
				if shouldFail.Load() {
					return errors.New("connection refused")
				}
				return nil
			},
			time.Hour,
			time.Second,
			dbReadinessFailureThreshold,
			nil,
		)

		assert.True(t, checker.Healthy())

		shouldFail.Store(true)
		checker.checkOnce(context.Background())
		assert.True(t, checker.Healthy(), "1st failure should keep checker healthy")

		checker.checkOnce(context.Background())
		assert.True(t, checker.Healthy(), "2nd failure should keep checker healthy")

		checker.checkOnce(context.Background())
		assert.False(t, checker.Healthy(), "3rd consecutive failure should mark checker unhealthy")

		shouldFail.Store(false)
		checker.checkOnce(context.Background())
		assert.True(t, checker.Healthy(), "single success should recover checker")

		// Failure counter must have reset on recovery.
		shouldFail.Store(true)
		checker.checkOnce(context.Background())
		checker.checkOnce(context.Background())
		assert.True(t, checker.Healthy(), "counter should reset after recovery")

		checker.checkOnce(context.Background())
		assert.False(t, checker.Healthy(), "3rd failure after reset should mark unhealthy")
	})

	t.Run("enforces per-check timeout", func(t *testing.T) {
		checker := newDBReadinessChecker(
			func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
			time.Hour,
			20*time.Millisecond,
			1,
			nil,
		)

		start := time.Now()
		checker.checkOnce(context.Background())
		elapsed := time.Since(start)

		assert.False(t, checker.Healthy())
		assert.Less(t, elapsed, time.Second)
	})

	t.Run("background loop updates cached state and stops cleanly", func(t *testing.T) {
		var calls atomic.Int32
		checker := newDBReadinessChecker(
			func(_ context.Context) error {
				calls.Add(1)
				return errors.New("db down")
			},
			10*time.Millisecond,
			50*time.Millisecond,
			3,
			nil,
		)

		checker.Start()
		checker.Start() // idempotent

		require.Eventually(t, func() bool {
			return !checker.Healthy()
		}, 2*time.Second, 10*time.Millisecond)

		checker.Stop()
		checker.Stop() // idempotent

		// Stop does not wait for a ping already in flight, so that call may
		// still finish. Once it has, the loop must not start another.
		require.Eventually(t, func() bool {
			count := calls.Load()
			time.Sleep(30 * time.Millisecond)
			return calls.Load() == count
		}, time.Second, 10*time.Millisecond)

		countAfterStop := calls.Load()
		time.Sleep(50 * time.Millisecond)
		assert.Equal(t, countAfterStop, calls.Load(), "background checker must not ping after Stop")
	})

	t.Run("enforces deadline and Stop without accumulating checks when ping ignores context cancellation", func(t *testing.T) {
		release := make(chan struct{})
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
		})

		var calls atomic.Int32
		checker := newDBReadinessChecker(
			func(_ context.Context) error {
				if calls.Add(1) == 1 {
					<-release
					return errors.New("socket closed")
				}
				return nil
			},
			15*time.Millisecond,
			20*time.Millisecond,
			3,
			nil,
		)

		checker.Start()

		// Even though the first ping ignores context cancellation and stays blocked,
		// 3 timed-out ticks mark the checker unhealthy without spawning extra pings.
		require.Eventually(t, func() bool {
			return !checker.Healthy()
		}, 2*time.Second, 10*time.Millisecond)
		assert.Equal(t, int32(1), calls.Load(), "must not accumulate abandoned in-flight pings")

		// Stop() must return promptly even while the hung ping is still blocked.
		stopDone := make(chan struct{})
		go func() {
			checker.Stop()
			close(stopDone)
		}()
		select {
		case <-stopDone:
		case <-time.After(time.Second):
			require.Fail(t, "Stop() blocked on hung ping")
		}

		// Releasing the hung ping allows a subsequent check to run and recover.
		close(release)
		require.Eventually(t, func() bool {
			checker.mu.Lock()
			inFlight := checker.inFlightCh != nil
			checker.mu.Unlock()
			return !inFlight
		}, time.Second, 5*time.Millisecond)

		checker.checkOnce(context.Background())
		assert.True(t, checker.Healthy())
		assert.Equal(t, int32(2), calls.Load())
	})
}

func decodeProbeBody(t *testing.T, rr *httptest.ResponseRecorder) probeResponse {
	t.Helper()
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
	var body probeResponse
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&body))
	return body
}

func TestProbeHandlersZeroStoreCallsAndTransitions(t *testing.T) {
	// An unconfigured mock store panics on any method invocation, proving probe
	// requests never execute store calls.
	mockStore := &mocks.Store{}
	var dbFail atomic.Bool

	checker := newDBReadinessChecker(
		func(_ context.Context) error {
			if dbFail.Load() {
				return errors.New("db unreachable")
			}
			return nil
		},
		time.Hour,
		time.Second,
		dbReadinessFailureThreshold,
		nil,
	)

	srv := &Server{
		RootRouter:  mux.NewRouter(),
		platform:    &platform.PlatformService{Store: mockStore},
		dbReadiness: checker,
	}
	srv.registerProbeRoutes()

	get := func(path string) (*httptest.ResponseRecorder, probeResponse) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rr := httptest.NewRecorder()
		srv.RootRouter.ServeHTTP(rr, req)
		return rr, decodeProbeBody(t, rr)
	}

	// Before Server.Start() completes: /livez=200, /startupz=503, /readyz=503.
	rr, body := get("/livez")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, model.StatusOk, body.Status)

	rr, body = get("/startupz")
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Equal(t, "starting", body.Reason)

	rr, body = get("/readyz")
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Equal(t, "starting", body.Reason)

	// After Server.Start() completes: all three return 200.
	srv.started.Store(true)

	rr, body = get("/livez")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, model.StatusOk, body.Status)

	rr, body = get("/startupz")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, model.StatusOk, body.Status)

	rr, body = get("/readyz")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, model.StatusOk, body.Status)

	// DB check fails 3 consecutive times: /readyz=503, /livez=200, /startupz=200.
	dbFail.Store(true)
	srv.RunDBReadinessCheckForTest(context.Background())
	srv.RunDBReadinessCheckForTest(context.Background())
	rr, _ = get("/readyz")
	assert.Equal(t, http.StatusOK, rr.Code, "must still be ready before 3rd consecutive failure")

	srv.RunDBReadinessCheckForTest(context.Background())
	rr, body = get("/readyz")
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Equal(t, "database", body.Reason)

	rr, _ = get("/livez")
	assert.Equal(t, http.StatusOK, rr.Code)
	rr, _ = get("/startupz")
	assert.Equal(t, http.StatusOK, rr.Code)

	// DB recovers: /readyz=200.
	dbFail.Store(false)
	srv.RunDBReadinessCheckForTest(context.Background())
	rr, body = get("/readyz")
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, model.StatusOk, body.Status)

	// Draining: /readyz=503, /livez=200, /startupz=200.
	srv.SetDraining(true)
	assert.True(t, srv.IsDraining())

	rr, body = get("/readyz")
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Equal(t, "draining", body.Reason)

	rr, _ = get("/livez")
	assert.Equal(t, http.StatusOK, rr.Code)
	rr, _ = get("/startupz")
	assert.Equal(t, http.StatusOK, rr.Code)

	srv.SetDraining(false)
	assert.False(t, srv.IsDraining())
	rr, _ = get("/readyz")
	assert.Equal(t, http.StatusOK, rr.Code)

	mockStore.AssertExpectations(t)
}

func TestProbeRoutesWithSubpath(t *testing.T) {
	srv := &Server{
		RootRouter: mux.NewRouter(),
	}
	srv.started.Store(true)
	srv.registerProbeRoutes()
	srv.Router = srv.RootRouter.PathPrefix("/mattermost").Subrouter()
	srv.RootRouter.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/mattermost"+r.URL.Path, http.StatusFound)
	})

	for _, p := range []string{"/livez", "/readyz", "/startupz"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rr := httptest.NewRecorder()
		srv.RootRouter.ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code, "probe %s should not redirect under subpath", p)
	}
}

func TestBypassRateLimitForProbes(t *testing.T) {
	settings := &model.RateLimitSettings{
		Enable:           new(true),
		PerSec:           new(1),
		MaxBurst:         new(0),
		MemoryStoreSize:  new(1000),
		VaryByRemoteAddr: new(true),
		VaryByUser:       new(false),
	}
	rl, err := NewRateLimiter(settings, nil)
	require.NoError(t, err)

	srv := &Server{
		RootRouter: mux.NewRouter(),
	}
	srv.started.Store(true)
	srv.registerProbeRoutes()
	srv.RootRouter.HandleFunc("/api/v4/other", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}).Methods(http.MethodGet)

	handler := bypassRateLimitForProbes(rl.RateLimitHandler(srv.RootRouter), srv.RootRouter)

	// Repeated probe requests from the same IP are never rate-limited.
	for range 5 {
		for _, p := range []string{"/livez", "/readyz", "/startupz"} {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			req.RemoteAddr = "10.0.0.1:12345"
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusOK, rr.Code, "probe %s should bypass rate limiter", p)
		}
	}

	// Non-probe requests are still rate-limited.
	req1 := httptest.NewRequest(http.MethodGet, "/api/v4/other", nil)
	req1.RemoteAddr = "10.0.0.1:12345"
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	assert.Equal(t, http.StatusOK, rr1.Code)

	req2 := httptest.NewRequest(http.MethodGet, "/api/v4/other", nil)
	req2.RemoteAddr = "10.0.0.1:12345"
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	assert.Equal(t, http.StatusTooManyRequests, rr2.Code)
}

func TestDisabledProbeRoutesReturn404OverSPACatchAll(t *testing.T) {
	srv := &Server{
		RootRouter: mux.NewRouter(),
	}
	srv.registerDisabledProbeRoutes()
	srv.Router = srv.RootRouter.PathPrefix("/").Subrouter()
	srv.Router.HandleFunc("/{anything:.*}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>spa</html>"))
	}).Methods(http.MethodGet, http.MethodHead)

	for _, p := range []string{"/livez", "/readyz", "/startupz"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			req := httptest.NewRequest(method, p, nil)
			rr := httptest.NewRecorder()
			srv.RootRouter.ServeHTTP(rr, req)
			assert.Equal(t, http.StatusNotFound, rr.Code, "%s %s must return 404, not fall through to SPA", method, p)
		}
	}

	// Non-probe paths still reach the SPA catch-all.
	spaReq := httptest.NewRequest(http.MethodGet, "/channels/town-square", nil)
	spaRR := httptest.NewRecorder()
	srv.RootRouter.ServeHTTP(spaRR, spaReq)
	assert.Equal(t, http.StatusOK, spaRR.Code)
}

func TestProbeMuxServesStartingBeforeStartCompletes(t *testing.T) {
	srv := &Server{}
	ts := httptest.NewServer(srv.newProbeMux())
	t.Cleanup(ts.Close)

	get := func(path string) (int, probeResponse) {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		require.NoError(t, err)
		defer resp.Body.Close()
		var body probeResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		return resp.StatusCode, body
	}

	// Before Server.Start finishes, /livez is 200 while /startupz and /readyz return 503 "starting".
	code, body := get("/livez")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, model.StatusOk, body.Status)

	for _, p := range []string{"/startupz", "/readyz"} {
		code, body = get(p)
		assert.Equal(t, http.StatusServiceUnavailable, code, "expected 503 for %s before Start completes", p)
		assert.Equal(t, model.StatusUnhealthy, body.Status)
		assert.Equal(t, "starting", body.Reason)
	}

	srv.started.Store(true)

	for _, p := range []string{"/startupz", "/readyz"} {
		code, body = get(p)
		assert.Equal(t, http.StatusOK, code, "expected 200 for %s after Start completes", p)
		assert.Equal(t, model.StatusOk, body.Status)
	}
}

func TestStartFailsOnProbeBindError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ln.Close()
	})

	srv := &Server{
		probeListenAddr: ln.Addr().String(),
	}

	err = srv.Start()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to start probe server")
	assert.Nil(t, srv.ProbeListenAddr)
	assert.False(t, srv.IsStarted())
}
