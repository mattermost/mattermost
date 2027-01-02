// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

type statusClusterMock struct {
	*testlib.FakeClusterInterface
	mu          sync.Mutex
	id          string
	myInfo      *model.ClusterInfo
	infos       []*model.ClusterInfo
	infosErr    error
	counts      map[string]int
	countErr    map[string]*model.AppError
	countBlock  map[string]chan struct{}
	countCalled map[string]int
}

func (c *statusClusterMock) GetClusterId() string {
	return c.id
}

func (c *statusClusterMock) GetMyClusterInfo() *model.ClusterInfo {
	if c.myInfo != nil {
		return c.myInfo
	}
	if c.id == "" {
		return nil
	}
	return &model.ClusterInfo{Id: c.id, Hostname: "local-host", IPAddress: "10.0.0.1"}
}

func (c *statusClusterMock) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, c.infosErr
}

func (c *statusClusterMock) WebConnCountForUser(userID string) (int, *model.AppError) {
	c.mu.Lock()
	if c.countCalled != nil {
		c.countCalled[userID]++
	}
	ch := c.countBlock[userID]
	err, hasErr := c.countErr[userID]
	cnt := c.counts[userID]
	c.mu.Unlock()

	if ch != nil {
		<-ch
	}
	if hasErr {
		return 0, err
	}
	return cnt, nil
}

func (c *statusClusterMock) getCountCalled(userID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.countCalled[userID]
}

func startLocalTCPListener(t *testing.T) (string, int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ln.Close()
	})
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	return host, int32(port)
}

func getUnusedLocalTCPPort(t *testing.T) (string, int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	require.NoError(t, ln.Close())
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	return host, int32(port)
}

func TestHasOtherLiveClusterNodes(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)

	tests := []struct {
		name    string
		cluster *statusClusterMock
		want    bool
	}{
		{
			name:    "nil cluster",
			cluster: nil,
			want:    false,
		},
		{
			name: "single node cluster",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "node-1",
				infos:                []*model.ClusterInfo{{Id: "node-1", IPAddress: "10.0.0.1"}},
			},
			want: false,
		},
		{
			name: "two node cluster",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "node-1",
				infos: []*model.ClusterInfo{
					{Id: "node-1", IPAddress: "10.0.0.1"},
					{Id: "node-2", IPAddress: "10.0.0.2"},
				},
			},
			want: true,
		},
		{
			name: "error getting cluster infos assumes other nodes live",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "node-1",
				infosErr:             errors.New("gossip unavailable"),
			},
			want: true,
		},
		{
			name: "database-only peer registration is ignored",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "node-1",
				infos: []*model.ClusterInfo{
					{Id: "node-1", IPAddress: "10.0.0.1"},
					{Id: "node-2", IPAddress: ""},
				},
			},
			want: false,
		},
		{
			name: "empty cluster id with single node",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "",
				infos:                []*model.ClusterInfo{{Id: "", IPAddress: "10.0.0.1"}},
			},
			want: false,
		},
		{
			name: "empty cluster id with two nodes",
			cluster: &statusClusterMock{
				FakeClusterInterface: &testlib.FakeClusterInterface{},
				id:                   "",
				infos:                []*model.ClusterInfo{{Id: "", IPAddress: "10.0.0.1"}, {Id: "", IPAddress: "10.0.0.2"}},
			},
			want: true,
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

func TestShouldSkipStatusResetOnStart(t *testing.T) {
	t.Run("fresh peer row plus TCP reachable skips reset", func(t *testing.T) {
		peerHost, peerPort := startLocalTCPListener(t)
		clusterName := "test-cluster-" + model.NewId()

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			myInfo:               &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
			infos:                []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"}},
		}
		th := SetupWithCluster(t, cluster)
		th.Service.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Service.Store.ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  peerPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		assert.True(t, th.Service.ShouldSkipStatusResetOnStart(context.Background()))
	})

	t.Run("fresh peer row with unreachable TCP port does not skip reset", func(t *testing.T) {
		peerHost, closedPort := getUnusedLocalTCPPort(t)
		clusterName := "test-cluster-" + model.NewId()

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			myInfo:               &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
			infos:                []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"}},
		}
		th := SetupWithCluster(t, cluster)
		th.Service.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Service.Store.ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  closedPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		assert.False(t, th.Service.ShouldSkipStatusResetOnStart(context.Background()))
	})

	t.Run("stale peer row does not skip reset", func(t *testing.T) {
		peerHost, peerPort := startLocalTCPListener(t)
		clusterName := "test-cluster-" + model.NewId()

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			myInfo:               &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
			infos:                []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"}},
		}
		th := SetupWithCluster(t, cluster)
		th.Service.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		staleAt := model.GetMillis() - (ClusterDiscoveryFreshWindow + time.Minute).Milliseconds()
		require.NoError(t, th.Service.Store.ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  peerPort,
			CreateAt:    staleAt,
			LastPingAt:  staleAt,
		}))

		assert.False(t, th.Service.ShouldSkipStatusResetOnStart(context.Background()))
	})

	t.Run("self row is ignored by hostname/IP even with different row.Id", func(t *testing.T) {
		selfHost, selfPort := startLocalTCPListener(t)
		clusterName := "test-cluster-" + model.NewId()

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			myInfo:               &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: selfHost},
			infos:                []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: selfHost}},
		}
		th := SetupWithCluster(t, cluster)
		th.Service.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Service.Store.ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(), // distinct from myInfo.Id
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    selfHost,
			GossipPort:  selfPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		assert.False(t, th.Service.ShouldSkipStatusResetOnStart(context.Background()))
	})

	t.Run("empty ClusterNodeID always runs reset", func(t *testing.T) {
		peerHost, peerPort := startLocalTCPListener(t)
		clusterName := "test-cluster-" + model.NewId()

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "",
			myInfo:               nil,
			infos: []*model.ClusterInfo{
				{Id: "node-1", IPAddress: "10.0.0.1"},
				{Id: "node-2", IPAddress: "10.0.0.2"},
			},
		}
		th := SetupWithCluster(t, cluster)
		th.Service.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Service.Store.ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  peerPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		assert.False(t, th.Service.ShouldSkipStatusResetOnStart(context.Background()))
	})
}

