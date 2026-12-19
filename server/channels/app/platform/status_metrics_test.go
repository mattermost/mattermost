// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"testing"

	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestRecordStatusCacheMetrics(t *testing.T) {
	t.Run("records each total once", func(t *testing.T) {
		metrics := &mocks.MetricsInterface{}
		metrics.On("AddMemCacheHitCounter", "Status", float64(150)).Return().Once()
		metrics.On("AddMemCacheMissCounter", "Status", float64(50)).Return().Once()

		recordStatusCacheMetrics(metrics, "Status", 150, 50)

		metrics.AssertExpectations(t)
	})

	t.Run("skips zero totals", func(t *testing.T) {
		// The mock fails on any call it was not told to expect.
		metrics := &mocks.MetricsInterface{}
		metrics.On("AddMemCacheHitCounter", "Status", float64(3)).Return().Once()
		recordStatusCacheMetrics(metrics, "Status", 3, 0)
		metrics.AssertExpectations(t)

		metrics = &mocks.MetricsInterface{}
		metrics.On("AddMemCacheMissCounter", "Status", float64(2)).Return().Once()
		recordStatusCacheMetrics(metrics, "Status", 0, 2)
		metrics.AssertExpectations(t)

		metrics = &mocks.MetricsInterface{}
		recordStatusCacheMetrics(metrics, "Status", 0, 0)
		metrics.AssertExpectations(t)
	})

	t.Run("nil metrics", func(t *testing.T) {
		recordStatusCacheMetrics(nil, "Status", 1, 1)
	})
}
