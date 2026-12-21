// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/remotecluster"
	"github.com/mattermost/mattermost/server/v8/platform/services/sharedchannel"
)

func TestSharedChannelSyncGuestRole(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.ConnectedWorkspacesSettings.EnableRemoteClusterService = true
		*cfg.ConnectedWorkspacesSettings.EnableSharedChannels = true
		*cfg.GuestAccountsSettings.Enable = true
	}).InitBasic(t)

	ss := th.App.Srv().Store()
	service, ok := th.App.Srv().GetSharedChannelSyncService().(*sharedchannel.Service)
	require.True(t, ok)
	require.NoError(t, service.Start())

	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOKResponse(w)
	}))
	defer testServer.Close()

	rc, err := ss.RemoteCluster().Save(&model.RemoteCluster{
		RemoteId:    model.NewId(),
		Name:        "guest-remote",
		SiteURL:     testServer.URL,
		CreateAt:    model.GetMillis(),
		LastPingAt:  model.GetMillis(),
		Token:       model.NewId(),
		CreatorId:   th.BasicUser.Id,
		RemoteToken: model.NewId(),
	})
	require.NoError(t, err)

	channel := th.CreateChannel(t, th.BasicTeam)
	_, err = th.App.ShareChannel(th.Context, &model.SharedChannel{
		ChannelId: channel.Id,
		TeamId:    th.BasicTeam.Id,
		Home:      true,
		ShareName: "guest-role-sync",
		CreatorId: th.BasicUser.Id,
	})
	require.NoError(t, err)
	_, err = ss.SharedChannel().SaveRemote(&model.SharedChannelRemote{
		Id:                model.NewId(),
		ChannelId:         channel.Id,
		CreatorId:         th.BasicUser.Id,
		RemoteId:          rc.RemoteId,
		IsInviteAccepted:  true,
		IsInviteConfirmed: true,
	})
	require.NoError(t, err)

	townSquare, appErr := th.App.GetChannelByName(th.Context, model.DefaultChannelName, th.BasicTeam.Id, false)
	require.Nil(t, appErr)

	receive := func(t *testing.T, user *model.User, guestRolesSynced bool) *model.User {
		t.Helper()
		syncMsg := model.NewSyncMsg(channel.Id)
		syncMsg.GuestRolesSynced = guestRolesSynced
		syncMsg.Users = map[string]*model.User{user.Id: user.DeepCopy()}
		payload, jsonErr := syncMsg.ToJSON()
		require.NoError(t, jsonErr)

		response := &remotecluster.Response{}
		require.NoError(t, service.OnReceiveSyncMessageForTesting(model.RemoteClusterMsg{
			Topic:   sharedchannel.TopicSync,
			Payload: payload,
		}, rc, response))

		var syncResp model.SyncResponse
		require.NoError(t, json.Unmarshal(response.Payload, &syncResp))
		require.Empty(t, syncResp.UserErrors)
		require.Contains(t, syncResp.UsersSyncd, user.Id)

		saved, getErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, getErr)
		return saved
	}

	remoteUser := func(roles string) *model.User {
		id := model.NewId()
		return &model.User{
			Id:       id,
			Username: "remote" + id[:8],
			Email:    "remote" + id[:8] + "@example.com",
			Roles:    roles,
		}
	}

	requireGuestMemberships := func(t *testing.T, userID string, guest bool) {
		t.Helper()
		tm, tmErr := th.App.GetTeamMember(th.Context, th.BasicTeam.Id, userID)
		require.Nil(t, tmErr)
		assert.Equal(t, guest, tm.SchemeGuest)
		assert.Equal(t, !guest, tm.SchemeUser)

		cm, cmErr := th.App.GetChannelMember(th.Context, channel.Id, userID)
		require.Nil(t, cmErr)
		assert.Equal(t, guest, cm.SchemeGuest)
		assert.Equal(t, !guest, cm.SchemeUser)
	}

	t.Run("new remote guest is created as a guest", func(t *testing.T) {
		incoming := remoteUser(model.SystemGuestRoleId)

		saved := receive(t, incoming, true)
		assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
		assert.Equal(t, rc.RemoteId, saved.GetRemoteID())
		assert.Zero(t, saved.DeleteAt)
		requireGuestMemberships(t, saved.Id, true)

		_, cmErr := th.App.GetChannelMember(th.Context, townSquare.Id, saved.Id)
		assert.NotNil(t, cmErr, "a remote guest should not be joined to default channels")
	})

	t.Run("remote admin roles are stored as system_user", func(t *testing.T) {
		incoming := remoteUser(model.SystemAdminRoleId + " " + model.SystemUserRoleId)

		saved := receive(t, incoming, true)
		assert.Equal(t, model.SystemUserRoleId, saved.Roles)
		requireGuestMemberships(t, saved.Id, false)
	})

	t.Run("demote and promote on the home server are applied", func(t *testing.T) {
		incoming := remoteUser(model.SystemUserRoleId)
		saved := receive(t, incoming, true)
		require.Equal(t, model.SystemUserRoleId, saved.Roles)
		requireGuestMemberships(t, saved.Id, false)

		incoming.Roles = model.SystemGuestRoleId
		saved = receive(t, incoming, true)
		assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
		requireGuestMemberships(t, saved.Id, true)

		incoming.Roles = model.SystemUserRoleId
		saved = receive(t, incoming, true)
		assert.Equal(t, model.SystemUserRoleId, saved.Roles)
		requireGuestMemberships(t, saved.Id, false)
	})

	t.Run("sender without guest role sync cannot promote a guest", func(t *testing.T) {
		incoming := remoteUser(model.SystemGuestRoleId)
		saved := receive(t, incoming, true)
		require.Equal(t, model.SystemGuestRoleId, saved.Roles)

		incoming.Roles = model.SystemUserRoleId
		saved = receive(t, incoming, false)
		assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
		requireGuestMemberships(t, saved.Id, true)
	})

	t.Run("remote bot sent with a guest role is stored as a user", func(t *testing.T) {
		incoming := remoteUser(model.SystemGuestRoleId)
		incoming.IsBot = true

		saved := receive(t, incoming, true)
		assert.Equal(t, model.SystemUserRoleId, saved.Roles)
	})

	t.Run("guest accounts disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = true })

		t.Run("new remote guest is created deactivated", func(t *testing.T) {
			saved := receive(t, remoteUser(model.SystemGuestRoleId), true)
			assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
			assert.Positive(t, saved.DeleteAt)
		})

		t.Run("new remote user stays active", func(t *testing.T) {
			saved := receive(t, remoteUser(model.SystemUserRoleId), true)
			assert.Equal(t, model.SystemUserRoleId, saved.Roles)
			assert.Zero(t, saved.DeleteAt)
		})

		t.Run("remote user demoted to guest is deactivated", func(t *testing.T) {
			incoming := remoteUser(model.SystemUserRoleId)
			saved := receive(t, incoming, true)
			require.Zero(t, saved.DeleteAt)

			incoming.Roles = model.SystemGuestRoleId
			saved = receive(t, incoming, true)
			assert.Equal(t, model.SystemGuestRoleId, saved.Roles)
			assert.Positive(t, saved.DeleteAt)
		})
	})
}
