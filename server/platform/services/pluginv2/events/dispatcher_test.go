// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package events

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDispatcher_FanOutFIFOAndEmptySubscribers(t *testing.T) {
	var mu sync.Mutex
	received := map[string][]string{}

	d := NewDispatcher(Config{
		BufferSize: 32,
		Deliver: func(_ context.Context, pluginID string, ev Event) error {
			mu.Lock()
			received[pluginID] = append(received[pluginID], ev.ID)
			mu.Unlock()
			return nil
		},
	})

	// Zero subscribers -> zero enqueues, zero work.
	require.Equal(t, 0, d.Enqueue(Event{ID: "ev-empty", EventType: "post_created"}, nil))
	require.Equal(t, 0, d.Enqueue(Event{ID: "ev-empty-2", EventType: "post_created"}, []string{}))

	subs := []string{"com.plug.a", "com.plug.b"}
	for i := 0; i < 10; i++ {
		n := d.Enqueue(Event{
			ID:          fmt.Sprintf("ev-%d", i),
			EventType:   "post_created",
			OrderingKey: "ch-1",
			PayloadJSON: []byte(`{"ok":true}`),
		}, subs)
		require.Equal(t, 2, n)
	}

	require.NoError(t, d.Shutdown(context.Background()))

	expected := make([]string, 10)
	for i := 0; i < 10; i++ {
		expected[i] = fmt.Sprintf("ev-%d", i)
	}
	require.Equal(t, expected, received["com.plug.a"])
	require.Equal(t, expected, received["com.plug.b"])

	st := d.Stats()
	require.Equal(t, int64(20), st.Enqueued)
	require.Equal(t, int64(20), st.Delivered)
	require.Equal(t, int64(0), st.DroppedTotal)
}

