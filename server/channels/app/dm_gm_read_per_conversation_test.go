// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// TestDMGMReadPerConversation covers a dm_gm_read_access rule that reads context.other_user:
// the user passes every rule about themselves, and each conversation is decided by its
// other members. Here BasicUser may read the DM with BasicUser2 but not the GM, whose
// other members include SystemAdminUser.
func TestDMGMReadPerConversation(t *testing.T) {
	setup := func(t *testing.T) (*dmGmFixture, *[]model.AccessRequest) {
		t.Helper()
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		// Channels are ungoverned, so mixed lists keep their public channel.
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(false, nil)
		requests := answersDMGM(mockACS, needsOtherUsers(func(req model.AccessRequest) model.AccessDecision {
			for _, id := range pairedWith(req) {
				if id == f.th.SystemAdminUser.Id {
					return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied)
				}
			}
			return model.AccessDecision{Decision: true}
		}))
		return f, requests
	}

	t.Run("conversations are neither all hidden nor all shown", func(t *testing.T) {
		f, _ := setup(t)
		require.False(t, f.th.App.DirectAndGroupHidden(f.rctx, f.th.BasicUser.Id))
		require.True(t, f.th.App.DirectAndGroupReadPerConversation(f.rctx, f.th.BasicUser.Id))
	})

	t.Run("a denial about the user alone still hides every conversation", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		answersDMGM(mockACS, func(model.AccessRequest) model.AccessDecision { return model.AccessDecision{Decision: false} })

		require.True(t, f.th.App.DirectAndGroupHidden(f.rctx, f.th.BasicUser.Id))
		require.False(t, f.th.App.DirectAndGroupReadPerConversation(f.rctx, f.th.BasicUser.Id))
	})

	t.Run("gates decide each conversation", func(t *testing.T) {
		f, _ := setup(t)
		require.True(t, f.th.App.HasChannelReadAccess(f.rctx, f.th.BasicUser.Id, f.dm))
		require.False(t, f.th.App.EnforceChannelReadAccess(f.rctx, f.th.BasicUser.Id, f.gm))

		channelID, action := ChannelAccessEnforcementDenial(f.rctx)
		require.Equal(t, f.gm.Id, channelID)
		require.Equal(t, model.AccessControlPolicyActionDMGMReadAccess, action)
		require.True(t, ChannelAccessEnforcementDeniedByOtherUser(f.rctx))
	})

	t.Run("lists drop only the denied conversations", func(t *testing.T) {
		f, _ := setup(t)
		ids := []string{f.th.BasicChannel.Id, f.dm.Id, f.gm.Id}
		require.Equal(t, []string{f.th.BasicChannel.Id, f.dm.Id}, f.th.App.FilterReadableConversationIDs(f.rctx, f.th.BasicUser.Id, ids))
		require.Equal(t, []string{f.th.BasicChannel.Id, f.dm.Id}, f.th.App.FilterChannelIDsByReadAccess(f.rctx, f.th.BasicUser.Id, ids))
	})

	t.Run("lists are left alone while one decision covers every conversation", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, allowAll)

		ids := []string{f.dm.Id, f.gm.Id}
		require.Equal(t, ids, f.th.App.FilterReadableConversationIDs(f.rctx, f.th.BasicUser.Id, ids))
		require.Len(t, *requests, 1)
	})

	t.Run("group channel search drops the denied conversation", func(t *testing.T) {
		f, _ := setup(t)
		list, appErr := f.th.App.SearchGroupChannels(f.rctx, f.th.BasicUser.Id, f.th.SystemAdminUser.Username)
		require.Nil(t, appErr)
		for _, channel := range list {
			require.NotEqual(t, f.gm.Id, channel.Id)
		}
	})

	t.Run("group message members are cached across requests", func(t *testing.T) {
		f, _ := setup(t)
		require.False(t, f.th.App.HasChannelReadAccess(f.rctx, f.th.BasicUser.Id, f.gm))

		var members []string
		require.NoError(t, f.th.App.ch.dmGmConversationMembers.Get(f.gm.Id, &members))
		require.ElementsMatch(t, []string{f.th.BasicUser.Id, f.th.BasicUser2.Id, f.th.SystemAdminUser.Id}, members)
	})

	t.Run("the WebSocket decision is per conversation and cached", func(t *testing.T) {
		f, requests := setup(t)
		// No per-request memo, as in the WebSocket hook.
		read := func(channelID string) bool {
			return f.th.App.HasDirectAndGroupReadAccessForSession(f.th.Context.WithSession(f.rctx.Session()), channelID)
		}

		require.True(t, read(f.dm.Id))
		require.False(t, read(f.gm.Id))
		require.False(t, read(""), "an event about several conversations is withheld")

		evaluated := len(*requests)
		require.True(t, read(f.dm.Id))
		require.False(t, read(f.gm.Id))
		require.Len(t, *requests, evaluated, "the session's and each conversation's decisions are reused")
	})
}
