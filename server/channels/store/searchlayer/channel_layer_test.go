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
