// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/httpservice"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

func TestHandleIncomingWebhookRootId(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)
	defer func() {
		require.Nil(t, th.App.DeleteIncomingWebhook(hook.Id))
	}()

	root := th.CreatePost(t, th.BasicChannel)
	reply := th.CreatePostReply(t, root)
	otherChannel := th.CreateChannel(t, th.BasicTeam)
	otherPost := th.CreatePost(t, otherChannel)

	t.Run("creates reply in thread when root_id is the thread root", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "webhook thread reply",
			RootId: root.Id,
		})
		require.Nil(t, err)
		list, err2 := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 5)
		require.Nil(t, err2)
		var found *model.Post
		for _, p := range list.Posts {
			if p.Message == "webhook thread reply" {
				found = p
				break
			}
		}
		require.NotNil(t, found)
		assert.Equal(t, root.Id, found.RootId)
	})

	t.Run("rejects root_id pointing at a reply post", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "webhook via reply id",
			RootId: reply.Id,
		})
		require.NotNil(t, err)
		assert.Equal(t, "api.post.create_post.root_id.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})

	t.Run("rejects non-existent root_id", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "missing root",
			RootId: model.NewId(),
		})
		require.NotNil(t, err)
		assert.Equal(t, "api.post.create_post.root_id.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})

	t.Run("rejects root_id in a different channel", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "wrong channel",
			RootId: otherPost.Id,
		})
		require.NotNil(t, err)
		assert.Equal(t, "api.post.create_post.channel_root_id.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})

	t.Run("rejects invalid root_id", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "bad id",
			RootId: "not-a-valid-id",
		})
		require.NotNil(t, err)
		assert.Equal(t, "api.context.invalid_param.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})
}

func TestHandleIncomingWebhookInteractiveContentWithoutText(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	defer th.ConfigStore.SetReadOnlyFF(true)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)
	defer func() {
		require.Nil(t, th.App.DeleteIncomingWebhook(hook.Id))
	}()

	blockText := "webhook mm_blocks only " + model.NewId()

	t.Run("allows mm_blocks without text when feature flag enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = true })

		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Props: model.StringInterface{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "text", "text": blockText},
				},
			},
		})
		require.Nil(t, err)

		list, err2 := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 5)
		require.Nil(t, err2)
		var found *model.Post
		for _, p := range list.Posts {
			if p.Message == "" {
				if blocks, ok := p.GetProps()[model.PostPropsMmBlocks].([]any); ok && len(blocks) > 0 {
					if block, ok := blocks[0].(map[string]any); ok && block["text"] == blockText {
						found = p
						break
					}
				}
			}
		}
		require.NotNil(t, found)
	})

	t.Run("rejects mm_blocks without text when feature flag disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = true })

		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Props: model.StringInterface{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "text", "text": "ignored when flag off"},
				},
			},
		})
		require.NotNil(t, err)
		assert.Equal(t, "web.incoming_webhook.text.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})

	t.Run("rejects empty payload", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{})
		require.NotNil(t, err)
		assert.Equal(t, "web.incoming_webhook.text.app_error", err.Id)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})
}

func TestHandleIncomingWebhookDirectMessage(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id, ChannelLocked: false})
	require.Nil(t, appErr)
	defer func() {
		require.Nil(t, th.App.DeleteIncomingWebhook(hook.Id))
	}()

	t.Run("rejects DM to a user the owner shares no team with", func(t *testing.T) {
		stranger := th.CreateUser(t)
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        "out of team dm",
			ChannelName: "@" + stranger.Username,
		})
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("allows DM to a user the owner shares a team with", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        "team dm",
			ChannelName: "@" + th.BasicUser2.Username,
		})
		require.Nil(t, err)
	})
}

func TestHandleIncomingWebhookDirectMessageTeamScope(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	// teamA holds the webhook and its channel. hookOwner is also a member of teamB, which is
	// where outsideUser lives, so the two users share a team without sharing the webhook's team.
	teamA := th.BasicTeam
	teamB := th.CreateTeam(t)
	channelA := th.BasicChannel
	hookOwner := th.BasicUser
	teamAUser := th.BasicUser2
	th.LinkUserToTeam(t, hookOwner, teamB)

	outsideUser := th.CreateUser(t)
	th.LinkUserToTeam(t, outsideUser, teamB)

	hook, appErr := th.App.CreateIncomingWebhookForChannel(hookOwner.Id, channelA, &model.IncomingWebhook{ChannelId: channelA.Id, ChannelLocked: false})
	require.Nil(t, appErr)
	require.Equal(t, teamA.Id, hook.TeamId)
	defer func() {
		require.Nil(t, th.App.DeleteIncomingWebhook(hook.Id))
	}()

	setRestrictDirectMessage := func(value string) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.RestrictDirectMessage = value })
	}

	// directMessages returns the messages in the direct channel between the two users, and an
	// empty slice when that channel was never created.
	directMessages := func(t *testing.T, userID1, userID2 string) []string {
		t.Helper()

		channel, err := th.App.GetChannelByName(th.Context, model.GetDMNameFromIds(userID1, userID2), "", true)
		if err != nil {
			require.Equal(t, http.StatusNotFound, err.StatusCode)
			return nil
		}

		list, err := th.App.GetPosts(th.Context, channel.Id, 0, 60)
		require.Nil(t, err)

		messages := make([]string, 0, len(list.Posts))
		for _, post := range list.ToSlice() {
			messages = append(messages, post.Message)
		}
		return messages
	}

	// requireNoDirectChannel asserts that no direct channel exists for the two users, which is
	// what a request refused by username must leave behind: resolving the target by username is
	// what would otherwise create the channel on the way to the post.
	requireNoDirectChannel := func(t *testing.T, userID1, userID2 string) {
		t.Helper()

		channel, err := th.App.GetChannelByName(th.Context, model.GetDMNameFromIds(userID1, userID2), "", true)
		assert.Nil(t, channel)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusNotFound, err.StatusCode)
	}

	t.Run("refuses a DM to a user outside the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "restricted dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + outsideUser.Username,
		})
		requireNoDirectChannel(t, hookOwner.Id, outsideUser.Id)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("allows a DM to a member of the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "same team dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + teamAUser.Username,
		})
		require.Nil(t, err)
		assert.Contains(t, directMessages(t, hookOwner.Id, teamAUser.Id), message)
	})

	t.Run("allows a DM to a user outside the webhook team when direct messages are unrestricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)

		message := "unrestricted dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + outsideUser.Username,
		})
		require.Nil(t, err)
		assert.Contains(t, directMessages(t, hookOwner.Id, outsideUser.Id), message)
	})

	t.Run("allows posting to a channel of the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "channel post " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "#" + channelA.Name,
		})
		require.Nil(t, err)

		list, err := th.App.GetPosts(th.Context, channelA.Id, 0, 60)
		require.Nil(t, err)
		messages := make([]string, 0, len(list.Posts))
		for _, post := range list.ToSlice() {
			messages = append(messages, post.Message)
		}
		assert.Contains(t, messages, message)
	})

	t.Run("allows a DM to the webhook owner when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "own dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + hookOwner.Username,
		})
		require.Nil(t, err)
		assert.Contains(t, directMessages(t, hookOwner.Id, hookOwner.Id), message)
	})

	t.Run("refuses a DM to a user removed from the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		// departedUser keeps teamB, so the only thing that changes with the removal from teamA
		// is the membership row the webhook's team scope looks at, which is left behind soft
		// deleted rather than dropped.
		departedUser := th.CreateUser(t)
		th.LinkUserToTeam(t, departedUser, teamA)
		th.LinkUserToTeam(t, departedUser, teamB)
		th.RemoveUserFromTeam(t, departedUser, teamA)

		message := "departed dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + departedUser.Username,
		})
		requireNoDirectChannel(t, hookOwner.Id, departedUser.Id)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("refuses a DM to a user outside the webhook team when the target username case differs", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		// A user of teamB only, so the refusal can be read from the absence of the channel the
		// username would resolve to.
		upperCaseTarget := th.CreateUser(t)
		th.LinkUserToTeam(t, upperCaseTarget, teamB)

		message := "upper case dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + strings.ToUpper(upperCaseTarget.Username),
		})
		requireNoDirectChannel(t, hookOwner.Id, upperCaseTarget.Id)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("refuses a DM to a user outside an archived webhook team when direct messages are team restricted", func(t *testing.T) {
		// teamC is archived after the webhook is created, while its member also belongs to
		// teamB, so the webhook owner still shares a live team with them.
		teamC := th.CreateTeam(t)
		channelC := th.CreateChannel(t, teamC)
		th.LinkUserToTeam(t, hookOwner, teamC)
		teamCUser := th.CreateUser(t)
		th.LinkUserToTeam(t, teamCUser, teamC)
		th.LinkUserToTeam(t, teamCUser, teamB)

		hookC, appErr := th.App.CreateIncomingWebhookForChannel(hookOwner.Id, channelC, &model.IncomingWebhook{ChannelId: channelC.Id, ChannelLocked: false})
		require.Nil(t, appErr)
		defer func() {
			require.Nil(t, th.App.DeleteIncomingWebhook(hookC.Id))
		}()
		require.Nil(t, th.App.SoftDeleteTeam(teamC.Id))

		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "archived team dm " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hookC.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: "@" + teamCUser.Username,
		})
		requireNoDirectChannel(t, hookOwner.Id, teamCUser.Id)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("refuses a direct channel outside the webhook team targeted by its channel name", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)
		directChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, hookOwner.Id, outsideUser.Id)
		require.Nil(t, appErr)

		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "named direct channel " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: directChannel.Name,
		})
		assert.NotContains(t, directMessages(t, hookOwner.Id, outsideUser.Id), message)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	// channelMessages returns the messages of any channel, including the direct and group
	// channels that GetPosts is reached for by channel id rather than by member ids.
	channelMessages := func(t *testing.T, channelID string) []string {
		t.Helper()

		list, err := th.App.GetPosts(th.Context, channelID, 0, 60)
		require.Nil(t, err)

		messages := make([]string, 0, len(list.Posts))
		for _, post := range list.ToSlice() {
			messages = append(messages, post.Message)
		}
		return messages
	}

	t.Run("allows a direct channel of the webhook team targeted by its channel name when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)
		directChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, hookOwner.Id, teamAUser.Id)
		require.Nil(t, appErr)

		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "same team named direct channel " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: directChannel.Name,
		})
		require.Nil(t, err)
		assert.Contains(t, channelMessages(t, directChannel.Id), message)
	})

	t.Run("refuses a group channel with a member outside the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)
		groupChannel := th.CreateGroupChannel(t, teamAUser, outsideUser)
		require.Equal(t, model.GetGroupNameFromUserIds([]string{hookOwner.Id, teamAUser.Id, outsideUser.Id}), groupChannel.Name)

		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "outside group channel " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: groupChannel.Name,
		})
		assert.NotContains(t, channelMessages(t, groupChannel.Id), message)
		require.NotNil(t, err)
		assert.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("allows a group channel of the webhook team when direct messages are team restricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)
		teamAUser2 := th.CreateUser(t)
		th.LinkUserToTeam(t, teamAUser2, teamA)
		groupChannel := th.CreateGroupChannel(t, teamAUser, teamAUser2)

		setRestrictDirectMessage(model.DirectMessageTeam)
		defer setRestrictDirectMessage(model.DirectMessageAny)

		message := "same team group channel " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: groupChannel.Name,
		})
		require.Nil(t, err)
		assert.Contains(t, channelMessages(t, groupChannel.Id), message)
	})

	t.Run("allows a group channel with a member outside the webhook team when direct messages are unrestricted", func(t *testing.T) {
		setRestrictDirectMessage(model.DirectMessageAny)

		groupChannel := th.CreateGroupChannel(t, teamAUser, outsideUser)

		message := "unrestricted group channel " + model.NewId()
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:        message,
			ChannelName: groupChannel.Name,
		})
		require.Nil(t, err)
		assert.Contains(t, channelMessages(t, groupChannel.Id), message)
	})
}

func TestCreateIncomingWebhookForChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	type TestCase struct {
		EnableIncomingHooks        bool
		EnablePostUsernameOverride bool
		EnablePostIconOverride     bool
		IncomingWebhook            model.IncomingWebhook

		ExpectedError           bool
		ExpectedIncomingWebhook *model.IncomingWebhook
	}

	for name, tc := range map[string]TestCase{
		"webhooks not enabled": {
			EnableIncomingHooks:        false,
			EnablePostUsernameOverride: false,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},

			ExpectedError:           true,
			ExpectedIncomingWebhook: nil,
		},
		"valid: username and post icon url ignored, since override not enabled": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: false,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    ":invalid and ignored:",
				IconURL:     "ignored",
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},
		},
		"invalid username, override enabled": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    ":invalid:",
			},

			ExpectedError:           true,
			ExpectedIncomingWebhook: nil,
		},
		"valid, no username or post icon url provided": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     true,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},
		},
		"valid, with username and post icon": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     true,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    "valid",
				IconURL:     "http://example.com/icon",
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    "valid",
				IconURL:     "http://example.com/icon",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = tc.EnableIncomingHooks })
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnablePostUsernameOverride = tc.EnablePostUsernameOverride
			})
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePostIconOverride = tc.EnablePostIconOverride })

			createdHook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &tc.IncomingWebhook)
			if tc.ExpectedError {
				require.NotNil(t, appErr, "should have failed")
			} else {
				require.Nil(t, appErr, "should not have failed")
			}
			if createdHook != nil {
				defer func() {
					appErr := th.App.DeleteIncomingWebhook(createdHook.Id)
					require.Nil(t, appErr, "Error cleaning up webhook")
				}()
			}
			if tc.ExpectedIncomingWebhook == nil {
				assert.Nil(t, createdHook, "expected nil webhook")
			} else if assert.NotNil(t, createdHook, "expected non-nil webhook") {
				assert.Equal(t, tc.ExpectedIncomingWebhook.DisplayName, createdHook.DisplayName)
				assert.Equal(t, tc.ExpectedIncomingWebhook.Description, createdHook.Description)
				assert.Equal(t, tc.ExpectedIncomingWebhook.ChannelId, createdHook.ChannelId)
				assert.Equal(t, tc.ExpectedIncomingWebhook.Username, createdHook.Username)
				assert.Equal(t, tc.ExpectedIncomingWebhook.IconURL, createdHook.IconURL)
			}
		})
	}

	t.Run("rejects a direct channel because incoming webhooks require a team id", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

		directChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)
		require.Empty(t, directChannel.TeamId)

		createdHook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, directChannel, &model.IncomingWebhook{ChannelId: directChannel.Id})
		assert.Nil(t, createdHook)
		require.NotNil(t, appErr)
		assert.Equal(t, "model.incoming_hook.team_id.app_error", appErr.Id)
	})
}

func TestUpdateIncomingWebhook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	type TestCase struct {
		EnableIncomingHooks        bool
		EnablePostUsernameOverride bool
		EnablePostIconOverride     bool
		IncomingWebhook            model.IncomingWebhook

		ExpectedError           bool
		ExpectedIncomingWebhook *model.IncomingWebhook
	}

	for name, tc := range map[string]TestCase{
		"webhooks not enabled": {
			EnableIncomingHooks:        false,
			EnablePostUsernameOverride: false,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},

			ExpectedError:           true,
			ExpectedIncomingWebhook: nil,
		},
		"valid: username and post icon url ignored, since override not enabled": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: false,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    ":invalid and ignored:",
				IconURL:     "ignored",
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},
		},
		"invalid username, override enabled": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     false,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    ":invalid:",
			},

			ExpectedError:           true,
			ExpectedIncomingWebhook: nil,
		},
		"valid, no username or post icon url provided": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     true,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
			},
		},
		"valid, with username and post icon": {
			EnableIncomingHooks:        true,
			EnablePostUsernameOverride: true,
			EnablePostIconOverride:     true,
			IncomingWebhook: model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    "valid",
				IconURL:     "http://example.com/icon",
			},

			ExpectedError: false,
			ExpectedIncomingWebhook: &model.IncomingWebhook{
				DisplayName: "title",
				Description: "description",
				ChannelId:   th.BasicChannel.Id,
				Username:    "valid",
				IconURL:     "http://example.com/icon",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

			hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{
				ChannelId: th.BasicChannel.Id,
			})
			require.Nil(t, appErr)
			defer func() {
				th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })
				appErr = th.App.DeleteIncomingWebhook(hook.Id)
				require.Nil(t, appErr, "Error cleaning up webhook")
			}()

			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = tc.EnableIncomingHooks })
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnablePostUsernameOverride = tc.EnablePostUsernameOverride
			})
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePostIconOverride = tc.EnablePostIconOverride })

			updatedHook, appErr := th.App.UpdateIncomingWebhook(hook, &tc.IncomingWebhook)
			if tc.ExpectedError {
				require.NotNil(t, appErr, "should have failed")
			} else {
				require.Nil(t, appErr, "should not have failed")
			}
			if tc.ExpectedIncomingWebhook == nil {
				assert.Nil(t, updatedHook, "expected nil webhook")
			} else if assert.NotNil(t, updatedHook, "expected non-nil webhook") {
				assert.Equal(t, tc.ExpectedIncomingWebhook.DisplayName, updatedHook.DisplayName)
				assert.Equal(t, tc.ExpectedIncomingWebhook.Description, updatedHook.Description)
				assert.Equal(t, tc.ExpectedIncomingWebhook.ChannelId, updatedHook.ChannelId)
				assert.Equal(t, tc.ExpectedIncomingWebhook.Username, updatedHook.Username)
				assert.Equal(t, tc.ExpectedIncomingWebhook.IconURL, updatedHook.IconURL)
			}
		})
	}
}

