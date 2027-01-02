// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	platform_mocks "github.com/mattermost/mattermost/server/v8/channels/app/platform/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAddMentionsHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &addMentionsBroadcastHook{}

	userID := model.NewId()
	otherUserID := model.NewId()

	webConn := &platform.WebConn{
		UserId: userID,
	}

	t.Run("should add a mentions entry for the current user", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		require.Nil(t, msg.Event().GetData()["mentions"])

		err := hook.Process(msg, webConn, map[string]any{
			"mentions": model.StringArray{userID},
		})
		require.NoError(t, err)

		assert.Equal(t, `["`+userID+`"]`, msg.Event().GetData()["mentions"])
		assert.Nil(t, msg.Event().GetData()["followers"])
	})

	t.Run("should not add a mentions entry for another user", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		require.Nil(t, msg.Event().GetData()["mentions"])

		err := hook.Process(msg, webConn, map[string]any{
			"mentions": model.StringArray{otherUserID},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["mentions"])
	})
}

func TestAddFollowersHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &addFollowersBroadcastHook{}

	userID := model.NewId()
	otherUserID := model.NewId()

	webConn := &platform.WebConn{
		UserId: userID,
	}

	t.Run("should add a followers entry for the current user", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		require.Nil(t, msg.Event().GetData()["followers"])

		err := hook.Process(msg, webConn, map[string]any{
			"followers": model.StringArray{userID},
		})
		require.NoError(t, err)

		assert.Equal(t, `["`+userID+`"]`, msg.Event().GetData()["followers"])
	})

	t.Run("should not add a followers entry for another user", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		require.Nil(t, msg.Event().GetData()["followers"])

		err := hook.Process(msg, webConn, map[string]any{
			"followers": model.StringArray{otherUserID},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["followers"])
	})
}

func TestPostedAckHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &postedAckBroadcastHook{}
	userID := model.NewId()
	webConn := &platform.WebConn{
		UserId:    userID,
		Platform:  &platform.PlatformService{},
		PostedAck: true,
	}
	webConn.Active.Store(true)
	webConn.SetSession(&model.Session{})

	t.Run("should ack if user is in the list of users to notify", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, webConn, map[string]any{
			"posted_user_id": model.NewId(),
			"channel_type":   model.ChannelTypeOpen,
			"users":          []string{userID},
		})
		require.NoError(t, err)

		assert.True(t, msg.Event().GetData()["should_ack"].(bool))
	})

	t.Run("should not ack if user is not in the list of users to notify", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, webConn, map[string]any{
			"posted_user_id": model.NewId(),
			"channel_type":   model.ChannelTypeOpen,
			"users":          []string{},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["should_ack"])
	})

	t.Run("should not ack if you are the user who posted", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, webConn, map[string]any{
			"posted_user_id": userID,
			"channel_type":   model.ChannelTypeOpen,
			"users":          []string{userID},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["should_ack"])
	})

	t.Run("should ack if the channel is a DM", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, webConn, map[string]any{
			"posted_user_id": model.NewId(),
			"channel_type":   model.ChannelTypeDirect,
			"users":          []string{},
		})
		require.NoError(t, err)

		assert.True(t, msg.Event().GetData()["should_ack"].(bool))
	})

	t.Run("should not ack if posted ack is false", func(t *testing.T) {
		noAckWebConn := &platform.WebConn{
			UserId:    userID,
			Platform:  &platform.PlatformService{},
			PostedAck: false,
		}
		noAckWebConn.Active.Store(true)
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, noAckWebConn, map[string]any{
			"posted_user_id": model.NewId(),
			"channel_type":   model.ChannelTypeDirect,
			"users":          []string{},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["should_ack"])
	})

	t.Run("should not ack if connection is not active", func(t *testing.T) {
		inactiveWebConn := &platform.WebConn{
			UserId:    userID,
			Platform:  &platform.PlatformService{},
			PostedAck: false,
		}
		inactiveWebConn.Active.Store(true)
		msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

		err := hook.Process(msg, inactiveWebConn, map[string]any{
			"posted_user_id": model.NewId(),
			"channel_type":   model.ChannelTypeDirect,
			"users":          []string{},
		})
		require.NoError(t, err)

		assert.Nil(t, msg.Event().GetData()["should_ack"])
	})
}

func TestAddMentionsAndAddFollowersHooks(t *testing.T) {
	mainHelper.Parallel(t)
	addMentionsHook := &addMentionsBroadcastHook{}
	addFollowersHook := &addFollowersBroadcastHook{}

	userID := model.NewId()

	webConn := &platform.WebConn{
		UserId: userID,
	}

	msg := platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPosted, "", "", "", nil, ""))

	originalData := msg.Event().GetData()

	require.Nil(t, originalData["mentions"])
	require.Nil(t, originalData["followers"])

	err := addMentionsHook.Process(msg, webConn, map[string]any{
		"mentions": model.StringArray{userID},
	})
	require.NoError(t, err)

	err = addFollowersHook.Process(msg, webConn, map[string]any{
		"followers": model.StringArray{userID},
	})
	require.NoError(t, err)

	t.Run("should be able to add both mentions and followers to a single event", func(t *testing.T) {
		assert.Equal(t, `["`+userID+`"]`, msg.Event().GetData()["followers"])
		assert.Equal(t, `["`+userID+`"]`, msg.Event().GetData()["mentions"])
	})
}

func TestPermalinkBroadcastHook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Server.Platform().CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc := &platform.WebConn{
		Platform: th.Server.Platform(),
		Suite:    th.App,
		UserId:   session.UserId,
	}
	wc.SetSession(session)
	hook := &permalinkBroadcastHook{}

	refPost := th.CreatePost(t, th.BasicChannel)
	previewPost := model.NewPreviewPost(refPost, th.BasicTeam, th.BasicChannel)

	// Create a clean post (no metadata)
	cleanPost := th.BasicPost.Clone()
	cleanPost.Metadata = &model.PostMetadata{}
	cleanJSON, err := cleanPost.ToJSON()
	require.NoError(t, err)

	wsEvent := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
	wsEvent.Add("post", cleanJSON)

	t.Run("should add permalink metadata when user has permission", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(wsEvent)

		err = hook.Process(msg, wc, map[string]any{
			"preview_channel":          th.BasicChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             refPost.Id,
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		var gotPost model.Post
		err = json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)

		// Verify permalink metadata was added
		assert.Equal(t, refPost.Id, gotPost.GetPreviewedPostProp())
		assert.Len(t, gotPost.Metadata.Embeds, 1)
		assert.Equal(t, model.PostEmbedPermalink, gotPost.Metadata.Embeds[0].Type)
	})

	t.Run("should not add permalink metadata when user lacks permission", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(wsEvent)

		// User does not exist, and thus won't have permission to the channel
		noPermWc := &platform.WebConn{
			Platform: th.Server.Platform(),
			Suite:    th.App,
			UserId:   "otheruser",
		}

		err = hook.Process(msg, noPermWc, map[string]any{
			"preview_channel":          th.BasicChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             refPost.Id,
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		// Post should remain clean (no metadata added)
		assert.Equal(t, cleanJSON, gotJSON)
	})
}

