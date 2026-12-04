// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

func fieldValue(t *testing.T, fields []mlog.Field, key string) any {
	t.Helper()
	for _, f := range fields {
		if f.Key == key {
			if f.String != "" {
				return f.String
			}
			return f.Integer
		}
	}
	require.Failf(t, "field not found", "key %q", key)
	return nil
}

func TestBulkFailureTracker(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	t.Run("splits transport failures from rejections and gone documents", func(t *testing.T) {
		metrics := newFakeMetrics()
		tracker := NewBulkFailureTracker("opensearch", logger, func() einterfaces.MetricsInterface { return metrics })

		for i := 0; i < 3; i++ {
			tracker.Failure("posts_a", fmt.Sprintf("doc%d", i), "index", 0, "", "", fmt.Errorf("flush: %w", context.DeadlineExceeded))
		}
		tracker.Failure("posts_b", "doc9", "index", 0, "", "", errors.New("http2: server sent GOAWAY"))
		tracker.Failure("posts_b", "doc10", "index", 400, "mapper_parsing_exception", "bad field", nil)
		tracker.Gone()
		tracker.Success()

		fields := tracker.Close()
		assert.EqualValues(t, 4, fieldValue(t, fields, "num_transport_failed"))
		assert.EqualValues(t, 1, fieldValue(t, fields, "num_rejected"))
		assert.EqualValues(t, 1, fieldValue(t, fields, "num_gone"))
		assert.Equal(t, "transport:timeout=3,status_400=1,transport:goaway=1", fieldValue(t, fields, "failure_classes"))
		assert.Equal(t, "posts_a=3,posts_b=2", fieldValue(t, fields, "top_failed_indexes"))

		assert.Equal(t, map[string]int{bulkResultTransportFailed: 4, bulkResultRejected: 1, bulkResultGone: 1, bulkResultIndexed: 1}, metrics.items)
	})

	t.Run("reports indexed documents in chunks and the rest on close", func(t *testing.T) {
		metrics := newFakeMetrics()
		tracker := NewBulkFailureTracker("opensearch", logger, func() einterfaces.MetricsInterface { return metrics })

		for i := 0; i < bulkIndexedReportInterval+7; i++ {
			tracker.Success()
		}
		assert.Equal(t, bulkIndexedReportInterval, metrics.items[bulkResultIndexed])

		tracker.Close()
		assert.Equal(t, bulkIndexedReportInterval+7, metrics.items[bulkResultIndexed])

		// Closing again does not report twice.
		tracker.Close()
		assert.Equal(t, bulkIndexedReportInterval+7, metrics.items[bulkResultIndexed])
	})

	t.Run("failures are counted past the sample limit", func(t *testing.T) {
		tracker := NewBulkFailureTracker("opensearch", logger, nil)
		for i := 0; i < bulkFailureSampleLimit*3; i++ {
			tracker.Failure("posts", fmt.Sprintf("doc%d", i), "index", 0, "", "", io.ErrUnexpectedEOF)
		}

		fields := tracker.Close()
		assert.EqualValues(t, bulkFailureSampleLimit*3, fieldValue(t, fields, "num_transport_failed"))
		assert.Equal(t, fmt.Sprintf("transport:unexpected_eof=%d", bulkFailureSampleLimit*3), fieldValue(t, fields, "failure_classes"))
	})

	t.Run("reset clears the previous job", func(t *testing.T) {
		tracker := NewBulkFailureTracker("opensearch", logger, nil)
		tracker.Failure("posts", "doc", "index", 500, "", "", nil)
		tracker.Success()
		tracker.Reset()

		fields := tracker.Close()
		assert.EqualValues(t, 0, fieldValue(t, fields, "num_rejected"))
		assert.Empty(t, fieldValue(t, fields, "failure_classes"))
	})

	t.Run("bounds the number of tracked indexes", func(t *testing.T) {
		tracker := NewBulkFailureTracker("opensearch", logger, nil)
		for i := 0; i < bulkMaxTrackedIndexes+50; i++ {
			tracker.Failure(fmt.Sprintf("index%d", i), "doc", "index", 500, "", "", nil)
		}
		tracker.mut.Lock()
		defer tracker.mut.Unlock()
		assert.Len(t, tracker.byIndex, bulkMaxTrackedIndexes)
	})
}

func TestIndexingObserver(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	t.Run("a nil observer is safe", func(t *testing.T) {
		var o *indexingObserver
		assert.NotPanics(t, func() {
			o.startJob()
			o.startBatch()
			o.fetched(time.Second)
			o.dbRetry(entityPosts)
			o.marshalError()
			o.skippedDoc()
			o.observePhase(entityAll, phaseFlushClose, time.Second)
			o.finishBatch(logger, entityPosts, time.Second, 10, "1/a")
			o.jobFinished(jobOutcomeSuccess, time.Second)
		})
	})

	t.Run("wrapAdd times and counts the items", func(t *testing.T) {
		metrics := newFakeMetrics()
		o := newIndexingObserver("opensearch", logger, func() einterfaces.MetricsInterface { return metrics })

		add := o.wrapAdd(func(_, _, docID string, _ io.ReadSeeker) error {
			if docID == "bad" {
				return errors.New("closed")
			}
			return nil
		})
		o.startJob()
		require.NoError(t, add("idx", "index", "a", nil))
		require.NoError(t, add("idx", "index", "b", nil))
		require.Error(t, add("idx", "index", "bad", nil))
		o.marshalError()
		o.skippedDoc()
		o.skippedDoc()
		o.dbRetry(entityPosts)
		o.fetched(2 * time.Millisecond)

		o.finishBatch(logger, entityPosts, time.Second, 5, "1/a")

		assert.Equal(t, map[string]int{
			"posts/fetched":       5,
			"posts/enqueued":      2,
			"posts/add_error":     1,
			"posts/marshal_error": 1,
			"posts/skipped":       2,
		}, metrics.docs)
		assert.Equal(t, map[string]int{"posts/fetch": 1, "posts/prepare": 1, "posts/enqueue": 1}, metrics.phases)
		assert.Equal(t, map[string]int{entityPosts: 1}, metrics.dbRetries)

		// The next batch starts from zero.
		o.startBatch()
		assert.Zero(t, o.enqueued+o.addErrors+o.marshalErrors+o.skipped+o.dbRetries)
	})

	t.Run("progress is reported once per interval", func(t *testing.T) {
		o := newIndexingObserver("opensearch", logger, nil)
		o.startJob()
		o.finishBatch(logger, entityPosts, time.Second, 10, "1/a")
		assert.Equal(t, 1, o.window.batches)

		o.lastReport = time.Now().Add(-2 * progressReportEvery)
		o.finishBatch(logger, entityPosts, time.Second, 10, "2/b")
		assert.Zero(t, o.window.batches, "window is reset after the report")
	})
}