func TestCreateWebhookPost(t *testing.T) {
	mainHelper.Parallel(t)
	testCluster := &testlib.FakeClusterInterface{}
	th := SetupWithClusterMock(t, testCluster).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id, DisplayName: "TestHook"})
	require.Nil(t, appErr)
	defer func() {
		appErr = th.App.DeleteIncomingWebhook(hook.Id)
		require.Nil(t, appErr, "Error cleaning up webhook")
	}()

	post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "foo", "user", "http://iconurl", "",
		model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "text",
				},
			},
			model.PostPropsWebhookDisplayName: hook.DisplayName,
		},
		model.PostTypeMessageAttachment,
		"", nil, false, false)
	require.Nil(t, appErr)

	assert.Contains(t, post.GetProps(), model.PostPropsFromWebhook, "missing from_webhook prop")
	assert.Contains(t, post.GetProps(), model.PostPropsAttachments, "missing attachments prop")
	assert.Contains(t, post.GetProps(), model.PostPropsWebhookDisplayName, "missing webhook_display_name prop")
	assert.Equal(t, "TestHook", post.GetProp(model.PostPropsWebhookDisplayName), "webhook_display_name should be re-injected from CreatePostFlags")

	_, appErr = th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "foo", "user", "http://iconurl", "", nil, model.PostTypeSystemGeneric, "", nil, false, false)
	require.NotNil(t, appErr, "Should have failed - bad post type")

	expectedText := "`<>|<>|`"
	post, appErr = th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, expectedText, "user", "http://iconurl", "", model.StringInterface{
		model.PostPropsAttachments: []*model.MessageAttachment{
			{
				Text: "text",
			},
		},
		model.PostPropsWebhookDisplayName: hook.DisplayName,
	}, model.PostTypeMessageAttachment, "", nil, false, false)
	require.Nil(t, appErr)
	assert.Equal(t, expectedText, post.Message)

	expectedText = "< | \n|\n>"
	post, appErr = th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, expectedText, "user", "http://iconurl", "", model.StringInterface{
		model.PostPropsAttachments: []*model.MessageAttachment{
			{
				Text: "text",
			},
		},
		model.PostPropsWebhookDisplayName: hook.DisplayName,
	}, model.PostTypeMessageAttachment, "", nil, false, false)
	require.Nil(t, appErr)
	assert.Equal(t, expectedText, post.Message)

	expectedText = `commit bc95839e4a430ace453e8b209a3723c000c1729a
Author: foo <foo@example.org>
Date:   Thu Mar 1 19:46:54 2018 +0300

    commit message 2

  test | 1 +
 1 file changed, 1 insertion(+)

commit 5df78b7139b543997838071cd912e375d8bd69b2
Author: foo <foo@example.org>
Date:   Thu Mar 1 19:46:48 2018 +0300

    commit message 1

 test | 3 +++
 1 file changed, 3 insertions(+)`
	post, appErr = th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, expectedText, "user", "http://iconurl", "", model.StringInterface{
		model.PostPropsAttachments: []*model.MessageAttachment{
			{
				Text: "text",
			},
		},
		model.PostPropsWebhookDisplayName: hook.DisplayName,
	}, model.PostTypeMessageAttachment, "", nil, false, false)
	require.Nil(t, appErr)
	assert.Equal(t, expectedText, post.Message)

	t.Run("should add silent notification prop when requested", func(t *testing.T) {
		post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "silent ping", "user", "http://iconurl", "",
			model.StringInterface{model.PostPropsWebhookDisplayName: hook.DisplayName},
			model.PostTypeDefault,
			"", nil, true, false)
		require.Nil(t, appErr)
		require.True(t, post.HasSilentNotification())
	})

	t.Run("should add silent notification prop from incoming webhook Silent field", func(t *testing.T) {
		err := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{
			Text:   "silent via json field",
			Silent: true,
		})
		require.Nil(t, err)

		list, appErr := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 10)
		require.Nil(t, appErr)
		var found *model.Post
		for _, p := range list.Posts {
			if p.Message == "silent via json field" {
				found = p
				break
			}
		}
		require.NotNil(t, found)
		require.True(t, found.HasSilentNotification())
	})

	t.Run("should set webhook creator status to online", func(t *testing.T) {
		testCluster.ClearMessages()
		_, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "text", "", "", "", model.StringInterface{}, model.PostTypeDefault, "", nil, false, false)
		require.Nil(t, appErr)

		msgs := testCluster.SelectMessages(func(msg *model.ClusterMessage) bool {
			event, err := model.WebSocketEventFromJSON(bytes.NewReader(msg.Data))
			return err == nil && event.EventType() == model.WebsocketEventPosted
		})
		require.Len(t, msgs, 1)
		// We know there will be no error from the filter condition.
		event, _ := model.WebSocketEventFromJSON(bytes.NewReader(msgs[0].Data))
		assert.Equal(t, false, event.GetData()["set_online"])
	})
}

func TestCreateWebhookPostWithOverriddenIcon(t *testing.T) {
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		*cfg.ServiceSettings.EnablePostIconOverride = true
	})

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)

	t.Run("should set props based on icon_url", func(t *testing.T) {
		post, appErr := th.App.CreateWebhookPost(
			th.Context,
			hook.UserId,
			th.BasicChannel,
			"test post",
			"",
			"https://example.com/icon.png",
			"",
			nil,
			"",
			"",
			nil,
			false,
			false,
		)

		require.Nil(t, appErr)
		assert.Equal(t, "https://example.com/icon.png", post.GetProp(model.PostPropsOverrideIconURL))

		clientPost := th.App.PreparePostForClient(th.Context, post, &model.PreparePostForClientOpts{IsNewPost: true})

		assert.Equal(t, "https://example.com/icon.png", clientPost.GetProp(model.PostPropsOverrideIconURL))
	})

	t.Run("should set props based on icon_emoji", func(t *testing.T) {
		post, appErr := th.App.CreateWebhookPost(
			th.Context,
			hook.UserId,
			th.BasicChannel,
			"test post",
			"",
			"",
			"smile",
			nil,
			"",
			"",
			nil,
			false,
			false,
		)

		require.Nil(t, appErr)
		assert.Equal(t, "smile", post.GetProp(model.PostPropsOverrideIconEmoji))

		clientPost := th.App.PreparePostForClient(th.Context, post, &model.PreparePostForClientOpts{IsNewPost: true})

		assert.Equal(t, "/static/emoji/1f604.png", clientPost.GetProp(model.PostPropsOverrideIconURL))
	})

	t.Run("should set props based on icon_emoji (using a custom emoji)", func(t *testing.T) {
		emoji := th.CreateEmoji(t)

		post, appErr := th.App.CreateWebhookPost(
			th.Context,
			hook.UserId,
			th.BasicChannel,
			"test post",
			"",
			"",
			emoji.Name,
			nil,
			"",
			"",
			nil,
			false,
			false,
		)

		require.Nil(t, appErr)
		assert.Equal(t, emoji.Name, post.GetProp(model.PostPropsOverrideIconEmoji))

		clientPost := th.App.PreparePostForClient(th.Context, post, &model.PreparePostForClientOpts{IsNewPost: true})

		assert.Equal(t, fmt.Sprintf("/api/v4/emoji/%s/image", emoji.Id), clientPost.GetProp(model.PostPropsOverrideIconURL))
	})

	t.Run("should set props based on icon_emoji (with colons around emoji name)", func(t *testing.T) {
		post, appErr := th.App.CreateWebhookPost(
			th.Context,
			hook.UserId,
			th.BasicChannel,
			"test post",
			"",
			"",
			":smile:",
			nil,
			"",
			"",
			nil,
			false,
			false,
		)

		require.Nil(t, appErr)
		assert.Equal(t, ":smile:", post.GetProp(model.PostPropsOverrideIconEmoji))

		clientPost := th.App.PreparePostForClient(th.Context, post, &model.PreparePostForClientOpts{IsNewPost: true})

		assert.Equal(t, "/static/emoji/1f604.png", clientPost.GetProp(model.PostPropsOverrideIconURL))
	})
}

func TestCreateWebhookPostWithPriority(t *testing.T) {
	mainHelper.Parallel(t)
	testCluster := &testlib.FakeClusterInterface{}
	th := SetupWithClusterMock(t, testCluster).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)
	defer func() {
		appErr := th.App.DeleteIncomingWebhook(hook.Id)
		require.Nil(t, appErr, "Error cleaning up webhook")
	}()

	testConditions := []model.PostPriority{
		{
			Priority:                new("high"),
			RequestedAck:            new(true),
			PersistentNotifications: new(false),
		},
		{
			Priority:                new(""),
			RequestedAck:            new(true),
			PersistentNotifications: new(false),
		},
		{
			Priority:                new("urgent"),
			RequestedAck:            new(false),
			PersistentNotifications: new(true),
		},
	}

	for _, conditions := range testConditions {
		post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "foo @"+th.BasicUser.Username, "user", "http://iconurl", "",
			model.StringInterface{model.PostPropsWebhookDisplayName: hook.DisplayName},
			model.PostTypeMessageAttachment,
			"",
			&conditions,
			false,
			false,
		)

		require.Nil(t, appErr)

		assert.Equal(t, post.Message, "foo @"+th.BasicUser.Username)
		assert.Contains(t, post.GetProps(), model.PostPropsFromWebhook, "missing from_webhook prop")
		assert.Equal(t, *conditions.Priority, *post.GetPriority().Priority)
		assert.Equal(t, *conditions.RequestedAck, *post.GetPriority().RequestedAck)
		assert.Equal(t, *conditions.PersistentNotifications, *post.GetPriority().PersistentNotifications)
	}
}