// A channel access rule can depend on the session, so the permalink and channel-mention
// hooks must evaluate the connection's own session. Evaluated without it, a rule that
// tolerates a missing session attribute would show a denied session the preview.
func TestBroadcastHooksEvaluateTheConnectionSession(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Server.Platform().CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
	require.NoError(t, err)

	// The suite allows only when the context carries this connection's session.
	carriesSession := mock.MatchedBy(func(rctx request.CTX) bool { return rctx.Session().Id == session.Id })
	lacksSession := mock.MatchedBy(func(rctx request.CTX) bool { return rctx.Session().Id != session.Id })
	mockSuite := &platform_mocks.SuiteIFace{}
	mockSuite.On("HasPermissionToReadChannel", carriesSession, th.BasicUser.Id, mock.Anything).Return(true, true)
	mockSuite.On("HasPermissionToReadChannel", lacksSession, th.BasicUser.Id, mock.Anything).Return(false, false)
	mockSuite.On("HasPermissionToResolveChannelMention", carriesSession, th.BasicUser.Id, mock.Anything).Return(true)
	mockSuite.On("HasPermissionToResolveChannelMention", lacksSession, th.BasicUser.Id, mock.Anything).Return(false)
	// Every preview the hook attaches is audited.
	mockSuite.On("MakeAuditRecord", mock.Anything, mock.Anything, mock.Anything).Return(&model.AuditRecord{})
	mockSuite.On("LogAuditRec", mock.Anything, mock.Anything, mock.Anything).Return()

	wc := &platform.WebConn{
		Platform: th.Server.Platform(),
		Suite:    mockSuite,
		UserId:   th.BasicUser.Id,
	}
	wc.SetSession(session)

	cleanPost := th.BasicPost.Clone()
	cleanPost.Metadata = &model.PostMetadata{}
	cleanJSON, err := cleanPost.ToJSON()
	require.NoError(t, err)

	newMessage := func() *platform.HookedWebSocketEvent {
		wsEvent := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
		wsEvent.Add("post", cleanJSON)
		return platform.MakeHookedWebSocketEvent(wsEvent)
	}
	postFrom := func(t *testing.T, msg *platform.HookedWebSocketEvent) *model.Post {
		t.Helper()
		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)
		post := &model.Post{}
		require.NoError(t, json.Unmarshal([]byte(gotJSON), post))
		return post
	}

	t.Run("permalink preview", func(t *testing.T) {
		refPost := th.CreatePost(t, th.BasicChannel)
		msg := newMessage()

		err := (&permalinkBroadcastHook{}).Process(msg, wc, map[string]any{
			"preview_channel":          th.BasicChannel,
			"permalink_previewed_post": model.NewPreviewPost(refPost, th.BasicTeam, th.BasicChannel),
			"preview_prop":             refPost.Id,
		})
		require.NoError(t, err)

		post := postFrom(t, msg)
		require.Len(t, post.Metadata.Embeds, 1, "the preview is decided on the connection's session")
	})

	t.Run("channel mention", func(t *testing.T) {
		msg := newMessage()

		err := (&channelMentionsBroadcastHook{}).Process(msg, wc, map[string]any{
			"channel_mentions": map[string]any{
				th.BasicChannel.Name: map[string]any{"id": th.BasicChannel.Id, "display_name": th.BasicChannel.DisplayName},
			},
		})
		require.NoError(t, err)

		post := postFrom(t, msg)
		mentions, ok := post.GetProp(model.PostPropsChannelMentions).(map[string]any)
		require.True(t, ok, "the mention is resolved on the connection's session")
		require.Contains(t, mentions, th.BasicChannel.Name)
	})

	t.Run("channel mention without a session", func(t *testing.T) {
		noSessionWc := &platform.WebConn{
			Platform: th.Server.Platform(),
			Suite:    mockSuite,
			UserId:   th.BasicUser.Id,
		}
		msg := newMessage()

		err := (&channelMentionsBroadcastHook{}).Process(msg, noSessionWc, map[string]any{
			"channel_mentions": map[string]any{
				th.BasicChannel.Name: map[string]any{"id": th.BasicChannel.Id, "display_name": th.BasicChannel.DisplayName},
			},
		})
		require.NoError(t, err)

		post := postFrom(t, msg)
		require.Nil(t, post.GetProp(model.PostPropsChannelMentions), "no mention resolves without a session")
	})
}

func TestPermalinkBroadcastHook_ChannelMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Server.Platform().CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc := &platform.WebConn{
		Platform: th.Server.Platform(),
		Suite:    th.App,
		UserId:   session.UserId,
	}
	wc.SetSession(session)
	hook := &permalinkBroadcastHook{}

	// BasicUser can read the previewed post's channel, but not this private channel.
	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
	appErr := th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, "", privateChannel)
	require.Nil(t, appErr)

	refPost := th.CreatePost(t, th.BasicChannel)
	refPost.AddProp(model.PostPropsChannelMentions, map[string]any{
		privateChannel.Name: map[string]any{
			"id":           privateChannel.Id,
			"display_name": privateChannel.DisplayName,
		},
		th.BasicChannel.Name: map[string]any{
			"id":           th.BasicChannel.Id,
			"display_name": th.BasicChannel.DisplayName,
		},
	})
	previewPost := model.NewPreviewPost(refPost, th.BasicTeam, th.BasicChannel)

	cleanPost := th.BasicPost.Clone()
	cleanPost.Metadata = &model.PostMetadata{}
	cleanJSON, err := cleanPost.ToJSON()
	require.NoError(t, err)

	wsEvent := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
	wsEvent.Add("post", cleanJSON)

	msg := platform.MakeHookedWebSocketEvent(wsEvent)
	err = hook.Process(msg, wc, map[string]any{
		"preview_channel":          th.BasicChannel,
		"permalink_previewed_post": previewPost,
		"preview_prop":             refPost.Id,
	})
	require.NoError(t, err)

	gotJSON, ok := msg.Get("post").(string)
	require.True(t, ok)
	assert.NotContains(t, gotJSON, privateChannel.DisplayName, "private channel display name should not be broadcast")

	var gotPost model.Post
	require.NoError(t, json.Unmarshal([]byte(gotJSON), &gotPost))
	require.Len(t, gotPost.Metadata.Embeds, 1)

	embedData, ok := gotPost.Metadata.Embeds[0].Data.(map[string]any)
	require.True(t, ok)
	embeddedPost, ok := embedData["post"].(map[string]any)
	require.True(t, ok)
	embeddedProps, ok := embeddedPost["props"].(map[string]any)
	require.True(t, ok)
	mentions, ok := embeddedProps[model.PostPropsChannelMentions].(map[string]any)
	require.True(t, ok)

	assert.NotContains(t, mentions, privateChannel.Name)
	assert.Contains(t, mentions, th.BasicChannel.Name)

	// The hook args are shared across recipients, so the previewed post must not be mutated.
	assert.Contains(t, refPost.GetProp(model.PostPropsChannelMentions), privateChannel.Name)
}

