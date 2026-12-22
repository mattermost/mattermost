// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const (
	clientTraceID     = "0af7651916cd43dd8448eb211c80319c"
	clientTraceparent = "00-" + clientTraceID + "-b7ad6b7169203331-01"
)

// newTracingRecorder returns an option that turns tracing on for every request.
func newTracingRecorder(t *testing.T, updates ...func(*model.TracingSettings)) (Option, *tracing.Recorder) {
	t.Helper()
	settings := model.TracingSettings{SamplingRatio: model.NewPointer(1.0)}
	for _, update := range updates {
		update(&settings)
	}
	service, recorder, err := tracing.NewForTest(settings, mlog.CreateConsoleTestLogger(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = service.Shutdown(context.Background()) })
	return WithTracing(service), recorder
}

func trustIncoming(settings *model.TracingSettings) {
	settings.TrustIncomingTraceContext = model.NewPointer(true)
}

const echoPluginCode = `
package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/mattermost/mattermost/server/public/plugin"
)

type MyPlugin struct {
	plugin.MattermostPlugin
	release chan struct{}
}

func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/echo":
		_, hasDeadline := r.Context().Deadline()
		json.NewEncoder(w).Encode(map[string]any{
			"request": r.Header, "context": c, "response": w.Header(), "deadline": hasDeadline,
		})
	case "/no-content":
		w.WriteHeader(http.StatusNoContent)
	case "/silent":
	case "/own-request-id":
		w.Header().Set("X-Request-ID", "plugin-value")
		w.WriteHeader(http.StatusTeapot)
	case "/fail":
		w.WriteHeader(http.StatusBadGateway)
	case "/stream":
		io.WriteString(w, "first")
		w.(http.Flusher).Flush()
		<-p.release
		io.WriteString(w, "second")
	case "/action":
		w.Write([]byte("{}"))
	case "/release":
		p.release <- struct{}{}
	case "/call":
		req, _ := http.NewRequest("GET", "/"+r.URL.Query().Get("target")+"/echo", nil)
		req.Header.Set("traceparent", r.Header.Get("traceparent"))
		resp := p.API.PluginHTTP(req)
		json.NewEncoder(w).Encode(map[string]any{"status": resp.StatusCode, "response": resp.Header})
	}
}

func main() {
	plugin.ClientMain(&MyPlugin{release: make(chan struct{})})
}
`

func startEchoPlugin(t *testing.T, th *TestHelper) string {
	t.Helper()
	tearDown, ids, errs := SetAppEnvironmentWithPlugins(t, []string{echoPluginCode}, th.App, th.NewPluginAPI)
	t.Cleanup(tearDown)
	require.Len(t, ids, 1)
	require.NoError(t, errs[0])
	return ids[0]
}

