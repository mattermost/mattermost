// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"

	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/platform/shared/filestore"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mail"
)

func getLicWithSkuShortName(skuShortName string) *model.License {
	return &model.License{
		Features: &model.Features{},
		Customer: &model.Customer{
			Name:  "TestName",
			Email: "test@example.com",
		},
		SkuName:      "SKU NAME",
		SkuShortName: skuShortName,
		StartsAt:     model.GetMillis() - 1000,
		ExpiresAt:    model.GetMillis() + 100000,
	}
}

func TestSendNotifications(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	_, appErr := th.App.AddUserToChannel(th.Context, th.BasicUser2, th.BasicChannel, false)
	require.Nil(t, appErr)

	post1, _, createPostErr := th.App.CreatePostMissingChannel(th.Context, &model.Post{
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "@" + th.BasicUser2.Username,
		Type:      model.PostTypeAddToChannel,
		Props:     map[string]any{model.PostPropsAddedUserId: "junk"},
	}, true, true)
	require.Nil(t, createPostErr)

	t.Run("Basic channel", func(t *testing.T) {
		mentions, err := th.App.SendNotifications(th.Context, post1, th.BasicTeam, th.BasicChannel, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)
		require.True(t, slices.Contains(mentions, th.BasicUser2.Id), "mentions", mentions)
	})

	t.Run("license is required for group mention", func(t *testing.T) {
		group := th.CreateGroup(t)
		group.AllowReference = true
		group, updateErr := th.App.UpdateGroup(group)
		require.Nil(t, updateErr)

		_, upsertErr := th.App.UpsertGroupMember(group.Id, th.BasicUser2.Id)
		require.Nil(t, upsertErr)

		groupMentionPost := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   fmt.Sprintf("hello @%s group", *group.Name),
			CreateAt:  model.GetMillis() - 10000,
		}
		groupMentionPost, _, createPostErr := th.App.CreatePost(th.Context, groupMentionPost, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, createPostErr)

		mentions, err := th.App.SendNotifications(th.Context, groupMentionPost, th.BasicTeam, th.BasicChannel, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)
		require.Len(t, mentions, 0)

		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))

		mentions, err = th.App.SendNotifications(th.Context, groupMentionPost, th.BasicTeam, th.BasicChannel, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)
		require.Len(t, mentions, 1)
	})

	t.Run("message in DM generate mention", func(t *testing.T) {
		dm, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		post2, _, appErr := th.App.CreatePostMissingChannel(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dm.Id,
			Message:   "dm message",
		}, true, true)
		require.Nil(t, appErr)

		mentions, err := th.App.SendNotifications(th.Context, post2, th.BasicTeam, dm, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)

		_, appErr = th.App.UpdateActive(th.Context, th.BasicUser2, false)
		require.Nil(t, appErr)
		appErr = th.App.Srv().InvalidateAllCaches()
		require.Nil(t, appErr)

		post3, _, appErr := th.App.CreatePostMissingChannel(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dm.Id,
			Message:   "dm message",
		}, true, true)
		require.Nil(t, appErr)

		mentions, err = th.App.SendNotifications(th.Context, post3, th.BasicTeam, dm, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)

		th.BasicChannel.DeleteAt = 1
		mentions, err = th.App.SendNotifications(th.Context, post1, th.BasicTeam, th.BasicChannel, th.BasicUser, nil, true)
		require.NoError(t, err)
		require.Empty(t, mentions)
	})

	t.Run("message in GM generate mention", func(t *testing.T) {
		users := []*model.User{}
		for range 2 {
			user := th.CreateUser(t)
			users = append(users, user)
		}
		channel := th.CreateGroupChannel(t, users[0], users[1])

		post2, _, appErr := th.App.CreatePostMissingChannel(th.Context, &model.Post{
			UserId:    users[0].Id,
			ChannelId: channel.Id,
			Message:   "gm message",
		}, true, true)
		require.Nil(t, appErr)

		mentions, err := th.App.SendNotifications(th.Context, post2, th.BasicTeam, channel, users[0], nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)

		_, appErr = th.App.UpdateActive(th.Context, users[1], false)
		require.Nil(t, appErr)
		appErr = th.App.Srv().InvalidateAllCaches()
		require.Nil(t, appErr)

		post3, _, appErr := th.App.CreatePostMissingChannel(th.Context, &model.Post{
			UserId:    users[0].Id,
			ChannelId: channel.Id,
			Message:   "gm message",
		}, true, true)
		require.Nil(t, appErr)

		mentions, err = th.App.SendNotifications(th.Context, post3, th.BasicTeam, channel, users[0], nil, true)
		require.NoError(t, err)
		require.NotNil(t, mentions)

		th.BasicChannel.DeleteAt = 1
		mentions, err = th.App.SendNotifications(th.Context, post1, th.BasicTeam, th.BasicChannel, users[0], nil, true)
		require.NoError(t, err)
		require.Empty(t, mentions)
	})

	t.Run("replies to post created by OAuth bot should not notify user", func(t *testing.T) {
		testUserNotNotified := func(t *testing.T, user *model.User) {
			rootPost := &model.Post{
				UserId:    user.Id,
				ChannelId: th.BasicChannel.Id,
				Message:   "a message",
				Props:     model.StringInterface{model.PostPropsOverrideUsername: "a bot"},
			}

			// from_webhook is now server-set via CreatePostFlags rather than client Props;
			// use the flag-based path so the resulting post legitimately carries the marker.
			rootPost, _, appErr := th.App.CreatePost(th.Context, rootPost, th.BasicChannel, model.CreatePostFlags{FromIncomingWebhook: true})
			require.Nil(t, appErr)

			childPost := &model.Post{
				UserId:    th.BasicUser2.Id,
				ChannelId: th.BasicChannel.Id,
				RootId:    rootPost.Id,
				Message:   "a reply",
			}
			childPost, _, appErr = th.App.CreatePostMissingChannel(th.Context, childPost, false, true)
			require.Nil(t, appErr)

			postList := model.PostList{
				Order: []string{rootPost.Id, childPost.Id},
				Posts: map[string]*model.Post{rootPost.Id: rootPost, childPost.Id: childPost},
			}
			mentions, err := th.App.SendNotifications(th.Context, childPost, th.BasicTeam, th.BasicChannel, th.BasicUser2, &postList, true)
			require.NoError(t, err)
			require.False(t, slices.Contains(mentions, user.Id))
		}

		var appErr *model.AppError
		th.BasicUser.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyAny
		th.BasicUser, appErr = th.App.UpdateUser(th.Context, th.BasicUser, false)
		require.Nil(t, appErr)
		t.Run("user wants notifications on all comments", func(t *testing.T) {
			testUserNotNotified(t, th.BasicUser)
		})

		th.BasicUser.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyRoot
		th.BasicUser, appErr = th.App.UpdateUser(th.Context, th.BasicUser, false)
		require.Nil(t, appErr)
		t.Run("user wants notifications on root comment", func(t *testing.T) {
			testUserNotNotified(t, th.BasicUser)
		})
	})
}

func TestSendNotifications_MentionsFollowers(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	sender := th.CreateUser(t)

	th.LinkUserToTeam(t, sender, th.BasicTeam)
	member := th.AddUserToChannel(t, sender, th.BasicChannel)

	eventTypesFilter := []model.WebsocketEventType{model.WebsocketEventPosted}

	t.Run("should inform each user if they were mentioned by a post", func(t *testing.T) {
		messages1, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
		defer closeWS1()

		messages2, closeWS2 := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
		defer closeWS2()

		// First post mentioning the whole channel
		post := &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "@channel",
		}
		_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received1 := <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser.Id}, received1.GetData()["mentions"])

		received2 := <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser2.Id}, received2.GetData()["mentions"])

		// Second post mentioning both users individually
		post = &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   fmt.Sprintf("@%s @%s", th.BasicUser.Username, th.BasicUser2.Username),
		}
		_, err = th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received1 = <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser.Id}, received1.GetData()["mentions"])

		received2 = <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser2.Id}, received2.GetData()["mentions"])

		// Third post mentioning a single user
		post = &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "@" + th.BasicUser.Username,
		}
		_, err = th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received1 = <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser.Id}, received1.GetData()["mentions"])

		received2 = <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assert.Nil(t, received2.GetData()["mentions"])
	})

	t.Run("should inform each user in a group if they were mentioned by a post", func(t *testing.T) {
		// Make the sender a channel_admin because that's needed for group mentions
		originalRoles := member.Roles
		member.Roles = "channel_user channel_admin"
		_, appErr := th.App.UpdateChannelMemberRoles(th.Context, member.ChannelId, member.UserId, member.Roles)
		require.Nil(t, appErr)

		defer func() {
			_, appErr = th.App.UpdateChannelMemberRoles(th.Context, member.ChannelId, member.UserId, originalRoles)
			require.Nil(t, appErr)
		}()

		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuEnterprise))

		// Make a group and add users
		group := th.CreateGroup(t)
		group.AllowReference = true
		group, updateErr := th.App.UpdateGroup(group)
		require.Nil(t, updateErr)

		_, upsertErr := th.App.UpsertGroupMember(group.Id, th.BasicUser.Id)
		require.Nil(t, upsertErr)
		_, upsertErr = th.App.UpsertGroupMember(group.Id, th.BasicUser2.Id)
		require.Nil(t, upsertErr)

		// Set up the websockets
		messages1, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
		defer closeWS1()

		messages2, closeWS2 := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
		defer closeWS2()

		// Confirm permissions for group mentions are correct
		post := &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "@" + *group.Name,
		}
		require.True(t, th.App.allowGroupMentions(th.Context, post))

		// Test sending notifications
		_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received1 := <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser.Id}, received1.GetData()["mentions"])

		received2 := <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser2.Id}, received2.GetData()["mentions"])
	})

	t.Run("should inform each user if they are following a thread that was posted in", func(t *testing.T) {
		t.Log("BasicUser ", th.BasicUser.Id)
		t.Log("sender ", sender.Id)
		messages1, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
		defer closeWS1()

		messages2, closeWS2 := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
		defer closeWS2()

		// Reply to a post made by BasicUser
		post := &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			RootId:    th.BasicPost.Id,
			Message:   "This is a test",
		}

		// Use CreatePost instead of SendNotifications here since we need that to set up some threads state
		_, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		received1 := <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assertUnmarshalsTo(t, []string{th.BasicUser.Id}, received1.GetData()["followers"])

		received2 := <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assert.Nil(t, received2.GetData()["followers"])
	})

	t.Run("should not include broadcast hook information in messages sent to users", func(t *testing.T) {
		messages1, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
		defer closeWS1()

		messages2, closeWS2 := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
		defer closeWS2()

		// For a post mentioning only one user, nobody in the channel should receive information about the broadcast hooks
		post := &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   fmt.Sprintf("@%s", th.BasicUser.Username),
		}
		_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received1 := <-messages1
		require.Equal(t, model.WebsocketEventPosted, received1.EventType())
		assert.Nil(t, received1.GetBroadcast().BroadcastHooks)
		assert.Nil(t, received1.GetBroadcast().BroadcastHookArgs)

		received2 := <-messages2
		require.Equal(t, model.WebsocketEventPosted, received2.EventType())
		assert.Nil(t, received2.GetBroadcast().BroadcastHooks)
		assert.Nil(t, received2.GetBroadcast().BroadcastHookArgs)
	})

	t.Run("should sanitize the post if there is an error", func(t *testing.T) {
		messages, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
		defer closeWS1()

		linkedPostId := "123456789"
		postURL := fmt.Sprintf("%s/%s/pl/%s", th.App.GetSiteURL(), th.BasicTeam.Name, linkedPostId)
		post := &model.Post{
			UserId:    sender.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   postURL,
			Metadata: &model.PostMetadata{
				Embeds: []*model.PostEmbed{
					{
						Type: model.PostEmbedPermalink,
						URL:  postURL,
						Data: &model.PreviewPost{},
					},
				},
			},
		}
		post.SetProps(model.StringInterface{model.PostPropsPreviewedPost: linkedPostId})

		_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, false)
		require.NoError(t, err)

		received := <-messages
		require.Equal(t, model.WebsocketEventPosted, received.EventType())
		receivedPost := &model.Post{}
		err = json.Unmarshal([]byte(received.GetData()["post"].(string)), &receivedPost)
		require.NoError(t, err)
		assert.Equal(t, postURL, receivedPost.Message)
		assert.Nil(t, receivedPost.Metadata.Embeds)
	})
}

func TestSendNotifications_SilentPostBroadcastsPosted(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	bot := th.CreateBot(t)
	botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)
	th.LinkUserToTeam(t, botUser, th.BasicTeam)
	_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
	require.Nil(t, appErr)

	eventTypesFilter := []model.WebsocketEventType{model.WebsocketEventPosted}
	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
	defer closeWS()

	post := &model.Post{
		UserId:    bot.UserId,
		ChannelId: th.BasicChannel.Id,
		Message:   "silent delivery",
	}
	post.AddProp(model.PostPropsSilentNotification, true)
	post.AddProp(model.PostPropsFromBot, "true")

	_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, botUser, nil, false)
	require.NoError(t, err)

	received := <-messages
	require.Equal(t, model.WebsocketEventPosted, received.EventType())
	assert.Equal(t, th.BasicChannel.Id, received.GetBroadcast().ChannelId)

	receivedPost := &model.Post{}
	err = json.Unmarshal([]byte(received.GetData()["post"].(string)), &receivedPost)
	require.NoError(t, err)
	assert.True(t, receivedPost.HasSilentNotification())
	assert.Equal(t, "true", receivedPost.GetProp(model.PostPropsFromBot))
}

func TestCreatePostSilentBroadcastsPostedWithProps(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	bot := th.CreateBot(t)
	botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)
	th.LinkUserToTeam(t, botUser, th.BasicTeam)
	_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
	require.Nil(t, appErr)

	eventTypesFilter := []model.WebsocketEventType{model.WebsocketEventPosted}
	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
	defer closeWS()

	createdPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
		UserId:    bot.UserId,
		ChannelId: th.BasicChannel.Id,
		Message:   "silent via create post",
	}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
	require.Nil(t, appErr)
	require.True(t, createdPost.HasSilentNotification())

	received := <-messages
	require.Equal(t, model.WebsocketEventPosted, received.EventType())

	receivedPost := &model.Post{}
	unmarshalErr := json.Unmarshal([]byte(received.GetData()["post"].(string)), &receivedPost)
	require.NoError(t, unmarshalErr)
	assert.Equal(t, createdPost.Id, receivedPost.Id)
	assert.True(t, receivedPost.HasSilentNotification())
	assert.Equal(t, "true", receivedPost.GetProp(model.PostPropsFromBot))
}

