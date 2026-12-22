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

// loggingExporter logs export errors to the server log instead of the global OpenTelemetry error
// handler, and stops exports when abortCtx is done.
type loggingExporter struct {
	sdktrace.SpanExporter
	abortCtx context.Context
	logger   mlog.LoggerIFace

	mut        sync.Mutex
	lastLogged time.Time
	suppressed int
}

func (e *loggingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(e.abortCtx, cancel)
	defer stop()

	// After an abort, the flush has already reported the lost spans.
	if err := e.SpanExporter.ExportSpans(ctx, spans); err != nil && e.abortCtx.Err() == nil {
		e.logError(err, len(spans))
	}
	return nil
}

func (e *loggingExporter) logError(err error, spanCount int) {
	e.mut.Lock()
	defer e.mut.Unlock()

	if !e.lastLogged.IsZero() && time.Since(e.lastLogged) < exportErrorLogInterval {
		e.suppressed++
		return
	}

	// Look up the gRPC error itself, because status.Convert adds the text of the errors around it.
	st := status.New(codes.Unknown, "")
	if grpcErr, ok := errors.AsType[interface {
		error
		GRPCStatus() *status.Status
	}](err); ok {
		st = grpcErr.GRPCStatus()
	} else if errors.Is(err, context.DeadlineExceeded) {
		st = status.New(codes.DeadlineExceeded, "")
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