func getPlugin(t *testing.T, th *TestHelper, path string, header http.Header) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+th.Server.ListenAddr.String()+"/plugins/"+path, nil)
	require.NoError(t, err)
	maps.Copy(req.Header, header)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestPluginRequestTracing(t *testing.T) {
	mainHelper.Parallel(t)
	option, recorder := newTracingRecorder(t)
	th := Setup(t, option).InitBasic(t)
	pluginID := startEchoPlugin(t, th)

	// nextSpan waits for the span, which ends just after the client has the response.
	seen := 0
	nextSpan := func(t *testing.T) tracing.RecordedSpan {
		t.Helper()
		require.Eventually(t, func() bool { return len(recorder.Spans()) > seen }, 10*time.Second, 10*time.Millisecond)
		spans := recorder.Spans()
		require.Len(t, spans, seen+1)
		seen++
		return spans[seen-1]
	}

	for name, tc := range map[string]struct {
		path      string
		status    int
		requestID string
		failed    bool
	}{
		"reads headers and writes": {path: "/echo", status: http.StatusOK},
		"only writes a status":     {path: "/no-content", status: http.StatusNoContent},
		"writes nothing":           {path: "/silent", status: http.StatusOK},
		"sets its own request ID":  {path: "/own-request-id", status: http.StatusTeapot, requestID: "plugin-value"},
		"returns a server error":   {path: "/fail", status: http.StatusBadGateway, failed: true},
	} {
		t.Run(name, func(t *testing.T) {
			resp := getPlugin(t, th, pluginID+tc.path, http.Header{"Traceparent": {clientTraceparent}})
			span := nextSpan(t)

			assert.Equal(t, tc.status, resp.StatusCode)
			assert.Equal(t, span.TraceID, resp.Header.Get(tracing.HeaderTraceID))
			assert.NotEqual(t, clientTraceID, span.TraceID)
			assert.Empty(t, span.ParentID)
			if tc.requestID == "" {
				tc.requestID = span.Attributes["mattermost.request.id"].(string)
			}
			assert.Equal(t, tc.requestID, resp.Header.Get(model.HeaderRequestId))
			assert.Equal(t, "GET /plugins/{plugin_id}", span.Name)
			assert.Equal(t, pluginID, span.Attributes["mattermost.plugin.id"])
			assert.EqualValues(t, tc.status, span.Attributes["http.response.status_code"])
			assert.Equal(t, tc.failed, span.Error)
			assert.Equal(t, "none", span.Attributes["mattermost.login_type"])
			assert.NotContains(t, span.Attributes, "user_id")
		})
	}

	t.Run("session", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, appErr)
		resp := getPlugin(t, th, pluginID+"/echo", http.Header{model.HeaderAuth: {model.HeaderBearer + " " + session.Token}})
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		span := nextSpan(t)
		assert.Equal(t, "session", span.Attributes["mattermost.login_type"])
		assert.Equal(t, th.BasicUser.Id, span.Attributes["user_id"])
		assert.Equal(t, session.Id, span.Attributes["session_id"])
		assert.EqualValues(t, len(body), span.Attributes["http.response.body.size"])
	})

	t.Run("a request that fails the CSRF check has no session", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{"csrf": model.NewId()}})
		require.Nil(t, appErr)
		req, err := http.NewRequest(http.MethodPost, "http://"+th.Server.ListenAddr.String()+"/plugins/"+pluginID+"/no-content", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: session.Token})
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		span := nextSpan(t)
		assert.Equal(t, "none", span.Attributes["mattermost.login_type"])
		assert.NotContains(t, span.Attributes, "user_id")
	})

	t.Run("a flushed chunk arrives before the plugin returns", func(t *testing.T) {
		resp := getPlugin(t, th, pluginID+"/stream", nil)
		chunk := make([]byte, len("first"))
		_, err := io.ReadFull(resp.Body, chunk)
		require.NoError(t, err)
		assert.Equal(t, "first", string(chunk))
		assert.NotEmpty(t, resp.Header.Get(tracing.HeaderTraceID))
		assert.Len(t, recorder.Spans(), seen)

		getPlugin(t, th, pluginID+"/release", nil)
		rest, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "second", string(rest))
		require.Eventually(t, func() bool { return len(recorder.Spans()) == seen+2 }, 10*time.Second, 10*time.Millisecond)
		for _, span := range recorder.Spans()[seen:] {
			assert.EqualValues(t, http.StatusOK, span.Attributes["http.response.status_code"])
		}
		seen += 2
	})

	t.Run("unknown plugin", func(t *testing.T) {
		resp := getPlugin(t, th, "does-not-exist/x", nil)
		span := nextSpan(t)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Equal(t, span.TraceID, resp.Header.Get(tracing.HeaderTraceID))
		assert.EqualValues(t, http.StatusNotFound, span.Attributes["http.response.status_code"])
		assert.NotContains(t, span.Attributes, "mattermost.plugin.id")
		for _, value := range span.Attributes {
			assert.NotContains(t, fmt.Sprint(value), "does-not-exist")
		}
	})

	t.Run("static file", func(t *testing.T) {
		getPlugin(t, th, pluginID+"/public/file.txt", nil)
		assert.Len(t, recorder.Spans(), seen)
	})

	t.Run("request from another plugin", func(t *testing.T) {
		resp := getPlugin(t, th, pluginID+"/call?target="+pluginID, http.Header{"Traceparent": {clientTraceparent}})
		var result struct {
			Status   int
			Response http.Header
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
		assert.Equal(t, http.StatusOK, result.Status)
		assert.Empty(t, result.Response.Get(tracing.HeaderTraceID))
		assert.Empty(t, result.Response.Get(model.HeaderRequestId))

		require.Eventually(t, func() bool { return len(recorder.Spans()) == seen+2 }, 10*time.Second, 10*time.Millisecond)
		spans := recorder.Spans()[seen:]
		seen += 2
		assert.NotEqual(t, spans[0].TraceID, spans[1].TraceID)
		var internal tracing.RecordedSpan
		for _, span := range spans {
			assert.Empty(t, span.ParentID)
			assert.NotEqual(t, clientTraceID, span.TraceID)
			if span.Site == "http.plugin_internal" {
				internal = span
			}
		}
		assert.Equal(t, pluginID, internal.Attributes["mattermost.plugin.id"])
		assert.Equal(t, pluginID, internal.Attributes["mattermost.plugin.source_id"])
	})

	t.Run("message action", func(t *testing.T) {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Props: model.StringInterface{model.PostPropsAttachments: []*model.MessageAttachment{{
				Actions: []*model.PostAction{{Name: "action", Integration: &model.PostActionIntegration{URL: "/plugins/" + pluginID + "/action"}}},
			}}},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)

		ctx, parent := th.Server.Platform().Tracing().StartSpan(context.Background(), tracing.SiteAPI, "action")
		parentID := parent.SpanID()
		_, _, appErr = th.App.DoPostActionWithCookie(th.Context.WithContext(ctx), post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		parent.End()
		require.Nil(t, appErr)

		spans := recorder.Spans()
		require.Len(t, spans, seen+2)
		assert.Equal(t, parentID, spans[seen].ParentID)
		assert.Equal(t, "http.plugin", spans[seen].Site)
		seen += 2
	})

	t.Run("response to an internal request gets no headers", func(t *testing.T) {
		resp, appErr := th.App.doPluginRequest(th.Context, http.MethodGet, "/plugins/"+pluginID+"/echo", nil, nil)
		require.Nil(t, appErr)
		assert.Empty(t, resp.Header.Get(tracing.HeaderTraceID))
		assert.Empty(t, resp.Header.Get(model.HeaderRequestId))
		nextSpan(t)
	})

	t.Run("plugins turned off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = false })
		resp := getPlugin(t, th, pluginID+"/echo", nil)
		span := nextSpan(t)
		assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)
		assert.Equal(t, span.TraceID, resp.Header.Get(tracing.HeaderTraceID))
		assert.EqualValues(t, http.StatusNotImplemented, span.Attributes["http.response.status_code"])
	})
}

