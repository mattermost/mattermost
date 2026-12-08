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

func TestChannelUpdatePrivacyReindexes(t *testing.T) {
	logger := mlog.CreateTestLogger(t)
	driverName := cmp.Or(os.Getenv("MM_SQLSETTINGS_DRIVERNAME"), model.DatabaseDriverPostgres)
	settings := storetest.MakeSqlSettings(driverName)
	sqlStore, err := sqlstore.New(*settings, logger, nil, sqlstore.DisableMorphLogging())
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlStore.Close()
		storetest.CleanupSqlSettings(settings)
	})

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
		Name:        "archived-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
	}, -1)
	require.NoError(t, err)
	require.NoError(t, layer.Channel().Delete(channel.Id, model.GetMillis()))

	channel, err = layer.Channel().Get(channel.Id, false)
	require.NoError(t, err)
	channel.Type = model.ChannelTypePrivate
	_, err = layer.Channel().UpdatePrivacy(rctx, channel)
	require.NoError(t, err)

	es.AssertCalled(t, "IndexChannel", mock.Anything, mock.MatchedBy(func(c *model.Channel) bool {
		return c.Id == channel.Id && c.Type == model.ChannelTypePrivate
	}), mock.Anything, mock.Anything)
	es.AssertCalled(t, "UpdatePostsChannelTypeByChannelId", mock.Anything, channel.Id, string(model.ChannelTypePrivate))
}