// TestSendNotifications_SilentSkipsGroupMention verifies that a silent @-channel
// mention does not populate the "mentions" field in the broadcast WS event for
// any channel member. Covers the !suppressNotifications guard at the
// allowGroupMentions branch in notification.go.
func TestSendNotifications_SilentSkipsGroupMention(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	bot := th.CreateBot(t)
	botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)
	th.LinkUserToTeam(t, botUser, th.BasicTeam)
	_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
	require.Nil(t, appErr)

	eventTypesFilter := []model.WebsocketEventType{model.WebsocketEventPosted}
	messages1, closeWS1 := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventTypesFilter)
	defer closeWS1()
	messages2, closeWS2 := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventTypesFilter)
	defer closeWS2()

	post := &model.Post{
		UserId:    bot.UserId,
		ChannelId: th.BasicChannel.Id,
		Message:   "@channel heads up",
	}
	post.AddProp(model.PostPropsSilentNotification, true)
	post.AddProp(model.PostPropsFromBot, "true")

	_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, botUser, nil, false)
	require.NoError(t, err)

	// The posted event still broadcasts (for live rendering), but mentions
	// metadata must be absent under silent suppression.
	received1 := <-messages1
	require.Equal(t, model.WebsocketEventPosted, received1.EventType())
	assert.Nil(t, received1.GetData()["mentions"], "silent @channel must not surface mentions for BasicUser")

	received2 := <-messages2
	require.Equal(t, model.WebsocketEventPosted, received2.EventType())
	assert.Nil(t, received2.GetData()["mentions"], "silent @channel must not surface mentions for BasicUser2")
}

// TestSendNotifications_SilentSkipsCRTFollowers verifies that a silent reply
// in a CRT thread does not populate the "followers" field in the broadcast
// WS event. Covers the !suppressNotifications guard around the CRT follower
// path in notification.go.
func TestSendNotifications_SilentSkipsCRTFollowers(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	bot := th.CreateBot(t)
	botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)
	th.LinkUserToTeam(t, botUser, th.BasicTeam)
	_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
	require.Nil(t, appErr)

	// Sanity baseline: a non-silent reply populates followers for the root author.
	baselineFilter := []model.WebsocketEventType{model.WebsocketEventPosted}
	baselineMsgs, baselineClose := connectFakeWebSocket(t, th, th.BasicUser.Id, "", baselineFilter)
	defer baselineClose()

	nonSilent := &model.Post{
		UserId:    bot.UserId,
		ChannelId: th.BasicChannel.Id,
		RootId:    th.BasicPost.Id,
		Message:   "normal reply",
	}
	_, _, appErr = th.App.CreatePost(th.Context, nonSilent, th.BasicChannel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	baseline := <-baselineMsgs
	require.Equal(t, model.WebsocketEventPosted, baseline.EventType())
	require.NotNil(t, baseline.GetData()["followers"], "baseline (non-silent) reply must populate followers — guards against unrelated regression in CRT plumbing")

	// Now the actual silent case: followers must be absent.
	silentMsgs, silentClose := connectFakeWebSocket(t, th, th.BasicUser.Id, "", baselineFilter)
	defer silentClose()

	silent := &model.Post{
		UserId:    bot.UserId,
		ChannelId: th.BasicChannel.Id,
		RootId:    th.BasicPost.Id,
		Message:   "silent reply",
	}
	_, _, appErr = th.App.CreatePost(th.Context, silent, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
	require.Nil(t, appErr)

	receivedSilent := <-silentMsgs
	require.Equal(t, model.WebsocketEventPosted, receivedSilent.EventType())
	assert.Nil(t, receivedSilent.GetData()["followers"], "silent CRT reply must not notify thread followers")
}

func assertUnmarshalsTo(t *testing.T, expected any, actual any) {
	t.Helper()

	val, err := json.Marshal(expected)
	require.NoError(t, err)

	assert.JSONEq(t, string(val), actual.(string))
}

func connectFakeWebSocket(t *testing.T, th *TestHelper, userID string, connectionID string, eventTypes []model.WebsocketEventType) (chan *model.WebSocketEvent, func()) {
	var session *model.Session
	var server *httptest.Server
	var webConn *platform.WebConn

	closeWS := func() {
		if webConn != nil {
			webConn.Close()
		}
		if server != nil {
			server.Close()
		}
		if session != nil {
			err := th.App.RevokeSession(th.Context, session)
			require.NoError(t, err)
		}
	}

	eventTypesSet := make(map[model.WebsocketEventType]bool)
	for _, eventType := range eventTypes {
		eventTypesSet[eventType] = true
	}

	// Create a session for the user's connection
	var appErr *model.AppError
	session, appErr = th.App.CreateSession(th.Context, &model.Session{
		UserId: userID,
	})
	require.Nil(t, appErr)

	// Create a channel and an HTTP server to handle incoming WS events
	messages := make(chan *model.WebSocketEvent)
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := &websocket.Upgrader{}

		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Log("Received error when upgrading WebSocket connection", err)
			return
		}
		defer c.Close()

		for {
			_, reader, err := c.NextReader()
			if err != nil {
				t.Log("Received error when reading from WebSocket connection", err)
				break
			}

			msg, err := model.WebSocketEventFromJSON(reader)
			if err != nil {
				t.Log("Received error when decoding from WebSocket connection", err)
				break
			}

			if !eventTypesSet[msg.EventType()] {
				continue
			}

			messages <- msg
		}
	}))

	// Connect the WebSocket
	d := websocket.Dialer{}
	ws, _, err := d.Dial("ws://"+server.Listener.Addr().String(), nil)
	require.NoError(t, err)

	// Register the WebSocket with the server as a WebConn
	if connectionID == "" {
		connectionID = model.NewId()
	}
	webConn = th.App.Srv().Platform().NewWebConn(&platform.WebConnConfig{
		WebSocket:    ws,
		Session:      *session,
		TFunc:        i18n.IdentityTfunc(),
		Locale:       "en",
		ConnectionID: connectionID,
	}, th.App, th.App.Channels())
	require.NoError(t, th.App.Srv().Platform().HubRegister(webConn))

	// Start reading from it
	go webConn.Pump()

	return messages, closeWS
}

func TestConnectFakeWebSocket(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	teamID := th.BasicTeam.Id
	userID := th.BasicUser.Id

	messages, closeWS := connectFakeWebSocket(t, th, userID, "", []model.WebsocketEventType{model.WebsocketEventPosted, model.WebsocketEventPostEdited})
	defer closeWS()

	msg := model.NewWebSocketEvent(model.WebsocketEventPosted, teamID, "", "", nil, "")
	th.App.Publish(msg)

	msg = model.NewWebSocketEvent(model.WebsocketEventPostEdited, "", "", userID, nil, "")
	msg.Add("key1", "value1")
	msg.Add("key2", 2)
	msg.Add("key3", []string{"three", "trois"})
	th.App.Publish(msg)

	received := <-messages
	require.Equal(t, model.WebsocketEventPosted, received.EventType())
	assert.Equal(t, teamID, received.GetBroadcast().TeamId)

	received = <-messages
	require.Equal(t, model.WebsocketEventPostEdited, received.EventType())
	assert.Equal(t, userID, received.GetBroadcast().UserId)
	// These type changes are annoying but unavoidable because event data is untyped
	assert.Equal(t, map[string]any{
		"key1": "value1",
		"key2": float64(2),
		"key3": []any{"three", "trois"},
	}, received.GetData())
}

func TestSendNotificationsWithManyUsers(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	users := []*model.User{}
	for range 10 {
		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		_, appErr := th.App.AddUserToChannel(th.Context, user, th.BasicChannel, false)
		require.Nil(t, appErr)
		users = append(users, user)
	}

	_, _, appErr1 := th.App.CreatePostMissingChannel(th.Context, &model.Post{
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "@channel",
		Type:      model.PostTypeAddToChannel,
		Props:     map[string]any{model.PostPropsAddedUserId: "junk"},
	}, true, true)
	require.Nil(t, appErr1)

	// Each user should have a mention count of exactly 1 in the DB at this point.
	t.Run("1-mention", func(t *testing.T) {
		for i, user := range users {
			t.Run(fmt.Sprintf("user-%d", i+1), func(t *testing.T) {
				channelUnread, appErr2 := th.Server.Store().Channel().GetChannelUnread(th.BasicChannel.Id, user.Id)
				require.NoError(t, appErr2)
				assert.Equal(t, int64(1), channelUnread.MentionCount)
			})
		}
	})

	_, _, appErr1 = th.App.CreatePostMissingChannel(th.Context, &model.Post{
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "@channel",
		Type:      model.PostTypeAddToChannel,
		Props:     map[string]any{model.PostPropsAddedUserId: "junk"},
	}, true, true)
	require.Nil(t, appErr1)

	// Now each user should have a mention count of exactly 2 in the DB.
	t.Run("2-mentions", func(t *testing.T) {
		for i, user := range users {
			t.Run(fmt.Sprintf("user-%d", i+1), func(t *testing.T) {
				channelUnread, appErr2 := th.Server.Store().Channel().GetChannelUnread(th.BasicChannel.Id, user.Id)
				require.NoError(t, appErr2)
				assert.Equal(t, int64(2), channelUnread.MentionCount)
			})
		}
	})
}

type profileImageReadCounter struct {
	filestore.FileBackend
	path  string
	reads atomic.Int32
}

func (c *profileImageReadCounter) ReadFile(path string) ([]byte, error) {
	if path == c.path {
		c.reads.Add(1)
	}
	return c.FileBackend.ReadFile(path)
}

func TestSendNotificationsReadsSenderProfileImageOnce(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.ConfigureInbucketMail()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.EmailSettings.SendEmailNotifications = true
		*cfg.EmailSettings.EnableEmailBatching = false
	})

	sender := th.BasicUser
	senderImage, appErr := th.App.GetDefaultProfileImage(sender)
	require.Nil(t, appErr)
	_, appErr = th.App.WriteFile(bytes.NewReader(senderImage), getProfileImagePath(sender.Id))
	require.Nil(t, appErr)

	counter := &profileImageReadCounter{
		FileBackend: th.App.Srv().FileBackend(),
		path:        getProfileImagePath(sender.Id),
	}
	require.NoError(t, platform.SetFileStore(counter)(th.App.Srv().Platform()))
	t.Cleanup(func() {
		require.NoError(t, platform.SetFileStore(counter.FileBackend)(th.App.Srv().Platform()))
	})

	var recipients []*model.User
	var mentions []string
	for range 3 {
		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, th.BasicChannel)
		recipients = append(recipients, user)
		mentions = append(mentions, "@"+user.Username)
	}

	post, err := th.App.Srv().Store().Post().Save(th.Context, &model.Post{
		UserId:    sender.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   strings.Join(mentions, " "),
	})
	require.NoError(t, err)

	_, err = th.App.SendNotifications(th.Context, post, th.BasicTeam, th.BasicChannel, sender, nil, true)
	require.NoError(t, err)

	for _, recipient := range recipients {
		var mailbox mail.JSONMessageHeaderInbucket
		require.Eventually(t, func() bool {
			mailbox, err = mail.GetMailBox(recipient.Email)
			return err == nil && len(mailbox) > 0
		}, 10*time.Second, 200*time.Millisecond, "no notification email reached %s", recipient.Email)

		message, err := mail.GetMessageFromMailbox(recipient.Email, mailbox[0].ID)
		require.NoError(t, err)
		require.Len(t, message.Attachments, 1, "the email to %s should embed the sender's profile image", recipient.Email)
		assert.Equal(t, "user-avatar.png", message.Attachments[0].Filename)
		assert.Equal(t, senderImage, message.Attachments[0].Bytes)
	}

	assert.Equal(t, int32(1), counter.reads.Load(), "the sender's profile image should be read once per post, not once per recipient")
}

func TestSendOutOfChannelMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel

	user1 := th.BasicUser
	user2 := th.BasicUser2

	t.Run("should send ephemeral post when there is an out of channel mention", func(t *testing.T) {
		post := &model.Post{}
		potentialMentions := []string{user2.Username}

		sent, err := th.App.sendOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.True(t, sent)
	})

	t.Run("should not send ephemeral post when there are no out of channel mentions", func(t *testing.T) {
		post := &model.Post{}
		potentialMentions := []string{"not a user"}

		sent, err := th.App.sendOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.False(t, sent)
	})

	t.Run("should send ephemeral post when there is an out of team mention", func(t *testing.T) {
		outOfTeamUser := th.CreateUser(t)
		post := &model.Post{}
		potentialMentions := []string{outOfTeamUser.Username}

		sent, err := th.App.sendOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.True(t, sent)
	})
}

func TestFilterOutOfChannelMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel

	user1 := th.BasicUser
	user2 := th.BasicUser2
	user3 := th.CreateUser(t)
	guest := th.CreateGuest(t)
	user4 := th.CreateUser(t)
	guestAndUser4Channel := th.CreateChannel(t, th.BasicTeam)
	defer func() {
		appErr := th.App.PermanentDeleteUser(th.Context, guest)
		require.Nil(t, appErr)
	}()
	th.LinkUserToTeam(t, user3, th.BasicTeam)
	th.LinkUserToTeam(t, user4, th.BasicTeam)
	th.LinkUserToTeam(t, guest, th.BasicTeam)
	_, appErr := th.App.AddUserToChannel(th.Context, guest, channel, false)
	require.Nil(t, appErr)
	_, appErr = th.App.AddUserToChannel(th.Context, user4, guestAndUser4Channel, false)
	require.Nil(t, appErr)
	_, appErr = th.App.AddUserToChannel(th.Context, guest, guestAndUser4Channel, false)
	require.Nil(t, appErr)

	t.Run("should return users not in the channel", func(t *testing.T) {
		post := &model.Post{}
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Len(t, outOfChannelUsers, 2)
		assert.True(t, (outOfChannelUsers[0].Id == user2.Id || outOfChannelUsers[1].Id == user2.Id))
		assert.True(t, (outOfChannelUsers[0].Id == user3.Id || outOfChannelUsers[1].Id == user3.Id))
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should return no results for system messages", func(t *testing.T) {
		post := &model.Post{Type: model.PostTypeJoinChannel}
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Nil(t, outOfTeamUsers)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should return no results for silent posts", func(t *testing.T) {
		// A silent post must not trigger the "did you mean to invite X?"
		// ephemeral that goes to the poster, so the helper returns nil
		// for all three categories regardless of channel membership.
		post := &model.Post{}
		post.AddProp(model.PostPropsSilentNotification, true)
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Nil(t, outOfTeamUsers)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("force notification overrides silent for out-of-channel mentions", func(t *testing.T) {
		// IsNotificationSuppressed returns false when force is set, so the
		// helper must run its normal logic and surface user3 (out-of-channel).
		post := &model.Post{}
		post.AddProp(model.PostPropsSilentNotification, true)
		post.AddProp(model.PostPropsForceNotification, model.NewId())
		potentialMentions := []string{user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfChannelUsers, 1)
		assert.Equal(t, user3.Id, outOfChannelUsers[0].Id)
		// Normal-logic fall-through returns an initialized empty slice for
		// outOfTeamUsers (mirrors the "should return users not in the channel" case).
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should return users not in the team", func(t *testing.T) {
		notThisTeamUser1 := th.CreateUser(t)
		notThisTeamUser2 := th.CreateUser(t)
		post := &model.Post{}
		potentialMentions := []string{notThisTeamUser1.Username, notThisTeamUser2.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 2)
		assert.Nil(t, outOfChannelUsers)
		assert.True(t, (outOfTeamUsers[0].Id == notThisTeamUser1.Id || outOfTeamUsers[1].Id == notThisTeamUser1.Id))
		assert.True(t, (outOfTeamUsers[0].Id == notThisTeamUser2.Id || outOfTeamUsers[1].Id == notThisTeamUser2.Id))
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should return only visible users not in the channel (for guests)", func(t *testing.T) {
		post := &model.Post{}
		potentialMentions := []string{user2.Username, user3.Username, user4.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, guest, post, channel, potentialMentions)

		require.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		require.Len(t, outOfChannelUsers, 1)
		assert.Equal(t, user4.Id, outOfChannelUsers[0].Id)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return results for a system message", func(t *testing.T) {
		post := &model.Post{
			Type: model.PostTypeAddRemove,
		}
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return results for a direct message", func(t *testing.T) {
		post := &model.Post{}
		directChannel := &model.Channel{
			Type: model.ChannelTypeDirect,
		}
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, directChannel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return results for a group message", func(t *testing.T) {
		post := &model.Post{}
		groupChannel := &model.Channel{
			Type: model.ChannelTypeGroup,
		}
		potentialMentions := []string{user2.Username, user3.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, groupChannel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return inactive users", func(t *testing.T) {
		inactiveUser := th.CreateUser(t)
		inactiveUser, appErr := th.App.UpdateActive(th.Context, inactiveUser, false)
		require.Nil(t, appErr)

		post := &model.Post{}
		potentialMentions := []string{inactiveUser.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return bot users", func(t *testing.T) {
		botUser := th.CreateBot(t)

		post := &model.Post{}
		potentialMentions := []string{botUser.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should not return results for non-existent users", func(t *testing.T) {
		post := &model.Post{}
		potentialMentions := []string{"foo", "bar"}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, channel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Nil(t, outOfChannelUsers)
		assert.Nil(t, outOfGroupUsers)
	})

	t.Run("should separate users not in the channel from users not in the group", func(t *testing.T) {
		nonChannelMember := th.CreateUser(t)
		th.LinkUserToTeam(t, nonChannelMember, th.BasicTeam)
		nonGroupMember := th.CreateUser(t)
		th.LinkUserToTeam(t, nonGroupMember, th.BasicTeam)

		group := th.CreateGroup(t)
		_, appErr := th.App.UpsertGroupMember(group.Id, th.BasicUser.Id)
		require.Nil(t, appErr)
		_, appErr = th.App.UpsertGroupMember(group.Id, nonChannelMember.Id)
		require.Nil(t, appErr)

		constrainedChannel := th.CreateChannel(t, th.BasicTeam)
		constrainedChannel.GroupConstrained = new(true)
		constrainedChannel, appErr = th.App.UpdateChannel(th.Context, constrainedChannel)
		require.Nil(t, appErr)

		_, appErr = th.App.UpsertGroupSyncable(&model.GroupSyncable{
			GroupId:    group.Id,
			Type:       model.GroupSyncableTypeChannel,
			SyncableId: constrainedChannel.Id,
		})
		require.Nil(t, appErr)

		post := &model.Post{}
		potentialMentions := []string{nonChannelMember.Username, nonGroupMember.Username}

		outOfTeamUsers, outOfChannelUsers, outOfGroupUsers, err := th.App.filterOutOfChannelMentions(th.Context, user1, post, constrainedChannel, potentialMentions)

		assert.NoError(t, err)
		assert.Len(t, outOfTeamUsers, 0)
		assert.Len(t, outOfChannelUsers, 1)
		assert.Equal(t, nonChannelMember.Id, outOfChannelUsers[0].Id)
		assert.Len(t, outOfGroupUsers, 1)
		assert.Equal(t, nonGroupMember.Id, outOfGroupUsers[0].Id)
	})
}

func TestGetExplicitMentions(t *testing.T) {
	mainHelper.Parallel(t)
	id1 := model.NewId()
	id2 := model.NewId()
	id3 := model.NewId()

	groupID1 := model.NewId()

	for name, tc := range map[string]struct {
		Message     string
		Attachments []*model.MessageAttachment
		Keywords    map[string][]string
		Groups      map[string]*model.Group
		Expected    *MentionResults
	}{
		"Nobody": {
			Message:  "this is a message",
			Keywords: map[string][]string{},
			Expected: &MentionResults{},
		},
		"NonexistentUser": {
			Message: "this is a message for @user",
			Expected: &MentionResults{
				OtherPotentialMentions: []string{"user"},
			},
		},
		"OnePerson": {
			Message:  "this is a message for @user",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithPeriodAtEndOfUsername": {
			Message:  "this is a message for @user.name.",
			Keywords: map[string][]string{"@user.name.": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithPeriodAtEndOfUsernameButNotSimilarName": {
			Message:  "this is a message for @user.name.",
			Keywords: map[string][]string{"@user.name.": {id1}, "@user.name": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonAtEndOfSentence": {
			Message:  "this is a message for @user.",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithoutAtMention": {
			Message:  "this is a message for @user",
			Keywords: map[string][]string{"this": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
				OtherPotentialMentions: []string{"user"},
			},
		},
		"OnePersonWithPeriodAfter": {
			Message:  "this is a message for @user.",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithPeriodBefore": {
			Message:  "this is a message for .@user",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithColonAfter": {
			Message:  "this is a message for @user:",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithColonBefore": {
			Message:  "this is a message for :@user",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithHyphenAfter": {
			Message:  "this is a message for @user.",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"OnePersonWithHyphenBefore": {
			Message:  "this is a message for -@user",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultiplePeopleWithOneWord": {
			Message:  "this is a message for @user",
			Keywords: map[string][]string{"@user": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
				},
			},
		},
		"OneOfMultiplePeople": {
			Message:  "this is a message for @user",
			Keywords: map[string][]string{"@user": {id1}, "@mention": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultiplePeopleWithMultipleWords": {
			Message:  "this is an @mention for @user",
			Keywords: map[string][]string{"@user": {id1}, "@mention": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
				},
			},
		},
		"Channel": {
			Message:  "this is an message for @channel",
			Keywords: map[string][]string{"@channel": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				ChannelMentioned: true,
			},
		},

		"ChannelWithColonAtEnd": {
			Message:  "this is a message for @channel:",
			Keywords: map[string][]string{"@channel": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				ChannelMentioned: true,
			},
		},
		"CapitalizedChannel": {
			Message:  "this is an message for @cHaNNeL",
			Keywords: map[string][]string{"@channel": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				ChannelMentioned: true,
			},
		},
		"All": {
			Message:  "this is an message for @all",
			Keywords: map[string][]string{"@all": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				AllMentioned: true,
			},
		},
		"AllWithColonAtEnd": {
			Message:  "this is a message for @all:",
			Keywords: map[string][]string{"@all": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				AllMentioned: true,
			},
		},
		"CapitalizedAll": {
			Message:  "this is an message for @ALL",
			Keywords: map[string][]string{"@all": {id1, id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: ChannelMention,
					id2: ChannelMention,
				},
				AllMentioned: true,
			},
		},
		"UserWithPeriod": {
			Message:  "user.period doesn't complicate things at all by including periods in their username",
			Keywords: map[string][]string{"user.period": {id1}, "user": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"AtUserWithColonAtEnd": {
			Message:  "this is a message for @user:",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"AtUserWithPeriodAtEndOfSentence": {
			Message:  "this is a message for @user.period.",
			Keywords: map[string][]string{"@user.period": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"UserWithPeriodAtEndOfSentence": {
			Message:  "this is a message for user.period.",
			Keywords: map[string][]string{"user.period": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"UserWithColonAtEnd": {
			Message:  "this is a message for user:",
			Keywords: map[string][]string{"user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"PotentialOutOfChannelUser": {
			Message:  "this is an message for @potential and @user",
			Keywords: map[string][]string{"@user": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
				OtherPotentialMentions: []string{"potential"},
			},
		},
		"PotentialOutOfChannelUserWithPeriod": {
			Message: "this is an message for @potential.user",
			Expected: &MentionResults{
				OtherPotentialMentions: []string{"potential.user"},
			},
		},
		"InlineCode": {
			Message:  "`this shouldn't mention @channel at all`",
			Keywords: map[string][]string{},
			Expected: &MentionResults{},
		},
		"FencedCodeBlock": {
			Message:  "```\nthis shouldn't mention @channel at all\n```",
			Keywords: map[string][]string{},
			Expected: &MentionResults{},
		},
		"Emphasis": {
			Message:  "*@aaa @bbb @ccc*",
			Keywords: map[string][]string{"@aaa": {id1}, "@bbb": {id2}, "@ccc": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
					id3: KeywordMention,
				},
			},
		},
		"StrongEmphasis": {
			Message:  "**@aaa @bbb @ccc**",
			Keywords: map[string][]string{"@aaa": {id1}, "@bbb": {id2}, "@ccc": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
					id3: KeywordMention,
				},
			},
		},
		"Strikethrough": {
			Message:  "~~@aaa @bbb @ccc~~",
			Keywords: map[string][]string{"@aaa": {id1}, "@bbb": {id2}, "@ccc": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
					id3: KeywordMention,
				},
			},
		},
		"Heading": {
			Message:  "### @aaa",
			Keywords: map[string][]string{"@aaa": {id1}, "@bbb": {id2}, "@ccc": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"BlockQuote": {
			Message:  "> @aaa",
			Keywords: map[string][]string{"@aaa": {id1}, "@bbb": {id2}, "@ccc": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"Emoji": {
			Message:  ":smile:",
			Keywords: map[string][]string{"smile": {id1}, "smiley": {id2}, "smiley_cat": {id3}},
			Expected: &MentionResults{},
		},
		"NotEmoji": {
			Message:  "smile",
			Keywords: map[string][]string{"smile": {id1}, "smiley": {id2}, "smiley_cat": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"UnclosedEmoji": {
			Message:  ":smile",
			Keywords: map[string][]string{"smile": {id1}, "smiley": {id2}, "smiley_cat": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"UnopenedEmoji": {
			Message:  "smile:",
			Keywords: map[string][]string{"smile": {id1}, "smiley": {id2}, "smiley_cat": {id3}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"IndentedCodeBlock": {
			Message:  "    this shouldn't mention @channel at all",
			Keywords: map[string][]string{},
			Expected: &MentionResults{},
		},
		"LinkTitle": {
			Message:  `[foo](this "shouldn't mention @channel at all")`,
			Keywords: map[string][]string{},
			Expected: &MentionResults{},
		},
		"MalformedInlineCode": {
			Message:  "`this should mention @channel``",
			Keywords: map[string][]string{},
			Expected: &MentionResults{
				ChannelMentioned: true,
			},
		},
		"MultibyteCharacter": {
			Message:  "My name is 萌",
			Keywords: map[string][]string{"萌": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultibyteCharacterAtBeginningOfSentence": {
			Message:  "이메일을 보내다.",
			Keywords: map[string][]string{"이메일": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultibyteCharacterInPartOfSentence": {
			Message:  "我爱吃番茄炒饭",
			Keywords: map[string][]string{"番茄": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultibyteCharacterAtEndOfSentence": {
			Message:  "こんにちは、世界",
			Keywords: map[string][]string{"世界": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"MultibyteCharacterTwiceInSentence": {
			Message:  "石橋さんが石橋を渡る",
			Keywords: map[string][]string{"石橋": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},

		// The following tests cover cases where the message mentions @user.name, so we shouldn't assume that
		// the user might be intending to mention some @user that isn't in the channel.
		"Don't include potential mention that's part of an actual mention (without trailing period)": {
			Message:  "this is an message for @user.name",
			Keywords: map[string][]string{"@user.name": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"Don't include potential mention that's part of an actual mention (with trailing period)": {
			Message:  "this is an message for @user.name.",
			Keywords: map[string][]string{"@user.name": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"Don't include potential mention that's part of an actual mention (with multiple trailing periods)": {
			Message:  "this is an message for @user.name...",
			Keywords: map[string][]string{"@user.name": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"Don't include potential mention that's part of an actual mention (containing and followed by multiple periods)": {
			Message:  "this is an message for @user...name...",
			Keywords: map[string][]string{"@user...name": {id1}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
				},
			},
		},
		"should include the mentions from attachment text and preText": {
			Message: "this is an message for @user1",
			Attachments: []*model.MessageAttachment{
				{
					Text:    "this is a message For @user2",
					Pretext: "this is a message for @here",
				},
			},
			Keywords: map[string][]string{"@user1": {id1}, "@user2": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
				},
				HereMentioned: true,
			},
		},
		"should include the mentions from attachment field values and titles": {
			Message: "this is a message",
			Attachments: []*model.MessageAttachment{
				{
					Fields: []*model.MessageAttachmentField{
						{
							Title: "@user1",
							Value: "@user2",
						},
					},
				},
			},
			Keywords: map[string][]string{"@user1": {id1}, "@user2": {id2}},
			Expected: &MentionResults{
				Mentions: map[string]MentionType{
					id1: KeywordMention,
					id2: KeywordMention,
				},
			},
		},
		"Name on keywords is a prefix of a mention": {
			Message:  "@other @test-two",
			Keywords: map[string][]string{"@test": {model.NewId()}},
			Expected: &MentionResults{
				OtherPotentialMentions: []string{"other", "test-two"},
			},
		},
		"Name on mentions is a prefix of other mention": {
			Message:  "@other-one @other @other-two",
			Keywords: nil,
			Expected: &MentionResults{
				OtherPotentialMentions: []string{"other-one", "other", "other-two"},
			},
		},
		"No groups": {
			Message: "@nothing",
			Groups:  map[string]*model.Group{},
			Expected: &MentionResults{
				Mentions:               nil,
				OtherPotentialMentions: []string{"nothing"},
			},
		},
		"No matching groups": {
			Message: "@nothing",
			Groups:  map[string]*model.Group{groupID1: {Id: groupID1, Name: new("engineering")}},
			Expected: &MentionResults{
				Mentions:               nil,
				GroupMentions:          nil,
				OtherPotentialMentions: []string{"nothing"},
			},
		},
		"matching group with no @": {
			Message: "engineering",
			Groups:  map[string]*model.Group{groupID1: {Id: groupID1, Name: new("engineering")}},
			Expected: &MentionResults{
				Mentions:               nil,
				GroupMentions:          nil,
				OtherPotentialMentions: nil,
			},
		},
		"matching group with preceding @": {
			Message: "@engineering",
			Groups:  map[string]*model.Group{groupID1: {Id: groupID1, Name: new("engineering")}},
			Expected: &MentionResults{
				Mentions: nil,
				GroupMentions: map[string]MentionType{
					groupID1: GroupMention,
				},
			},
		},
		"matching upper case group with preceding @": {
			Message: "@Engineering",
			Groups:  map[string]*model.Group{groupID1: {Id: groupID1, Name: new("engineering")}},
			Expected: &MentionResults{
				Mentions: nil,
				GroupMentions: map[string]MentionType{
					groupID1: GroupMention,
				},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			post := &model.Post{
				Message: tc.Message,
				Props: model.StringInterface{
					model.PostPropsAttachments: tc.Attachments,
				},
			}

			m := getExplicitMentions(post, mapsToMentionKeywords(tc.Keywords, tc.Groups), true)

			assert.EqualValues(t, tc.Expected, m)
		})
	}

	t.Run("mm blocks disabled omits interactive mentions", func(t *testing.T) {
		userID := model.NewId()

		post := &model.Post{
			Message: "hello",
			Props: model.StringInterface{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "text", "text": "ping @user from mm_blocks"},
				},
			},
		}
		keywords := mapsToMentionKeywords(map[string][]string{"@user": {userID}}, nil)

		withBlocks := getExplicitMentions(post, keywords, true)
		require.Len(t, withBlocks.Mentions, 1)
		require.Equal(t, KeywordMention, withBlocks.Mentions[userID])

		withoutBlocks := getExplicitMentions(post, keywords, false)
		require.Empty(t, withoutBlocks.Mentions)
	})
}

func TestGetExplicitMentionsAtHere(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("Boundary cases", func(t *testing.T) {
		// test all the boundary cases that we know can break up terms (and those that we know won't)
		cases := map[string]bool{
			"":          false,
			"here":      false,
			"@here":     true,
			" @here ":   true,
			"\n@here\n": true,
			"!@here!":   true,
			"#@here#":   true,
			"$@here$":   true,
			"%@here%":   true,
			"^@here^":   true,
			"&@here&":   true,
			"*@here*":   true,
			"(@here(":   true,
			")@here)":   true,
			"-@here-":   true,
			"_@here_":   true,
			"=@here=":   true,
			"+@here+":   true,
			"[@here[":   true,
			"{@here{":   true,
			"]@here]":   true,
			"}@here}":   true,
			"\\@here\\": true,
			"|@here|":   true,
			";@here;":   true,
			"@here:":    true,
			":@here:":   false, // This case shouldn't trigger a mention since it follows the format of reactions e.g. :word:
			"'@here'":   true,
			"\"@here\"": true,
			",@here,":   true,
			"<@here<":   true,
			".@here.":   true,
			">@here>":   true,
			"/@here/":   true,
			"?@here?":   true,
			"`@here`":   false, // This case shouldn't mention since it's a code block
			"~@here~":   true,
			"@HERE":     true,
			"@hERe":     true,
		}
		for message, shouldMention := range cases {
			post := &model.Post{Message: message}
			m := getExplicitMentions(post, nil, true)
			require.False(t, m.HereMentioned && !shouldMention, "shouldn't have mentioned @here with \"%v\"")
			require.False(t, !m.HereMentioned && shouldMention, "should've mentioned @here with \"%v\"")
		}
	})

	t.Run("Mention @here and someone", func(t *testing.T) {
		id := model.NewId()
		m := getExplicitMentions(
			&model.Post{Message: "@here @user @potential"},
			mapsToMentionKeywords(map[string][]string{"@user": {id}}, nil),
			true,
		)
		require.True(t, m.HereMentioned, "should've mentioned @here with \"@here @user\"")
		require.Len(t, m.Mentions, 1)
		require.Equal(t, KeywordMention, m.Mentions[id], "should've mentioned @user with \"@here @user\"")
		require.Equal(t, len(m.OtherPotentialMentions), 1, "should've potential mentions for @potential")
		assert.Equal(t, "potential", m.OtherPotentialMentions[0])
	})

	t.Run("Username ending with period", func(t *testing.T) {
		id := model.NewId()
		m := getExplicitMentions(
			&model.Post{Message: "@potential. test"},
			mapsToMentionKeywords(map[string][]string{"@user": {id}}, nil),
			true,
		)
		require.Equal(t, len(m.OtherPotentialMentions), 1, "should've potential mentions for @potential")
		assert.Equal(t, "potential", m.OtherPotentialMentions[0])
	})
}

func TestAllowChannelMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id}

	t.Run("should return true for a regular post with few channel members", func(t *testing.T) {
		allowChannelMentions := th.App.allowChannelMentions(th.Context, post, 5)
		assert.True(t, allowChannelMentions)
	})

	t.Run("should return false for a channel header post", func(t *testing.T) {
		headerChangePost := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: model.PostTypeHeaderChange}
		allowChannelMentions := th.App.allowChannelMentions(th.Context, headerChangePost, 5)
		assert.False(t, allowChannelMentions)
	})

	t.Run("should return false for a channel purpose post", func(t *testing.T) {
		purposeChangePost := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: model.PostTypePurposeChange}
		allowChannelMentions := th.App.allowChannelMentions(th.Context, purposeChangePost, 5)
		assert.False(t, allowChannelMentions)
	})

	t.Run("should return false for a regular post with many channel members", func(t *testing.T) {
		allowChannelMentions := th.App.allowChannelMentions(th.Context, post, int(*th.App.Config().TeamSettings.MaxNotificationsPerChannel)+1)
		assert.False(t, allowChannelMentions)
	})

	t.Run("should return false for a post where the post user does not have USE_CHANNEL_MENTIONS permission", func(t *testing.T) {
		defer th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)
		th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
		th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)
		allowChannelMentions := th.App.allowChannelMentions(th.Context, post, 5)
		assert.False(t, allowChannelMentions)
	})
}

func TestAllowGroupMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id}

	t.Run("should return false without the correct license sku short name", func(t *testing.T) {
		tests := map[string]struct {
			license *model.License
			want    bool
		}{
			"no license":                        {nil, false},
			"license with wrong SKU short name": {getLicWithSkuShortName("foobar"), false},
			"'professional' license":            {getLicWithSkuShortName(model.LicenseShortSkuProfessional), true},
			"'enterprise' license":              {getLicWithSkuShortName(model.LicenseShortSkuEnterprise), true},
		}

		for name, tc := range tests {
			t.Run(name, func(t *testing.T) {
				th.App.Srv().SetLicense(tc.license)
				got := th.App.allowGroupMentions(th.Context, post)
				assert.Equal(t, tc.want, got)
			})
		}
	})

	// we set the enterprise license for the rest of the tests
	th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuEnterprise))

	t.Run("should return true for a regular post with few channel members", func(t *testing.T) {
		allowGroupMentions := th.App.allowGroupMentions(th.Context, post)
		assert.True(t, allowGroupMentions)
	})

	t.Run("should return false for a channel header post", func(t *testing.T) {
		headerChangePost := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: model.PostTypeHeaderChange}
		allowGroupMentions := th.App.allowGroupMentions(th.Context, headerChangePost)
		assert.False(t, allowGroupMentions)
	})

	t.Run("should return false for a channel purpose post", func(t *testing.T) {
		purposeChangePost := &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Type: model.PostTypePurposeChange}
		allowGroupMentions := th.App.allowGroupMentions(th.Context, purposeChangePost)
		assert.False(t, allowGroupMentions)
	})

	t.Run("should return false for a post where the post user does not have USE_GROUP_MENTIONS permission", func(t *testing.T) {
		defer func() {
			th.AddPermissionToRole(t, model.PermissionUseGroupMentions.Id, model.ChannelUserRoleId)
			th.AddPermissionToRole(t, model.PermissionUseGroupMentions.Id, model.ChannelAdminRoleId)
		}()
		th.RemovePermissionFromRole(t, model.PermissionUseGroupMentions.Id, model.ChannelUserRoleId)
		th.RemovePermissionFromRole(t, model.PermissionUseGroupMentions.Id, model.ChannelAdminRoleId)
		allowGroupMentions := th.App.allowGroupMentions(th.Context, post)
		assert.False(t, allowGroupMentions)
	})
}

func TestGetMentionKeywords(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	// user with username or custom mentions enabled
	user1 := &model.User{
		Id:        model.NewId(),
		FirstName: "First",
		Username:  "User",
		NotifyProps: map[string]string{
			"mention_keys": "User,@User,MENTION",
		},
	}
	mentionableUser1ID := mentionableUserID(user1.Id)

	channelMemberNotifyPropsMap1Off := map[string]model.StringMap{
		user1.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}

	profiles := map[string]*model.User{user1.Id: user1}
	keywords := th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap1Off, nil)
	require.Len(t, keywords, 3, "should've returned three mention keywords")

	ids, ok := keywords["user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser1ID, ids[0], "should've returned mention key of user")
	ids, ok = keywords["@user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser1ID, ids[0], "should've returned mention key of @user")
	ids, ok = keywords["mention"]
	require.True(t, ok)
	require.Equal(t, mentionableUser1ID, ids[0], "should've returned mention key of mention")

	// user with first name mention enabled
	user2 := &model.User{
		Id:        model.NewId(),
		FirstName: "First",
		Username:  "User",
		NotifyProps: map[string]string{
			"first_name": "true",
		},
	}
	mentionableUser2ID := mentionableUserID(user2.Id)

	channelMemberNotifyPropsMap2Off := map[string]model.StringMap{
		user2.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}

	profiles = map[string]*model.User{user2.Id: user2}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap2Off, nil)
	require.Len(t, keywords, 2, "should've returned two mention keyword")

	ids, ok = keywords["First"]
	require.True(t, ok)
	require.Equal(t, mentionableUser2ID, ids[0], "should've returned mention key of First")

	// user with @channel/@all mentions enabled
	user3 := &model.User{
		Id:        model.NewId(),
		FirstName: "First",
		Username:  "User",
		NotifyProps: map[string]string{
			"channel": "true",
		},
	}
	mentionableUser3ID := mentionableUserID(user3.Id)

	// Channel-wide mentions are not ignored on channel level
	channelMemberNotifyPropsMap3Off := map[string]model.StringMap{
		user3.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}
	profiles = map[string]*model.User{user3.Id: user3}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap3Off, nil)
	require.Len(t, keywords, 3, "should've returned three mention keywords")
	ids, ok = keywords["@channel"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @channel")
	ids, ok = keywords["@all"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @all")

	// Channel member notify props is set to default
	channelMemberNotifyPropsMapDefault := map[string]model.StringMap{
		user3.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsDefault,
		},
	}
	profiles = map[string]*model.User{user3.Id: user3}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMapDefault, nil)
	require.Len(t, keywords, 3, "should've returned three mention keywords")
	ids, ok = keywords["@channel"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @channel")
	ids, ok = keywords["@all"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @all")

	// Channel member notify props is empty
	channelMemberNotifyPropsMapEmpty := map[string]model.StringMap{}
	profiles = map[string]*model.User{user3.Id: user3}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMapEmpty, nil)
	require.Len(t, keywords, 3, "should've returned three mention keywords")
	ids, ok = keywords["@channel"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @channel")
	ids, ok = keywords["@all"]
	require.True(t, ok)
	require.Equal(t, mentionableUser3ID, ids[0], "should've returned mention key of @all")

	// Channel-wide mentions are ignored channel level
	channelMemberNotifyPropsMap3On := map[string]model.StringMap{
		user3.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOn,
		},
	}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap3On, nil)
	require.NotEmpty(t, keywords, "should've not returned any keywords")

	// user with all types of mentions enabled
	user4 := &model.User{
		Id:        model.NewId(),
		FirstName: "First",
		Username:  "User",
		NotifyProps: map[string]string{
			"mention_keys": "User,@User,MENTION",
			"first_name":   "true",
			"channel":      "true",
		},
	}
	mentionableUser4ID := mentionableUserID(user4.Id)

	// Channel-wide mentions are not ignored on channel level
	channelMemberNotifyPropsMap4Off := map[string]model.StringMap{
		user4.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}

	profiles = map[string]*model.User{user4.Id: user4}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap4Off, nil)
	require.Len(t, keywords, 6, "should've returned six mention keywords")
	ids, ok = keywords["user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of user")
	ids, ok = keywords["@user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of @user")
	ids, ok = keywords["mention"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of mention")
	ids, ok = keywords["First"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of First")
	ids, ok = keywords["@channel"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of @channel")
	ids, ok = keywords["@all"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of @all")

	// Channel-wide mentions are ignored on channel level
	channelMemberNotifyPropsMap4On := map[string]model.StringMap{
		user4.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOn,
		},
	}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap4On, nil)
	require.Len(t, keywords, 4, "should've returned four mention keywords")
	ids, ok = keywords["user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of user")
	ids, ok = keywords["@user"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of @user")
	ids, ok = keywords["mention"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of mention")
	ids, ok = keywords["First"]
	require.True(t, ok)
	require.Equal(t, mentionableUser4ID, ids[0], "should've returned mention key of First")

	dupCount := func(list []MentionableID) map[MentionableID]int {
		duplicate_frequency := make(map[MentionableID]int)

		for _, item := range list {
			// check if the item/element exist in the duplicate_frequency map

			_, exist := duplicate_frequency[item]

			if exist {
				duplicate_frequency[item] += 1 // increase counter by 1 if already in the map
			} else {
				duplicate_frequency[item] = 1 // else start counting from 1
			}
		}
		return duplicate_frequency
	}

	// multiple users but no more than MaxNotificationsPerChannel
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.MaxNotificationsPerChannel = 4 })
	profiles = map[string]*model.User{
		user1.Id: user1,
		user2.Id: user2,
		user3.Id: user3,
		user4.Id: user4,
	}
	// Channel-wide mentions are not ignored on channel level for all users
	channelMemberNotifyPropsMap5Off := map[string]model.StringMap{
		user1.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
		user2.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
		user3.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
		user4.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMap5Off, nil)
	require.Len(t, keywords, 6, "should've returned six mention keywords")
	ids, ok = keywords["user"]
	require.True(t, ok)
	require.Len(t, ids, 2)
	require.False(t, ids[0] != mentionableUser1ID && ids[1] != mentionableUser1ID, "should've mentioned user1  with user")
	require.False(t, ids[0] != mentionableUser4ID && ids[1] != mentionableUser4ID, "should've mentioned user4  with user")
	idsMap := dupCount(keywords["@user"])
	require.True(t, ok)
	require.Len(t, idsMap, 4)
	require.Equal(t, idsMap[mentionableUser1ID], 2, "should've mentioned user1 with @user")
	require.Equal(t, idsMap[mentionableUser4ID], 2, "should've mentioned user4 with @user")

	ids, ok = keywords["mention"]
	require.True(t, ok)
	require.Len(t, ids, 2)
	require.False(t, ids[0] != mentionableUser1ID && ids[1] != mentionableUser1ID, "should've mentioned user1 with mention")
	require.False(t, ids[0] != mentionableUser4ID && ids[1] != mentionableUser4ID, "should've mentioned user4 with mention")
	ids, ok = keywords["First"]
	require.True(t, ok)
	require.Len(t, ids, 2)
	require.False(t, ids[0] != mentionableUser2ID && ids[1] != mentionableUser2ID, "should've mentioned user2 with First")
	require.False(t, ids[0] != mentionableUser4ID && ids[1] != mentionableUser4ID, "should've mentioned user4 with First")
	ids, ok = keywords["@channel"]
	require.True(t, ok)
	require.Len(t, ids, 2)
	require.False(t, ids[0] != mentionableUser3ID && ids[1] != mentionableUser3ID, "should've mentioned user3 with @channel")
	require.False(t, ids[0] != mentionableUser4ID && ids[1] != mentionableUser4ID, "should've mentioned user4 with @channel")
	ids, ok = keywords["@all"]
	require.True(t, ok)
	require.Len(t, ids, 2)
	require.False(t, ids[0] != mentionableUser3ID && ids[1] != mentionableUser3ID, "should've mentioned user3 with @all")
	require.False(t, ids[0] != mentionableUser4ID && ids[1] != mentionableUser4ID, "should've mentioned user4 with @all")

	// multiple users and more than MaxNotificationsPerChannel
	keywords = th.App.getMentionKeywordsInChannel(profiles, false, channelMemberNotifyPropsMap4Off, nil)
	require.Len(t, keywords, 4, "should've returned four mention keywords")
	_, ok = keywords["@channel"]
	require.False(t, ok, "should not have mentioned any user with @channel")
	_, ok = keywords["@all"]
	require.False(t, ok, "should not have mentioned any user with @all")
	_, ok = keywords["@here"]
	require.False(t, ok, "should not have mentioned any user with @here")
	// no special mentions
	profiles = map[string]*model.User{
		user1.Id: user1,
	}
	keywords = th.App.getMentionKeywordsInChannel(profiles, false, channelMemberNotifyPropsMap4Off, nil)
	require.Len(t, keywords, 3, "should've returned three mention keywords")
	ids, ok = keywords["user"]
	require.True(t, ok)
	require.Len(t, ids, 1)
	require.Equal(t, mentionableUser1ID, ids[0], "should've mentioned user1 with user")
	ids, ok = keywords["@user"]

	require.True(t, ok)
	require.Len(t, ids, 2)
	require.Equal(t, mentionableUser1ID, ids[0], "should've mentioned user1 twice with @user")
	require.Equal(t, mentionableUser1ID, ids[1], "should've mentioned user1 twice with @user")

	ids, ok = keywords["mention"]
	require.True(t, ok)
	require.Len(t, ids, 1)
	require.Equal(t, mentionableUser1ID, ids[0], "should've mentioned user1 with user")

	_, ok = keywords["First"]
	require.False(t, ok, "should not have mentioned user1 with First")
	_, ok = keywords["@channel"]
	require.False(t, ok, "should not have mentioned any user with @channel")
	_, ok = keywords["@all"]
	require.False(t, ok, "should not have mentioned any user with @all")
	_, ok = keywords["@here"]
	require.False(t, ok, "should not have mentioned any user with @here")

	// user with empty mention keys
	userNoMentionKeys := &model.User{
		Id:        model.NewId(),
		FirstName: "First",
		Username:  "User",
		NotifyProps: map[string]string{
			"mention_keys": ",",
		},
	}

	channelMemberNotifyPropsMapEmptyOff := map[string]model.StringMap{
		userNoMentionKeys.Id: {
			"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
		},
	}

	profiles = map[string]*model.User{userNoMentionKeys.Id: userNoMentionKeys}
	keywords = th.App.getMentionKeywordsInChannel(profiles, true, channelMemberNotifyPropsMapEmptyOff, nil)
	assert.Equal(t, 1, len(keywords), "should've returned one mention keyword")
	ids, ok = keywords["@user"]
	assert.True(t, ok)
	assert.Equal(t, mentionableUserID(userNoMentionKeys.Id), ids[0], "should've returned mention key of @user")
}

func TestGetMentionKeywords_Groups(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	userID1 := model.NewId()
	userID2 := model.NewId()
	mentionableUserID1 := mentionableUserID(userID1)
	mentionableUserID2 := mentionableUserID(userID2)

	for name, tc := range map[string]struct {
		Profiles                 map[string]*model.User
		DisallowChannelMentions  bool
		ChannelMemberNotifyProps map[string]model.StringMap
		Groups                   map[string]*model.Group
		Expected                 MentionKeywords
	}{
		"user with username or custom mentions enabled": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"mention_keys": "User,@User,MENTION",
					},
				},
			},
			Expected: MentionKeywords{
				"user":    {mentionableUserID1},
				"@user":   {mentionableUserID1, mentionableUserID1}, // lol
				"mention": {mentionableUserID1},
			},
		},
		"user with first name mentioned": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"first_name": "true",
					},
				},
			},
			Expected: MentionKeywords{
				"First": {mentionableUserID1},
				"@user": {mentionableUserID1},
			},
		},
		"user with @channel/@all mentions enabled account-wide": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"channel": "true",
					},
				},
			},
			ChannelMemberNotifyProps: map[string]model.StringMap{
				userID1: {
					"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
				},
			},
			Expected: MentionKeywords{
				"@all":     {mentionableUserID1},
				"@channel": {mentionableUserID1},
				"@user":    {mentionableUserID1},
			},
		},
		"user with @channel/@all mentions enabled account-wide and default notify props": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"channel": "true",
					},
				},
			},
			ChannelMemberNotifyProps: map[string]model.StringMap{
				userID1: {
					"ignore_channel_mentions": model.IgnoreChannelMentionsDefault,
				},
			},
			Expected: MentionKeywords{
				"@all":     {mentionableUserID1},
				"@channel": {mentionableUserID1},
				"@user":    {mentionableUserID1},
			},
		},
		"user with @channel/@all mentions enabled account-wide and empty channel notify props": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"channel": "true",
					},
				},
			},
			Expected: MentionKeywords{
				"@all":     {mentionableUserID1},
				"@channel": {mentionableUserID1},
				"@user":    {mentionableUserID1},
			},
		},
		"user with @channel/@all mentions enabled account-wide but ignored for channel": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"channel": "true",
					},
				},
			},
			ChannelMemberNotifyProps: map[string]model.StringMap{
				userID1: {
					"ignore_channel_mentions": model.IgnoreChannelMentionsOn,
				},
			},
			Expected: MentionKeywords{
				"@user": {mentionableUserID1},
			},
		},
		"user with all types of mentions enabled": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"mention_keys": "User,@User,MENTION",
						"first_name":   "true",
						"channel":      "true",
					},
				},
			},
			ChannelMemberNotifyProps: map[string]model.StringMap{
				userID1: {
					"ignore_channel_mentions": model.IgnoreChannelMentionsOff,
				},
			},
			Expected: MentionKeywords{
				"@all":     {mentionableUserID1},
				"@channel": {mentionableUserID1},
				"@user":    {mentionableUserID1, mentionableUserID1},
				"First":    {mentionableUserID1},
				"mention":  {mentionableUserID1},
				"user":     {mentionableUserID1},
			},
		},
		"user with all types of mentions enabled but channel mentions ignored for channel": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"mention_keys": "User,@User,MENTION",
						"first_name":   "true",
						"channel":      "true",
					},
				},
			},
			ChannelMemberNotifyProps: map[string]model.StringMap{
				userID1: {
					"ignore_channel_mentions": model.IgnoreChannelMentionsOn,
				},
			},
			Expected: MentionKeywords{
				"@user":   {mentionableUserID1, mentionableUserID1},
				"First":   {mentionableUserID1},
				"mention": {mentionableUserID1},
				"user":    {mentionableUserID1},
			},
		},
		"multiple users": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"mention_keys": "User,@User,MENTION",
						"first_name":   "true",
						"channel":      "true",
					},
				},
				userID2: {
					Id:        userID2,
					FirstName: "Second",
					Username:  "UserTwo",
					NotifyProps: map[string]string{
						"mention_keys": "UserTwo,@UserTwo",
						"first_name":   "true",
						"channel":      "true",
					},
				},
			},
			Expected: MentionKeywords{
				"@all":     {mentionableUserID1, mentionableUserID2},
				"@channel": {mentionableUserID1, mentionableUserID2},
				"@user":    {mentionableUserID1, mentionableUserID1},
				"@usertwo": {mentionableUserID2, mentionableUserID2},
				"First":    {mentionableUserID1},
				"mention":  {mentionableUserID1},
				"Second":   {mentionableUserID2},
				"user":     {mentionableUserID1},
				"usertwo":  {mentionableUserID2},
			},
		},
		"user with empty mention keys": {
			Profiles: map[string]*model.User{
				userID1: {
					Id:        userID1,
					FirstName: "First",
					Username:  "User",
					NotifyProps: map[string]string{
						"mention_keys": ",",
					},
				},
			},
			Expected: MentionKeywords{
				"@user": {mentionableUserID1},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			keywords := th.App.getMentionKeywordsInChannel(
				tc.Profiles,
				!tc.DisallowChannelMentions,
				tc.ChannelMemberNotifyProps,
				tc.Groups,
			)

			require.Equal(t, len(tc.Expected), len(keywords))
			for keyword, ids := range tc.Expected {
				assert.ElementsMatch(t, ids, keywords[keyword])
			}
		})
	}
}