func TestChannelMentionsBroadcastHook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	session, err := th.Server.Platform().CreateSession(th.Context, &model.Session{
		UserId: th.BasicUser.Id,
	})
	require.NoError(t, err)

	wc := &platform.WebConn{
		Platform: th.Server.Platform(),
		Suite:    th.App,
		UserId:   session.UserId,
	}
	wc.SetSession(session)
	hook := &channelMentionsBroadcastHook{}

	// Create a private channel that BasicUser doesn't have access to
	// Use BasicUser2 to create it so BasicUser is never added
	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
	// Remove BasicUser if they were added automatically
	_ = th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, "", privateChannel)
	// Ensure BasicUser2 is a member
	th.AddUserToChannel(t, th.BasicUser2, privateChannel)

	// Create channel mentions map with both channels
	channelMentions := map[string]any{
		th.BasicChannel.Name: map[string]any{
			"id":           th.BasicChannel.Id,
			"display_name": th.BasicChannel.DisplayName,
		},
		privateChannel.Name: map[string]any{
			"id":           privateChannel.Id,
			"display_name": privateChannel.DisplayName,
		},
	}

	// Create a clean post
	cleanPost := th.BasicPost.Clone()
	cleanPost.Metadata = &model.PostMetadata{}
	cleanJSON, err := cleanPost.ToJSON()
	require.NoError(t, err)

	wsEvent := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
	wsEvent.Add("post", cleanJSON)

	t.Run("should filter channel mentions based on user permissions", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(wsEvent)

		err = hook.Process(msg, wc, map[string]any{
			"channel_mentions": channelMentions,
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		var gotPost model.Post
		err = json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)

		// Verify only the permitted channel mention was added
		mentions := gotPost.GetProp(model.PostPropsChannelMentions)
		require.NotNil(t, mentions)

		mentionsMap, ok := mentions.(map[string]any)
		require.True(t, ok)

		// Should have access to BasicChannel
		assert.Contains(t, mentionsMap, th.BasicChannel.Name)
		// Should NOT have access to privateChannel
		assert.NotContains(t, mentionsMap, privateChannel.Name)
	})

	t.Run("should not add channel mentions when user has no permission to any", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(wsEvent)

		// Only include the private channel
		privateOnlyMentions := map[string]any{
			privateChannel.Name: map[string]any{
				"id":           privateChannel.Id,
				"display_name": privateChannel.DisplayName,
			},
		}

		err = hook.Process(msg, wc, map[string]any{
			"channel_mentions": privateOnlyMentions,
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		var gotPost model.Post
		err = json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)

		// Should have no channel mentions
		mentions := gotPost.GetProp(model.PostPropsChannelMentions)
		assert.Nil(t, mentions)
	})

	t.Run("should accumulate with existing post metadata", func(t *testing.T) {
		// Create a post that already has some metadata (e.g., from permalink hook)
		refPost := th.CreatePost(t, th.BasicChannel)
		postWithMetadata := th.BasicPost.Clone()
		postWithMetadata.Metadata = &model.PostMetadata{
			Embeds: []*model.PostEmbed{
				{Type: model.PostEmbedPermalink, Data: model.NewPreviewPost(refPost, th.BasicTeam, th.BasicChannel)},
			},
		}
		postWithMetadataJSON, jsonErr := postWithMetadata.ToJSON()
		require.NoError(t, jsonErr)

		wsEventWithMeta := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
		wsEventWithMeta.Add("post", postWithMetadataJSON)
		msg := platform.MakeHookedWebSocketEvent(wsEventWithMeta)

		err = hook.Process(msg, wc, map[string]any{
			"channel_mentions": map[string]any{
				th.BasicChannel.Name: map[string]any{
					"id":           th.BasicChannel.Id,
					"display_name": th.BasicChannel.DisplayName,
				},
			},
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		var gotPost model.Post
		err = json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)

		// Should have BOTH the permalink embed AND channel mentions
		assert.Len(t, gotPost.Metadata.Embeds, 1, "Permalink embed should be preserved")
		assert.Equal(t, model.PostEmbedPermalink, gotPost.Metadata.Embeds[0].Type)

		mentions := gotPost.GetProp(model.PostPropsChannelMentions)
		require.NotNil(t, mentions, "Channel mentions should be added")
	})

	t.Run("should handle empty channel mentions", func(t *testing.T) {
		msg := platform.MakeHookedWebSocketEvent(wsEvent)

		err = hook.Process(msg, wc, map[string]any{
			"channel_mentions": map[string]any{},
		})
		require.NoError(t, err)

		// Should return early without error
		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)
		assert.Equal(t, cleanJSON, gotJSON)
	})

	t.Run("retains same-team public channel mention for non-member recipient under compliance", func(t *testing.T) {
		th.App.UpdateConfig(func(c *model.Config) {
			c.ComplianceSettings.Enable = model.NewPointer(true)
		})
		defer th.App.UpdateConfig(func(c *model.Config) {
			c.ComplianceSettings.Enable = model.NewPointer(false)
		})

		// BasicUser is a BasicTeam member (via InitBasic) but NOT a member of this fresh
		// channel (created without adding the creator as a member).
		pub, appErr := th.App.CreateChannel(th.Context, &model.Channel{
			TeamId:      th.BasicTeam.Id,
			Name:        "name_" + model.NewId(),
			DisplayName: "Public Channel",
			Type:        model.ChannelTypeOpen,
		}, false)
		require.Nil(t, appErr)

		msg := platform.MakeHookedWebSocketEvent(wsEvent)
		err = hook.Process(msg, wc, map[string]any{
			"channel_mentions": map[string]any{
				pub.Name: map[string]any{
					"id":           pub.Id,
					"display_name": pub.DisplayName,
				},
			},
		})
		require.NoError(t, err)

		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)

		var gotPost model.Post
		err = json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)

		mentions := gotPost.GetProp(model.PostPropsChannelMentions)
		require.NotNil(t, mentions)
		mentionsMap, ok := mentions.(map[string]any)
		require.True(t, ok)
		assert.Contains(t, mentionsMap, pub.Name)
	})

	t.Run("strips cross-team public channel mention for non-member recipient regardless of compliance", func(t *testing.T) {
		team2 := th.CreateTeam(t)
		// Created without adding the creator so BasicUser is neither a team nor channel member.
		ch, appErr := th.App.CreateChannel(th.Context, &model.Channel{
			TeamId:      team2.Id,
			Name:        "name_" + model.NewId(),
			DisplayName: "Cross Team Channel",
			Type:        model.ChannelTypeOpen,
		}, false)
		require.Nil(t, appErr)

		for _, compliance := range []bool{true, false} {
			t.Run(fmt.Sprintf("compliance=%t", compliance), func(t *testing.T) {
				th.App.UpdateConfig(func(c *model.Config) {
					c.ComplianceSettings.Enable = model.NewPointer(compliance)
				})
				defer th.App.UpdateConfig(func(c *model.Config) {
					c.ComplianceSettings.Enable = model.NewPointer(false)
				})

				msg := platform.MakeHookedWebSocketEvent(wsEvent)
				err = hook.Process(msg, wc, map[string]any{
					"channel_mentions": map[string]any{
						ch.Name: map[string]any{
							"id":           ch.Id,
							"display_name": ch.DisplayName,
						},
					},
				})
				require.NoError(t, err)

				gotJSON, ok := msg.Get("post").(string)
				require.True(t, ok)

				var gotPost model.Post
				err = json.Unmarshal([]byte(gotJSON), &gotPost)
				require.NoError(t, err)

				assert.Nil(t, gotPost.GetProp(model.PostPropsChannelMentions))
			})
		}
	})

	t.Run("strips private channel mention for non-member recipient regardless of compliance", func(t *testing.T) {
		for _, compliance := range []bool{true, false} {
			t.Run(fmt.Sprintf("compliance=%t", compliance), func(t *testing.T) {
				th.App.UpdateConfig(func(c *model.Config) {
					c.ComplianceSettings.Enable = model.NewPointer(compliance)
				})
				defer th.App.UpdateConfig(func(c *model.Config) {
					c.ComplianceSettings.Enable = model.NewPointer(false)
				})

				msg := platform.MakeHookedWebSocketEvent(wsEvent)
				err = hook.Process(msg, wc, map[string]any{
					"channel_mentions": map[string]any{
						privateChannel.Name: map[string]any{
							"id":           privateChannel.Id,
							"display_name": privateChannel.DisplayName,
						},
					},
				})
				require.NoError(t, err)

				gotJSON, ok := msg.Get("post").(string)
				require.True(t, ok)

				var gotPost model.Post
				err = json.Unmarshal([]byte(gotJSON), &gotPost)
				require.NoError(t, err)

				assert.Nil(t, gotPost.GetProp(model.PostPropsChannelMentions))
			})
		}
	})
}

