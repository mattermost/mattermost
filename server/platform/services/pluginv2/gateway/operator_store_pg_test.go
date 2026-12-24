// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	schema := "operator_test_" + strings.ToLower(rand.Text())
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

	migration, err := os.ReadFile("../../../../channels/db/migrations/postgres/000255_create_plugin_operator_desired_state.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db
}

func TestOperatorBundleStoreConformance(t *testing.T) {
	stores := map[string]func(t *testing.T, bundleDir string) OperatorBundleStore{
		"local": func(t *testing.T, bundleDir string) OperatorBundleStore {
			s, err := NewLocalOperatorBundleStore(bundleDir)
			require.NoError(t, err)
			return s
		},
		"postgres": func(t *testing.T, bundleDir string) OperatorBundleStore {
			s, err := NewPGOperatorBundleStore(newTestDB(t), bundleDir)
			require.NoError(t, err)
			return s
		},
	}
	for name, newStore := range stores {
		for _, onDisk := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				dir := ""
				if onDisk {
					dir = t.TempDir()
				}
				testOperatorBundleStore(t, newStore(t, dir))
			})
		}
	}
}

func testOperatorBundleStore(t *testing.T, store OperatorBundleStore) {
	ctx := context.Background()
	bundle := []byte("bundle-bytes")
	sum := sha256.Sum256(bundle)
	sha := hex.EncodeToString(sum[:])

	for name, p := range map[string]DesiredPlugin{
		"empty ID":                {},
		"path in ID":              {PluginID: "../evil"},
		"bad hash":                {PluginID: "com.example.a", BundleSHA256: "abc"},
		"unknown database access": {PluginID: "com.example.a", DatabaseAccess: "privileged"},
		"unknown runtime":         {PluginID: "com.example.a", Runtime: "wasm"},
		"unknown source":          {PluginID: "com.example.a", Source: "ftp"},
		"negative replicas":       {PluginID: "com.example.a", Replicas: -1},
	} {
		_, err := store.UpsertPlugin(ctx, p, nil)
		assert.ErrorIs(t, err, ErrInvalidInput, name)
	}
	_, err := store.UpsertPlugin(ctx, DesiredPlugin{PluginID: "com.example.a", BundleSHA256: strings.Repeat("0", 64)}, bundle)
	require.ErrorIs(t, err, ErrBundleMismatch)

	empty, err := store.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Empty(t, empty.Plugins)
	require.Zero(t, empty.Revision)

	first, err := store.UpsertPlugin(ctx, DesiredPlugin{
		PluginID: "com.example.a", Version: "1.0.0", Enabled: true, ConsentApproved: true,
		ProtocolVersion: 2, DatabaseAccess: "all_tables", Replicas: 2, MaxReplicas: 4,
		Hooks: []string{"OnSAMLLogin"}, HookFailPolicies: map[string]string{"OnSAMLLogin": "fail_open"},
		EgressHosts: []string{"*.example.org", "api.example.com"}, CoreMetrics: true,
	}, bundle)
	require.NoError(t, err)
	assert.Equal(t, sha, first.BundleSHA256)
	assert.Equal(t, SourceBundle, first.Source)
	assert.Equal(t, "native", first.Runtime)
	assert.Equal(t, OperatorBundlesPathPrefix+"com.example.a/"+sha, first.BundleURL)

	list, err := store.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	assert.Equal(t, first.Revision, list.Revision)
	require.Equal(t, []DesiredPlugin{first}, list.Plugins)

	for _, revision := range []int64{0, first.Revision - 1, first.Revision + 1} {
		_, err = store.UpsertPlugin(ctx, DesiredPlugin{PluginID: "com.example.a", Version: "0.9.0", Revision: revision}, nil)
		require.ErrorIs(t, err, ErrDesiredPluginChanged)
	}
	_, err = store.UpsertPlugin(ctx, DesiredPlugin{PluginID: "com.example.new", Revision: first.Revision}, nil)
	require.ErrorIs(t, err, ErrDesiredPluginChanged, "a removed plugin must not come back")
	first, err = store.UpsertPlugin(ctx, first, nil)
	require.NoError(t, err)
	list, err = store.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Equal(t, []DesiredPlugin{first}, list.Plugins)

	rc, size, err := store.OpenBundle(ctx, "com.example.a", sha)
	require.NoError(t, err)
	got, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, bundle, got)
	assert.Equal(t, int64(len(bundle)), size)
	_, _, err = store.OpenBundle(ctx, "com.example.a", strings.Repeat("0", 64))
	require.ErrorIs(t, err, ErrBundleNotFound)

	type result struct {
		resp    DesiredPluginsResponse
		changed bool
		err     error
	}
	done := make(chan result, 1)
	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	go func() {
		var r result
		r.resp, r.changed, r.err = store.WaitForRevision(waitCtx, first.Revision)
		done <- r
	}()
	require.NoError(t, store.DeletePlugin(ctx, "com.example.a"))
	res := <-done
	require.NoError(t, res.err)
	assert.True(t, res.changed, "a watcher must notice a deletion")
	assert.Empty(t, res.resp.Plugins)
	assert.Greater(t, res.resp.Revision, first.Revision)

	require.NoError(t, store.DeletePlugin(ctx, "com.example.a"))
	list, err = store.ListDesiredPlugins(ctx)
	require.NoError(t, err)
	assert.Equal(t, res.resp.Revision, list.Revision, "deleting nothing is no change")
}

func TestPGOperatorBundleStore_ReplicasShareOneRevision(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	newStore := func() *PGOperatorBundleStore {
		s, err := NewPGOperatorBundleStore(db, t.TempDir())
		require.NoError(t, err)
		return s
	}
	a, b := newStore(), newStore()
	p, err := a.UpsertPlugin(ctx, DesiredPlugin{PluginID: "com.example.sync"}, nil)
	require.NoError(t, err)
	var list DesiredPluginsResponse
	for _, s := range []*PGOperatorBundleStore{a, b, newStore()} {
		list, err = s.ListDesiredPlugins(ctx)
		require.NoError(t, err)
		require.Equal(t, p.Revision, list.Revision)
	}

	require.NoError(t, b.DeletePlugin(ctx, "com.example.sync"))
	list, err = newStore().ListDesiredPlugins(ctx)
	require.NoError(t, err)
	require.Greater(t, list.Revision, p.Revision, "the revision must not go back after a restart")
}

// A watcher asks only for changes after the revision it saw. A list that shows a revision while a
// lower one is still uncommitted would hide that change from it.
func TestPGOperatorBundleStore_NoRevisionIsSkipped(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	store, err := NewPGOperatorBundleStore(db, "")
	require.NoError(t, err)

	const writers, writes = 8, 10
	var wg sync.WaitGroup
	for i := range writers {
		wg.Go(func() {
			p := DesiredPlugin{PluginID: "com.example." + string(rune('a'+i))}
			for range writes {
				var err error
				p, err = store.UpsertPlugin(ctx, p, nil)
				assert.NoError(t, err)
			}
		})
	}
	stop := make(chan struct{})
	go func() { wg.Wait(); close(stop) }()

	seen := map[int64]DesiredPluginsResponse{}
	for running := true; running; {
		select {
		case <-stop:
			running = false
		default:
		}
		list, err := store.ListDesiredPlugins(ctx)
		require.NoError(t, err)
		if old, ok := seen[list.Revision]; ok {
			require.Equal(t, old, list, "two lists with the same revision differ")
		}
		seen[list.Revision] = list
	}
}