func TestPostAllStrings(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("attachmentMentionSources", func(t *testing.T) {
		attachmentWithTextAndPreText := model.MessageAttachment{
			Text:    "@here with mentions",
			Pretext: "@Channel some comment for the channel",
		}

		attachmentWithOutPreText := model.MessageAttachment{
			Text: "some text",
			Fields: []*model.MessageAttachmentField{
				{
					Title: "field title",
					Value: "field value",
				},
			},
		}
		attachments := []*model.MessageAttachment{
			&attachmentWithTextAndPreText,
			&attachmentWithOutPreText,
		}

		post := &model.Post{
			Message: "This is the message",
			Props: model.StringInterface{
				model.PostPropsAttachments: attachments,
			},
		}
		expectedFields := []string{
			"This is the message",
			"@here with mentions",
			"@Channel some comment for the channel",
			"some text",
			"field title",
			"field value",
		}

		assert.Equal(t, expectedFields, post.AllStrings(model.AllStringsOptions{}))
	})
}

func TestPostNotificationGetChannelName(t *testing.T) {
	mainHelper.Parallel(t)
	sender := &model.User{Id: model.NewId(), Username: "sender", FirstName: "Sender", LastName: "Sender", Nickname: "Sender"}
	recipient := &model.User{Id: model.NewId(), Username: "recipient", FirstName: "Recipient", LastName: "Recipient", Nickname: "Recipient"}
	otherUser := &model.User{Id: model.NewId(), Username: "other", FirstName: "Other", LastName: "Other", Nickname: "Other"}
	profileMap := map[string]*model.User{
		sender.Id:    sender,
		recipient.Id: recipient,
		otherUser.Id: otherUser,
	}

	for name, testCase := range map[string]struct {
		channel     *model.Channel
		nameFormat  string
		recipientId string
		expected    string
	}{
		"regular channel": {
			channel:  &model.Channel{Type: model.ChannelTypeOpen, Name: "channel", DisplayName: "My Channel"},
			expected: "My Channel",
		},
		"direct channel, unspecified": {
			channel:  &model.Channel{Type: model.ChannelTypeDirect},
			expected: "@sender",
		},
		"direct channel, username": {
			channel:    &model.Channel{Type: model.ChannelTypeDirect},
			nameFormat: model.ShowUsername,
			expected:   "@sender",
		},
		"direct channel, full name": {
			channel:    &model.Channel{Type: model.ChannelTypeDirect},
			nameFormat: model.ShowFullName,
			expected:   "Sender Sender",
		},
		"direct channel, nickname": {
			channel:    &model.Channel{Type: model.ChannelTypeDirect},
			nameFormat: model.ShowNicknameFullName,
			expected:   "Sender",
		},
		"group channel, unspecified": {
			channel:  &model.Channel{Type: model.ChannelTypeGroup},
			expected: "other, sender",
		},
		"group channel, username": {
			channel:    &model.Channel{Type: model.ChannelTypeGroup},
			nameFormat: model.ShowUsername,
			expected:   "other, sender",
		},
		"group channel, full name": {
			channel:    &model.Channel{Type: model.ChannelTypeGroup},
			nameFormat: model.ShowFullName,
			expected:   "Other Other, Sender Sender",
		},
		"group channel, nickname": {
			channel:    &model.Channel{Type: model.ChannelTypeGroup},
			nameFormat: model.ShowNicknameFullName,
			expected:   "Other, Sender",
		},
		"group channel, not excluding current user": {
			channel:     &model.Channel{Type: model.ChannelTypeGroup},
			nameFormat:  model.ShowNicknameFullName,
			expected:    "Other, Sender",
			recipientId: "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			notification := &PostNotification{
				Channel:    testCase.channel,
				Sender:     sender,
				ProfileMap: profileMap,
			}

			recipientId := recipient.Id
			if testCase.recipientId != "" {
				recipientId = testCase.recipientId
			}

			assert.Equal(t, testCase.expected, notification.GetChannelName(testCase.nameFormat, recipientId))
		})
	}
}

