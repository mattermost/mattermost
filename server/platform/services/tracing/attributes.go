// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// otherValue replaces a value that could hold private data.
const otherValue = "other"

var (
	httpMethods = []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace,
	}
	originClients    = []string{"unknown", "web", "mobile", "desktop"}
	pageLoadContexts = []string{"page_load", "reconnect"}

	// errorIDPattern matches translation keys such as api.context.session_expired.app_error. Some
	// error IDs hold text from a plugin instead.
	errorIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`)
)

const errorIDMaxLength = 128

// HTTPMethod records the request's method. Clients can send any text as the method, so unknown ones
// are recorded as _OTHER.
func HTTPMethod(method string) Attribute {
	if !slices.Contains(httpMethods, method) {
		return Attribute{semconv.HTTPRequestMethodOther}
	}
	return Attribute{semconv.HTTPRequestMethodKey.String(method)}
}

// HTTPRoute records a route's template, never a path.
func HTTPRoute(template string) Attribute {
	return Attribute{semconv.HTTPRoute(template)}
}

// HandlerName records the name of the Go function that handles the request.
func HandlerName(name string) Attribute {
	return Attribute{attribute.String("mattermost.handler", name)}
}

// RequestID records the ID that the response returns as X-Request-ID.
func RequestID(id string) Attribute {
	return Attribute{attribute.String("mattermost.request.id", id)}
}

// OriginClient records the kind of client: web, mobile, desktop or unknown.
func OriginClient(client string) Attribute {
	return Attribute{attribute.String("mattermost.origin_client", allowed(client, originClients))}
}

// PageLoadContext records why the web app sent the request: page_load or reconnect.
func PageLoadContext(value string) Attribute {
	return Attribute{attribute.String("mattermost.page_load_context", allowed(value, pageLoadContexts))}
}

// ErrorID records the ID of an AppError, unless the ID isn't a plain translation key.
func ErrorID(id string) Attribute {
	if len(id) > errorIDMaxLength || !errorIDPattern.MatchString(id) {
		id = otherValue
	}
	return Attribute{attribute.String("mattermost.error.id", id)}
}

// PluginID records the ID of an installed plugin. Don't pass an ID that a client sent and that
// matches no plugin.
func PluginID(id string) Attribute {
	return Attribute{attribute.String("mattermost.plugin.id", id)}
}

// SourcePluginID records the ID of the plugin that made an internal request.
func SourcePluginID(id string) Attribute {
	return Attribute{attribute.String("mattermost.plugin.source_id", id)}
}

func allowed(value string, values []string) string {
	if slices.Contains(values, value) {
		return value
	}
	return otherValue
}

// HTTPSpanName returns the span name for a request to a route template or handler.
func HTTPSpanName(method, target string) string {
	if !slices.Contains(httpMethods, method) {
		method = "HTTP"
	}
	return method + " " + target
}

// RouteTemplate shortens a mux route template: it cuts the subpath of the Site URL, and turns
// {user_id:[A-Za-z0-9]+} into {user_id}.
func RouteTemplate(template, subpath string) string {
	if subpath != "/" {
		template = strings.TrimPrefix(template, subpath)
	}

	var b strings.Builder
	depth, skip := 0, false
	for _, r := range template {
		switch r {
		case '{':
			depth++
		case ':':
			skip = skip || depth == 1
		case '}':
			depth--
			skip = skip && depth > 0
		}
		if !skip {
			b.WriteRune(r)
		}
	}
	return b.String()
}
