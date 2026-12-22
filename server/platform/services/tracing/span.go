// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Site is a place in the code that creates spans. Every Site is declared here.
type Site struct {
	name string
	kind trace.SpanKind
}

// siteKey is the attribute that names a span's Site.
const siteKey = attribute.Key("mattermost.span.site")

var siteStartup = Site{"startup", trace.SpanKindInternal}

// Attribute is a span attribute. Only the functions in this package create one, so that nothing
// private can be recorded by accident.
type Attribute struct {
	kv attribute.KeyValue
}

// Span is a running span. All methods do nothing on a nil Span, which is what callers get while
// tracing is off.
type Span struct {
	span trace.Span
}

// Sampled reports whether the span will be exported.
func (s *Span) Sampled() bool {
	return s != nil && s.span.IsRecording()
}

// TraceID returns the ID of the span's trace, or an empty string unless the span is sampled.
func (s *Span) TraceID() string {
	if !s.Sampled() {
		return ""
	}
	return s.span.SpanContext().TraceID().String()
}

// SpanID returns the span's ID, or an empty string unless the span is sampled.
func (s *Span) SpanID() string {
	if !s.Sampled() {
		return ""
	}
	return s.span.SpanContext().SpanID().String()
}

// SetName replaces the span's name.
func (s *Span) SetName(name string) {
	if s.Sampled() {
		s.span.SetName(name)
	}
}

// SetAttributes adds attributes to the span.
func (s *Span) SetAttributes(attributes ...Attribute) {
	if !s.Sampled() {
		return
	}
	kvs := make([]attribute.KeyValue, len(attributes))
	for i, a := range attributes {
		kvs[i] = a.kv
	}
	s.span.SetAttributes(kvs...)
}

// SetError marks the span as failed. It takes no message, because error text can hold private data.
func (s *Span) SetError() {
	if s.Sampled() {
		s.span.SetStatus(codes.Error, "")
	}
}

// End finishes the span. Later calls do nothing.
func (s *Span) End() {
	if s != nil {
		s.span.End()
	}
}

// StartSpan starts a span below the one in ctx, or a new trace if there is none.
func (s *Service) StartSpan(ctx context.Context, site Site, name string, attributes ...Attribute) (context.Context, *Span) {
	return s.startSpan(ctx, site, name, attributes)
}

// StartRequestSpan is StartSpan for a request from outside the server. It continues the trace in the
// request's headers only if the settings trust those headers.
func (s *Service) StartRequestSpan(ctx context.Context, site Site, name string, header http.Header, attributes ...Attribute) (context.Context, *Span) {
	if s.trustIncoming.Load() {
		// Leaves out tracestate and baggage, which can hold anything.
		traceparent := propagation.MapCarrier{"traceparent": header.Get("traceparent")}
		ctx = propagation.TraceContext{}.Extract(ctx, traceparent)
	}
	return s.startSpan(ctx, site, name, attributes)
}

// StartSampledTrace starts a new trace that is always exported, whatever the sampling ratio.
func (s *Service) StartSampledTrace(ctx context.Context, site Site, name string, attributes ...Attribute) (context.Context, *Span) {
	return s.startSpan(withAlwaysSample(ctx), site, name, attributes, trace.WithNewRoot())
}

//nolint:spancheck // The caller ends the span.
func (s *Service) startSpan(ctx context.Context, site Site, name string, attributes []Attribute, options ...trace.SpanStartOption) (context.Context, *Span) {
	tracer := s.tracer.Load()
	if tracer == nil {
		return ctx, nil
	}
	ctx, otelSpan := (*tracer).Start(ctx, name, append(options, trace.WithSpanKind(site.kind))...)
	span := &Span{span: otelSpan}
	span.SetAttributes(Attribute{siteKey.String(site.name)})
	span.SetAttributes(attributes...)
	return ctx, span
}