func TestPostNotificationGetSenderName(t *testing.T) {
	mainHelper.Parallel(t)

	defaultChannel := &model.Channel{Type: model.ChannelTypeOpen}
	defaultPost := &model.Post{Props: model.StringInterface{}}
	sender := &model.User{Id: model.NewId(), Username: "sender", FirstName: "Sender", LastName: "Sender", Nickname: "Sender"}

	overriddenPost := &model.Post{
		Props: model.StringInterface{
			model.PostPropsOverrideUsername: "Overridden",
			model.PostPropsFromWebhook:      "true",
		},
	}

	overriddenPost2 := &model.Post{
		Props: model.StringInterface{
			model.PostPropsOverrideUsername: nil,
			model.PostPropsFromWebhook:      "true",
		},
	}

	overriddenPost3 := &model.Post{
		Props: model.StringInterface{
			model.PostPropsOverrideUsername: 10,
			model.PostPropsFromWebhook:      "true",
		},
	}

	for name, testCase := range map[string]struct {
		channel        *model.Channel
		post           *model.Post
		nameFormat     string
		allowOverrides bool
		expected       string
	}{
		"name format unspecified": {
			expected: "@" + sender.Username,
		},
		"name format username": {
			nameFormat: model.ShowUsername,
			expected:   "@" + sender.Username,
		},
		"name format full name": {
			nameFormat: model.ShowFullName,
			expected:   sender.FirstName + " " + sender.LastName,
		},
		"name format nickname": {
			nameFormat: model.ShowNicknameFullName,
			expected:   sender.Nickname,
		},
		"system message": {
			post:     &model.Post{Type: model.PostSystemMessagePrefix + "custom"},
			expected: i18n.T("system.message.name"),
		},
		"overridden username": {
			post:           overriddenPost,
			allowOverrides: true,
			expected:       overriddenPost.GetProp(model.PostPropsOverrideUsername).(string),
		},
		"overridden username, direct channel": {
			channel:        &model.Channel{Type: model.ChannelTypeDirect},
			post:           overriddenPost,
			allowOverrides: true,
			expected:       "@" + sender.Username,
		},
		"overridden username, overrides disabled": {
			post:           overriddenPost,
			allowOverrides: false,
			expected:       "@" + sender.Username,
		},
		"nil override_username": {
			post:           overriddenPost2,
			allowOverrides: true,
			expected:       "@" + sender.Username,
		},
		"integer override_username": {
			post:           overriddenPost3,
			allowOverrides: true,
			expected:       "@" + sender.Username,
		},
	} {
		t.Run(name, func(t *testing.T) {
			channel := defaultChannel
			if testCase.channel != nil {
				channel = testCase.channel
			}

			post := defaultPost
			if testCase.post != nil {
				post = testCase.post
			}

			notification := &PostNotification{
				Channel: channel,
				Post:    post,
				Sender:  sender,
			}

			assert.Equal(t, testCase.expected, notification.GetSenderName(testCase.nameFormat, testCase.allowOverrides))
		})
	}
}

