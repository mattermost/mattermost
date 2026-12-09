// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSpacesSidebarCategory(t *testing.T) {
	mainHelper.Parallel(t)

	env := setupSpaceTest(t)
	th := env.th
	client := th.Client
	space := env.newSpace(t, model.ChannelTypeOpen)

	categoriesRoute := "/users/me/teams/" + th.BasicTeam.Id + "/channels/categories"
	spacesCategoryID := model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id)

	withQuery := func(target string, includeSpaces bool) string {
		if includeSpaces {
			return target + "?include_spaces=true"
		}
		return target
	}

	getCategories := func(t *testing.T, includeSpaces bool) *model.OrderedSidebarCategories {
		t.Helper()

		resp, err := client.DoAPIGet(context.Background(), withQuery(categoriesRoute, includeSpaces), "")
		body := rawResponseBody(t, resp, err)

		var categories model.OrderedSidebarCategories
		require.NoError(t, json.Unmarshal([]byte(body), &categories))
		return &categories
	}

	typesOf := func(categories *model.OrderedSidebarCategories) []model.SidebarCategoryType {
		var types []model.SidebarCategoryType
		for _, category := range categories.Categories {
			types = append(types, category.Type)
		}
		return types
	}

	statusOf := func(t *testing.T, resp *http.Response, err error) int {
		t.Helper()

		if resp == nil {
			require.NoError(t, err)
			require.Fail(t, "no response")
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	t.Run("the Spaces category is only in the categories and the order that are asked for with include_spaces", func(t *testing.T) {
		tests := []struct {
			name          string
			includeSpaces bool
			wantSpaces    bool
		}{
			{"without include_spaces", false, false},
			{"with include_spaces", true, true},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				categories := getCategories(t, tc.includeSpaces)
				assert.Equal(t, tc.wantSpaces, slices.Contains(typesOf(categories), model.SidebarCategorySpaces))
				assert.Equal(t, tc.wantSpaces, slices.Contains(categories.Order, spacesCategoryID))
				assert.Len(t, categories.Order, len(categories.Categories))

				resp, err := client.DoAPIGet(context.Background(), withQuery(categoriesRoute+"/order", tc.includeSpaces), "")
				var order []string
				require.NoError(t, json.Unmarshal([]byte(rawResponseBody(t, resp, err)), &order))
				assert.Equal(t, tc.wantSpaces, slices.Contains(order, spacesCategoryID))
				assert.Equal(t, categories.Order, model.SidebarCategoryOrder(order))
			})
		}
	})

	t.Run("an unplaced space is in the Spaces category and not in Channels", func(t *testing.T) {
		categories := getCategories(t, true)

		for _, category := range categories.Categories {
			switch category.Type {
			case model.SidebarCategorySpaces:
				assert.Contains(t, category.Channels, space.Id)
			case model.SidebarCategoryChannels:
				assert.NotContains(t, category.Channels, space.Id)
			}
		}

		withoutSpaces := getCategories(t, false)
		for _, category := range withoutSpaces.Categories {
			assert.NotContains(t, category.Channels, space.Id)
		}
	})

	t.Run("the Spaces category is above Channels", func(t *testing.T) {
		categories := getCategories(t, true)
		types := typesOf(categories)
		assert.Equal(t, slices.Index(types, model.SidebarCategoryChannels)-1, slices.Index(types, model.SidebarCategorySpaces))
	})

	t.Run("a single Spaces category", func(t *testing.T) {
		tests := []struct {
			name          string
			includeSpaces bool
			wantStatus    int
		}{
			{"without include_spaces", false, http.StatusNotFound},
			{"with include_spaces", true, http.StatusOK},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp, err := client.DoAPIGet(context.Background(), withQuery(categoriesRoute+"/"+spacesCategoryID, tc.includeSpaces), "")
				if tc.wantStatus != http.StatusOK {
					assert.Equal(t, tc.wantStatus, statusOf(t, resp, err))
					return
				}

				var category model.SidebarCategoryWithChannels
				require.NoError(t, json.Unmarshal([]byte(rawResponseBody(t, resp, err)), &category))
				assert.Equal(t, model.SidebarCategorySpaces, category.Type)
				assert.Contains(t, category.Channels, space.Id)
			})
		}
	})

	t.Run("the Spaces category cannot be changed or deleted by a client that does not see it", func(t *testing.T) {
		category := model.SidebarCategoryWithChannels{
			SidebarCategory: model.SidebarCategory{Id: spacesCategoryID, UserId: th.BasicUser.Id, TeamId: th.BasicTeam.Id},
			Channels:        []string{},
		}

		resp, err := client.DoAPIPutJSON(context.Background(), categoriesRoute+"/"+spacesCategoryID, category)
		assert.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

		resp, err = client.DoAPIPutJSON(context.Background(), categoriesRoute, []*model.SidebarCategoryWithChannels{&category})
		assert.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

		resp, err = client.DoAPIDelete(context.Background(), categoriesRoute+"/"+spacesCategoryID)
		assert.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
	})

	t.Run("the Spaces category cannot be deleted by a client that sees it", func(t *testing.T) {
		resp, err := client.DoAPIDelete(context.Background(), withQuery(categoriesRoute+"/"+spacesCategoryID, true))
		assert.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))

		assert.Contains(t, typesOf(getCategories(t, true)), model.SidebarCategorySpaces)
	})

	t.Run("a client that does not see the Spaces category can reorder the others", func(t *testing.T) {
		all := getCategories(t, true)
		var visibleOrder []string
		for _, id := range all.Order {
			if id != spacesCategoryID {
				visibleOrder = append(visibleOrder, id)
			}
		}
		require.Greater(t, len(visibleOrder), 2)

		// Move the first of the categories that the client sees to the end
		reordered := append(slices.Clone(visibleOrder[1:]), visibleOrder[0])
		_, _, err := client.UpdateSidebarCategoryOrderForTeamForUser(context.Background(), th.BasicUser.Id, th.BasicTeam.Id, reordered)
		require.NoError(t, err)

		order, _, err := client.GetSidebarCategoryOrderForTeamForUser(context.Background(), th.BasicUser.Id, th.BasicTeam.Id, "")
		require.NoError(t, err)
		assert.Equal(t, reordered, order)

		withSpaces := getCategories(t, true)
		assert.Contains(t, withSpaces.Order, spacesCategoryID)
		assert.Len(t, withSpaces.Order, len(all.Order))
	})

	t.Run("a space that the user moves out of Channels shows in Spaces and a space that the user places stays there", func(t *testing.T) {
		categories := getCategories(t, true)

		var channels, spaces *model.SidebarCategoryWithChannels
		for _, category := range categories.Categories {
			switch category.Type {
			case model.SidebarCategoryChannels:
				channels = category
			case model.SidebarCategorySpaces:
				spaces = category
			}
		}
		require.NotNil(t, channels)
		require.NotNil(t, spaces)

		// The client puts the space in Channels
		channels.Channels = append(channels.Channels, space.Id)
		spaces.Channels = slices.DeleteFunc(slices.Clone(spaces.Channels), func(id string) bool { return id == space.Id })

		resp, err := client.DoAPIPutJSON(context.Background(), withQuery(categoriesRoute, true), []*model.SidebarCategoryWithChannels{channels, spaces})
		var updated []*model.SidebarCategoryWithChannels
		require.NoError(t, json.Unmarshal([]byte(rawResponseBody(t, resp, err)), &updated))
		require.Len(t, updated, 2)
		assert.Contains(t, updated[0].Channels, space.Id)
		assert.NotContains(t, updated[1].Channels, space.Id)

		for _, category := range getCategories(t, true).Categories {
			switch category.Type {
			case model.SidebarCategorySpaces:
				assert.NotContains(t, category.Channels, space.Id)
			case model.SidebarCategoryChannels:
				assert.Contains(t, category.Channels, space.Id)
			}
		}

		// And then moves it into the Spaces category
		channels.Channels = slices.DeleteFunc(slices.Clone(channels.Channels), func(id string) bool { return id == space.Id })
		spaces.Channels = append(spaces.Channels, space.Id)
		resp, err = client.DoAPIPutJSON(context.Background(), withQuery(categoriesRoute, true), []*model.SidebarCategoryWithChannels{channels, spaces})
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())

		for _, category := range getCategories(t, true).Categories {
			switch category.Type {
			case model.SidebarCategorySpaces:
				assert.Contains(t, category.Channels, space.Id)
			case model.SidebarCategoryChannels:
				assert.NotContains(t, category.Channels, space.Id)
			}
		}
	})
}