func TestPluginRequestUnchangedByTracing(t *testing.T) {
	mainHelper.Parallel(t)

	echo := func(t *testing.T, options ...Option) map[string]any {
		th := Setup(t, options...)
		pluginID := startEchoPlugin(t, th)
		resp := getPlugin(t, th, pluginID+"/echo", http.Header{
			"Traceparent": {clientTraceparent},
			"Tracestate":  {"vendor=value"},
			"X-Custom":    {"custom"},
		})
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var received map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&received))
		assert.NotEmpty(t, received["context"].(map[string]any)["RequestId"])
		delete(received["context"].(map[string]any), "RequestId")
		return received
	}

	expected := echo(t)
	assert.Equal(t, []any{clientTraceparent}, expected["request"].(map[string]any)["Traceparent"])
	assert.Empty(t, expected["response"])

	for name, updates := range map[string][]func(*model.TracingSettings){
		"trust off": nil,
		"trust on":  {trustIncoming},
	} {
		t.Run(name, func(t *testing.T) {
			option, recorder := newTracingRecorder(t, updates...)
			assert.Equal(t, expected, echo(t, option))
			assert.Len(t, recorder.Spans(), 1)
		})
	}
}

func TestPluginRequestTrustedTraceContext(t *testing.T) {
	mainHelper.Parallel(t)
	option, recorder := newTracingRecorder(t, trustIncoming)
	th := Setup(t, option)

	r := httptest.NewRequest(http.MethodGet, "/plugins/missing/x", nil)
	r = mux.SetURLVars(r, map[string]string{"plugin_id": "missing"})
	r.Header.Set("Traceparent", clientTraceparent)
	th.App.ch.ServePluginRequest(httptest.NewRecorder(), r)
	th.App.ServeInternalPluginRequest("", httptest.NewRecorder(), r, "source", "missing")

	spans := recorder.Spans()
	require.Len(t, spans, 2)
	assert.Equal(t, clientTraceID, spans[0].TraceID)
	assert.NotEqual(t, clientTraceID, spans[1].TraceID)
	assert.NotContains(t, spans[1].Attributes, "mattermost.plugin.id")
}

