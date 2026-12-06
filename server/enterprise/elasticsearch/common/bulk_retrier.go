// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	bulkRetryMaxAttempts = 4
	bulkRetryBackoff     = 2 * time.Second
)

type BulkItem struct {
	Index  string
	Action string // "index" or "delete"
	DocID  string
	Body   io.ReadSeeker // nil for delete
}

// BulkBackend calls must return when their context ends.
type BulkBackend interface {
	// Apply sends one item. Status 0 with an error means transport failure.
	Apply(ctx context.Context, item BulkItem) (status int, err error)
}

// BulkRetrier resends items the bulk indexer could not confirm.
// Handle blocks until the item is settled.
type BulkRetrier struct {
	backend BulkBackend
	logger  mlog.LoggerIFace
	// Backoff is the wait after the first failed resend. It doubles each time.
	Backoff time.Duration
	// Timeout limits each resend.
	Timeout time.Duration

	// gaveUp is set when an item runs out of attempts. The backend looks
	// down, so later items fail at once.
	gaveUp  atomic.Bool
	failed  atomic.Int64
	retried atomic.Int64
}

func NewBulkRetrier(backend BulkBackend, logger mlog.LoggerIFace) *BulkRetrier {
	return &BulkRetrier{
		backend: backend, logger: logger,
		Backoff: bulkRetryBackoff, Timeout: BulkRequestTimeoutFloor,
	}
}

// Handle settles one failed item. It is called from the bulk indexer worker.
func (r *BulkRetrier) Handle(item BulkItem, status int, err error) {
	if isGone(item, status) {
		return
	}
	if !isTransient(status) {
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

	for attempt := 1; attempt <= bulkRetryMaxAttempts; attempt++ {
		if r.gaveUp.Load() {
			r.logger.Debug("Bulk retry: backend is down, not resending",
				mlog.String("index", item.Index), mlog.String("doc_id", item.DocID))
			r.failed.Add(1)
			return
		}
		if attempt > 1 {
			time.Sleep(r.Backoff << (attempt - 2))
		}

		if body != nil {
			item.Body = bytes.NewReader(body)
		}
		ctx, cancel := context.WithTimeout(context.Background(), r.Timeout)
		status, err = r.backend.Apply(ctx, item)
		cancel()

		switch {
		case status >= 200 && status < 300, isGone(item, status):
			r.retried.Add(1)
			return
		case !isTransient(status):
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
	r.gaveUp.Store(true)
}

// isGone is true for a delete of a doc that is already gone.
func isGone(item BulkItem, status int) bool {
	return item.Action == "delete" && status == http.StatusNotFound
}

// isTransient is true when the outcome is unknown or worth a retry.
func isTransient(status int) bool {
	return status == 0 || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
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
