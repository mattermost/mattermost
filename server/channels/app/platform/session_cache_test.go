// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

func newTestSessionCache(t testing.TB, size, maxIndexed int) *sessionCache {
	t.Helper()
	c, err := cache.NewProvider().NewCache(&cache.CacheOptions{
		Name:           "Session",
		Size:           size,
		Striped:        true,
		StripedBuckets: 4,
	})
	require.NoError(t, err)
	return newSessionCache(c, maxIndexed)
}

func newTestSession(userID string) *model.Session {
	return &model.Session{Id: model.NewId(), Token: model.NewId(), UserId: userID}
}

func cachedTokens(t testing.TB, sc *sessionCache) map[string]struct{} {
	t.Helper()
	live, err := sc.liveTokens()
	require.NoError(t, err)
	return live
}

func TestSessionCacheClearUser(t *testing.T) {
	sc := newTestSessionCache(t, 100, 200)

	userA, userB := model.NewId(), model.NewId()
	a1, a2, b1 := newTestSession(userA), newTestSession(userA), newTestSession(userB)
	for _, s := range []*model.Session{a1, a2, b1} {
		require.NoError(t, sc.add(s, time.Minute))
	}
	// Re-adding the same token, as ExtendSessionExpiry does, must not
	// double-count it.
	require.NoError(t, sc.add(a1, time.Minute))
	assert.Equal(t, 3, sc.indexed)

	removed, err := sc.clearUser(userA)
	require.NoError(t, err)
	assert.Equal(t, 2, removed)

	tokens := cachedTokens(t, sc)
	assert.NotContains(t, tokens, a1.Token)
	assert.NotContains(t, tokens, a2.Token)
	assert.Contains(t, tokens, b1.Token)
	assert.Equal(t, 1, sc.indexed)

	var got model.Session
	require.NoError(t, sc.get(b1.Token, &got))
	assert.Equal(t, b1.Id, got.Id)

	removed, err = sc.clearUser(userA)
	require.NoError(t, err)
	assert.Zero(t, removed, "clearing a user with nothing cached is a no-op")
}

func TestSessionCacheClearUserAfterEviction(t *testing.T) {
	// The LRU holds fewer sessions than are added, so it evicts some of
	// userA's tokens while the index still lists them.
	sc := newTestSessionCache(t, 10, 1000)

	userA := model.NewId()
	for range 50 {
		require.NoError(t, sc.add(newTestSession(userA), time.Minute))
	}

	_, err := sc.clearUser(userA)
	require.NoError(t, err)
	assert.Empty(t, cachedTokens(t, sc))
	assert.Zero(t, sc.indexed)
}

func TestSessionCachePrune(t *testing.T) {
	const cacheSize, maxIndexed = 20, 40
	sc := newTestSessionCache(t, cacheSize, maxIndexed)

	var last *model.Session
	for range 500 {
		last = newTestSession(model.NewId())
		require.NoError(t, sc.add(last, time.Minute))
		// The striped LRU holds up to 28 tokens for a requested size of 20,
		// so after a prune the threshold is at most 2*28+1, below 2*maxIndexed.
		require.LessOrEqual(t, sc.indexed, 2*maxIndexed, "index must stay bounded")
	}

	// Every token the cache still holds must still be indexed.
	indexed := map[string]struct{}{}
	for _, tokens := range sc.byUser {
		maps.Copy(indexed, tokens)
	}
	for token := range cachedTokens(t, sc) {
		assert.Contains(t, indexed, token, "live token dropped from index")
	}

	_, err := sc.clearUser(last.UserId)
	require.NoError(t, err)
	assert.NotContains(t, cachedTokens(t, sc), last.Token)
}

// scanCountingCache counts Scan calls, which is how often the index is
// pruned.
type scanCountingCache struct {
	cache.Cache
	scans int
}

func (c *scanCountingCache) Scan(f func([]string) error) error {
	c.scans++
	return c.Cache.Scan(f)
}

func TestSessionCachePruneWithMoreLiveTokensThanMaxIndexed(t *testing.T) {
	// The cache holds far more tokens than maxIndexed, as a striped LRU with
	// many buckets can, so pruning finds nothing to drop. It must still not
	// run on every add.
	c, err := cache.NewProvider().NewCache(&cache.CacheOptions{
		Name:           "Session",
		Size:           10000,
		Striped:        true,
		StripedBuckets: 4,
	})
	require.NoError(t, err)
	counting := &scanCountingCache{Cache: c}
	const maxIndexed = 10
	sc := newSessionCache(counting, maxIndexed)

	const adds = 1000
	for range adds {
		require.NoError(t, sc.add(newTestSession(model.NewId()), time.Minute))
	}

	assert.Equal(t, adds, sc.indexed, "no live token may be dropped")
	// The threshold doubles after each prune: 10, 22, 46, ... so about
	// log2(adds/maxIndexed) prunes.
	assert.LessOrEqual(t, counting.scans, 10)

	require.NoError(t, sc.purge())
	assert.Equal(t, maxIndexed, sc.pruneAt, "purge resets the threshold")
}

