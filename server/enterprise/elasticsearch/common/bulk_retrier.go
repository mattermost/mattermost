// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	bulkRetryMaxAttempts = 4
	bulkRetryBackoff     = 2 * time.Second
)

// Bulk actions the retrier can resend.
const (
	BulkActionIndex  = "index"
	BulkActionDelete = "delete"
)

type BulkItem struct {
	Index  string
	Action string // BulkActionIndex or BulkActionDelete
	DocID  string
	Body   io.ReadSeeker // nil for delete
}

// BulkBackend calls must return when their context ends.
type BulkBackend interface {
	// Apply sends one item. Status 0 with an error means transport failure.
	Apply(ctx context.Context, item BulkItem) (status int, err error)
}

// BulkRetrier resends items the bulk indexer could not confirm.
// Handle blocks until the item is settled. Resends are serialized, so a
// struggling backend sees one retry at a time, not one per indexer worker.
type BulkRetrier struct {
	backend BulkBackend
	logger  mlog.LoggerIFace
	// ctx ends the retries early, e.g. when the job is canceled.
	ctx context.Context
	// backoff is the wait after the first failed resend. It doubles each time.
	backoff time.Duration
	// timeout limits each resend.
	timeout time.Duration

	// mu serializes the resends.
	mu sync.Mutex
	// gaveUp is set when an item runs out of attempts. The backend looks
	// down, so later items fail at once. It is guarded by mu.
	gaveUp  bool
	failed  atomic.Int64
	retried atomic.Int64
}

// BulkRetrierOption customizes a BulkRetrier.
type BulkRetrierOption func(*BulkRetrier)

// WithBulkRetryBackoff sets the wait after the first failed resend.
func WithBulkRetryBackoff(d time.Duration) BulkRetrierOption {
	return func(r *BulkRetrier) { r.backoff = d }
}

// NewBulkRetrier returns a retrier whose resends stop when ctx ends.
func NewBulkRetrier(ctx context.Context, backend BulkBackend, logger mlog.LoggerIFace, opts ...BulkRetrierOption) *BulkRetrier {
	r := &BulkRetrier{
		backend: backend, logger: logger, ctx: ctx,
		backoff: bulkRetryBackoff, timeout: BulkRequestTimeoutFloor,
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Handle settles one failed item. It is called from the bulk indexer worker.
func (r *BulkRetrier) Handle(item BulkItem, status int, err error) {
	if item.Action != BulkActionIndex && item.Action != BulkActionDelete {
		r.reject(item, status, fmt.Errorf("unsupported bulk action %q", item.Action))
		return
	}
	if isGone(item, status) {
		return
	}
	if !IsTransientStatus(status) {
		r.reject(item, status, err)
		return
	}

	var body []byte
	if item.Body != nil {
		var readErr error
		if _, readErr = item.Body.Seek(0, io.SeekStart); readErr == nil {
			body, readErr = io.ReadAll(item.Body)
		}
		if readErr != nil {
			r.logger.Warn("Bulk retry: cannot read document body",
				mlog.String("index", item.Index), mlog.String("doc_id", item.DocID), mlog.Err(readErr))
			r.failed.Add(1)
			return
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for attempt := 1; attempt <= bulkRetryMaxAttempts; attempt++ {
		if r.gaveUp {
			r.logger.Debug("Bulk retry: backend is down, not resending",
				mlog.String("index", item.Index), mlog.String("doc_id", item.DocID))
			r.failed.Add(1)
			return
		}
		if attempt > 1 {
			timer := time.NewTimer(r.backoff << (attempt - 2))
			select {
			case <-timer.C:
			case <-r.ctx.Done():
				timer.Stop()
				r.abandon(item)
				return
			}
		}
		if r.ctx.Err() != nil {
			r.abandon(item)
			return
		}

		if body != nil {
			item.Body = bytes.NewReader(body)
		}
		ctx, cancel := context.WithTimeout(r.ctx, r.timeout)
		status, err = r.backend.Apply(ctx, item)
		cancel()

		switch {
		case status >= 200 && status < 300, isGone(item, status):
			r.retried.Add(1)
			return
		case !IsTransientStatus(status):
			r.reject(item, status, err)
			return
		}
		r.logger.Debug("Bulk retry: resend failed",
			mlog.String("index", item.Index), mlog.String("doc_id", item.DocID),
			mlog.Int("attempt", attempt), mlog.Int("status", status), mlog.Err(err))
	}

	r.logger.Error("Bulk retry: giving up on document",
		mlog.String("index", item.Index), mlog.String("doc_id", item.DocID),
		mlog.Int("attempts", bulkRetryMaxAttempts), mlog.Int("status", status), mlog.Err(err))
	r.failed.Add(1)
	r.gaveUp = true
}

// isGone is true for a delete of a doc that is already gone.
func isGone(item BulkItem, status int) bool {
	return item.Action == BulkActionDelete && status == http.StatusNotFound
}

// IsTransientStatus is true when the outcome is unknown or worth a retry.
func IsTransientStatus(status int) bool {
	return status == 0 || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// abandon counts an item left unsent because the retrier's context ended.
func (r *BulkRetrier) abandon(item BulkItem) {
	r.logger.Warn("Bulk retry: canceled, document not indexed",
		mlog.String("index", item.Index), mlog.String("doc_id", item.DocID))
	r.failed.Add(1)
}

// reject counts a document the backend refuses.
func (r *BulkRetrier) reject(item BulkItem, status int, err error) {
	r.failed.Add(1)
	r.logger.Warn("Bulk indexer: document rejected",
		mlog.String("index", item.Index), mlog.String("doc_id", item.DocID),
		mlog.String("action", item.Action), mlog.Int("status", status), mlog.Err(err))
}

// Failed counts the items that could not be indexed.
func (r *BulkRetrier) Failed() int64 { return r.failed.Load() }

// Retried counts the items that were resent and succeeded.
func (r *BulkRetrier) Retried() int64 { return r.retried.Load() }
