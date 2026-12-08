// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore_test

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	sqlutils "github.com/mattermost/mattermost/server/public/utils/sql"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

// TestConnRecoversFromAbortedQuery covers a proxy or pooler (e.g. pgbouncer)
// answering a query with an error and closing the connection before sending
// ReadyForQuery. lib/pq v1.12.x leaves such a connection marked as busy while
// still reporting it valid, so without recovery it stays in the pool and every
// later query on it fails with "there is already a query being processed on
// this connection".
func TestConnRecoversFromAbortedQuery(t *testing.T) {
	settings := storetest.PostgreSQLSettings()
	dataSource, err := url.Parse(*settings.DataSource)
	require.NoError(t, err)
	dataSource.Path = "postgres"

	proxy := testlib.NewPostgresFaultProxy(t, dataSource.String())
	db, err := sqlutils.SetupConnection(mlog.CreateConsoleTestLogger(t), "master", proxy.DataSource(), settings, 1)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)

	var n int
	require.NoError(t, db.QueryRow("SELECT $1::int", 1).Scan(&n))

	proxy.AbortNextParse()
	err = db.QueryRow("SELECT $1::int", 2).Scan(&n)
	require.ErrorContains(t, err, testlib.PostgresFaultProxyError)

	_, err = db.Exec("SELECT $1::int", 3)
	require.NoError(t, err, "exec after the aborted query should succeed")

	for i := range 3 {
		err = db.QueryRow("SELECT $1::int", i).Scan(&n)
		require.NoError(t, err, "query %d after the aborted query should succeed", i)
		assert.Equal(t, i, n)
	}
}
