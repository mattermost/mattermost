// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package events

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// DeliveryModeBestEffort indicates bounded in-memory best-effort event
	// delivery with zero primary database writes.
	DeliveryModeBestEffort = "best_effort"

	DefaultBufferSize      = 1024
	DefaultMaxRetries      = 2
	DefaultRetryBackoff    = 25 * time.Millisecond
	DefaultMaxRetryBackoff = 200 * time.Millisecond
	DefaultDeliveryTimeout = 2 * time.Second
)

// ErrTransient can be wrapped around errors returned by a DeliverFunc to mark
// them as retryable by DefaultIsRetryable.
var ErrTransient = errors.New("events: transient transport error")

// DropReason classifies why an event was not delivered to a subscriber.
type DropReason string

const (
	DropReasonQueueFull      DropReason = "queue_full"
	DropReasonDeliveryFailed DropReason = "delivery_failed"
	DropReasonShutdown       DropReason = "shutdown"
)

// Event is an immutable domain event dispatched to subscribed plugins.
type Event struct {
	ID          string
	EventType   string
	OrderingKey string
	PayloadJSON []byte
	CreatedAt   time.Time
}

// DeliverFunc delivers a single event to a plugin subscriber.
type DeliverFunc func(ctx context.Context, pluginID string, ev Event) error

// DropHook is an optional callback invoked whenever an event is dropped.
type DropHook func(pluginID string, ev Event, reason DropReason)

// Config configures a best-effort in-memory Dispatcher.
type Config struct {
	// BufferSize is the bounded per-subscriber channel capacity.
	// Defaults to DefaultBufferSize (1024).
	BufferSize int

	// MaxRetries is the number of short retries after an initial transient
	// delivery failure. Zero uses DefaultMaxRetries (2); negative disables retries.
	MaxRetries int

	// RetryBackoff is the initial backoff before the first retry.
	// Defaults to DefaultRetryBackoff (25ms).
	RetryBackoff time.Duration

	// MaxRetryBackoff caps exponential retry backoff.
	// Defaults to DefaultMaxRetryBackoff (200ms).
	MaxRetryBackoff time.Duration

	// DeliveryTimeout bounds each individual DeliverFunc attempt.
	// Defaults to DefaultDeliveryTimeout (2s).
	DeliveryTimeout time.Duration

	// Deliver is an optional default delivery function used when Enqueue targets
	// a pluginID that was not explicitly registered via Subscribe.
	Deliver DeliverFunc

	// IsRetryable classifies whether a DeliverFunc error should be retried.
	// Defaults to DefaultIsRetryable.
	IsRetryable func(error) bool

	// OnDrop is an optional hook called when an event is dropped.
	OnDrop DropHook
}

// Stats holds delivery and drop counters for the dispatcher or a single subscriber.
type Stats struct {
	Enqueued        int64
	Delivered       int64
	Retries         int64
	DroppedTotal    int64
	DroppedFull     int64
	DroppedFailed   int64
	DroppedShutdown int64
	QueueDepth      int
}

// DefaultIsRetryable returns true for transient transport errors (ErrTransient,
// timeouts, and retryable gRPC status codes) and false for permanent errors or
// context cancellation.
func DefaultIsRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, ErrTransient) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Aborted:
			return true
		}
	}
	return false
}

type subscriber struct {
	pluginID string
	deliver  DeliverFunc

	mu     sync.RWMutex
	closed bool
	ch     chan Event

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	enqueued        atomic.Int64
	delivered       atomic.Int64
	retries         atomic.Int64
	droppedFull     atomic.Int64
	droppedFailed   atomic.Int64
	droppedShutdown atomic.Int64
}

func (s *subscriber) stats() Stats {
	full := s.droppedFull.Load()
	failed := s.droppedFailed.Load()
	shutdown := s.droppedShutdown.Load()
	return Stats{
		Enqueued:        s.enqueued.Load(),
		Delivered:       s.delivered.Load(),
		Retries:         s.retries.Load(),
		DroppedTotal:    full + failed + shutdown,
		DroppedFull:     full,
		DroppedFailed:   failed,
		DroppedShutdown: shutdown,
		QueueDepth:      len(s.ch),
	}
}

// Dispatcher fans out events to subscribers using bounded per-subscriber
// in-memory channels with non-blocking enqueue, short transient retries,
// drop counters, and graceful drain on shutdown.
type Dispatcher struct {
	cfg        Config
	maxRetries int

	mu          sync.RWMutex
	closed      bool
	subscribers map[string]*subscriber

	drainCtx    context.Context
	drainCancel context.CancelFunc
	wg          sync.WaitGroup

	enqueuedTotal        atomic.Int64
	deliveredTotal       atomic.Int64
	retriesTotal         atomic.Int64
	droppedFullTotal     atomic.Int64
	droppedFailedTotal   atomic.Int64
	droppedShutdownTotal atomic.Int64
}