func TestCreateWebhookPostLinks(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)
	defer func() {
		appErr := th.App.DeleteIncomingWebhook(hook.Id)
		require.Nil(t, appErr, "Error cleaning up webhook")
	}()

	for name, tc := range map[string]struct {
		input          string
		expectedOutput string
	}{
		"if statement": {
			input:          "`if(status_int < QUERY_UNKNOWN || status_int >= QUERY_STATUS_MAX)`",
			expectedOutput: "`if(status_int < QUERY_UNKNOWN || status_int >= QUERY_STATUS_MAX)`",
		},
		"angle bracket link": {
			input:          "<https://mattermost.com|Mattermost>",
			expectedOutput: "[Mattermost](https://mattermost.com)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, tc.input, "", "", "", model.StringInterface{}, "", "", nil, false, false)
			require.Nil(t, appErr)
			require.Equal(t, tc.expectedOutput, post.Message)
		})
	}
}

func TestValidateWebhookPostInteractiveActions(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("orphan mm_blocks_actions", func(t *testing.T) {
		post := &model.Post{
			Message: "foo",
			Props: map[string]any{
				model.PostPropsMmBlocksActions: map[string]any{
					"act": map[string]any{"type": "external", "url": "http://example.com"},
				},
			},
		}
		err := validateWebhookPostInteractiveActions(post)
		require.Error(t, err)
	})

	t.Run("button without mm_blocks_actions", func(t *testing.T) {
		post := &model.Post{
			Message: "foo",
			Props: map[string]any{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "button", "text": "Go", "action_id": "act"},
				},
			},
		}
		err := validateWebhookPostInteractiveActions(post)
		require.Error(t, err)
	})

	t.Run("disabled button without mm_blocks_actions", func(t *testing.T) {
		post := &model.Post{
			Message: "foo",
			Props: map[string]any{
				model.PostPropsMmBlocks: []any{
					map[string]any{
						"type":      "button",
						"text":      "Disabled",
						"action_id": "act",
						"disabled":  true,
					},
				},
			},
		}
		err := validateWebhookPostInteractiveActions(post)
		require.NoError(t, err)
	})
}

func TestSplitWebhookPost(t *testing.T) {
	mainHelper.Parallel(t)
	type TestCase struct {
		Post     *model.Post
		Expected []*model.Post

		// ExpectSplitError: props/message cannot be split to fit.
		ExpectSplitError bool
	}

	maxPostSize := 10000

	for name, tc := range map[string]TestCase{
		"LongPost": {
			Post: &model.Post{
				Message: strings.Repeat("本", maxPostSize*3/2),
			},
			Expected: []*model.Post{
				{
					Message: strings.Repeat("本", maxPostSize),
				},
				{
					Message: strings.Repeat("本", maxPostSize/2),
				},
			},
		},
		"LongPostAndMultipleAttachments": {
			Post: &model.Post{
				Message: strings.Repeat("本", maxPostSize*3/2),
				Props: map[string]any{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: strings.Repeat("本", 1000),
						},
						{
							Text: strings.Repeat("本", 2000),
						},
						{
							Text: strings.Repeat("本", model.PostPropsMaxUserRunes-1000),
						},
					},
				},
			},
			Expected: []*model.Post{
				{
					Message: strings.Repeat("本", maxPostSize),
				},
				{
					Message: strings.Repeat("本", maxPostSize/2),
					Props: map[string]any{
						model.PostPropsAttachments: []*model.MessageAttachment{
							{
								Text: strings.Repeat("本", 1000),
							},
							{
								Text: strings.Repeat("本", 2000),
							},
						},
					},
				},
				{
					Props: map[string]any{
						model.PostPropsAttachments: []*model.MessageAttachment{
							{
								Text: strings.Repeat("本", model.PostPropsMaxUserRunes-1000),
							},
						},
					},
				},
			},
		},
		"UnsplittableProps": {
			Post: &model.Post{
				Message: "foo",
				Props: map[string]any{
					"foo": strings.Repeat("x", model.PostPropsMaxUserRunes*2),
				},
			},
			ExpectSplitError: true,
		},
		"NoSplitFastPath": {
			Post: &model.Post{
				Message: "hello",
				Props: map[string]any{
					model.PostPropsMmBlocks: []any{
						map[string]any{"type": "button", "text": "Go", "action_id": "act"},
					},
					model.PostPropsMmBlocksActions: map[string]any{
						"act": map[string]any{"type": "external", "url": "http://example.com"},
					},
				},
			},
			Expected: []*model.Post{
				{
					Message: "hello",
					Props: map[string]any{
						model.PostPropsMmBlocks: []any{
							map[string]any{"type": "button", "text": "Go", "action_id": "act"},
						},
						model.PostPropsMmBlocksActions: map[string]any{
							"act": map[string]any{"type": "external", "url": "http://example.com"},
						},
					},
				},
			},
		},
		"MessageMmactionWithActions": {
			// Message exceeds maxPostSize so splitWebhookPost uses the slow path; interactive
			// content lands on the final chunk where the mmaction link lives.
			Post: &model.Post{
				Message: strings.Repeat("x", maxPostSize) + "Click [go](mmaction://go1)",
				Props: map[string]any{
					model.PostPropsMmBlocksActions: map[string]any{
						"go1": map[string]any{"type": "external", "url": "http://example.com"},
					},
				},
			},
			Expected: []*model.Post{
				{
					Message: strings.Repeat("x", maxPostSize),
				},
				{
					Message: "Click [go](mmaction://go1)",
					Props: map[string]any{
						model.PostPropsMmBlocksActions: map[string]any{
							"go1": map[string]any{"type": "external", "url": "http://example.com"},
						},
					},
				},
			},
		},
		"BlockKitWithActions": {
			Post: &model.Post{
				Message: strings.Repeat("x", maxPostSize) + "hi",
				Props: map[string]any{
					model.PostPropsBlockKitBlocks: []any{
						map[string]any{
							"type": "actions",
							"elements": []any{
								map[string]any{
									"type":      "button",
									"text":      map[string]any{"type": "plain_text", "text": "Go"},
									"action_id": "bk1",
								},
							},
						},
					},
					model.PostPropsMmBlocksActions: map[string]any{
						"bk1": map[string]any{"type": "external", "url": "http://example.com"},
					},
				},
			},
			Expected: []*model.Post{
				{
					Message: strings.Repeat("x", maxPostSize),
				},
				{
					Message: "hi",
					Props: map[string]any{
						model.PostPropsBlockKitBlocks: []any{
							map[string]any{
								"type": "actions",
								"elements": []any{
									map[string]any{
										"type":      "button",
										"text":      map[string]any{"type": "plain_text", "text": "Go"},
										"action_id": "bk1",
									},
								},
							},
						},
						model.PostPropsMmBlocksActions: map[string]any{
							"bk1": map[string]any{"type": "external", "url": "http://example.com"},
						},
					},
				},
			},
		},
		"LongPostWithMmBlocks": {
			Post: &model.Post{
				Message: strings.Repeat("本", maxPostSize*3/2),
				Props: map[string]any{
					model.PostPropsMmBlocks: []any{
						map[string]any{"type": "text", "text": "block-a"},
						map[string]any{"type": "text", "text": "block-b"},
					},
				},
			},
			Expected: []*model.Post{
				{
					Message: strings.Repeat("本", maxPostSize),
				},
				{
					Message: strings.Repeat("本", maxPostSize/2),
					Props: map[string]any{
						model.PostPropsMmBlocks: []any{
							map[string]any{"type": "text", "text": "block-a"},
							map[string]any{"type": "text", "text": "block-b"},
						},
					},
				},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			splits, err := splitWebhookPost(tc.Post, maxPostSize, true)
			if tc.ExpectSplitError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, len(tc.Expected), len(splits))
			for i, split := range splits {
				if i < len(tc.Expected) {
					assert.Equal(t, tc.Expected[i].Message, split.Message)
					assert.Equal(t, tc.Expected[i].GetProp(model.PostPropsAttachments), split.GetProp(model.PostPropsAttachments))
					assert.Equal(t, tc.Expected[i].GetProp(model.PostPropsMmBlocks), split.GetProp(model.PostPropsMmBlocks))
					assert.Equal(t, tc.Expected[i].GetProp(model.PostPropsBlockKitBlocks), split.GetProp(model.PostPropsBlockKitBlocks))
					assert.Equal(t, tc.Expected[i].GetProp(model.PostPropsMmBlocksActions), split.GetProp(model.PostPropsMmBlocksActions))
				}
			}
		})
	}

	t.Run("mm blocks disabled does not distribute deferred mm_blocks", func(t *testing.T) {
		post := &model.Post{
			Message: strings.Repeat("本", maxPostSize*3/2),
			Props: map[string]any{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "text", "text": "block-a"},
					map[string]any{"type": "text", "text": "block-b"},
				},
			},
		}

		splits, err := splitWebhookPost(post, maxPostSize, false)
		require.NoError(t, err)
		require.Len(t, splits, 2)
		for _, split := range splits {
			assert.Nil(t, split.GetProp(model.PostPropsMmBlocks))
		}
	})
}

