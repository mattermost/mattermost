// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	plugindriver "github.com/mattermost/mattermost/server/public/shared/driver"
	sqlutils "github.com/mattermost/mattermost/server/public/utils/sql"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

func TestConnCreateTimeout(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	*th.App.Config().SqlSettings.QueryTimeout = 0

	d := NewDriverImpl(th.Server)
	_, err := d.Conn(true)
	require.Error(t, err)
}

func TestShutdownPluginConns(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	d := NewDriverImpl(th.Server)
	_, err := d.ConnWithPluginID(true, "plugin1")
	require.NoError(t, err)
	_, err = d.ConnWithPluginID(true, "plugin2")
	require.NoError(t, err)
	_, err = d.ConnWithPluginID(true, "plugin1")
	require.NoError(t, err)

	require.Len(t, d.connMap, 3)
	d.ShutdownConns("plugin1")
	require.Len(t, d.connMap, 1)
	d.ShutdownConns("plugin2")
	require.Len(t, d.connMap, 0)
}

// TestPluginConnRecoversFromAbortedQuery covers a proxy or pooler (e.g.
// pgbouncer) answering a plugin's query with an error and closing the
// connection before sending ReadyForQuery. lib/pq v1.12.x leaves such a
// connection marked as busy while still reporting it valid, so without
// recovery every later query on it fails with "there is already a query being
// processed on this connection".
func TestPluginConnRecoversFromAbortedQuery(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	settings := th.App.Config().SqlSettings
	proxy := testlib.NewPostgresFaultProxy(t, *settings.DataSource)
	serverDB, err := sqlutils.SetupConnection(th.Server.Log(), "master", proxy.DataSource(), &settings, 1)
	require.NoError(t, err)
	t.Cleanup(func() { serverDB.Close() })

	d := NewDriverImpl(th.Server)
	d.getDB = func(bool) *sql.DB { return serverDB }

	pluginDB := sql.OpenDB(plugindriver.NewConnector(d, true))
	t.Cleanup(func() { pluginDB.Close() })
	pluginDB.SetMaxOpenConns(1)

	var n int
	require.NoError(t, pluginDB.QueryRow("SELECT $1::int", 1).Scan(&n))

	proxy.AbortNextParse()
	err = pluginDB.QueryRow("SELECT $1::int", 2).Scan(&n)
	require.ErrorContains(t, err, testlib.PostgresFaultProxyError)

	for i := range 3 {
		err = pluginDB.QueryRow("SELECT $1::int", i).Scan(&n)
		require.NoError(t, err, "query %d after the aborted query should succeed", i)
		assert.Equal(t, i, n)
	}
}

// TestPluginStatementsThroughPgBouncer covers prepared statements, which outlive a
// transaction and so need max_prepared_statements in PgBouncer's transaction mode.
func TestPluginStatementsThroughPgBouncer(t *testing.T) {
	testlib.PgBouncerDataSource(t, "", true)
	th := Setup(t)

	for _, binaryParameters := range []bool{true, false} {
		t.Run(fmt.Sprintf("binary_parameters=%t", binaryParameters), func(t *testing.T) {
			settings := th.App.Config().SqlSettings
			dataSource := testlib.PgBouncerDataSource(t, *settings.DataSource, binaryParameters)
			serverDB, err := sqlutils.SetupConnection(th.Server.Log(), "master", dataSource, &settings, 1)
			require.NoError(t, err)
			t.Cleanup(func() { serverDB.Close() })

			d := NewDriverImpl(th.Server)
			d.getDB = func(bool) *sql.DB { return serverDB }
			pluginDB := sql.OpenDB(plugindriver.NewConnector(d, true))
			t.Cleanup(func() { pluginDB.Close() })

			stmt, err := pluginDB.Prepare("SELECT $1::int")
			require.NoError(t, err)
			t.Cleanup(func() { stmt.Close() })

			var g errgroup.Group
			for i := range 10 {
				g.Go(func() error {
					for range 50 {
						var n int
						if err := stmt.QueryRow(i).Scan(&n); err != nil {
							return err
						}
						if n != i {
							return fmt.Errorf("got %d, want %d", n, i)
						}
					}
					return nil
				})
			}
			require.NoError(t, g.Wait())
		})
	}
}
