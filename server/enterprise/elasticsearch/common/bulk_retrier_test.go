// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package common

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// fakeBackend answers each Apply call from replies. The last reply repeats.
// Apply runs on the test goroutine, so no locking is needed.
type fakeBackend struct {
	replies []int
	calls   int
	bodies  []string
	limits  []time.Duration
	// hang makes Apply wait for its context to end.
	hang bool
}

func (f *fakeBackend) Apply(ctx context.Context, item BulkItem) (int, error) {
	f.calls++
	if item.Body != nil {
		b, _ := io.ReadAll(item.Body)
		f.bodies = append(f.bodies, string(b))
	}
	if deadline, ok := ctx.Deadline(); ok {
		f.limits = append(f.limits, time.Until(deadline))
	}
	if f.hang {
		<-ctx.Done()
		return 0, ctx.Err()
	}
	status := f.replies[0]
	if len(f.replies) > 1 {
		f.replies = f.replies[1:]
	}
	return status, nil
}

func newTestRetrier(t *testing.T, b *fakeBackend) *BulkRetrier {
	r := NewBulkRetrier(context.Background(), b, mlog.CreateConsoleTestLogger(t), WithBulkRetryBackoff(time.Millisecond))
	return r
}

func indexItem(id string) BulkItem {
	return BulkItem{Index: "posts", Action: "index", DocID: id, Body: strings.NewReader("{}")}
}

func deleteItem(id string) BulkItem {
	return BulkItem{Index: "posts", Action: "delete", DocID: id}
}

type errReader struct{ strings.Reader }

func (*errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestBulkRetrierHandle(t *testing.T) {
	t.Run("transient index failure is resent", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusCreated}}
		r := newTestRetrier(t, b)

		r.Handle(indexItem("1"), 0, errors.New("eof"))

		assert.Equal(t, 1, b.calls)
		assert.Equal(t, int64(1), r.Retried())
		assert.Equal(t, int64(0), r.Failed())
	})

	t.Run("transient delete failure is resent", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)

		r.Handle(deleteItem("1"), 0, errors.New("eof"))

		assert.Equal(t, 1, b.calls)
		assert.Equal(t, int64(1), r.Retried())
		assert.Equal(t, int64(0), r.Failed())
	})

	t.Run("resent delete that answers 404 is done", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusNotFound}}
		r := newTestRetrier(t, b)

		r.Handle(deleteItem("1"), 0, errors.New("eof"))

		assert.Equal(t, int64(1), r.Retried())
		assert.Equal(t, int64(0), r.Failed())
	})

	t.Run("delete 404 is ignored", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)

		r.Handle(deleteItem("1"), http.StatusNotFound, nil)

		assert.Equal(t, 0, b.calls)
		assert.Equal(t, int64(0), r.Failed())
		assert.Equal(t, int64(0), r.Retried())
	})

	t.Run("rejected item fails at once", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)

		r.Handle(indexItem("1"), http.StatusBadRequest, errors.New("mapping"))

		assert.Equal(t, 0, b.calls)
		assert.Equal(t, int64(1), r.Failed())
	})

	t.Run("item rejected on resend fails", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusBadRequest}}
		r := newTestRetrier(t, b)

		r.Handle(indexItem("1"), 0, errors.New("eof"))

		assert.Equal(t, 1, b.calls)
		assert.Equal(t, int64(1), r.Failed())
	})

	t.Run("transient statuses are retried", func(t *testing.T) {
		for _, status := range []int{0, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
			t.Run(http.StatusText(status), func(t *testing.T) {
				b := &fakeBackend{replies: []int{http.StatusOK}}
				r := newTestRetrier(t, b)

				r.Handle(indexItem("1"), status, nil)

				assert.Equal(t, 1, b.calls)
				assert.Equal(t, int64(1), r.Retried())
			})
		}
	})
}