func TestHubStopClusterStatusReconciliation(t *testing.T) {
	srv := httptest.NewServer(dummyWebsocketHandler(t))
	defer srv.Close()

	t.Run("multi-node defers offline until reconciliation", func(t *testing.T) {
		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			infos: []*model.ClusterInfo{
				{Id: "node-1", IPAddress: "10.0.0.1"},
				{Id: "node-2", IPAddress: "10.0.0.2"},
			},
			counts:   map[string]int{},
			countErr: map[string]*model.AppError{},
		}

		th := SetupWithCluster(t, cluster).InitBasic(t)

		userReconnected := th.BasicUser.Id
		userDisconnected := th.BasicUser2.Id
		userClusterErr := model.NewId()

		cluster.counts[userReconnected] = 1
		cluster.counts[userDisconnected] = 0
		cluster.countErr[userClusterErr] = model.NewAppError("test", "test.err", nil, "", http.StatusInternalServerError)

		s1, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userReconnected})
		require.NoError(t, err)
		s2, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userDisconnected})
		require.NoError(t, err)
		s3, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userClusterErr})
		require.NoError(t, err)

		wc1 := registerDummyWebConn(t, th, srv.Listener.Addr(), s1)
		wc2 := registerDummyWebConn(t, th, srv.Listener.Addr(), s2)
		wc3 := registerDummyWebConn(t, th, srv.Listener.Addr(), s3)
		defer wc1.Close()
		defer wc2.Close()
		defer wc3.Close()

		th.Service.SetStatusOnline(userReconnected, false)
		th.Service.SetStatusOnline(userDisconnected, false)
		th.Service.SetStatusOnline(userClusterErr, false)

		// HubStop should NOT mark any user offline when other cluster nodes are live.
		th.Service.HubStop()
		stoppedAt := time.Now()

		// Calling HubStop a second time must be a safe no-op.
		th.Service.HubStop()

		for _, uid := range []string{userReconnected, userDisconnected, userClusterErr} {
			st, appErr := th.Service.GetStatus(uid)
			require.Nil(t, appErr)
			assert.Equal(t, model.StatusOnline, st.Status, "user %s should remain online right after HubStop", uid)
		}

		// Reconcile with a short test wait: only userDisconnected should become offline synchronously.
		th.Service.ReconcileStoppedUserStatuses(context.Background(), stoppedAt, 20*time.Millisecond)

		stDisconnected, appErr := th.Service.GetStatus(userDisconnected)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOffline, stDisconnected.Status)

		stReconnected, appErr := th.Service.GetStatus(userReconnected)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOnline, stReconnected.Status)

		stErr, appErr := th.Service.GetStatus(userClusterErr)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOnline, stErr.Status)
	})

	t.Run("reconciliation aborts on context cancellation and fails closed to online", func(t *testing.T) {
		unblock := make(chan struct{})
		defer close(unblock)

		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			infos: []*model.ClusterInfo{
				{Id: "node-1", IPAddress: "10.0.0.1"},
				{Id: "node-2", IPAddress: "10.0.0.2"},
			},
			counts:     map[string]int{},
			countBlock: map[string]chan struct{}{},
		}

		th := SetupWithCluster(t, cluster).InitBasic(t)
		userID := th.BasicUser.Id
		cluster.counts[userID] = 0
		cluster.countBlock[userID] = unblock

		sess, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userID})
		require.NoError(t, err)
		wc := registerDummyWebConn(t, th, srv.Listener.Addr(), sess)
		defer wc.Close()

		th.Service.SetStatusOnline(userID, false)
		th.Service.HubStop()

		// Context canceled during wait aborts before sleeping the full wait duration.
		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		start := time.Now()
		th.Service.ReconcileStoppedUserStatuses(canceledCtx, time.Now(), 10*time.Second)
		assert.Less(t, time.Since(start), time.Second)

		// Context timeout while WebConnCountForUser blocks aborts and leaves user online.
		timeoutCtx, timeoutCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer timeoutCancel()
		start = time.Now()
		th.Service.ReconcileStoppedUserStatuses(timeoutCtx, time.Time{}, 0)
		assert.Less(t, time.Since(start), time.Second)

		st, appErr := th.Service.GetStatus(userID)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOnline, st.Status)
	})

	t.Run("draining skips unregister offline writes and hands off resumed users via CheckConn", func(t *testing.T) {
		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			infos: []*model.ClusterInfo{
				{Id: "node-1", IPAddress: "10.0.0.1"},
				{Id: "node-2", IPAddress: "10.0.0.2"},
			},
			counts:      map[string]int{},
			countCalled: map[string]int{},
		}

		th := SetupWithCluster(t, cluster).InitBasic(t)
		resumedUser := th.BasicUser.Id
		residualUser := th.BasicUser2.Id
		cluster.counts[resumedUser] = 0
		cluster.counts[residualUser] = 0

		s1, err := th.Service.CreateSession(th.Context, &model.Session{UserId: resumedUser})
		require.NoError(t, err)
		s2, err := th.Service.CreateSession(th.Context, &model.Session{UserId: residualUser})
		require.NoError(t, err)

		wc1 := registerDummyWebConn(t, th, srv.Listener.Addr(), s1)
		wc2 := registerDummyWebConn(t, th, srv.Listener.Addr(), s2)
		defer wc1.Close()
		defer wc2.Close()

		require.Eventually(t, func() bool {
			return th.Service.WebConnCountForUser(resumedUser) == 1 && th.Service.WebConnCountForUser(residualUser) == 1
		}, 5*time.Second, 10*time.Millisecond)

		th.Service.SetStatusOnline(resumedUser, false)
		th.Service.SetStatusOnline(residualUser, false)

		th.Service.SetDraining(true)
		t.Cleanup(func() {
			th.Service.SetDraining(false)
		})

		drained := th.Service.HubDrain(context.Background(), 50*time.Millisecond)
		assert.Equal(t, 2, drained)

		require.Eventually(t, func() bool {
			return !wc1.Active.Load() && !wc2.Active.Load()
		}, 5*time.Second, 10*time.Millisecond)

		// Unregister while draining must not call WebConnCountForUser or mark offline.
		assert.Zero(t, cluster.getCountCalled(resumedUser))
		assert.Zero(t, cluster.getCountCalled(residualUser))

		// Simulate peer fetching resumedUser's dead queue during the handoff window.
		hub := th.Service.GetHubForUserId(resumedUser)
		require.NotNil(t, hub)
		res, active := hub.CheckConn(resumedUser, wc1.GetConnectionID())
		assert.False(t, active)
		require.NotNil(t, res)

		// Stop hubs and reconcile residual users only.
		th.Service.HubStopWithDeferOffline(true)
		th.Service.ReconcileStoppedUserStatuses(context.Background(), time.Time{}, 0)

		// resumedUser was handed off via CheckConn, so it is not reconciled or marked offline.
		assert.Zero(t, cluster.getCountCalled(resumedUser))
		stResumed, appErr := th.Service.GetStatus(resumedUser)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOnline, stResumed.Status)

		// residualUser was still in connIndex, reconciled as 0 connections, and marked offline.
		assert.Equal(t, 1, cluster.getCountCalled(residualUser))
		stResidual, appErr := th.Service.GetStatus(residualUser)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOffline, stResidual.Status)
	})

	t.Run("single-node sets users offline immediately on HubStop", func(t *testing.T) {
		cluster := &statusClusterMock{
			FakeClusterInterface: &testlib.FakeClusterInterface{},
			id:                   "node-1",
			infos:                []*model.ClusterInfo{{Id: "node-1", IPAddress: "10.0.0.1"}},
		}

		th := SetupWithCluster(t, cluster).InitBasic(t)
		userID := th.BasicUser.Id

		sess, err := th.Service.CreateSession(th.Context, &model.Session{UserId: userID})
		require.NoError(t, err)

		wc := registerDummyWebConn(t, th, srv.Listener.Addr(), sess)
		defer wc.Close()

		th.Service.SetStatusOnline(userID, false)

		th.Service.HubStop()

		st, appErr := th.Service.GetStatus(userID)
		require.Nil(t, appErr)
		assert.Equal(t, model.StatusOffline, st.Status)
	})
}
