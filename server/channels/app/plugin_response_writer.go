// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"sync"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

// pluginResponseWriter follows a plugin's response for the request's span, and adds the server's own
// headers when the status line is written. Setting them earlier doesn't work, because the plugin RPC
// layer deletes every header that the plugin doesn't send back.
type pluginResponseWriter struct {
	http.ResponseWriter
	span    *tracing.Span
	headers map[string]string

	mut      sync.Mutex
	status   int
	size     int64
	hijacked bool
}

// newPluginResponseWriter takes the headers to add, which must be empty for internal requests.
func newPluginResponseWriter(w http.ResponseWriter, span *tracing.Span, headers map[string]string) *pluginResponseWriter {
	return &pluginResponseWriter{ResponseWriter: w, span: span, headers: headers}
}

// networkResponseHeaders returns the headers to add to a response that leaves the server.
func networkResponseHeaders(requestID string, span *tracing.Span) map[string]string {
	headers := map[string]string{model.HeaderRequestId: requestID}
	if span.Sampled() {
		headers[tracing.HeaderTraceID] = span.TraceID()
	}
	return headers
}

// beforeStatus must run before the status line is written. Only its first call has an effect.
func (w *pluginResponseWriter) beforeStatus(status int) {
	w.mut.Lock()
	defer w.mut.Unlock()
	if w.status != 0 || w.hijacked {
		return
	}
	w.status = status
	for name, value := range w.headers {
		if _, ok := w.Header()[http.CanonicalHeaderKey(name)]; !ok {
			w.Header().Set(name, value)
		}
	}
}

func (w *pluginResponseWriter) WriteHeader(status int) {
	// Other 1xx responses come before the real one.
	if status >= http.StatusOK || status == http.StatusSwitchingProtocols {
		w.beforeStatus(status)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *pluginResponseWriter) Write(data []byte) (int, error) {
	w.beforeStatus(http.StatusOK)
	n, err := w.ResponseWriter.Write(data)
	w.mut.Lock()
	defer w.mut.Unlock()
	w.size += int64(n)
	return n, err
}

func (w *pluginResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		w.beforeStatus(http.StatusOK)
		flusher.Flush()
	}
}

// Hijack ends the span, because the server can't see what the plugin does with the connection.
func (w *pluginResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, plugin.ErrCannotHijack
	}
	conn, buf, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}

	w.mut.Lock()
	defer w.mut.Unlock()
	w.hijacked = true
	w.span.End()
	return conn, buf, nil
}

func (w *pluginResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// finish ends the span. It takes the context of the request, and whether the handler returned normally.
func (w *pluginResponseWriter) finish(ctx context.Context, returned bool) {
	defer w.span.End()

	switch {
	case !returned:
		w.span.SetError()
		return
	case ctx.Err() != nil && !w.started():
		// The client is gone, so there was no response.
		w.span.SetError()
		return
	}

	// net/http sends a 200 if the handler wrote nothing.
	w.beforeStatus(http.StatusOK)

	w.mut.Lock()
	defer w.mut.Unlock()
	if !w.hijacked {
		w.span.SetHTTPStatus(w.status)
		w.span.SetAttributes(tracing.ResponseSize(w.size))
	}
}

func (w *pluginResponseWriter) started() bool {
	w.mut.Lock()
	defer w.mut.Unlock()
	return w.status != 0 || w.hijacked
}
