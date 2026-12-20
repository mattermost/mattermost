// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package cache

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTaggedCaches returns a plain and a striped LRU, so each test runs
// against both.
func newTaggedCaches(t *testing.T, size int) map[string]TaggedCache {
	t.Helper()
	striped, err := NewLRUStriped(&CacheOptions{Size: size, StripedBuckets: 4})
	require.NoError(t, err)
	return map[string]TaggedCache{
		"lru":     NewLRU(&CacheOptions{Size: size}).(TaggedCache),
		"striped": striped.(TaggedCache),
	}
}

func cacheKeys(t *testing.T, c Cache) map[string]struct{} {
	t.Helper()
	keys := map[string]struct{}{}
	require.NoError(t, c.Scan(func(in []string) error {
		for _, k := range in {
			keys[k] = struct{}{}
		}
		return nil
	}))
	return keys
}

// tagIndexSize is the number of (tag, key) pairs indexed across all buckets.
func tagIndexSize(c TaggedCache) int {
	var lrus []*LRU
	switch c := c.(type) {
	case *LRU:
		lrus = []*LRU{c}
	case LRUStriped:
		lrus = c.buckets
	}
	n := 0
	for _, l := range lrus {
		l.lock.RLock()
		for _, keys := range l.tags {
			n += len(keys)
		}
		for key := range l.wide {
			n += len(l.items[key].Value.(*entry).wideTags)
		}
		l.lock.RUnlock()
	}
	return n
}

// wideKeys is the number of keys indexed as wide across all buckets.
func wideKeys(c TaggedCache) int {
	var lrus []*LRU
	switch c := c.(type) {
	case *LRU:
		lrus = []*LRU{c}
	case LRUStriped:
		lrus = c.buckets
	}
	n := 0
	for _, l := range lrus {
		l.lock.RLock()
		n += len(l.wide)
		l.lock.RUnlock()
	}
	return n
}

// manyTags returns more tags than maxIndexedTags, all with the given prefix,
// plus the extra tags.
func manyTags(prefix string, extra ...string) []string {
	tags := make([]string, 0, maxIndexedTags+1+len(extra))
	for i := range maxIndexedTags + 1 {
		tags = append(tags, fmt.Sprintf("%s-%d", prefix, i))
	}
	return append(tags, extra...)
}

func TestLRURemoveByTag(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, c.SetWithExpiryAndTags("a1", 1, time.Minute, "a"))
			require.NoError(t, c.SetWithExpiryAndTags("a2", 2, time.Minute, "a", "shared"))
			require.NoError(t, c.SetWithExpiryAndTags("b1", 3, time.Minute, "b", "shared"))
			require.NoError(t, c.SetWithExpiry("untagged", 4, time.Minute))
			// Setting a key again with the same tag must not double-count it.
			require.NoError(t, c.SetWithExpiryAndTags("a1", 5, time.Minute, "a"))

			removed, err := c.RemoveByTag("a")
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{"a1", "a2"}, removed)

			keys := cacheKeys(t, c)
			assert.NotContains(t, keys, "a1")
			assert.NotContains(t, keys, "a2")
			assert.Contains(t, keys, "b1")
			assert.Contains(t, keys, "untagged")

			// a2 left every tag it carried, not just the one removed.
			removed, err = c.RemoveByTag("shared")
			require.NoError(t, err)
			assert.Equal(t, []string{"b1"}, removed)
			assert.NotContains(t, cacheKeys(t, c), "b1")

			removed, err = c.RemoveByTag("a")
			require.NoError(t, err)
			assert.Empty(t, removed, "removing a tag with no keys is a no-op")
			assert.Zero(t, tagIndexSize(c))
		})
	}
}