func TestCreateWebhookPostFeatureFlag(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.ConfigStore.SetReadOnlyFF(false)
	defer th.ConfigStore.SetReadOnlyFF(true)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		cfg.FeatureFlags.MmBlocksEnabled = false
	})
	defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = true })

	require.False(t, th.App.Config().FeatureFlags.MmBlocksEnabled)

	t.Run("mm blocks disabled", func(t *testing.T) {
		hook, hookErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
		require.Nil(t, hookErr)
		defer func() { _ = th.App.DeleteIncomingWebhook(hook.Id) }()

		t.Run("skips interactive validation for orphan mm_blocks_actions", func(t *testing.T) {
			post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "hello", "user", "http://iconurl", "",
				model.StringInterface{
					model.PostPropsMmBlocksActions: map[string]any{
						"act": map[string]any{"type": "external", "url": "http://example.com"},
					},
				},
				"", "", nil, false, false)
			require.Nil(t, appErr)
			require.NotNil(t, post)
		})

		t.Run("does not distribute mm_blocks on message split", func(t *testing.T) {
			marker := "mm-blocks-off-" + model.NewId()
			longMessage := marker + strings.Repeat("x", th.App.MaxPostSize()+100)

			_, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, longMessage, "user", "http://iconurl", "",
				model.StringInterface{
					model.PostPropsMmBlocks: []any{
						map[string]any{"type": "text", "text": "interactive body"},
						map[string]any{"type": "button", "text": "Go", "action_id": "actx"},
					},
					model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
						"actx",
						"http://127.0.0.1/plugins/myplugin/x",
						nil,
					),
				},
				"", "", nil, false, false)
			require.Nil(t, appErr)

			list, listErr := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 20)
			require.Nil(t, listErr)
			for _, p := range list.Posts {
				if strings.Contains(p.Message, marker) || p.Message == "" {
					assert.Nil(t, p.GetProp(model.PostPropsMmBlocks), "mm_blocks must not be placed when feature flag is off")
				}
			}
		})
	})
}

func makePost(message int, attachments []int) *model.Post {
	var props model.StringInterface
	if len(attachments) > 0 {
		sa := make([]*model.MessageAttachment, 0, len(attachments))
		for _, a := range attachments {
			attach := &model.MessageAttachment{
				Text: strings.Repeat("那", a),
			}
			sa = append(sa, attach)
		}
		props = map[string]any{model.PostPropsAttachments: sa}
	}
	post := &model.Post{
		Message: strings.Repeat("那", message),
		Props:   props,
	}
	return post
}

func TestSplitWebhookPostAttachments(t *testing.T) {
	mainHelper.Parallel(t)
	maxPostSize := 10000
	testCases := []struct {
		name     string
		post     *model.Post
		expected []*model.Post
	}{
		{
			// makePost(messageLength, []int{attachmentLength, ...})
			name:     "no split",
			post:     makePost(10, []int{100, 150, 200}),
			expected: []*model.Post{makePost(10, []int{100, 150, 200})},
		},
		{
			name: "split into 2",
			post: makePost(maxPostSize-1, []int{model.PostPropsMaxUserRunes * 3 / 4, model.PostPropsMaxUserRunes * 1 / 4}),
			expected: []*model.Post{
				makePost(maxPostSize-1, []int{model.PostPropsMaxUserRunes * 3 / 4}),
				makePost(0, []int{model.PostPropsMaxUserRunes * 1 / 4}),
			},
		},
		{
			name: "split into 3",
			post: makePost(maxPostSize*3/2, []int{1000, 2000, model.PostPropsMaxUserRunes - 1000}),
			expected: []*model.Post{
				makePost(maxPostSize, nil),
				makePost(maxPostSize/2, []int{1000, 2000}),
				makePost(0, []int{model.PostPropsMaxUserRunes - 1000}),
			},
		},
		{
			name: "MM-24644 split into 3",
			post: makePost(maxPostSize*3/2, []int{5150, 2000, model.PostPropsMaxUserRunes - 1000}),
			expected: []*model.Post{
				makePost(maxPostSize, nil),
				makePost(maxPostSize/2, []int{5150, 2000}),
				makePost(0, []int{model.PostPropsMaxUserRunes - 1000}),
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			splits, err := splitWebhookPost(tc.post, maxPostSize, true)
			if tc.expected == nil {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, len(tc.expected), len(splits))
			for i, split := range splits {
				if i < len(tc.expected) {
					assert.Equal(t, tc.expected[i].Message, split.Message, i)
					assert.Equal(t, tc.expected[i].GetProp(model.PostPropsAttachments), split.GetProp(model.PostPropsAttachments), i)
				}
			}
		})
	}
}

func TestCreateOutGoingWebhookWithUsernameAndIconURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	outgoingWebhook := model.OutgoingWebhook{
		ChannelId:    th.BasicChannel.Id,
		TeamId:       th.BasicChannel.TeamId,
		CallbackURLs: []string{"http://nowhere.com"},
		Username:     "some-user-name",
		IconURL:      "http://some-icon/",
		DisplayName:  "some-display-name",
		Description:  "some-description",
		CreatorId:    th.BasicUser.Id,
	}

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOutgoingWebhooks = true })

	createdHook, err := th.App.CreateOutgoingWebhook(&outgoingWebhook)
	require.Nil(t, err)

	assert.NotNil(t, createdHook, "should not be null")

	assert.Equal(t, createdHook.ChannelId, outgoingWebhook.ChannelId)
	assert.Equal(t, createdHook.TeamId, outgoingWebhook.TeamId)
	assert.Equal(t, createdHook.CallbackURLs, outgoingWebhook.CallbackURLs)
	assert.Equal(t, createdHook.Username, outgoingWebhook.Username)
	assert.Equal(t, createdHook.IconURL, outgoingWebhook.IconURL)
	assert.Equal(t, createdHook.DisplayName, outgoingWebhook.DisplayName)
	assert.Equal(t, createdHook.Description, outgoingWebhook.Description)
}

