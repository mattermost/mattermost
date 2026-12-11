// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// TestDMGMReadPerConversation covers a dm_gm_read_access rule that reads context.other_user:
// the user passes every rule about themselves, and each conversation is decided by its
// other members. Here BasicUser may read the DM with BasicUser2 but not the GM, whose
// other members include SystemAdminUser.
func TestDMGMReadPerConversation(t *testing.T) {
	// governPerConversation installs the rule on f, after anything the test needs to create
	// while nothing is governed.
	governPerConversation := func(t *testing.T, f *dmGmFixture) *[]model.AccessRequest {
		t.Helper()
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		// Channels are ungoverned, so mixed lists keep their public channel.
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(false, nil)
		requests := answersDMGM(mockACS, needsOtherUsers(func(req model.AccessRequest) model.AccessDecision {
			if slices.Contains(pairedWith(req), f.th.SystemAdminUser.Id) {
				return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied)
			}
			return model.AccessDecision{Decision: true}
		}))
		return requests
	}
	setup := func(t *testing.T) (*dmGmFixture, *[]model.AccessRequest) {
		t.Helper()
		f := setupDMGMAccessTest(t)
		return f, governPerConversation(t, f)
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

	t.Run("group message profiles drop denied conversations and never evaluate others'", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		third := f.th.CreateUser(t)
		readable := f.th.CreateGroupChannel(t, f.th.BasicUser2, third)
		foreign, appErr := f.th.App.CreateGroupChannel(f.th.Context, []string{f.th.BasicUser2.Id, f.th.SystemAdminUser.Id, third.Id}, f.th.BasicUser2.Id)
		require.Nil(t, appErr)
		requests := governPerConversation(t, f)

		usersByChannelID, appErr := f.th.App.GetUsersByGroupChannelIds(f.rctx, []string{f.gm.Id, readable.Id, foreign.Id, model.NewId()}, false)
		require.Nil(t, appErr)
		require.ElementsMatch(t, []string{readable.Id}, slices.Collect(maps.Keys(usersByChannelID)))

		// Only the user's own group messages are evaluated: the one they aren't in, and the
		// id that names nothing, never reach the access control service.
		// Only the foreign group message pairs third with SystemAdminUser.
		for _, req := range *requests {
			paired := pairedWith(req)
			require.False(t, slices.Contains(paired, third.Id) && slices.Contains(paired, f.th.SystemAdminUser.Id),
				"evaluated a group message the user isn't in")
		}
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

	t.Run("the WebSocket decision is per conversation", func(t *testing.T) {
		f, _ := setup(t)
		// No per-request memo, as in the WebSocket hook.
		read := func(channelID string) bool {
			return f.th.App.HasDirectAndGroupReadAccessForSession(f.th.Context.WithSession(f.rctx.Session()), channelID)
		}

		require.True(t, read(f.dm.Id))
		require.False(t, read(f.gm.Id))
		require.False(t, read(""), "an event about several conversations is withheld")
	})
	t.Run("a denied conversation's post is refused as a denial about its members", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		dmPost := f.th.CreatePost(t, f.dm)
		gmPost := f.th.CreatePost(t, f.gm)
		governPerConversation(t, f)
		session := f.rctx.Session()

		_, appErr, _ := f.th.App.GetPostIfAuthorized(f.rctx, dmPost.Id, session, false)
		require.Nil(t, appErr)

		_, appErr, _ = f.th.App.GetPostIfAuthorized(f.rctx, gmPost.Id, session, false)
		require.NotNil(t, appErr)
		require.Equal(t, "api.channel.dm_gm_read_access.recipient_denied.app_error", appErr.Id,
			"the client would otherwise hide every conversation")
	})

	t.Run("mark all threads read leaves the denied conversation's threads unread", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		f.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})
		roots := map[string]*model.Post{}
		for _, channel := range []*model.Channel{f.dm, f.gm, f.th.BasicChannel} {
			root := f.th.CreatePost(t, channel)
			// From another member, so the thread is unread for BasicUser.
			_, _, appErr := f.th.App.CreatePost(f.th.Context, &model.Post{UserId: f.th.BasicUser2.Id, ChannelId: channel.Id, RootId: root.Id, Message: "reply"}, channel, model.CreatePostFlags{})
			require.Nil(t, appErr)
			roots[channel.Id] = root
		}
		lastViewed := func(channelID string) int64 {
			t.Helper()
			membership, err := f.th.App.Srv().Store().Thread().GetMembershipForUser(f.th.BasicUser.Id, roots[channelID].Id)
			require.NoError(t, err)
			return membership.LastViewed
		}
		before := map[string]int64{}
		for channelID := range roots {
			before[channelID] = lastViewed(channelID)
		}
		governPerConversation(t, f)
		// Mark-all-read stamps the current time; make sure it differs from the replies'.
		time.Sleep(2 * time.Millisecond)

		require.Nil(t, f.th.App.UpdateThreadsReadForUser(f.rctx, f.th.BasicUser.Id, f.th.BasicTeam.Id))

		require.Greater(t, lastViewed(f.dm.Id), before[f.dm.Id])
		require.Greater(t, lastViewed(f.th.BasicChannel.Id), before[f.th.BasicChannel.Id])
		require.Equal(t, before[f.gm.Id], lastViewed(f.gm.Id), "the denied conversation keeps its read state")
	})
}
