// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	httpTracerName = "mattermost/http"
	jobTracerName  = "mattermost/jobs"
)

// Init configures the global OpenTelemetry tracer provider and W3C propagators.
// When cfg.Enable is false, a no-op tracer provider is installed and no exporter
// connection is opened.
func Init(cfg model.TracingSettings, opts ...sdktrace.TracerProviderOption) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	if cfg.Enable == nil || !*cfg.Enable {
		otel.SetTracerProvider(noop.NewTracerProvider())
		return func(context.Context) error { return nil }, nil
	}

	serviceName := model.TracingSettingsDefaultServiceName
	if cfg.ServiceName != nil && *cfg.ServiceName != "" {
		serviceName = *cfg.ServiceName
	}

	ratio := model.TracingSettingsDefaultSamplingRatio
	if cfg.SamplingRatio != nil {
		ratio = *cfg.SamplingRatio
	}

	res := resource.NewSchemaless(attribute.String("service.name", serviceName))
	providerOpts := []sdktrace.TracerProviderOption{
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithResource(res),
	}
	providerOpts = append(providerOpts, opts...)

	tp := sdktrace.NewTracerProvider(providerOpts...)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

// StartHTTPSpan extracts any incoming W3C traceparent/tracestate from r.Header
// and starts a server span carrying only safe request metadata (no content, tokens, or PII).
func StartHTTPSpan(r *http.Request, handlerName, requestID string) (context.Context, trace.Span) {
	parentCtx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
	spanName := handlerName
	if spanName == "" {
		spanName = r.Method
	}
	return otel.GetTracerProvider().Tracer(httpTracerName).Start(
		parentCtx,
		"http."+spanName,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			attribute.String("http.request.method", r.Method),
			attribute.String("mattermost.request_id", requestID),
		),
	)
}

// FinishHTTPSpan records the HTTP status code and ends the span.
func FinishHTTPSpan(span trace.Span, statusCode int) {
	if span == nil {
		return
	}
	if statusCode > 0 {
		span.SetAttributes(attribute.Int("http.response.status_code", statusCode))
		if statusCode >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, http.StatusText(statusCode))
		}
	}
	span.End()
}

// StartJobSpan starts a span for a background job execution.
func StartJobSpan(ctx context.Context, job *model.Job) (context.Context, trace.Span) {
	if ctx == nil {
		ctx = context.Background()
	}
	jobType := ""
	jobID := ""
	if job != nil {
		jobType = job.Type
		jobID = job.Id
	}
	return otel.GetTracerProvider().Tracer(jobTracerName).Start(
		ctx,
		"job."+jobType,
		trace.WithAttributes(
			attribute.String("job.type", jobType),
			attribute.String("job.id", jobID),
		),
	)
}

// FinishJobSpan records job error status if err != nil and ends the span.
func FinishJobSpan(span trace.Span, err error) {
	if span == nil {
		return
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}