func TestBulkRetrierAttempts(t *testing.T) {
	t.Run("succeeds on last attempt", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusOK}}
		r := newTestRetrier(t, b)

		r.Handle(indexItem("1"), 0, nil)

		assert.Equal(t, 4, b.calls)
		assert.Equal(t, int64(1), r.Retried())
		assert.Equal(t, int64(0), r.Failed())
	})

	t.Run("gives up after four attempts", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable}}
		r := newTestRetrier(t, b)

		r.Handle(indexItem("1"), 0, nil)

		assert.Equal(t, 4, b.calls)
		assert.Equal(t, int64(1), r.Failed())
		assert.Equal(t, int64(0), r.Retried())
	})

	t.Run("next item fails without resend after giving up", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable}}
		r := newTestRetrier(t, b)
		r.Handle(indexItem("1"), 0, nil)
		require.Equal(t, 4, b.calls)

		r.Handle(indexItem("2"), 0, nil)

		assert.Equal(t, 4, b.calls)
		assert.Equal(t, int64(2), r.Failed())
	})

	t.Run("first attempt does not sleep", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)
		r.backoff = time.Hour

		start := time.Now()
		r.Handle(indexItem("1"), 0, nil)

		assert.Less(t, time.Since(start), time.Minute)
		assert.Equal(t, int64(1), r.Retried())
	})
}

func TestBulkRetrierResend(t *testing.T) {
	t.Run("same body is sent on every attempt", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusOK}}
		r := newTestRetrier(t, b)
		item := BulkItem{Index: "posts", Action: "index", DocID: "1", Body: strings.NewReader(`{"a":1}`)}
		_, _ = io.ReadAll(item.Body) // the bulk indexer already read it

		r.Handle(item, 0, nil)

		assert.Equal(t, []string{`{"a":1}`, `{"a":1}`, `{"a":1}`}, b.bodies)
	})

	t.Run("item fails when body cannot be read", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)
		item := BulkItem{Index: "posts", Action: "index", DocID: "1", Body: &errReader{}}

		r.Handle(item, 0, nil)

		assert.Equal(t, 0, b.calls)
		assert.Equal(t, int64(1), r.Failed())
	})

	t.Run("apply gets a context with the timeout", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusOK}}
		r := newTestRetrier(t, b)
		r.timeout = time.Hour

		r.Handle(indexItem("1"), 0, nil)

		require.Len(t, b.limits, 1)
		assert.Greater(t, b.limits[0], 59*time.Minute)
		assert.LessOrEqual(t, b.limits[0], time.Hour)
	})

	t.Run("hanging apply is stopped after the timeout", func(t *testing.T) {
		b := &fakeBackend{hang: true}
		r := newTestRetrier(t, b)
		r.timeout = 10 * time.Millisecond

		r.Handle(indexItem("1"), 0, nil)

		assert.Equal(t, 4, b.calls)
		assert.Equal(t, int64(1), r.Failed())
	})
}

func TestBulkRetrierCancel(t *testing.T) {
	t.Run("canceled context stops the retries", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable}}
		ctx, cancel := context.WithCancel(context.Background())
		r := NewBulkRetrier(ctx, b, mlog.CreateConsoleTestLogger(t), WithBulkRetryBackoff(time.Hour))
		cancel()

		r.Handle(indexItem("1"), 0, nil)

		assert.Equal(t, 0, b.calls)
		assert.Equal(t, int64(1), r.Failed())
	})

	t.Run("cancel interrupts the backoff", func(t *testing.T) {
		b := &fakeBackend{replies: []int{http.StatusServiceUnavailable}}
		ctx, cancel := context.WithCancel(context.Background())
		r := NewBulkRetrier(ctx, b, mlog.CreateConsoleTestLogger(t), WithBulkRetryBackoff(time.Hour))
		go func() {
			time.Sleep(20 * time.Millisecond)
			cancel()
		}()

		start := time.Now()
		r.Handle(indexItem("1"), 0, nil)

		assert.Less(t, time.Since(start), time.Minute)
		assert.Equal(t, int64(1), r.Failed())
	})
}

func TestBulkRetrierUnsupportedAction(t *testing.T) {
	b := &fakeBackend{replies: []int{http.StatusOK}}
	r := newTestRetrier(t, b)

	r.Handle(BulkItem{Index: "posts", Action: "update", DocID: "1"}, 0, nil)

	assert.Equal(t, 0, b.calls)
	assert.Equal(t, int64(1), r.Failed())
}
