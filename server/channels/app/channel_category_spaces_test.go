// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func categoryByType(t *testing.T, categories *model.OrderedSidebarCategories, categoryType model.SidebarCategoryType) *model.SidebarCategoryWithChannels {
	t.Helper()

	for _, category := range categories.Categories {
		if category.Type == categoryType {
			return category
		}
	}
	return nil
}

func createSpaceForSidebar(t *testing.T, th *TestHelper) *model.Channel {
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

func TestSpacesSidebarCategory(t *testing.T) {
	mainHelper.Parallel(t)

	getCategories := func(t *testing.T, th *TestHelper) *model.OrderedSidebarCategories {
		t.Helper()

		categories, appErr := th.App.GetSidebarCategoriesForTeamForUser(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
		require.Nil(t, appErr)
		return categories
	}

	// Each case starts with the space and an ordinary channel, which the user has not placed in any category.
	cases := []struct {
		name           string
		flag           bool
		arrange        func(t *testing.T, th *TestHelper, space *model.Channel)
		wantSpaces     func(space *model.Channel) []string
		wantChannels   func(space *model.Channel) []string
		wantInCustom   func(space *model.Channel) []string
		wantSpacesType bool
	}{
		{
			name:           "an unplaced space shows in Spaces and not in Channels",
			flag:           true,
			wantSpaces:     func(space *model.Channel) []string { return []string{space.Id} },
			wantChannels:   func(*model.Channel) []string { return nil },
			wantSpacesType: true,
		},
		{
			name: "a space that the user placed in Channels stays in Channels",
			flag: true,
			arrange: func(t *testing.T, th *TestHelper, space *model.Channel) {
				categories := getCategories(t, th)
				channels := categoryByType(t, categories, model.SidebarCategoryChannels)
				channels.Channels = append(channels.Channels, space.Id)
				_, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{channels})
				require.Nil(t, appErr)
			},
			wantSpaces:     func(*model.Channel) []string { return nil },
			wantChannels:   func(space *model.Channel) []string { return []string{space.Id} },
			wantSpacesType: true,
		},
		{
			name: "a space that the user placed in a custom category stays there",
			flag: true,
			arrange: func(t *testing.T, th *TestHelper, space *model.Channel) {
				_, appErr := th.App.CreateSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, &model.SidebarCategoryWithChannels{
					SidebarCategory: model.SidebarCategory{DisplayName: "custom"},
					Channels:        []string{space.Id},
				})
				require.Nil(t, appErr)
			},
			wantSpaces:     func(*model.Channel) []string { return nil },
			wantChannels:   func(*model.Channel) []string { return nil },
			wantInCustom:   func(space *model.Channel) []string { return []string{space.Id} },
			wantSpacesType: true,
		},
		{
			name: "a space from a deleted custom category lands in Spaces",
			flag: true,
			arrange: func(t *testing.T, th *TestHelper, space *model.Channel) {
				custom, appErr := th.App.CreateSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, &model.SidebarCategoryWithChannels{
					SidebarCategory: model.SidebarCategory{DisplayName: "custom"},
					Channels:        []string{space.Id},
				})
				require.Nil(t, appErr)
				require.Nil(t, th.App.DeleteSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, custom.Id))
			},
			wantSpaces:     func(space *model.Channel) []string { return []string{space.Id} },
			wantChannels:   func(*model.Channel) []string { return nil },
			wantSpacesType: true,
		},
		{
			name: "a space that the user moved into Spaces stays in Spaces",
			flag: true,
			arrange: func(t *testing.T, th *TestHelper, space *model.Channel) {
				categories := getCategories(t, th)
				spaces := categoryByType(t, categories, model.SidebarCategorySpaces)
				require.NotNil(t, spaces)
				spaces.Channels = []string{space.Id}
				_, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{spaces})
				require.Nil(t, appErr)
			},
			wantSpaces:     func(space *model.Channel) []string { return []string{space.Id} },
			wantChannels:   func(*model.Channel) []string { return nil },
			wantSpacesType: true,
		},
		{
			name:           "with Spaces off the Spaces category is not returned and the space stays in Channels",
			flag:           false,
			wantChannels:   func(space *model.Channel) []string { return []string{space.Id} },
			wantSpacesType: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			th := Setup(t).InitBasic(t)
			enableSpaces(th)
			space := createSpaceForSidebar(t, th)
			if tc.arrange != nil {
				tc.arrange(t, th, space)
			}
			setSpacesFlag(th, tc.flag)

			categories := getCategories(t, th)
			spaces := categoryByType(t, categories, model.SidebarCategorySpaces)
			channels := categoryByType(t, categories, model.SidebarCategoryChannels)
			require.NotNil(t, channels)

			if tc.wantSpacesType {
				require.NotNil(t, spaces)
				assert.ElementsMatch(t, tc.wantSpaces(space), spaces.Channels)
				assert.Contains(t, categories.Order, spaces.Id)
			} else {
				assert.Nil(t, spaces)
				assert.NotContains(t, categories.Order, model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id))
			}

			spaceChannels := []string{}
			for _, id := range channels.Channels {
				if id == space.Id {
					spaceChannels = append(spaceChannels, id)
				}
			}
			assert.ElementsMatch(t, tc.wantChannels(space), spaceChannels)

			if tc.wantInCustom != nil {
				custom := categoryByType(t, categories, model.SidebarCategoryCustom)
				require.NotNil(t, custom)
				assert.Equal(t, tc.wantInCustom(space), custom.Channels)
			}

			if tc.wantSpacesType {
				single, appErr := th.App.GetSidebarCategory(th.Context, spaces.Id)
				require.Nil(t, appErr)
				assert.ElementsMatch(t, tc.wantSpaces(space), single.Channels)

				singleChannels, appErr := th.App.GetSidebarCategory(th.Context, channels.Id)
				require.Nil(t, appErr)
				assert.Equal(t, channels.Channels, singleChannels.Channels)

				allCategories, appErr := th.App.GetSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
				require.Nil(t, appErr)
				assert.Equal(t, categories.Categories, allCategories.Categories)
			}
		})
	}

	t.Run("orphan spaces are appended to the Spaces category in the order of the sidebar", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		first := createSpaceForSidebar(t, th)
		second := createSpaceForSidebar(t, th)

		categories := getCategories(t, th)
		spaces := categoryByType(t, categories, model.SidebarCategorySpaces)
		require.NotNil(t, spaces)
		spaces.Channels = []string{second.Id}
		_, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{spaces})
		require.Nil(t, appErr)

		spaces = categoryByType(t, getCategories(t, th), model.SidebarCategorySpaces)
		require.NotNil(t, spaces)
		assert.Equal(t, []string{second.Id, first.Id}, spaces.Channels, "the placed space comes first and the unplaced one after it")
	})

	t.Run("the responses of an update leave the orphan spaces out of Channels", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)
		space := createSpaceForSidebar(t, th)

		categories := getCategories(t, th)
		channels := categoryByType(t, categories, model.SidebarCategoryChannels)
		spaces := categoryByType(t, categories, model.SidebarCategorySpaces)
		require.NotNil(t, spaces)

		// The user puts the space in Channels, and then takes it out of there again
		channels.Channels = append(channels.Channels, space.Id)
		updated, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{channels})
		require.Nil(t, appErr)
		require.Len(t, updated, 1)
		assert.Contains(t, updated[0].Channels, space.Id)

		channels.Channels = []string{}
		updated, appErr = th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{channels, spaces})
		require.Nil(t, appErr)
		require.Len(t, updated, 2)
		assert.NotContains(t, updated[0].Channels, space.Id)
		assert.Contains(t, updated[1].Channels, space.Id)
	})

	t.Run("a Spaces category that is missing is created when the categories are read", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		channelsID := categoryByType(t, getCategories(t, th), model.SidebarCategoryChannels).Id
		spacesID := model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id)

		removeSpacesCategory := func(t *testing.T) {
			t.Helper()
			_, err := th.SQLStore.GetMaster().Exec("DELETE FROM SidebarCategories WHERE Id = ?", spacesID)
			require.NoError(t, err)
		}

		readers := map[string]func(t *testing.T) []string{
			"the categories of the team": func(t *testing.T) []string {
				categories, appErr := th.App.GetSidebarCategoriesForTeamForUser(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
				require.Nil(t, appErr)
				require.NotNil(t, categoryByType(t, categories, model.SidebarCategorySpaces))
				return categories.Order
			},
			"all the categories": func(t *testing.T) []string {
				categories, appErr := th.App.GetSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
				require.Nil(t, appErr)
				require.NotNil(t, categoryByType(t, categories, model.SidebarCategorySpaces))
				return categories.Order
			},
			"the order": func(t *testing.T) []string {
				order, appErr := th.App.GetSidebarCategoryOrder(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
				require.Nil(t, appErr)
				return order
			},
		}

		for name, read := range readers {
			t.Run(name, func(t *testing.T) {
				removeSpacesCategory(t)

				order := read(t)
				require.Contains(t, order, spacesID)
				channelsIndex := slices.Index(order, channelsID)
				require.Positive(t, channelsIndex)
				assert.Equal(t, spacesID, order[channelsIndex-1], "right above Channels")

				stored, err := th.Store.Channel().GetSidebarCategoryOrder(th.BasicUser.Id, th.BasicTeam.Id)
				require.NoError(t, err)
				assert.Equal(t, order, stored)
			})
		}

		t.Run("many requests at the same time create it once", func(t *testing.T) {
			removeSpacesCategory(t)

			var wg sync.WaitGroup
			errs := make([]error, 10)
			for i := range errs {
				wg.Go(func() {
					categories, appErr := th.App.GetSidebarCategoriesForTeamForUser(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
					if appErr != nil {
						errs[i] = appErr
						return
					}
					if categoryByType(t, categories, model.SidebarCategorySpaces) == nil {
						errs[i] = assert.AnError
					}
				})
			}
			wg.Wait()
			for _, err := range errs {
				assert.NoError(t, err)
			}

			categories := getCategories(t, th)
			count := 0
			for _, category := range categories.Categories {
				if category.Type == model.SidebarCategorySpaces {
					count++
				}
			}
			assert.Equal(t, 1, count)
		})

		t.Run("with Spaces off it is not created", func(t *testing.T) {
			removeSpacesCategory(t)
			setSpacesFlag(th, false)
			defer enableSpaces(th)

			categories := getCategories(t, th)
			assert.Nil(t, categoryByType(t, categories, model.SidebarCategorySpaces))

			var count int
			require.NoError(t, th.SQLStore.GetMaster().Get(&count, "SELECT COUNT(*) FROM SidebarCategories WHERE Id = ?", spacesID))
			assert.Zero(t, count)
		})
	})

	t.Run("the Spaces category cannot be deleted", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		spaces := categoryByType(t, getCategories(t, th), model.SidebarCategorySpaces)
		require.NotNil(t, spaces)

		appErr := th.App.DeleteSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, spaces.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, 400, appErr.StatusCode)
	})

	t.Run("a new order without the Spaces category keeps it where it was", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSpaces(th)

		spacesID := model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id)
		order, appErr := th.App.GetSidebarCategoryOrder(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
		require.Nil(t, appErr)
		require.Contains(t, order, spacesID)

		var withoutSpaces []string
		for _, id := range order {
			if id != spacesID {
				withoutSpaces = append(withoutSpaces, id)
			}
		}
		// Favorites last, as an older client could move it
		reordered := append(append([]string{}, withoutSpaces[1:]...), withoutSpaces[0])

		require.Nil(t, th.App.UpdateSidebarCategoryOrder(th.Context, th.BasicUser.Id, th.BasicTeam.Id, reordered))

		got, appErr := th.App.GetSidebarCategoryOrder(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
		require.Nil(t, appErr)
		assert.Len(t, got, len(order))
		assert.Equal(t, slices.Index(got, withoutSpaces[0])+1, slices.Index(got, spacesID), "Spaces still follows Favorites")
	})
}