// NewDispatcher creates a new best-effort in-memory event dispatcher.
func NewDispatcher(cfg Config) *Dispatcher {
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = DefaultBufferSize
	}
	maxRetries := cfg.MaxRetries
	if maxRetries == 0 {
		maxRetries = DefaultMaxRetries
	} else if maxRetries < 0 {
		maxRetries = 0
	}
	if cfg.RetryBackoff <= 0 {
		cfg.RetryBackoff = DefaultRetryBackoff
	}
	if cfg.MaxRetryBackoff <= 0 {
		cfg.MaxRetryBackoff = DefaultMaxRetryBackoff
	}
	if cfg.MaxRetryBackoff < cfg.RetryBackoff {
		cfg.MaxRetryBackoff = cfg.RetryBackoff
	}
	if cfg.DeliveryTimeout <= 0 {
		cfg.DeliveryTimeout = DefaultDeliveryTimeout
	}
	if cfg.IsRetryable == nil {
		cfg.IsRetryable = DefaultIsRetryable
	}

	drainCtx, drainCancel := context.WithCancel(context.Background())
	return &Dispatcher{
		cfg:         cfg,
		maxRetries:  maxRetries,
		subscribers: make(map[string]*subscriber),
		drainCtx:    drainCtx,
		drainCancel: drainCancel,
	}
}

// Subscribe registers (or replaces) a subscriber with its own bounded queue and
// worker goroutine. If deliver is nil, Config.Deliver is used.
func (d *Dispatcher) Subscribe(pluginID string, deliver DeliverFunc) error {
	if pluginID == "" {
		return errors.New("events: pluginID is required")
	}
	if deliver == nil {
		deliver = d.cfg.Deliver
	}
	if deliver == nil {
		return errors.New("events: deliver function is required")
	}

	var prev *subscriber
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return errors.New("events: dispatcher is closed")
	}
	prev = d.subscribers[pluginID]
	sub := d.newSubscriberLocked(pluginID, deliver)
	d.subscribers[pluginID] = sub
	d.mu.Unlock()

	if prev != nil {
		prev.cancel()
		prev.closeChannel()
		<-prev.done
	}
	return nil
}

// Unsubscribe removes a subscriber, stops its worker, and waits for it to exit.
func (d *Dispatcher) Unsubscribe(pluginID string) {
	d.mu.Lock()
	sub, ok := d.subscribers[pluginID]
	if ok {
		delete(d.subscribers, pluginID)
	}
	d.mu.Unlock()

	if ok {
		sub.cancel()
		sub.closeChannel()
		<-sub.done
	}
}

// Enqueue performs a non-blocking fan-out of ev to each pluginID in subscribers.
// It never touches a database and never blocks the caller if a subscriber's
// bounded buffer is full; full queues drop the event and increment drop counters.
// Returns the number of subscribers that accepted the event into their buffer.
func (d *Dispatcher) Enqueue(ev Event, subscribers []string) int {
	if len(subscribers) == 0 {
		return 0
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = time.Now().UTC()
	}

	accepted := 0
	for _, pluginID := range subscribers {
		sub, closed := d.getOrCreateSubscriber(pluginID)
		if closed {
			d.droppedShutdownTotal.Add(1)
			if d.cfg.OnDrop != nil {
				d.cfg.OnDrop(pluginID, ev, DropReasonShutdown)
			}
			continue
		}
		if sub == nil {
			continue
		}
		if d.tryEnqueueSubscriber(sub, ev) {
			accepted++
		}
	}
	return accepted
}

func (d *Dispatcher) getOrCreateSubscriber(pluginID string) (*subscriber, bool) {
	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		return nil, true
	}
	sub := d.subscribers[pluginID]
	d.mu.RUnlock()
	if sub != nil || d.cfg.Deliver == nil {
		return sub, false
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, true
	}
	if sub = d.subscribers[pluginID]; sub != nil {
		return sub, false
	}
	sub = d.newSubscriberLocked(pluginID, d.cfg.Deliver)
	d.subscribers[pluginID] = sub
	return sub, false
}

func (d *Dispatcher) newSubscriberLocked(pluginID string, deliver DeliverFunc) *subscriber {
	subCtx, cancel := context.WithCancel(d.drainCtx)
	sub := &subscriber{
		pluginID: pluginID,
		deliver:  deliver,
		ch:       make(chan Event, d.cfg.BufferSize),
		ctx:      subCtx,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	d.wg.Add(1)
	go d.runSubscriber(sub)
	return sub
}

func (s *subscriber) closeChannel() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.mu.Unlock()
}

func (d *Dispatcher) tryEnqueueSubscriber(sub *subscriber, ev Event) bool {
	sub.mu.RLock()
	if sub.closed {
		sub.mu.RUnlock()
		d.recordDrop(sub, ev, DropReasonShutdown)
		return false
	}
	select {
	case sub.ch <- ev:
		sub.mu.RUnlock()
		sub.enqueued.Add(1)
		d.enqueuedTotal.Add(1)
		return true
	default:
		sub.mu.RUnlock()
		d.recordDrop(sub, ev, DropReasonQueueFull)
		return false
	}
}

