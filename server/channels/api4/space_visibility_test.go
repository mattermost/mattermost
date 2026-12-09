// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// spaceVisibilityFixture is a team with a public and a private space, a public and a private
// channel, a channel inside the public space, and an archived space and channel, all findable by the
// same search term.
type spaceVisibilityFixture struct {
	env *spaceTestEnv

	term string

	publicSpace, privateSpace, archivedSpace          *model.Channel
	publicChannel, privateChannel, child, archivedChl *model.Channel
}

func (f *spaceVisibilityFixture) spaceIDs() []string {
	return []string{f.publicSpace.Id, f.privateSpace.Id, f.archivedSpace.Id}
}

func newSpaceVisibilityFixture(t *testing.T) *spaceVisibilityFixture {
	t.Helper()

	env := setupSpaceTest(t)
	f := &spaceVisibilityFixture{env: env, term: "vis" + strings.ToLower(model.NewId()[:10])}

	name := func(kind string) *model.Channel {
		return &model.Channel{
			DisplayName: f.term + " " + kind,
			Name:        f.term + "-" + kind + "-" + strings.ToLower(model.NewId()[:6]),
		}
	}
	newSpace := func(kind string, channelType model.ChannelType) *model.Channel {
		channel := name(kind)
		channel.Type = channelType
		space, resp, err := env.owner.CreateSpace(context.Background(), env.th.BasicTeam.Id, channel)
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		return space
	}
	newChannel := func(kind string, channelType model.ChannelType) *model.Channel {
		channel := name(kind)
		channel.Type = channelType
		channel.TeamId = env.th.BasicTeam.Id
		created, _, err := env.owner.CreateChannel(context.Background(), channel)
		require.NoError(t, err)
		return created
	}

	f.publicSpace = newSpace("space-public", model.ChannelTypeOpen)
	f.privateSpace = newSpace("space-private", model.ChannelTypePrivate)
	f.archivedSpace = newSpace("space-archived", model.ChannelTypeOpen)
	f.publicChannel = newChannel("channel-public", model.ChannelTypeOpen)
	f.privateChannel = newChannel("channel-private", model.ChannelTypePrivate)
	f.child = newChannel("channel-child", model.ChannelTypeOpen)
	f.archivedChl = newChannel("channel-archived", model.ChannelTypeOpen)

	env.putInSpace(t, f.publicSpace, f.child)

	require.Nil(t, env.th.App.DeleteChannel(env.th.Context, f.archivedSpace, env.th.BasicUser.Id))
	require.Nil(t, env.th.App.DeleteChannel(env.th.Context, f.archivedChl, env.th.BasicUser.Id))

	return f
}

func rawResponseBody(t *testing.T, resp *http.Response, err error) string {
	t.Helper()
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, readErr := io.ReadAll(resp.Body)
	require.NoError(t, readErr)
	return string(body)
}