func TestGetNotificationNameFormat(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("show full name on", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PrivacySettings.ShowFullName = true
			*cfg.TeamSettings.TeammateNameDisplay = model.ShowFullName
		})

		assert.Equal(t, model.ShowFullName, th.App.GetNotificationNameFormat(th.BasicUser))
	})

	t.Run("show full name off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PrivacySettings.ShowFullName = false
			*cfg.TeamSettings.TeammateNameDisplay = model.ShowFullName
		})

		assert.Equal(t, model.ShowUsername, th.App.GetNotificationNameFormat(th.BasicUser))
	})
}

func TestUserAllowsEmail(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	t.Run("should return true", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOffline(user.Id, true, false)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.True(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: "some-post-type"}))
	})

	t.Run("should return false in case the status is ONLINE", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOnline(user.Id, true)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: "some-post-type"}))
	})

	t.Run("should return false in case the EMAIL_NOTIFY_PROP is false", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOffline(user.Id, true, false)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      "false",
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: "some-post-type"}))
	})

	t.Run("should return false in case the MARK_UNREAD_NOTIFY_PROP is CHANNEL_MARK_UNREAD_MENTION", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOffline(user.Id, true, false)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadMention,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: "some-post-type"}))
	})

	t.Run("should return false in case the Post type is POST_AUTO_RESPONDER", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOffline(user.Id, true, false)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: model.PostTypeAutoResponder}))
	})

	t.Run("should return false in case the status is STATUS_OUT_OF_OFFICE", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusOutOfOffice(user.Id)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: model.PostTypeAutoResponder}))
	})

	t.Run("should return false in case the status is STATUS_ONLINE", func(t *testing.T) {
		user := th.CreateUser(t)

		th.App.SetStatusDoNotDisturb(user.Id)

		channelMemberNotificationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotificationProps, &model.Post{Type: model.PostTypeAutoResponder}))
	})

	t.Run("should return false in the case user is a bot", func(t *testing.T) {
		user := th.CreateUser(t)

		_, appErr := th.App.ConvertUserToBot(th.Context, user)
		require.Nil(t, appErr)

		channelMemberNotifcationProps := model.StringMap{
			model.EmailNotifyProp:      model.ChannelNotifyDefault,
			model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
		}

		assert.False(t, th.App.userAllowsEmail(th.Context, user, channelMemberNotifcationProps, &model.Post{Type: model.PostTypeAutoResponder}))
	})
}

func TestUserAllowsEmailAccessControlTeamMembership(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	props := model.StringMap{
		model.EmailNotifyProp:      model.ChannelNotifyDefault,
		model.MarkUnreadNotifyProp: model.ChannelMarkUnreadAll,
	}

	t.Run("removal DM does not email", func(t *testing.T) {
		user := th.CreateUser(t)
		th.App.SetStatusOffline(user.Id, true, false)

		assert.False(t, th.App.userAllowsEmail(th.Context, user, props, &model.Post{Type: model.PostTypeAccessControlTeamRemoval}))
	})

	t.Run("addition DM does not email", func(t *testing.T) {
		user := th.CreateUser(t)
		th.App.SetStatusOffline(user.Id, true, false)

		assert.False(t, th.App.userAllowsEmail(th.Context, user, props, &model.Post{Type: model.PostTypeAccessControlTeamAddition}))
	})

	// Scoped to the two ABAC types: another system DM still emails.
	t.Run("other system DM still emails", func(t *testing.T) {
		user := th.CreateUser(t)
		th.App.SetStatusOffline(user.Id, true, false)

		assert.True(t, th.App.userAllowsEmail(th.Context, user, props, &model.Post{Type: model.PostTypeAddToTeam}))
	})
}

func TestInsertGroupMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	team := th.BasicTeam
	channel := th.BasicChannel
	group := th.CreateGroup(t)
	group.DisplayName = "engineering"
	group.Name = new("engineering")
	group, err := th.App.UpdateGroup(group)
	require.Nil(t, err)

	groupChannelMember := th.CreateUser(t)
	th.LinkUserToTeam(t, groupChannelMember, team)
	_, appErr := th.App.AddUserToChannel(th.Context, groupChannelMember, channel, false)
	require.Nil(t, appErr)
	_, err = th.App.UpsertGroupMember(group.Id, groupChannelMember.Id)
	require.Nil(t, err)

	senderGroupChannelMember := th.CreateUser(t)
	th.LinkUserToTeam(t, senderGroupChannelMember, team)
	_, appErr = th.App.AddUserToChannel(th.Context, senderGroupChannelMember, channel, false)
	require.Nil(t, appErr)
	_, err = th.App.UpsertGroupMember(group.Id, senderGroupChannelMember.Id)
	require.Nil(t, err)

	nonGroupChannelMember := th.CreateUser(t)
	th.LinkUserToTeam(t, nonGroupChannelMember, team)
	_, appErr = th.App.AddUserToChannel(th.Context, nonGroupChannelMember, channel, false)
	require.Nil(t, appErr)

	nonChannelGroupMember := th.CreateUser(t)
	th.LinkUserToTeam(t, nonChannelGroupMember, team)
	_, err = th.App.UpsertGroupMember(group.Id, nonChannelGroupMember.Id)
	require.Nil(t, err)

	groupWithNoMembers := th.CreateGroup(t)
	groupWithNoMembers.DisplayName = "marketing"
	groupWithNoMembers.Name = new("marketing")
	groupWithNoMembers, err = th.App.UpdateGroup(groupWithNoMembers)
	require.Nil(t, err)

	profileMap := map[string]*model.User{groupChannelMember.Id: groupChannelMember, senderGroupChannelMember.Id: senderGroupChannelMember, nonGroupChannelMember.Id: nonGroupChannelMember}

	t.Run("should add expected mentions for users part of the mentioned group sender in group", func(t *testing.T) {
		mentions := &MentionResults{}
		usersMentioned, err := th.App.insertGroupMentions(senderGroupChannelMember.Id, group, channel, profileMap, mentions)
		require.Nil(t, err)
		require.Equal(t, usersMentioned, true)

		// Ensure group member that is also a channel member is added to the mentions list.
		require.Equal(t, len(mentions.Mentions), 1)
		_, found := mentions.Mentions[groupChannelMember.Id]
		require.Equal(t, found, true)

		// Ensure group member that is not a channel member is added to the other potential mentions list.
		require.Equal(t, len(mentions.OtherPotentialMentions), 1)
		require.Equal(t, mentions.OtherPotentialMentions[0], nonChannelGroupMember.Username)
	})

	t.Run("should add expected mentions for users part of the mentioned group sender not in group", func(t *testing.T) {
		mentions := &MentionResults{}
		usersMentioned, err := th.App.insertGroupMentions(nonGroupChannelMember.Id, group, channel, profileMap, mentions)
		require.Nil(t, err)
		require.Equal(t, usersMentioned, true)

		// Ensure group member that is also a channel member is added to the mentions list.
		require.Equal(t, 2, len(mentions.Mentions))
		_, found := mentions.Mentions[groupChannelMember.Id]
		require.Equal(t, found, true)
		_, found = mentions.Mentions[senderGroupChannelMember.Id]
		require.Equal(t, found, true)

		// Ensure group member that is not a channel member is added to the other potential mentions list.
		require.Equal(t, len(mentions.OtherPotentialMentions), 1)
		require.Equal(t, mentions.OtherPotentialMentions[0], nonChannelGroupMember.Username)
	})

	t.Run("should add no expected or potential mentions if the group has no users ", func(t *testing.T) {
		mentions := &MentionResults{}
		usersMentioned, err := th.App.insertGroupMentions(senderGroupChannelMember.Id, groupWithNoMembers, channel, profileMap, mentions)
		require.Nil(t, err)
		require.Equal(t, usersMentioned, false)

		// Ensure no mentions are added for a group with no users
		require.Equal(t, len(mentions.Mentions), 0)
		require.Equal(t, len(mentions.OtherPotentialMentions), 0)
	})

	t.Run("should keep existing mentions", func(t *testing.T) {
		mentions := &MentionResults{}
		_, appErr := th.App.insertGroupMentions(senderGroupChannelMember.Id, group, channel, profileMap, mentions)
		require.Nil(t, appErr)
		_, appErr = th.App.insertGroupMentions(senderGroupChannelMember.Id, groupWithNoMembers, channel, profileMap, mentions)
		require.Nil(t, appErr)

		// Ensure mentions from group are kept after running with groupWithNoMembers
		require.Equal(t, len(mentions.Mentions), 1)
		require.Equal(t, len(mentions.OtherPotentialMentions), 1)
	})

	t.Run("should return true if no members mentioned while in group or direct message channel", func(t *testing.T) {
		mentions := &MentionResults{}
		emptyProfileMap := make(map[string]*model.User)

		groupChannel := &model.Channel{Type: model.ChannelTypeGroup}
		usersMentioned, appErr := th.App.insertGroupMentions(senderGroupChannelMember.Id, group, groupChannel, emptyProfileMap, mentions)
		require.Nil(t, appErr)
		// Ensure group channel with no group members mentioned always returns true
		require.Equal(t, usersMentioned, true)
		require.Equal(t, len(mentions.Mentions), 0)

		directChannel := &model.Channel{Type: model.ChannelTypeDirect}
		usersMentioned, appErr = th.App.insertGroupMentions(senderGroupChannelMember.Id, group, directChannel, emptyProfileMap, mentions)
		require.Nil(t, appErr)
		// Ensure direct channel with no group members mentioned always returns true
		require.Equal(t, usersMentioned, true)
		require.Equal(t, len(mentions.Mentions), 0)
	})

	t.Run("should add mentions for members while in group channel", func(t *testing.T) {
		groupChannel, err := th.App.CreateGroupChannel(th.Context, []string{groupChannelMember.Id, nonGroupChannelMember.Id, th.BasicUser.Id}, groupChannelMember.Id)
		require.Nil(t, err)

		mentions := &MentionResults{}
		_, appErr := th.App.insertGroupMentions(senderGroupChannelMember.Id, group, groupChannel, profileMap, mentions)
		require.Nil(t, appErr)

		require.Equal(t, len(mentions.Mentions), 1)
		_, found := mentions.Mentions[groupChannelMember.Id]
		require.Equal(t, found, true)
	})
}

func TestGetGroupsAllowedForReferenceInChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	var err *model.AppError

	team := th.BasicTeam
	channel := th.BasicChannel
	group1 := th.CreateGroup(t)

	t.Run("should return empty map when no groups with allow reference", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(channel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 0)
	})

	group1.AllowReference = true
	group1, err = th.App.UpdateGroup(group1)
	require.Nil(t, err)

	group2 := th.CreateGroup(t)
	t.Run("should only return groups with allow reference", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(channel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 1)
		require.Nil(t, groupsMap[group2.Id])
		require.Equal(t, groupsMap[group1.Id], group1)
	})

	group2.AllowReference = true
	group2, err = th.App.UpdateGroup(group2)
	require.Nil(t, err)

	// Create a custom group
	customGroupId := model.NewId()
	customGroup, err := th.App.CreateGroup(&model.Group{
		DisplayName:    customGroupId,
		Name:           new("name" + customGroupId),
		Source:         model.GroupSourceCustom,
		Description:    "description_" + customGroupId,
		AllowReference: true,
		RemoteId:       nil,
	})
	assert.Nil(t, err)

	u1 := th.BasicUser
	_, err = th.App.UpsertGroupMember(customGroup.Id, u1.Id)
	assert.Nil(t, err)

	customGroup, err = th.App.GetGroup(customGroup.Id, &model.GetGroupOpts{IncludeMemberCount: true}, nil)
	assert.Nil(t, err)

	// Sync first group to constrained channel
	constrainedChannel := th.CreateChannel(t, th.BasicTeam)
	constrainedChannel.GroupConstrained = new(true)
	constrainedChannel, err = th.App.UpdateChannel(th.Context, constrainedChannel)
	require.Nil(t, err)
	_, err = th.App.UpsertGroupSyncable(&model.GroupSyncable{
		GroupId:    group1.Id,
		Type:       model.GroupSyncableTypeChannel,
		SyncableId: constrainedChannel.Id,
	})
	require.Nil(t, err)

	t.Run("should return only groups synced to channel and custom groups if channel is group constrained", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(constrainedChannel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 2)
		require.Nil(t, groupsMap[group2.Id])
		require.Equal(t, groupsMap[group1.Id], group1)
		require.Equal(t, groupsMap[customGroup.Id], customGroup)
	})

	// Create a third ldap group not synced with a team or channel
	group3 := th.CreateGroup(t)
	group3.AllowReference = true
	group3, err = th.App.UpdateGroup(group3)
	require.Nil(t, err)

	// Sync group2 to the team
	team.GroupConstrained = new(true)
	team, err = th.App.UpdateTeam(team)
	require.Nil(t, err)
	_, err = th.App.UpsertGroupSyncable(&model.GroupSyncable{
		GroupId:    group2.Id,
		Type:       model.GroupSyncableTypeTeam,
		SyncableId: team.Id,
	})
	require.Nil(t, err)

	t.Run("should return union of custom groups, groups synced to team and any channels if team is group constrained", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(channel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 3)
		require.Nil(t, groupsMap[group3.Id])
		require.Equal(t, groupsMap[group2.Id], group2)
		require.Equal(t, groupsMap[group1.Id], group1)
		require.Equal(t, groupsMap[customGroup.Id], customGroup)
	})

	t.Run("should return only subset of custom groups and groups synced to channel for group constrained channel when team is also group constrained", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(constrainedChannel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 2)
		require.Nil(t, groupsMap[group3.Id])
		require.Nil(t, groupsMap[group2.Id])
		require.Equal(t, groupsMap[group1.Id], group1)
		require.Equal(t, groupsMap[customGroup.Id], customGroup)
	})

	team.GroupConstrained = new(false)
	team, err = th.App.UpdateTeam(team)
	require.Nil(t, err)

	t.Run("should return all groups when team and channel are not group constrained", func(t *testing.T) {
		groupsMap, nErr := th.App.getGroupsAllowedForReferenceInChannel(channel, team)
		require.NoError(t, nErr)
		require.Len(t, groupsMap, 4)
		require.Equal(t, groupsMap[group1.Id], group1)
		require.Equal(t, groupsMap[group2.Id], group2)
		require.Equal(t, groupsMap[group3.Id], group3)
		require.Equal(t, groupsMap[customGroup.Id], customGroup)
	})
}