func TestTriggerOutGoingWebhookWithUsernameAndIconURL(t *testing.T) {
	mainHelper.Parallel(t)
	getPayload := func(hook *model.OutgoingWebhook, th *TestHelper, channel *model.Channel) *model.OutgoingWebhookPayload {
		return &model.OutgoingWebhookPayload{
			Token:       hook.Token,
			TeamId:      hook.TeamId,
			TeamDomain:  th.BasicTeam.Name,
			ChannelId:   channel.Id,
			ChannelName: channel.Name,
			Timestamp:   th.BasicPost.CreateAt,
			UserId:      th.BasicPost.UserId,
			UserName:    th.BasicUser.Username,
			PostId:      th.BasicPost.Id,
			Text:        th.BasicPost.Message,
			TriggerWord: "Abracadabra",
			FileIds:     strings.Join(th.BasicPost.FileIds, ","),
		}
	}

	waitUntilWebhookResponseIsCreatedAsPost := func(channel *model.Channel, th *TestHelper, createdPost chan *model.Post) {
		go func() {
			for range 5 {
				time.Sleep(time.Second)
				posts, _ := th.App.GetPosts(th.Context, channel.Id, 0, 5)
				if len(posts.Posts) > 0 {
					for _, post := range posts.Posts {
						createdPost <- post
						return
					}
				}
			}
		}()
	}

	type TestCaseOutgoing struct {
		EnablePostUsernameOverride bool
		EnablePostIconOverride     bool
		ExpectedUsername           string
		ExpectedIconURL            string
		WebhookResponse            *model.OutgoingWebhookResponse
	}

	createOutgoingWebhook := func(channel *model.Channel, testCallBackURL string, th *TestHelper) (*model.OutgoingWebhook, *model.AppError) {
		outgoingWebhook := model.OutgoingWebhook{
			ChannelId:    channel.Id,
			TeamId:       channel.TeamId,
			CallbackURLs: []string{testCallBackURL},
			Username:     "some-user-name",
			IconURL:      "http://some-icon/",
			DisplayName:  "some-display-name",
			Description:  "some-description",
			CreatorId:    th.BasicUser.Id,
			TriggerWords: []string{"Abracadabra"},
			ContentType:  "application/json",
		}

		return th.App.CreateOutgoingWebhook(&outgoingWebhook)
	}

	getTestCases := func() map[string]TestCaseOutgoing {
		webHookResponse := "sample response text from test server"
		testCasesOutgoing := map[string]TestCaseOutgoing{
			"Should override username and Icon": {
				EnablePostUsernameOverride: true,
				EnablePostIconOverride:     true,
				ExpectedUsername:           "some-user-name",
				ExpectedIconURL:            "http://some-icon/",
			},
			"Should not override username and Icon": {
				EnablePostUsernameOverride: false,
				EnablePostIconOverride:     false,
			},
			"Should not override username and Icon if the webhook response already has it": {
				EnablePostUsernameOverride: true,
				EnablePostIconOverride:     true,
				ExpectedUsername:           "webhookuser",
				ExpectedIconURL:            "http://webhook/icon",
				WebhookResponse:            &model.OutgoingWebhookResponse{Text: &webHookResponse, Username: "webhookuser", IconURL: "http://webhook/icon"},
			},
		}
		return testCasesOutgoing
	}

	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})
	createdPost := make(chan *model.Post)

	for name, testCase := range getTestCases() {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableOutgoingWebhooks = true
				*cfg.ServiceSettings.EnablePostUsernameOverride = testCase.EnablePostUsernameOverride
				*cfg.ServiceSettings.EnablePostIconOverride = testCase.EnablePostIconOverride
			})

			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if testCase.WebhookResponse != nil {
					js, jsonErr := json.Marshal(testCase.WebhookResponse)
					require.NoError(t, jsonErr)
					_, err := w.Write(js)
					require.NoError(t, err)
				} else {
					_, err := w.Write([]byte(`{"text": "sample response text from test server"}`))
					require.NoError(t, err)
				}
			}))
			defer ts.Close()

			channel := th.CreateChannel(t, th.BasicTeam)
			hook, _ := createOutgoingWebhook(channel, ts.URL, th)
			payload := getPayload(hook, th, channel)

			th.App.TriggerWebhook(th.Context, payload, hook, th.BasicPost, channel)

			waitUntilWebhookResponseIsCreatedAsPost(channel, th, createdPost)

			select {
			case webhookPost := <-createdPost:
				assert.Equal(t, webhookPost.Message, "sample response text from test server")
				assert.Equal(t, webhookPost.GetProp(model.PostPropsFromWebhook), "true")
				if testCase.ExpectedIconURL != "" {
					assert.Equal(t, webhookPost.GetProp(model.PostPropsOverrideIconURL), testCase.ExpectedIconURL)
				} else {
					assert.Nil(t, webhookPost.GetProp(model.PostPropsOverrideIconURL))
				}

				if testCase.ExpectedUsername != "" {
					assert.Equal(t, webhookPost.GetProp(model.PostPropsOverrideUsername), testCase.ExpectedUsername)
				} else {
					assert.Nil(t, webhookPost.GetProp(model.PostPropsOverrideUsername))
				}
			case <-time.After(5 * time.Second):
				require.Fail(t, "Timeout, webhook response not created as post")
			}
		})
	}
}

func TestTriggerOutGoingWebhookWithMultipleURLs(t *testing.T) {
	mainHelper.Parallel(t)
	getPayload := func(hook *model.OutgoingWebhook, th *TestHelper, channel *model.Channel) *model.OutgoingWebhookPayload {
		return &model.OutgoingWebhookPayload{
			Token:       hook.Token,
			TeamId:      hook.TeamId,
			TeamDomain:  th.BasicTeam.Name,
			ChannelId:   channel.Id,
			ChannelName: channel.Name,
			Timestamp:   th.BasicPost.CreateAt,
			UserId:      th.BasicPost.UserId,
			UserName:    th.BasicUser.Username,
			PostId:      th.BasicPost.Id,
			Text:        th.BasicPost.Message,
			TriggerWord: "Abracadabra",
			FileIds:     strings.Join(th.BasicPost.FileIds, ","),
		}
	}

	createOutgoingWebhook := func(channel *model.Channel, testCallBackURLs []string, th *TestHelper) (*model.OutgoingWebhook, *model.AppError) {
		outgoingWebhook := model.OutgoingWebhook{
			ChannelId:    channel.Id,
			TeamId:       channel.TeamId,
			CallbackURLs: testCallBackURLs,
			Username:     "some-user-name",
			IconURL:      "http://some-website.com/assets/some-icon.png",
			DisplayName:  "some-display-name",
			Description:  "some-description",
			CreatorId:    th.BasicUser.Id,
			TriggerWords: []string{"Abracadabra"},
			ContentType:  "application/json",
		}

		return th.App.CreateOutgoingWebhook(&outgoingWebhook)
	}

	chanTs1 := make(chan string, 1)
	ts1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chanTs1 <- "webhook received!"
	}))
	defer ts1.Close()

	chanTs2 := make(chan string, 1)
	ts2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chanTs2 <- "webhook received!"
	}))
	defer ts2.Close()

	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	for name, testCase := range map[string]struct {
		CallBackURLs []string
	}{
		"One WebhookURL": {
			CallBackURLs: []string{ts1.URL},
		},
		"Two WebhookURLs": {
			CallBackURLs: []string{ts1.URL, ts2.URL},
		},
	} {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableOutgoingWebhooks = true
			})
			channel := th.CreateChannel(t, th.BasicTeam)
			hook, _ := createOutgoingWebhook(channel, testCase.CallBackURLs, th)
			payload := getPayload(hook, th, channel)

			th.App.TriggerWebhook(th.Context, payload, hook, th.BasicPost, channel)

			select {
			case webhookResponse := <-chanTs1:
				require.Equal(t, "webhook received!", webhookResponse)

			case <-time.After(5 * time.Second):
				require.Fail(t, "Timeout, webhook URL 1 response not received")
			}

			if len(testCase.CallBackURLs) > 1 {
				select {
				case webhookResponse := <-chanTs2:
					require.Equal(t, "webhook received!", webhookResponse)

				case <-time.After(5 * time.Second):
					require.Fail(t, "Timeout, webhook URL 2 response not received")
				}
			}
		})
	}
}

func TestHandleIncomingWebhookTriggersOutgoingWebhook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		*cfg.ServiceSettings.EnableOutgoingWebhooks = true
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	createHooks := func(t *testing.T, triggerWords []string, callbackURL string) (*model.Channel, *model.IncomingWebhook) {
		t.Helper()
		channel := th.CreateChannel(t, th.BasicTeam)

		incomingHook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, channel, &model.IncomingWebhook{ChannelId: channel.Id})
		require.Nil(t, appErr)

		_, appErr = th.App.CreateOutgoingWebhook(&model.OutgoingWebhook{
			ChannelId:    channel.Id,
			TeamId:       channel.TeamId,
			CallbackURLs: []string{callbackURL},
			DisplayName:  "outgoing",
			CreatorId:    th.BasicUser.Id,
			TriggerWords: triggerWords,
			TriggerWhen:  TriggerwordsExactMatch,
			ContentType:  "application/json",
		})
		require.Nil(t, appErr)

		return channel, incomingHook
	}

	t.Run("post from incoming webhook triggers matching outgoing webhook", func(t *testing.T) {
		received := make(chan *model.OutgoingWebhookPayload, 1)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload model.OutgoingWebhookPayload
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
			received <- &payload
		}))
		defer ts.Close()

		channel, incomingHook := createHooks(t, []string{"Abracadabra"}, ts.URL)

		appErr := th.App.HandleIncomingWebhook(th.Context, incomingHook.Id, &model.IncomingWebhookRequest{Text: "Abracadabra build please"})
		require.Nil(t, appErr)

		select {
		case payload := <-received:
			assert.Equal(t, channel.Id, payload.ChannelId)
			assert.Equal(t, "Abracadabra build please", payload.Text)
			assert.Equal(t, "Abracadabra", payload.TriggerWord)
		case <-time.After(5 * time.Second):
			require.Fail(t, "Timeout, outgoing webhook was not triggered by the incoming webhook post")
		}
	})

	t.Run("outgoing webhook response does not trigger outgoing webhooks again", func(t *testing.T) {
		requests := make(chan struct{}, 10)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case requests <- struct{}{}:
			default:
			}
			w.Header().Set("Content-Type", "application/json")
			_, err := w.Write([]byte(`{"text": "response from outgoing webhook"}`))
			assert.NoError(t, err)
		}))
		defer ts.Close()

		// No trigger words: the outgoing webhook fires for every post in the channel,
		// including its own response if that response were allowed to trigger webhooks.
		channel, incomingHook := createHooks(t, nil, ts.URL)

		appErr := th.App.HandleIncomingWebhook(th.Context, incomingHook.Id, &model.IncomingWebhookRequest{Text: "hello"})
		require.Nil(t, appErr)

		select {
		case <-requests:
		case <-time.After(5 * time.Second):
			require.Fail(t, "Timeout, outgoing webhook was not triggered by the incoming webhook post")
		}

		require.Eventually(t, func() bool {
			posts, err := th.App.GetPosts(th.Context, channel.Id, 0, 10)
			require.Nil(t, err)
			for _, p := range posts.Posts {
				if p.Message == "response from outgoing webhook" {
					return true
				}
			}
			return false
		}, 5*time.Second, 100*time.Millisecond)

		select {
		case <-requests:
			require.Fail(t, "Outgoing webhook was triggered by its own response")
		case <-time.After(1 * time.Second):
		}
	})
}

