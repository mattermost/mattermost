// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDrainConnectionsBatchScheduling(t *testing.T) {
	t.Run("30s drain with 300 connections spreads closes evenly", func(t *testing.T) {
		const (
			totalConns = 300
			duration   = 30 * time.Second
		)

		conns := make([]int, totalConns)
		for i := range conns {
			conns[i] = i
		}

		var elapsed time.Duration
		closesPerSecond := make(map[int]int)
		var closed []int

		sleepFn := func(_ context.Context, d time.Duration) bool {
			elapsed += d
			return true
		}
		closeFn := func(id int) {
			sec := int(elapsed / time.Second)
			closesPerSecond[sec]++
			closed = append(closed, id)
		}

		drainConnections(context.Background(), conns, duration, sleepFn, closeFn)

		require.Len(t, closed, totalConns)
		maxAllowed := 2 * totalConns / int(duration/time.Second)
		for sec, count := range closesPerSecond {
			assert.LessOrEqual(t, count, maxAllowed, "second %d exceeded max closes per second", sec)
		}
		assert.Equal(t, 30, len(closesPerSecond))
	})

	t.Run("fewer connections than seconds uses one batch per connection", func(t *testing.T) {
		conns := []int{1, 2, 3, 4, 5}
		var sleeps []time.Duration
		var closed []int

		drainConnections(
			context.Background(),
			conns,
			30*time.Second,
			func(_ context.Context, d time.Duration) bool {
				sleeps = append(sleeps, d)
				return true
			},
			func(id int) {
				closed = append(closed, id)
			},
		)

		assert.Equal(t, conns, closed)
		assert.Equal(t, []time.Duration{
			6 * time.Second,
			6 * time.Second,
			6 * time.Second,
			6 * time.Second,
		}, sleeps)
	})

	t.Run("zero duration closes all immediately without sleeping", func(t *testing.T) {
		conns := []int{1, 2, 3}
		sleepCalls := 0
		var closed []int

		drainConnections(
			context.Background(),
			conns,
			0,
			func(_ context.Context, _ time.Duration) bool {
				sleepCalls++
				return true
			},
			func(id int) {
				closed = append(closed, id)
			},
		)

		assert.Equal(t, conns, closed)
		assert.Equal(t, 0, sleepCalls)
	})

	t.Run("context cancellation aborts drain early", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		conns := make([]int, 30)
		for i := range conns {
			conns[i] = i
		}

		var closed []int
		sleepCalls := 0

		drainConnections(
			ctx,
			conns,
			30*time.Second,
			func(_ context.Context, _ time.Duration) bool {
				sleepCalls++
				if sleepCalls == 2 {
					cancel()
					return false
				}
				return true
			},
			func(id int) {
				closed = append(closed, id)
			},
		)

		assert.Less(t, len(closed), len(conns))
		assert.Equal(t, 2, sleepCalls)
	})
}
