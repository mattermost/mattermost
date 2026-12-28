// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type queuedDelivery struct {
	delivery *model.EventDelivery
	// matched are the subscriptions as they were when the delivery was queued.
	matched []*model.EventSubscription
	// size is the encoded payload size, charged against the queue's byte cap.
	size       int
	enqueuedAt time.Time
	// causeID is the ID in the delivery's cause claims.
	causeID string
}

// Reasons a delivery is dropped, as reported to metrics.
const (
	dropQueueFull  = "queue_full"
	dropQueueBytes = "queue_bytes"
	dropStuck      = "stuck"
)

// startingPollInterval is how often a worker checks whether its plugin has finished OnActivate.
// It also paces a worker that is paused because too many of the subscriber's calls are stuck.
const startingPollInterval = 50 * time.Millisecond

// queueOptions are the effective, clamped options of one subscriber's queue.
type queueOptions struct {
	size    int
	workers int
}

// queue holds one subscriber's pending deliveries, capped by count and by encoded bytes. Its
// workers deliver in order, and in parallel when there is more than one.
type queue struct {
	pluginID string
	opts     queueOptions
	ch       chan *queuedDelivery
	stop     chan struct{}
	stopOnce sync.Once
	// enqMu is read-locked by producers across the stop check and the send, and write-locked by
	// close, so nothing is queued after close drains the channel.
	enqMu sync.RWMutex
	// workersDone closes when the workers exit; done closes once their OnEvent calls return too.
	workersDone chan struct{}
	done        chan struct{}

	maxBytes int64
	bytes    atomic.Int64
	// stuck counts OnEvent calls that are past their timeout and have not returned.
	stuck    atomic.Int64
	maxStuck int64
	// calls tracks every OnEvent call until it returns, so done waits for timed-out calls too.
	calls sync.WaitGroup

	metrics Metrics
	// gaugeMu orders gauge writes with each other and with close, so the last write carries the
	// latest value and none lands after close.
	gaugeMu sync.Mutex
}

// newQueue starts the workers. If prevDone is set, they wait for it to close first, so a plugin
// never has deliveries from two queues in progress at once, even across re-subscription.
func newQueue(pluginID string, opts queueOptions, limits Limits, metrics Metrics, prevDone <-chan struct{}, handle func(q *queue, qd *queuedDelivery)) *queue {
	q := &queue{
		pluginID:    pluginID,
		opts:        opts,
		ch:          make(chan *queuedDelivery, opts.size),
		stop:        make(chan struct{}),
		workersDone: make(chan struct{}),
		done:        make(chan struct{}),
		maxBytes:    limits.MaxQueueBytes,
		maxStuck:    int64(limits.MaxStuckCalls) * int64(opts.workers),
		metrics:     metrics,
	}
	q.reportDepth()
	go q.run(prevDone, handle)
	return q
}

func (q *queue) run(prevDone <-chan struct{}, handle func(q *queue, qd *queuedDelivery)) {
	defer close(q.done)
	if prevDone != nil {
		select {
		case <-prevDone:
		case <-q.stop:
			// A queue created after this one waits on done, so done must not close before the
			// predecessor's delivery finishes.
			<-prevDone
			close(q.workersDone)
			return
		}
	}
	var wg sync.WaitGroup
	for range q.opts.workers {
		wg.Go(func() { q.work(handle) })
	}
	wg.Wait()
	close(q.workersDone)
	q.calls.Wait()
}

func (q *queue) work(handle func(q *queue, qd *queuedDelivery)) {
	for {
		if !q.waitUntilNotStuck() {
			return
		}
		select {
		case <-q.stop:
			return
		case qd := <-q.ch:
			q.bytes.Add(-int64(qd.size))
			select {
			case <-q.stop:
				return
			default:
			}
			q.reportDepth()
			handle(q, qd)
		}
	}
}

// waitUntilNotStuck holds a worker while the subscriber has too many calls past their timeout.
// It returns false if the queue is closed meanwhile.
func (q *queue) waitUntilNotStuck() bool {
	if q.stuck.Load() < q.maxStuck {
		return true
	}
	ticker := time.NewTicker(startingPollInterval)
	defer ticker.Stop()
	for q.stuck.Load() >= q.maxStuck {
		select {
		case <-q.stop:
			return false
		case <-ticker.C:
		}
	}
	return true
}

// isStuck reports whether the workers are paused by stuck calls.
func (q *queue) isStuck() bool {
	return q.stuck.Load() >= q.maxStuck
}

// tryEnqueue adds the delivery without blocking. It returns "" on success, or the reason there
// was no room. A closed queue accepts nothing.
func (q *queue) tryEnqueue(qd *queuedDelivery) string {
	q.enqMu.RLock()
	defer q.enqMu.RUnlock()
	select {
	case <-q.stop:
		return dropQueueFull
	default:
	}
	if q.bytes.Add(int64(qd.size)) > q.maxBytes {
		q.bytes.Add(-int64(qd.size))
		return dropQueueBytes
	}
	select {
	case q.ch <- qd:
		q.reportDepth()
		return ""
	default:
		q.bytes.Add(-int64(qd.size))
		return dropQueueFull
	}
}

// reportGauge runs set unless the queue is closed. A closed queue stops reporting, so it can't
// overwrite the gauge of the queue that replaced it, or recreate one that was reset.
func (q *queue) reportGauge(set func()) {
	q.gaugeMu.Lock()
	defer q.gaugeMu.Unlock()
	select {
	case <-q.stop:
	default:
		set()
	}
}

