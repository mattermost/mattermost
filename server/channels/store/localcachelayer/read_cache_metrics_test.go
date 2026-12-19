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

	t.Run("hits and misses are each recorded once with their totals", func(t *testing.T) {
		metrics := &mocks.MetricsInterface{}
		metrics.On("AddMemCacheHitCounter", "TestMultiRead", float64(3)).Return().Once()
		metrics.On("AddMemCacheMissCounter", "TestMultiRead", float64(2)).Return().Once()
		s := &LocalCacheStore{metrics: metrics, logger: logger}

		read(s, []string{"a", "x", "b", "y", "c"})

		metrics.AssertExpectations(t)
	})

	t.Run("zero totals are not recorded", func(t *testing.T) {
		metrics := &mocks.MetricsInterface{}
		metrics.On("AddMemCacheHitCounter", "TestMultiRead", float64(2)).Return().Once()
		s := &LocalCacheStore{metrics: metrics, logger: logger}

		read(s, []string{"a", "b"})

		// The mock fails on any call it was not told to expect, so this also
		// checks that no miss is recorded.
		metrics.AssertExpectations(t)

		metrics = &mocks.MetricsInterface{}
		metrics.On("AddMemCacheMissCounter", "TestMultiRead", float64(1)).Return().Once()
		s = &LocalCacheStore{metrics: metrics, logger: logger}

		read(s, []string{"x"})

		metrics.AssertExpectations(t)

		metrics = &mocks.MetricsInterface{}
		s = &LocalCacheStore{metrics: metrics, logger: logger}

		read(s, []string{})

		metrics.AssertExpectations(t)
	})

	t.Run("nil metrics", func(t *testing.T) {
		s := &LocalCacheStore{logger: logger}
		read(s, []string{"a", "x"})
	})
}
