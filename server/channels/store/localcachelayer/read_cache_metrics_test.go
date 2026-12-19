// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

func TestDoMultiReadCacheMetrics(t *testing.T) {
	logger := mlog.CreateConsoleTestLogger(t)
	c := cache.NewLRU(&cache.CacheOptions{Size: 128, Name: "TestMultiRead"})
	require.NoError(t, c.SetWithDefaultExpiry("a", "1"))
	require.NoError(t, c.SetWithDefaultExpiry("b", "2"))
	require.NoError(t, c.SetWithDefaultExpiry("c", "3"))

	read := func(s *LocalCacheStore, keys []string) {
		values := make([]any, len(keys))
		for i := range values {
			var v string
			values[i] = &v
		}
		s.doMultiReadCache(c, keys, values)
	}

	// A zero total expects no call; the mock fails on any call it was not
	// told to expect, so these also check that zero totals are skipped.
	tests := []struct {
		name         string
		keys         []string
		hits, misses float64
	}{
		{name: "hits and misses", keys: []string{"a", "x", "b", "y", "c"}, hits: 3, misses: 2},
		{name: "only hits", keys: []string{"a", "b"}, hits: 2},
		{name: "only misses", keys: []string{"x"}, misses: 1},
		{name: "no keys", keys: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			metrics := &mocks.MetricsInterface{}
			if tc.hits > 0 {
				metrics.On("AddMemCacheHitCounter", "TestMultiRead", tc.hits).Return().Once()
			}
			if tc.misses > 0 {
				metrics.On("AddMemCacheMissCounter", "TestMultiRead", tc.misses).Return().Once()
			}

			read(&LocalCacheStore{metrics: metrics, logger: logger}, tc.keys)

			metrics.AssertExpectations(t)
		})
	}

	t.Run("nil metrics", func(t *testing.T) {
		read(&LocalCacheStore{logger: logger}, []string{"a", "x"})
	})
}