func TestSidebarCategoryEventsLeaveTheSpacesCategoryToClientsThatKnowIt(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	spacesID := model.SpacesCategoryId(th.BasicUser.Id, th.BasicTeam.Id)
	categories, appErr := th.App.GetSidebarCategoriesForTeamForUser(th.Context, th.BasicUser.Id, th.BasicTeam.Id)
	require.Nil(t, appErr)

	receive := func(t *testing.T, messages <-chan *model.WebSocketEvent) *model.WebSocketEvent {
		t.Helper()

		select {
		case event := <-messages:
			return event
		case <-time.After(10 * time.Second):
			require.Fail(t, "did not receive the event")
			return nil
		}
	}

	t.Run("the order", func(t *testing.T) {
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, th.BasicTeam.Id, []model.WebsocketEventType{model.WebsocketEventSidebarCategoryOrderUpdated})
		defer closeWS()

		require.Nil(t, th.App.UpdateSidebarCategoryOrder(th.Context, th.BasicUser.Id, th.BasicTeam.Id, slices.Clone(categories.Order)))

		data := receive(t, messages).GetData()
		assert.NotContains(t, data["order"], spacesID)
		assert.Len(t, data["order"], len(categories.Order)-1)
		assert.Contains(t, data["order_with_spaces"], spacesID)
		assert.Len(t, data["order_with_spaces"], len(categories.Order))
	})

	t.Run("the update of categories", func(t *testing.T) {
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, th.BasicTeam.Id, []model.WebsocketEventType{model.WebsocketEventSidebarCategoryUpdated})
		defer closeWS()

		_, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{
			categoryByType(t, categories, model.SidebarCategorySpaces),
			categoryByType(t, categories, model.SidebarCategoryChannels),
		})
		require.Nil(t, appErr)

		var sent []*model.SidebarCategoryWithChannels
		payload, ok := receive(t, messages).GetData()["updatedCategories"].(string)
		require.True(t, ok)
		require.NoError(t, json.Unmarshal([]byte(payload), &sent))
		require.Len(t, sent, 1)
		assert.Equal(t, model.SidebarCategoryChannels, sent[0].Type)
	})
}

