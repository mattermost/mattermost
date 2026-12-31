// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

func TestSessionStore(t *testing.T) {
	StoreTest(t, storetest.TestSessionStore)
}

func TestSaveWithinLimitCountsOnMaster(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping test in short mode")
	}

	logger := mlog.CreateTestLogger(t)
	rctx := request.EmptyContext(logger)

	masterSettings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}
	defer storetest.CleanupSqlSettings(masterSettings)

	replicaSettings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	if err != nil {
		t.Skip(err)
	}
	defer storetest.CleanupSqlSettings(replicaSettings)

	replicaStore, err := New(*replicaSettings, logger, nil)
	require.NoError(t, err)
	replicaStore.Close()

	masterSettings.DataSourceReplicas = []string{*replicaSettings.DataSource}

	ss, err := New(*masterSettings, logger, nil)
	require.NoError(t, err)
	defer ss.Close()

	ss.UpdateLicense(&model.License{})
	require.NotSame(t, ss.GetMaster(), ss.GetReplica())

	userID := model.NewId()
	saved, err := ss.Session().Save(rctx, &model.Session{
		UserId:    userID,
		ExpiresAt: model.GetMillis() + int64(time.Hour/time.Millisecond),
	})
	require.NoError(t, err)

	var replicaCount int
	require.NoError(t, ss.GetReplica().Get(&replicaCount, "SELECT COUNT(*) FROM Sessions"))
	require.Zero(t, replicaCount)

	_, ended, err := ss.Session().SaveWithinLimit(rctx, &model.Session{UserId: userID, ExpiresAt: saved.ExpiresAt}, 1, false)
	require.NoError(t, err)
	require.Len(t, ended, 1)
	require.Equal(t, saved.Id, ended[0].Id)
}
