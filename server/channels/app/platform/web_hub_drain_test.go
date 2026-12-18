// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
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

		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		now := base
		closesPerSecond := make(map[int]int)
		var closed []int

		nowFn := func() time.Time { return now }
		sleepFn := func(_ context.Context, d time.Duration) bool {
			now = now.Add(d)
			return true
		}
		closeFn := func(id int) {
			sec := int(now.Sub(base) / time.Second)
			closesPerSecond[sec]++
			closed = append(closed, id)
		}

		drainConnections(context.Background(), conns, duration, nowFn, sleepFn, closeFn)

		require.Len(t, closed, totalConns)
		maxAllowed := 2 * totalConns / int(duration/time.Second)
		for sec, count := range closesPerSecond {
			assert.LessOrEqual(t, count, maxAllowed, "second %d exceeded max closes per second", sec)
		}
		assert.Equal(t, 30, len(closesPerSecond))
	})

	t.Run("fewer connections than seconds uses one batch per connection", func(t *testing.T) {
		conns := []int{1, 2, 3, 4, 5}
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		var sleeps []time.Duration
		var closed []int

		drainConnections(
			context.Background(),
			conns,
			30*time.Second,
			func() time.Time { return now },
			func(_ context.Context, d time.Duration) bool {
				sleeps = append(sleeps, d)
				now = now.Add(d)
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
			time.Now,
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

	t.Run("context cancellation aborts drain mid-batch", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		conns := make([]int, 10)
		for i := range conns {
			conns[i] = i
		}

		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		var closed []int

		drainConnections(
			ctx,
			conns,
			time.Second,
			func() time.Time { return now },
			func(_ context.Context, d time.Duration) bool {
				now = now.Add(d)
				return true
			},
			func(id int) {
				closed = append(closed, id)
				if len(closed) == 3 {
					cancel()
				}
			},
		)

		assert.Len(t, closed, 3)
	})
}

type countingWebConnCluster struct {
	testlib.FakeClusterInterface
	webConnCountCalls atomic.Int32
}

func (c *countingWebConnCluster) WebConnCountForUser(_ string) (int, *model.AppError) {
	c.webConnCountCalls.Add(1)
	return 0, nil
}

func TestHubUnregisterWhileDrainingSkipsClusterAndOffline(t *testing.T) {
	mainHelper.Parallel(t)

	cluster := &countingWebConnCluster{}
	th := SetupWithCluster(t, cluster).InitBasic(t)

	wsServer := httptest.NewServer(dummyWebsocketHandler(t))
	defer wsServer.Close()

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	t.Run("skips WebConnCountForUser and SetStatusOffline while draining", func(t *testing.T) {
		th.Service.SetStatusOnline(th.BasicUser.Id, false)
		status, appErr := th.Service.GetStatus(th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.StatusOnline, status.Status)

		wc := registerDummyWebConn(t, th, wsServer.Listener.Addr(), session)

		require.Eventually(t, func() bool {
			return th.Service.WebConnCountForUser(th.BasicUser.Id) == 1
		}, 5*time.Second, 10*time.Millisecond)

		th.Service.SetDraining(true)
		t.Cleanup(func() {
			th.Service.SetDraining(false)
		})

		// Close the connection so Pump stops writePump and unregisters from the hub.
		wc.Close()
		require.Eventually(t, func() bool {
			return !wc.Active.Load()
		}, 5*time.Second, 10*time.Millisecond)

		// Give any async unregister work a chance to run if the draining guard failed.
		assert.Never(t, func() bool {
			return cluster.webConnCountCalls.Load() > 0
		}, 200*time.Millisecond, 10*time.Millisecond, "WebConnCountForUser must not be called while draining")

		status, appErr = th.Service.GetStatus(th.BasicUser.Id)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOnline, status.Status, "user status must not be set offline while draining")

		// The unregistered connection must remain inactive and resumable via CheckConn.
		hub := th.Service.GetHubForUserId(th.BasicUser.Id)
		require.NotNil(t, hub)
		res, active := hub.CheckConn(th.BasicUser.Id, wc.GetConnectionID())
		assert.False(t, active)
		assert.NotNil(t, res)
	})

	t.Run("calls WebConnCountForUser when not draining", func(t *testing.T) {
		th.Service.SetDraining(false)
		cluster.webConnCountCalls.Store(0)

		wc := registerDummyWebConn(t, th, wsServer.Listener.Addr(), session)

		require.Eventually(t, func() bool {
			return th.Service.WebConnCountForUser(th.BasicUser.Id) == 1
		}, 5*time.Second, 10*time.Millisecond)

		wc.Close()
		require.Eventually(t, func() bool {
			return cluster.webConnCountCalls.Load() == 1
		}, 5*time.Second, 10*time.Millisecond, "WebConnCountForUser should be called when not draining")
	})
}
