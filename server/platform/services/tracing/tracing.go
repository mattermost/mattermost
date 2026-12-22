// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package tracing exports OpenTelemetry traces to the collector set in TracingSettings.
//
// It never touches the global OpenTelemetry state, because tests run many servers in one process.
package tracing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	tracerName = "github.com/mattermost/mattermost/server"

	exportTimeout = 10 * time.Second
	batchTimeout  = 5 * time.Second
)

var noopTracer = noop.NewTracerProvider().Tracer(tracerName)

// Identity describes the server process that spans come from.
type Identity struct {
	Version  string
	Hostname string
	// ClusterID identifies this process. It is empty without the cluster feature.
	ClusterID string
}

// Service owns the tracer and its exporter. It is off until Start is called.
type Service struct {
	settings model.TracingSettings
	identity Identity
	logger   mlog.LoggerIFace

	newExporter func(context.Context) (sdktrace.SpanExporter, error)

	// mut guards pipeline and closed.
	mut      sync.Mutex
	pipeline *pipeline
	closed   bool

	tracer atomic.Pointer[trace.Tracer]
}

// pipeline is one running provider and exporter.
type pipeline struct {
	provider *sdktrace.TracerProvider
	// abort cancels exports that are still running.
	abort context.CancelFunc
}

// New creates a Service that is off. It keeps its own copy of settings, so later config changes
// don't affect it.
func New(settings model.TracingSettings, identity Identity, logger mlog.LoggerIFace) *Service {
	s := &Service{
		settings: settings,
		identity: identity,
		logger:   logger,
	}
	s.newExporter = s.newOTLPExporter
	return s
}

// Tracer returns the current tracer, or one that does nothing while tracing is off. Don't keep the
// result, since tracing can start or stop when the license changes.
func (s *Service) Tracer() trace.Tracer {
	if tracer := s.tracer.Load(); tracer != nil {
		return *tracer
	}
	return noopTracer
}

// Enabled reports whether spans are being recorded and exported.
func (s *Service) Enabled() bool {
	return s.tracer.Load() != nil
}

// Start begins exporting. It does nothing if tracing is already running or the Service is closed.
// It doesn't connect to the collector, so an unreachable one is not an error.
func (s *Service) Start() error {
	s.mut.Lock()
	defer s.mut.Unlock()

	if s.closed || s.pipeline != nil {
		return nil
	}

	otlpExporter, err := s.newExporter(context.Background())
	if err != nil {
		return fmt.Errorf("failed to create trace exporter: %w", err)
	}

	abortCtx, abort := context.WithCancel(context.Background())
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(s.resource()),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(*s.settings.SamplingRatio))),
		sdktrace.WithBatcher(
			&loggingExporter{SpanExporter: otlpExporter, abortCtx: abortCtx, logger: s.logger},
			// Set explicitly so that OTEL_BSP_* variables can't change them.
			sdktrace.WithMaxQueueSize(sdktrace.DefaultMaxQueueSize),
			sdktrace.WithMaxExportBatchSize(sdktrace.DefaultMaxExportBatchSize),
			sdktrace.WithBatchTimeout(batchTimeout),
			sdktrace.WithExportTimeout(exportTimeout),
		),
	)

	s.pipeline = &pipeline{provider: provider, abort: abort}
	tracer := provider.Tracer(tracerName)
	s.tracer.Store(&tracer)

	s.logger.Info("Tracing is started",
		mlog.String("endpoint", *s.settings.OTLPEndpoint),
		mlog.Float("sampling_ratio", *s.settings.SamplingRatio),
	)
	return nil
}

// Stop turns tracing off at once. The returned function sends the remaining spans until its context
// is done, and must be called. Start can turn tracing on again, even before that function returns.
func (s *Service) Stop() (flush func(context.Context) error) {
	s.mut.Lock()
	defer s.mut.Unlock()
	return s.detach()
}

// Shutdown turns tracing off for good and sends the remaining spans until ctx is done.
func (s *Service) Shutdown(ctx context.Context) error {
	s.mut.Lock()
	s.closed = true
	flush := s.detach()
	s.mut.Unlock()

	return flush(ctx)
}

// detach must be called with mut held.
func (s *Service) detach() (flush func(context.Context) error) {
	p := s.pipeline
	s.pipeline = nil
	s.tracer.Store(nil)

	if p == nil {
		return func(context.Context) error { return nil }
	}
	return p.shutdown
}

func (p *pipeline) shutdown(ctx context.Context) error {
	// The provider returns when ctx is done but leaves its export running, so cancel that too.
	defer p.abort()

	err := p.provider.Shutdown(ctx)
	if ctx.Err() != nil {
		return errors.New("timed out sending the remaining spans")
	}
	return err
}

func (s *Service) resource() *resource.Resource {
	attributes := []attribute.KeyValue{
		semconv.ServiceName(cmp.Or(*s.settings.ServiceName, model.TracingSettingsDefaultServiceName)),
		semconv.ServiceVersion(s.identity.Version),
	}
	if s.identity.Hostname != "" {
		attributes = append(attributes, semconv.HostName(s.identity.Hostname))
	}
	if s.identity.ClusterID != "" {
		attributes = append(attributes, semconv.ServiceInstanceID(s.identity.ClusterID))
	}
	return resource.NewWithAttributes(semconv.SchemaURL, attributes...)
}

// newOTLPExporter passes every option that has a setting, even when it is empty, so that OTEL_*
// variables can't override it.
func (s *Service) newOTLPExporter(ctx context.Context) (sdktrace.SpanExporter, error) {
	headers, err := s.settings.ParseOTLPHeaders()
	if err != nil {
		return nil, err
	}

	options := []otlptracegrpc.Option{
		// The https scheme turns TLS on even if OTEL_EXPORTER_OTLP_INSECURE is set.
		otlptracegrpc.WithEndpointURL("https://" + *s.settings.OTLPEndpoint),
		otlptracegrpc.WithHeaders(headers),
		otlptracegrpc.WithTimeout(exportTimeout),
	}
	if *s.settings.Insecure {
		// WithInsecure would lose to OTEL_EXPORTER_OTLP_CERTIFICATE.
		options = append(options, otlptracegrpc.WithTLSCredentials(insecure.NewCredentials()))
	}
	return otlptracegrpc.New(ctx, options...)
}
