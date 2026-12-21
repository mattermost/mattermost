// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"bytes"
	"context"
	"encoding/gob"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestPluginContextGobBackwardsCompatibility(t *testing.T) {
	type legacyContext struct {
		SessionId      string
		ConnectionId   string
		RequestId      string
		IPAddress      string
		AcceptLanguage string
		UserAgent      string
	}

	t.Run("new Context decodes into legacy Context without error", func(t *testing.T) {
		var buf bytes.Buffer
		src := &Context{
			SessionId:    "sess1",
			RequestId:    "req1",
			TraceContext: map[string]string{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"},
		}
		require.NoError(t, gob.NewEncoder(&buf).Encode(src))

		var dst legacyContext
		require.NoError(t, gob.NewDecoder(&buf).Decode(&dst))
		require.Equal(t, "sess1", dst.SessionId)
		require.Equal(t, "req1", dst.RequestId)
	})

	t.Run("legacy Context decodes into new Context without error", func(t *testing.T) {
		var buf bytes.Buffer
		src := &legacyContext{
			SessionId: "sess2",
			RequestId: "req2",
		}
		require.NoError(t, gob.NewEncoder(&buf).Encode(src))

		var dst Context
		require.NoError(t, gob.NewDecoder(&buf).Decode(&dst))
		require.Equal(t, "sess2", dst.SessionId)
		require.Equal(t, "req2", dst.RequestId)
		require.Nil(t, dst.TraceContext)
	})
}

func TestPluginHookSpanPropagation(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	parentCtx, parentSpan := tp.Tracer("test").Start(context.Background(), "http.createPost")
	pc := &Context{RequestId: "req-123"}
	InjectTraceContext(parentCtx, pc)
	require.NotEmpty(t, pc.TraceContext["traceparent"])

	hookSpan := startHookSpan(pc, "com.example.plugin", "MessageWillBePosted")
	endHookSpan(hookSpan, true)
	parentSpan.End()

	spans := exp.GetSpans()
	require.Len(t, spans, 2)

	var child, parent tracetest.SpanStub
	for _, s := range spans {
		switch s.Name {
		case "plugin.hook.MessageWillBePosted":
			child = s
		case "http.createPost":
			parent = s
		}
	}
	require.Equal(t, parent.SpanContext.TraceID(), child.SpanContext.TraceID())
	require.Equal(t, parent.SpanContext.SpanID(), child.Parent.SpanID())

	// Disabled / no-op provider does not allocate TraceContext map.
	otel.SetTracerProvider(noop.NewTracerProvider())
	noopPC := &Context{RequestId: "req-noop"}
	InjectTraceContext(context.Background(), noopPC)
	require.Nil(t, noopPC.TraceContext)
}
