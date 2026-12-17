// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

type startStatusClusterMock struct {
	captureClusterMock
	id    string
	infos []*model.ClusterInfo
}

func (c *startStatusClusterMock) GetClusterId() string {
	return c.id
}

func (c *startStatusClusterMock) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, nil
}

func TestServerStartStatusReset(t *testing.T) {
	t.Run("multi-node cluster skips ResetAll on Start", func(t *testing.T) {
		cluster := &startStatusClusterMock{
			id: "node-1",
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

	t.Run("single-node cluster resets non-manual statuses on Start", func(t *testing.T) {
		cluster := &startStatusClusterMock{
			id: "node-1",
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