func TestLRUSetReplacesTags(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, c.SetWithExpiryAndTags("k", 1, time.Minute, "old"))
			require.NoError(t, c.SetWithExpiryAndTags("k", 2, time.Minute, "new"))

			removed, err := c.RemoveByTag("old")
			require.NoError(t, err)
			assert.Empty(t, removed)
			assert.Contains(t, cacheKeys(t, c), "k")

			// A plain set drops the key's tags.
			require.NoError(t, c.SetWithExpiry("k", 3, time.Minute))
			assert.Zero(t, tagIndexSize(c))
			removed, err = c.RemoveByTag("new")
			require.NoError(t, err)
			assert.Empty(t, removed)
			assert.Contains(t, cacheKeys(t, c), "k")
		})
	}
}

func TestLRUTagsFollowEviction(t *testing.T) {
	for name, c := range newTaggedCaches(t, 10) {
		t.Run(name, func(t *testing.T) {
			for i := range 500 {
				require.NoError(t, c.SetWithExpiryAndTags(fmt.Sprintf("%d", i), i, time.Minute, "t", fmt.Sprintf("own-%d", i)))
			}

			// Every evicted key left the index, so it holds exactly the
			// cached keys, each under its two tags.
			keys := cacheKeys(t, c)
			assert.Equal(t, 2*len(keys), tagIndexSize(c))

			removed, err := c.RemoveByTag("t")
			require.NoError(t, err)
			assert.Len(t, removed, len(keys))
			assert.Empty(t, cacheKeys(t, c))
			assert.Zero(t, tagIndexSize(c))
		})
	}
}

func TestLRURemoveByTagSkipsExpiredKeys(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, c.SetWithExpiryAndTags("expired", 1, time.Millisecond, "t"))
			require.NoError(t, c.SetWithExpiryAndTags("live", 2, time.Minute, "t"))
			time.Sleep(5 * time.Millisecond)

			removed, err := c.RemoveByTag("t")
			require.NoError(t, err)
			assert.Equal(t, []string{"live"}, removed, "only the unexpired key is returned")
			assert.Zero(t, tagIndexSize(c))
		})
	}
}

func TestLRUPurgeClearsTags(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, c.SetWithExpiryAndTags("k1", 1, time.Minute, "t"))
			require.NoError(t, c.SetWithExpiryAndTags("k2", 2, time.Minute, "t"))
			require.NoError(t, c.Purge())
			assert.Zero(t, tagIndexSize(c))

			// k1 is set again after the purge; k2 is still in the LRU's list
			// from the old generation and must not be counted or break
			// anything when removed.
			require.NoError(t, c.SetWithExpiryAndTags("k1", 3, time.Minute, "t"))
			removed, err := c.RemoveByTag("t")
			require.NoError(t, err)
			assert.Equal(t, []string{"k1"}, removed)
			require.NoError(t, c.Remove("k2"))
			assert.Empty(t, cacheKeys(t, c))
			assert.Zero(t, tagIndexSize(c))
		})
	}
}

func TestLRUTagsConcurrent(t *testing.T) {
	for name, c := range newTaggedCaches(t, 1000) {
		t.Run(name, func(t *testing.T) {
			var wg sync.WaitGroup
			for w := range 4 {
				wg.Go(func() {
					for i := range 300 {
						key := fmt.Sprintf("%d-%d", w, i)
						assert.NoError(t, c.SetWithExpiryAndTags(key, i, time.Minute, "t"))
						// Re-set, as GetSession does on every request.
						assert.NoError(t, c.SetWithExpiryAndTags(key, i, time.Minute, "t"))
					}
				})
				wg.Go(func() {
					for range 300 {
						_, err := c.RemoveByTag("t")
						assert.NoError(t, err)
					}
				})
			}
			wg.Wait()

			_, err := c.RemoveByTag("t")
			require.NoError(t, err)
			assert.Empty(t, cacheKeys(t, c))
			assert.Zero(t, tagIndexSize(c))
		})
	}
}

