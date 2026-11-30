// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostsTableStatsEstimate(t *testing.T) {
	for name, tc := range map[string]struct {
		stats     postsTableStats
		wantCount int64
		wantKnown bool
	}{
		"never analyzed": {
			stats: postsTableStats{RelTuples: -1, RelPages: 0, Pages: 10},
		},
		"analyzed while empty, still empty": {
			stats:     postsTableStats{RelTuples: 0, RelPages: 0, Pages: 0},
			wantKnown: true,
		},
		"analyzed while empty, no longer empty": {
			stats: postsTableStats{RelTuples: 0, RelPages: 0, Pages: 3},
		},
		"unchanged since analyze": {
			stats:     postsTableStats{RelTuples: 1000, RelPages: 10, Pages: 10},
			wantCount: 1000,
			wantKnown: true,
		},
		"grown since analyze": {
			stats:     postsTableStats{RelTuples: 1000, RelPages: 10, Pages: 11, ModsSinceAnalyze: 100},
			wantCount: 1100,
			wantKnown: true,
		},
		"small table with changes below autovacuum's analyze threshold": {
			stats:     postsTableStats{RelTuples: 10, RelPages: 1, Pages: 1, ModsSinceAnalyze: 40},
			wantCount: 10,
			wantKnown: true,
		},
		"too many changes since analyze": {
			stats: postsTableStats{RelTuples: 1000, RelPages: 10, Pages: 10, ModsSinceAnalyze: 201},
		},
	} {
		t.Run(name, func(t *testing.T) {
			count, known := tc.stats.estimate()
			assert.Equal(t, tc.wantKnown, known)
			assert.Equal(t, tc.wantCount, count)
		})
	}
}

func TestAnalyticsPostCountEstimateFallback(t *testing.T) {
	sqlStore := makeEmptyPostgresStore(t)
	db := sqlStore.GetMaster().DB()
	postStore := &SqlPostStore{SqlStore: sqlStore}

	// As on a new install: the table was analyzed while empty, and autovacuum hasn't analyzed it since.
	_, err := db.Exec("CREATE TABLE posts (id bigint PRIMARY KEY) WITH (autovacuum_enabled = false)")
	require.NoError(t, err)
	_, err = db.Exec("ANALYZE posts")
	require.NoError(t, err)

	t.Run("a small table is counted exactly", func(t *testing.T) {
		_, err := db.Exec("INSERT INTO posts SELECT generate_series(1, 30)")
		require.NoError(t, err)

		count, known, err := postStore.AnalyticsPostCountEstimate()
		require.NoError(t, err)
		assert.True(t, known)
		assert.Equal(t, int64(30), count)
	})

	t.Run("a large table stays unknown", func(t *testing.T) {
		_, err := db.Exec("INSERT INTO posts SELECT generate_series($1::int, $2::int)", 31, postCountFallbackLimit)
		require.NoError(t, err)

		_, known, err := postStore.AnalyticsPostCountEstimate()
		require.NoError(t, err)
		assert.False(t, known)
	})
}

func TestPostsTableStatsQuery(t *testing.T) {
	db := makeEmptyPostgresDB(t)

	estimate := func(t *testing.T) (int64, bool) {
		t.Helper()
		var stats postsTableStats
		require.NoError(t, db.Get(&stats, postsTableStatsQuery))
		return stats.estimate()
	}

	// exec runs query and then flushes the backend's table change counters, which Postgres
	// otherwise reports with a delay of up to several seconds. Without arguments, both statements
	// go to the same connection in one simple query.
	exec := func(t *testing.T, query string) {
		t.Helper()
		_, err := db.Exec(query + "; SELECT pg_stat_force_next_flush()")
		require.NoError(t, err)
	}
	insert := func(t *testing.T, from, to int) {
		t.Helper()
		exec(t, fmt.Sprintf("INSERT INTO posts SELECT i, repeat('x', 100) FROM generate_series(%d, %d) AS i", from, to))
	}

	// Keep autovacuum from analyzing the table behind the test's back.
	exec(t, "CREATE TABLE posts (id bigint PRIMARY KEY, message text) WITH (autovacuum_enabled = false)")

	t.Run("never analyzed", func(t *testing.T) {
		_, known := estimate(t)
		assert.False(t, known)
	})

	t.Run("analyzed while empty", func(t *testing.T) {
		exec(t, "ANALYZE posts")
		count, known := estimate(t)
		assert.True(t, known)
		assert.Zero(t, count)
	})

	t.Run("filled after an ANALYZE of the empty table", func(t *testing.T) {
		insert(t, 1, 20000)
		_, known := estimate(t)
		assert.False(t, known)
	})

	t.Run("analyzed", func(t *testing.T) {
		exec(t, "ANALYZE posts")
		count, known := estimate(t)
		assert.True(t, known)
		assert.Equal(t, int64(20000), count)
	})

	t.Run("tracks inserts after an ANALYZE", func(t *testing.T) {
		insert(t, 20001, 21000)
		count, known := estimate(t)
		assert.True(t, known)
		assert.InEpsilon(t, 21000, count, 0.02)
	})

	t.Run("unknown after many changes since the last ANALYZE", func(t *testing.T) {
		insert(t, 21001, 23000)
		assert.Eventually(t, func() bool {
			_, known := estimate(t)
			return !known
		}, 15*time.Second, 50*time.Millisecond)
	})
}