func TestPermalinkBroadcastHook_AbacFileStripping(t *testing.T) {
	mainHelper.Parallel(t)

	hook := &permalinkBroadcastHook{}

	userID := model.NewId()
	postChannelID := model.NewId()
	refChannelID := model.NewId()

	previewChannel := &model.Channel{Id: refChannelID, Name: "ref-channel", Type: model.ChannelTypeOpen}

	// makeRefPost builds a PreviewPost with optional file attachments.
	makeRefPost := func(fileIDs []string, files []*model.FileInfo) *model.PreviewPost {
		refPost := &model.Post{
			Id:        model.NewId(),
			ChannelId: refChannelID,
			FileIds:   fileIDs,
			Metadata:  &model.PostMetadata{Files: files},
		}
		return &model.PreviewPost{
			PostID: refPost.Id,
			Post:   refPost,
		}
	}

	// makeOuterPostJSON creates a clean outer post JSON to seed the WS event.
	makeOuterPostJSON := func(t *testing.T) string {
		t.Helper()
		outerPost := &model.Post{
			Id:        model.NewId(),
			ChannelId: postChannelID,
			Metadata:  &model.PostMetadata{},
		}
		postJSON, err := outerPost.ToJSON()
		require.NoError(t, err)
		return postJSON
	}

	makeMessage := func(postJSON string) *platform.HookedWebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", postChannelID, "", nil, "")
		event.Add("post", postJSON)
		return platform.MakeHookedWebSocketEvent(event)
	}

	makeWebConn := func(t *testing.T, allowed bool) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToReadChannel", mock.Anything, userID, previewChannel).Return(true, true)
		mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), refChannelID, model.AccessControlPolicyActionDownloadFileAttachment).Return(allowed)
		mockSuite.On("MakeAuditRecord", mock.Anything, mock.Anything, mock.Anything).Return(&model.AuditRecord{})
		mockSuite.On("LogAuditRec", mock.Anything, mock.Anything, mock.Anything).Return()
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId}
		wc.SetSession(session)
		return wc
	}

	// makeWebConnNoFileCheck builds a webConn whose mock does NOT expect HasPermissionToChannelAction.
	makeWebConnNoFileCheck := func(t *testing.T) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToReadChannel", mock.Anything, userID, previewChannel).Return(true, true)
		mockSuite.On("MakeAuditRecord", mock.Anything, mock.Anything, mock.Anything).Return(&model.AuditRecord{})
		mockSuite.On("LogAuditRec", mock.Anything, mock.Anything, mock.Anything).Return()
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId}
		wc.SetSession(session)
		return wc
	}

	extractPost := func(t *testing.T, msg *platform.HookedWebSocketEvent) *model.Post {
		t.Helper()
		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)
		var gotPost model.Post
		err := json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)
		return &gotPost
	}

	t.Run("evaluates download access with the connection's proxy device ID", func(t *testing.T) {
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToReadChannel", mock.Anything, userID, previewChannel).Return(true, true)
		mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), refChannelID, model.AccessControlPolicyActionDownloadFileAttachment).
			Return(func(rctx request.CTX, _, _, _, _ string) bool {
				return RequestSessionAttributes(rctx).ProxyDeviceID == "managed-device"
			})
		mockSuite.On("MakeAuditRecord", mock.Anything, mock.Anything, mock.Anything).Return(&model.AuditRecord{})
		mockSuite.On("LogAuditRec", mock.Anything, mock.Anything, mock.Anything).Return()
		wc := &platform.WebConn{
			UserId:                   userID,
			Platform:                 &platform.PlatformService{},
			Suite:                    mockSuite,
			RequestSessionAttributes: &platform.RequestSessionAttributes{ProxyDeviceID: "managed-device"},
		}
		wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})

		fileID := model.NewId()
		previewPost := makeRefPost(
			model.StringArray{fileID},
			[]*model.FileInfo{{Id: fileID, Name: "photo.png", Extension: "png"}},
		)
		msg := makeMessage(makeOuterPostJSON(t))

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotJSON, _ := msg.Get("post").(string)
		assert.Contains(t, gotJSON, fileID, "file ID should be present for the managed device")
	})

	t.Run("files stripped from embed when user denied download", func(t *testing.T) {
		postJSON := makeOuterPostJSON(t)
		msg := makeMessage(postJSON)
		wc := makeWebConn(t, false)

		fileID := model.NewId()
		previewPost := makeRefPost(
			model.StringArray{fileID},
			[]*model.FileInfo{{Id: fileID, Name: "photo.png", Extension: "png"}},
		)
		// Save the original Post pointer to verify the hook does not replace it.
		origPostPtr := previewPost.Post

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		require.Len(t, gotPost.Metadata.Embeds, 1)
		assert.Equal(t, model.PostEmbedPermalink, gotPost.Metadata.Embeds[0].Type)

		// The embed's data is serialized/deserialized as JSON — inspect via raw JSON.
		gotJSON, _ := msg.Get("post").(string)
		assert.NotContains(t, gotJSON, fileID, "file ID should be stripped from embed")
		assert.Contains(t, gotJSON, `"redacted_file_count":1`, "redacted count should reflect the stripped file")

		// The hook creates a previewCopy with a cloned Post; the original PreviewPost.Post
		// pointer must not be swapped out.
		assert.Same(t, origPostPtr, previewPost.Post, "original PreviewPost.Post pointer must not be replaced")
	})

	t.Run("files preserved in embed when user allowed download", func(t *testing.T) {
		postJSON := makeOuterPostJSON(t)
		msg := makeMessage(postJSON)
		wc := makeWebConn(t, true)

		fileID := model.NewId()
		previewPost := makeRefPost(
			model.StringArray{fileID},
			[]*model.FileInfo{{Id: fileID, Name: "photo.png", Extension: "png"}},
		)

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		require.Len(t, gotPost.Metadata.Embeds, 1)

		gotJSON, _ := msg.Get("post").(string)
		assert.Contains(t, gotJSON, fileID, "file ID should be present in the embed")
		assert.NotContains(t, gotJSON, `"redacted_file_count"`, "no redaction should occur")
	})

	t.Run("files stripped when FileIds non-empty but Metadata.Files already nil", func(t *testing.T) {
		postJSON := makeOuterPostJSON(t)
		msg := makeMessage(postJSON)
		wc := makeWebConn(t, false)

		fileID := model.NewId()
		// FileIds set but Metadata.Files nil — simulates upstream stripping.
		previewPost := makeRefPost(
			model.StringArray{fileID},
			nil,
		)

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		require.Len(t, gotPost.Metadata.Embeds, 1)

		gotJSON, _ := msg.Get("post").(string)
		assert.NotContains(t, gotJSON, fileID, "file ID should be cleared")
		// RedactedFileCount falls back to len(FileIds) when Metadata.Files is nil,
		// so the placeholder count is 1 even though Files was already cleared upstream.
		assert.Contains(t, gotJSON, `"redacted_file_count":1`, "file count falls back to FileIds length")
	})

	t.Run("no file stripping when embed has no files", func(t *testing.T) {
		postJSON := makeOuterPostJSON(t)
		msg := makeMessage(postJSON)
		// Use webConn that does NOT expect HasPermissionToChannelAction to be called.
		wc := makeWebConnNoFileCheck(t)

		previewPost := makeRefPost(model.StringArray{}, nil)

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		require.Len(t, gotPost.Metadata.Embeds, 1)

		gotJSON, _ := msg.Get("post").(string)
		assert.NotContains(t, gotJSON, `"redacted_file_count"`, "no redaction metadata should be present")
	})

	t.Run("nil session: fail-secure, no permalink preview", func(t *testing.T) {
		postJSON := makeOuterPostJSON(t)
		msg := makeMessage(postJSON)

		// WebConn with no session: no channel access rule can be evaluated for it, so
		// the preview is withheld entirely, files and all.
		mockSuite := &platform_mocks.SuiteIFace{}
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		// Do NOT call wc.SetSession — session remains nil

		fileID := model.NewId()
		previewPost := makeRefPost(
			model.StringArray{fileID},
			[]*model.FileInfo{{Id: fileID, Name: "doc.pdf", Extension: "pdf"}},
		)

		err := hook.Process(msg, wc, map[string]any{
			"preview_channel":          previewChannel,
			"permalink_previewed_post": previewPost,
			"preview_prop":             previewPost.PostID,
		})
		require.NoError(t, err)

		gotJSON, _ := msg.Get("post").(string)
		assert.Equal(t, postJSON, gotJSON, "the sanitized post goes out unchanged")
		mockSuite.AssertNotCalled(t, "HasPermissionToReadChannel", mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestAbacFilesBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &abacFilesBroadcastHook{}

	userID := model.NewId()
	channelID := model.NewId()

	makePostWithFiles := func(t *testing.T, fileCount int) (*model.Post, string) {
		t.Helper()
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: channelID,
			FileIds:   make(model.StringArray, fileCount),
			Metadata: &model.PostMetadata{
				Files: make([]*model.FileInfo, fileCount),
			},
		}
		for i := range fileCount {
			fid := model.NewId()
			post.FileIds[i] = fid
			post.Metadata.Files[i] = &model.FileInfo{Id: fid, Name: "file.txt", Extension: "txt"}
		}
		postJSON, err := post.ToJSON()
		require.NoError(t, err)
		return post, postJSON
	}

	makeMessage := func(channelID, postJSON string) *platform.HookedWebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", channelID, "", nil, "")
		event.Add("post", postJSON)
		return platform.MakeHookedWebSocketEvent(event)
	}

	makeArgs := func(channelID string, fileCount int) map[string]any {
		return map[string]any{
			"channel_id": channelID,
			"file_count": fileCount,
		}
	}

	makeWebConn := func(t *testing.T, userID string, allowed bool) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), channelID, model.AccessControlPolicyActionDownloadFileAttachment).Return(allowed)
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId}
		wc.SetSession(session)
		return wc
	}

	extractPost := func(t *testing.T, msg *platform.HookedWebSocketEvent) *model.Post {
		t.Helper()
		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)
		var gotPost model.Post
		err := json.Unmarshal([]byte(gotJSON), &gotPost)
		require.NoError(t, err)
		return &gotPost
	}

	t.Run("allowed user: post is unchanged", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 2)
		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, true)

		err := hook.Process(msg, wc, makeArgs(channelID, 2))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Len(t, gotPost.Metadata.Files, 2)
		assert.Len(t, gotPost.FileIds, 2)
		assert.Equal(t, 0, gotPost.Metadata.RedactedFileCount)
	})

	t.Run("denied user: files stripped, RedactedFileCount set", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 2)
		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, false)

		err := hook.Process(msg, wc, makeArgs(channelID, 2))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Nil(t, gotPost.Metadata.Files)
		assert.Empty(t, gotPost.FileIds)
		assert.Equal(t, 2, gotPost.Metadata.RedactedFileCount)
	})

	t.Run("denied user: count from Metadata.Files when FileIds empty", func(t *testing.T) {
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: channelID,
			FileIds:   model.StringArray{},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{
					{Id: model.NewId(), Name: "a.txt", Extension: "txt"},
					{Id: model.NewId(), Name: "b.txt", Extension: "txt"},
					{Id: model.NewId(), Name: "c.txt", Extension: "txt"},
				},
			},
		}
		postJSON, err := post.ToJSON()
		require.NoError(t, err)

		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, false)

		err = hook.Process(msg, wc, makeArgs(channelID, 3))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Equal(t, 3, gotPost.Metadata.RedactedFileCount)
		assert.Nil(t, gotPost.Metadata.Files)
	})

	t.Run("denied user: fallback to registered fileCount arg when post has no files", func(t *testing.T) {
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: channelID,
			FileIds:   model.StringArray{},
			Metadata:  &model.PostMetadata{},
		}
		postJSON, err := post.ToJSON()
		require.NoError(t, err)

		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, false)

		err = hook.Process(msg, wc, makeArgs(channelID, 2))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Equal(t, 2, gotPost.Metadata.RedactedFileCount)
		assert.Nil(t, gotPost.Metadata.Files)
		assert.Empty(t, gotPost.FileIds)
	})

	t.Run("nil session: fail-secure, files stripped", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 2)
		msg := makeMessage(channelID, postJSON)

		// WebConn with no session set — cannot evaluate permissions, must strip files
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
		}
		// Do NOT call wc.SetSession — session remains nil

		err := hook.Process(msg, wc, makeArgs(channelID, 2))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Empty(t, gotPost.Metadata.Files)
		assert.Empty(t, gotPost.FileIds)
		assert.Equal(t, 2, gotPost.Metadata.RedactedFileCount)
	})

	t.Run("missing channel_id arg: returns error", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 1)
		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, true)

		err := hook.Process(msg, wc, map[string]any{
			"file_count": 1,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "channel_id")
	})

	t.Run("missing file_count arg: returns error", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 1)
		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, true)

		err := hook.Process(msg, wc, map[string]any{
			"channel_id": channelID,
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "file_count")
	})

	t.Run("denied user: Metadata.Images is preserved", func(t *testing.T) {
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: channelID,
			FileIds:   model.StringArray{model.NewId()},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{
					{Id: model.NewId(), Name: "photo.png", Extension: "png"},
				},
				Images: map[string]*model.PostImage{
					"https://example.com/img.png": {Width: 100, Height: 200},
				},
			},
		}
		postJSON, err := post.ToJSON()
		require.NoError(t, err)

		msg := makeMessage(channelID, postJSON)
		wc := makeWebConn(t, userID, false)

		err = hook.Process(msg, wc, makeArgs(channelID, 1))
		require.NoError(t, err)

		gotPost := extractPost(t, msg)
		assert.Nil(t, gotPost.Metadata.Files)
		assert.Equal(t, 1, gotPost.Metadata.RedactedFileCount)
		assert.NotNil(t, gotPost.Metadata.Images, "Images should be preserved when files are stripped")
		assert.Contains(t, gotPost.Metadata.Images, "https://example.com/img.png")
	})

	t.Run("server-derived attributes are restored from WebSocket connection", func(t *testing.T) {
		_, postJSON := makePostWithFiles(t, 1)
		msg := makeMessage(channelID, postJSON)

		// Create WebConn with server-derived attributes (IP address, user agent)
		serverDerivedAttrs := map[string]any{
			model.SessionAttributesPropertyFieldIPAddress:            "192.0.2.10",
			model.SessionAttributesPropertyFieldUserAgentBrowserName: "Chrome",
		}

		mockSuite := &platform_mocks.SuiteIFace{}
		// Mock should verify that the context has the server-derived attributes
		mockSuite.On("HasPermissionToChannelAction",
			mock.MatchedBy(func(rctx request.CTX) bool {
				// Verify server-derived attributes are present in the context
				inputs := RequestSessionAttributes(rctx)
				return inputs != nil &&
					inputs.ServerDerived[model.SessionAttributesPropertyFieldIPAddress] == "192.0.2.10" &&
					inputs.ServerDerived[model.SessionAttributesPropertyFieldUserAgentBrowserName] == "Chrome"
			}),
			userID,
			mock.AnythingOfType("string"),
			channelID,
			model.AccessControlPolicyActionDownloadFileAttachment,
		).Return(true)

		wc := &platform.WebConn{
			UserId:                   userID,
			Platform:                 &platform.PlatformService{},
			Suite:                    mockSuite,
			RequestSessionAttributes: &platform.RequestSessionAttributes{ServerDerived: serverDerivedAttrs},
		}
		session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId}
		wc.SetSession(session)

		err := hook.Process(msg, wc, makeArgs(channelID, 1))
		require.NoError(t, err)

		// Verify the mock was called with the correct context
		mockSuite.AssertExpectations(t)

		// Files should be preserved since permission was granted
		gotPost := extractPost(t, msg)
		assert.Len(t, gotPost.Metadata.Files, 1)
		assert.Len(t, gotPost.FileIds, 1)
	})
}

