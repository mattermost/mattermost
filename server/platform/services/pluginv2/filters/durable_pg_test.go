// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// newTestDB returns a database with only this package's table, so that packages can test in parallel.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := "filters_test_" + strings.ToLower(rand.Text())
	_, err = admin.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})

	migration, err := os.ReadFile("../../../../channels/db/migrations/postgres/000254_create_plugin_hook_filters.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db
}

func persistentStore(t *testing.T, db *sql.DB, enabled bool) *FilterStore {
	t.Helper()
	pg := NewPGFilterPersistence(db)
	store := NewFilterStore(0)
	require.NoError(t, pg.LoadAll(context.Background(), store, func(string) bool { return enabled }))
	store.SetPersistence(pg)
	return store
}

func TestPGFilterPersistence_SurvivesRestart(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	const plugin = "com.example.guard"

	before := persistentStore(t, db, true)
	before.RegisterStatic(HookFilterEntry{
		PluginID: plugin, HookName: guardHook, Privileged: true, IsAuthHook: true,
		Static: registry.StaticFilter{TeamIDs: []string{"team-1"}},
	})
	_, err := before.UpdateHookFilter(ctx, plugin, guardHook, 0, []string{"ch-1", "ch-2"}, FailClosed,
		&registry.StaticFilter{MessageContains: []string{"secret"}, PostTypes: []string{"custom"}}, nil)
	require.NoError(t, err)

	want, ok := before.Entry(plugin, guardHook)
	require.True(t, ok)
	got, ok := persistentStore(t, db, true).Entry(plugin, guardHook)
	require.True(t, ok)
	require.Equal(t, want, got)

	n, err := before.SuspendClosedFilters(ctx, plugin)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	after := persistentStore(t, db, true)
	got, ok = after.Entry(plugin, guardHook)
	require.True(t, ok)
	assert.True(t, got.Suspended)

	require.NoError(t, after.ResumeForPlugin(ctx, plugin))
	got, ok = persistentStore(t, db, false).Entry(plugin, guardHook)
	require.True(t, ok)
	assert.False(t, got.Suspended)
	assert.False(t, got.Active, "the filter of a disabled plugin must not block after a restart")

	require.NoError(t, after.DeleteForPlugin(ctx, plugin))
	_, ok = persistentStore(t, db, true).Entry(plugin, guardHook)
	assert.False(t, ok)
}

func TestPGFilterPersistence_ConcurrentChangesStoreTheLatest(t *testing.T) {
	db := newTestDB(t)
	store := persistentStore(t, db, true)

	var wg sync.WaitGroup
	for ch := range strings.SplitSeq("abcdefghij", "") {
		wg.Go(func() {
			_, err := store.RegisterChannelGuard("p", []string{ch})
			assert.NoError(t, err)
		})
	}
	wg.Go(func() {
		_, err := store.SuspendClosedFilters(context.Background(), "p")
		assert.NoError(t, err)
	})
	wg.Wait()

	want, ok := store.Entry("p", guardHook)
	require.True(t, ok)
	require.Len(t, want.DynamicIDs, 10)
	got, ok := persistentStore(t, db, true).Entry("p", guardHook)
	require.True(t, ok)
	require.Equal(t, want, got)
}

func TestPGFilterPersistence_OlderRevisionIsIgnored(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	pg := NewPGFilterPersistence(db)
	require.NoError(t, pg.Save(ctx, &HookFilterEntry{PluginID: "p", HookName: "h", Revision: 5, FailPolicy: FailClosed}))
	require.NoError(t, pg.Save(ctx, &HookFilterEntry{PluginID: "p", HookName: "h", Revision: 4, FailPolicy: FailOpen}))
	got, ok := persistentStore(t, db, true).Entry("p", "h")
	require.True(t, ok)
	assert.Equal(t, int64(5), got.Revision)
	assert.Equal(t, FailClosed, got.FailPolicy)
}

func TestPGFilterPersistence_UnreadableRowIsAnError(t *testing.T) {
	db := newTestDB(t)
	_, err := db.Exec(`INSERT INTO plugin_hook_filters (plugin_id, hook_name, channel_ids) VALUES ('p', 'h', '{"not":"a list"}')`)
	require.NoError(t, err)
	err = NewPGFilterPersistence(db).LoadAll(context.Background(), NewFilterStore(0), func(string) bool { return true })
	require.ErrorContains(t, err, "h filter of p")
}

type failingPersistence struct{}

func (failingPersistence) Save(context.Context, *HookFilterEntry) error { return errors.New("db down") }
func (failingPersistence) DeleteForPlugin(context.Context, string) error {
	return errors.New("db down")
}

func TestFilterStore_ReportsFailedSaves(t *testing.T) {
	store := NewFilterStore(0)
	store.SetPersistence(failingPersistence{})
	_, err := store.RegisterChannelGuard("p", []string{"ch"})
	require.ErrorContains(t, err, "db down")
	n, err := store.SuspendClosedFilters(context.Background(), "p")
	require.ErrorContains(t, err, "db down")
	assert.Equal(t, 1, n, "the suspension applies here even if it cannot be saved")
}