// channelIDsOf reads the IDs of the channels of a response that lists channels, either as a bare list
// or as an object that holds them under "channels". The space_id of a channel is not read, so that a
// channel that belongs to a space does not make the space look listed.
func channelIDsOf(t *testing.T, body string) []string {
	t.Helper()

	type channelRef struct {
		Id string `json:"id"`
	}
	var list []channelRef
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		var wrapped struct {
			Channels []channelRef `json:"channels"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &wrapped), "the response is neither a list of channels nor an object holding them")
		list = wrapped.Channels
	}

	ids := make([]string, 0, len(list))
	for _, channel := range list {
		ids = append(ids, channel.Id)
	}
	return ids
}

// membershipChannelIDsOf reads the channel IDs of a response that lists channel memberships.
func membershipChannelIDsOf(t *testing.T, body string) []string {
	t.Helper()

	var members []model.ChannelMember
	require.NoError(t, json.Unmarshal([]byte(body), &members))

	ids := make([]string, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.ChannelId)
	}
	return ids
}

// categoryChannelIDsOf reads the channel IDs held by the categories of a response.
func categoryChannelIDsOf(t *testing.T, body string) []string {
	t.Helper()

	var categories model.OrderedSidebarCategories
	require.NoError(t, json.Unmarshal([]byte(body), &categories))

	ids := []string{}
	for _, category := range categories.Categories {
		ids = append(ids, category.Channels...)
	}
	return ids
}

func TestSpacesAreLeftOutOfChannelLists(t *testing.T) {
	mainHelper.Parallel(t)

	f := newSpaceVisibilityFixture(t)
	th := f.env.th
	teamID := th.BasicTeam.Id
	searchBody := func() string {
		return fmt.Sprintf(`{"term":%q}`, f.term)
	}
	adminSearchBody := func() string {
		return fmt.Sprintf(`{"term":%q,"include_deleted":true}`, f.term)
	}

	type endpoint struct {
		name   string
		client func() *model.Client4
		method string
		path   func() string
		body   func() string
		// wantSpaces are the spaces that are listed when the request asks for them.
		wantSpaces func() []string
		// wantChannels are the channels that are listed either way.
		wantChannels func() []string
		// idsOf reads the channel IDs out of the response. It reads a list of channels when left out.
		idsOf func(t *testing.T, body string) []string
	}

	owner := func() *model.Client4 { return f.env.owner }
	admin := func() *model.Client4 { return th.SystemAdminClient }

	endpoints := []endpoint{
		{
			name: "public channels of a team", client: owner, method: http.MethodGet,
			path:         func() string { return "/teams/" + teamID + "/channels?per_page=200" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.child.Id} },
		},
		{
			name: "private channels of a team", client: admin, method: http.MethodGet,
			path:         func() string { return "/teams/" + teamID + "/channels/private?per_page=200" },
			wantSpaces:   func() []string { return []string{f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.privateChannel.Id} },
		},
		{
			name: "archived channels of a team", client: owner, method: http.MethodGet,
			path:         func() string { return "/teams/" + teamID + "/channels/deleted?per_page=200" },
			wantSpaces:   func() []string { return []string{f.archivedSpace.Id} },
			wantChannels: func() []string { return []string{f.archivedChl.Id} },
		},
		{
			name: "autocomplete of a team", client: owner, method: http.MethodGet,
			path:         func() string { return "/teams/" + teamID + "/channels/autocomplete?name=" + f.term },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id} },
		},
		{
			name: "search autocomplete of a team", client: owner, method: http.MethodGet,
			path:         func() string { return "/teams/" + teamID + "/channels/search_autocomplete?name=" + f.term },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id} },
		},
		{
			name: "search of a team", client: owner, method: http.MethodPost,
			path:         func() string { return "/teams/" + teamID + "/channels/search" },
			body:         searchBody,
			wantSpaces:   func() []string { return []string{f.publicSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id} },
		},
		{
			name: "every channel for the system console", client: admin, method: http.MethodGet,
			path:       func() string { return "/channels?per_page=200&include_deleted=true" },
			wantSpaces: func() []string { return f.spaceIDs() },
			wantChannels: func() []string {
				return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id, f.archivedChl.Id}
			},
		},
		{
			name: "searching every channel for the system console", client: admin, method: http.MethodPost,
			path:       func() string { return "/channels/search?system_console=true" },
			body:       adminSearchBody,
			wantSpaces: func() []string { return f.spaceIDs() },
			wantChannels: func() []string {
				return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id, f.archivedChl.Id}
			},
		},
		{
			name: "the channels of a user in a team", client: owner, method: http.MethodGet,
			path:         func() string { return "/users/me/teams/" + teamID + "/channels" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id, f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id} },
		},
		{
			name: "the channels of a user", client: owner, method: http.MethodGet,
			path:         func() string { return "/users/me/channels" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id, f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id} },
		},
		{
			name: "the memberships of a user in a team", client: owner, method: http.MethodGet, idsOf: membershipChannelIDsOf,
			path:         func() string { return "/users/me/teams/" + teamID + "/channels/members" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id, f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id} },
		},
		{
			name: "the memberships of a user", client: owner, method: http.MethodGet, idsOf: membershipChannelIDsOf,
			path:         func() string { return "/users/me/channel_members?per_page=200" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id, f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id} },
		},
		{
			name: "the sidebar categories of a user", client: owner, method: http.MethodGet, idsOf: categoryChannelIDsOf,
			path:         func() string { return "/users/me/teams/" + teamID + "/channels/categories" },
			wantSpaces:   func() []string { return []string{f.publicSpace.Id, f.privateSpace.Id} },
			wantChannels: func() []string { return []string{f.publicChannel.Id, f.privateChannel.Id, f.child.Id} },
		},
	}

	call := func(t *testing.T, e endpoint, includeSpaces bool) []string {
		t.Helper()

		target := e.path()
		if includeSpaces {
			sep := "?"
			if strings.Contains(target, "?") {
				sep = "&"
			}
			target += sep + "include_spaces=" + url.QueryEscape("true")
		}

		var body string
		client := e.client()
		if e.method == http.MethodPost {
			resp, err := client.DoAPIPost(context.Background(), target, e.body())
			body = rawResponseBody(t, resp, err)
		} else {
			resp, err := client.DoAPIGet(context.Background(), target, "")
			body = rawResponseBody(t, resp, err)
		}

		idsOf := e.idsOf
		if idsOf == nil {
			idsOf = channelIDsOf
		}
		return idsOf(t, body)
	}

	for _, e := range endpoints {
		t.Run(e.name+" leaves spaces out by default", func(t *testing.T) {
			ids := call(t, e, false)

			for _, spaceID := range f.spaceIDs() {
				assert.NotContains(t, ids, spaceID, "a space is not listed as a channel")
			}
			for _, channelID := range e.wantChannels() {
				assert.Contains(t, ids, channelID, "channels, and the channels in a space, are still listed")
			}
		})

		t.Run(e.name+" lists spaces when asked to", func(t *testing.T) {
			ids := call(t, e, true)

			for _, spaceID := range e.wantSpaces() {
				assert.Contains(t, ids, spaceID)
			}
			for _, channelID := range e.wantChannels() {
				assert.Contains(t, ids, channelID)
			}
		})
	}

	t.Run("the response of a list is still valid JSON", func(t *testing.T) {
		resp, err := f.env.owner.DoAPIGet(context.Background(), "/users/me/channels", "")
		body := rawResponseBody(t, resp, err)

		var channels []*model.Channel
		require.NoError(t, json.Unmarshal([]byte(body), &channels))
		assert.NotEmpty(t, channels)
	})
}

func TestSpaceChannelsInSidebarCategoriesOnlyForClientsThatAsk(t *testing.T) {
	mainHelper.Parallel(t)

	f := newSpaceVisibilityFixture(t)
	th := f.env.th
	categoryChannelIDs := func(t *testing.T, includeSpaces bool) []string {
		t.Helper()
		target := "/users/me/teams/" + th.BasicTeam.Id + "/channels/categories"
		if includeSpaces {
			target += "?include_spaces=true"
		}
		resp, err := f.env.owner.DoAPIGet(context.Background(), target, "")
		body := rawResponseBody(t, resp, err)

		var categories model.OrderedSidebarCategories
		require.NoError(t, json.Unmarshal([]byte(body), &categories))

		var ids []string
		for _, category := range categories.Categories {
			ids = append(ids, category.Channels...)
		}
		return ids
	}

	assert.NotContains(t, categoryChannelIDs(t, false), f.publicSpace.Id)
	assert.Contains(t, categoryChannelIDs(t, false), f.child.Id)
	assert.Contains(t, categoryChannelIDs(t, true), f.publicSpace.Id)

	t.Run("a single category", func(t *testing.T) {
		resp, err := f.env.owner.DoAPIGet(context.Background(), "/users/me/teams/"+th.BasicTeam.Id+"/channels/categories?include_spaces=true", "")
		var categories model.OrderedSidebarCategories
		require.NoError(t, json.Unmarshal([]byte(rawResponseBody(t, resp, err)), &categories))
		require.NotEmpty(t, categories.Categories)

		categoryIDs := map[model.SidebarCategoryType]string{}
		for _, category := range categories.Categories {
			categoryIDs[category.Type] = category.Id
		}
		require.NotEmpty(t, categoryIDs[model.SidebarCategoryChannels])
		require.NotEmpty(t, categoryIDs[model.SidebarCategorySpaces])

		// A space that is in no category is shown in the Spaces category, which only a client that asks for spaces can see
		tests := []struct {
			name          string
			categoryType  model.SidebarCategoryType
			includeSpaces bool
			wantSpace     bool
			wantChild     bool
		}{
			{"Channels without spaces", model.SidebarCategoryChannels, false, false, true},
			{"Channels with spaces", model.SidebarCategoryChannels, true, false, true},
			{"Spaces with spaces", model.SidebarCategorySpaces, true, true, false},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				target := "/users/me/teams/" + th.BasicTeam.Id + "/channels/categories/" + categoryIDs[tc.categoryType]
				if tc.includeSpaces {
					target += "?include_spaces=true"
				}
				resp, err := f.env.owner.DoAPIGet(context.Background(), target, "")
				body := rawResponseBody(t, resp, err)

				var category model.SidebarCategoryWithChannels
				require.NoError(t, json.Unmarshal([]byte(body), &category))
				assert.Equal(t, tc.wantSpace, slices.Contains(category.Channels, f.publicSpace.Id))
				assert.Equal(t, tc.wantChild, slices.Contains(category.Channels, f.child.Id))
			})
		}
	})
}

func TestCreatePostInSpaceIsRejected(t *testing.T) {
	mainHelper.Parallel(t)

	env := setupSpaceTest(t)
	space := env.newSpace(t, model.ChannelTypeOpen)
	child := env.newChannel(t, model.ChannelTypeOpen)
	env.putInSpace(t, space, child)

	tests := []struct {
		name    string
		channel *model.Channel
		wantErr bool
	}{
		{"a post in a space", space, true},
		{"a post in a channel", env.th.BasicChannel, false},
		{"a post in a channel of a space", child, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, resp, err := env.owner.CreatePost(context.Background(), &model.Post{ChannelId: tc.channel.Id, Message: "hello"})
			if !tc.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, "api.post.create_post.space.app_error", appErr.Id)
		})
	}
}
