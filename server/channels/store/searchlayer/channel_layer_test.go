// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package searchlayer_test

import (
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

func TestChannelIndexingSkipsHiddenFromChannelList(t *testing.T) {
	setup := func(t *testing.T) (*searchlayer.SearchStore, *storemocks.ChannelStore, *mocks.SearchEngineInterface) {
		cfg := &model.Config{}
		cfg.SetDefaults()

		channelStore := &storemocks.ChannelStore{}
		baseStore := &storemocks.Store{}
		baseStore.On("Channel").Return(channelStore)
		baseStore.On("FileInfo").Return(&storemocks.FileInfoStore{})
		baseStore.On("Post").Return(&storemocks.PostStore{})
		baseStore.On("Team").Return(&storemocks.TeamStore{})
		baseStore.On("User").Return(&storemocks.UserStore{})

		es := &mocks.SearchEngineInterface{}
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsIndexingEnabled").Return(true).Maybe()
		es.On("IsIndexingSync").Return(true).Maybe()
		es.On("RefreshIndexes", mock.Anything).Return(nil).Maybe()
		es.On("GetName").Return("mock").Maybe()

		broker := searchengine.NewBroker(cfg)
		broker.ElasticsearchEngine = es

		return searchlayer.NewSearchLayer(baseStore, broker, cfg), channelStore, es
	}

	t.Run("does not index a hidden channel on save", func(t *testing.T) {
		layer, channelStore, es := setup(t)
		channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen, HiddenFromChannelList: true}
		channelStore.On("Save", mock.Anything, channel, int64(0)).Return(channel, nil)

		_, err := layer.Channel().Save(request.TestContext(t), channel, 0)
		require.NoError(t, err)

		es.AssertNotCalled(t, "IndexChannel", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("indexes a visible channel on save", func(t *testing.T) {
		layer, channelStore, es := setup(t)
		channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen}
		channelStore.On("Save", mock.Anything, channel, int64(0)).Return(channel, nil)
		channelStore.On("GetTeamMembersForChannel", mock.Anything, channel.Id).Return([]string{}, nil)
		es.On("IndexChannel", mock.Anything, channel, mock.Anything, mock.Anything).Return(nil)

		_, err := layer.Channel().Save(request.TestContext(t), channel, 0)
		require.NoError(t, err)

		es.AssertCalled(t, "IndexChannel", mock.Anything, channel, mock.Anything, mock.Anything)
	})
}