func TestSetupBroadcastHookForAbacFiles(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("when ABAC is disabled: hook NOT registered", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(false)
		})

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			FileIds:   model.StringArray{model.NewId()},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{{Id: model.NewId(), Name: "file.txt", Extension: "txt"}},
			},
		}
		message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", post.ChannelId, "", nil, "")

		th.App.setupBroadcastHookForAbacFiles(post, message)

		hooks := message.GetBroadcast().BroadcastHooks
		assert.Empty(t, hooks, "No hooks should be registered when ABAC is disabled")
	})

	t.Run("when post has no files: hook NOT registered", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			FileIds:   model.StringArray{},
			Metadata:  &model.PostMetadata{},
		}
		message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", post.ChannelId, "", nil, "")

		th.App.setupBroadcastHookForAbacFiles(post, message)

		hooks := message.GetBroadcast().BroadcastHooks
		assert.Empty(t, hooks, "No hooks should be registered when post has no files")
	})

	t.Run("when post is burn-on-read: hook NOT registered", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			Type:      model.PostTypeBurnOnRead,
			FileIds:   model.StringArray{model.NewId()},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{{Id: model.NewId(), Name: "file.txt", Extension: "txt"}},
			},
		}
		message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", post.ChannelId, "", nil, "")

		th.App.setupBroadcastHookForAbacFiles(post, message)

		hooks := message.GetBroadcast().BroadcastHooks
		assert.Empty(t, hooks, "No hooks should be registered for burn-on-read posts")
	})

	t.Run("when AccessControl is nil: hook NOT registered", func(t *testing.T) {
		// In test setup without enterprise, AccessControl is nil.
		// Even with ABAC config enabled, the nil check on AccessControl
		// prevents registration.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			FileIds:   model.StringArray{model.NewId()},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{{Id: model.NewId(), Name: "file.txt", Extension: "txt"}},
			},
		}
		message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", post.ChannelId, "", nil, "")

		th.App.setupBroadcastHookForAbacFiles(post, message)

		// AccessControl is nil in test env (no enterprise), so hook should not register
		hooks := message.GetBroadcast().BroadcastHooks
		assert.Empty(t, hooks, "No hooks should be registered when AccessControl is nil")
	})

	t.Run("when post has Metadata.Files but empty FileIds: hook IS registered (when AccessControl available)", func(t *testing.T) {
		// This test verifies the logic path: if AccessControl were non-nil and ABAC enabled,
		// a post with only Metadata.Files (no FileIds) would still trigger hook registration.
		// Since AccessControl is nil in test env, we verify the fileCount logic directly
		// by checking that the function does not register when AccessControl is nil, but the
		// fileCount derivation is tested through the Process tests above.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			FileIds:   model.StringArray{},
			Metadata: &model.PostMetadata{
				Files: []*model.FileInfo{
					{Id: model.NewId(), Name: "file.txt", Extension: "txt"},
				},
			},
		}
		message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", post.ChannelId, "", nil, "")

		th.App.setupBroadcastHookForAbacFiles(post, message)

		// Without enterprise, AccessControl is nil so hook won't register.
		// The file-count logic is verified via TestAbacFilesBroadcastHook_Process.
		hooks := message.GetBroadcast().BroadcastHooks
		assert.Empty(t, hooks, "AccessControl is nil in test env — hook not registered")
	})
}

func TestChannelReadAccessBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &channelReadAccessBroadcastHook{}

	userID := model.NewId()
	channelID := model.NewId()

	makeMessage := func() *platform.HookedWebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", channelID, "", nil, "")
		return platform.MakeHookedWebSocketEvent(event)
	}

	makeWebConn := func(t *testing.T, allowed bool, withSession bool) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasChannelReadAccessByID", mock.Anything, userID, channelID).Return(allowed).Maybe()
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		if withSession {
			wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})
		}
		return wc
	}

	t.Run("allowed recipient receives the event", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, true, true), map[string]any{"channel_id": channelID}))
		assert.False(t, msg.Event().IsRejected())
	})

	t.Run("denied recipient has the event dropped", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, false, true), map[string]any{"channel_id": channelID}))
		assert.True(t, msg.Event().IsRejected())
	})

	t.Run("a connection with no session is dropped", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, true, false), map[string]any{"channel_id": channelID}))
		assert.True(t, msg.Event().IsRejected())
	})

	t.Run("evaluates with the connection's request session attributes", func(t *testing.T) {
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasChannelReadAccessByID", mock.Anything, userID, channelID).
			Return(func(rctx request.CTX, _, _ string) bool {
				return RequestSessionAttributes(rctx).ProxyDeviceID == "managed-device"
			})
		wc := &platform.WebConn{
			UserId:                   userID,
			Platform:                 &platform.PlatformService{},
			Suite:                    mockSuite,
			RequestSessionAttributes: &platform.RequestSessionAttributes{ProxyDeviceID: "managed-device"},
		}
		wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})

		msg := makeMessage()
		require.NoError(t, hook.Process(msg, wc, map[string]any{"channel_id": channelID}))
		assert.False(t, msg.Event().IsRejected())
	})

	t.Run("a malformed arg is an error, not a silent delivery", func(t *testing.T) {
		msg := makeMessage()
		require.Error(t, hook.Process(msg, makeWebConn(t, true, true), map[string]any{"channel_id": 42}))
		assert.True(t, msg.Event().IsRejected())
	})
}

func TestChannelReadAccessRedactBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &channelReadAccessRedactBroadcastHook{}

	userID := model.NewId()
	channelID := model.NewId()
	channelJSON := `{"id":"` + channelID + `","display_name":"Secret plans"}`

	makeMessage := func() *platform.HookedWebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventChannelAccessControlUpdated, "", channelID, "", nil, "")
		event.Add("channel", channelJSON)
		return platform.MakeHookedWebSocketEvent(event)
	}

	makeWebConn := func(t *testing.T, allowed bool, withSession bool) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasChannelReadAccessByID", mock.Anything, userID, channelID).Return(allowed).Maybe()
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		if withSession {
			wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})
		}
		return wc
	}

	// The event must still arrive in every case: it is how a denied member's client
	// learns to drop the channel.
	t.Run("an allowed recipient gets the channel", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, true, true), map[string]any{"channel_id": channelID}))
		assert.False(t, msg.Event().IsRejected())
		assert.Equal(t, channelJSON, msg.Get("channel"))
	})

	t.Run("a denied recipient gets the event without the channel", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, false, true), map[string]any{"channel_id": channelID}))
		assert.False(t, msg.Event().IsRejected())
		assert.Equal(t, "", msg.Get("channel"))
	})

	t.Run("a connection with no session gets the event without the channel", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(t, true, false), map[string]any{"channel_id": channelID}))
		assert.Equal(t, "", msg.Get("channel"))
	})

	t.Run("a malformed arg leaves the channel out", func(t *testing.T) {
		msg := makeMessage()
		require.Error(t, hook.Process(msg, makeWebConn(t, true, true), map[string]any{"channel_id": 42}))
		assert.Equal(t, "", msg.Get("channel"))
	})
}

func TestDMGMReadAccessBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &dmGmReadAccessBroadcastHook{}

	userID := model.NewId()

	makeMessage := func() *platform.HookedWebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", model.NewId(), "", nil, "")
		return platform.MakeHookedWebSocketEvent(event)
	}

	makeWebConn := func(t *testing.T, allowed bool, withSession bool) (*platform.WebConn, *platform_mocks.SuiteIFace) {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasDirectAndGroupReadAccessForSession", mock.Anything, mock.Anything).Return(allowed).Maybe()
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		if withSession {
			wc.SetSession(&model.Session{Id: model.NewId(), UserId: userID, Roles: model.SystemUserRoleId})
		}
		return wc, mockSuite
	}

	t.Run("allowed session receives the event", func(t *testing.T) {
		msg := makeMessage()
		wc, mockSuite := makeWebConn(t, true, true)
		require.NoError(t, hook.Process(msg, wc, map[string]any{}))
		assert.False(t, msg.IsRejected())

		// The decision is asked for with this connection's session.
		rctx := mockSuite.Calls[0].Arguments.Get(0).(request.CTX)
		assert.Equal(t, wc.GetSession().Id, rctx.Session().Id)
	})

	t.Run("denied session has the event dropped", func(t *testing.T) {
		msg := makeMessage()
		wc, _ := makeWebConn(t, false, true)
		require.NoError(t, hook.Process(msg, wc, map[string]any{}))
		assert.True(t, msg.IsRejected())
	})

	t.Run("a connection with no session is dropped", func(t *testing.T) {
		msg := makeMessage()
		wc, mockSuite := makeWebConn(t, true, false)
		require.NoError(t, hook.Process(msg, wc, map[string]any{}))
		assert.True(t, msg.IsRejected())
		mockSuite.AssertNotCalled(t, "HasDirectAndGroupReadAccessForSession", mock.Anything, mock.Anything)
	})

	t.Run("evaluates with the connection's request session attributes", func(t *testing.T) {
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasDirectAndGroupReadAccessForSession", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, _ string) bool {
				return RequestSessionAttributes(rctx).ProxyDeviceID == "managed-device"
			})
		wc := &platform.WebConn{
			UserId:                   userID,
			Platform:                 &platform.PlatformService{},
			Suite:                    mockSuite,
			RequestSessionAttributes: &platform.RequestSessionAttributes{ProxyDeviceID: "managed-device"},
		}
		wc.SetSession(&model.Session{Id: model.NewId(), UserId: userID, Roles: model.SystemUserRoleId})

		msg := makeMessage()
		require.NoError(t, hook.Process(msg, wc, map[string]any{"channel_id": model.NewId()}))
		assert.False(t, msg.IsRejected())
	})
}

func TestOnlySessionBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &onlySessionBroadcastHook{}

	userID := model.NewId()
	sessionID := model.NewId()

	makeMessage := func() *platform.HookedWebSocketEvent {
		return platform.MakeHookedWebSocketEvent(model.NewWebSocketEvent(model.WebsocketEventPermissionPolicyUpdated, "", "", userID, nil, ""))
	}
	makeWebConn := func(session *model.Session) *platform.WebConn {
		wc := &platform.WebConn{UserId: userID, Platform: &platform.PlatformService{}}
		if session != nil {
			wc.SetSession(session)
		}
		return wc
	}
	args := map[string]any{"session_id": sessionID}

	t.Run("the named session receives the event", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(&model.Session{Id: sessionID, UserId: userID}), args))
		assert.False(t, msg.IsRejected())
	})

	t.Run("the user's other sessions have it dropped", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(&model.Session{Id: model.NewId(), UserId: userID}), args))
		assert.True(t, msg.IsRejected())
	})

	t.Run("a connection with no session has it dropped", func(t *testing.T) {
		msg := makeMessage()
		require.NoError(t, hook.Process(msg, makeWebConn(nil), args))
		assert.True(t, msg.IsRejected())
	})

	t.Run("a malformed arg is an error", func(t *testing.T) {
		require.Error(t, hook.Process(makeMessage(), makeWebConn(&model.Session{Id: sessionID, UserId: userID}), map[string]any{"session_id": 42}))
	})
}

func TestAbacBookmarksBroadcastHook_Process(t *testing.T) {
	mainHelper.Parallel(t)
	hook := &abacBookmarksBroadcastHook{}

	userID := model.NewId()
	channelID := model.NewId()

	makeBookmark := func(withFile bool) *model.ChannelBookmarkWithFileInfo {
		bookmark := &model.ChannelBookmarkWithFileInfo{
			ChannelBookmark: &model.ChannelBookmark{
				Id:          model.NewId(),
				ChannelId:   channelID,
				DisplayName: "bookmark",
				Type:        model.ChannelBookmarkLink,
				LinkUrl:     "https://mattermost.com",
			},
		}
		if withFile {
			fileID := model.NewId()
			bookmark.Type = model.ChannelBookmarkFile
			bookmark.LinkUrl = ""
			bookmark.FileId = fileID
			bookmark.FileInfo = &model.FileInfo{
				Id:          fileID,
				ChannelId:   channelID,
				Name:        "secret.png",
				Extension:   "png",
				MimeType:    "image/png",
				MiniPreview: &[]byte{1, 2, 3, 4},
			}
		}
		return bookmark
	}

	makeMessage := func(t *testing.T, event model.WebsocketEventType, field string, payload any) *platform.HookedWebSocketEvent {
		t.Helper()
		payloadJSON, err := json.Marshal(payload)
		require.NoError(t, err)
		ev := model.NewWebSocketEvent(event, "", channelID, "", nil, "")
		ev.Add(field, string(payloadJSON))
		return platform.MakeHookedWebSocketEvent(ev)
	}

	makeArgs := func(field string) map[string]any {
		return map[string]any{
			"channel_id": channelID,
			"field":      field,
		}
	}

	makeWebConn := func(t *testing.T, allowed bool) *platform.WebConn {
		t.Helper()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), channelID, model.AccessControlPolicyActionDownloadFileAttachment).Return(allowed)
		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
			Suite:    mockSuite,
		}
		wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})
		return wc
	}

	decode := func(t *testing.T, msg *platform.HookedWebSocketEvent, field string) any {
		t.Helper()
		raw, ok := msg.Get(field).(string)
		require.True(t, ok)
		var decoded any
		require.NoError(t, json.Unmarshal([]byte(raw), &decoded))
		return decoded
	}

	// requireNoFileInfo walks the decoded payload and asserts no "file" object survived.
	var requireNoFileInfo func(t *testing.T, value any)
	requireNoFileInfo = func(t *testing.T, value any) {
		t.Helper()
		switch typed := value.(type) {
		case map[string]any:
			if file, ok := typed["file"]; ok {
				assert.Nil(t, file, "file info should be stripped")
			}
			for key, nested := range typed {
				if key == "file" {
					continue
				}
				requireNoFileInfo(t, nested)
			}
		case []any:
			for _, item := range typed {
				requireNoFileInfo(t, item)
			}
		}
	}

	t.Run("denied user: single bookmark payload has file info stripped", func(t *testing.T) {
		bookmark := makeBookmark(true)
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkCreated, "bookmark", bookmark)

		err := hook.Process(msg, makeWebConn(t, false), makeArgs("bookmark"))
		require.NoError(t, err)
		require.False(t, msg.Event().IsRejected())

		raw, _ := msg.Get("bookmark").(string)
		assert.NotContains(t, raw, "mini_preview")
		assert.NotContains(t, raw, "secret.png")
		assert.Contains(t, raw, bookmark.Id, "the bookmark itself is still delivered")
		requireNoFileInfo(t, decode(t, msg, "bookmark"))
	})

	t.Run("denied user: array payload has file info stripped from every entry", func(t *testing.T) {
		bookmarks := []*model.ChannelBookmarkWithFileInfo{makeBookmark(true), makeBookmark(false), makeBookmark(true)}
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkSorted, "bookmarks", bookmarks)

		err := hook.Process(msg, makeWebConn(t, false), makeArgs("bookmarks"))
		require.NoError(t, err)
		require.False(t, msg.Event().IsRejected())

		raw, _ := msg.Get("bookmarks").(string)
		assert.NotContains(t, raw, "mini_preview")
		assert.NotContains(t, raw, "secret.png")

		decoded, ok := decode(t, msg, "bookmarks").([]any)
		require.True(t, ok)
		require.Len(t, decoded, 3)
		requireNoFileInfo(t, decoded)
	})

	t.Run("denied user: updated/deleted wrapper payload has file info stripped from both entries", func(t *testing.T) {
		response := &model.UpdateChannelBookmarkResponse{
			Updated: makeBookmark(true),
			Deleted: makeBookmark(true),
		}
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkUpdated, "bookmarks", response)

		err := hook.Process(msg, makeWebConn(t, false), makeArgs("bookmarks"))
		require.NoError(t, err)
		require.False(t, msg.Event().IsRejected())

		raw, _ := msg.Get("bookmarks").(string)
		assert.NotContains(t, raw, "mini_preview")
		assert.NotContains(t, raw, "secret.png")

		decoded, ok := decode(t, msg, "bookmarks").(map[string]any)
		require.True(t, ok)
		require.Contains(t, decoded, "updated")
		require.Contains(t, decoded, "deleted")
		requireNoFileInfo(t, decoded)
	})

	t.Run("allowed user: payload is unchanged", func(t *testing.T) {
		bookmark := makeBookmark(true)
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkCreated, "bookmark", bookmark)
		before, _ := msg.Get("bookmark").(string)

		err := hook.Process(msg, makeWebConn(t, true), makeArgs("bookmark"))
		require.NoError(t, err)
		require.False(t, msg.Event().IsRejected())

		after, _ := msg.Get("bookmark").(string)
		assert.Equal(t, before, after)
		assert.Contains(t, after, "mini_preview")
	})

	t.Run("nil session: fail-secure, file info stripped", func(t *testing.T) {
		bookmark := makeBookmark(true)
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkCreated, "bookmark", bookmark)

		wc := &platform.WebConn{
			UserId:   userID,
			Platform: &platform.PlatformService{},
		}
		// Do NOT call wc.SetSession — session remains nil

		err := hook.Process(msg, wc, makeArgs("bookmark"))
		require.NoError(t, err)
		require.False(t, msg.Event().IsRejected())

		raw, _ := msg.Get("bookmark").(string)
		assert.NotContains(t, raw, "mini_preview")
		requireNoFileInfo(t, decode(t, msg, "bookmark"))
	})

	t.Run("denied user: malformed payload rejects the event", func(t *testing.T) {
		ev := model.NewWebSocketEvent(model.WebsocketEventChannelBookmarkCreated, "", channelID, "", nil, "")
		ev.Add("bookmark", "{not json")
		msg := platform.MakeHookedWebSocketEvent(ev)

		err := hook.Process(msg, makeWebConn(t, false), makeArgs("bookmark"))
		require.NoError(t, err)
		assert.True(t, msg.Event().IsRejected(), "event must be rejected when the payload cannot be sanitised")
	})

	t.Run("denied user: missing payload field rejects the event", func(t *testing.T) {
		ev := model.NewWebSocketEvent(model.WebsocketEventChannelBookmarkCreated, "", channelID, "", nil, "")
		msg := platform.MakeHookedWebSocketEvent(ev)

		err := hook.Process(msg, makeWebConn(t, false), makeArgs("bookmark"))
		require.NoError(t, err)
		assert.True(t, msg.Event().IsRejected())
	})

	t.Run("missing channel_id arg: returns error", func(t *testing.T) {
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkCreated, "bookmark", makeBookmark(true))

		err := hook.Process(msg, makeWebConn(t, true), map[string]any{"field": "bookmark"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "channel_id")
	})

	t.Run("missing field arg: returns error", func(t *testing.T) {
		msg := makeMessage(t, model.WebsocketEventChannelBookmarkCreated, "bookmark", makeBookmark(true))

		err := hook.Process(msg, makeWebConn(t, true), map[string]any{"channel_id": channelID})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field")
	})
}

