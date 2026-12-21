// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

func TestInitDisabledNoOp(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	enable := false
	shutdown, err := Init(model.TracingSettings{Enable: &enable})
	require.NoError(t, err)
	require.NoError(t, shutdown(context.Background()))

	req := httptest.NewRequest(http.MethodPost, "/api/v4/posts", strings.NewReader(`{"message":"super-secret-body"}`))
	spanCtx, span := StartHTTPSpan(req, "createPost", "req-disabled")
	FinishHTTPSpan(span, http.StatusCreated)
	require.False(t, span.SpanContext().IsValid())

	pc := &plugin.Context{}
	plugin.InjectTraceContext(spanCtx, pc)
	require.Nil(t, pc.TraceContext)
}

func TestHTTPTraceparentAndJobSpans(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	exp := tracetest.NewInMemoryExporter()
	enable := true
	ratio := 1.0
	serviceName := "mattermost-test"
	shutdown, err := Init(
		model.TracingSettings{
			Enable:        &enable,
			SamplingRatio: &ratio,
			ServiceName:   &serviceName,
		},
		sdktrace.WithSyncer(exp),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	const incomingTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const incomingParentID = "00f067aa0ba902b7"

	req := httptest.NewRequest(http.MethodPost, "/api/v4/posts", strings.NewReader(`{"message":"sensitive-post-body"}`))
	req.Header.Set("traceparent", "00-"+incomingTraceID+"-"+incomingParentID+"-01")
	req.Header.Set("Authorization", "Bearer super-secret-token")

	spanCtx, httpSpan := StartHTTPSpan(req, "createPost", "req-42")
	pc := &plugin.Context{RequestId: "req-42"}
	plugin.InjectTraceContext(spanCtx, pc)
	require.Contains(t, pc.TraceContext["traceparent"], incomingTraceID)
	FinishHTTPSpan(httpSpan, http.StatusCreated)

	_, jobSpan := StartJobSpan(context.Background(), &model.Job{Id: "job-99", Type: "data_retention"})
	FinishJobSpan(jobSpan, errors.New("boom"))

	spans := exp.GetSpans()
	require.Len(t, spans, 2)

	httpStub := spans[0]
	require.Equal(t, "http.createPost", httpStub.Name)
	require.Equal(t, incomingTraceID, httpStub.SpanContext.TraceID().String())
	require.Equal(t, incomingParentID, httpStub.Parent.SpanID().String())

	// Ensure no sensitive payload or auth token leaks into span attributes.
	for _, attr := range httpStub.Attributes {
		val := attr.Value.Emit()
		require.NotContains(t, val, "sensitive-post-body")
		require.NotContains(t, val, "super-secret-token")
	}

	jobStub := spans[1]
	require.Equal(t, "job.data_retention", jobStub.Name)
	require.Equal(t, codes.Error, jobStub.Status.Code)
}
