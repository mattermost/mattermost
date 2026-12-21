// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/platform/services/pluginv2/sdk"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func isRaceDetectorEnabled() bool {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	for _, s := range info.Settings {
		if s.Key == "-race" && s.Value == "true" {
			return true
		}
	}
	return false
}

func readProcVmRSSBytes() int64 {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.ParseInt(fields[1], 10, 64)
				if err == nil {
					return kb * 1024
				}
			}
		}
	}
	return -1
}

func startMode3EchoServer(t *testing.T, name string) (*sdk.Server, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "pong:"+name)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Echo-User", r.Header.Get("Mattermost-User-Id"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
	srv := sdk.NewServer(nil)
	srv.SetHTTPHandler(mux)
	sock := sdk.SocketPathForPlugin(t.TempDir(), "leak-"+name)
	require.NoError(t, srv.ServeUDS(sock))
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	return srv, sock
}

func startMode4EchoServer(t *testing.T, name string, srvReloader sdk.ServerTLSProvider) (*sdk.Server, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "pong:"+name)
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Echo-User", r.Header.Get("Mattermost-User-Id"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
	srv := sdk.NewServer(nil)
	srv.SetHTTPHandler(mux)
	addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader)
	require.NoError(t, err)
	require.NoError(t, srv.Activate(context.Background()))
	t.Cleanup(func() { _ = srv.Drain(context.Background()) })
	return srv, addr
}