func TestDispatcher_NonBlockingDropOnFullBufferAndSubscriberIsolation(t *testing.T) {
	blockSlow := make(chan struct{})
	slowStarted := make(chan struct{}, 1)
	fastAck := make(chan struct{}, 1)
	var fastDelivered atomic.Int64

	var dropMu sync.Mutex
	var dropReasons []DropReason

	d := NewDispatcher(Config{
		BufferSize: 2,
		OnDrop: func(_ string, _ Event, reason DropReason) {
			dropMu.Lock()
			dropReasons = append(dropReasons, reason)
			dropMu.Unlock()
		},
	})

	require.NoError(t, d.Subscribe("com.plug.slow", func(ctx context.Context, _ string, _ Event) error {
		select {
		case slowStarted <- struct{}{}:
		default:
		}
		select {
		case <-blockSlow:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}))
	require.NoError(t, d.Subscribe("com.plug.fast", func(_ context.Context, _ string, _ Event) error {
		fastDelivered.Add(1)
		fastAck <- struct{}{}
		return nil
	}))

	// Kick off 1st event so slow worker is actively blocked in DeliverFunc.
	require.Equal(t, 2, d.Enqueue(Event{ID: "ev-0", EventType: "post_created"}, []string{"com.plug.slow", "com.plug.fast"}))
	<-slowStarted
	<-fastAck

	// Enqueue 5 more events while slow is blocked: slow has buffer=2 so 3 must drop
	// without blocking Enqueue or stalling fast.
	t0 := time.Now()
	for i := 1; i <= 5; i++ {
		d.Enqueue(Event{ID: fmt.Sprintf("ev-%d", i), EventType: "post_created"}, []string{"com.plug.slow", "com.plug.fast"})
		<-fastAck
	}
	require.Less(t, time.Since(t0), 500*time.Millisecond, "Enqueue must never block on a full subscriber buffer")

	close(blockSlow)
	require.NoError(t, d.Shutdown(context.Background()))

	// Fast subscriber received all 6 events unaffected by slow subscriber.
	require.Equal(t, int64(6), fastDelivered.Load())

	slowStats, ok := d.SubscriberStats("com.plug.slow")
	require.True(t, ok)
	require.Equal(t, int64(3), slowStats.Delivered)
	require.Equal(t, int64(3), slowStats.DroppedFull)
	require.Equal(t, int64(3), d.DroppedCount())

	dropMu.Lock()
	require.Len(t, dropReasons, 3)
	for _, r := range dropReasons {
		require.Equal(t, DropReasonQueueFull, r)
	}
	dropMu.Unlock()
}

func TestDispatcher_ShortRetryOnTransientErrors(t *testing.T) {
	var attempts atomic.Int32
	d := NewDispatcher(Config{
		BufferSize:      8,
		MaxRetries:      2,
		RetryBackoff:    5 * time.Millisecond,
		MaxRetryBackoff: 10 * time.Millisecond,
		Deliver: func(_ context.Context, _ string, ev Event) error {
			switch ev.ID {
			case "transient-recover":
				if attempts.Add(1) < 3 {
					return status.Error(codes.Unavailable, "pod restarting")
				}
				return nil
			case "transient-exhaust":
				return fmt.Errorf("transport blip: %w", ErrTransient)
			case "permanent-fail":
				return errors.New("invalid payload")
			default:
				return nil
			}
		},
	})

	require.Equal(t, 1, d.Enqueue(Event{ID: "transient-recover", EventType: "post_created"}, []string{"com.plug.r"}))
	require.Equal(t, 1, d.Enqueue(Event{ID: "transient-exhaust", EventType: "post_created"}, []string{"com.plug.r"}))
	require.Equal(t, 1, d.Enqueue(Event{ID: "permanent-fail", EventType: "post_created"}, []string{"com.plug.r"}))

	require.NoError(t, d.Shutdown(context.Background()))

	st, ok := d.SubscriberStats("com.plug.r")
	require.True(t, ok)
	require.Equal(t, int64(3), st.Enqueued)
	require.Equal(t, int64(1), st.Delivered)
	// transient-recover used 2 retries; transient-exhaust used 2 retries; permanent-fail used 0 retries.
	require.Equal(t, int64(4), st.Retries)
	require.Equal(t, int64(2), st.DroppedFailed)
	require.Equal(t, int64(2), d.DroppedCount())
}

func TestDispatcher_GracefulDrainAndShutdownTimeout(t *testing.T) {
	t.Run("drains buffered events before timeout", func(t *testing.T) {
		var delivered atomic.Int64
		d := NewDispatcher(Config{
			BufferSize: 16,
			Deliver: func(_ context.Context, _ string, _ Event) error {
				time.Sleep(5 * time.Millisecond)
				delivered.Add(1)
				return nil
			},
		})
		for i := 0; i < 5; i++ {
			require.Equal(t, 1, d.Enqueue(Event{ID: fmt.Sprintf("drain-%d", i)}, []string{"com.plug.d"}))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		require.NoError(t, d.Shutdown(ctx))
		require.Equal(t, int64(5), delivered.Load())

		// Late enqueue after shutdown drops safely without panic.
		require.Equal(t, 0, d.Enqueue(Event{ID: "late"}, []string{"com.plug.d"}))
		require.Equal(t, int64(1), d.Stats().DroppedShutdown)
	})

	t.Run("cancels in-flight and drops queued events on shutdown timeout", func(t *testing.T) {
		started := make(chan struct{}, 1)
		d := NewDispatcher(Config{
			BufferSize: 8,
			Deliver: func(ctx context.Context, _ string, _ Event) error {
				select {
				case started <- struct{}{}:
				default:
				}
				<-ctx.Done()
				return ctx.Err()
			},
		})
		for i := 0; i < 4; i++ {
			require.Equal(t, 1, d.Enqueue(Event{ID: fmt.Sprintf("stuck-%d", i)}, []string{"com.plug.stuck"}))
		}
		<-started

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		err := d.Shutdown(ctx)
		require.ErrorIs(t, err, context.DeadlineExceeded)

		st := d.Stats()
		require.Equal(t, int64(0), st.Delivered)
		require.Equal(t, int64(4), st.DroppedShutdown)
	})
}

func TestDispatcher_ConcurrentEnqueueUnsubscribeAndShutdown(t *testing.T) {
	d := NewDispatcher(Config{
		BufferSize: 64,
		Deliver: func(_ context.Context, _ string, _ Event) error {
			return nil
		},
	})

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				d.Enqueue(Event{ID: fmt.Sprintf("g%d-%d", id, i), EventType: "post_created"}, []string{"com.plug.x", "com.plug.y"})
			}
		}(g)
	}

	time.Sleep(2 * time.Millisecond)
	d.Unsubscribe("com.plug.y")
	wg.Wait()

	require.NoError(t, d.Shutdown(context.Background()))
	// Calling Shutdown a second time is idempotent.
	require.NoError(t, d.Shutdown(context.Background()))
}
