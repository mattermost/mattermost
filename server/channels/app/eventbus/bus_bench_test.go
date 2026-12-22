// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// benchHooks keeps nothing from deliveries, so a long benchmark doesn't grow memory.
type benchHooks struct {
	*fakeHooks
}

func (benchHooks) OnEvent(string, *model.EventDelivery) error { return nil }

// newBenchBus builds a bus without root rate limits, logs or metrics.
func newBenchBus(b *testing.B) *testBus {
	b.Helper()
	logger, err := mlog.NewLogger()
	require.NoError(b, err)
	return newTestBusWith(b, func(o *Options) {
		o.Hooks = benchHooks{o.Hooks.(*fakeHooks)}
		o.Logger = logger
		o.Metrics = noopMetrics{}
		o.Settings = func() Settings { return Settings{RootRate: 1e12, RootBurst: 1 << 30} }
	})
}

// BenchmarkEmit measures matching an emit against many subscriptions, using exact, group and
// wildcard patterns. One subscription matches.
func BenchmarkEmit(b *testing.B) {
	misses := []string{
		publisherID + "/item_deleted",
		publisherID + "/missing/*",
		publisher2ID + "/*",
	}
	for _, n := range []int{1, 100, 1000} {
		b.Run(strconv.Itoa(n)+"_subscriptions", func(b *testing.B) {
			tb := newBenchBus(b)
			tb.registerItemEvents(b)
			require.NoError(b, tb.SetSubscriptions(subscriberID, []model.EventSubscription{{ID: "match", Event: publisherID + "/item_created"}}, model.SubscriptionOptions{}))
			for i := 1; i < n; i++ {
				id := "com.example.subscriber-" + strconv.Itoa(i)
				require.NoError(b, tb.SetSubscriptions(id, []model.EventSubscription{{ID: "miss", Event: misses[i%len(misses)]}}, model.SubscriptionOptions{}))
			}
			payload := itemPayload("bench")

			b.ReportAllocs()
			for b.Loop() {
				if err := tb.Emit(publisherID, "item_created", payload, "", nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkDispatchFanout measures an emit that every subscriber matches, through an exact, a
// group or a wildcard pattern. Deliveries past a full queue are dropped, which is part of the cost.
func BenchmarkDispatchFanout(b *testing.B) {
	patterns := []string{
		publisherID + "/item_created",
		publisherID + "/items/*",
		publisherID + "/*",
	}
	for _, n := range []int{1, 10, 100} {
		b.Run(strconv.Itoa(n)+"_subscribers", func(b *testing.B) {
			tb := newBenchBus(b)
			tb.registerItemEvents(b)
			for i := range n {
				id := "com.example.subscriber-" + strconv.Itoa(i)
				require.NoError(b, tb.SetSubscriptions(id, []model.EventSubscription{{ID: "s", Event: patterns[i%len(patterns)]}},
					model.SubscriptionOptions{Workers: DefaultMaxWorkers, QueueSize: DefaultMaxQueueSize}))
			}
			payload := itemPayload("bench")

			b.ReportAllocs()
			for b.Loop() {
				if err := tb.Emit(publisherID, "item_created", payload, "", nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkCauseMintParse(b *testing.B) {
	tb := newBenchBus(b)
	claims := causeClaims{
		Kind:      causeKindDelivery,
		ID:        model.NewId(),
		TraceID:   model.NewId(),
		Hop:       3,
		PluginID:  subscriberID,
		ExpiresAt: tb.clock.Now().Add(time.Hour).UnixMilli(),
		Path:      []string{publisherID + "/item_created", subscriberID + ">" + publisherID + "/create_item", publisherID + "/item_processed"},
	}
	cause, err := tb.causes.mint(claims)
	require.NoError(b, err)

	b.Run("mint", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := tb.causes.mint(claims); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("parse", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := tb.causes.parse(cause); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkExpiringCounterCharge(b *testing.B) {
	now := func() time.Time { return time.Unix(1_700_000_000, 0) }
	const keys = 10_000
	names := make([]string, keys)
	for i := range names {
		names[i] = "trace-" + strconv.Itoa(i)
	}

	b.Run("below capacity", func(b *testing.B) {
		c := newExpiringCounter(now)
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			c.charge(names[i%keys], 1<<30, time.Hour)
			i++
		}
	})
	b.Run("at capacity", func(b *testing.B) {
		c := newExpiringCounter(now)
		c.maxKeys = keys
		for _, name := range names {
			c.charge(name, 1<<30, time.Hour)
		}
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			// Every charge is a new key, so the counter keeps evicting.
			c.charge("new-"+strconv.Itoa(i), 1<<30, time.Hour)
			i++
		}
	})
}