// TestPluginRuntime_ServeHTTP_BoundedMemoryAndGoroutines is a regression test
// proving that repeated Mode 3 (local UDS) and Mode 4 (remote mTLS) ServeHTTP
// requests through the production ServePluginRequest -> HooksForPlugin ->
// ServeHTTP path (GET, authenticated POST with body, and concurrent load) do
// not leak heap memory, RSS, or goroutines.
func TestPluginRuntime_ServeHTTP_BoundedMemoryAndGoroutines(t *testing.T) {
	th := Setup(t)
	th.InitBasic(t)

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
		Roles:  th.BasicUser.Roles,
	})
	require.Nil(t, appErr)

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()),
		t.TempDir(),
		t.TempDir(),
		th.App.Log(),
		nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	// Start Mode 3 local UDS plugin server.
	mode3ID := "com.example.leak.mode3"
	_, mode3Sock := startMode3EchoServer(t, "mode3")
	require.NoError(t, rt.V2().AttachExternalUDSPlugin(&model.Manifest{
		Id:              mode3ID,
		Name:            "Mode 3 Leak Test",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
	}, mode3Sock))

	// Start Mode 4 remote mTLS plugin server.
	mode4ID := "com.example.leak.mode4"
	namespace := "mattermost"
	srvReloader, cliReloader, _ := setupMode4MTLSFixtures(t, mode4ID, namespace)
	_, mode4Addr := startMode4EchoServer(t, "mode4", srvReloader)

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID:        mode4ID,
		Placement:       registry.PlacementRemote,
		Runtime:         registry.RuntimeNative,
		ProtocolVersion: 2,
		Namespace:       namespace,
		ServiceName:     "mm-plugin-leak-m4",
		Endpoints:       []string{mode4Addr},
		ConsentApproved: true,
	}))
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2CertReloader = cliReloader
	th.Server.pluginV2Mu.Unlock()

	_, _, err = rt.V2().Activate(mode4ID)
	require.NoError(t, err)

	// Verify HooksForPlugin returns the cached Hooks facade for Mode 3 and Mode 4.
	h3a, err := rt.HooksForPlugin(mode3ID)
	require.NoError(t, err)
	h3b, err := rt.HooksForPlugin(mode3ID)
	require.NoError(t, err)
	require.Same(t, h3a, h3b)

	h4a, err := rt.HooksForPlugin(mode4ID)
	require.NoError(t, err)
	h4b, err := rt.HooksForPlugin(mode4ID)
	require.NoError(t, err)
	require.Same(t, h4a, h4b)

	runBurst := func(t *testing.T, label string, n, concurrency int, invoke func() error) {
		t.Helper()

		// Warm up caches, connections, and gRPC pools.
		for i := 0; i < 50; i++ {
			require.NoError(t, invoke())
		}

		runtime.GC()
		debug.FreeOSMemory()
		var before runtime.MemStats
		runtime.ReadMemStats(&before)
		goroutinesBefore := runtime.NumGoroutine()
		rssBefore := readProcVmRSSBytes()

		if concurrency <= 1 {
			for i := 0; i < n; i++ {
				require.NoError(t, invoke())
			}
		} else {
			perWorker := n / concurrency
			var firstErr atomic.Pointer[error]
			var wg sync.WaitGroup
			for w := 0; w < concurrency; w++ {
				wg.Go(func() {
					for i := 0; i < perWorker; i++ {
						if err := invoke(); err != nil {
							errCopy := err
							firstErr.CompareAndSwap(nil, &errCopy)
							return
						}
					}
				})
			}
			wg.Wait()
			if errPtr := firstErr.Load(); errPtr != nil {
				require.NoError(t, *errPtr)
			}
		}

		runtime.GC()
		debug.FreeOSMemory()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		goroutinesAfter := runtime.NumGoroutine()
		rssAfter := readProcVmRSSBytes()

		heapDelta := int64(after.HeapAlloc) - int64(before.HeapAlloc)
		inuseDelta := int64(after.HeapInuse) - int64(before.HeapInuse)
		rssDelta := rssAfter - rssBefore
		goroutineDelta := goroutinesAfter - goroutinesBefore

		t.Logf("%s (%d reqs, c=%d): HeapAlloc delta=%d B (%.1f B/req), HeapInuse delta=%d B (%.1f B/req), VmRSS delta=%d B (%.1f B/req), Goroutines %d -> %d (delta=%d)",
			label, n, concurrency,
			heapDelta, float64(heapDelta)/float64(n),
			inuseDelta, float64(inuseDelta)/float64(n),
			rssDelta, float64(rssDelta)/float64(n),
			goroutinesBefore, goroutinesAfter, goroutineDelta,
		)

		// Before the fix, 1000 requests leaked 1000 logr goroutines, ~280 MB HeapAlloc,
		// and ~11-18 MB VmRSS. Post-fix growth must remain tightly bounded.
		require.LessOrEqual(t, goroutineDelta, 16, "%s leaked goroutines", label)
		require.Less(t, heapDelta, int64(4<<20), "%s leaked HeapAlloc", label)
		require.Less(t, inuseDelta, int64(8<<20), "%s leaked HeapInuse", label)
		// Under -race, ThreadSanitizer maps non-Go C shadow memory into VmRSS;
		// assert VmRSS in standard (non-race) builds.
		if !isRaceDetectorEnabled() && rssBefore > 0 && rssAfter > 0 {
			require.Less(t, rssDelta, int64(16<<20), "%s leaked VmRSS", label)
		}
	}

	t.Run("Mode3_ServePluginRequest_GET", func(t *testing.T) {
		runBurst(t, "Mode3_ServePluginRequest_GET", 2000, 4, func() error {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/plugins/"+mode3ID+"/ping", nil)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": mode3ID})
			th.App.ch.ServePluginRequest(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != "pong:mode3" {
				return fmt.Errorf("unexpected response: status=%d body=%q", rec.Code, rec.Body.String())
			}
			return nil
		})
	})

	t.Run("Mode4_ServePluginRequest_GET", func(t *testing.T) {
		runBurst(t, "Mode4_ServePluginRequest_GET", 2000, 4, func() error {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/plugins/"+mode4ID+"/ping", nil)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": mode4ID})
			th.App.ch.ServePluginRequest(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != "pong:mode4" {
				return fmt.Errorf("unexpected response: status=%d body=%q", rec.Code, rec.Body.String())
			}
			return nil
		})
	})

	payload := []byte(`{"hello":"plugin-v2-servehttp"}`)
	t.Run("Mode3_ServePluginRequest_AuthPOST", func(t *testing.T) {
		runBurst(t, "Mode3_ServePluginRequest_AuthPOST", 1000, 4, func() error {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/plugins/"+mode3ID+"/echo", bytes.NewReader(payload))
			req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": mode3ID})
			th.App.ch.ServePluginRequest(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("X-Echo-User") != th.BasicUser.Id || rec.Body.String() != string(payload) {
				return fmt.Errorf("unexpected response: status=%d user=%q body=%q", rec.Code, rec.Header().Get("X-Echo-User"), rec.Body.String())
			}
			return nil
		})
	})

	t.Run("Mode4_ServePluginRequest_AuthPOST", func(t *testing.T) {
		runBurst(t, "Mode4_ServePluginRequest_AuthPOST", 1000, 4, func() error {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/plugins/"+mode4ID+"/echo", bytes.NewReader(payload))
			req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
			req = mux.SetURLVars(req, map[string]string{"plugin_id": mode4ID})
			th.App.ch.ServePluginRequest(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("X-Echo-User") != th.BasicUser.Id || rec.Body.String() != string(payload) {
				return fmt.Errorf("unexpected response: status=%d user=%q body=%q", rec.Code, rec.Header().Get("X-Echo-User"), rec.Body.String())
			}
			return nil
		})
	})
}
