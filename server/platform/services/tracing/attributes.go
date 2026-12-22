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

	"github.com/mattermost/mattermost/server/public/model"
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
	clientNames      = []string{
		"Desktop App", "Mobile App", "mmctl",
		"Android", "BlackBerry", "Chrome", "Edge", "Firefox", "Internet Explorer", "Opera", "Safari",
	}
	clientOSNames = []string{
		"Android", "BlackBerry", "Chrome OS", "iOS", "Kindle", "Linux", "Mac OS", "webOS", "Windows Phone",
		"Windows", "Windows 2000", "Windows XP", "Windows XP x64 Edition", "Windows Vista",
		"Windows 7", "Windows 8", "Windows 8.1", "Windows 10",
	}
	jobStatuses = []string{
		model.JobStatusSuccess, model.JobStatusWarning, model.JobStatusError, model.JobStatusCanceled, model.JobStatusPending,
	}
	hookResults = []string{hookResultOK, hookResultRejected, hookResultError, hookResultCallFailed}

	// errorIDPattern matches translation keys such as api.context.session_expired.app_error. Some
	// error IDs hold text from a plugin instead.
	errorIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`)

	// clientVersionPattern stops after three numbers, so that it can't match an IP address.
	clientVersionPattern = regexp.MustCompile(`^\d{1,5}(\.\d{1,5}){1,2}`)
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

// ClientName records the browser or app that sent the request, as parsed from the user agent.
func ClientName(name string) Attribute {
	return Attribute{semconv.UserAgentName(allowed(name, clientNames))}
}

// ClientVersion records the first three numbers of the client's version, such as 5.10.0. The rest is
// left out, because clients can send any text as their version.
func ClientVersion(version string) Attribute {
	number := clientVersionPattern.FindString(version)
	if number == "" {
		number = otherValue
	}
	return Attribute{semconv.UserAgentVersion(number)}
}

// ClientOS records the operating system of the client, as parsed from the user agent.
func ClientOS(name string) Attribute {
	return Attribute{semconv.UserAgentOSName(allowed(name, clientOSNames))}
}

// RequestSize records the size of the request's body in bytes.
func RequestSize(bytes int64) Attribute {
	return Attribute{semconv.HTTPRequestBodySize(int(bytes))}
}

// ResponseSize records the size of the response's body in bytes, before compression.
func ResponseSize(bytes int64) Attribute {
	return Attribute{semconv.HTTPResponseBodySize(int(bytes))}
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

// peerName names the plugin as the other side of a call, so that a tracing backend can draw it.
func peerName(pluginID string) Attribute {
	return Attribute{attribute.String("peer.service", pluginID)}
}

func hookResult(result string) Attribute {
	return Attribute{attribute.String("mattermost.plugin.hook.result", allowed(result, hookResults))}
}

// JobType records the type of a job. Don't pass a type that no worker is registered for.
func JobType(jobType string) Attribute {
	return Attribute{attribute.String("mattermost.job.type", jobType)}
}

// JobID records the ID that the job's log lines have as job_id.
func JobID(id string) Attribute {
	return Attribute{attribute.String("mattermost.job.id", id)}
}

// JobStatus records the status that the job has after the run.
func JobStatus(status string) Attribute {
	return Attribute{attribute.String("mattermost.job.status", allowed(status, jobStatuses))}
}

// JobInterrupted records that the run stopped before the job was done.
func JobInterrupted() Attribute {
	return Attribute{attribute.Bool("mattermost.job.interrupted", true)}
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