func TestSpacesSidebarCategoryWithSpacesOff(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	spacesCategoryID := model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id)

	// The category is created for every user, whether Spaces is on or not
	_, err := th.App.Srv().Store().Channel().CreateInitialSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
	require.NoError(t, err)
	stored, err := th.App.Srv().Store().Channel().GetSidebarCategory(spacesCategoryID)
	require.NoError(t, err)
	require.Equal(t, model.SidebarCategorySpaces, stored.Type)

	categoriesRoute := "/users/me/teams/" + th.BasicTeam.Id + "/channels/categories"

	for _, includeSpaces := range []bool{false, true} {
		query := ""
		if includeSpaces {
			query = "?include_spaces=true"
		}

		resp, err := th.Client.DoAPIGet(context.Background(), categoriesRoute+query, "")
		var categories model.OrderedSidebarCategories
		require.NoError(t, json.Unmarshal([]byte(rawResponseBody(t, resp, err)), &categories))
		assert.NotContains(t, categories.Order, spacesCategoryID, "include_spaces=%v", includeSpaces)
		for _, category := range categories.Categories {
			assert.NotEqual(t, model.SidebarCategorySpaces, category.Type, "include_spaces=%v", includeSpaces)
		}

		resp, _ = th.Client.DoAPIGet(context.Background(), categoriesRoute+"/"+spacesCategoryID+query, "")
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "include_spaces=%v", includeSpaces)
		require.NoError(t, resp.Body.Close())
	}
}
