// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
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

type drainClusterMock struct {
	testlib.FakeClusterInterface
	id         string
	infos      []*model.ClusterInfo
	infosErr   error
	countBlock chan struct{}
	counts     map[string]int
}

func (c *drainClusterMock) GetClusterId() string {
	return c.id
}

func (c *drainClusterMock) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, c.infosErr
}

func (c *drainClusterMock) WebConnCountForUser(userID string) (int, *model.AppError) {
	if c.countBlock != nil {
		<-c.countBlock
	}
	return c.counts[userID], nil
}

func TestHasOtherLiveClusterNodes(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	tests := []struct {
		name    string
		cluster *drainClusterMock
		want    bool
	}{
		{
			name:    "nil cluster",
			cluster: nil,
			want:    false,
		},
		{
			name: "single node cluster",
			cluster: &drainClusterMock{
				id:    "node-1",
				infos: []*model.ClusterInfo{{Id: "node-1", IPAddress: "10.0.0.1"}},
			},
			want: false,
		},
		{
			name: "two node cluster",
			cluster: &drainClusterMock{
				id: "node-1",
				infos: []*model.ClusterInfo{
					{Id: "node-1", IPAddress: "10.0.0.1"},
					{Id: "node-2", IPAddress: "10.0.0.2"},
				},
			},
			want: true,
		},
		{
			name: "error getting cluster infos assumes other nodes live",
			cluster: &drainClusterMock{
				id:       "node-1",
				infosErr: errors.New("gossip unavailable"),
			},
			want: true,
		},
		{
			name: "peer without IP is ignored",
			cluster: &drainClusterMock{
				id: "node-1",
				infos: []*model.ClusterInfo{
					{Id: "node-1", IPAddress: "10.0.0.1"},
					{Id: "node-2", IPAddress: ""},
				},
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ps := &PlatformService{logger: logger}
			if tc.cluster != nil {
				ps.clusterIFace = tc.cluster
			}
			assert.Equal(t, tc.want, ps.HasOtherLiveClusterNodes())
		})
	}
}

func TestReconcileStoppedUserStatusesRespectsContext(t *testing.T) {
	mainHelper.Parallel(t)

	block := make(chan struct{})
	t.Cleanup(func() { close(block) })

	cluster := &drainClusterMock{
		id: "node-1",
		infos: []*model.ClusterInfo{
			{Id: "node-1", IPAddress: "10.0.0.1"},
			{Id: "node-2", IPAddress: "10.0.0.2"},
		},
		countBlock: block,
		counts:     map[string]int{},
	}
	th := SetupWithCluster(t, cluster).InitBasic(t)

	wsServer := httptest.NewServer(dummyWebsocketHandler(t))
	defer wsServer.Close()

	session, err := th.Service.CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc := registerDummyWebConn(t, th, wsServer.Listener.Addr(), session)
	defer wc.Close()

	require.Eventually(t, func() bool {
		return th.Service.WebConnCountForUser(th.BasicUser.Id) == 1
	}, 5*time.Second, 10*time.Millisecond)

	th.Service.HubStopWithDeferOffline(true)

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	start := time.Now()
	th.Service.ReconcileStoppedUserStatuses(ctx)
	elapsed := time.Since(start)

	assert.Less(t, elapsed, time.Second, "ReconcileStoppedUserStatuses must abort when context expires")
}
