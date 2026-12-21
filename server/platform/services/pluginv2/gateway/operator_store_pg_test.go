// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestPGOperatorBundleStore_TwoCoreInstancesSameMonotonicRevisionAcrossRestart(t *testing.T) {
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx := context.Background()
	_, err = db.ExecContext(ctx, `TRUNCATE TABLE plugin_operator_desired_state`)
	require.NoError(t, err)

	coreA, err := NewPGOperatorBundleStore(db, t.TempDir())
	require.NoError(t, err)
	coreB, err := NewPGOperatorBundleStore(db, t.TempDir())
	require.NoError(t, err)

	p1, err := coreA.UpsertPlugin(ctx, DesiredPlugin{
		PluginID:          "com.example.sync",
		Version:           "1.0.0",
		Enabled:           true,
		PermissionsSHA256: "abc123",
		ConsentApproved:   true,
		DatabaseTier:      "none",
	}, []byte("bundle-bytes"))
	require.NoError(t, err)
	require.Positive(t, p1.Revision)

	listA, err := coreA.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	listB, err := coreB.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Equal(t, listA.Revision, listB.Revision, "two Core instances must return the exact same revision")
	require.Len(t, listB.Plugins, 1)

	// Simulate restart: brand-new store instance against the same DB.
	coreRestarted, err := NewPGOperatorBundleStore(db, t.TempDir())
	require.NoError(t, err)
	listAfterRestart, err := coreRestarted.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Equal(t, listA.Revision, listAfterRestart.Revision)

	// Subsequent mutation strictly grows revision.
	p2, err := coreRestarted.UpsertPlugin(ctx, DesiredPlugin{
		PluginID:          "com.example.sync",
		Version:           "1.1.0",
		Enabled:           true,
		PermissionsSHA256: "def456",
		ConsentApproved:   true,
		DatabaseTier:      "none",
	}, nil)
	require.NoError(t, err)
	require.Greater(t, p2.Revision, p1.Revision)

	// Delete also strictly grows revision.
	require.NoError(t, coreRestarted.DeletePlugin(ctx, "com.example.sync"))
	listAfterDel, err := coreA.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Greater(t, listAfterDel.Revision, p2.Revision)
	require.Empty(t, listAfterDel.Plugins)
}
