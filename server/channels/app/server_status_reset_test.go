// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
)

type startStatusClusterMock struct {
	captureClusterMock
	id     string
	myInfo *model.ClusterInfo
	infos  []*model.ClusterInfo
}

func (c *startStatusClusterMock) GetClusterId() string {
	return c.id
}

func (c *startStatusClusterMock) GetMyClusterInfo() *model.ClusterInfo {
	if c.myInfo != nil {
		return c.myInfo
	}
	if c.id == "" {
		return nil
	}
	return &model.ClusterInfo{Id: c.id, Hostname: "pod-1", IPAddress: "10.0.0.1"}
}

func (c *startStatusClusterMock) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, nil
}

func startTestGossipTCPListener(t *testing.T) (string, int32) {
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

func TestServerStartStatusReset(t *testing.T) {
	t.Run("multi-node gossip cluster skips ResetAll on Start", func(t *testing.T) {
		cluster := &startStatusClusterMock{
			id:     "node-1",
			myInfo: &model.ClusterInfo{Id: "node-1", Hostname: "pod-1", IPAddress: "10.0.0.1"},
			infos: []*model.ClusterInfo{
				{Id: "node-1", Hostname: "pod-1", IPAddress: "10.0.0.1"},
				{Id: "node-2", Hostname: "pod-2", IPAddress: "10.0.0.2"},
			},
		}
		th := SetupWithClusterMock(t, cluster).InitBasic(t)

		userID := th.BasicUser.Id
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: userID,
			Status: model.StatusOnline,
			Manual: false,
		}))

		th.Server.StopHTTPServer()
		require.NoError(t, th.Server.Start())

		st, err := th.Server.Store().Status().Get(userID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusOnline, st.Status, "multi-node Start must not reset online users to offline")
	})

	t.Run("fresh ClusterDiscovery peer row plus reachable TCP skips ResetAll on Start", func(t *testing.T) {
		peerHost, peerPort := startTestGossipTCPListener(t)
		clusterName := "cluster-" + model.NewId()

		cluster := &startStatusClusterMock{
			id:     "node-1",
			myInfo: &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
			// Simulate newly started node before first 15s gossip join: only self in memberlist,
			// peer visible only as DB-only entry with empty IPAddress.
			infos: []*model.ClusterInfo{
				{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
				{Id: "db-peer-id", Hostname: peerHost, IPAddress: ""},
			},
		}
		th := SetupWithClusterMock(t, cluster).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Server.Store().ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  peerPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		userID := th.BasicUser.Id
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: userID,
			Status: model.StatusOnline,
			Manual: false,
		}))

		th.Server.StopHTTPServer()
		require.NoError(t, th.Server.Start())

		st, err := th.Server.Store().Status().Get(userID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusOnline, st.Status, "fresh reachable ClusterDiscovery peer must skip ResetAll on Start")
	})

	t.Run("stale ClusterDiscovery peer row still runs ResetAll on Start", func(t *testing.T) {
		peerHost, peerPort := startTestGossipTCPListener(t)
		clusterName := "cluster-" + model.NewId()

		cluster := &startStatusClusterMock{
			id:     "node-1",
			myInfo: &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"},
			infos:  []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: "10.0.0.1"}},
		}
		th := SetupWithClusterMock(t, cluster).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		staleAt := model.GetMillis() - (platform.ClusterDiscoveryFreshWindow + time.Minute).Milliseconds()
		require.NoError(t, th.Server.Store().ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(),
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    peerHost,
			GossipPort:  peerPort,
			CreateAt:    staleAt,
			LastPingAt:  staleAt,
		}))

		userID := th.BasicUser.Id
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: userID,
			Status: model.StatusOnline,
			Manual: false,
		}))

		th.Server.StopHTTPServer()
		require.NoError(t, th.Server.Start())

		st, err := th.Server.Store().Status().Get(userID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusOffline, st.Status, "stale ClusterDiscovery row must not suppress ResetAll")
	})

	t.Run("self ClusterDiscovery row is ignored on Start", func(t *testing.T) {
		selfHost, selfPort := startTestGossipTCPListener(t)
		clusterName := "cluster-" + model.NewId()

		cluster := &startStatusClusterMock{
			id:     "node-1",
			myInfo: &model.ClusterInfo{Id: "node-1", Hostname: "pod-self", IPAddress: selfHost},
			infos:  []*model.ClusterInfo{{Id: "node-1", Hostname: "pod-self", IPAddress: selfHost}},
		}
		th := SetupWithClusterMock(t, cluster).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ClusterSettings.ClusterName = model.NewPointer(clusterName)
		})

		require.NoError(t, th.Server.Store().ClusterDiscovery().Save(&model.ClusterDiscovery{
			Id:          model.NewId(), // different from myInfo.Id
			Type:        model.CDSTypeApp,
			ClusterName: clusterName,
			Hostname:    selfHost,
			GossipPort:  selfPort,
			CreateAt:    model.GetMillis(),
			LastPingAt:  model.GetMillis(),
		}))

		userID := th.BasicUser.Id
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: userID,
			Status: model.StatusOnline,
			Manual: false,
		}))

		th.Server.StopHTTPServer()
		require.NoError(t, th.Server.Start())

		st, err := th.Server.Store().Status().Get(userID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusOffline, st.Status, "self ClusterDiscovery row must be ignored")
	})

	t.Run("single-node cluster resets non-manual statuses on Start", func(t *testing.T) {
		cluster := &startStatusClusterMock{
			id:     "node-1",
			myInfo: &model.ClusterInfo{Id: "node-1", Hostname: "pod-1", IPAddress: "10.0.0.1"},
			infos: []*model.ClusterInfo{
				{Id: "node-1", Hostname: "pod-1", IPAddress: "10.0.0.1"},
			},
		}
		th := SetupWithClusterMock(t, cluster).InitBasic(t)

		autoUserID := th.BasicUser.Id
		manualUserID := th.BasicUser2.Id
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: autoUserID,
			Status: model.StatusOnline,
			Manual: false,
		}))
		require.NoError(t, th.Server.Store().Status().SaveOrUpdate(&model.Status{
			UserId: manualUserID,
			Status: model.StatusDnd,
			Manual: true,
		}))

		th.Server.StopHTTPServer()
		require.NoError(t, th.Server.Start())

		autoSt, err := th.Server.Store().Status().Get(autoUserID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusOffline, autoSt.Status, "single-node Start should reset non-manual statuses to offline")

		manualSt, err := th.Server.Store().Status().Get(manualUserID)
		require.NoError(t, err)
		assert.Equal(t, model.StatusDnd, manualSt.Status, "manual status should remain unchanged")
	})
}