type hijacker struct {
	http.ResponseWriter
	err error
}

func (h *hijacker) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, h.err
}

func TestPluginResponseWriter(t *testing.T) {
	mainHelper.Parallel(t)
	headers := map[string]string{model.HeaderRequestId: "id"}

	t.Run("informational responses don't count", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		w := newPluginResponseWriter(recorder, nil, headers)
		w.WriteHeader(http.StatusEarlyHints)
		assert.Zero(t, w.status)
		w.WriteHeader(http.StatusAccepted)
		assert.Equal(t, http.StatusAccepted, w.status)
	})

	t.Run("a flush sends status 200", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		w := newPluginResponseWriter(recorder, nil, headers)
		w.Flush()
		assert.Equal(t, http.StatusOK, w.status)
		assert.Equal(t, "id", recorder.Result().Header.Get(model.HeaderRequestId))
	})

	t.Run("a flush does nothing if it isn't supported", func(t *testing.T) {
		w := newPluginResponseWriter(&LocalResponseWriter{}, nil, nil)
		w.Flush()
		assert.Zero(t, w.status)
		_, _, err := w.Hijack()
		assert.ErrorIs(t, err, plugin.ErrCannotHijack)
	})

	t.Run("only a successful hijack ends the span", func(t *testing.T) {
		service, recorder, err := tracing.NewForTest(model.TracingSettings{SamplingRatio: model.NewPointer(1.0)}, mlog.CreateConsoleTestLogger(t))
		require.NoError(t, err)
		t.Cleanup(func() { _ = service.Shutdown(context.Background()) })
		_, span := service.StartSpan(context.Background(), tracing.SitePluginHTTP, "test")

		underlying := &hijacker{ResponseWriter: httptest.NewRecorder(), err: errors.New("failed")}
		w := newPluginResponseWriter(underlying, span, nil)
		_, _, err = w.Hijack()
		require.Error(t, err)
		assert.Empty(t, recorder.Spans())

		underlying.err = nil
		_, _, err = w.Hijack()
		require.NoError(t, err)
		require.Len(t, recorder.Spans(), 1)

		w.finish(context.Background(), true)
		require.Len(t, recorder.Spans(), 1)
		assert.NotContains(t, recorder.Spans()[0].Attributes, "http.response.status_code")
	})

	for name, tc := range map[string]struct {
		returned bool
		canceled bool
	}{
		"a panic is a failure without a status":                     {},
		"a client that left without an answer is a failure as well": {returned: true, canceled: true},
	} {
		t.Run(name, func(t *testing.T) {
			service, recorder, err := tracing.NewForTest(model.TracingSettings{SamplingRatio: model.NewPointer(1.0)}, mlog.CreateConsoleTestLogger(t))
			require.NoError(t, err)
			t.Cleanup(func() { _ = service.Shutdown(context.Background()) })
			_, span := service.StartSpan(context.Background(), tracing.SitePluginHTTP, "test")

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			newPluginResponseWriter(httptest.NewRecorder(), span, nil).finish(ctx, tc.returned)

			require.Len(t, recorder.Spans(), 1)
			assert.True(t, recorder.Spans()[0].Error)
			assert.NotContains(t, recorder.Spans()[0].Attributes, "http.response.status_code")
		})
	}
}

