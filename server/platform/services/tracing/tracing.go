// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package tracing exports OpenTelemetry traces to the collector set in TracingSettings.
//
// It never touches the global OpenTelemetry state, because tests run many servers in one process.
package tracing

import (
	"cmp"
	"context"
	"crypto/tls"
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
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	_ "google.golang.org/grpc/encoding/gzip" // Registers the compressor.

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	tracerName = "github.com/mattermost/mattermost/server"

	exportTimeout = 10 * time.Second
	batchTimeout  = 5 * time.Second

	buildHashKey   = attribute.Key("mattermost.build.hash")
	processRoleKey = attribute.Key("mattermost.process.role")
)

// Values for Identity.Role.
const (
	RoleApp       = "app"
	RoleJobServer = "jobserver"
)

// spanLimits are the SDK's defaults, set explicitly so that OTEL_SPAN_* variables can't change them.
var spanLimits = sdktrace.SpanLimits{
	AttributeValueLengthLimit:   sdktrace.DefaultAttributeValueLengthLimit,
	AttributeValueDepthLimit:    sdktrace.DefaultAttributeValueDepthLimit,
	AttributeCountLimit:         sdktrace.DefaultAttributeCountLimit,
	EventCountLimit:             sdktrace.DefaultEventCountLimit,
	LinkCountLimit:              sdktrace.DefaultLinkCountLimit,
	AttributePerEventCountLimit: sdktrace.DefaultAttributePerEventCountLimit,
	AttributePerLinkCountLimit:  sdktrace.DefaultAttributePerLinkCountLimit,
}

// Identity describes the server process that spans come from.
type Identity struct {
	Version   string
	BuildHash string
	Hostname  string
	// Role is RoleApp or RoleJobServer, and empty for other commands.
	Role string
	// ClusterID identifies this process. It is empty without the cluster feature.
	ClusterID string
}

// Service owns the tracer and its exporter. It is off until Start is called.
type Service struct {
	settings model.TracingSettings
	identity Identity
	logger   mlog.LoggerIFace

	sampler       sampler
	trustIncoming atomic.Bool
	includeIDs    atomic.Bool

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
	exporter *loggingExporter
	// abort cancels exports that are still running.
	abort context.CancelFunc
	// probed is closed once the outcome of the startup span is logged.
	probed chan struct{}
}

// New creates a Service that is off. It keeps its own copy of settings. Later config changes only
// affect it through UpdateSettings.
func New(settings model.TracingSettings, identity Identity, logger mlog.LoggerIFace) *Service {
	settings.SetDefaults()
	s := &Service{
		settings: settings,
		identity: identity,
		logger:   logger,
	}
	s.newExporter = s.newOTLPExporter
	s.UpdateSettings(settings)
	return s
}

// UpdateSettings applies the settings that don't need a restart: SamplingRatio,
// TrustIncomingTraceContext and IncludeUserAndSessionIDs.
func (s *Service) UpdateSettings(settings model.TracingSettings) {
	settings.SetDefaults()
	s.sampler.setRatio(*settings.SamplingRatio)
	s.trustIncoming.Store(*settings.TrustIncomingTraceContext)
	s.includeIDs.Store(*settings.IncludeUserAndSessionIDs)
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
	p := &pipeline{
		exporter: newLoggingExporter(abortCtx, otlpExporter, s.logger),
		abort:    abort,
		probed:   make(chan struct{}),
	}
	p.provider = sdktrace.NewTracerProvider(
		sdktrace.WithResource(s.resource()),
		sdktrace.WithSampler(&s.sampler),
		sdktrace.WithRawSpanLimits(spanLimits),
		sdktrace.WithBatcher(
			p.exporter,
			// Set explicitly so that OTEL_BSP_* variables can't change them.
			sdktrace.WithMaxQueueSize(sdktrace.DefaultMaxQueueSize),
			sdktrace.WithMaxExportBatchSize(sdktrace.DefaultMaxExportBatchSize),
			sdktrace.WithBatchTimeout(batchTimeout),
			sdktrace.WithExportTimeout(exportTimeout),
		),
	)

	s.pipeline = p
	tracer := p.provider.Tracer(tracerName)
	s.tracer.Store(&tracer)

	s.logger.Info("Tracing is started",
		mlog.String("endpoint", *s.settings.OTLPEndpoint),
	)

	_, span := s.StartSampledTrace(context.Background(), siteStartup, "tracing.startup")
	span.End()
	go s.reportStartupSpan(abortCtx, p)
	return nil
}

// reportStartupSpan logs whether the collector took the first batch, which holds the startup span, so
// that an admin knows if the settings work.
func (s *Service) reportStartupSpan(abortCtx context.Context, p *pipeline) {
	defer close(p.probed)

	select {
	case <-p.exporter.firstResult:
	case <-abortCtx.Done():
		return
	}

	if status := p.exporter.currentStatus(); status.exported > 0 {
		s.logger.Info("The trace collector accepted the startup span")
	} else {
		s.logger.Warn("The trace collector didn't accept the startup span. Check the tracing settings and the collector.",
			mlog.String("code", status.lastError.String()))
	}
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
	defer func() {
		p.abort()
		<-p.probed
	}()

	err := p.provider.Shutdown(ctx)
	if ctx.Err() != nil {
		return errors.New("timed out sending the remaining spans")
	}
	return err
}

// resource describes this process. The SDK adds OTEL_RESOURCE_ATTRIBUTES, and these attributes win.
func (s *Service) resource() *resource.Resource {
	attributes := []attribute.KeyValue{
		semconv.ServiceName(cmp.Or(*s.settings.ServiceName, model.TracingSettingsDefaultServiceName)),
		semconv.ServiceVersion(s.identity.Version),
	}
	for _, optional := range []attribute.KeyValue{
		buildHashKey.String(s.identity.BuildHash),
		processRoleKey.String(s.identity.Role),
		semconv.HostName(s.identity.Hostname),
		semconv.ServiceInstanceID(s.identity.ClusterID),
	} {
		if optional.Value.AsString() != "" {
			attributes = append(attributes, optional)
		}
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

	// Trusts the system's certificate authorities, like the server's other outgoing connections.
	transport := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	if *s.settings.Insecure {
		transport = insecure.NewCredentials()
	}
	return otlptracegrpc.New(ctx,
		// The scheme turns TLS on even if OTEL_EXPORTER_OTLP_INSECURE is set.
		otlptracegrpc.WithEndpointURL("https://"+*s.settings.OTLPEndpoint),
		otlptracegrpc.WithTLSCredentials(transport),
		otlptracegrpc.WithHeaders(headers),
		otlptracegrpc.WithCompressor("gzip"),
		otlptracegrpc.WithTimeout(exportTimeout),
	)
}