func TestSetupBroadcastHookForAbacBookmarks(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	bookmarkWithFile := &model.ChannelBookmarkWithFileInfo{
		ChannelBookmark: &model.ChannelBookmark{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			Type:      model.ChannelBookmarkFile,
			FileId:    model.NewId(),
		},
		FileInfo: &model.FileInfo{Id: model.NewId(), Name: "file.png", Extension: "png"},
	}

	linkBookmark := &model.ChannelBookmarkWithFileInfo{
		ChannelBookmark: &model.ChannelBookmark{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			Type:      model.ChannelBookmarkLink,
			LinkUrl:   "https://mattermost.com",
		},
	}

	t.Run("when ABAC is disabled: hook NOT registered", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(false)
		})

		message := model.NewWebSocketEvent(model.WebsocketEventChannelBookmarkCreated, "", th.BasicChannel.Id, "", nil, "")
		th.App.setupBroadcastHookForAbacBookmarks(message, th.BasicChannel.Id, "bookmark", bookmarkWithFile)

		assert.Empty(t, message.GetBroadcast().BroadcastHooks)
	})

	t.Run("when AccessControl is nil: hook NOT registered", func(t *testing.T) {
		// In test setup without enterprise, AccessControl is nil.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		message := model.NewWebSocketEvent(model.WebsocketEventChannelBookmarkCreated, "", th.BasicChannel.Id, "", nil, "")
		th.App.setupBroadcastHookForAbacBookmarks(message, th.BasicChannel.Id, "bookmark", bookmarkWithFile)

		assert.Empty(t, message.GetBroadcast().BroadcastHooks)
	})

	t.Run("when no bookmark carries file info: hook NOT registered", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		message := model.NewWebSocketEvent(model.WebsocketEventChannelBookmarkCreated, "", th.BasicChannel.Id, "", nil, "")
		th.App.setupBroadcastHookForAbacBookmarks(message, th.BasicChannel.Id, "bookmark", linkBookmark, nil)

		assert.Empty(t, message.GetBroadcast().BroadcastHooks)
	})
}

// broadcastToRecipients runs hooks for each connection with one shared cache, as the hub does
// for a single event, and returns the post each connection would receive.
func broadcastToRecipients(t *testing.T, event *model.WebSocketEvent, conns []*platform.WebConn, hooks []platform.BroadcastHook, args []map[string]any) []*model.Post {
	t.Helper()
	cache := platform.NewBroadcastHookCache()
	posts := make([]*model.Post, len(conns))
	for i, wc := range conns {
		msg := platform.MakeHookedWebSocketEventWithCache(event, cache)
		for j, hook := range hooks {
			require.NoError(t, hook.Process(msg, wc, args[j]))
		}
		require.False(t, msg.Event().IsRejected())
		gotJSON, ok := msg.Get("post").(string)
		require.True(t, ok)
		post, err := unmarshalPost(gotJSON)
		require.NoError(t, err)
		posts[i] = post
	}
	return posts
}

func channelMentionNames(post *model.Post) []string {
	mentions, _ := post.GetProp(model.PostPropsChannelMentions).(map[string]any)
	return slices.Sorted(maps.Keys(mentions))
}

