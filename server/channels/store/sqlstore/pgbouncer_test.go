// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

// TestPgBouncerTransactionMode expects a PgBouncer with fewer server connections per
// database than pgBouncerClients, so that clients have to share them.
func TestPgBouncerTransactionMode(t *testing.T) {
	const pgBouncerClients = 10

	testlib.PgBouncerDataSource(t, "", true)
	settings := storetest.MakeSqlSettings(model.DatabaseDriverPostgres)
	t.Cleanup(func() { storetest.CleanupSqlSettings(settings) })

	pooled := *settings
	pooled.DataSource = new(testlib.PgBouncerDataSource(t, *settings.DataSource, true))

	logger := mlog.CreateConsoleTestLogger(t)
	ss, err := sqlstore.New(pooled, logger, nil)
	require.NoError(t, err, "migrations should run through the pooler")
	t.Cleanup(ss.Close)

	t.Run("clients share server connections", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		backends := map[int]bool{}
		for range pgBouncerClients {
			// Held open, so in session mode this would run out of server connections.
			conn, err := ss.GetMaster().DB().Conn(ctx)
			require.NoError(t, err)
			defer conn.Close()

			var pid int
			require.NoError(t, conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&pid))
			backends[pid] = true
		}
		assert.Less(t, len(backends), pgBouncerClients)
	})

	t.Run("concurrent store calls", func(t *testing.T) {
		rctx := request.TestContext(t)

		var g errgroup.Group
		for i := range pgBouncerClients {
			g.Go(func() error {
				for range 20 {
					if err := exerciseStore(rctx, ss); err != nil {
						return fmt.Errorf("client %d: %w", i, err)
					}
				}
				return nil
			})
		}
		require.NoError(t, g.Wait())
	})
}

func exerciseStore(rctx request.CTX, ss *sqlstore.SqlStore) error {
	user, err := ss.User().Save(rctx, &model.User{
		Username: model.NewUsername(),
		Email:    model.NewId() + "@example.com",
	})
	if err != nil {
		return fmt.Errorf("save user: %w", err)
	}

	post, err := ss.Post().Save(rctx, &model.Post{
		UserId:    user.Id,
		ChannelId: model.NewId(),
		Message:   "message",
		Props:     model.StringInterface{"key": "value"},
	})
	if err != nil {
		return fmt.Errorf("save post: %w", err)
	}
	if _, err = ss.Post().GetSingle(rctx, post.Id, false); err != nil {
		return fmt.Errorf("get post: %w", err)
	}

	job, err := ss.Job().Save(&model.Job{
		Id:       model.NewId(),
		Type:     model.JobTypeDataRetention,
		Status:   model.JobStatusPending,
		CreateAt: model.GetMillis(),
		Data:     model.StringMap{"key": "value"},
	})
	if err != nil {
		return fmt.Errorf("save job: %w", err)
	}
	got, err := ss.Job().Get(rctx, job.Id)
	if err != nil {
		return fmt.Errorf("get job: %w", err)
	}
	if got.Data["key"] != "value" {
		return fmt.Errorf("unexpected job data %v", got.Data)
	}
	return nil
}
