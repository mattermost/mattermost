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
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	emocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

// TestStatusCacheMetrics checks the hit and miss totals GetStatusesByIds and
// GetUserStatusesByIds record for one bulk read of the status cache.
func TestStatusCacheMetrics(t *testing.T) {
	// newPlatform returns a platform whose status cache holds online statuses
	// for cachedIDs, whose store has a status for each of storedIDs, and whose
	// metrics are the given ones.
	newPlatform := func(t *testing.T, metrics einterfaces.MetricsInterface, cachedIDs, storedIDs []string) *PlatformService {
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

	reads := map[string]func(t *testing.T, ps *PlatformService, userIDs []string){
		"GetStatusesByIds": func(t *testing.T, ps *PlatformService, userIDs []string) {
			_, appErr := ps.GetStatusesByIds(userIDs)
			require.Nil(t, appErr)
		},
		"GetUserStatusesByIds": func(t *testing.T, ps *PlatformService, userIDs []string) {
			_, appErr := ps.GetUserStatusesByIds(userIDs)
			require.Nil(t, appErr)
		},
	}

	// A zero total expects no call; the mock fails on any call it was not
	// told to expect, so these also check that zero totals are skipped.
	tests := []struct {
		name           string
		cached, stored []string
		ids            []string
		hits, misses   float64
	}{
		{name: "hits and misses", cached: []string{"a", "b"}, stored: []string{"x", "y", "z"}, ids: []string{"a", "x", "b", "y", "z"}, hits: 2, misses: 3},
		{name: "only hits", cached: []string{"a", "b"}, ids: []string{"a", "b"}, hits: 2},
		{name: "only misses", stored: []string{"x", "y"}, ids: []string{"x", "y"}, misses: 2},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					metrics := &emocks.MetricsInterface{}
					if tc.hits > 0 {
						metrics.On("AddMemCacheHitCounter", "Status", tc.hits).Return().Once()
					}
					if tc.misses > 0 {
						metrics.On("AddMemCacheMissCounter", "Status", tc.misses).Return().Once()
					}
					ps := newPlatform(t, metrics, tc.cached, tc.stored)

					read(t, ps, tc.ids)

					metrics.AssertExpectations(t)
				})
			}

			t.Run("nil metrics", func(t *testing.T) {
				ps := newPlatform(t, nil, []string{"a"}, []string{"x"})

				read(t, ps, []string{"a", "x"})
			})
		})
	}
}
