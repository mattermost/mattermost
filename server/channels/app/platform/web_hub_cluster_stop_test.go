// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"net/http"
	"net/http/httptest"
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
	id       string
	infos    []*model.ClusterInfo
	infosErr error
	counts   map[string]int
	countErr map[string]*model.AppError
}

func (c *statusClusterMock) GetClusterId() string {
	return c.id
}

func (c *statusClusterMock) GetClusterInfos() ([]*model.ClusterInfo, error) {
	return c.infos, c.infosErr
}

func (c *statusClusterMock) WebConnCountForUser(userID string) (int, *model.AppError) {
	if err, ok := c.countErr[userID]; ok {
		return 0, err
	}
	return c.counts[userID], nil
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
		th.Service.ReconcileStoppedUserStatuses(stoppedAt, 20*time.Millisecond)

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
