// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
)

// restrictionOnlyRow rewrites a member's row to carry no admin, user or guest flag, so
// the restriction is all that identifies its role.
func restrictionOnlyRow(t *testing.T, th *TestHelper, userID, channelID, restriction string) {
	t.Helper()
	_, err := th.SQLStore.GetMaster().Exec(
		"UPDATE ChannelMembers SET SchemeUser = false, SchemeGuest = false, SchemeAdmin = false, SchemeRestriction = ?, Roles = '' WHERE UserId = ? AND ChannelId = ?",
		restriction, userID, channelID,
	)
	require.NoError(t, err)
	th.App.Srv().Store().Channel().InvalidateAllChannelMembersForUser(userID)
}

func TestRestrictionOnlyChannelMemberRole(t *testing.T) {
	for _, restriction := range []string{model.ChannelMemberRestrictionReadOnly, model.ChannelMemberRestrictionCommenter} {
		t.Run(restriction, func(t *testing.T) {
			testRestrictionOnlyChannelMemberRole(t, restriction)
		})
	}
}

func testRestrictionOnlyChannelMemberRole(t *testing.T, restriction string) {
	h := setupChannelReadAccessTest(t)
	th := h.th

	guest := th.CreateGuest(t)
	th.LinkUserToTeam(t, guest, th.BasicTeam)
	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)

	for _, u := range []*model.User{user, guest} {
		th.AddUserToChannel(t, u, th.BasicChannel)
		restrictionOnlyRow(t, th, u.Id, th.BasicChannel.Id, restriction)
	}

	memberRow, err := th.App.Srv().Store().Channel().GetChannelMemberRoles(th.Context, user.Id, []string{th.BasicChannel.Id}, false)
	require.NoError(t, err)
	require.False(t, memberRow[th.BasicChannel.Id].SchemeUser, "the row must carry no user flag for this to be meaningful")
	require.Equal(t, restriction, memberRow[th.BasicChannel.Id].SchemeRestriction)

	cases := []struct {
		name     string
		user     *model.User
		expected string
	}{
		{"user", user, model.ChannelUserRoleId},
		{"guest", guest, model.ChannelGuestRoleId},
	}

	t.Run("single lookup resolves to the account's lane", func(t *testing.T) {
		for _, tc := range cases {
			role, appErr := th.App.GetSubjectChannelRole(th.Context, tc.user.Id, th.BasicChannel.Id)
			require.Nil(t, appErr, tc.name)
			assert.Equal(t, tc.expected, role, tc.name)
		}
	})

	t.Run("batch preload memoises the same role as the single lookup", func(t *testing.T) {
		for _, tc := range cases {
			mockACS := h.mockACS(t)
			governed(mockACS)
			channelPolicyGoverns(mockACS, th.BasicChannel.Id, true)

			rctx := WithChannelAccessMemo(th.Context)
			channel := th.BasicChannel.DeepCopy()
			channel.PolicyEnforced = true
			th.App.PrepareChannelReadAccess(rctx, tc.user.Id, []*model.Channel{channel})

			batchRole, ok := getChannelAccessMemo(rctx).getChannelRole(channelRoleKey{userID: tc.user.Id, channelID: channel.Id})
			require.True(t, ok, tc.name)
			singleRole, appErr := th.App.GetSubjectChannelRole(th.Context, tc.user.Id, channel.Id)
			require.Nil(t, appErr, tc.name)
			assert.Equal(t, singleRole, batchRole, tc.name)
			assert.Equal(t, tc.expected, batchRole, tc.name)
		}
	})

	t.Run("a failed user read leaves the batch role unmemoised and denies", func(t *testing.T) {
		gone := th.CreateUser(t)
		th.LinkUserToTeam(t, gone, th.BasicTeam)
		th.AddUserToChannel(t, gone, th.BasicChannel)
		restrictionOnlyRow(t, th, gone.Id, th.BasicChannel.Id, restriction)

		_, execErr := th.SQLStore.GetMaster().Exec("DELETE FROM Users WHERE Id = ?", gone.Id)
		require.NoError(t, execErr)
		th.App.InvalidateCacheForUser(gone.Id)

		_, appErr := th.App.GetSubjectChannelRole(th.Context, gone.Id, th.BasicChannel.Id)
		require.NotNil(t, appErr)

		mockACS := h.mockACS(t)
		governed(mockACS)
		channelPolicyGoverns(mockACS, th.BasicChannel.Id, true)
		decides(mockACS, true)

		rctx := WithChannelAccessMemo(th.Context)
		channel := th.BasicChannel.DeepCopy()
		channel.PolicyEnforced = true
		th.App.PrepareChannelReadAccess(rctx, gone.Id, []*model.Channel{channel})

		_, ok := getChannelAccessMemo(rctx).getChannelRole(channelRoleKey{userID: gone.Id, channelID: channel.Id})
		require.False(t, ok, "a failed lookup must not be memoised as a role")

		require.False(t, th.App.HasChannelReadAccess(rctx, gone.Id, channel))
		mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
	})
}