func TestSessionCachePurge(t *testing.T) {
	sc := newTestSessionCache(t, 100, 200)
	for range 5 {
		require.NoError(t, sc.add(newTestSession(model.NewId()), time.Minute))
	}

	require.NoError(t, sc.purge())
	assert.Empty(t, cachedTokens(t, sc))
	assert.Empty(t, sc.byUser)
	assert.Zero(t, sc.indexed)
}

func TestSessionCacheConcurrentAddAndClear(t *testing.T) {
	sc := newTestSessionCache(t, 10000, 20000)
	userID := model.NewId()

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				require.NoError(t, sc.add(newTestSession(userID), time.Minute))
			}
		})
		// Re-adding the same session, as GetSession does on every request,
		// takes the read-lock path whenever the token is still indexed.
		wg.Go(func() {
			s := newTestSession(userID)
			for range 200 {
				require.NoError(t, sc.add(s, time.Minute))
			}
		})
		wg.Go(func() {
			for range 200 {
				_, err := sc.clearUser(userID)
				require.NoError(t, err)
			}
		})
	}
	wg.Wait()

	// Whatever survived the race must still be indexed, so one more clear
	// leaves nothing behind.
	_, err := sc.clearUser(userID)
	require.NoError(t, err)
	assert.Empty(t, cachedTokens(t, sc))
}

// scanClearUser is the algorithm ClearUserSessionCacheLocal used before the
// index: scan every key and decode every session. Kept here as the baseline
// for BenchmarkSessionCacheClearUser.
func scanClearUser(c cache.Cache, userID string) error {
	var toDelete []string
	err := c.Scan(func(keys []string) error {
		toPass := allocateCacheTargets[model.Session](len(keys))
		errs := c.GetMulti(keys, toPass)
		for i, err := range errs {
			if err != nil {
				continue
			}
			if toPass[i].(*model.Session).UserId == userID {
				toDelete = append(toDelete, keys[i])
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.RemoveMulti(toDelete)
}

func BenchmarkSessionCacheClearUser(b *testing.B) {
	newBenchSession := func(userID string) *model.Session {
		s := newTestSession(userID)
		s.Props = model.StringMap{"platform": "Linux", "browser": "Chrome/120", "os": "Linux"}
		return s
	}

	for _, cached := range []int{1000, 30000} {
		setup := func(b *testing.B) *sessionCache {
			sc := newTestSessionCache(b, model.SessionCacheSize, 2*model.SessionCacheSize)
			// About three sessions per user, like a user with a few devices.
			userIDs := make([]string, cached/3)
			for i := range userIDs {
				userIDs[i] = model.NewId()
			}
			for i := range cached {
				require.NoError(b, sc.add(newBenchSession(userIDs[i%len(userIDs)]), time.Hour))
			}
			return sc
		}

		variants := []struct {
			name  string
			clear func(sc *sessionCache, userID string) error
		}{
			{"index", func(sc *sessionCache, userID string) error {
				_, err := sc.clearUser(userID)
				return err
			}},
			{"scan", func(sc *sessionCache, userID string) error {
				if err := scanClearUser(sc.cache, userID); err != nil {
					return err
				}
				// Drop the index entry too, so the index doesn't grow.
				sc.mut.Lock()
				sc.indexed -= len(sc.byUser[userID])
				delete(sc.byUser, userID)
				sc.mut.Unlock()
				return nil
			}},
		}

		// Each iteration caches three sessions for a new user and then clears
		// that user, so the cache size stays constant. Both variants pay the
		// same cost for the adds.
		for _, v := range variants {
			b.Run(fmt.Sprintf("%s/sessions=%d", v.name, cached), func(b *testing.B) {
				sc := setup(b)
				b.ReportAllocs()
				for b.Loop() {
					userID := model.NewId()
					for range 3 {
						require.NoError(b, sc.add(newBenchSession(userID), time.Hour))
					}
					require.NoError(b, v.clear(sc, userID))
				}
			})
		}
	}
}