func (q *queue) reportDepth() {
	q.reportGauge(func() { q.metrics.SetPluginEventQueueDepth(q.pluginID, len(q.ch)) })
}

// addStuck changes the number of stuck calls and reports it.
func (q *queue) addStuck(delta int64) {
	q.stuck.Add(delta)
	q.reportGauge(func() { q.metrics.SetPluginEventStuckCalls(q.pluginID, int(q.stuck.Load())) })
}

// enqueue reports whether the delivery was queued.
func (q *queue) enqueue(qd *queuedDelivery) bool {
	return q.tryEnqueue(qd) == ""
}

// close stops the worker and releases pending deliveries and their byte budget. It doesn't wait
// for a delivery in progress, which may be the subscriber's own call back into the bus; a queue
// created after it waits instead.
func (q *queue) close() {
	q.stopOnce.Do(func() {
		// Same lock order as tryEnqueue, which reports the depth while holding enqMu.
		q.enqMu.Lock()
		q.gaugeMu.Lock()
		close(q.stop)
		q.gaugeMu.Unlock()
		q.enqMu.Unlock()
		q.drain()
	})
}

func (q *queue) drain() {
	for {
		select {
		case qd := <-q.ch:
			q.bytes.Add(-int64(qd.size))
		default:
			return
		}
	}
}

// waitUntilStarted holds the worker while the plugin's OnActivate is still running, since its
// hooks can't be called until then. It returns false if the queue is closed meanwhile.
func (b *Bus) waitUntilStarted(q *queue) bool {
	if !b.hooks.IsStarting(q.pluginID) {
		return true
	}
	ticker := time.NewTicker(startingPollInterval)
	defer ticker.Stop()
	for b.hooks.IsStarting(q.pluginID) {
		select {
		case <-q.stop:
			return false
		case <-ticker.C:
		}
	}
	return true
}

// deliver runs on the subscriber's worker.
func (b *Bus) deliver(q *queue, qd *queuedDelivery) {
	pluginID := q.pluginID
	d := *qd.delivery
	logFields := []mlog.Field{
		mlog.String("subscriber", pluginID),
		mlog.String("event", d.Event),
		mlog.String("delivery_id", d.ID),
	}

	if !b.waitUntilStarted(q) {
		b.logger.LogM(mlog.MlvlPluginEventBusDebug, "Dropped event delivery because the subscriber stopped while starting", logFields...)
		return
	}

	if !b.isEnabled() {
		b.logger.LogM(mlog.MlvlPluginEventBusDebug, "Dropped event delivery because the event bus is disabled", logFields...)
		return
	}

	d.SubscriptionIDs = b.subs.current(pluginID, qd.matched)
	if len(d.SubscriptionIDs) == 0 {
		b.logger.LogM(mlog.MlvlPluginEventBusDebug, "Dropped event delivery because its subscriptions were removed", logFields...)
		return
	}

	if !b.hooks.IsActive(pluginID) {
		b.logger.LogM(mlog.MlvlPluginEventBusDebug, "Dropped event delivery because the subscriber is not active", logFields...)
		return
	}

	b.metrics.IncrementPluginEventDelivery(pluginID, d.Event)
	if !qd.enqueuedAt.IsZero() {
		b.metrics.ObservePluginEventQueueWait(pluginID, time.Since(qd.enqueuedAt).Seconds())
	}
	tracing := b.tracing()
	if tracing {
		b.trace("Delivering plugin event", append(logFields,
			mlog.String("trace_id", d.TraceID),
			mlog.Int("hop", d.Hop),
			mlog.Array("subscription_ids", d.SubscriptionIDs),
		)...)
	}

	start := time.Now()
	err := b.callOnEvent(q, &d, qd.causeID)
	if d.EmittedAt > 0 {
		b.metrics.ObservePluginEventDeliveryLatency(pluginID, time.Since(time.UnixMilli(d.EmittedAt)).Seconds())
	}
	if err != nil {
		b.logger.LogM(mlog.MlvlPluginEventBusWarn, "Failed to deliver event", append(logFields, mlog.Err(err))...)
		return
	}
	if tracing {
		b.trace("Delivered plugin event", append(logFields,
			mlog.String("trace_id", d.TraceID),
			mlog.Duration("duration", time.Since(start)),
		)...)
	}
}

// callOnEvent calls OnEvent and waits for it up to the delivery timeout. Plugin RPC calls can't
// be cancelled, so after the timeout the call keeps running and counts as stuck until it returns.
// The delivery counts as being handled until OnEvent returns, timed out or not.
func (b *Bus) callOnEvent(q *queue, d *model.EventDelivery, causeID string) error {
	result := make(chan error, 1)
	b.handling.add(causeID, 1)
	q.calls.Go(func() {
		defer b.handling.add(causeID, -1)
		result <- b.hooks.OnEvent(q.pluginID, d)
	})

	timer := time.NewTimer(b.limits.DeliveryTimeout)
	defer timer.Stop()
	select {
	case err := <-result:
		return err
	case <-timer.C:
		q.addStuck(1)
		b.metrics.IncrementPluginEventTimeout(q.pluginID, d.Event)
		go func() {
			if err := <-result; err != nil {
				b.logger.LogM(mlog.MlvlPluginEventBusDebug, "Timed-out OnEvent call returned an error", mlog.String("subscriber", q.pluginID), mlog.Err(err))
			}
			q.addStuck(-1)
		}()
		return fmt.Errorf("OnEvent did not return within %s", b.limits.DeliveryTimeout)
	}
}
