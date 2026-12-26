// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// searchPage is one page a scripted search store serves.
type searchPage struct {
	ids       []string
	hasNext   *bool
	truncated bool
	// unpaged makes the page the store's whole result, served for every page
	// number and marked unpaged, as the database store does.
	unpaged bool
}

// scriptedPage returns the page a scripted store serves for page, and false past
// the last one.
func scriptedPage(pages []searchPage, page int) (searchPage, bool) {
	if len(pages) > 0 && pages[0].unpaged {
		return pages[0], true
	}
	if page >= len(pages) {
		return searchPage{}, false
	}
	return pages[page], true
}

// scriptedSearchStore serves fixed search pages, so a test controls the HasNext and
// Truncated each store page reports.
type scriptedSearchStore struct {
	store.Store
	posts *scriptedPostSearchStore
	files *scriptedFileSearchStore
}

func (s *scriptedSearchStore) Post() store.PostStore         { return s.posts }
func (s *scriptedSearchStore) FileInfo() store.FileInfoStore { return s.files }

type scriptedPostSearchStore struct {
	store.PostStore
	byID  map[string]*model.Post
	pages []searchPage
	calls []int
}

func (s *scriptedPostSearchStore) SearchPostsForUser(_ request.CTX, _ []*model.SearchParams, _, _ string, page, _ int) (*model.PostSearchResults, error) {
	s.calls = append(s.calls, page)
	list := model.NewPostList()
	results := model.MakePostSearchResults(list, nil)
	scripted, ok := scriptedPage(s.pages, page)
	if !ok {
		list.HasNext = model.NewPointer(false)
		return results, nil
	}
	for _, id := range scripted.ids {
		list.AddPost(s.byID[id].Clone())
		list.AddOrder(id)
	}
	list.HasNext = scripted.hasNext
	results.Truncated = scripted.truncated
	if scripted.unpaged {
		list.MarkUnpaged()
	}
	return results, nil
}

type scriptedFileSearchStore struct {
	store.FileInfoStore
	byID  map[string]*model.FileInfo
	pages []searchPage
	calls []int
}

func (s *scriptedFileSearchStore) Search(_ request.CTX, _ []*model.SearchParams, _, _ string, page, _ int) (*model.FileInfoList, error) {
	s.calls = append(s.calls, page)
	list := model.NewFileInfoList()
	scripted, ok := scriptedPage(s.pages, page)
	if !ok {
		list.HasNext = model.NewPointer(false)
		return list, nil
	}
	for _, id := range scripted.ids {
		info := *s.byID[id]
		list.AddFileInfo(&info)
		list.AddOrder(id)
	}
	list.HasNext = scripted.hasNext
	list.Truncated = scripted.truncated
	if scripted.unpaged {
		list.MarkUnpaged()
	}
	return list, nil
}

// searchFixture holds two allowed and one denied item of each kind, in-memory only:
// the scripted store serves them, and the filters look up only their channels.
type searchFixture struct {
	store                    *scriptedSearchStore
	allowed1, allowed2, deny string
}

func setupScriptedSearch(t *testing.T, th *TestHelper, deniedChannel *model.Channel) *searchFixture {
	t.Helper()

	f := &searchFixture{allowed1: model.NewId(), allowed2: model.NewId(), deny: model.NewId()}
	now := model.GetMillis()
	posts := map[string]*model.Post{}
	files := map[string]*model.FileInfo{}
	for i, item := range []struct {
		id        string
		channelID string
	}{
		{f.allowed1, th.BasicChannel.Id},
		{f.deny, deniedChannel.Id},
		{f.allowed2, th.BasicChannel.Id},
	} {
		createAt := now - int64(i)
		posts[item.id] = &model.Post{Id: item.id, ChannelId: item.channelID, UserId: th.BasicUser.Id, Message: "needle", CreateAt: createAt}
		files[item.id] = &model.FileInfo{Id: item.id, ChannelId: item.channelID, CreatorId: th.BasicUser.Id, Name: "needle.txt", CreateAt: createAt}
	}

	original := th.App.Srv().Store()
	f.store = &scriptedSearchStore{
		Store: original,
		posts: &scriptedPostSearchStore{PostStore: original.Post(), byID: posts},
		files: &scriptedFileSearchStore{FileInfoStore: original.FileInfo(), byID: files},
	}
	th.App.Srv().SetStore(f.store)
	t.Cleanup(func() { th.App.Srv().SetStore(original) })
	return f
}

func (f *searchFixture) script(pages ...searchPage) {
	f.store.posts.pages = pages
	f.store.files.pages = pages
	f.store.posts.calls = nil
	f.store.files.calls = nil
}

func TestSearchCarriesHasNextAndTruncatedWithoutTopUp(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScriptedSearch(t, th, th.BasicChannel)

	f.script(searchPage{ids: []string{f.allowed1}, hasNext: model.NewPointer(true), truncated: true})

	posts, _, appErr := th.App.SearchPostsForUser(th.Context, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, 2)
	require.Nil(t, appErr)
	require.Equal(t, []string{f.allowed1}, posts.Order)
	require.NotNil(t, posts.HasNext)
	require.True(t, *posts.HasNext, "the filters must keep the store's HasNext")
	require.True(t, posts.Truncated, "the filters must keep the store's Truncated")
	require.Equal(t, []int{0}, f.store.posts.calls, "without channel access enforcement there is no top-up")

	files, _, appErr := th.App.SearchFilesInTeamForUser(th.Context, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, 2)
	require.Nil(t, appErr)
	require.Equal(t, []string{f.allowed1}, files.Order)
	require.NotNil(t, files.HasNext)
	require.True(t, *files.HasNext)
	require.True(t, files.Truncated)
}

