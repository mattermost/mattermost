// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer_test

import (
	"fmt"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store/localcachelayer"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/enterprise/metrics"
	"github.com/mattermost/mattermost/server/v8/platform/services/cache"
)

// newBenchMetrics returns the enterprise metrics implementation with only the
// in-memory cache counters set up, registered as the server registers them.
func newBenchMetrics() *metrics.MetricsInterfaceImpl {
	mi := &metrics.MetricsInterfaceImpl{Registry: prometheus.NewRegistry()}
	mi.MemCacheMissCounters = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "mattermost", Subsystem: "cache", Name: "mem_miss_total",
	}, []string{"name"})
	mi.MemCacheHitCounters = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "mattermost", Subsystem: "cache", Name: "mem_hit_total",
	}, []string{"name"})
	mi.Registry.MustRegister(mi.MemCacheMissCounters, mi.MemCacheHitCounters)
	return mi
}

// newBenchStore builds the local cache layer over a mock store whose user
// store returns users and whose channel store returns channel.
func newBenchStore(b *testing.B, mi einterfaces.MetricsInterface, users []*model.User, channel *model.Channel) localcachelayer.LocalCacheStore {
	b.Helper()

	userStore := &mocks.UserStore{}
	userStore.On("GetProfileByIds", mock.Anything, mock.Anything, mock.Anything, false).Return(users, nil)
	channelStore := &mocks.ChannelStore{}
	channelStore.On("Get", channel.Id, true).Return(channel, nil)

	baseStore := &mocks.Store{}
	baseStore.On("User").Return(userStore)
	baseStore.On("Channel").Return(channelStore)
	for _, sub := range []struct {
		name  string
		value any
	}{
		{"Reaction", &mocks.ReactionStore{}},
		{"Role", &mocks.RoleStore{}},
		{"Scheme", &mocks.SchemeStore{}},
		{"FileInfo", &mocks.FileInfoStore{}},
		{"Webhook", &mocks.WebhookStore{}},
		{"Emoji", &mocks.EmojiStore{}},
		{"Post", &mocks.PostStore{}},
		{"TermsOfService", &mocks.TermsOfServiceStore{}},
		{"Team", &mocks.TeamStore{}},
		{"AutoTranslation", &mocks.AutoTranslationStore{}},
		{"ContentFlagging", &mocks.ContentFlaggingStore{}},
		{"DeliveryTracking", &mocks.DeliveryTrackingStore{}},
		{"ReadReceipt", &mocks.ReadReceiptStore{}},
		{"TemporaryPost", &mocks.TemporaryPostStore{}},
		{"SessionAttribute", &mocks.SessionAttributeStore{}},
		{"PropertyField", &mocks.PropertyFieldStore{}},
		{"AccessControlPolicy", &mocks.AccessControlPolicyStore{}},
		{"Attributes", &mocks.AttributesStore{}},
	} {
		baseStore.On(sub.name).Return(sub.value)
	}

	s, err := localcachelayer.NewLocalCacheLayer(baseStore, mi, nil, cache.NewProvider(), mlog.CreateConsoleTestLogger(b))
	require.NoError(b, err)
	return s
}

// BenchmarkReadCacheMetrics measures cache reads through the local cache layer
// with every key cached, so each read is all hits. "metrics=on" uses the
// enterprise metrics implementation; "metrics=off" passes nil metrics and is
// the floor the metrics overhead is measured against.
func BenchmarkReadCacheMetrics(b *testing.B) {
	rctx := request.EmptyContext(mlog.CreateConsoleTestLogger(b))
	channel := &model.Channel{Id: model.NewId(), Name: "bench", Type: model.ChannelTypeOpen}

	for _, withMetrics := range []bool{true, false} {
		metricsName := "metrics=off"
		if withMetrics {
			metricsName = "metrics=on"
		}

		b.Run("Channel.Get/"+metricsName, func(b *testing.B) {
			var mi einterfaces.MetricsInterface
			if withMetrics {
				mi = newBenchMetrics()
			}
			s := newBenchStore(b, mi, nil, channel)
			_, err := s.Channel().Get(channel.Id, true) // warm the cache
			require.NoError(b, err)

			b.ReportAllocs()
			for b.Loop() {
				if _, err := s.Channel().Get(channel.Id, true); err != nil {
					b.Fatal(err)
				}
			}
		})

		for _, n := range []int{1, 20, 200} {
			b.Run(fmt.Sprintf("User.GetProfileByIds/ids=%d/%s", n, metricsName), func(b *testing.B) {
				users := make([]*model.User, n)
				ids := make([]string, n)
				for i := range users {
					users[i] = &model.User{Id: model.NewId(), Username: fmt.Sprintf("user%d", i), Email: fmt.Sprintf("user%d@example.com", i)}
					ids[i] = users[i].Id
				}
				var mi einterfaces.MetricsInterface
				if withMetrics {
					mi = newBenchMetrics()
				}
				s := newBenchStore(b, mi, users, channel)
				_, err := s.User().GetProfileByIds(rctx, ids, nil, true) // warm the cache
				require.NoError(b, err)

				b.ReportAllocs()
				for b.Loop() {
					got, err := s.User().GetProfileByIds(rctx, ids, nil, true)
					if err != nil || len(got) != n {
						b.Fatalf("got %d users, err %v", len(got), err)
					}
				}
			})
		}
	}
}
