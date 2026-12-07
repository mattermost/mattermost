// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

const (
	// bulkFailureSampleLimit is the number of failed documents logged
	// individually per failure class and job. A single lost request can fail
	// thousands of documents, and the rest are only counted.
	bulkFailureSampleLimit = 10
	// bulkIndexedReportInterval is how many successfully indexed documents are
	// accumulated before reporting them to the metrics.
	bulkIndexedReportInterval = 500
	// bulkTopIndexes is the number of most affected indexes in the summary.
	bulkTopIndexes = 5
	// bulkMaxTrackedIndexes bounds the memory used to count failures by index.
	bulkMaxTrackedIndexes = 1000
	// bulkSlowRequestThreshold is the duration after which a bulk request is
	// logged as slow. It is half of the default request timeout.
	bulkSlowRequestThreshold = 15 * time.Second
)

// Results of a bulk item, used as metric label values.
const (
	bulkResultIndexed         = "indexed"
	bulkResultRejected        = "rejected"
	bulkResultTransportFailed = "transport_failed"
	bulkResultGone            = "gone"
)

// BulkFailureTracker aggregates the outcome of bulk items for one job. It
// replaces one log line per failed document with a bounded sample, and reports
// the breakdown of failures (rejected by the cluster vs. lost on the client
// side, and by cause) in a summary and in the metrics.
type BulkFailureTracker struct {
	backend   string
	logger    mlog.LoggerIFace
	metricsFn func() einterfaces.MetricsInterface

	indexed         atomic.Int64
	reportedIndexed atomic.Int64
	rejected        atomic.Int64
	transportFailed atomic.Int64
	gone            atomic.Int64

	mut        sync.Mutex
	byClass    map[string]int64
	byIndex    map[string]int64
	logged     map[string]int
	suppressed map[string]bool
}

func NewBulkFailureTracker(backend string, logger mlog.LoggerIFace, metricsFn func() einterfaces.MetricsInterface) *BulkFailureTracker {
	t := &BulkFailureTracker{
		backend:   backend,
		logger:    logger,
		metricsFn: metricsFn,
	}
	t.Reset()
	return t
}

// Reset clears the state. It must be called when a new bulk processor, and so
// a new job, starts.
func (t *BulkFailureTracker) Reset() {
	t.indexed.Store(0)
	t.reportedIndexed.Store(0)
	t.rejected.Store(0)
	t.transportFailed.Store(0)
	t.gone.Store(0)

	t.mut.Lock()
	defer t.mut.Unlock()
	t.byClass = map[string]int64{}
	t.byIndex = map[string]int64{}
	t.logged = map[string]int{}
	t.suppressed = map[string]bool{}
}

func (t *BulkFailureTracker) metrics() einterfaces.MetricsInterface {
	if t.metricsFn == nil {
		return nil
	}
	return t.metricsFn()
}

type flushStateKey struct{}

// flushState is kept in the context of a flush. inflight records whether the
// flush incremented the inflight gauge, so that only it decrements the gauge,
// even if metrics are enabled mid-request.
type flushState struct {
	start    time.Time
	inflight bool
}

// FlushStart is the OnFlushStart hook of the bulk indexer. A flush is a bulk
// request, from sending it to reading its response, which is where lost
// responses show up.
func (t *BulkFailureTracker) FlushStart(ctx context.Context) context.Context {
	state := flushState{start: time.Now()}
	if m := t.metrics(); m != nil {
		m.IncrementSearchBulkInflightRequests(t.backend)
		state.inflight = true
	}
	return context.WithValue(ctx, flushStateKey{}, state)
}

// FlushEnd is the OnFlushEnd hook of the bulk indexer.
func (t *BulkFailureTracker) FlushEnd(ctx context.Context) {
	state, ok := ctx.Value(flushStateKey{}).(flushState)
	if !ok {
		return
	}
	dur := time.Since(state.start)

	if m := t.metrics(); m != nil {
		if state.inflight {
			m.DecrementSearchBulkInflightRequests(t.backend)
		}
		m.ObserveSearchBulkRequestDuration(t.backend, dur.Seconds())
	}
	if dur >= bulkSlowRequestThreshold {
		t.logger.Warn("Bulk request was slow", mlog.String("backend", t.backend), mlog.String("duration", dur.String()))
	}
}

