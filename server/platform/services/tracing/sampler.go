// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"math"
	"sync/atomic"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type alwaysSampleKey struct{}

// withAlwaysSample makes the next new trace started from ctx a sampled one, whatever the ratio.
func withAlwaysSample(ctx context.Context) context.Context {
	return context.WithValue(ctx, alwaysSampleKey{}, true)
}

// sampler follows the parent span's decision, and applies a ratio that can change to new traces.
type sampler struct {
	ratio atomic.Pointer[sdktrace.Sampler]
}

func (s *sampler) setRatio(ratio float64) {
	// TraceIDRatioBased limits other values to its range, but samples every trace for NaN.
	if math.IsNaN(ratio) {
		ratio = 0
	}
	ratioSampler := sdktrace.TraceIDRatioBased(ratio)
	s.ratio.Store(&ratioSampler)
}

func (s *sampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	parent := trace.SpanContextFromContext(p.ParentContext)
	switch {
	case parent.IsValid():
		if parent.IsSampled() {
			return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
		}
		return sdktrace.SamplingResult{Decision: sdktrace.Drop}
	case p.ParentContext.Value(alwaysSampleKey{}) != nil:
		return sdktrace.SamplingResult{Decision: sdktrace.RecordAndSample}
	default:
		return (*s.ratio.Load()).ShouldSample(p)
	}
}

func (s *sampler) Description() string {
	return "MattermostSampler"
}
