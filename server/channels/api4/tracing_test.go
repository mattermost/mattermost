// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const (
	clientTraceID = "0af7651916cd43dd8448eb211c80319c"
	clientSpanID  = "b7ad6b7169203331"
)

func setupTracing(t *testing.T, ratio float64, trust bool) (*TestHelper, *tracing.Recorder) {
	t.Helper()
	service, recorder, err := tracing.NewForTest(model.TracingSettings{
		SamplingRatio:             model.NewPointer(ratio),
		TrustIncomingTraceContext: model.NewPointer(trust),
	}, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Shutdown(context.Background()) })
	return SetupWithServerOptions(t, []app.Option{app.WithTracing(service)}).InitBasic(t), recorder
}

func apiRequest(t *testing.T, th *TestHelper, method, path, body string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, "http://"+th.Server.ListenAddr.String()+model.APIURLSuffix+path, strings.NewReader(body))
	require.NoError(t, err)
	if header != nil {
		req.Header = header
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// spanOf waits for the span with the response's trace ID, which ends after the response is sent.
func spanOf(t *testing.T, recorder *tracing.Recorder, resp *http.Response) tracing.RecordedSpan {
	t.Helper()
	traceID := resp.Header.Get(tracing.HeaderTraceID)
	require.NotEmpty(t, traceID)
	var found []tracing.RecordedSpan
	require.Eventually(t, func() bool {
		found = nil
		for _, span := range recorder.Spans() {
			if span.TraceID == traceID {
				found = append(found, span)
			}
		}
		return len(found) > 0
	}, 10*time.Second, 10*time.Millisecond)
	require.Len(t, found, 1)
	return found[0]
}

// waitForLog waits for a log line that contains both parts.
func waitForLog(t *testing.T, th *TestHelper, buffer *mlog.Buffer, message, part string) {
	t.Helper()
	require.Eventually(t, func() bool {
		_ = th.TestLogger.Flush()
		for line := range strings.Lines(buffer.String()) {
			if strings.Contains(line, message) && strings.Contains(line, part) {
				return true
			}
		}
		return false
	}, 10*time.Second, 10*time.Millisecond)
}

func TestRequestTracing(t *testing.T) {
	mainHelper.Parallel(t)
	th, recorder := setupTracing(t, 1, false)

	buffer := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))
	authorized := func() http.Header {
		return http.Header{
			model.HeaderAuth:      {model.HeaderBearer + " " + th.Client.AuthToken},
			"Traceparent":         {"00-" + clientTraceID + "-" + clientSpanID + "-01"},
			"X-Page-Load-Context": {"reconnect"},
			"User-Agent":          {"Mozilla/5.0 (X11; Linux x86_64; private-agent) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.6778.85 Safari/537.36"},
		}
	}

	t.Run("successful request", func(t *testing.T) {
		resp := apiRequest(t, th, http.MethodGet, "/users/"+th.BasicUser.Id+"?secret=marker", "", authorized())
		require.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		session, appErr := th.App.GetSession(th.Client.AuthToken)
		require.Nil(t, appErr)
		span := spanOf(t, recorder, resp)

		assert.Equal(t, tracing.RecordedSpan{
			Name:    "GET /api/v4/users/{user_id}",
			Site:    "http.api",
			Kind:    "server",
			TraceID: span.TraceID,
			SpanID:  span.SpanID,
			Attributes: map[string]any{
				"http.request.method":          "GET",
				"http.route":                   "/api/v4/users/{user_id}",
				"http.request.body.size":       int64(0),
				"http.response.status_code":    int64(http.StatusOK),
				"http.response.body.size":      int64(len(body)),
				"mattermost.handler":           "getUser",
				"mattermost.request.id":        resp.Header.Get(model.HeaderRequestId),
				"mattermost.origin_client":     "web",
				"mattermost.login_type":        "session",
				"user_id":                      th.BasicUser.Id,
				"session_id":                   session.Id,
				"user_agent.name":              "Chrome",
				"user_agent.version":           "131.0.6778",
				"user_agent.os.name":           "Linux",
				"mattermost.page_load_context": "reconnect",
			},
		}, span)
		assert.NotEqual(t, clientTraceID, span.TraceID)
	})

	t.Run("invalid session", func(t *testing.T) {
		resp := apiRequest(t, th, http.MethodGet, "/users/me", "", http.Header{model.HeaderAuth: {model.HeaderBearer + " invalid-token"}})
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		span := spanOf(t, recorder, resp)
		assert.EqualValues(t, http.StatusUnauthorized, span.Attributes["http.response.status_code"])
		assert.Equal(t, "api.context.session_expired.app_error", span.Attributes["mattermost.error.id"])
		assert.False(t, span.Error)
		assert.Equal(t, "none", span.Attributes["mattermost.login_type"])
		assert.NotContains(t, span.Attributes, "user_id")
		assert.NotContains(t, span.Attributes, "session_id")

		waitForLog(t, th, buffer, "Invalid session", span.TraceID)
	})

	t.Run("busy server", func(t *testing.T) {
		th.Server.Platform().Busy.Set(time.Minute)
		defer th.Server.Platform().Busy.Clear()
		resp := apiRequest(t, th, http.MethodPost, "/users/search", `{"term":"a"}`, authorized())
		require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		span := spanOf(t, recorder, resp)
		assert.EqualValues(t, http.StatusServiceUnavailable, span.Attributes["http.response.status_code"])
		assert.True(t, span.Error)
		assert.EqualValues(t, len(`{"term":"a"}`), span.Attributes["http.request.body.size"])
	})

	t.Run("IDs turned off", func(t *testing.T) {
		service := th.Server.Platform().Tracing()
		settings := model.TracingSettings{SamplingRatio: model.NewPointer(1.0)}
		settings.SetDefaults()
		defer service.UpdateSettings(settings)
		off := settings
		off.IncludeUserAndSessionIDs = model.NewPointer(false)
		service.UpdateSettings(off)

		resp := apiRequest(t, th, http.MethodGet, "/users/me", "", authorized())
		require.Equal(t, http.StatusOK, resp.StatusCode)
		span := spanOf(t, recorder, resp)
		assert.Equal(t, "session", span.Attributes["mattermost.login_type"])
		assert.NotContains(t, span.Attributes, "user_id")
		assert.NotContains(t, span.Attributes, "session_id")
	})

	t.Run("ping has no span", func(t *testing.T) {
		before := len(recorder.Spans())
		resp := apiRequest(t, th, http.MethodGet, "/system/ping", "", nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Empty(t, resp.Header.Get(tracing.HeaderTraceID))
		assert.NotEmpty(t, resp.Header.Get(model.HeaderRequestId))
		assert.Len(t, recorder.Spans(), before)
	})

	t.Run("WebSocket", func(t *testing.T) {
		conn, resp, err := websocket.DefaultDialer.Dial("ws://"+th.Server.ListenAddr.String()+model.APIURLSuffix+"/websocket", authorized())
		require.NoError(t, err)
		defer conn.Close()

		// The connection is still open, but its span has ended.
		span := spanOf(t, recorder, resp)
		assert.EqualValues(t, http.StatusSwitchingProtocols, span.Attributes["http.response.status_code"])
		assert.Equal(t, "GET /api/v4/{websocket}", span.Name)
		assert.Equal(t, th.BasicUser.Id, span.Attributes["user_id"])
		assert.NotContains(t, span.Attributes, "http.response.body.size")
		assert.False(t, span.Error)
	})
}

