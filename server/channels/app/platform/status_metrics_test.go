// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/config"
	emocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

// TestStatusCacheMetrics checks the hit and miss totals GetStatusesByIds and
// GetUserStatusesByIds record for one bulk read of the status cache.
func TestStatusCacheMetrics(t *testing.T) {
	// newPlatform returns a platform whose status cache holds online statuses
	// for cachedIDs, whose store has a status for each of storedIDs, and whose
	// metrics are the given mock.
	newPlatform := func(t *testing.T, metrics *emocks.MetricsInterface, cachedIDs, storedIDs []string) *PlatformService {
		t.Helper()

		statusCache := cache.NewLRU(&cache.CacheOptions{Size: 128, Name: "Status"})
		for _, id := range cachedIDs {
			require.NoError(t, statusCache.SetWithDefaultExpiry(id, &model.Status{UserId: id, Status: model.StatusOnline}))
		}

		var stored []*model.Status
		for _, id := range storedIDs {
			stored = append(stored, &model.Status{UserId: id, Status: model.StatusAway})
		}
		statusStore := &mocks.StatusStore{}
		statusStore.On("GetByIds", storedIDs).Return(stored, nil)
		mockStore := &mocks.Store{}
		mockStore.On("Status").Return(statusStore)

		return &PlatformService{
			configStore:  config.NewTestMemoryStore(),
			Store:        mockStore,
			statusCache:  statusCache,
			logger:       mlog.CreateConsoleTestLogger(t),
			metrics:      &platformMetrics{},
			metricsIFace: metrics,
		}
	}

	reads := map[string]func(ps *PlatformService, userIDs []string){
		"GetStatusesByIds": func(ps *PlatformService, userIDs []string) {
			_, appErr := ps.GetStatusesByIds(userIDs)
			require.Nil(t, appErr)
		},
		"GetUserStatusesByIds": func(ps *PlatformService, userIDs []string) {
			_, appErr := ps.GetUserStatusesByIds(userIDs)
			require.Nil(t, appErr)
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			t.Run("records each total once", func(t *testing.T) {
				metrics := &emocks.MetricsInterface{}
				metrics.On("AddMemCacheHitCounter", "Status", float64(2)).Return().Once()
				metrics.On("AddMemCacheMissCounter", "Status", float64(3)).Return().Once()
				ps := newPlatform(t, metrics, []string{"a", "b"}, []string{"x", "y", "z"})

				read(ps, []string{"a", "x", "b", "y", "z"})

				metrics.AssertExpectations(t)
			})

			// The mock fails on any call it was not told to expect, so these
			// also check that a zero total is not recorded.
			t.Run("all hits records no misses", func(t *testing.T) {
				metrics := &emocks.MetricsInterface{}
				metrics.On("AddMemCacheHitCounter", "Status", float64(2)).Return().Once()
				ps := newPlatform(t, metrics, []string{"a", "b"}, nil)

				read(ps, []string{"a", "b"})

				metrics.AssertExpectations(t)
			})

			t.Run("all misses records no hits", func(t *testing.T) {
				metrics := &emocks.MetricsInterface{}
				metrics.On("AddMemCacheMissCounter", "Status", float64(2)).Return().Once()
				ps := newPlatform(t, metrics, nil, []string{"x", "y"})

				read(ps, []string{"x", "y"})

				metrics.AssertExpectations(t)
			})

			t.Run("nil metrics", func(t *testing.T) {
				ps := newPlatform(t, nil, []string{"a"}, []string{"x"})
				ps.metricsIFace = nil

				read(ps, []string{"a", "x"})
			})
		})
	}
}