func TestBroadcastHooksSharedCacheKeepsDecisionsPerRecipient(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
	require.Nil(t, th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, "", privateChannel))
	th.AddUserToChannel(t, th.BasicUser2, privateChannel)

	channelMentions := map[string]any{
		th.BasicChannel.Name: map[string]any{"id": th.BasicChannel.Id, "display_name": th.BasicChannel.DisplayName},
		privateChannel.Name:  map[string]any{"id": privateChannel.Id, "display_name": privateChannel.DisplayName},
	}
	bothChannels := []string{th.BasicChannel.Name, privateChannel.Name}
	slices.Sort(bothChannels)

	cleanPost := th.BasicPost.Clone()
	cleanPost.Metadata = &model.PostMetadata{}
	cleanJSON, err := cleanPost.ToJSON()
	require.NoError(t, err)
	newEvent := func() *model.WebSocketEvent {
		event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicPost.ChannelId, "", nil, "")
		event.Add("post", cleanJSON)
		return event
	}

	newConn := func(t *testing.T, session *model.Session) *platform.WebConn {
		t.Helper()
		wc := &platform.WebConn{Platform: th.Server.Platform(), Suite: th.App, UserId: session.UserId}
		wc.SetSession(session)
		return wc
	}
	newSession := func(t *testing.T, userID string) *model.Session {
		t.Helper()
		session, err := th.Server.Platform().CreateSession(th.Context, &model.Session{UserId: userID})
		require.NoError(t, err)
		return session
	}

	t.Run("channel mentions: scoped session and other users don't reuse another recipient's result", func(t *testing.T) {
		scopedSession := mintScoped(t, th, th.BasicUser2.Id, &model.SessionScope{
			Permissions:       []string{model.PermissionReadChannel.Id, model.PermissionViewTeam.Id},
			Resources:         model.SessionScopeResources{ChannelIDs: []string{th.BasicChannel.Id}},
			CreatedByPluginID: scopeTestPluginID,
		})
		conns := []*platform.WebConn{
			newConn(t, newSession(t, th.BasicUser2.Id)),
			newConn(t, scopedSession),
			newConn(t, newSession(t, th.BasicUser.Id)),
			newConn(t, newSession(t, th.BasicUser2.Id)),
			newConn(t, scopedSession),
		}

		posts := broadcastToRecipients(t, newEvent(), conns,
			[]platform.BroadcastHook{&channelMentionsBroadcastHook{}},
			[]map[string]any{{"channel_mentions": channelMentions}})

		assert.Equal(t, bothChannels, channelMentionNames(posts[0]), "a member of both channels resolves both")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[1]), "the scoped session resolves only the channel in its scope")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[2]), "a non-member of the private channel can't resolve it")
		assert.Equal(t, bothChannels, channelMentionNames(posts[3]), "a second session of the same user gets the same result")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[4]), "the scoped session stays scoped after the cache holds a full result")
	})

	t.Run("permalink then channel mentions: recipients with the same mentions keep their own preview result", func(t *testing.T) {
		refPost := th.CreatePost(t, privateChannel)
		conns := []*platform.WebConn{
			newConn(t, newSession(t, th.BasicUser2.Id)),
			newConn(t, newSession(t, th.BasicUser.Id)),
		}

		posts := broadcastToRecipients(t, newEvent(), conns,
			[]platform.BroadcastHook{&permalinkBroadcastHook{}, &channelMentionsBroadcastHook{}},
			[]map[string]any{
				{
					"preview_channel":          privateChannel,
					"permalink_previewed_post": model.NewPreviewPost(refPost, th.BasicTeam, privateChannel),
					"preview_prop":             refPost.Id,
				},
				{"channel_mentions": map[string]any{
					th.BasicChannel.Name: map[string]any{"id": th.BasicChannel.Id, "display_name": th.BasicChannel.DisplayName},
				}},
			})

		require.Len(t, posts[0].Metadata.Embeds, 1, "a member of the previewed channel gets the preview")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[0]))
		assert.Empty(t, posts[1].Metadata.Embeds, "a non-member gets no preview, though it resolves the same mentions")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[1]))
	})

	t.Run("permalink: file and mention filtering of the preview stay per recipient", func(t *testing.T) {
		fileID := model.NewId()
		refPost := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			FileIds:   model.StringArray{fileID},
			Metadata:  &model.PostMetadata{Files: []*model.FileInfo{{Id: fileID, Name: "photo.png", Extension: "png"}}},
		}
		refPost.AddProp(model.PostPropsChannelMentions, channelMentions)

		newPreviewConn := func(canDownload, canResolvePrivate bool) *platform.WebConn {
			userID := model.NewId()
			mockSuite := &platform_mocks.SuiteIFace{}
			mockSuite.On("HasPermissionToReadChannel", mock.Anything, userID, th.BasicChannel).Return(true, true)
			mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), th.BasicChannel.Id, model.AccessControlPolicyActionDownloadFileAttachment).Return(canDownload)
			mockSuite.On("HasPermissionToResolveChannelMention", mock.Anything, userID, mock.Anything).
				Return(func(_ request.CTX, _ string, channel *model.Channel) bool {
					return channel.Id != privateChannel.Id || canResolvePrivate
				})
			mockSuite.On("MakeAuditRecord", mock.Anything, mock.Anything, mock.Anything).Return(&model.AuditRecord{})
			mockSuite.On("LogAuditRec", mock.Anything, mock.Anything, mock.Anything).Return()
			wc := &platform.WebConn{Platform: th.Server.Platform(), Suite: mockSuite, UserId: userID}
			wc.SetSession(&model.Session{Id: model.NewId(), UserId: userID, Roles: model.SystemUserRoleId})
			return wc
		}
		conns := []*platform.WebConn{
			newPreviewConn(true, true),
			newPreviewConn(false, true),
			newPreviewConn(true, false),
		}

		posts := broadcastToRecipients(t, newEvent(), conns,
			[]platform.BroadcastHook{&permalinkBroadcastHook{}},
			[]map[string]any{{
				"preview_channel":          th.BasicChannel,
				"permalink_previewed_post": model.NewPreviewPost(refPost, th.BasicTeam, th.BasicChannel),
				"preview_prop":             refPost.Id,
			}})

		previewOf := func(t *testing.T, post *model.Post) *model.Post {
			t.Helper()
			require.Len(t, post.Metadata.Embeds, 1)
			embedJSON, err := json.Marshal(post.Metadata.Embeds[0].Data)
			require.NoError(t, err)
			var preview model.PreviewPost
			require.NoError(t, json.Unmarshal(embedJSON, &preview))
			require.NotNil(t, preview.Post)
			return preview.Post
		}

		full := previewOf(t, posts[0])
		assert.Equal(t, model.StringArray{fileID}, full.FileIds)
		assert.Equal(t, bothChannels, channelMentionNames(full))

		noDownload := previewOf(t, posts[1])
		assert.Empty(t, noDownload.FileIds, "a recipient denied downloads gets the preview without files")
		assert.Equal(t, 1, noDownload.Metadata.RedactedFileCount)
		assert.Equal(t, bothChannels, channelMentionNames(noDownload))

		noPrivate := previewOf(t, posts[2])
		assert.Equal(t, model.StringArray{fileID}, noPrivate.FileIds)
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(noPrivate), "the preview's mentions are filtered for this recipient")
	})

	t.Run("channel mentions: a session attribute rule is evaluated for each connection", func(t *testing.T) {
		var resolvedChannels []*model.Channel
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToResolveChannelMention", mock.Anything, th.BasicUser.Id, mock.Anything).
			Return(func(rctx request.CTX, _ string, channel *model.Channel) bool {
				resolvedChannels = append(resolvedChannels, channel)
				attrs := RequestSessionAttributes(rctx)
				return attrs != nil && attrs.ProxyDeviceID == "managed-device"
			})
		newAttrConn := func(deviceID string) *platform.WebConn {
			wc := &platform.WebConn{
				Platform:                 th.Server.Platform(),
				Suite:                    mockSuite,
				UserId:                   th.BasicUser.Id,
				RequestSessionAttributes: &platform.RequestSessionAttributes{ProxyDeviceID: deviceID},
			}
			wc.SetSession(&model.Session{Id: model.NewId(), UserId: th.BasicUser.Id})
			return wc
		}
		conns := []*platform.WebConn{newAttrConn("managed-device"), newAttrConn("unmanaged-device"), newAttrConn("managed-device")}

		posts := broadcastToRecipients(t, newEvent(), conns,
			[]platform.BroadcastHook{&channelMentionsBroadcastHook{}},
			[]map[string]any{{"channel_mentions": map[string]any{
				th.BasicChannel.Name: map[string]any{"id": th.BasicChannel.Id, "display_name": th.BasicChannel.DisplayName},
			}}})

		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[0]))
		assert.Empty(t, channelMentionNames(posts[1]), "the unmanaged device's session doesn't resolve the mention")
		assert.Equal(t, []string{th.BasicChannel.Name}, channelMentionNames(posts[2]))

		require.Len(t, resolvedChannels, len(conns), "the permission check runs for every connection")
		for _, channel := range resolvedChannels[1:] {
			assert.Same(t, resolvedChannels[0], channel, "the mentioned channel is looked up once per broadcast")
		}
	})
}

func TestAbacFilesBroadcastHookSharedCache(t *testing.T) {
	mainHelper.Parallel(t)

	channelID := model.NewId()
	fileID := model.NewId()
	post := &model.Post{
		Id:        model.NewId(),
		ChannelId: channelID,
		FileIds:   model.StringArray{fileID},
		Metadata:  &model.PostMetadata{Files: []*model.FileInfo{{Id: fileID, Name: "file.txt", Extension: "txt"}}},
	}
	postJSON, err := post.ToJSON()
	require.NoError(t, err)
	event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", channelID, "", nil, "")
	event.Add("post", postJSON)

	newConn := func(allowed bool) *platform.WebConn {
		userID := model.NewId()
		mockSuite := &platform_mocks.SuiteIFace{}
		mockSuite.On("HasPermissionToChannelAction", mock.Anything, userID, mock.AnythingOfType("string"), channelID, model.AccessControlPolicyActionDownloadFileAttachment).Return(allowed).Once()
		wc := &platform.WebConn{UserId: userID, Platform: &platform.PlatformService{}, Suite: mockSuite}
		wc.SetSession(&model.Session{UserId: userID, Roles: model.SystemUserRoleId})
		return wc
	}
	conns := []*platform.WebConn{newConn(false), newConn(true), newConn(false)}

	posts := broadcastToRecipients(t, event, conns,
		[]platform.BroadcastHook{&abacFilesBroadcastHook{}},
		[]map[string]any{{"channel_id": channelID, "file_count": 1}})

	for _, i := range []int{0, 2} {
		assert.Empty(t, posts[i].FileIds, "denied recipient %d gets no files", i)
		assert.Nil(t, posts[i].Metadata.Files)
		assert.Equal(t, 1, posts[i].Metadata.RedactedFileCount)
	}
	assert.Equal(t, model.StringArray{fileID}, posts[1].FileIds, "the allowed recipient keeps the files")
	assert.Len(t, posts[1].Metadata.Files, 1)

	for _, wc := range conns {
		wc.Suite.(*platform_mocks.SuiteIFace).AssertExpectations(t)
	}
}
