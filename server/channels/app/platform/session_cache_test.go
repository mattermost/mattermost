// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

// cachedTokens returns the keys the session cache holds.
func cachedTokens(t testing.TB, c cache.Cache) map[string]struct{} {
	t.Helper()
	live := map[string]struct{}{}
	require.NoError(t, c.Scan(func(keys []string) error {
		for _, k := range keys {
			live[k] = struct{}{}
		}
		return nil
	}))
	return live
}

// scanClearUser is the algorithm ClearUserSessionCacheLocal used before
// sessions were tagged by user: scan every key and decode every session. Kept
// here as the baseline for BenchmarkSessionCacheClearUser.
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
		return &model.Session{
			Id:     model.NewId(),
			Token:  model.NewId(),
			UserId: userID,
			Props:  model.StringMap{"platform": "Linux", "browser": "Chrome/120", "os": "Linux"},
		}
	}
	add := func(c cache.TaggedCache, s *model.Session) error {
		return c.SetWithExpiryAndTags(s.Token, s, time.Hour, s.UserId)
	}

	for _, cached := range []int{1000, 30000} {
		setup := func(b *testing.B) cache.TaggedCache {
			c, err := cache.NewProvider().NewCache(&cache.CacheOptions{
				Name:           "Session",
				Size:           model.SessionCacheSize,
				Striped:        true,
				StripedBuckets: 4,
			})
			require.NoError(b, err)
			tc := c.(cache.TaggedCache)
			// About three sessions per user, like a user with a few devices.
			userIDs := make([]string, cached/3)
			for i := range userIDs {
				userIDs[i] = model.NewId()
			}
			for i := range cached {
				require.NoError(b, add(tc, newBenchSession(userIDs[i%len(userIDs)])))
			}
			return tc
		}

		variants := []struct {
			name  string
			clear func(c cache.TaggedCache, userID string) error
		}{
			{"tags", func(c cache.TaggedCache, userID string) error {
				_, err := c.RemoveByTag(userID)
				return err
			}},
			{"scan", func(c cache.TaggedCache, userID string) error {
				return scanClearUser(c, userID)
			}},
		}

		// Each iteration caches three sessions for a new user and then clears
		// that user, so the cache size stays constant. Both variants pay the
		// same cost for the adds.
		for _, v := range variants {
			b.Run(fmt.Sprintf("%s/sessions=%d", v.name, cached), func(b *testing.B) {
				c := setup(b)
				b.ReportAllocs()
				for b.Loop() {
					userID := model.NewId()
					for range 3 {
						require.NoError(b, add(c, newBenchSession(userID)))
					}
					require.NoError(b, v.clear(c, userID))
				}
			})
		}
	}
}
