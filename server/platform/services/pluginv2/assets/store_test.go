// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package assets

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// newTestDB returns a database with only this package's table.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MM_PLUGIN_V2_PG16_DSN")
	if dsn == "" {
		t.Skip("MM_PLUGIN_V2_PG16_DSN not set")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := "assets_test_" + strings.ToLower(rand.Text())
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

	migration, err := os.ReadFile("../../../../channels/db/migrations/postgres/000256_create_plugin_webapp_assets.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db
}

func TestAssetStore_SideBySideStageSwitchRollbackCleanupAndTwoCoreInstances(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	sharedDir := t.TempDir()
	fsA, err := NewLocalFileBackend(sharedDir)
	require.NoError(t, err)
	fsB, err := NewLocalFileBackend(sharedDir)
	require.NoError(t, err)

	coreA, err := NewStore(db, fsA)
	require.NoError(t, err)
	coreB, err := NewStore(db, fsB)
	require.NoError(t, err)

	const pluginID = "com.example.webapp"

	// 1. Stage v1 and activate on replica registration.
	v1, err := coreA.StageBundle(ctx, pluginID, "1.0.0", []byte("console.log('v1');"), map[string][]byte{
		"icons/logo.svg": []byte("<svg>v1</svg>"),
	})
	require.NoError(t, err)
	// Not active until replica registers.
	_, err = coreA.ActiveRecord(ctx, pluginID)
	require.ErrorIs(t, err, ErrAssetNotFound)

	switched, err := coreA.ActivateOnReplicaRegister(ctx, pluginID, "1.0.0")
	require.NoError(t, err)
	require.True(t, switched)

	// Both Core instances serve the exact same v1 hash.
	hA, bA, err := coreA.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	hB, bB, err := coreB.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v1.AssetHash, hA)
	require.Equal(t, hA, hB)
	require.Equal(t, "console.log('v1');", string(bA))
	require.Equal(t, string(bA), string(bB))

	// 2. Stage v2 (failed rollout simulation: v2 replica never registers -> v1 MUST stay active).
	time.Sleep(15 * time.Millisecond)
	v2, err := coreA.StageBundle(ctx, pluginID, "2.0.0", []byte("console.log('v2');"), map[string][]byte{
		"icons/logo.svg": []byte("<svg>v2</svg>"),
	})
	require.NoError(t, err)
	require.NotEqual(t, v1.AssetHash, v2.AssetHash)

	stillV1, _, err := coreB.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v1.AssetHash, stillV1, "staging v2 must not flip active hash before replica registers")

	// 3. v2 replica registers -> both Core instances immediately serve v2 + v2 public assets.
	switched, err = coreA.ActivateOnReplicaRegister(ctx, pluginID, "2.0.0")
	require.NoError(t, err)
	require.True(t, switched)

	hA, bA, err = coreA.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	hB, _, err = coreB.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v2.AssetHash, hA)
	require.Equal(t, hA, hB)
	require.Equal(t, "console.log('v2');", string(bA))

	_, svgBytes, ct, err := coreB.ActivePublicAsset(ctx, pluginID, "icons/logo.svg")
	require.NoError(t, err)
	require.Equal(t, "<svg>v2</svg>", string(svgBytes))
	require.Contains(t, ct, "svg")

	// HTTP serving + ETag 304 check.
	rec := httptest.NewRecorder()
	coreB.ServeActiveBundle(ctx, rec, httptest.NewRequest(http.MethodGet, "/static/main.js", nil), pluginID)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, `"`+v2.AssetHash+`"`, rec.Header().Get("ETag"))

	rec304 := httptest.NewRecorder()
	req304 := httptest.NewRequest(http.MethodGet, "/static/main.js", nil)
	req304.Header.Set("If-None-Match", `"`+v2.AssetHash+`"`)
	coreB.ServeActiveBundle(ctx, rec304, req304, pluginID)
	require.Equal(t, http.StatusNotModified, rec304.Code)

	// 4. Rollback -> both Core instances revert cleanly to v1.
	rolled, err := coreA.Rollback(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v1.AssetHash, rolled.AssetHash)

	hB, _, err = coreB.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v1.AssetHash, hB)

	// 5. Stage & activate v3, then cleanup keeping 1 previous hash -> oldest hash removed from PG & FS.
	time.Sleep(15 * time.Millisecond)
	v3, err := coreA.StageBundle(ctx, pluginID, "3.0.0", []byte("console.log('v3');"), nil)
	require.NoError(t, err)
	switched, err = coreA.ActivateOnReplicaRegister(ctx, pluginID, v3.AssetHash)
	require.NoError(t, err)
	require.True(t, switched)

	removed, err := coreA.CleanupOldHashes(ctx, pluginID, 1)
	require.NoError(t, err)
	require.Equal(t, 1, removed)

	// Active v3 is still served; v2 (oldest inactive) was removed from file store.
	hNow, _, err := coreB.ActiveBundleBytes(ctx, pluginID)
	require.NoError(t, err)
	require.Equal(t, v3.AssetHash, hNow)
	existsV2, err := fsA.FileExists(v2.FilePath)
	require.NoError(t, err)
	require.False(t, existsV2)

	// Path traversal rejected.
	_, _, _, err = coreA.ActivePublicAsset(ctx, pluginID, "../secret.txt")
	require.ErrorIs(t, err, ErrInvalidAssetPath)
}
