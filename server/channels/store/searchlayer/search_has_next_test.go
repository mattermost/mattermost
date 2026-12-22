// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package searchlayer_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/searchlayer"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine/mocks"
)

func TestSearchLayerReportsHasNext(t *testing.T) {
	userID := model.NewId()
	channel := &model.Channel{Id: model.NewId()}
	post := &model.Post{Id: model.NewId(), ChannelId: channel.Id}
	file := &model.FileInfo{Id: model.NewId(), ChannelId: channel.Id}

	setup := func(t *testing.T) (*searchlayer.SearchStore, *storemocks.PostStore, *storemocks.FileInfoStore, *mocks.SearchEngineInterface) {
		cfg := &model.Config{}
		cfg.SetDefaults()

		channelStore := &storemocks.ChannelStore{}
		channelStore.On("GetChannels", "", userID, mock.Anything).Return(model.ChannelList{channel}, nil)
		postStore := &storemocks.PostStore{}
		postStore.On("GetPostsByIds", []string{post.Id}).Return([]*model.Post{post}, nil).Maybe()
		fileStore := &storemocks.FileInfoStore{}
		fileStore.On("GetByIds", []string{file.Id}, false, true, false).Return([]*model.FileInfo{file}, nil).Maybe()
		baseStore := &storemocks.Store{}
		baseStore.On("Channel").Return(channelStore)
		baseStore.On("Post").Return(postStore)
		baseStore.On("Team").Return(&storemocks.TeamStore{})
		baseStore.On("User").Return(&storemocks.UserStore{})
		baseStore.On("FileInfo").Return(fileStore)

		es := &mocks.SearchEngineInterface{}
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsSearchEnabled").Return(true)
		es.On("GetName").Return("mock").Maybe()

		broker := searchengine.NewBroker(cfg)
		broker.ElasticsearchEngine = es
		return searchlayer.NewSearchLayer(baseStore, broker, cfg), postStore, fileStore, es
	}
	params := func() []*model.SearchParams { return []*model.SearchParams{{Terms: "x"}} }

	for _, hasNext := range []bool{true, false} {
		t.Run(fmt.Sprintf("posts: engine hasNext=%v is reported", hasNext), func(t *testing.T) {
			layer, _, _, es := setup(t)
			es.On("SearchPosts", model.ChannelList{channel}, mock.Anything, 1, 20).
				Return([]string{post.Id}, model.PostSearchMatches{}, hasNext, nil)

			results, err := layer.Post().SearchPostsForUser(request.TestContext(t), params(), userID, "", 1, 20)
			require.NoError(t, err)
			require.Equal(t, []string{post.Id}, results.Order)
			require.NotNil(t, results.HasNext)
			require.Equal(t, hasNext, *results.HasNext)
			require.False(t, results.Truncated, "engines never truncate")
		})

		t.Run(fmt.Sprintf("files: engine hasNext=%v is reported", hasNext), func(t *testing.T) {
			layer, _, _, es := setup(t)
			es.On("SearchFiles", model.ChannelList{channel}, mock.Anything, 1, 20).
				Return([]string{file.Id}, hasNext, nil)

			results, err := layer.FileInfo().Search(request.TestContext(t), params(), userID, "", 1, 20)
			require.NoError(t, err)
			require.Equal(t, []string{file.Id}, results.Order)
			require.NotNil(t, results.HasNext)
			require.Equal(t, hasNext, *results.HasNext)
			require.False(t, results.Truncated, "engines never truncate")
		})
	}

	t.Run("posts: an engine error falls back to the database result as is", func(t *testing.T) {
		layer, postStore, _, es := setup(t)
		es.On("SearchPosts", mock.Anything, mock.Anything, 0, 20).Return(nil, nil, false, &model.AppError{})
		dbList := model.NewPostList()
		dbList.HasNext = model.NewPointer(false)
		dbResults := model.MakePostSearchResults(dbList, nil)
		dbResults.Truncated = true
		postStore.On("SearchPostsForUser", mock.Anything, mock.Anything, userID, "", 0, 20).Return(dbResults, nil)

		results, err := layer.Post().SearchPostsForUser(request.TestContext(t), params(), userID, "", 0, 20)
		require.NoError(t, err)
		require.Same(t, dbResults, results)
	})

	t.Run("files: an engine error falls back to the database result as is", func(t *testing.T) {
		layer, _, fileStore, es := setup(t)
		es.On("SearchFiles", mock.Anything, mock.Anything, 0, 20).Return(nil, false, &model.AppError{})
		dbList := model.NewFileInfoList()
		dbList.HasNext = model.NewPointer(false)
		dbList.Truncated = true
		fileStore.On("Search", mock.Anything, mock.Anything, userID, "", 0, 20).Return(dbList, nil)

		results, err := layer.FileInfo().Search(request.TestContext(t), params(), userID, "", 0, 20)
		require.NoError(t, err)
		require.Same(t, dbList, results)
	})
}
