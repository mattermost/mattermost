// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"cmp"
	"context"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

// pingHandlerName is the handler of /api/v4/system/ping, which probes call too often to be worth a trace.
const pingHandlerName = "getSystemPing"

// startSpan returns a context that holds only the request's span. It isn't based on the request's
// context, because a client that disconnects must not cancel the work.
func (h Handler) startSpan(r *http.Request, requestID string) (context.Context, *tracing.Span) {
	if h.HandlerName == pingHandlerName {
		return context.Background(), nil
	}

	ctx, span := h.Srv.Platform().Tracing().StartRequestSpan(context.Background(), tracing.SiteAPI, h.HandlerName, r.Header)
	if !span.Sampled() {
		return ctx, span
	}

	target := h.HandlerName
	if template := routeTemplate(h, r); template != "" {
		target = template
		span.SetAttributes(tracing.HTTPRoute(template))
	}
	span.SetName(tracing.HTTPSpanName(r.Method, target))
	span.SetAttributes(app.RequestAttributes(r)...)
	span.SetAttributes(tracing.HandlerName(h.HandlerName), tracing.RequestID(requestID))
	if pageLoadContext := utils.GetPageLoadContext(r); pageLoadContext != "" {
		span.SetAttributes(tracing.PageLoadContext(pageLoadContext))
	}
	return ctx, span
}

func routeTemplate(h Handler, r *http.Request) string {
	route := mux.CurrentRoute(r)
	if route == nil {
		return ""
	}
	template, err := route.GetPathTemplate()
	if err != nil {
		return ""
	}
	subpath, err := utils.GetSubpathFromConfig(h.Srv.Config())
	if err != nil {
		return ""
	}
	return tracing.RouteTemplate(template, subpath)
}

// endSpan does nothing if the handler has already ended the span, as the WebSocket upgrade does.
func endSpan(span *tracing.Span, w *responseWriterWrapper, completed bool) {
	switch {
	case !completed:
		span.SetError()
	case !w.hijacked:
		span.SetHTTPStatus(cmp.Or(w.StatusCode(), http.StatusOK))
		span.SetAttributes(tracing.ResponseSize(w.size))
	}
	span.End()
}