func (d *Dispatcher) runSubscriber(sub *subscriber) {
	defer d.wg.Done()
	defer close(sub.done)

	for ev := range sub.ch {
		if sub.ctx.Err() != nil {
			d.recordDrop(sub, ev, DropReasonShutdown)
			continue
		}
		d.deliverWithRetry(sub, ev)
	}
}

func (d *Dispatcher) deliverWithRetry(sub *subscriber, ev Event) {
	backoff := d.cfg.RetryBackoff
	for attempt := 0; attempt <= d.maxRetries; attempt++ {
		if sub.ctx.Err() != nil {
			d.recordDrop(sub, ev, DropReasonShutdown)
			return
		}

		attemptCtx, cancel := context.WithTimeout(sub.ctx, d.cfg.DeliveryTimeout)
		err := sub.deliver(attemptCtx, sub.pluginID, ev)
		cancel()

		if err == nil {
			sub.delivered.Add(1)
			d.deliveredTotal.Add(1)
			return
		}

		if sub.ctx.Err() != nil {
			d.recordDrop(sub, ev, DropReasonShutdown)
			return
		}

		if attempt == d.maxRetries || !d.cfg.IsRetryable(err) {
			d.recordDrop(sub, ev, DropReasonDeliveryFailed)
			return
		}

		sub.retries.Add(1)
		d.retriesTotal.Add(1)

		timer := time.NewTimer(backoff)
		select {
		case <-timer.C:
		case <-sub.ctx.Done():
			timer.Stop()
			d.recordDrop(sub, ev, DropReasonShutdown)
			return
		}

		backoff *= 2
		if backoff > d.cfg.MaxRetryBackoff {
			backoff = d.cfg.MaxRetryBackoff
		}
	}
}

func (d *Dispatcher) recordDrop(sub *subscriber, ev Event, reason DropReason) {
	switch reason {
	case DropReasonQueueFull:
		sub.droppedFull.Add(1)
		d.droppedFullTotal.Add(1)
	case DropReasonDeliveryFailed:
		sub.droppedFailed.Add(1)
		d.droppedFailedTotal.Add(1)
	case DropReasonShutdown:
		sub.droppedShutdown.Add(1)
		d.droppedShutdownTotal.Add(1)
	}
	if d.cfg.OnDrop != nil {
		d.cfg.OnDrop(sub.pluginID, ev, reason)
	}
}

// Shutdown stops accepting new events and gracefully drains all buffered
// subscriber queues until either every queued event is delivered or ctx expires.
// If ctx expires before draining completes, remaining queued events are dropped
// with DropReasonShutdown, in-flight deliveries are canceled, and ctx.Err() is returned.
func (d *Dispatcher) Shutdown(ctx context.Context) error {
	d.mu.Lock()
	alreadyClosed := d.closed
	d.closed = true
	subs := make([]*subscriber, 0, len(d.subscribers))
	for _, sub := range d.subscribers {
		subs = append(subs, sub)
	}
	d.mu.Unlock()

	if !alreadyClosed {
		for _, sub := range subs {
			sub.closeChannel()
		}
	}

	allDone := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(allDone)
	}()

	select {
	case <-allDone:
		d.drainCancel()
		return nil
	case <-ctx.Done():
		d.drainCancel()
		<-allDone
		return ctx.Err()
	}
}

// DroppedCount returns the total number of dropped events across all reasons.
func (d *Dispatcher) DroppedCount() int64 {
	return d.droppedFullTotal.Load() + d.droppedFailedTotal.Load() + d.droppedShutdownTotal.Load()
}

// Stats returns an aggregate snapshot of dispatcher counters and current queue depth.
func (d *Dispatcher) Stats() Stats {
	d.mu.RLock()
	depth := 0
	for _, sub := range d.subscribers {
		depth += len(sub.ch)
	}
	d.mu.RUnlock()

	full := d.droppedFullTotal.Load()
	failed := d.droppedFailedTotal.Load()
	shutdown := d.droppedShutdownTotal.Load()
	return Stats{
		Enqueued:        d.enqueuedTotal.Load(),
		Delivered:       d.deliveredTotal.Load(),
		Retries:         d.retriesTotal.Load(),
		DroppedTotal:    full + failed + shutdown,
		DroppedFull:     full,
		DroppedFailed:   failed,
		DroppedShutdown: shutdown,
		QueueDepth:      depth,
	}
}

// SubscriberStats returns a counter snapshot for a single subscriber.
func (d *Dispatcher) SubscriberStats(pluginID string) (Stats, bool) {
	d.mu.RLock()
	sub, ok := d.subscribers[pluginID]
	d.mu.RUnlock()
	if !ok {
		return Stats{}, false
	}
	return sub.stats(), true
}
