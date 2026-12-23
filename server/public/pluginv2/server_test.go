// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestServer_Probes_Metrics_OnConfigBeforeActivate_ServeHTTP_AndDrain(t *testing.T) {
	var orderMu sync.Mutex
	var lifecycleOrder []string

	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Plugin-Handled", "true")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "uid="+r.Header.Get("Mattermost-User-Id")+"|q="+r.URL.Query().Get("k")+"|sid="+r.Header.Get("X-Session-Id"))
	})

	customMetrics := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = io.WriteString(w, "boards_cards_created_total 42\n")
	})

	srv := NewServer(
		func(ctx context.Context, method string, payload []byte) ([]byte, error) {
			if method == "HoldInFlight" {
				close(inFlightStarted)
				<-releaseInFlight
				return []byte("drained-ok"), nil
			}
			if method == "MessageWillBeUpdated" {
				var req MessageHookRequest
				require.NoError(t, json.Unmarshal(payload, &req))
				require.Equal(t, "custom_board_card", req.Type)
				require.Equal(t, "root-1", req.RootID)
				require.Equal(t, []string{"f1"}, req.FileIDs)
				require.NotNil(t, req.OldPost)
				require.Equal(t, "old-msg", req.OldPost.Message)
				return json.Marshal(&MessageHookResponse{ModifiedMessage: "new-msg"})
			}
			return payload, nil
		},
		WithHTTPHandler(mux),
		WithMetricsHandler(customMetrics),
		WithOnConfigurationChange(func(_ context.Context) error {
			orderMu.Lock()
			lifecycleOrder = append(lifecycleOrder, "OnConfigurationChange")
			orderMu.Unlock()
			return nil
		}),
		WithOnActivate(func(_ context.Context) error {
			orderMu.Lock()
			lifecycleOrder = append(lifecycleOrder, "OnActivate")
			orderMu.Unlock()
			return nil
		}),
	)

	udsPath := SocketPathForPlugin(t.TempDir(), "sdk-full")
	require.NoError(t, srv.ServeUDS(udsPath))
	probeAddr, err := srv.StartProbeServer("127.0.0.1:0")
	require.NoError(t, err)
	probeBase := "http://" + probeAddr

	// 1. Before Activate: /livez=200, /healthz=200, /readyz=503.
	for _, p := range []string{"/livez", "/healthz"} {
		resp, gErr := http.Get(probeBase + p)
		require.NoError(t, gErr)
		resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	resp, err := http.Get(probeBase + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	// 2. Activate invokes OnConfigurationChange BEFORE OnActivate and flips /readyz -> 200.
	require.NoError(t, srv.Activate(context.Background()))
	require.Equal(t, []string{"OnConfigurationChange", "OnActivate"}, lifecycleOrder)

	resp, err = http.Get(probeBase + "/readyz")
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// 3. /metrics delegates to custom MetricsHandler.
	resp, err = http.Get(probeBase + "/metrics")
	require.NoError(t, err)
	mBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, string(mBody), "boards_cards_created_total 42")

	// 4. ServeHTTP is proxied over the UDS gRPC listener.
	cli := NewUDSClient(udsPath)
	defer func() { _ = cli.Close() }()
	envResp, err := cli.ProxyHTTP(context.Background(), &HTTPProxyRequest{
		Method:    http.MethodGet,
		Path:      "/api/v1/settings",
		RawQuery:  "k=v",
		UserID:    "u-9",
		SessionID: "s-7",
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, envResp.StatusCode)
	require.Equal(t, "uid=u-9|q=v|sid=s-7", string(envResp.Body))
	require.Equal(t, "true", envResp.Headers["X-Plugin-Handled"][0])

	// 5. Full MessageHook fields round-trip (type, root_id, file_ids, old_post).
	msgPayload, err := json.Marshal(&MessageHookRequest{
		PostID:  "p1",
		Message: "updated",
		Type:    "custom_board_card",
		RootID:  "root-1",
		FileIDs: []string{"f1"},
		OldPost: &PostSnapshot{ID: "p1", Message: "old-msg"},
	})
	require.NoError(t, err)
	hookOut, err := cli.Call(context.Background(), "MessageWillBeUpdated", msgPayload)
	require.NoError(t, err)
	var hookResp MessageHookResponse
	require.NoError(t, json.Unmarshal(hookOut, &hookResp))
	require.Equal(t, "new-msg", hookResp.ModifiedMessage)

	// 6. Drain waits for the in-flight call to complete cleanly.
	inFlightErrCh := make(chan error, 1)
	go func() {
		out, callErr := cli.Call(context.Background(), "HoldInFlight", nil)
		if callErr != nil {
			inFlightErrCh <- callErr
			return
		}
		if string(out) != "drained-ok" {
			inFlightErrCh <- io.ErrUnexpectedEOF
			return
		}
		inFlightErrCh <- nil
	}()
	<-inFlightStarted

	drainDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		drainDone <- srv.Drain(ctx)
	}()

	// Wait briefly for Drain to flip ready=false, then release in-flight call.
	time.Sleep(15 * time.Millisecond)
	close(releaseInFlight)

	require.NoError(t, <-inFlightErrCh)
	require.NoError(t, <-drainDone)
}

func TestMetricsEndpointServesTheSDKSeries(t *testing.T) {
	const custom = "my_plugin_metric 1"
	for name, opts := range map[string][]ServerOption{
		"without a metrics handler": nil,
		"with a metrics handler": {WithMetricsHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Accept-Encoding") != "" || r.Header.Get("Accept") != "" {
				http.Error(w, "only plain text can be extended", http.StatusNotAcceptable)
				return
			}
			_, _ = w.Write([]byte(custom))
		}))},
	} {
		t.Run(name, func(t *testing.T) {
			srv := NewServer(nil, append(opts, WithServerPluginID("com.example.metrics"))...)
			srv.OnMessageWillBePosted(func(context.Context, *MessageHookRequest) (*MessageHookResponse, error) {
				panic("boom")
			})
			sock := filepath.Join(t.TempDir(), "p.sock")
			require.NoError(t, srv.ServeUDS(sock))
			defer func() { _ = srv.Close() }()
			probe, err := srv.StartProbeServer("127.0.0.1:0")
			require.NoError(t, err)

			cli := NewUDSClient(sock)
			defer func() { _ = cli.Close() }()
			_, err = cli.MessageWillBePosted(context.Background(), &MessageHookRequest{})
			require.Error(t, err)

			req, err := http.NewRequest(http.MethodGet, "http://"+probe+"/metrics", nil)
			require.NoError(t, err)
			req.Header.Set("Accept", "application/openmetrics-text")
			resp, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, series := range []string{
				"mattermost_pluginv2_sdk_hook_requests_total{plugin_id=\"com.example.metrics\"",
				"mattermost_pluginv2_sdk_hook_duration_seconds_sum{plugin_id=\"com.example.metrics\"",
				"mattermost_pluginv2_sdk_panics_total{plugin_id=\"com.example.metrics\"",
				"mm_plugin_sdk_calls_total 1",
			} {
				require.Contains(t, string(body), "\n"+series)
			}
			require.Equal(t, opts != nil, strings.HasPrefix(string(body), custom+"\n"))
		})
	}
}
