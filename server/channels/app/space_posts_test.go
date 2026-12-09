// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/imports"
)

func postCountIn(t *testing.T, th *TestHelper, channelID string) int {
	t.Helper()
	postList, err := th.Store.Post().GetPosts(th.Context, model.GetPostsOptions{ChannelId: channelID, Page: 0, PerPage: 200}, false, map[string]bool{})
	require.NoError(t, err)
	return len(postList.Posts)
}

func TestSpaceChannelsHaveNoSystemPosts(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	newSpace := func(t *testing.T) *model.Channel {
		t.Helper()
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}

	newChannel := func(t *testing.T) *model.Channel {
		t.Helper()
		return th.CreateChannel(t, th.BasicTeam)
	}

	newChild := func(t *testing.T) *model.Channel {
		t.Helper()
		space := newSpace(t)
		child := newChannel(t)
		_, err := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
		require.NoError(t, err)
		return child
	}

	user := th.BasicUser
	other := th.BasicUser2

	// The "added" post of AddChannelMember is made in a goroutine, so the test waits for it, or for
	// as long as it takes it to show up when it should not.
	operations := []struct {
		name  string
		async bool
		run   func(t *testing.T, channel *model.Channel)
	}{
		{"another user joins", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.AddChannelMember(th.Context, other.Id, channel, ChannelMemberOpts{UserRequestorID: other.Id})
			require.Nil(t, appErr)
		}},
		{"a user is added by another", false, func(t *testing.T, channel *model.Channel) {
			require.NoError(t, th.App.PostAddToChannelMessage(th.Context, user, other, channel, ""))
		}},
		{"a user is added through AddChannelMember", true, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.AddChannelMember(th.Context, other.Id, channel, ChannelMemberOpts{UserRequestorID: user.Id})
			require.Nil(t, appErr)
		}},
		{"a user leaves", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.AddChannelMember(th.Context, other.Id, channel, ChannelMemberOpts{UserRequestorID: other.Id})
			require.Nil(t, appErr)
			require.Nil(t, th.App.LeaveChannel(th.Context, channel.Id, other.Id))
		}},
		{"a user is removed", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.AddChannelMember(th.Context, other.Id, channel, ChannelMemberOpts{UserRequestorID: other.Id})
			require.Nil(t, appErr)
			require.Nil(t, th.App.RemoveUserFromChannel(th.Context, other.Id, user.Id, channel))
		}},
		{"the name changes", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.PatchChannel(th.Context, channel, &model.ChannelPatch{DisplayName: model.NewPointer("A new name")}, user.Id)
			require.Nil(t, appErr)
		}},
		{"the purpose changes", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.PatchChannel(th.Context, channel, &model.ChannelPatch{Purpose: model.NewPointer("A new purpose")}, user.Id)
			require.Nil(t, appErr)
		}},
		{"the header changes", false, func(t *testing.T, channel *model.Channel) {
			_, appErr := th.App.PatchChannel(th.Context, channel, &model.ChannelPatch{Header: model.NewPointer("A new header")}, user.Id)
			require.Nil(t, appErr)
		}},
		{"it is archived and restored", false, func(t *testing.T, channel *model.Channel) {
			require.Nil(t, th.App.DeleteChannel(th.Context, channel, user.Id))
			archived, appErr := th.App.GetChannel(th.Context, channel.Id)
			require.Nil(t, appErr)
			_, appErr = th.App.RestoreChannel(th.Context, archived, user.Id, RestoreChannelOptions{})
			require.Nil(t, appErr)
		}},
	}

	kinds := []struct {
		name      string
		create    func(t *testing.T) *model.Channel
		wantPosts bool
	}{
		{"a space", newSpace, false},
		{"a channel", newChannel, true},
		{"a channel in a space", newChild, true},
	}

	for _, kind := range kinds {
		for _, op := range operations {
			t.Run(kind.name+": "+op.name, func(t *testing.T) {
				channel := kind.create(t)
				before := postCountIn(t, th, channel.Id)

				op.run(t, channel)

				switch {
				case kind.wantPosts && op.async:
					require.Eventually(t, func() bool { return postCountIn(t, th, channel.Id) > before }, 10*time.Second, 20*time.Millisecond, "a channel keeps its system posts")
				case kind.wantPosts:
					assert.Greater(t, postCountIn(t, th, channel.Id), before, "a channel keeps its system posts")
				case op.async:
					require.Never(t, func() bool { return postCountIn(t, th, channel.Id) != 0 }, 500*time.Millisecond, 20*time.Millisecond, "a space gets no system post")
				default:
					assert.Zero(t, postCountIn(t, th, channel.Id), "a space never has a post")
				}
			})
		}
	}
}

func TestCreatePostInSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	id := model.NewId()
	space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Space " + id,
		Name:        "space-" + id,
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, appErr)

	child := th.CreateChannel(t, th.BasicTeam)
	_, err := th.App.SetChannelsSpace(th.Context, space.Id, []string{child.Id})
	require.NoError(t, err)
	child, getErr := th.App.GetChannel(th.Context, child.Id)
	require.Nil(t, getErr)

	tests := []struct {
		name    string
		channel *model.Channel
		post    *model.Post
		allowed bool
	}{
		{"a message in a space", space, &model.Post{UserId: th.BasicUser.Id, ChannelId: space.Id, Message: "hello"}, false},
		{"a system post in a space", space, &model.Post{UserId: th.BasicUser.Id, ChannelId: space.Id, Message: "joined", Type: model.PostTypeJoinChannel}, false},
		{"a message from a bot in a space", space, &model.Post{UserId: th.BasicUser.Id, ChannelId: space.Id, Message: "hello", Props: model.StringInterface{model.PostPropsFromWebhook: "true"}}, false},
		{"a message in a channel", th.BasicChannel, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "hello"}, true},
		{"a message in a channel of a space", child, &model.Post{UserId: th.BasicUser.Id, ChannelId: child.Id, Message: "hello"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			created, _, appErr := th.App.CreatePost(th.Context, tc.post, tc.channel, model.CreatePostFlags{})
			if tc.allowed {
				require.Nil(t, appErr)
				require.NotNil(t, created)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, "api.post.create_post.space.app_error", appErr.Id)
			assert.Equal(t, 400, appErr.StatusCode)
			assert.Zero(t, postCountIn(t, th, tc.channel.Id))
		})
	}

	t.Run("an ephemeral post in a space is dropped", func(t *testing.T) {
		ephemeral, sent := th.App.SendEphemeralPost(th.Context, th.BasicUser.Id, &model.Post{ChannelId: space.Id, Message: "psst"})
		assert.False(t, sent)
		assert.Empty(t, ephemeral.Id, "a dropped ephemeral post is not given an id")

		updated, sent := th.App.UpdateEphemeralPost(th.Context, th.BasicUser.Id, &model.Post{Id: model.NewId(), ChannelId: space.Id, Message: "psst"})
		assert.False(t, sent)
		assert.NotNil(t, updated)
	})

	t.Run("an ephemeral post in a channel is sent", func(t *testing.T) {
		ephemeral, _ := th.App.SendEphemeralPost(th.Context, th.BasicUser.Id, &model.Post{ChannelId: th.BasicChannel.Id, Message: "psst"})
		assert.NotEmpty(t, ephemeral.Id)
	})
}

func TestImportSkipsPostsForSpaces(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	id := model.NewId()
	space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Space " + id,
		Name:        "space-" + id,
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, appErr)

	tests := []struct {
		name         string
		channel      *model.Channel
		wantNewPosts int
	}{
		{"a post for a space is skipped", space, 0},
		{"a post for a channel is imported", th.BasicChannel, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := postCountIn(t, th, tc.channel.Id)
			line := imports.LineImportWorkerData{
				LineImportData: imports.LineImportData{
					Post: &imports.PostImportData{
						Team:     &th.BasicTeam.Name,
						Channel:  &tc.channel.Name,
						User:     &th.BasicUser.Username,
						Message:  model.NewPointer("Hello " + model.NewId()),
						CreateAt: model.NewPointer(model.GetMillis()),
					},
				},
				LineNumber: 1,
			}

			errLine, appErr := th.App.importMultiplePostLines(th.Context, []imports.LineImportWorkerData{line}, false, true, false, &imports.ImportReport{})
			require.Nil(t, appErr)
			assert.Zero(t, errLine)
			assert.Equal(t, before+tc.wantNewPosts, postCountIn(t, th, tc.channel.Id))
		})
	}
}

func TestPluginReplacementPostCannotLandInSpace(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	id := model.NewId()
	space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
		DisplayName: "Space " + id,
		Name:        "space-" + id,
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, th.BasicUser.Id)
	require.NoError(t, appErr)
	other := th.CreateChannel(t, th.BasicTeam)

	setupPluginAPITest(t, `
		package main

		import (
			"strings"

			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			if channelID, ok := strings.CutPrefix(post.Message, "redirect:"); ok {
				post.ChannelId = channelID
				return post, ""
			}
			return nil, ""
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`, `{"id": "testredirectpost", "server": {"executable": "backend.exe"}}`, "testredirectpost", th.App, th.Context)

	t.Run("a replacement for a space is refused", func(t *testing.T) {
		before := postCountIn(t, th, space.Id)

		_, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "redirect:" + space.Id}, th.BasicChannel, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.post.create_post.space.app_error", appErr.Id)
		assert.Equal(t, 400, appErr.StatusCode)
		assert.Equal(t, before, postCountIn(t, th, space.Id))
	})

	t.Run("a replacement for another channel is saved there", func(t *testing.T) {
		created, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "redirect:" + other.Id}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		assert.Equal(t, other.Id, created.ChannelId)
	})

	t.Run("a replacement for a channel that does not exist is refused", func(t *testing.T) {
		_, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "redirect:" + model.NewId()}, th.BasicChannel, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		assert.Equal(t, 404, appErr.StatusCode)
	})
}
