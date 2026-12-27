// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	prometheusModels "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// TestLabelValuesOrder checks that the methods passing label values by
// position put each value on the right label: every label gets a distinct
// value, and the series looked up by label name must hold the one recorded
// observation. It also checks that recording does not allocate.
func TestLabelValuesOrder(t *testing.T) {
	mi := setupMetricsWithStoreMock(t)

	// observations returns the sample count of a histogram or the value of a
	// counter or gauge.
	observations := func(t *testing.T, m prometheus.Metric) float64 {
		t.Helper()
		var dto prometheusModels.Metric
		require.NoError(t, m.Write(&dto))
		switch {
		case dto.Histogram != nil:
			return float64(dto.Histogram.GetSampleCount())
		case dto.Counter != nil:
			return dto.Counter.GetValue()
		default:
			return dto.Gauge.GetValue()
		}
	}

	notificationType := model.NotificationType("type_value")
	reason := model.NotificationReason("reason_value")

	tests := []struct {
		name   string
		record func()
		series func() prometheus.Metric
	}{
		{
			name:   "ObserveStoreMethodDuration",
			record: func() { mi.ObserveStoreMethodDuration("method_value", "success_value", 1) },
			series: func() prometheus.Metric {
				return mi.StoreTimesHistograms.With(prometheus.Labels{"method": "method_value", "success": "success_value"}).(prometheus.Metric)
			},
		},
		{
			name: "ObserveAPIEndpointDuration",
			record: func() {
				mi.ObserveAPIEndpointDuration("handler_value", "method_value", "status_value", "client_value", "context_value", 1)
			},
			series: func() prometheus.Metric {
				return mi.APITimesHistograms.With(prometheus.Labels{
					"handler":           "handler_value",
					"method":            "method_value",
					"status_code":       "status_value",
					"origin_client":     "client_value",
					"page_load_context": "context_value",
				}).(prometheus.Metric)
			},
		},
		{
			name:   "ObserveRedisEndpointDuration",
			record: func() { mi.ObserveRedisEndpointDuration("cache_value", "operation_value", 1) },
			series: func() prometheus.Metric {
				return mi.RedisTimesHistograms.With(prometheus.Labels{"cache_name": "cache_value", "operation": "operation_value"}).(prometheus.Metric)
			},
		},
		{
			name:   "IncrementEtagMissCounter",
			record: func() { mi.IncrementEtagMissCounter("route_value") },
			series: func() prometheus.Metric { return mi.EtagMissCounters.With(prometheus.Labels{"route": "route_value"}) },
		},
		{
			name:   "IncrementEtagHitCounter",
			record: func() { mi.IncrementEtagHitCounter("route_value") },
			series: func() prometheus.Metric { return mi.EtagHitCounters.With(prometheus.Labels{"route": "route_value"}) },
		},
		{
			name:   "IncrementMemCacheHitCounter",
			record: func() { mi.IncrementMemCacheHitCounter("increment_cache_value") },
			series: func() prometheus.Metric {
				return mi.MemCacheHitCounters.With(prometheus.Labels{"name": "increment_cache_value"})
			},
		},
		{
			name:   "IncrementMemCacheMissCounter",
			record: func() { mi.IncrementMemCacheMissCounter("increment_cache_value") },
			series: func() prometheus.Metric {
				return mi.MemCacheMissCounters.With(prometheus.Labels{"name": "increment_cache_value"})
			},
		},
		{
			name:   "AddMemCacheHitCounter",
			record: func() { mi.AddMemCacheHitCounter("add_cache_value", 1) },
			series: func() prometheus.Metric {
				return mi.MemCacheHitCounters.With(prometheus.Labels{"name": "add_cache_value"})
			},
		},
		{
			name:   "AddMemCacheMissCounter",
			record: func() { mi.AddMemCacheMissCounter("add_cache_value", 1) },
			series: func() prometheus.Metric {
				return mi.MemCacheMissCounters.With(prometheus.Labels{"name": "add_cache_value"})
			},
		},
		{
			name:   "IncrementMemCacheInvalidationCounter",
			record: func() { mi.IncrementMemCacheInvalidationCounter("cache_value") },
			series: func() prometheus.Metric {
				return mi.MemCacheInvalidationCounters.With(prometheus.Labels{"name": "cache_value"})
			},
		},
		{
			name:   "IncrementWebsocketEvent",
			record: func() { mi.IncrementWebsocketEvent("event_value") },
			series: func() prometheus.Metric {
				return mi.WebsocketEventCounters.With(prometheus.Labels{"type": "event_value"})
			},
		},
		{
			name:   "IncrementWebSocketBroadcastBufferSize",
			record: func() { mi.IncrementWebSocketBroadcastBufferSize("hub_value", 1) },
			series: func() prometheus.Metric {
				return mi.WebSocketBroadcastBufferGauge.With(prometheus.Labels{"hub": "hub_value"})
			},
		},
		{
			name: "DecrementWebSocketBroadcastBufferSize",
			record: func() {
				mi.IncrementWebSocketBroadcastBufferSize("other_hub_value", 2)
				mi.DecrementWebSocketBroadcastBufferSize("other_hub_value", 1)
			},
			series: func() prometheus.Metric {
				return mi.WebSocketBroadcastBufferGauge.With(prometheus.Labels{"hub": "other_hub_value"})
			},
		},
		{
			name:   "ObservePluginHookDuration",
			record: func() { mi.ObservePluginHookDuration("plugin_value", "hook_value", true, 1) },
			series: func() prometheus.Metric {
				return mi.PluginHookTimeHistogram.With(prometheus.Labels{"plugin_id": "plugin_value", "hook_name": "hook_value", "success": "true"}).(prometheus.Metric)
			},
		},
		{
			name:   "ObservePluginMultiHookIterationDuration",
			record: func() { mi.ObservePluginMultiHookIterationDuration("plugin_value", 1) },
			series: func() prometheus.Metric {
				return mi.PluginMultiHookTimeHistogram.With(prometheus.Labels{"plugin_id": "plugin_value"}).(prometheus.Metric)
			},
		},
		{
			name:   "ObservePluginAPIDuration",
			record: func() { mi.ObservePluginAPIDuration("plugin_value", "api_value", true, 1) },
			series: func() prometheus.Metric {
				return mi.PluginAPITimeHistogram.With(prometheus.Labels{"plugin_id": "plugin_value", "api_name": "api_value", "success": "true"}).(prometheus.Metric)
			},
		},
		{
			name:   "IncrementNotificationCounter",
			record: func() { mi.IncrementNotificationCounter(notificationType, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationTotalCounters.With(prometheus.Labels{"type": "type_value", "platform": "android"})
			},
		},
		{
			name:   "IncrementNotificationAckCounter",
			record: func() { mi.IncrementNotificationAckCounter(notificationType, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationAckCounters.With(prometheus.Labels{"type": "type_value", "platform": "android"})
			},
		},
		{
			name:   "IncrementNotificationSuccessCounter",
			record: func() { mi.IncrementNotificationSuccessCounter(notificationType, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationSuccessCounters.With(prometheus.Labels{"type": "type_value", "platform": "android"})
			},
		},
		{
			name:   "IncrementNotificationErrorCounter",
			record: func() { mi.IncrementNotificationErrorCounter(notificationType, reason, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationErrorCounters.With(prometheus.Labels{"type": "type_value", "reason": "reason_value", "platform": "android"})
			},
		},
		{
			name:   "IncrementNotificationNotSentCounter",
			record: func() { mi.IncrementNotificationNotSentCounter(notificationType, reason, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationNotSentCounters.With(prometheus.Labels{"type": "type_value", "reason": "reason_value", "platform": "android"})
			},
		},
		{
			name:   "IncrementNotificationUnsupportedCounter",
			record: func() { mi.IncrementNotificationUnsupportedCounter(notificationType, reason, "android") },
			series: func() prometheus.Metric {
				return mi.NotificationUnsupportedCounters.With(prometheus.Labels{"type": "type_value", "reason": "reason_value", "platform": "android"})
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.record()
			require.Equal(t, 1.0, observations(t, tc.series()))

			// These methods run on hot paths; once the series exists,
			// recording to it must not allocate. Background goroutines
			// started by the server setup may allocate; AllocsPerRun averages
			// (with integer division) over the runs, so a large run count
			// absorbs that noise.
			require.Zero(t, testing.AllocsPerRun(5000, tc.record))
		})
	}
}

func BenchmarkLabelValues(b *testing.B) {
	mi := &MetricsInterfaceImpl{
		StoreTimesHistograms:      prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "store"}, []string{"method", "success"}),
		APITimesHistograms:        prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "api"}, []string{"handler", "method", "status_code", "origin_client", "page_load_context"}),
		PluginHookTimeHistogram:   prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "hook"}, []string{"plugin_id", "hook_name", "success"}),
		WebsocketEventCounters:    prometheus.NewCounterVec(prometheus.CounterOpts{Name: "ws"}, []string{"type"}),
		NotificationTotalCounters: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "notification"}, []string{"type", "platform"}),
		MemCacheHitCounters:       prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mem_hit"}, []string{"name"}),
		MemCacheMissCounters:      prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mem_miss"}, []string{"name"}),
	}

	benchmarks := map[string]func(){
		"ObserveStoreMethodDuration": func() { mi.ObserveStoreMethodDuration("ChannelStore.Get", "true", 0.001) },
		"ObserveAPIEndpointDuration": func() {
			mi.ObserveAPIEndpointDuration("getChannel", "GET", "200", "web", "page_load", 0.01)
		},
		"ObservePluginHookDuration":    func() { mi.ObservePluginHookDuration("com.example.plugin", "MessageWillBePosted", true, 0.001) },
		"IncrementWebsocketEvent":      func() { mi.IncrementWebsocketEvent(model.WebsocketEventPosted) },
		"IncrementNotificationCounter": func() { mi.IncrementNotificationCounter(model.NotificationTypeWebsocket, model.NotificationNoPlatform) },
		"IncrementMemCacheHitCounter":  func() { mi.IncrementMemCacheHitCounter("User") },
		"IncrementMemCacheMissCounter": func() { mi.IncrementMemCacheMissCounter("User") },
		"AddMemCacheHitCounter":        func() { mi.AddMemCacheHitCounter("User", 200) },
		"AddMemCacheMissCounter":       func() { mi.AddMemCacheMissCounter("User", 200) },
	}
	for name, f := range benchmarks {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				f()
			}
		})
	}

	b.Run("IncrementMemCacheHitCounter/parallel", func(b *testing.B) {
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				mi.IncrementMemCacheHitCounter("User")
			}
		})
	})
}