type InfiniteReader struct {
	Prefix string
}

func (r InfiniteReader) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = 'a'
	}

	return len(p), nil
}

// deadlineRecorder records the deadline carried by the request reaching the transport, which is
// the effective limit on the request: the earlier of the client timeout and the context deadline.
type deadlineRecorder struct {
	next        http.RoundTripper
	deadline    time.Time
	hasDeadline bool
}

func (r *deadlineRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.deadline, r.hasDeadline = req.Context().Deadline()

	return r.next.RoundTrip(req)
}

// Outgoing webhooks and slash commands share Srv().outgoingWebhookClient and give every request a
// deadline of OutgoingIntegrationRequestsTimeout, so a timeout on the client itself would cap a
// value configured above httpservice.RequestTimeout.
func TestOutgoingWebhookRequestDeadline(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.AllowedUntrustedInternalConnections = new("127.0.0.1")
		cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(60))
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(w, strings.NewReader(`{"text": "Hello, World!"}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := th.App.Srv().outgoingWebhookClient
	recorder := &deadlineRecorder{next: client.Transport}
	client.Transport = recorder
	t.Cleanup(func() { client.Transport = recorder.next })

	resp, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, resp.Text)
	assert.Equal(t, "Hello, World!", *resp.Text)

	require.True(t, recorder.hasDeadline, "the request should carry the configured deadline")
	assert.Greater(t, time.Until(recorder.deadline), httpservice.RequestTimeout,
		"the configured timeout must not be capped by a client timeout")

	// Clients that are not used for outgoing integration requests keep the default timeout.
	assert.Equal(t, httpservice.RequestTimeout, th.App.Srv().pushNotificationClient.Timeout)
}

// The shared outgoingWebhookClient no longer imposes a client timeout, so shutdown must cancel
// in-flight outgoing integration requests through their context instead of blocking on the full
// configured OutgoingIntegrationRequestsTimeout.
func TestOutgoingIntegrationRequestCancelledOnShutdown(t *testing.T) {
	mainHelper.Parallel(t)

	s, err := newServerWithConfig(t, func(cfg *model.Config) {
		*cfg.ServiceSettings.ListenAddress = "localhost:0"
		cfg.ServiceSettings.AllowedUntrustedInternalConnections = new("127.0.0.1")
		// Large enough that shutdown would visibly hang if the request were not cancelled.
		cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(3600))
	})
	require.NoError(t, err)
	require.NoError(t, s.Start())

	app := New(ServerConnector(s.Channels()))

	started := make(chan struct{})
	// release unblocks the handler if the request is never cancelled, so a test failure reports
	// cleanly instead of leaving blocking.Close() waiting until the go test timeout.
	release := make(chan struct{})
	blocking := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer blocking.Close()
	defer close(release)

	// Mimic the real outgoing webhook dispatch, which runs inside Srv().Go and is waited on by
	// Shutdown.
	requestReturned := make(chan struct{})
	s.Go(func() {
		defer close(requestReturned)
		_, _ = app.doOutgoingWebhookRequest(blocking.URL, strings.NewReader(""), "application/json", nil)
	})

	<-started

	done := make(chan struct{})
	go func() {
		s.Shutdown()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		require.Fail(t, "Shutdown blocked on an in-flight outgoing integration request instead of cancelling it")
	}

	<-requestReturned
}

func TestDoOutgoingWebhookRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.AllowedUntrustedInternalConnections = new("127.0.0.1")
		*cfg.ServiceSettings.EnableOutgoingWebhooks = true
	})

	t.Run("with a valid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(w, strings.NewReader(`{"text": "Hello, World!"}`))
			require.NoError(t, err)
		}))
		defer server.Close()

		resp, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.NoError(t, err)

		require.NotNil(t, resp)
		assert.NotNil(t, resp.Text)
		assert.Equal(t, "Hello, World!", *resp.Text)
	})

	t.Run("with an invalid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(w, strings.NewReader("aaaaaaaa"))
			require.NoError(t, err)
		}))
		defer server.Close()

		_, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.Error(t, err)
		require.Equal(t, "api.unmarshal_error", err.(*model.AppError).Id)
	})

	t.Run("with a large, valid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Don't check the error here as the client may disconnect after hitting
			// the response size limit, causing a broken pipe error that we can't avoid
			_, _ = io.Copy(w, io.MultiReader(strings.NewReader(`{"text": "`), InfiniteReader{}, strings.NewReader(`"}`)))
		}))
		defer server.Close()

		_, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.Error(t, err)
		require.Equal(t, "api.unmarshal_error", err.(*model.AppError).Id)
	})

	t.Run("with a large, invalid response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Don't check the error here as the client may disconnect after hitting
			// the response size limit, causing a broken pipe error that we can't avoid
			_, _ = io.Copy(w, InfiniteReader{})
		}))
		defer server.Close()

		_, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.Error(t, err)
		require.Equal(t, "api.unmarshal_error", err.(*model.AppError).Id)
	})

	t.Run("with a slow response", func(t *testing.T) {
		releaseHandler := make(chan any)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Don't actually handle the response, allowing the app to timeout.
			<-releaseHandler
		}))
		defer server.Close()
		defer close(releaseHandler)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(1))
		})

		_, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.Error(t, err)
		require.IsType(t, &url.Error{}, err)
	})

	t.Run("with a slow response, long timeout configured", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(1 * time.Second)

			_, err := io.Copy(w, strings.NewReader(`{"text": "Hello, World!"}`))
			require.NoError(t, err)
		}))
		defer server.Close()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(2))
		})

		resp, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.NotNil(t, resp.Text)
		assert.Equal(t, "Hello, World!", *resp.Text)
	})

	t.Run("without response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		}))
		defer server.Close()

		resp, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", nil)
		require.NoError(t, err)
		require.Nil(t, resp)
	})

	t.Run("with auth token", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.Copy(w, strings.NewReader(fmt.Sprintf(`{"text":"%s"}`, r.Header.Get("Authorization"))))
			require.NoError(t, err)
		}))
		defer server.Close()

		resp, err := th.App.doOutgoingWebhookRequest(server.URL, strings.NewReader(""), "application/json", &model.OutgoingOAuthConnectionToken{
			AccessToken: "test",
			TokenType:   "Bearer",
		})
		require.NoError(t, err)
		require.Equal(t, `Bearer test`, *resp.Text)
	})
}

func TestWebhookStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)
	*th.App.Config().ServiceSettings.EnableIncomingWebhooks = true
	*th.App.Config().ServiceSettings.EnableOutgoingWebhooks = true

	mockStore := th.App.Srv().Store().(*storemocks.Store)

	notFound := func() error {
		return fmt.Errorf("query: %w", store.NewErrNotFound("Webhook", model.NewId()))
	}
	invalidInput := func() error {
		return fmt.Errorf("query: %w", store.NewErrInvalidInput("Webhook", "Id", "x"))
	}
	plain := func() error {
		return errors.New("db down")
	}
	storeAppErr := func() *model.AppError {
		return model.NewAppError("store", "store.app_error", nil, "", http.StatusConflict)
	}

	bindings := map[string]*mock.Call{}
	bind := func(name string, s any) {
		if previous := bindings[name]; previous != nil {
			previous.Unset()
		}
		bindings[name] = mockStore.On(name).Return(s)
	}

	type expectation struct {
		id     string
		status int
	}

	t.Run("incoming webhook store errors", func(t *testing.T) {
		channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}

		cause := storeAppErr()
		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{invalidInput(), expectation{"app.webhooks.save_incoming.existing.app_error", http.StatusBadRequest}},
			{plain(), expectation{"app.webhooks.save_incoming.app_error", http.StatusInternalServerError}},
		} {
			webhookStore := &storemocks.WebhookStore{}
			webhookStore.On("SaveIncoming", mock.Anything).Return(nil, tc.err).Once()
			bind("Webhook", webhookStore)
			_, got := th.App.CreateIncomingWebhookForChannel(model.NewId(), channel, &model.IncomingWebhook{ChannelId: channel.Id})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}
		webhookStore := &storemocks.WebhookStore{}
		webhookStore.On("SaveIncoming", mock.Anything).Return(nil, cause).Once()
		bind("Webhook", webhookStore)
		_, got := th.App.CreateIncomingWebhookForChannel(model.NewId(), channel, &model.IncomingWebhook{ChannelId: channel.Id})
		assert.Same(t, cause, got)

		for _, tc := range []struct {
			err    error
			status int
		}{
			{notFound(), http.StatusNotFound},
			{plain(), http.StatusInternalServerError},
		} {
			webhookStore := &storemocks.WebhookStore{}
			webhookStore.On("GetIncoming", mock.Anything, mock.Anything).Return(nil, tc.err).Once()
			bind("Webhook", webhookStore)
			_, got := th.App.GetIncomingWebhook(model.NewId())
			require.NotNil(t, got)
			assert.Equal(t, "app.webhooks.get_incoming.app_error", got.Id)
			assert.Equal(t, tc.status, got.StatusCode)
		}
	})

	t.Run("outgoing webhook store errors", func(t *testing.T) {
		teamID := model.NewId()
		channelID := model.NewId()

		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{notFound(), expectation{"app.channel.get.existing.app_error", http.StatusNotFound}},
			{plain(), expectation{"app.channel.get.find.app_error", http.StatusInternalServerError}},
		} {
			channelStore := &storemocks.ChannelStore{}
			channelStore.On("Get", channelID, mock.Anything).Return(nil, tc.err).Once()
			bind("Channel", channelStore)
			_, got := th.App.CreateOutgoingWebhook(&model.OutgoingWebhook{ChannelId: channelID, TeamId: teamID})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}

		channelStore := &storemocks.ChannelStore{}
		channelStore.On("Get", channelID, mock.Anything).Return(&model.Channel{Id: channelID, TeamId: teamID, Type: model.ChannelTypeOpen}, nil)
		bind("Channel", channelStore)

		cause := storeAppErr()
		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{invalidInput(), expectation{"app.webhooks.save_outgoing.override.app_error", http.StatusBadRequest}},
			{plain(), expectation{"app.webhooks.save_outgoing.app_error", http.StatusInternalServerError}},
			{cause, expectation{cause.Id, cause.StatusCode}},
		} {
			webhookStore := &storemocks.WebhookStore{}
			webhookStore.On("GetOutgoingByTeam", teamID, -1, -1).Return([]*model.OutgoingWebhook{}, nil)
			webhookStore.On("SaveOutgoing", mock.Anything).Return(nil, tc.err).Once()
			bind("Webhook", webhookStore)
			_, got := th.App.CreateOutgoingWebhook(&model.OutgoingWebhook{ChannelId: channelID, TeamId: teamID})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}

		for _, tc := range []struct {
			err    error
			status int
		}{
			{notFound(), http.StatusNotFound},
			{plain(), http.StatusInternalServerError},
		} {
			webhookStore := &storemocks.WebhookStore{}
			webhookStore.On("GetOutgoing", mock.Anything).Return(nil, tc.err).Once()
			bind("Webhook", webhookStore)
			_, got := th.App.GetOutgoingWebhook(model.NewId())
			require.NotNil(t, got)
			assert.Equal(t, "app.webhooks.get_outgoing.app_error", got.Id)
			assert.Equal(t, tc.status, got.StatusCode)
		}
	})

	t.Run("command webhook store errors", func(t *testing.T) {
		args := &model.CommandArgs{UserId: model.NewId(), ChannelId: model.NewId()}

		cause := storeAppErr()
		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{invalidInput(), expectation{"app.command_webhook.create_command_webhook.existing", http.StatusBadRequest}},
			{cause, expectation{cause.Id, cause.StatusCode}},
			{plain(), expectation{"app.command_webhook.create_command_webhook.internal_error", http.StatusInternalServerError}},
		} {
			commandWebhookStore := &storemocks.CommandWebhookStore{}
			commandWebhookStore.On("Save", mock.Anything).Return(nil, tc.err).Once()
			bind("CommandWebhook", commandWebhookStore)
			_, got := th.App.CreateCommandWebhook(model.NewId(), args)
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}

		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{notFound(), expectation{"app.command_webhook.get.missing", http.StatusNotFound}},
			{plain(), expectation{"app.command_webhook.get.internal_error", http.StatusInternalServerError}},
		} {
			commandWebhookStore := &storemocks.CommandWebhookStore{}
			commandWebhookStore.On("Get", mock.Anything).Return(nil, tc.err).Once()
			bind("CommandWebhook", commandWebhookStore)
			got := th.App.HandleCommandWebhook(th.Context, model.NewId(), &model.CommandResponse{})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}

		hook := &model.CommandWebhook{Id: model.NewId(), CommandId: model.NewId(), UserId: model.NewId(), ChannelId: model.NewId()}
		commandWebhookStore := &storemocks.CommandWebhookStore{}
		commandWebhookStore.On("Get", mock.Anything).Return(hook, nil)
		bind("CommandWebhook", commandWebhookStore)

		commandStore := &storemocks.CommandStore{}
		commandStore.On("Get", hook.CommandId).Return(nil, cause).Once()
		bind("Command", commandStore)
		got := th.App.HandleCommandWebhook(th.Context, hook.Id, &model.CommandResponse{})
		assert.Same(t, cause, got)

		commandStore = &storemocks.CommandStore{}
		commandStore.On("Get", hook.CommandId).Return(nil, plain()).Once()
		bind("Command", commandStore)
		got = th.App.HandleCommandWebhook(th.Context, hook.Id, &model.CommandResponse{})
		require.NotNil(t, got)
		assert.Equal(t, "web.command_webhook.command.app_error", got.Id)
		assert.Equal(t, http.StatusBadRequest, got.StatusCode)

		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{invalidInput(), expectation{"app.command_webhook.try_use.invalid", http.StatusBadRequest}},
			{plain(), expectation{"app.command_webhook.try_use.internal_error", http.StatusInternalServerError}},
		} {
			commandStore := &storemocks.CommandStore{}
			commandStore.On("Get", hook.CommandId).Return(&model.Command{Id: hook.CommandId, TeamId: model.NewId()}, nil)
			bind("Command", commandStore)
			commandWebhookStore := &storemocks.CommandWebhookStore{}
			commandWebhookStore.On("Get", mock.Anything).Return(hook, nil)
			commandWebhookStore.On("TryUse", hook.Id, 5).Return(tc.err).Once()
			bind("CommandWebhook", commandWebhookStore)
			got := th.App.HandleCommandWebhook(th.Context, hook.Id, &model.CommandResponse{})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}
	})

	t.Run("HandleIncomingWebhook store errors", func(t *testing.T) {
		hook := &model.IncomingWebhook{Id: model.NewId(), UserId: model.NewId(), TeamId: model.NewId(), ChannelId: model.NewId()}
		namedHook := &model.IncomingWebhook{Id: model.NewId(), UserId: hook.UserId, TeamId: hook.TeamId}
		channel := &model.Channel{Id: hook.ChannelId, TeamId: hook.TeamId, Type: model.ChannelTypeOpen}

		userStore := &storemocks.UserStore{}
		userStore.On("Get", mock.Anything, hook.UserId).Return(&model.User{Id: hook.UserId}, nil)
		userStore.On("GetProfileByIds", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return([]*model.User{}, nil)
		bind("User", userStore)

		setupHook := func(h *model.IncomingWebhook) {
			webhookStore := &storemocks.WebhookStore{}
			webhookStore.On("GetIncoming", h.Id, mock.Anything).Return(h, nil)
			bind("Webhook", webhookStore)
		}

		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{notFound(), expectation{"app.channel.get.existing.app_error", http.StatusNotFound}},
			{plain(), expectation{"app.channel.get.find.app_error", http.StatusInternalServerError}},
		} {
			setupHook(hook)
			channelStore := &storemocks.ChannelStore{}
			channelStore.On("Get", hook.ChannelId, mock.Anything).Return(nil, tc.err).Once()
			bind("Channel", channelStore)
			got := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{Text: "hello"})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}

		for _, tc := range []struct {
			err    error
			status int
		}{
			{notFound(), http.StatusNotFound},
			{plain(), http.StatusInternalServerError},
		} {
			setupHook(namedHook)
			channelStore := &storemocks.ChannelStore{}
			channelStore.On("GetByName", namedHook.TeamId, "town-square", mock.Anything).Return(nil, tc.err).Once()
			bind("Channel", channelStore)
			got := th.App.HandleIncomingWebhook(th.Context, namedHook.Id, &model.IncomingWebhookRequest{Text: "hello", ChannelName: "#town-square"})
			require.NotNil(t, got)
			assert.Equal(t, "web.incoming_webhook.channel.app_error", got.Id)
			assert.Equal(t, tc.status, got.StatusCode)
		}

		rootID := model.NewId()
		for _, tc := range []struct {
			err      error
			expected expectation
		}{
			{notFound(), expectation{"api.post.create_post.root_id.app_error", http.StatusBadRequest}},
			{plain(), expectation{"app.post.get.app_error", http.StatusInternalServerError}},
		} {
			setupHook(hook)
			channelStore := &storemocks.ChannelStore{}
			channelStore.On("Get", hook.ChannelId, mock.Anything).Return(channel, nil)
			bind("Channel", channelStore)
			postStore := &storemocks.PostStore{}
			postStore.On("GetSingle", mock.Anything, rootID, false).Return(nil, tc.err).Once()
			bind("Post", postStore)
			got := th.App.HandleIncomingWebhook(th.Context, hook.Id, &model.IncomingWebhookRequest{Text: "hello", RootId: rootID})
			require.NotNil(t, got)
			assert.Equal(t, tc.expected.id, got.Id)
			assert.Equal(t, tc.expected.status, got.StatusCode)
		}
	})
}
