// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const pluginTracerName = "mattermost/plugin"

// InjectTraceContext propagates the active W3C trace context from ctx into pc.TraceContext.
// When ctx carries no valid span context, no map is allocated.
func InjectTraceContext(ctx context.Context, pc *Context) {
	if pc == nil || ctx == nil {
		return
	}
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return
	}
	if pc.TraceContext == nil {
		pc.TraceContext = make(map[string]string, 2)
	}
	otel.GetTextMapPropagator().Inject(ctx, propagation.MapCarrier(pc.TraceContext))
}

// ExtractTraceContext restores a W3C trace context from pc.TraceContext onto ctx.
func ExtractTraceContext(ctx context.Context, pc *Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if pc == nil || len(pc.TraceContext) == 0 {
		return ctx
	}
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(pc.TraceContext))
}

func startHookSpan(c *Context, pluginID, hookName string) trace.Span {
	parentCtx := ExtractTraceContext(context.Background(), c)
	_, span := otel.GetTracerProvider().Tracer(pluginTracerName).Start( //nolint:spancheck // endHookSpan ends it
		parentCtx,
		"plugin.hook."+hookName,
		trace.WithAttributes(
			attribute.String("plugin.id", pluginID),
			attribute.String("plugin.hook", hookName),
		),
	)
	return span //nolint:spancheck // endHookSpan ends it
}

func endHookSpan(span trace.Span, success bool) {
	if !success {
		span.SetStatus(codes.Error, "hook failed")
	}
	span.End()
}