func TestLRUWideKeys(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, c.SetWithExpiryAndTags("wide", 1, time.Minute, manyTags("w", "shared")...))
			require.NoError(t, c.SetWithExpiryAndTags("narrow", 2, time.Minute, "shared"))
			assert.Equal(t, 1, wideKeys(c))

			// A tag only the wide key carries.
			removed, err := c.RemoveByTag("w-7")
			require.NoError(t, err)
			assert.Equal(t, []string{"wide"}, removed)
			assert.Zero(t, wideKeys(c))
			assert.Contains(t, cacheKeys(t, c), "narrow")

			// A tag carried by both a wide and a narrow key.
			require.NoError(t, c.SetWithExpiryAndTags("wide", 1, time.Minute, manyTags("w", "shared")...))
			removed, err = c.RemoveByTag("shared")
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{"wide", "narrow"}, removed)
			assert.Empty(t, cacheKeys(t, c))
			assert.Zero(t, tagIndexSize(c))

			removed, err = c.RemoveByTag("not-a-tag")
			require.NoError(t, err)
			assert.Empty(t, removed)
		})
	}
}

func TestLRUWideKeySwitchesTags(t *testing.T) {
	for name, c := range newTaggedCaches(t, 100) {
		t.Run(name, func(t *testing.T) {
			// Wide to wide with different tags.
			require.NoError(t, c.SetWithExpiryAndTags("k", 1, time.Minute, manyTags("old")...))
			require.NoError(t, c.SetWithExpiryAndTags("k", 2, time.Minute, manyTags("new")...))
			removed, err := c.RemoveByTag("old-0")
			require.NoError(t, err)
			assert.Empty(t, removed)

			// Wide to narrow.
			require.NoError(t, c.SetWithExpiryAndTags("k", 3, time.Minute, "small"))
			assert.Zero(t, wideKeys(c))
			removed, err = c.RemoveByTag("new-0")
			require.NoError(t, err)
			assert.Empty(t, removed)

			// Narrow to wide.
			require.NoError(t, c.SetWithExpiryAndTags("k", 4, time.Minute, manyTags("again")...))
			removed, err = c.RemoveByTag("small")
			require.NoError(t, err)
			assert.Empty(t, removed)
			assert.Equal(t, 1, wideKeys(c))

			// A plain set drops the tags.
			require.NoError(t, c.SetWithExpiry("k", 5, time.Minute))
			assert.Zero(t, wideKeys(c))
			assert.Zero(t, tagIndexSize(c))
			assert.Contains(t, cacheKeys(t, c), "k")
		})
	}
}

func TestLRUWideKeysFollowEvictionAndPurge(t *testing.T) {
	for name, c := range newTaggedCaches(t, 10) {
		t.Run(name, func(t *testing.T) {
			for i := range 100 {
				require.NoError(t, c.SetWithExpiryAndTags(fmt.Sprintf("%d", i), i, time.Minute, manyTags("m", "t")...))
			}
			keys := cacheKeys(t, c)
			assert.Equal(t, len(keys), wideKeys(c), "evicted wide keys left the index")

			require.NoError(t, c.Purge())
			assert.Zero(t, wideKeys(c))

			// A key from before the purge is indexed again when it is set again.
			require.NoError(t, c.SetWithExpiryAndTags("99", 1, time.Minute, manyTags("m", "t")...))
			removed, err := c.RemoveByTag("t")
			require.NoError(t, err)
			assert.Equal(t, []string{"99"}, removed)
			assert.Zero(t, wideKeys(c))
		})
	}
}

func BenchmarkLRUWideKeySetAndRemove(b *testing.B) {
	for _, n := range []int{100, 1000, 50000} {
		tags := make([]string, n)
		for i := range tags {
			tags[i] = fmt.Sprintf("user-%026d", i)
		}
		l := NewLRU(&CacheOptions{Size: 100})
		b.Run(fmt.Sprintf("tags=%d", n), func(b *testing.B) {
			for b.Loop() {
				_ = l.(TaggedCache).SetWithExpiryAndTags("chan", 1, time.Hour, tags...)
				_ = l.Remove("chan")
			}
		})
	}
}