func TestRequestsWhileTracingIsOff(t *testing.T) {
	service, _, err := tracing.NewForTest(model.TracingSettings{TrustIncomingTraceContext: new(true)}, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	require.NoError(t, service.Stop()(context.Background()))
	th := SetupWithServerOptions(t, []app.Option{app.WithTracing(service)})
	buffer := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))

	header := http.Header{"Traceparent": {"00-" + clientTraceID + "-" + clientSpanID + "-01"}, model.HeaderAuth: {model.HeaderBearer + " invalid-token"}}
	resp := apiRequest(t, th, http.MethodGet, "/users/me", "", header)
	assert.Empty(t, resp.Header.Get(tracing.HeaderTraceID))
	waitForLog(t, th, buffer, "Invalid session", "GetSession")

	conn, resp, err := websocket.DefaultDialer.Dial("ws://"+th.Server.ListenAddr.String()+model.APIURLSuffix+"/websocket", header)
	require.NoError(t, err)
	defer conn.Close()
	assert.Empty(t, resp.Header.Get(tracing.HeaderTraceID))
	assert.NotContains(t, buffer.String(), clientTraceID)
}

func TestRateLimitedRequestTracing(t *testing.T) {
	mainHelper.Parallel(t)
	service, recorder, err := tracing.NewForTest(model.TracingSettings{SamplingRatio: model.NewPointer(1.0)}, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Shutdown(context.Background()) })
	th := SetupWithServerOptionsAndConfig(t, []app.Option{app.WithTracing(service)}, func(cfg *model.Config) {
		*cfg.RateLimitSettings.Enable = true
		*cfg.RateLimitSettings.PerSec = 1
		*cfg.RateLimitSettings.MaxBurst = 20
		*cfg.RateLimitSettings.VaryByUser = true
		*cfg.RateLimitSettings.VaryByRemoteAddr = false
	})
	th.LoginBasic(t)

	// The outer limit counts each token by itself, and the user's limit counts both.
	other := th.CreateClient()
	_, _, err = other.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
	require.NoError(t, err)
	tokens := []string{th.Client.AuthToken, other.AuthToken}

	for i := range 60 {
		resp := apiRequest(t, th, http.MethodGet, "/users/me", "", http.Header{model.HeaderAuth: {model.HeaderBearer + " " + tokens[i%2]}})
		if resp.StatusCode == http.StatusTooManyRequests {
			span := spanOf(t, recorder, resp)
			assert.EqualValues(t, http.StatusTooManyRequests, span.Attributes["http.response.status_code"])
			assert.Equal(t, th.BasicUser.Id, span.Attributes["user_id"])
			return
		}
	}
	require.Fail(t, "the rate limit was never reached")
}

func TestRequestTracingSampling(t *testing.T) {
	mainHelper.Parallel(t)

	for name, tc := range map[string]struct {
		ratio   float64
		trust   bool
		flags   string
		sampled bool
	}{
		"untrusted header at ratio 0":        {ratio: 0, flags: "01"},
		"trusted header":                     {ratio: 0, trust: true, flags: "01", sampled: true},
		"trusted header that is not sampled": {ratio: 1, trust: true, flags: "00"},
	} {
		t.Run(name, func(t *testing.T) {
			th, recorder := setupTracing(t, tc.ratio, tc.trust)
			before := len(recorder.Spans())
			resp := apiRequest(t, th, http.MethodGet, "/config/client", "", http.Header{
				"Traceparent": {"00-" + clientTraceID + "-" + clientSpanID + "-" + tc.flags},
			})
			if !tc.sampled {
				assert.Empty(t, resp.Header.Get(tracing.HeaderTraceID))
				assert.Len(t, recorder.Spans(), before)
				return
			}
			span := spanOf(t, recorder, resp)
			assert.Equal(t, clientTraceID, span.TraceID)
			assert.Equal(t, clientSpanID, span.ParentID)
		})
	}
}