func TestSearchTopUpReportsHasNextAndTruncated(t *testing.T) {
	const perPage = 2

	h := setupChannelReadAccessTest(t)
	th := h.th
	deniedChannel := th.CreateChannel(t, th.BasicTeam)
	f := setupScriptedSearch(t, th, deniedChannel)

	mockACS := h.mockACS(t)
	governed(mockACS)
	deniesChannel(mockACS, deniedChannel.Id)

	type result struct {
		order     []string
		hasNext   *bool
		truncated bool
		calls     []int
	}
	searchPosts := func(t *testing.T) result {
		t.Helper()
		res, _, appErr := th.App.SearchPostsForUser(h.rctx, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, perPage)
		require.Nil(t, appErr)
		return result{res.Order, res.HasNext, res.Truncated, f.store.posts.calls}
	}
	searchFiles := func(t *testing.T) result {
		t.Helper()
		res, _, appErr := th.App.SearchFilesInTeamForUser(h.rctx, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, perPage)
		require.Nil(t, appErr)
		return result{res.Order, res.HasNext, res.Truncated, f.store.files.calls}
	}

	for name, search := range map[string]func(t *testing.T) result{"posts": searchPosts, "files": searchFiles} {
		t.Run(name, func(t *testing.T) {
			t.Run("HasNext and Truncated describe the pages the top-up fetched", func(t *testing.T) {
				f.script(
					searchPage{ids: []string{f.allowed1, f.deny}, hasNext: model.NewPointer(true)},
					searchPage{ids: []string{f.allowed2}, hasNext: model.NewPointer(false), truncated: true},
				)
				got := search(t)
				require.Equal(t, []string{f.allowed1, f.allowed2}, got.order)
				require.Equal(t, []int{0, 1}, got.calls)
				require.NotNil(t, got.hasNext)
				require.False(t, *got.hasNext, "HasNext must describe the last page fetched")
				require.True(t, got.truncated, "a truncated page fetched during the top-up must mark the result")
			})

			t.Run("a reported HasNext keeps the top-up going past a short raw page", func(t *testing.T) {
				f.script(
					searchPage{ids: []string{f.allowed1}, hasNext: model.NewPointer(true)},
					searchPage{ids: []string{f.allowed2}, hasNext: model.NewPointer(false)},
				)
				got := search(t)
				require.Equal(t, []string{f.allowed1, f.allowed2}, got.order)
				require.Equal(t, []int{0, 1}, got.calls)
			})

			t.Run("a database fallback during the top-up ends it", func(t *testing.T) {
				f.script(
					searchPage{ids: []string{f.allowed1, f.deny}, hasNext: model.NewPointer(true)},
					searchPage{ids: []string{f.allowed2, f.allowed1}, unpaged: true},
				)
				got := search(t)
				require.Equal(t, []string{f.allowed1}, got.order, "the database's order doesn't continue the engine page")
				require.Equal(t, []int{0, 1}, got.calls)
				require.NotNil(t, got.hasNext)
				require.False(t, *got.hasNext)
			})

			t.Run("a reported end stops the top-up after a full raw page", func(t *testing.T) {
				f.script(
					searchPage{ids: []string{f.allowed1, f.deny}, hasNext: model.NewPointer(false), truncated: true},
					searchPage{ids: []string{f.allowed2}, hasNext: model.NewPointer(false)},
				)
				got := search(t)
				require.Equal(t, []string{f.allowed1}, got.order)
				require.Equal(t, []int{0}, got.calls)
				require.NotNil(t, got.hasNext)
				require.False(t, *got.hasNext)
				require.True(t, got.truncated)
			})
		})
	}
}

// Search runs newest first, so once the post history limit cuts into a page every
// later page is past it, and HasNext must say so even when the store has more.
func TestSearchPostsHasNoNextPagePastPostHistoryLimit(t *testing.T) {
	th := Setup(t).InitBasic(t)
	f := setupScriptedSearch(t, th, th.BasicChannel)

	license := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
	license.Limits = &model.LicenseLimits{PostHistory: 1000}
	th.App.Srv().SetLicense(license)
	lastAccessible := f.store.posts.byID[f.allowed1].CreateAt
	require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{
		Name:  model.SystemLastAccessiblePostTime,
		Value: strconv.FormatInt(lastAccessible, 10),
	}))

	f.script(searchPage{ids: []string{f.allowed1, f.allowed2}, hasNext: model.NewPointer(true)})

	results, _, appErr := th.App.SearchPostsForUser(th.Context, "needle", th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, 2)
	require.Nil(t, appErr)
	require.Equal(t, []string{f.allowed1}, results.Order, "the post past the history limit is left out")
	require.NotZero(t, results.FirstInaccessiblePostTime)
	require.NotNil(t, results.HasNext)
	require.False(t, *results.HasNext, "every later page is past the history limit")
}