// Error is the OnError hook of the bulk indexer. It counts the error and
// returns its class, to be logged.
func (t *BulkFailureTracker) Error(err error) string {
	class := ClassifyTransportError(err)
	if m := t.metrics(); m != nil {
		m.IncrementSearchBulkTransportErrors(t.backend, class)
	}
	return class
}

// Success records a document acknowledged by the cluster.
func (t *BulkFailureTracker) Success() {
	n := t.indexed.Add(1)
	if n%bulkIndexedReportInterval == 0 {
		if m := t.metrics(); m != nil {
			m.AddSearchBulkItems(t.backend, bulkResultIndexed, bulkIndexedReportInterval)
			t.reportedIndexed.Add(bulkIndexedReportInterval)
		}
	}
}

// Gone records a delete of a document that did not exist, which is not a
// failure.
func (t *BulkFailureTracker) Gone() {
	t.gone.Add(1)
	if m := t.metrics(); m != nil {
		m.AddSearchBulkItems(t.backend, bulkResultGone, 1)
	}
}

// Failure records a document that was not indexed. A status of zero means that
// no per item response was received: the request failed or its response was
// lost, and the document may or may not have been indexed.
func (t *BulkFailureTracker) Failure(index, docID, action string, status int, errType, errReason string, err error) {
	var class, result string
	if status == 0 {
		class = "transport:" + ClassifyTransportError(err)
		result = bulkResultTransportFailed
		t.transportFailed.Add(1)
	} else {
		class = fmt.Sprintf("status_%d", status)
		result = bulkResultRejected
		t.rejected.Add(1)
	}

	if m := t.metrics(); m != nil {
		m.AddSearchBulkItems(t.backend, result, 1)
	}

	t.mut.Lock()
	t.byClass[class]++
	if _, ok := t.byIndex[index]; ok || len(t.byIndex) < bulkMaxTrackedIndexes {
		t.byIndex[index]++
	}
	log := t.logged[class] < bulkFailureSampleLimit
	var announce bool
	if log {
		t.logged[class]++
	} else if !t.suppressed[class] {
		t.suppressed[class] = true
		announce = true
	}
	t.mut.Unlock()

	if announce {
		t.logger.Warn("Bulk indexer: further failures of this class are only counted, see the summary when the job ends",
			mlog.String("failure_class", class), mlog.Int("sample_limit", bulkFailureSampleLimit))
	}
	if !log {
		return
	}

	fields := []mlog.Field{
		mlog.String("index", index),
		mlog.String("doc_id", docID),
		mlog.String("action", action),
		mlog.Int("status", status),
		mlog.String("failure_class", class),
	}
	if errType != "" || errReason != "" {
		fields = append(fields, mlog.String("error_type", errType), mlog.String("error_reason", errReason))
	}
	if err != nil {
		fields = append(fields, mlog.Err(err))
	}
	t.logger.Warn("Bulk indexer: failed to index document", fields...)
}

// Close reports the indexed documents not reported yet, and returns the
// summary fields to add to the log line of the job.
func (t *BulkFailureTracker) Close() []mlog.Field {
	if m := t.metrics(); m != nil {
		total := t.indexed.Load()
		if rest := total - t.reportedIndexed.Swap(total); rest > 0 {
			m.AddSearchBulkItems(t.backend, bulkResultIndexed, int(rest))
		}
	}

	t.mut.Lock()
	defer t.mut.Unlock()

	return []mlog.Field{
		mlog.Int("num_rejected", t.rejected.Load()),
		mlog.Int("num_transport_failed", t.transportFailed.Load()),
		mlog.Int("num_gone", t.gone.Load()),
		mlog.String("failure_classes", formatCounts(t.byClass, len(t.byClass))),
		mlog.String("top_failed_indexes", formatCounts(t.byIndex, bulkTopIndexes)),
	}
}

// formatCounts renders the n biggest entries as "key=count,key=count".
func formatCounts(counts map[string]int64, n int) string {
	type kv struct {
		key   string
		count int64
	}
	entries := make([]kv, 0, len(counts))
	for k, v := range counts {
		entries = append(entries, kv{k, v})
	}
	slices.SortFunc(entries, func(a, b kv) int {
		if a.count != b.count {
			return cmp.Compare(b.count, a.count)
		}
		return cmp.Compare(a.key, b.key)
	})
	if len(entries) > n {
		entries = entries[:n]
	}

	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		parts = append(parts, fmt.Sprintf("%s=%d", e.key, e.count))
	}
	return strings.Join(parts, ",")
}
