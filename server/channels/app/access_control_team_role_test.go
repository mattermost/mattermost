// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestGetSubjectTeamRole(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)

	userWithFlags := func(t *testing.T, guest, user, admin bool) *model.User {
		t.Helper()
		u := th.CreateUser(t)
		th.LinkUserToTeam(t, u, th.BasicTeam)
		_, appErr := th.App.UpdateTeamMemberSchemeRoles(th.Context, th.BasicTeam.Id, u.Id, guest, user, admin)
		require.Nil(t, appErr)
		return u
	}

	assertRole := func(t *testing.T, userID, channelID, wantTeamID, wantType, wantRole string) {
		t.Helper()
		teamID, channelType, role, err := th.App.GetSubjectTeamRole(th.Context, userID, channelID)
		require.NoError(t, err)
		assert.Equal(t, wantTeamID, teamID)
		assert.Equal(t, wantType, channelType)
		assert.Equal(t, wantRole, role)
	}

	t.Run("team admin", func(t *testing.T) {
		u := userWithFlags(t, false, true, true)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamAdminRoleId)
	})

	t.Run("team member", func(t *testing.T) {
		u := userWithFlags(t, false, true, false)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamUserRoleId)
	})

	t.Run("team guest", func(t *testing.T) {
		guest := th.CreateGuest(t)
		th.LinkUserToTeam(t, guest, th.BasicTeam)
		assertRole(t, guest.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamGuestRoleId)
	})

	t.Run("non-member has no role", func(t *testing.T) {
		u := th.CreateUser(t)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), "")
	})

	t.Run("member who left has no role", func(t *testing.T) {
		u := userWithFlags(t, false, true, false)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamUserRoleId)
		th.RemoveUserFromTeam(t, u, th.BasicTeam)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), "")
	})

	t.Run("a role change is seen on the next read", func(t *testing.T) {
		u := userWithFlags(t, false, true, false)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamUserRoleId)
		_, appErr := th.App.UpdateTeamMemberSchemeRoles(th.Context, th.BasicTeam.Id, u.Id, false, true, true)
		require.Nil(t, appErr)
		assertRole(t, u.Id, channel.Id, th.BasicTeam.Id, string(channel.Type), model.TeamAdminRoleId)
	})

	t.Run("DM has no team", func(t *testing.T) {
		dm := th.CreateDmChannel(t, th.BasicUser2)
		assertRole(t, th.BasicUser.Id, dm.Id, "", string(model.ChannelTypeDirect), "")
	})

	t.Run("GM has no team", func(t *testing.T) {
		gm := th.CreateGroupChannel(t, th.BasicUser2, th.CreateUser(t))
		assertRole(t, th.BasicUser.Id, gm.Id, "", string(model.ChannelTypeGroup), "")
	})

	t.Run("unknown channel is an error", func(t *testing.T) {
		_, _, _, err := th.App.GetSubjectTeamRole(th.Context, th.BasicUser.Id, model.NewId())
		require.Error(t, err)
	})

	t.Run("custom team scheme role names still map from the flags", func(t *testing.T) {
		require.NoError(t, th.App.SetPhase2PermissionsMigrationStatus(true))
		scheme := th.SetupTeamScheme(t)
		team := th.CreateTeam(t)
		team.SchemeId = &scheme.Id
		_, appErr := th.App.UpdateTeamScheme(team)
		require.Nil(t, appErr)
		teamChannel := th.CreateChannel(t, team)

		member := th.CreateUser(t)
		th.LinkUserToTeam(t, member, team)
		admin := th.CreateUser(t)
		th.LinkUserToTeam(t, admin, team)
		_, appErr = th.App.UpdateTeamMemberSchemeRoles(th.Context, team.Id, admin.Id, false, true, true)
		require.Nil(t, appErr)

		tm, appErr := th.App.GetTeamMember(th.Context, team.Id, member.Id)
		require.Nil(t, appErr)
		require.NotContains(t, tm.Roles, model.TeamUserRoleId, "the scheme should use its own role names")

		assertRole(t, member.Id, teamChannel.Id, team.Id, string(teamChannel.Type), model.TeamUserRoleId)
		assertRole(t, admin.Id, teamChannel.Id, team.Id, string(teamChannel.Type), model.TeamAdminRoleId)
	})

	t.Run("GetTeamRoleForUser resolves without a channel", func(t *testing.T) {
		admin := userWithFlags(t, false, true, true)
		role, err := th.App.GetTeamRoleForUser(th.Context, admin.Id, th.BasicTeam.Id)
		require.NoError(t, err)
		assert.Equal(t, model.TeamAdminRoleId, role)

		role, err = th.App.GetTeamRoleForUser(th.Context, th.CreateUser(t).Id, th.BasicTeam.Id)
		require.NoError(t, err)
		assert.Equal(t, "", role)
	})
}

func TestGetSubjectTeamRoleStore(t *testing.T) {
	mainHelper.Parallel(t)

	teamID := model.NewId()
	channelID := model.NewId()
	userID := model.NewId()

	setup := func(t *testing.T) (*TestHelper, *storemocks.TeamStore) {
		th := SetupWithStoreMock(t)
		mockStore := th.App.Srv().Store().(*storemocks.Store)
		mockChannelStore := storemocks.ChannelStore{}
		mockChannelStore.On("Get", channelID, true).Return(&model.Channel{Id: channelID, TeamId: teamID, Type: model.ChannelTypeOpen}, nil)
		mockStore.On("Channel").Return(&mockChannelStore)
		mockTeamStore := &storemocks.TeamStore{}
		mockStore.On("Team").Return(mockTeamStore)
		return th, mockTeamStore
	}

	t.Run("store error is returned", func(t *testing.T) {
		th, mockTeamStore := setup(t)
		mockTeamStore.On("GetTeamMemberRoles", mock.Anything, userID, []string{teamID}, true).Return(nil, errors.New("db down"))

		gotTeamID, channelType, role, err := th.App.GetSubjectTeamRole(th.Context, userID, channelID)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.access_control.get_team_role.app_error", appErr.Id)
		assert.Empty(t, gotTeamID)
		assert.Empty(t, channelType)
		assert.Empty(t, role)
	})

	t.Run("memo hit makes no store call", func(t *testing.T) {
		th, mockTeamStore := setup(t)
		rctx := WithChannelAccessMemo(th.Context)
		getChannelAccessMemo(rctx).setTeamRole(teamRoleKey{userID: userID, teamID: teamID}, model.TeamGuestRoleId)

		gotTeamID, _, role, err := th.App.GetSubjectTeamRole(rctx, userID, channelID)
		require.NoError(t, err)
		assert.Equal(t, teamID, gotTeamID)
		assert.Equal(t, model.TeamGuestRoleId, role)
		mockTeamStore.AssertNotCalled(t, "GetTeamMemberRoles", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
}
