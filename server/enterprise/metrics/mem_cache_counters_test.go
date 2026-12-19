// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMemCacheTestMetrics(t *testing.T) *MetricsInterfaceImpl {
	t.Helper()
	mi := &MetricsInterfaceImpl{Registry: prometheus.NewRegistry()}
	mi.MemCacheMissCounters = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: MetricsNamespace,
		Subsystem: MetricsSubsystemCaching,
		Name:      "mem_miss_total",
		Help:      "The total number of cache misses",
	}, []string{"name"})
	mi.MemCacheHitCounters = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: MetricsNamespace,
		Subsystem: MetricsSubsystemCaching,
		Name:      "mem_hit_total",
		Help:      "The total number of cache hits",
	}, []string{"name"})
	mi.Registry.MustRegister(mi.MemCacheMissCounters, mi.MemCacheHitCounters)
	return mi
}

func TestMemCacheHitMissCounters(t *testing.T) {
	t.Run("values match a known sequence of hits and misses", func(t *testing.T) {
		mi := newMemCacheTestMetrics(t)

		mi.IncrementMemCacheHitCounter("User")
		mi.IncrementMemCacheHitCounter("User")
		mi.IncrementMemCacheMissCounter("User")
		mi.AddMemCacheHitCounter("User", 5)
		mi.AddMemCacheMissCounter("User", 3)
		mi.IncrementMemCacheHitCounter("Channel")
		mi.AddMemCacheMissCounter("Status", 200)

		assert.Equal(t, 7.0, testutil.ToFloat64(mi.MemCacheHitCounters.WithLabelValues("User")))
		assert.Equal(t, 4.0, testutil.ToFloat64(mi.MemCacheMissCounters.WithLabelValues("User")))
		assert.Equal(t, 1.0, testutil.ToFloat64(mi.MemCacheHitCounters.WithLabelValues("Channel")))
		assert.Equal(t, 200.0, testutil.ToFloat64(mi.MemCacheMissCounters.WithLabelValues("Status")))
	})

	t.Run("only the names used are exported", func(t *testing.T) {
		mi := newMemCacheTestMetrics(t)

		mi.IncrementMemCacheHitCounter("User")
		mi.IncrementMemCacheMissCounter("Channel")

		assert.Equal(t, 1, testutil.CollectAndCount(mi.MemCacheHitCounters))
		assert.Equal(t, 1, testutil.CollectAndCount(mi.MemCacheMissCounters))
	})

	t.Run("counters resolved before and after first use are the same series", func(t *testing.T) {
		mi := newMemCacheTestMetrics(t)

		mi.IncrementMemCacheHitCounter("User")
		mi.MemCacheHitCounters.WithLabelValues("User").Inc()
		mi.IncrementMemCacheHitCounter("User")

		assert.Equal(t, 3.0, testutil.ToFloat64(mi.MemCacheHitCounters.WithLabelValues("User")))
		assert.Equal(t, 1, testutil.CollectAndCount(mi.MemCacheHitCounters))
	})

	t.Run("no allocations once a name has been seen", func(t *testing.T) {
		mi := newMemCacheTestMetrics(t)
		mi.IncrementMemCacheHitCounter("User")
		mi.IncrementMemCacheMissCounter("User")

		tests := map[string]func(){
			"IncrementMemCacheHitCounter":  func() { mi.IncrementMemCacheHitCounter("User") },
			"IncrementMemCacheMissCounter": func() { mi.IncrementMemCacheMissCounter("User") },
			"AddMemCacheHitCounter":        func() { mi.AddMemCacheHitCounter("User", 3) },
			"AddMemCacheMissCounter":       func() { mi.AddMemCacheMissCounter("User", 3) },
		}
		for name, f := range tests {
			require.Zero(t, testing.AllocsPerRun(100, f), name)
		}
	})
}

func BenchmarkMemCacheCounters(b *testing.B) {
	newMI := func() *MetricsInterfaceImpl {
		mi := &MetricsInterfaceImpl{}
		mi.MemCacheHitCounters = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mem_hit_total"}, []string{"name"})
		mi.MemCacheMissCounters = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "mem_miss_total"}, []string{"name"})
		return mi
	}

	benchmarks := map[string]func(mi *MetricsInterfaceImpl){
		"IncrementMemCacheHitCounter":  func(mi *MetricsInterfaceImpl) { mi.IncrementMemCacheHitCounter("User") },
		"IncrementMemCacheMissCounter": func(mi *MetricsInterfaceImpl) { mi.IncrementMemCacheMissCounter("User") },
		"AddMemCacheHitCounter":        func(mi *MetricsInterfaceImpl) { mi.AddMemCacheHitCounter("User", 200) },
		"AddMemCacheMissCounter":       func(mi *MetricsInterfaceImpl) { mi.AddMemCacheMissCounter("User", 200) },
	}
	for name, f := range benchmarks {
		b.Run(name, func(b *testing.B) {
			mi := newMI()
			b.ReportAllocs()
			for b.Loop() {
				f(mi)
			}
		})
	}

	b.Run("IncrementMemCacheHitCounter/parallel", func(b *testing.B) {
		mi := newMI()
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				mi.IncrementMemCacheHitCounter("User")
			}
		})
	})
}
