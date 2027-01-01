// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package searchlayer_test

import (
	"cmp"
	"os"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/searchlayer"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine/mocks"
)

func TestChannelUpdateArchivedPrivacyReindexes(t *testing.T) {
	driverName := cmp.Or(os.Getenv("MM_SQLSETTINGS_DRIVERNAME"), model.DatabaseDriverPostgres)
	settings := storetest.MakeSqlSettings(driverName)
	t.Cleanup(func() { storetest.CleanupSqlSettings(settings) })
	sqlStore, err := sqlstore.New(*settings, mlog.CreateTestLogger(t), nil, sqlstore.DisableMorphLogging())
	require.NoError(t, err)
	t.Cleanup(sqlStore.Close)

	cfg := &model.Config{}
	cfg.SetDefaults()

	es := &mocks.SearchEngineInterface{}
	es.On("IsActive").Return(true)
	es.On("IsHealthy").Return(true)
	es.On("IsIndexingEnabled").Return(true)
	es.On("IsIndexingSync").Return(true)
	es.On("RefreshIndexes", mock.Anything).Return(nil)
	es.On("GetName").Return("mock").Maybe()
	es.On("IndexChannel", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	es.On("UpdatePostsChannelTypeByChannelId", mock.Anything, mock.Anything, mock.Anything).Return(nil)

	broker := searchengine.NewBroker(cfg)
	broker.ElasticsearchEngine = es
	layer := searchlayer.NewSearchLayer(&testlib.TestStore{Store: sqlStore}, broker, cfg)

	rctx := request.TestContext(t)
	channel, err := layer.Channel().Save(rctx, &model.Channel{
		TeamId:      model.NewId(),
		DisplayName: "Archived",
		Name:        model.NewId(),
		Type:        model.ChannelTypeOpen,
	}, -1)
	require.NoError(t, err)
	require.NoError(t, layer.Channel().Delete(channel.Id, model.GetMillis()))

	channel.Type = model.ChannelTypePrivate
	_, err = layer.Channel().UpdateArchivedPrivacy(rctx, channel)
	require.NoError(t, err)

	es.AssertCalled(t, "IndexChannel", mock.Anything, mock.MatchedBy(func(indexed *model.Channel) bool {
		return indexed.Id == channel.Id && indexed.Type == model.ChannelTypePrivate && indexed.DeleteAt != 0
	}), mock.Anything, mock.Anything)
	es.AssertCalled(t, "UpdatePostsChannelTypeByChannelId", mock.Anything, channel.Id, string(model.ChannelTypePrivate))
}

func setupHiddenChannelSearchLayer(t *testing.T) (*searchlayer.SearchStore, *storemocks.ChannelStore, *mocks.SearchEngineInterface) {
	t.Helper()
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
	es.On("IsSearchEnabled").Return(true).Maybe()
	es.On("IsIndexingSync").Return(true).Maybe()
	es.On("RefreshIndexes", mock.Anything).Return(nil).Maybe()
	es.On("GetName").Return("mock").Maybe()

	broker := searchengine.NewBroker(cfg)
	broker.ElasticsearchEngine = es

	return searchlayer.NewSearchLayer(baseStore, broker, cfg), channelStore, es
}

func TestChannelIndexingIncludesHiddenFromChannelList(t *testing.T) {
	layer, channelStore, es := setupHiddenChannelSearchLayer(t)
	channel := &model.Channel{Id: model.NewId(), TeamId: model.NewId(), Type: model.ChannelTypeOpen, HiddenFromChannelList: true}
	channelStore.On("Save", mock.Anything, channel, int64(0)).Return(channel, nil)
	channelStore.On("GetTeamMembersForChannel", mock.Anything, channel.Id).Return([]string{}, nil)
	es.On("IndexChannel", mock.Anything, channel, mock.Anything, mock.Anything).Return(nil)

	_, err := layer.Channel().Save(request.TestContext(t), channel, 0)
	require.NoError(t, err)

	es.AssertCalled(t, "IndexChannel", mock.Anything, channel, mock.Anything, mock.Anything)
}

func TestEngineAutocompleteDropsHiddenChannels(t *testing.T) {
	teamID := model.NewId()
	userID := model.NewId()
	visible := &model.Channel{Id: model.NewId(), TeamId: teamID, Type: model.ChannelTypeOpen}
	hidden := &model.Channel{Id: model.NewId(), TeamId: teamID, Type: model.ChannelTypeOpen, HiddenFromChannelList: true}
	ids := []string{visible.Id, hidden.Id}

	t.Run("in team", func(t *testing.T) {
		layer, channelStore, es := setupHiddenChannelSearchLayer(t)
		es.On("IsAutocompletionEnabled").Return(true)
		es.On("SearchChannels", teamID, userID, "term", false, false).Return(ids, nil)
		channelStore.On("GetChannelsByIds", ids, false).Return([]*model.Channel{visible, hidden}, nil)

		channels, err := layer.Channel().AutocompleteInTeam(request.TestContext(t), teamID, userID, "term", false, false)
		require.NoError(t, err)
		require.Len(t, channels, 1)
		require.Equal(t, visible.Id, channels[0].Id)
	})

	t.Run("all teams", func(t *testing.T) {
		layer, channelStore, es := setupHiddenChannelSearchLayer(t)
		es.On("IsAutocompletionEnabled").Return(true)
		es.On("SearchChannels", "", userID, "term", false, false).Return(ids, nil)
		channelStore.On("GetChannelsWithTeamDataByIds", ids, false).Return([]*model.ChannelWithTeamData{{Channel: *visible}, {Channel: *hidden}}, nil)

		channels, err := layer.Channel().Autocomplete(request.TestContext(t), userID, "term", false, false)
		require.NoError(t, err)
		require.Len(t, channels, 1)
		require.Equal(t, visible.Id, channels[0].Id)
	})
}

func TestContentSearchIncludesHiddenChannels(t *testing.T) {
	teamID := model.NewId()
	userID := model.NewId()
	includesHidden := mock.MatchedBy(func(opts *model.ChannelSearchOpts) bool { return opts.IncludeHidden })
	params := []*model.SearchParams{{Terms: "term"}}

	t.Run("post search", func(t *testing.T) {
		layer, channelStore, es := setupHiddenChannelSearchLayer(t)
		channelStore.On("GetChannels", teamID, userID, includesHidden).Return(model.ChannelList{}, nil)
		es.On("SearchPosts", model.ChannelList{}, params, 0, 20).Return([]string{}, model.PostSearchMatches{}, nil)

		_, err := layer.Post().SearchPostsForUser(request.TestContext(t), params, userID, teamID, 0, 20)
		require.NoError(t, err)

		channelStore.AssertExpectations(t)
	})

	t.Run("file search", func(t *testing.T) {
		layer, channelStore, es := setupHiddenChannelSearchLayer(t)
		channelStore.On("GetChannels", teamID, userID, includesHidden).Return(model.ChannelList{}, nil)
		es.On("SearchFiles", model.ChannelList{}, params, 0, 20).Return([]string{}, nil)

		_, err := layer.FileInfo().Search(request.TestContext(t), params, userID, teamID, 0, 20)
		require.NoError(t, err)

		channelStore.AssertExpectations(t)
	})
}