func TestReplyPostNotificationsWithCRT(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("Reply posts only shows badges for explicit mentions in collapsed threads", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		u1 := th.BasicUser
		u2 := th.BasicUser2
		c1 := th.BasicChannel
		th.AddUserToChannel(t, u2, c1)

		// Enable "Trigger notifications on messages in
		// reply threads that I start or participate in"
		// for the second user
		oldValue := th.BasicUser2.NotifyProps[model.CommentsNotifyProp]
		newNotifyProps := th.BasicUser2.NotifyProps
		newNotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyAny
		u2, appErr := th.App.PatchUser(th.Context, th.BasicUser2.Id, &model.UserPatch{NotifyProps: newNotifyProps}, false)
		require.Nil(t, appErr)
		require.Equal(t, model.CommentsNotifyAny, u2.NotifyProps[model.CommentsNotifyProp])
		defer func() {
			newNotifyProps := th.BasicUser2.NotifyProps
			newNotifyProps[model.CommentsNotifyProp] = oldValue
			_, nAppErr := th.App.PatchUser(th.Context, th.BasicUser2.Id, &model.UserPatch{NotifyProps: newNotifyProps}, false)
			require.Nil(t, nAppErr)
		}()

		// Enable CRT

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})

		rootPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}
		rpost, _, appErr := th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost1 := &model.Post{
			ChannelId: c1.Id,
			Message:   "reply post by user2",
			UserId:    u2.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost1, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost2 := &model.Post{
			ChannelId: c1.Id,
			Message:   "reply post by user1",
			UserId:    u1.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost2, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		threadMembership, appErr := th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
		require.Nil(t, appErr)
		thread, appErr := th.App.GetThreadForUser(th.Context, threadMembership, false)
		require.Nil(t, appErr)
		// Then: with notifications set to "all" we should
		// not see a mention badge
		require.Equal(t, int64(0), thread.UnreadMentions)
		// Then: last post is still marked as unread
		require.Equal(t, int64(1), thread.UnreadReplies)
	})

	t.Run("Replies to post created by webhook should not auto-follow webhook creator", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})

		user := th.BasicUser

		rootPost := &model.Post{
			UserId:    user.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "a message",
			Props:     model.StringInterface{model.PostPropsOverrideUsername: "a bot"},
		}

		// from_webhook is now server-set via CreatePostFlags rather than client Props;
		// use the flag-based path so the resulting post legitimately carries the marker.
		rootPost, _, appErr := th.App.CreatePost(th.Context, rootPost, th.BasicChannel, model.CreatePostFlags{FromIncomingWebhook: true})
		require.Nil(t, appErr)

		childPost := &model.Post{
			UserId:    th.BasicUser2.Id,
			ChannelId: th.BasicChannel.Id,
			RootId:    rootPost.Id,
			Message:   "a reply",
		}
		childPost, _, appErr = th.App.CreatePostMissingChannel(th.Context, childPost, false, true)
		require.Nil(t, appErr)

		postList := model.PostList{
			Order: []string{rootPost.Id, childPost.Id},
			Posts: map[string]*model.Post{rootPost.Id: rootPost, childPost.Id: childPost},
		}
		mentions, err := th.App.SendNotifications(th.Context, childPost, th.BasicTeam, th.BasicChannel, th.BasicUser2, &postList, true)
		require.NoError(t, err)
		assert.False(t, slices.Contains(mentions, user.Id))

		membership, err := th.App.GetThreadMembershipForUser(user.Id, rootPost.Id)
		assert.Error(t, err)
		assert.Nil(t, membership)
	})

	t.Run("should not auto follow when the original poster is no longer a channel member", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		u1 := th.BasicUser
		u2 := th.BasicUser2
		c1 := th.BasicChannel
		th.AddUserToChannel(t, u2, c1)

		// Enable CRT
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})

		rootPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}
		rpost, _, appErr := th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// Remove user1 from the channel
		appErr = th.App.RemoveUserFromChannel(th.Context, u1.Id, u1.Id, c1)
		require.Nil(t, appErr)

		replyPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "reply post by user2",
			UserId:    u2.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// Ensure user1 is not auto-following the thread
		threadMembership, appErr := th.App.GetThreadMembershipForUser(u1.Id, rpost.Id)
		require.NotNil(t, appErr)
		require.Nil(t, threadMembership)
	})
}

func TestChannelAutoFollowThreads(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	u3 := th.CreateUser(t)
	th.LinkUserToTeam(t, u3, th.BasicTeam)
	c1 := th.BasicChannel
	th.AddUserToChannel(t, u2, c1)
	th.AddUserToChannel(t, u3, c1)

	// Set auto-follow for user 2
	member, appErr := th.App.UpdateChannelMemberNotifyProps(th.Context, map[string]string{model.ChannelAutoFollowThreads: model.ChannelAutoFollowThreadsOn}, c1.Id, u2.Id)
	require.Nil(t, appErr)
	require.Equal(t, model.ChannelAutoFollowThreadsOn, member.NotifyProps[model.ChannelAutoFollowThreads])

	rootPost := &model.Post{
		ChannelId: c1.Id,
		Message:   "root post by user3",
		UserId:    u3.Id,
	}
	rpost, _, appErr := th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	replyPost1 := &model.Post{
		ChannelId: c1.Id,
		Message:   "reply post by user1",
		UserId:    u1.Id,
		RootId:    rpost.Id,
	}
	_, _, appErr = th.App.CreatePost(th.Context, replyPost1, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// user-2 starts auto-following thread
	threadMembership, appErr := th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
	require.Nil(t, appErr)
	require.NotNil(t, threadMembership)
	assert.True(t, threadMembership.Following)

	// Set "following" to false
	_, err := th.App.Srv().Store().Thread().MaintainMembership(u2.Id, rpost.Id, store.ThreadMembershipOpts{
		Following:       false,
		UpdateFollowing: true,
	})
	require.NoError(t, err)

	replyPost2 := &model.Post{
		ChannelId: c1.Id,
		Message:   "reply post 2 by user1",
		UserId:    u1.Id,
		RootId:    rpost.Id,
	}
	_, _, appErr = th.App.CreatePost(th.Context, replyPost2, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// Do NOT start auto-following thread, once "un-followed"
	threadMembership, appErr = th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
	require.Nil(t, appErr)
	require.NotNil(t, threadMembership)
	assert.False(t, threadMembership.Following)
}

func TestChannelMentionAutoFollowThreads(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	u3 := th.CreateUser(t)
	th.LinkUserToTeam(t, u3, th.BasicTeam)
	c1 := th.BasicChannel
	th.AddUserToChannel(t, u2, c1)
	th.AddUserToChannel(t, u3, c1)

	rootPost := &model.Post{
		ChannelId: c1.Id,
		Message:   "root post by user3",
		UserId:    u3.Id,
	}
	rpost, _, appErr := th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	t.Run("channel mention auto-follow enabled (default)", func(t *testing.T) {
		// u2 has default notify props (channel_mention_auto_follow_threads = "true")
		require.Equal(t, "true", u2.NotifyProps[model.ChannelMentionAutoFollowThreadsProp])

		replyPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "@channel reply by user1",
			UserId:    u1.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// u2 should be auto-following because channel_mention_auto_follow_threads is enabled
		threadMembership, getThreadErr := th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
		require.Nil(t, getThreadErr)
		require.NotNil(t, threadMembership)
		assert.True(t, threadMembership.Following)
	})

	t.Run("channel mention auto-follow disabled for user", func(t *testing.T) {
		// Disable auto-follow for u2
		u2.NotifyProps[model.ChannelMentionAutoFollowThreadsProp] = "false"
		u2, appErr = th.App.UpdateUser(th.Context, u2, false)
		require.Nil(t, appErr)
		require.Equal(t, "false", u2.NotifyProps[model.ChannelMentionAutoFollowThreadsProp])

		// Reset u2 membership so the prior sub-test doesn't interfere
		_, err := th.App.Srv().Store().Thread().MaintainMembership(u2.Id, rpost.Id, store.ThreadMembershipOpts{
			Following:       false,
			UpdateFollowing: true,
		})
		require.NoError(t, err)

		replyPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "@channel reply by user1 again",
			UserId:    u1.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// u2 should NOT be auto-following because they opted out
		threadMembership, getThreadErr := th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
		require.Nil(t, getThreadErr)
		if threadMembership != nil {
			assert.False(t, threadMembership.Following)
		}
	})

	t.Run("channel mention auto-follow undefined (old default)", func(t *testing.T) {
		// Remove the auto-follow setting for u2 to mimic a user created before this setting was added
		delete(u2.NotifyProps, model.ChannelMentionAutoFollowThreadsProp)
		u2, appErr = th.App.UpdateUser(th.Context, u2, false)
		require.Nil(t, appErr)

		_, ok := u2.NotifyProps[model.ChannelMentionAutoFollowThreadsProp]
		require.False(t, ok)

		// Reset u2 membership so the prior sub-test doesn't interfere
		_, err := th.App.Srv().Store().Thread().MaintainMembership(u2.Id, rpost.Id, store.ThreadMembershipOpts{
			Following:       false,
			UpdateFollowing: true,
		})
		require.NoError(t, err)

		replyPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "@channel reply by user1",
			UserId:    u1.Id,
			RootId:    rpost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// u2 should be auto-following because channel_mention_auto_follow_threads isn't defined
		threadMembership, getThreadErr := th.App.GetThreadMembershipForUser(u2.Id, rpost.Id)
		require.Nil(t, getThreadErr)
		require.NotNil(t, threadMembership)
		assert.True(t, threadMembership.Following)
	})
}

func TestRemoveNotifications(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	c1 := th.BasicChannel
	th.AddUserToChannel(t, u2, c1)

	// Enable CRT
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	t.Run("base case", func(t *testing.T) {
		rootPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}
		rootPost, _, appErr := th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost1 := &model.Post{
			ChannelId: c1.Id,
			Message:   "reply post by user2",
			UserId:    u2.Id,
			RootId:    rootPost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost1, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost2 := &model.Post{
			ChannelId: c1.Id,
			Message:   "@" + u2.Username + " mention by user1",
			UserId:    u1.Id,
			RootId:    rootPost.Id,
		}
		replyPost2, _, appErr = th.App.CreatePost(th.Context, replyPost2, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		_, appErr = th.App.DeletePost(th.Context, replyPost2.Id, u1.Id)
		require.Nil(t, appErr)

		// Because we delete notification async, we need to wait
		// just for a little while before checking the data
		// 2 seconds is a very long time for the task we're performing
		// but its okay considering sometimes the CI machines are slow.
		time.Sleep(2 * time.Second)

		threadMembership, appErr := th.App.GetThreadMembershipForUser(u2.Id, rootPost.Id)
		require.Nil(t, appErr)
		thread, appErr := th.App.GetThreadForUser(th.Context, threadMembership, false)
		require.Nil(t, appErr)
		require.Equal(t, int64(0), thread.UnreadMentions)
		require.Equal(t, int64(0), thread.UnreadReplies)
	})

	t.Run("when mentioned via a user group", func(t *testing.T) {
		group, appErr := th.App.CreateGroup(&model.Group{
			Name:        new("test_group"),
			DisplayName: "test_group",
			Source:      model.GroupSourceCustom,
		})
		require.Nil(t, appErr)

		_, appErr = th.App.UpsertGroupMember(group.Id, u1.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.UpsertGroupMember(group.Id, u2.Id)
		require.Nil(t, appErr)

		rootPost := &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}
		rootPost, _, appErr = th.App.CreatePost(th.Context, rootPost, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost1 := &model.Post{
			ChannelId: c1.Id,
			Message:   "reply post by user2",
			UserId:    u2.Id,
			RootId:    rootPost.Id,
		}
		_, _, appErr = th.App.CreatePost(th.Context, replyPost1, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost2 := &model.Post{
			ChannelId: c1.Id,
			Message:   "@" + *group.Name + " mention by user1",
			UserId:    u1.Id,
			RootId:    rootPost.Id,
		}
		replyPost2, _, appErr = th.App.CreatePost(th.Context, replyPost2, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		_, appErr = th.App.DeletePost(th.Context, replyPost2.Id, u1.Id)
		require.Nil(t, appErr)

		time.Sleep(2 * time.Second)

		threadMembership, appErr := th.App.GetThreadMembershipForUser(u2.Id, rootPost.Id)
		require.Nil(t, appErr)
		thread, appErr := th.App.GetThreadForUser(th.Context, threadMembership, false)
		require.Nil(t, appErr)
		require.Equal(t, int64(0), thread.UnreadMentions)
		require.Equal(t, int64(0), thread.UnreadReplies)
	})

	t.Run("when mentioned via multiple user groups", func(t *testing.T) {
		// Group mentions require at least a Professional license.
		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))
		t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

		// Create two groups: one with user u1, another with user u2.
		// Both users are in the channel, so each group's paging loop has to stop
		// on that group's own member count.
		group1, appErr := th.App.CreateGroup(&model.Group{
			Name:           new("multi_group_one"),
			DisplayName:    "multi_group_one",
			Source:         model.GroupSourceCustom,
			AllowReference: true,
		})
		require.Nil(t, appErr)
		_, appErr = th.App.UpsertGroupMember(group1.Id, u1.Id)
		require.Nil(t, appErr)

		group2, appErr := th.App.CreateGroup(&model.Group{
			Name:           new("multi_group_two"),
			DisplayName:    "multi_group_two",
			Source:         model.GroupSourceCustom,
			AllowReference: true,
		})
		require.Nil(t, appErr)
		_, appErr = th.App.UpsertGroupMember(group2.Id, u2.Id)
		require.Nil(t, appErr)

		// Create a thread
		rootPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// Add a reply to that thread, mentioning both groups
		replyPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: c1.Id,
			Message:   "@" + *group1.Name + " @" + *group2.Name + " mention by user1",
			UserId:    u1.Id,
			RootId:    rootPost.Id,
		}, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		// Call RemoveNotifications directly; if we were to call DeletePost
		// instead, the goroutine calling RemoveNotifications would still hang,
		// but the test would pass
		done := make(chan error, 1)
		go func() {
			done <- th.App.RemoveNotifications(th.Context, replyPost, c1)
		}()

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			require.Fail(t, "RemoveNotifications did not return: group member paging loop never terminates when a mention covers multiple groups")
		}
	})

	t.Run("when mentioned via multiple user groups spanning several pages", func(t *testing.T) {
		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))
		t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

		// Members are fetched 100 at a time. The group sizes are chosen so that
		// the first group's size plus the second group's first page equals the
		// second group's size (50 + 100 == 150): counting users across groups
		// stops the second group's loop after its first page and skips the rest.
		const smallGroupSize, largeGroupSize = 50, 150

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.MaxUsersPerTeam = smallGroupSize + largeGroupSize + 100
		})

		newGroup := func(name string, size int) (*model.Group, []*model.User) {
			group, appErr := th.App.CreateGroup(&model.Group{
				Name:           new(name),
				DisplayName:    name,
				Source:         model.GroupSourceCustom,
				AllowReference: true,
			})
			require.Nil(t, appErr)

			users := make([]*model.User, 0, size)
			for range size {
				user := th.CreateUser(t)
				th.LinkUserToTeam(t, user, th.BasicTeam)
				th.AddUserToChannel(t, user, c1)
				_, appErr = th.App.UpsertGroupMember(group.Id, user.Id)
				require.Nil(t, appErr)
				users = append(users, user)
			}
			return group, users
		}

		smallGroup, smallGroupUsers := newGroup("paged_group_small", smallGroupSize)
		largeGroup, largeGroupUsers := newGroup("paged_group_large", largeGroupSize)

		// Create a thread
		rootPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: c1.Id,
			Message:   "root post by user1",
			UserId:    u1.Id,
		}, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		replyPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: c1.Id,
			Message:   "@" + *smallGroup.Name + " @" + *largeGroup.Name + " mention by user1",
			UserId:    u1.Id,
			RootId:    rootPost.Id,
		}, c1, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		allUsers := append(smallGroupUsers, largeGroupUsers...)
		unreadMentions := func(userID string) int64 {
			threadMembership, appErr := th.App.GetThreadMembershipForUser(userID, rootPost.Id)
			require.Nil(t, appErr)
			return threadMembership.UnreadMentions
		}

		require.Eventually(t, func() bool {
			for _, user := range allUsers {
				threadMembership, appErr := th.App.GetThreadMembershipForUser(user.Id, rootPost.Id)
				if appErr != nil || threadMembership.UnreadMentions != 1 {
					return false
				}
			}
			return true
		}, 10*time.Second, 100*time.Millisecond, "every group member should start with an unread mention")

		done := make(chan error, 1)
		go func() {
			done <- th.App.RemoveNotifications(th.Context, replyPost, c1)
		}()

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			require.Fail(t, "RemoveNotifications did not return: group member paging loop never terminates when a mention covers multiple groups")
		}

		for _, user := range allUsers {
			assert.Zero(t, unreadMentions(user.Id), "unread mention was not removed for user %s", user.Id)
		}
	})
}

