// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"sync"

	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// RecordedSpan is a finished span in a Recorder.
type RecordedSpan struct {
	Name       string
	Site       string
	Kind       string
	TraceID    string
	SpanID     string
	ParentID   string
	Error      bool
	Attributes map[string]any
}

// Recorder keeps finished spans in memory. It is only for tests.
type Recorder struct {
	service *Service

	mut   sync.Mutex
	spans []RecordedSpan
}

// NewForTest returns a running Service that keeps every sampled span in the Recorder.
func NewForTest(settings model.TracingSettings, logger mlog.LoggerIFace) (*Service, *Recorder, error) {
	settings.SetDefaults()
	recorder := &Recorder{service: New(settings, Identity{}, logger)}
	recorder.service.newExporter = func(context.Context) (sdktrace.SpanExporter, error) {
		return recorder, nil
	}
	return recorder.service, recorder, recorder.service.Start()
}

// Spans returns the spans that have finished, except the startup span.
func (r *Recorder) Spans() []RecordedSpan {
	r.service.mut.Lock()
	pipeline := r.service.pipeline
	r.service.mut.Unlock()
	if pipeline != nil {
		_ = pipeline.provider.ForceFlush(context.Background())
	}

	r.mut.Lock()
	defer r.mut.Unlock()
	return append([]RecordedSpan(nil), r.spans...)
}

// ExportSpans implements sdktrace.SpanExporter.
func (r *Recorder) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	r.mut.Lock()
	defer r.mut.Unlock()

	for _, span := range spans {
		recorded := RecordedSpan{
			Name:       span.Name(),
			Kind:       span.SpanKind().String(),
			TraceID:    span.SpanContext().TraceID().String(),
			SpanID:     span.SpanContext().SpanID().String(),
			Error:      span.Status().Code == codes.Error,
			Attributes: map[string]any{},
		}
		if span.Parent().IsValid() {
			recorded.ParentID = span.Parent().SpanID().String()
		}
		for _, kv := range span.Attributes() {
			if kv.Key == siteKey {
				recorded.Site = kv.Value.AsString()
				continue
			}
			recorded.Attributes[string(kv.Key)] = kv.Value.AsInterface()
		}
		if recorded.Site != siteStartup.name {
			r.spans = append(r.spans, recorded)
		}
	}
	return nil
}

// Shutdown implements sdktrace.SpanExporter.
func (r *Recorder) Shutdown(context.Context) error {
	return nil
}
