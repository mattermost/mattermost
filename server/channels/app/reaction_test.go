// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

func TestSaveReactionForPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := th.CreatePost(t, th.BasicChannel)
	reaction1, err := th.App.SaveReactionForPost(th.Context, &model.Reaction{
		UserId:    th.BasicUser.Id,
		PostId:    post.Id,
		EmojiName: "cry",
	})
	require.NotNil(t, reaction1)
	require.Nil(t, err)
	reaction2, err := th.App.SaveReactionForPost(th.Context, &model.Reaction{
		UserId:    th.BasicUser.Id,
		PostId:    post.Id,
		EmojiName: "smile",
	})
	require.NotNil(t, reaction2)
	require.Nil(t, err)
	reaction3, err := th.App.SaveReactionForPost(th.Context, &model.Reaction{
		UserId:    th.BasicUser.Id,
		PostId:    post.Id,
		EmojiName: "rofl",
	})
	require.NotNil(t, reaction3)
	require.Nil(t, err)

	t.Run("should save reaction with mixed case emoji name", func(t *testing.T) {
		reaction := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    post.Id,
			EmojiName: "sMiLe",
		}

		result, err := th.App.SaveReactionForPost(th.Context, reaction)
		require.Nil(t, err)
		require.NotNil(t, result)
		require.Equal(t, "smile", result.EmojiName)
	})

	t.Run("should not add reaction if it does not exist on the system", func(t *testing.T) {
		reaction := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    th.BasicPost.Id,
			EmojiName: "definitely-not-a-real-emoji",
		}

		result, err := th.App.SaveReactionForPost(th.Context, reaction)
		require.NotNil(t, err)
		require.Nil(t, result)
	})

	t.Run("should not add reaction if we are over the limit", func(t *testing.T) {
		var originalLimit *int
		th.UpdateConfig(t, func(cfg *model.Config) {
			originalLimit = cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost
			*cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost = 3
		})
		defer th.UpdateConfig(t, func(cfg *model.Config) {
			cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost = originalLimit
		})

		reaction := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    post.Id,
			EmojiName: "joy",
		}

		result, err := th.App.SaveReactionForPost(th.Context, reaction)
		require.NotNil(t, err)
		require.Nil(t, result)
	})

	t.Run("should always add reaction if we are over the limit but the reaction is not unique", func(t *testing.T) {
		user := th.CreateUser(t)

		var originalLimit *int
		th.UpdateConfig(t, func(cfg *model.Config) {
			originalLimit = cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost
			*cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost = 3
		})
		defer th.UpdateConfig(t, func(cfg *model.Config) {
			cfg.ServiceSettings.UniqueEmojiReactionLimitPerPost = originalLimit
		})

		reaction := &model.Reaction{
			UserId:    user.Id,
			PostId:    post.Id,
			EmojiName: "cry",
		}

		result, err := th.App.SaveReactionForPost(th.Context, reaction)
		require.Nil(t, err)
		require.NotNil(t, result)
	})

	t.Run("cannot save reaction in restricted DM", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		// Create a post in the DM channel
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}
		post, _, err = th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		reaction := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    post.Id,
			EmojiName: "smile",
		}

		_, appErr := th.App.SaveReactionForPost(th.Context, reaction)
		require.NotNil(t, appErr)
		require.Equal(t, "api.reaction.save.restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestFollowThreadOnReaction(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	reactor := th.BasicUser2

	setFeature := func(t *testing.T, allowed bool, crt string) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = crt
			*cfg.ServiceSettings.ThreadAutoFollowOnReaction = allowed
		})
	}

	setNotifyProp := func(t *testing.T, value string) {
		t.Helper()
		user, appErr := th.App.GetUser(th.Context, reactor.Id)
		require.Nil(t, appErr)
		user.NotifyProps[model.AutoFollowThreadsOnReactionProp] = value
		_, appErr = th.App.UpdateUser(th.Context, user, false)
		require.Nil(t, appErr)
	}

	setPreference := func(t *testing.T, name, value string) {
		t.Helper()
		appErr := th.App.UpdatePreferences(th.Context, reactor.Id, model.Preferences{{
			UserId:   reactor.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     name,
			Value:    value,
		}})
		require.Nil(t, appErr)
	}

	requireNoMembership := func(t *testing.T, threadID string) {
		t.Helper()
		_, err := th.App.Srv().Store().Thread().GetMembershipForUser(reactor.Id, threadID)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
	}

	requireFollowing := func(t *testing.T, threadID string, following bool) {
		t.Helper()
		membership, err := th.App.Srv().Store().Thread().GetMembershipForUser(reactor.Id, threadID)
		require.NoError(t, err)
		require.Equal(t, following, membership.Following)
	}

	follow := func(post *model.Post, channel *model.Channel) {
		th.App.followThreadOnReaction(th.Context, reactor.Id, post, channel)
	}

	t.Cleanup(func() {
		setFeature(t, true, model.CollapsedThreadsAlwaysOn)
	})

	setFeature(t, true, model.CollapsedThreadsAlwaysOn)
	setNotifyProp(t, "true")

	t.Run("follows the thread of a root post", func(t *testing.T) {
		root := th.CreatePost(t, th.BasicChannel)

		follow(root, th.BasicChannel)

		requireFollowing(t, root.Id, true)
	})

	t.Run("follows the root thread when reacting to a reply", func(t *testing.T) {
		root := th.CreatePost(t, th.BasicChannel)
		reply := th.CreatePostReply(t, root)

		follow(reply, th.BasicChannel)

		requireFollowing(t, root.Id, true)
		requireNoMembership(t, reply.Id)
	})

	t.Run("follows a thread in a direct message channel", func(t *testing.T) {
		dm := th.CreateDmChannel(t, reactor)
		root := th.CreatePost(t, dm)

		follow(root, dm)

		requireFollowing(t, root.Id, true)
	})

	t.Run("leaves a thread the user unfollowed unfollowed", func(t *testing.T) {
		root := th.CreatePost(t, th.BasicChannel)
		reply := th.CreatePostReply(t, root)
		appErr := th.App.UpdateThreadFollowForUser(reactor.Id, th.BasicTeam.Id, root.Id, false)
		require.Nil(t, appErr)

		follow(reply, th.BasicChannel)

		requireFollowing(t, root.Id, false)
	})

	t.Run("does nothing when the user has not turned the option on", func(t *testing.T) {
		setNotifyProp(t, "false")
		defer setNotifyProp(t, "true")
		root := th.CreatePost(t, th.BasicChannel)

		follow(root, th.BasicChannel)

		requireNoMembership(t, root.Id)
	})

	t.Run("does nothing when the admin has turned the feature off", func(t *testing.T) {
		setFeature(t, false, model.CollapsedThreadsAlwaysOn)
		defer setFeature(t, true, model.CollapsedThreadsAlwaysOn)
		root := th.CreatePost(t, th.BasicChannel)

		follow(root, th.BasicChannel)

		requireNoMembership(t, root.Id)
	})

	t.Run("does nothing when collapsed reply threads are disabled", func(t *testing.T) {
		setFeature(t, true, model.CollapsedThreadsDisabled)
		defer setFeature(t, true, model.CollapsedThreadsAlwaysOn)
		root := th.CreatePost(t, th.BasicChannel)

		follow(root, th.BasicChannel)

		requireNoMembership(t, root.Id)
	})

	t.Run("does nothing when the user has collapsed reply threads off", func(t *testing.T) {
		setFeature(t, true, model.CollapsedThreadsDefaultOn)
		defer setFeature(t, true, model.CollapsedThreadsAlwaysOn)
		setPreference(t, model.PreferenceNameCollapsedThreadsEnabled, "off")
		defer setPreference(t, model.PreferenceNameCollapsedThreadsEnabled, "on")
		root := th.CreatePost(t, th.BasicChannel)

		follow(root, th.BasicChannel)

		requireNoMembership(t, root.Id)
	})

	t.Run("saving a reaction follows the thread", func(t *testing.T) {
		root := th.CreatePost(t, th.BasicChannel)
		reply := th.CreatePostReply(t, root)

		reaction, appErr := th.App.SaveReactionForPost(th.Context, &model.Reaction{
			UserId:    reactor.Id,
			PostId:    reply.Id,
			EmojiName: "smile",
		})
		require.Nil(t, appErr)
		require.NotNil(t, reaction)

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			membership, err := th.App.Srv().Store().Thread().GetMembershipForUser(reactor.Id, root.Id)
			require.NoError(c, err)
			assert.True(c, membership.Following)
		}, 5*time.Second, 50*time.Millisecond)
	})
}

func TestDeleteReactionForPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := th.CreatePost(t, th.BasicChannel)
	reaction, err := th.App.SaveReactionForPost(th.Context, &model.Reaction{
		UserId:    th.BasicUser.Id,
		PostId:    post.Id,
		EmojiName: "smile",
	})
	require.NotNil(t, reaction)
	require.Nil(t, err)

	t.Run("should delete reaction with mixed case emoji name", func(t *testing.T) {
		reactionToDelete := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    post.Id,
			EmojiName: "sMiLe",
		}

		appErr := th.App.DeleteReactionForPost(th.Context, reactionToDelete)
		require.Nil(t, appErr)

		reactions, err := th.App.GetReactionsForPost(post.Id)
		require.Nil(t, err)
		require.Empty(t, reactions)
	})
}

func TestDeleteReactionForPostWithRestrictedDM(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("cannot delete reaction in restricted DM", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		// Create a post in the DM channel
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}
		post, _, err = th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		reaction := &model.Reaction{
			UserId:    th.BasicUser.Id,
			PostId:    post.Id,
			EmojiName: "smile",
		}

		appErr := th.App.DeleteReactionForPost(th.Context, reaction)
		require.NotNil(t, appErr)
		require.Equal(t, "api.reaction.delete.restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestSharedChannelSyncForReactionActions(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("adding a reaction in a shared channel performs a content sync when sync service is running on that node", func(t *testing.T) {
		th := setupSharedChannels(t).InitBasic(t)

		sharedChannelService := NewMockSharedChannelService(th.Server.GetSharedChannelSyncService())
		th.Server.SetSharedChannelSyncService(sharedChannelService)
		testCluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(testCluster)

		user := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam, WithShared(true))

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user.Id,
			ChannelId: channel.Id,
			Message:   "Hello folks",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err, "Creating a post should not error")

		reaction := &model.Reaction{
			UserId:    user.Id,
			PostId:    post.Id,
			EmojiName: "+1",
		}

		_, err = th.App.SaveReactionForPost(th.Context, reaction)
		require.Nil(t, err, "Adding a reaction should not error")
		assert.Len(t, sharedChannelService.channelNotifications, 2)
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[0])
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[1])
	})

	t.Run("removing a reaction in a shared channel performs a content sync when sync service is running on that node", func(t *testing.T) {
		th := setupSharedChannels(t).InitBasic(t)

		sharedChannelService := NewMockSharedChannelService(th.Server.GetSharedChannelSyncService())
		th.Server.SetSharedChannelSyncService(sharedChannelService)
		testCluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(testCluster)

		user := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam, WithShared(true))

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user.Id,
			ChannelId: channel.Id,
			Message:   "Hello folks",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err, "Creating a post should not error")

		reaction := &model.Reaction{
			UserId:    user.Id,
			PostId:    post.Id,
			EmojiName: "+1",
		}

		err = th.App.DeleteReactionForPost(th.Context, reaction)
		require.Nil(t, err, "Adding a reaction should not error")
		assert.Len(t, sharedChannelService.channelNotifications, 2)
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[0])
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[1])
	})
}

func (th *TestHelper) UpdateConfig(tb testing.TB, f func(*model.Config)) {
	if th.ConfigStore.IsReadOnly() {
		return
	}
	old := th.ConfigStore.Get()
	updated := old.Clone()
	f(updated)
	_, _, err := th.ConfigStore.Set(updated)
	require.NoError(tb, err)
}
