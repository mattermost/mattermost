// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package hashers

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/channels/app/password/phcparser"
)

// holdSlots fills every slot of l until the returned function is called.
func holdSlots(t *testing.T, l limiter) (release func()) {
	t.Helper()

	done := make(chan struct{})
	var wg sync.WaitGroup
	for range cap(l) {
		started := make(chan struct{})
		wg.Go(func() {
			_ = l.run(context.Background(), 0, func() {
				close(started)
				<-done
			})
		})
		<-started
	}

	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			wg.Wait()
		})
	}
	t.Cleanup(release)
	return release
}

func TestLimiter(t *testing.T) {
	t.Run("runs while a slot is free", func(t *testing.T) {
		l := make(limiter, 1)

		for range 3 {
			ran := false
			require.NoError(t, l.run(context.Background(), time.Second, func() { ran = true }))
			require.True(t, ran)
		}
	})

	t.Run("runs while a slot is free even if the context is done", func(t *testing.T) {
		l := make(limiter, 1)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		ran := false
		require.NoError(t, l.run(ctx, time.Second, func() { ran = true }))
		require.True(t, ran)
	})

	t.Run("waits for a slot when every slot is in use", func(t *testing.T) {
		l := make(limiter, 1)
		release := holdSlots(t, l)

		done := make(chan error, 1)
		go func() {
			done <- l.run(context.Background(), 0, func() {})
		}()

		select {
		case err := <-done:
			require.Failf(t, "ran while every slot was in use", "err: %v", err)
		case <-time.After(50 * time.Millisecond):
		}

		release()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			require.Fail(t, "did not run once a slot was free")
		}
	})

	t.Run("gives up without running when the context is done while waiting", func(t *testing.T) {
		l := make(limiter, 1)
		holdSlots(t, l)

		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(20*time.Millisecond, cancel)

		ran := false
		err := l.run(ctx, time.Minute, func() { ran = true })
		require.ErrorIs(t, err, ErrBusy)
		require.ErrorIs(t, err, context.Canceled)
		require.False(t, ran)
	})

	t.Run("gives up without running when the wait is too long", func(t *testing.T) {
		l := make(limiter, 1)
		holdSlots(t, l)

		start := time.Now()
		ran := false
		err := l.run(context.Background(), 50*time.Millisecond, func() { ran = true })
		require.ErrorIs(t, err, ErrBusy)
		require.False(t, ran)
		require.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond)
	})

	t.Run("runs every call without exceeding its capacity", func(t *testing.T) {
		const capacity = 3
		l := make(limiter, capacity)

		var mu sync.Mutex
		var running, peak, ran int
		var wg sync.WaitGroup
		for range 50 {
			wg.Go(func() {
				err := l.run(context.Background(), 0, func() {
					mu.Lock()
					running++
					ran++
					peak = max(peak, running)
					mu.Unlock()

					time.Sleep(time.Millisecond)

					mu.Lock()
					running--
					mu.Unlock()
				})
				assert.NoError(t, err)
			})
		}
		wg.Wait()

		require.LessOrEqual(t, peak, capacity)
		require.Equal(t, 50, ran)
	})
}

func TestSlots(t *testing.T) {
	require.Equal(t, max(2, runtime.NumCPU()/2), cap(slots))
}

func TestRunWithRequestContext(t *testing.T) {
	t.Run("stops waiting when the request's context is done", func(t *testing.T) {
		holdSlots(t, slots)

		reqCtx, cancelReq := context.WithCancel(context.Background())
		time.AfterFunc(20*time.Millisecond, cancelReq)
		ctx := WithRequestContext(context.Background(), reqCtx)

		ran := false
		err := Run(ctx, func() { ran = true })
		require.ErrorIs(t, err, ErrBusy)
		require.ErrorIs(t, err, context.Canceled)
		require.False(t, ran)
	})

	t.Run("hashes with the latest hasher", func(t *testing.T) {
		ctx := WithRequestContext(context.Background(), context.Background())

		hash, err := LatestHasherContext(ctx).Hash("password")
		require.NoError(t, err)

		phc, err := phcparser.New(strings.NewReader(hash)).Parse()
		require.NoError(t, err)
		require.True(t, GetLatestHasher().IsPHCValid(phc))
		require.NoError(t, CompareHashAndPassword(phc, "password"))
	})

	t.Run("does not hash when the request is gone while waiting", func(t *testing.T) {
		holdSlots(t, slots)

		reqCtx, cancelReq := context.WithCancel(context.Background())
		time.AfterFunc(20*time.Millisecond, cancelReq)

		hash, err := HashContext(WithRequestContext(context.Background(), reqCtx), "password")
		require.ErrorIs(t, err, ErrBusy)
		require.Empty(t, hash)
	})
}