// orphanLookupFailingStore lets the first calls of GetOrphanedSidebarChannelIDs through and fails the ones after.
type orphanLookupFailingStore struct {
	store.Store
	channel *orphanLookupFailingChannelStore
}

func (s *orphanLookupFailingStore) Channel() store.ChannelStore {
	return s.channel
}

type orphanLookupFailingChannelStore struct {
	store.ChannelStore
	succeed int
	calls   atomic.Int32
}

func (s *orphanLookupFailingChannelStore) GetOrphanedSidebarChannelIDs(userID, teamID string) ([]string, error) {
	if int(s.calls.Add(1)) > s.succeed {
		return nil, errors.New("replica down")
	}
	return s.ChannelStore.GetOrphanedSidebarChannelIDs(userID, teamID)
}

func TestUpdateSidebarCategoriesWhenTheOrphanSpaceLookupFailsAfterTheUpdate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	enableSpaces(th)
	createSpaceForSidebar(t, th)

	channel := th.CreateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, th.BasicUser, channel)

	muted, appErr := th.App.CreateSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, &model.SidebarCategoryWithChannels{
		SidebarCategory: model.SidebarCategory{DisplayName: "muted", Muted: true},
	})
	require.Nil(t, appErr)

	unmuted, appErr := th.App.CreateSidebarCategory(th.Context, th.BasicUser.Id, th.BasicTeam.Id, &model.SidebarCategoryWithChannels{
		SidebarCategory: model.SidebarCategory{DisplayName: "unmuted"},
		Channels:        []string{channel.Id},
	})
	require.Nil(t, appErr)

	original := th.App.Srv().Store()
	failing := &orphanLookupFailingStore{Store: original, channel: &orphanLookupFailingChannelStore{ChannelStore: original.Channel(), succeed: 1}}
	th.App.Srv().SetStore(failing)
	t.Cleanup(func() { th.App.Srv().SetStore(original) })

	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, th.BasicTeam.Id, []model.WebsocketEventType{model.WebsocketEventSidebarCategoryUpdated})
	defer closeWS()

	updated, appErr := th.App.UpdateSidebarCategories(th.Context, th.BasicUser.Id, th.BasicTeam.Id, []*model.SidebarCategoryWithChannels{
		{
			SidebarCategory: model.SidebarCategory{Id: muted.Id, DisplayName: muted.DisplayName, Muted: true},
			Channels:        []string{channel.Id},
		},
		{
			SidebarCategory: model.SidebarCategory{Id: unmuted.Id, DisplayName: unmuted.DisplayName},
			Channels:        []string{},
		},
	})
	require.Nil(t, appErr)
	require.EqualValues(t, 2, failing.channel.calls.Load(), "the lookup after the update ran and failed")

	var mutedCategory *model.SidebarCategoryWithChannels
	for _, category := range updated {
		if category.Id == muted.Id {
			mutedCategory = category
		}
	}
	require.NotNil(t, mutedCategory)
	assert.Equal(t, []string{channel.Id}, mutedCategory.Channels)

	member, appErr := th.App.GetChannelMember(th.Context, channel.Id, th.BasicUser.Id)
	require.Nil(t, appErr)
	assert.True(t, member.IsChannelMuted(), "the channel that moved into a muted category is muted")

	select {
	case event := <-messages:
		assert.Equal(t, model.WebsocketEventSidebarCategoryUpdated, event.EventType())
	case <-time.After(10 * time.Second):
		require.Fail(t, "did not receive the event")
	}
}