// TestSendNotifications_SuppressedAddToChannel_TargetedWS verifies that when a
// channel has DisableJoinLeaveMessages=true, SendNotifications scopes the posted
// WS event to the added user only. The added user's connection receives the event
// with UserId set and ChannelId empty; other channel members receive nothing.
func TestSendNotifications_SuppressedAddToChannel_TargetedWS(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	disabled := true
	channel, appErr := th.App.PatchChannel(th.Context, th.BasicChannel, &model.ChannelPatch{
		DisableJoinLeaveMessages: &disabled,
	}, th.SystemAdminUser.Id)
	require.Nil(t, appErr)

	eventFilter := []model.WebsocketEventType{model.WebsocketEventPosted}

	// addedUser (BasicUser) is the target; otherMember (BasicUser2) must not receive the event.
	addedMsgs, closeAdded := connectFakeWebSocket(t, th, th.BasicUser.Id, "", eventFilter)
	defer closeAdded()

	otherMsgs, closeOther := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", eventFilter)
	defer closeOther()

	post := &model.Post{
		UserId:    th.SystemAdminUser.Id,
		ChannelId: channel.Id,
		Type:      model.PostTypeAddToChannel,
		Props: model.StringInterface{
			model.PostPropsAddedUserId: th.BasicUser.Id,
			"username":                 th.BasicUser.Username,
		},
	}

	_, err := th.App.SendNotifications(th.Context, post, th.BasicTeam, channel, th.SystemAdminUser, nil, false)
	require.NoError(t, err)

	// Added user receives a targeted posted event.
	received := <-addedMsgs
	require.Equal(t, model.WebsocketEventPosted, received.EventType())
	assert.Equal(t, th.BasicUser.Id, received.GetBroadcast().UserId,
		"posted event must be targeted to the added user's ID")
	assert.Empty(t, received.GetBroadcast().ChannelId,
		"targeted event must not carry a channel broadcast (other members must not receive it)")

	// Other channel member must not receive the event.
	select {
	case <-otherMsgs:
		require.Fail(t, "other channel member must not receive the posted event for a suppressed add-to-channel post")
	case <-time.After(300 * time.Millisecond):
		// correct: no event delivered to the other member
	}
}

func TestSendNotificationsStripsActionIntegrations(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	c1 := th.BasicChannel
	th.AddUserToChannel(t, u2, c1)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	rootPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
		UserId:    u1.Id,
		ChannelId: c1.Id,
		Message:   "interactive root",
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "action",
							Integration: &model.PostActionIntegration{
								URL:     "http://localhost:8065/secret-endpoint",
								Context: map[string]any{"secret_marker": "s3cr3t"},
							},
						},
					},
				},
			},
		},
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// u2 replies to auto-follow the thread
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
		UserId:    u2.Id,
		ChannelId: c1.Id,
		RootId:    rootPost.Id,
		Message:   "reply by u2",
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// u2 will receive thread_updated when u1 replies
	messages, closeWS := connectFakeWebSocket(t, th, u2.Id, "", []model.WebsocketEventType{model.WebsocketEventThreadUpdated})
	defer closeWS()

	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
		UserId:    u1.Id,
		ChannelId: c1.Id,
		RootId:    rootPost.Id,
		Message:   "second reply by u1",
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	select {
	case event := <-messages:
		threadJSON, ok := event.GetData()["thread"].(string)
		require.True(t, ok)
		assert.NotContains(t, threadJSON, "secret-endpoint")
		assert.NotContains(t, threadJSON, "secret_marker")

		var thread model.ThreadResponse
		require.NoError(t, json.Unmarshal([]byte(threadJSON), &thread))
		require.NotNil(t, thread.Post)
		attachments := thread.Post.Attachments()
		require.Len(t, attachments, 1)
		require.Len(t, attachments[0].Actions, 1)
		assert.Equal(t, "action", attachments[0].Actions[0].Name, "non-secret attachment data must be preserved")
		assert.Nil(t, attachments[0].Actions[0].Integration)
	case <-time.After(10 * time.Second):
		require.Fail(t, "Did not receive websocket message in time")
	}
}

func TestDeletePostUpdatesChannelUnread(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	author := th.BasicUser
	reader := th.BasicUser2

	createPost := func(t *testing.T, channel *model.Channel, message, rootID string) *model.Post {
		t.Helper()
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    author.Id,
			Message:   message,
			RootId:    rootID,
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		return post
	}

	viewChannel := func(t *testing.T, channel *model.Channel) {
		t.Helper()
		_, appErr := th.App.MarkChannelsAsViewed(th.Context, []string{channel.Id}, reader.Id, "", true, false)
		require.Nil(t, appErr)
	}

	requireUnread := func(t *testing.T, channel *model.Channel, msgs, mentions, mentionsRoot int64) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			unread, err := th.App.Srv().Store().Channel().GetChannelUnread(channel.Id, reader.Id)
			if !assert.NoError(c, err) {
				return
			}
			assert.Equal(c, []int64{msgs, mentions, mentionsRoot}, []int64{unread.MsgCount, unread.MentionCount, unread.MentionCountRoot})
		}, 5*time.Second, 50*time.Millisecond)
	}

	newChannel := func(t *testing.T) *model.Channel {
		t.Helper()
		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, reader, channel)
		viewChannel(t, channel)
		return channel
	}

	t.Run("mention in a channel", func(t *testing.T) {
		channel := newChannel(t)
		post := createPost(t, channel, "@"+reader.Username+" can you check the mockups?", "")
		requireUnread(t, channel, 1, 1, 1)

		messages, closeWS := connectFakeWebSocket(t, th, reader.Id, "", []model.WebsocketEventType{model.WebsocketEventChannelMemberUpdated})
		defer closeWS()

		_, appErr := th.App.DeletePost(th.Context, post.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 0, 0, 0)

		select {
		case msg := <-messages:
			var member model.ChannelMember
			require.NoError(t, json.Unmarshal([]byte(msg.GetData()["channelMember"].(string)), &member))
			require.Equal(t, channel.Id, member.ChannelId)
			require.Equal(t, int64(0), member.MentionCount)
		case <-time.After(5 * time.Second):
			require.Fail(t, "the mentioned user wasn't sent their updated channel member")
		}
	})

	t.Run("direct message", func(t *testing.T) {
		channel := th.CreateDmChannel(t, reader)
		viewChannel(t, channel)
		post := createPost(t, channel, "Sorry, wrong person", "")
		requireUnread(t, channel, 1, 1, 1)

		_, appErr := th.App.DeletePost(th.Context, post.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 0, 0, 0)
	})

	t.Run("only the deleted post is taken out", func(t *testing.T) {
		channel := newChannel(t)
		post := createPost(t, channel, "@"+reader.Username+" one", "")
		createPost(t, channel, "@"+reader.Username+" two", "")
		requireUnread(t, channel, 2, 2, 2)

		_, appErr := th.App.DeletePost(th.Context, post.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 1, 1)
	})

	t.Run("post that was already read", func(t *testing.T) {
		channel := newChannel(t)
		readPost := createPost(t, channel, "@"+reader.Username+" one", "")
		requireUnread(t, channel, 1, 1, 1)
		viewChannel(t, channel)
		createPost(t, channel, "@"+reader.Username+" two", "")
		requireUnread(t, channel, 1, 1, 1)

		// Call RemoveNotifications directly since DeletePost runs it in the background, and nothing should change.
		require.NoError(t, th.App.RemoveNotifications(th.Context, readPost, channel))
		requireUnread(t, channel, 1, 1, 1)
	})

	t.Run("reply", func(t *testing.T) {
		channel := newChannel(t)
		root := createPost(t, channel, "root", "")
		reply := createPost(t, channel, "@"+reader.Username+" reply", root.Id)
		requireUnread(t, channel, 2, 1, 0)

		_, appErr := th.App.DeletePost(th.Context, reply.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 0, 0)
	})

	t.Run("permanently deleting a deleted post doesn't count it twice", func(t *testing.T) {
		channel := newChannel(t)
		post := createPost(t, channel, "@"+reader.Username+" one", "")
		createPost(t, channel, "@"+reader.Username+" two", "")
		requireUnread(t, channel, 2, 2, 2)

		_, appErr := th.App.DeletePost(th.Context, post.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 1, 1)

		deleted, err := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, true)
		require.NoError(t, err)
		require.NoError(t, th.App.RemoveNotifications(th.Context, deleted, channel))
		requireUnread(t, channel, 1, 1, 1)
	})

	t.Run("edited post uses the mentions it was sent with", func(t *testing.T) {
		channel := newChannel(t)
		added := createPost(t, channel, "no mention", "")
		removed := createPost(t, channel, "@"+reader.Username+" mention", "")
		requireUnread(t, channel, 2, 1, 1)

		// Edits don't change the mention count.
		th.PostPatch(t, added, "@"+reader.Username+" added by an edit")
		th.PostPatch(t, removed, "mention removed by an edit")
		requireUnread(t, channel, 2, 1, 1)

		_, appErr := th.App.DeletePost(th.Context, added.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 1, 1)

		_, appErr = th.App.DeletePost(th.Context, removed.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 0, 0, 0)
	})

	t.Run("sender in a group that they mentioned", func(t *testing.T) {
		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))
		defer th.App.Srv().SetLicense(nil)
		th.AddPermissionToRole(t, model.PermissionUseGroupMentions.Id, model.ChannelUserRoleId)

		channel := newChannel(t)
		group, appErr := th.App.CreateGroup(&model.Group{
			Name:           new("unread_" + model.NewId()),
			DisplayName:    "unread",
			Source:         model.GroupSourceCustom,
			AllowReference: true,
		})
		require.Nil(t, appErr)
		for _, userID := range []string{author.Id, reader.Id} {
			_, appErr = th.App.UpsertGroupMember(group.Id, userID)
			require.Nil(t, appErr)
		}

		// Webhook posts don't mark the channel as read for the user who owns the webhook.
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    reader.Id,
			Message:   "@" + *group.Name,
			Props:     model.StringInterface{model.PostPropsFromWebhook: "true"},
		}, channel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 0, 0)

		createPost(t, channel, "@"+reader.Username+" another post", "")
		requireUnread(t, channel, 2, 1, 1)

		_, appErr = th.App.DeletePost(th.Context, post.Id, reader.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 1, 1, 1)
	})

	t.Run("@here is left alone", func(t *testing.T) {
		channel := newChannel(t)
		th.App.SetStatusOnline(reader.Id, true)
		post := createPost(t, channel, "@here hello", "")
		requireUnread(t, channel, 1, 1, 1)

		_, appErr := th.App.DeletePost(th.Context, post.Id, author.Id)
		require.Nil(t, appErr)
		requireUnread(t, channel, 0, 1, 1)
	})
}

func TestRemoveNotificationsStripsActionIntegrations(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	c1 := th.BasicChannel
	th.AddUserToChannel(t, u2, c1)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	rootPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{
		UserId:    u1.Id,
		ChannelId: c1.Id,
		Message:   "interactive root",
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "action",
							Integration: &model.PostActionIntegration{
								URL:     "http://localhost:8065/secret-endpoint",
								Context: map[string]any{"secret_marker": "s3cr3t"},
							},
						},
					},
				},
			},
		},
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// u2 replies to auto-follow the thread
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
		UserId:    u2.Id,
		ChannelId: c1.Id,
		RootId:    rootPost.Id,
		Message:   "reply by u2",
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// u1 mentions u2 in a reply, creating an unread mention for u2
	mentionReply, _, appErr := th.App.CreatePost(th.Context, &model.Post{
		UserId:    u1.Id,
		ChannelId: c1.Id,
		RootId:    rootPost.Id,
		Message:   "@" + u2.Username + " you're mentioned",
	}, c1, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	// u2 receives thread_updated when the mention reply is deleted (RemoveNotifications)
	messages, closeWS := connectFakeWebSocket(t, th, u2.Id, "", []model.WebsocketEventType{model.WebsocketEventThreadUpdated})
	defer closeWS()

	_, appErr = th.App.DeletePost(th.Context, mentionReply.Id, u1.Id)
	require.Nil(t, appErr)

	select {
	case event := <-messages:
		threadJSON, ok := event.GetData()["thread"].(string)
		require.True(t, ok)
		assert.NotContains(t, threadJSON, "secret-endpoint")
		assert.NotContains(t, threadJSON, "secret_marker")

		var thread model.ThreadResponse
		require.NoError(t, json.Unmarshal([]byte(threadJSON), &thread))
		require.NotNil(t, thread.Post)
		attachments := thread.Post.Attachments()
		require.Len(t, attachments, 1)
		require.Len(t, attachments[0].Actions, 1)
		assert.Equal(t, "action", attachments[0].Actions[0].Name, "non-secret attachment data must be preserved")
		assert.Nil(t, attachments[0].Actions[0].Integration)
	case <-time.After(10 * time.Second):
		require.Fail(t, "Did not receive websocket message in time")
	}
}

func TestShouldAckWebsocketNotification(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should return true if channel notify level is ALL", func(t *testing.T) {
		assert.True(t, shouldAckWebsocketNotification(model.ChannelTypeOpen, model.UserNotifyNone, model.ChannelNotifyAll))
	})
	t.Run("should return true if user notify level is ALL and the channel is unchanged", func(t *testing.T) {
		assert.True(t, shouldAckWebsocketNotification(model.ChannelTypeOpen, model.UserNotifyAll, model.ChannelNotifyDefault))
	})
	t.Run("should return true if its a group channel, and the level is mention", func(t *testing.T) {
		assert.True(t, shouldAckWebsocketNotification(model.ChannelTypeGroup, model.UserNotifyMention, model.ChannelNotifyDefault))
		assert.True(t, shouldAckWebsocketNotification(model.ChannelTypeGroup, model.UserNotifyNone, model.ChannelNotifyMention))
	})
}