const postHooksPluginCode = `
package main

import (
	"os"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type MyPlugin struct {
	plugin.MattermostPlugin
}

func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
	switch {
	case strings.Contains(post.Message, "reject"):
		return nil, "private-reason"
	case strings.Contains(post.Message, "crash"):
		os.Exit(1)
	case strings.Contains(post.Message, "nested"):
		p.API.CreatePost(&model.Post{UserId: post.UserId, ChannelId: post.ChannelId, Message: "from the plugin"})
	}
	return nil, ""
}

func (p *MyPlugin) MessagesWillBeConsumed(posts []*model.Post) []*model.Post {
	return nil
}

func main() {
	plugin.ClientMain(&MyPlugin{})
}
`

func TestPluginHookTracing(t *testing.T) {
	mainHelper.Parallel(t)
	option, recorder := newTracingRecorder(t)
	th := Setup(t, option).InitBasic(t)
	service := th.Server.Platform().Tracing()

	tearDown, ids, errs := SetAppEnvironmentWithPlugins(t, []string{postHooksPluginCode, postHooksPluginCode}, th.App, th.NewPluginAPI)
	t.Cleanup(tearDown)
	require.NoError(t, errors.Join(errs...))

	// createPost returns the hook spans that a post causes.
	createPost := func(t *testing.T, message string, ctx context.Context) ([]tracing.RecordedSpan, *model.AppError) {
		t.Helper()
		seen := len(recorder.Spans())
		_, _, appErr := th.App.CreatePost(th.Context.WithContext(ctx), &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: message}, th.BasicChannel, model.CreatePostFlags{})
		return recorder.Spans()[seen:], appErr
	}
	ctx, parent := service.StartSpan(context.Background(), tracing.SiteAPI, "request")
	defer parent.End()

	t.Run("one span for each plugin", func(t *testing.T) {
		spans, appErr := createPost(t, "nested", ctx)
		require.Nil(t, appErr)

		var plugins []string
		for _, span := range spans {
			if span.Name != "MessageWillBePosted" {
				continue
			}
			plugins = append(plugins, span.Attributes["mattermost.plugin.id"].(string))
			assert.Equal(t, parent.SpanID(), span.ParentID)
			assert.Equal(t, "plugin.hook", span.Site)
			assert.Equal(t, "client", span.Kind)
			assert.Equal(t, span.Attributes["mattermost.plugin.id"], span.Attributes["peer.service"])
			assert.Equal(t, "ok", span.Attributes["mattermost.plugin.hook.result"])
			assert.False(t, span.Error)
		}
		// The posts that the plugins create have no request, so their hooks add no spans.
		assert.ElementsMatch(t, ids, plugins)
	})

	t.Run("hook without a plugin context", func(t *testing.T) {
		seen := len(recorder.Spans())
		th.App.applyPostsWillBeConsumedHook(th.Context.WithContext(ctx), map[string]*model.Post{"id": {Id: "id"}})
		spans := recorder.Spans()[seen:]
		require.Len(t, spans, 2)
		assert.Equal(t, "MessagesWillBeConsumed", spans[0].Name)
		assert.NotContains(t, spans[0].Attributes, "mattermost.plugin.hook.result")
	})

	t.Run("no request", func(t *testing.T) {
		spans, appErr := createPost(t, "hello", context.Background())
		require.Nil(t, appErr)
		assert.Empty(t, spans)
	})

	t.Run("rejected", func(t *testing.T) {
		spans, appErr := createPost(t, "reject", ctx)
		require.NotNil(t, appErr)
		require.Len(t, spans, 1)
		assert.Equal(t, "rejected", spans[0].Attributes["mattermost.plugin.hook.result"])
		assert.False(t, spans[0].Error)
		assert.NotContains(t, fmt.Sprint(spans[0]), "private-reason")
	})

	t.Run("plugin crashes", func(t *testing.T) {
		spans, _ := createPost(t, "crash", ctx)
		require.NotEmpty(t, spans)
		assert.Equal(t, "call_failed", spans[0].Attributes["mattermost.plugin.hook.result"])
		assert.True(t, spans[0].Error)
	})
}
