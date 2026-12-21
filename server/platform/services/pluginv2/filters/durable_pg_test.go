// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestPGFilterPersistence_SurvivesRestart(t *testing.T) {
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()

	ctx := context.Background()
	_, err = db.ExecContext(ctx, `TRUNCATE TABLE plugin_hook_filters`)
	require.NoError(t, err)

	pg := NewPGFilterPersistence(db)
	storeA := NewFilterStore(100)
	rev, err := storeA.RegisterChannelGuard("com.example.guard", []string{"ch-1", "ch-2"})
	require.NoError(t, err)
	entry, ok := storeA.Entry("com.example.guard", "MessageWillBePosted")
	require.True(t, ok)
	require.NoError(t, pg.Save(ctx, entry))

	storeB := NewFilterStore(100)
	loaded, err := pg.LoadAll(ctx, storeB)
	require.NoError(t, err)
	require.Equal(t, 1, loaded)

	restored, ok := storeB.Entry("com.example.guard", "MessageWillBePosted")
	require.True(t, ok)
	require.Equal(t, rev, restored.Revision)
	require.True(t, restored.Matches(registry.FilterInput{ChannelID: "ch-1"}))
	require.False(t, restored.Matches(registry.FilterInput{ChannelID: "ch-3"}))

	require.NoError(t, pg.DeleteForPlugin(ctx, "com.example.guard"))
}