func TestWithSpacesCategoryInOrder(t *testing.T) {
	mainHelper.Parallel(t)

	const spaces = "spaces"

	cases := []struct {
		name     string
		order    []string
		existing []string
		want     []string
	}{
		{"the user has no Spaces category", []string{"a", "b"}, []string{"a", "b"}, []string{"a", "b"}},
		{"the order has it already", []string{"a", spaces, "b"}, []string{"a", "b", spaces}, []string{"a", spaces, "b"}},
		{"it goes after the category it followed", []string{"b", "c", "a"}, []string{"a", spaces, "b", "c"}, []string{"b", "c", "a", spaces}},
		{"it goes first when it was first", []string{"b", "a"}, []string{spaces, "a", "b"}, []string{spaces, "b", "a"}},
		{"it goes first when the category that it followed is gone", []string{"b"}, []string{"a", spaces, "b"}, []string{spaces, "b"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := append([]string{}, tc.order...)
			assert.Equal(t, tc.want, withSpacesCategoryInOrder(tc.order, tc.existing, spaces))
			assert.Equal(t, original, tc.order, "the order that was passed in is left alone")
		})
	}
}

func TestMoveOrphanSpaces(t *testing.T) {
	mainHelper.Parallel(t)

	type layout struct {
		favorites, spaces, channels, directMessages []string
	}

	cases := []struct {
		name       string
		orphans    []string
		categories int
		want       layout
	}{
		{
			name:       "moves the orphan spaces and keeps the order",
			orphans:    []string{"s1", "s2"},
			categories: 4,
			want:       layout{[]string{"fav"}, []string{"placed", "s1", "s2"}, []string{"explicit", "ch"}, []string{"dm"}},
		},
		{
			name:       "does nothing without orphan spaces",
			categories: 4,
			want:       layout{[]string{"fav"}, []string{"placed"}, []string{"explicit", "s1", "ch", "s2"}, []string{"dm"}},
		},
		{
			name:       "leaves Channels alone when the orphan spaces are not in it",
			orphans:    []string{"s3"},
			categories: 2,
			want:       layout{[]string{"fav"}, []string{"placed", "s3"}, []string{"explicit", "s1", "ch", "s2"}, []string{"dm"}},
		},
		{
			name:       "leaves a space that another category holds where it is",
			orphans:    []string{"fav", "s1"},
			categories: 4,
			want:       layout{[]string{"fav"}, []string{"placed", "s1"}, []string{"explicit", "ch", "s2"}, []string{"dm"}},
		},
		{
			name:       "does not list a space twice when Spaces holds it already",
			orphans:    []string{"placed", "s2"},
			categories: 4,
			want:       layout{[]string{"fav"}, []string{"placed", "s2"}, []string{"explicit", "s1", "ch"}, []string{"dm"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			categories := []*model.SidebarCategoryWithChannels{
				{SidebarCategory: model.SidebarCategory{Type: model.SidebarCategoryFavorites}, Channels: []string{"fav"}},
				{SidebarCategory: model.SidebarCategory{Type: model.SidebarCategorySpaces}, Channels: []string{"placed"}},
				{SidebarCategory: model.SidebarCategory{Type: model.SidebarCategoryChannels}, Channels: []string{"explicit", "s1", "ch", "s2"}},
				{SidebarCategory: model.SidebarCategory{Type: model.SidebarCategoryDirectMessages}, Channels: []string{"dm"}},
			}

			moveOrphanSpaces(categories[:tc.categories], tc.orphans)

			assert.Equal(t, tc.want, layout{categories[0].Channels, categories[1].Channels, categories[2].Channels, categories[3].Channels})
		})
	}
}
