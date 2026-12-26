// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSearchPageBounds(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		total, page, perPage int
		start, end           int
		hasNext              bool
	}{
		{"first page", 5, 0, 2, 0, 2, true},
		{"middle page", 5, 1, 2, 2, 4, true},
		{"last partial page", 5, 2, 2, 4, 5, false},
		{"page past the end", 5, 3, 2, 0, 0, false},
		{"exact last page", 4, 1, 2, 2, 4, false},
		{"one page holds everything", 5, 0, 10, 0, 5, false},
		{"empty list", 0, 0, 2, 0, 0, false},
		{"zero perPage", 5, 0, 0, 0, 0, false},
		{"negative perPage", 5, 0, -1, 0, 0, false},
		{"negative page", 5, -1, 2, 0, 0, false},
		{"page*perPage would overflow", 100, math.MaxInt, math.MaxInt, 0, 0, false},
		{"huge page", 100, math.MaxInt / 2, 3, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end, hasNext := searchPageBounds(tc.total, tc.page, tc.perPage)
			require.Equal(t, tc.start, start)
			require.Equal(t, tc.end, end)
			require.Equal(t, tc.hasNext, hasNext)
		})
	}
}

// addSearchItems adds a post and a file per channel to the scripted store, newest
// first, and returns their ids in that order.
func addSearchItems(f *searchFixture, th *TestHelper, channelIDs ...string) []string {
	now := model.GetMillis() - 1000
	ids := make([]string, 0, len(channelIDs))
	for i, channelID := range channelIDs {
		id := model.NewId()
		createAt := now - int64(i)
		f.store.posts.byID[id] = &model.Post{Id: id, ChannelId: channelID, UserId: th.BasicUser.Id, Message: "needle", CreateAt: createAt}
		f.store.files.byID[id] = &model.FileInfo{Id: id, ChannelId: channelID, CreatorId: th.BasicUser.Id, Name: "needle.txt", CreateAt: createAt}
		ids = append(ids, id)
	}
	return ids
}

// With channel access enforcement on, a database result is filtered once, then
// paged: every page is exact, no page repeats a row, and each request runs the
// store search once.
func TestSearchDatabaseResultsAreFilteredThenPaged(t *testing.T) {
	const perPage = 2

	h := setupChannelReadAccessTest(t)
	th := h.th
	deniedChannel := th.CreateChannel(t, th.BasicTeam)
	f := setupScriptedSearch(t, th, deniedChannel)

	allowed, denied := th.BasicChannel.Id, deniedChannel.Id
	ids := addSearchItems(f, th, allowed, denied, allowed, denied, allowed, allowed, denied, allowed, allowed)
	var want []string
	for _, id := range ids {
		if f.store.posts.byID[id].ChannelId == allowed {
			want = append(want, id)
		}
	}
	require.Len(t, want, 6)

	mockACS := h.mockACS(t)
	governed(mockACS)
	deniesChannel(mockACS, deniedChannel.Id)

	type result struct {
		order     []string
		hasNext   *bool
		truncated bool
	}
	searches := map[string]struct {
		search func(t *testing.T, page int) result
		calls  func() []int
	}{
		"posts": {
			search: func(t *testing.T, page int) result {
				res, _, appErr := th.App.SearchPostsForUser(h.rctx, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
				require.Nil(t, appErr)
				require.Len(t, res.Posts, len(res.Order), "the map holds exactly the page's posts")
				return result{res.Order, res.HasNext, res.Truncated}
			},
			calls: func() []int { return f.store.posts.calls },
		},
		"files": {
			search: func(t *testing.T, page int) result {
				res, _, appErr := th.App.SearchFilesInTeamForUser(h.rctx, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
				require.Nil(t, appErr)
				require.Len(t, res.FileInfos, len(res.Order), "the map holds exactly the page's files")
				return result{res.Order, res.HasNext, res.Truncated}
			},
			calls: func() []int { return f.store.files.calls },
		},
	}

	for name, s := range searches {
		t.Run(name, func(t *testing.T) {
			f.script(searchPage{ids: ids, truncated: true, unpaged: true})

			var union []string
			for page, wantHasNext := range []bool{true, true, false, false} {
				got := s.search(t, page)
				require.Equal(t, page+1, len(s.calls()), "each request runs the store search once")
				start := min(page*perPage, len(want))
				require.Equal(t, want[start:min(start+perPage, len(want))], got.order, "page %d", page)
				require.NotNil(t, got.hasNext, "page %d", page)
				require.Equal(t, wantHasNext, *got.hasNext, "page %d", page)
				require.True(t, got.truncated, "the store's Truncated is kept on page %d", page)
				union = append(union, got.order...)
			}
			require.Equal(t, want, union, "the pages hold every allowed result once, in order")
		})
	}
}

// The post history limit cuts the oldest matches out of a database result before it
// is paged, so the page that reaches the cut is the last one, and only it reports
// the cut.
func TestSearchDatabaseResultsPageUpToPostHistoryLimit(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScriptedSearch(t, th, th.BasicChannel)
	ids := addSearchItems(f, th, th.BasicChannel.Id, th.BasicChannel.Id, th.BasicChannel.Id, th.BasicChannel.Id, th.BasicChannel.Id)

	license := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
	license.Limits = &model.LicenseLimits{PostHistory: 1000}
	th.App.Srv().SetLicense(license)
	require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{
		Name:  model.SystemLastAccessiblePostTime,
		Value: strconv.FormatInt(f.store.posts.byID[ids[2]].CreateAt, 10),
	}))

	f.script(searchPage{ids: ids, unpaged: true})

	for page, want := range []struct {
		order       []string
		hasNext     bool
		reportsTime bool
	}{
		{ids[0:2], true, false},
		{ids[2:3], false, true},
		{[]string{}, false, true},
	} {
		results, _, appErr := th.App.SearchPostsForUser(th.Context, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, 2)
		require.Nil(t, appErr)
		require.Equal(t, want.order, results.Order, "page %d", page)
		require.NotNil(t, results.HasNext, "page %d", page)
		require.Equal(t, want.hasNext, *results.HasNext, "page %d", page)
		require.Equal(t, want.reportsTime, results.FirstInaccessiblePostTime > 0, "page %d", page)
	}
}
