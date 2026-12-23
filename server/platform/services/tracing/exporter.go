// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package tracing

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const exportErrorLogInterval = time.Minute

// exportStatus counts the spans that were sent, and those that were lost to export errors.
type exportStatus struct {
	exported  int
	failed    int
	lastError codes.Code
}

// loggingExporter logs export errors to the server log instead of the global OpenTelemetry error
// handler, keeps count of the results, and stops exports when abortCtx is done.
type loggingExporter struct {
	sdktrace.SpanExporter
	abortCtx context.Context
	logger   mlog.LoggerIFace
	// firstResult is closed when status holds the result of the first batch.
	firstResult chan struct{}

	mut        sync.Mutex
	status     exportStatus
	lastLogged time.Time
	suppressed int
}

func newLoggingExporter(abortCtx context.Context, exporter sdktrace.SpanExporter, logger mlog.LoggerIFace) *loggingExporter {
	return &loggingExporter{
		SpanExporter: exporter,
		abortCtx:     abortCtx,
		logger:       logger,
		firstResult:  make(chan struct{}),
	}
}

func (e *loggingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(e.abortCtx, cancel)
	defer stop()

	// After an abort, the flush has already reported the lost spans.
	err := e.SpanExporter.ExportSpans(ctx, spans)
	if e.abortCtx.Err() == nil {
		e.record(err, len(spans))
	}
	return nil
}

func (e *loggingExporter) currentStatus() exportStatus {
	e.mut.Lock()
	defer e.mut.Unlock()
	return e.status
}

func (e *loggingExporter) record(err error, spanCount int) {
	if spanCount == 0 {
		return
	}

	e.mut.Lock()
	defer e.mut.Unlock()

	if e.status.exported+e.status.failed == 0 {
		defer close(e.firstResult)
	}
	if err == nil {
		e.status.exported += spanCount
		return
	}

	st := grpcStatus(err)
	e.status.failed += spanCount
	e.status.lastError = st.Code()

	if !e.lastLogged.IsZero() && time.Since(e.lastLogged) < exportErrorLogInterval {
		e.suppressed++
		return
	}

	fields := []mlog.Field{
		mlog.String("code", st.Code().String()),
		mlog.Int("span_count", spanCount),
		mlog.Int("suppressed_errors", e.suppressed),
	}
	// Only include text that gRPC wrote while connecting. Text from the collector could repeat the
	// credentials it was sent.
	if strings.HasPrefix(st.Message(), "connection error:") {
		fields = append(fields, mlog.String("reason", st.Message()))
	}
	e.logger.Warn("Failed to export traces", fields...)

	e.lastLogged = time.Now()
	e.suppressed = 0
}

// grpcStatus looks up the gRPC error itself, because status.Convert adds the text of the errors
// around it.
func grpcStatus(err error) *status.Status {
	if grpcErr, ok := errors.AsType[interface {
		error
		GRPCStatus() *status.Status
	}](err); ok {
		return grpcErr.GRPCStatus()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.New(codes.DeadlineExceeded, "")
	}
	return status.New(codes.Unknown, "")
}
