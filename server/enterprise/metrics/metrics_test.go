// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.enterprise for license information.

package metrics

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mattermost/mattermost/server/public/model"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8"
	"github.com/mattermost/mattermost/server/v8/channels/api4"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/audit"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	seMocks "github.com/mattermost/mattermost/server/v8/platform/services/searchengine/mocks"

	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	prometheusModels "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func configureMetrics(th *api4.TestHelper) {
	th.App.Srv().SetLicense(nil) // clear license
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.MetricsSettings.Enable = true
		*cfg.MetricsSettings.ListenAddress = ":0"
	})
	th.App.Srv().SetLicense(model.NewTestLicense("metrics"))
}

func TestMetrics(t *testing.T) {
	th := api4.SetupEnterpriseWithStoreMock(t, app.StartMetrics)

	mockStore := th.App.Srv().Platform().Store.(*mocks.Store)
	mockUserStore := mocks.UserStore{}
	mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
	mockPostStore := mocks.PostStore{}
	mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
	mockSystemStore := mocks.SystemStore{}
	mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
	mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
	mockStore.On("User").Return(&mockUserStore)
	mockStore.On("Post").Return(&mockPostStore)
	mockStore.On("System").Return(&mockSystemStore)
	mockStore.On("GetDBSchemaVersion").Return(1, nil)

	configureMetrics(th)
	mi := th.App.Metrics()

	_, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	mi.IncrementHTTPRequest()
	mi.IncrementHTTPError()

	mi.IncrementPostFileAttachment(5)
	mi.IncrementPostCreate()
	mi.IncrementPostSentEmail()
	mi.IncrementPostSentPush()
	mi.IncrementPostBroadcast()

	mi.IncrementLogin()
	mi.IncrementLoginFail()

	mi.IncrementClusterRequest()
	mi.ObserveClusterRequestDuration(2.0)
	mi.IncrementClusterEventType(model.ClusterEventPublish)

	loggerCollector := mi.GetLoggerMetricsCollector()
	g, err := loggerCollector.QueueSizeGauge("_logr")
	require.NoError(t, err)
	g.Set(59)

	c, err := loggerCollector.LoggedCounter("_logr")
	require.NoError(t, err)
	c.Inc()

	c, err = loggerCollector.ErrorCounter("_logr")
	require.NoError(t, err)
	c.Inc()

	c, err = loggerCollector.DroppedCounter("_logr")
	require.NoError(t, err)
	c.Inc()

	c, err = loggerCollector.BlockedCounter("_logr")
	require.NoError(t, err)
	c.Inc()
}

func TestPluginMetrics(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()

	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	t.Run("test ObservePluginHookDuration", func(t *testing.T) {
		pluginID := "id_"
		hookName := "hook_"
		elapsed := 999.1
		m := &prometheusModels.Metric{}

		for _, success := range []bool{true, false} {
			actualMetric, err := miImpl.PluginHookTimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "hook_name": hookName, "success": strconv.FormatBool(success)})
			require.NoError(t, err)
			require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
			require.Equal(t, uint64(0), m.Histogram.GetSampleCount())
			require.Equal(t, 0.0, m.Histogram.GetSampleSum())

			mi.ObservePluginHookDuration(pluginID, hookName, success, elapsed)
			actualMetric, err = miImpl.PluginHookTimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "hook_name": hookName, "success": strconv.FormatBool(success)})
			require.NoError(t, err)
			require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
			require.Equal(t, uint64(1), m.Histogram.GetSampleCount())
			require.InDelta(t, elapsed, m.Histogram.GetSampleSum(), 0.001)
		}
	})

	t.Run("test IncrementPluginHookTimeoutCounter", func(t *testing.T) {
		pluginID := "com.example.slow"
		hookName := "MessageWillBePosted"
		m := &prometheusModels.Metric{}

		actualMetric, err := miImpl.PluginHookTimeoutsCounter.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "hook_name": hookName})
		require.NoError(t, err)
		require.NoError(t, actualMetric.Write(m))
		require.Equal(t, 0.0, m.Counter.GetValue())

		mi.IncrementPluginHookTimeoutCounter(pluginID, hookName)
		mi.IncrementPluginHookTimeoutCounter(pluginID, hookName)
		actualMetric, err = miImpl.PluginHookTimeoutsCounter.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "hook_name": hookName})
		require.NoError(t, err)
		require.NoError(t, actualMetric.Write(m))
		require.Equal(t, 2.0, m.Counter.GetValue())
	})

	t.Run("test ObservePluginAPIDuration", func(t *testing.T) {
		pluginID := "id_"
		apiName := "api_"
		elapsed := 999.1
		m := &prometheusModels.Metric{}

		for _, success := range []bool{true, false} {
			actualMetric, err := miImpl.PluginAPITimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "api_name": apiName, "success": strconv.FormatBool(success)})
			require.NoError(t, err)
			require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
			require.Equal(t, uint64(0), m.Histogram.GetSampleCount())
			require.Equal(t, 0.0, m.Histogram.GetSampleSum())

			mi.ObservePluginAPIDuration(pluginID, apiName, success, elapsed)
			actualMetric, err = miImpl.PluginAPITimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID, "api_name": apiName, "success": strconv.FormatBool(success)})
			require.NoError(t, err)
			require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
			require.Equal(t, uint64(1), m.Histogram.GetSampleCount())
			require.InDelta(t, elapsed, m.Histogram.GetSampleSum(), 0.001)
		}
	})

	t.Run("test ObservePluginMultiHookIterationDuration", func(t *testing.T) {
		pluginID := "id_"
		elapsed := 999.1
		m := &prometheusModels.Metric{}

		actualMetric, err := miImpl.PluginMultiHookTimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID})
		require.NoError(t, err)
		require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
		require.Equal(t, uint64(0), m.Histogram.GetSampleCount())
		require.Equal(t, 0.0, m.Histogram.GetSampleSum())

		mi.ObservePluginMultiHookIterationDuration(pluginID, elapsed)
		actualMetric, err = miImpl.PluginMultiHookTimeHistogram.GetMetricWith(prometheus.Labels{"plugin_id": pluginID})
		require.NoError(t, err)
		require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
		require.Equal(t, uint64(1), m.Histogram.GetSampleCount())
		require.InDelta(t, elapsed, m.Histogram.GetSampleSum(), 0.001)
	})

	t.Run("test ObservePluginMultiHookDuration", func(t *testing.T) {
		elapsed := 50.0
		m := &prometheusModels.Metric{}

		require.NoError(t, miImpl.PluginMultiHookServerTimeHistogram.Write(m))
		require.InDelta(t, 0.0, m.Histogram.GetSampleSum(), 0.001)

		mi.ObservePluginMultiHookDuration(elapsed)
		require.NoError(t, miImpl.PluginMultiHookServerTimeHistogram.Write(m))
		require.InDelta(t, elapsed, m.Histogram.GetSampleSum(), 0.001)
	})
}

func TestPluginEventBusMetrics(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()
	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	const (
		publisher  = "publisher"
		subscriber = "subscriber"
		event      = "publisher/item_created"
	)
	mi.IncrementPluginEventEmit(publisher, event)
	mi.IncrementPluginEventDelivery(subscriber, event)
	mi.IncrementPluginEventDrop(subscriber, event, "queue_full")
	mi.IncrementPluginEventTimeout(subscriber, event)
	mi.IncrementPluginEventRefusal(publisher, "depth")
	mi.IncrementPluginEventActionCall(subscriber, publisher, "create_item", "ok")
	mi.ObservePluginEventQueueWait(subscriber, 0.25)
	mi.ObservePluginEventDeliveryLatency(subscriber, event, 0.5)
	mi.SetPluginEventQueueDepth(subscriber, 3)
	mi.SetPluginEventStuckCalls(subscriber, 2)
	mi.ObservePluginEventActionCallDuration(publisher, "create_item", 0.1)
	mi.ObservePluginEventFanout(publisher, event, 2)
	mi.SetPluginEventStuckActionCalls(publisher, 1)

	// series maps each event bus metric family to its series, keyed by their sorted labels.
	series := func(t *testing.T) map[string]map[string]*prometheusModels.Metric {
		t.Helper()
		families, err := miImpl.Registry.Gather()
		require.NoError(t, err)
		out := map[string]map[string]*prometheusModels.Metric{}
		for _, family := range families {
			if !strings.HasPrefix(family.GetName(), "mattermost_plugin_event_") {
				continue
			}
			out[family.GetName()] = map[string]*prometheusModels.Metric{}
			for _, metric := range family.GetMetric() {
				var labels []string
				for _, label := range metric.GetLabel() {
					labels = append(labels, label.GetName()+"="+label.GetValue())
				}
				out[family.GetName()][strings.Join(labels, ",")] = metric
			}
		}
		return out
	}

	got := series(t)
	for name, want := range map[string]struct {
		labels string
		value  float64
	}{
		"mattermost_plugin_event_emits_total":        {"event=" + event + ",plugin_id=" + publisher, 1},
		"mattermost_plugin_event_deliveries_total":   {"event=" + event + ",plugin_id=" + subscriber, 1},
		"mattermost_plugin_event_drops_total":        {"event=" + event + ",plugin_id=" + subscriber + ",reason=queue_full", 1},
		"mattermost_plugin_event_timeouts_total":     {"event=" + event + ",plugin_id=" + subscriber, 1},
		"mattermost_plugin_event_refusals_total":     {"limit=depth,plugin_id=" + publisher, 1},
		"mattermost_plugin_event_action_calls_total": {"action=create_item,plugin_id=" + subscriber + ",result=ok,target_plugin_id=" + publisher, 1},
		"mattermost_plugin_event_queue_depth":        {"plugin_id=" + subscriber, 3},
		"mattermost_plugin_event_stuck_calls":        {"plugin_id=" + subscriber, 2},
		"mattermost_plugin_event_stuck_action_calls": {"target_plugin_id=" + publisher, 1},
	} {
		metric := got[name][want.labels]
		require.NotNil(t, metric, "%s has a series with %s; got %v", name, want.labels, got[name])
		assert.Equal(t, want.value, metric.GetCounter().GetValue()+metric.GetGauge().GetValue(), name)
	}
	for name, labels := range map[string]string{
		"mattermost_plugin_event_queue_wait_seconds":           "plugin_id=" + subscriber,
		"mattermost_plugin_event_delivery_latency_seconds":     "event=" + event + ",plugin_id=" + subscriber,
		"mattermost_plugin_event_action_call_duration_seconds": "action=create_item,target_plugin_id=" + publisher,
		"mattermost_plugin_event_fanout":                       "event=" + event + ",plugin_id=" + publisher,
	} {
		metric := got[name][labels]
		require.NotNil(t, metric, "%s has a series with %s; got %v", name, labels, got[name])
		assert.Equal(t, uint64(1), metric.GetHistogram().GetSampleCount(), name)
	}

	mi.ResetPluginEventSubscriber(subscriber)
	got = series(t)
	assert.Empty(t, got["mattermost_plugin_event_queue_depth"], "a retired subscriber's gauges are removed")
	assert.Empty(t, got["mattermost_plugin_event_stuck_calls"])
	assert.NotEmpty(t, got["mattermost_plugin_event_deliveries_total"], "counters are kept")
}

func TestMobileMetrics(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()

	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	ttcc := []struct {
		name         string
		histogramVec *prometheus.HistogramVec
		observeFunc  func(string, float64)
	}{
		{
			name:         "load duration",
			histogramVec: miImpl.MobileClientLoadDuration,
			observeFunc:  mi.ObserveMobileClientLoadDuration,
		},
		{
			name:         "channel switch duration",
			histogramVec: miImpl.MobileClientChannelSwitchDuration,
			observeFunc:  mi.ObserveMobileClientChannelSwitchDuration,
		},
		{
			name:         "team switch duration",
			histogramVec: miImpl.MobileClientTeamSwitchDuration,
			observeFunc:  mi.ObserveMobileClientTeamSwitchDuration,
		},
	}

	for _, tc := range ttcc {
		t.Run(tc.name, func(t *testing.T) {
			m := &prometheusModels.Metric{}
			elapsed := 999.1

			for _, platform := range []string{"ios", "android"} {
				actualMetric, err := tc.histogramVec.GetMetricWith(prometheus.Labels{"platform": platform})
				require.NoError(t, err)
				require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
				require.Equal(t, uint64(0), m.Histogram.GetSampleCount())
				require.Equal(t, 0.0, m.Histogram.GetSampleSum())

				tc.observeFunc(platform, elapsed)
				actualMetric, err = tc.histogramVec.GetMetricWith(prometheus.Labels{"platform": platform})
				require.NoError(t, err)
				require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
				require.Equal(t, uint64(1), m.Histogram.GetSampleCount())
				require.InDelta(t, elapsed, m.Histogram.GetSampleSum(), 0.001)
			}
		})
	}
}

func TestExtractDBCluster(t *testing.T) {
	testCases := []struct {
		description         string
		driver              string
		connectionStr       string
		expectedClusterName string
	}{
		{
			description:         "postgres full",
			driver:              "postgres",
			connectionStr:       "postgres://user1234:password1234@rds-cluster-multitenant-1234-postgres.cluster-abcd.us-east-1.rds.amazonaws.com:5432/cloud?connect_timeout=10",
			expectedClusterName: "rds-cluster-multitenant-1234-postgres",
		},
		{
			description:         "postgres no credentials",
			driver:              "postgres",
			connectionStr:       "postgres://rds-cluster-multitenant-1234-postgres.cluster-abcd.us-east-1.rds.amazonaws.com:5432/cloud?connect_timeout=10",
			expectedClusterName: "rds-cluster-multitenant-1234-postgres",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			host, err := extractDBCluster(tc.driver, tc.connectionStr)
			require.NoError(t, err)

			require.Equal(t, tc.expectedClusterName, host)
		})
	}
}

func TestSearchEngineStatusGauge(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()

	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	readGauge := func() float64 {
		m := &prometheusModels.Metric{}
		require.NoError(t, miImpl.SearchEngineStatusGauge.Write(m))
		return m.Gauge.GetValue()
	}

	setEngine := func(t *testing.T, engine *seMocks.SearchEngineInterface) {
		t.Helper()
		miImpl.Platform.SearchEngine.ElasticsearchEngine = engine
		t.Cleanup(func() {
			miImpl.Platform.SearchEngine.ElasticsearchEngine = nil
		})
	}

	t.Run("nil engine returns 1", func(t *testing.T) {
		miImpl.Platform.SearchEngine.ElasticsearchEngine = nil
		require.Equal(t, 1.0, readGauge())
	})

	t.Run("disabled engine returns 1", func(t *testing.T) {
		esMock := &seMocks.SearchEngineInterface{}
		esMock.On("IsEnabled").Return(false)
		setEngine(t, esMock)
		require.Equal(t, 1.0, readGauge())
	})

	t.Run("enabled healthy engine returns 1", func(t *testing.T) {
		esMock := &seMocks.SearchEngineInterface{}
		esMock.On("IsEnabled").Return(true)
		esMock.On("IsHealthy").Return(true)
		setEngine(t, esMock)
		require.Equal(t, 1.0, readGauge())
	})

	t.Run("enabled unhealthy engine returns 0", func(t *testing.T) {
		esMock := &seMocks.SearchEngineInterface{}
		esMock.On("IsEnabled").Return(true)
		esMock.On("IsHealthy").Return(false)
		setEngine(t, esMock)
		require.Equal(t, 0.0, readGauge())
	})
}

func TestObserveClusterReliableFallbackLength(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()

	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	event := model.ClusterEvent("ws_event")
	length := 42
	m := &prometheusModels.Metric{}

	t.Run("labels are correct", func(t *testing.T) {
		_, err := miImpl.ClusterReliableFallbackLength.GetMetricWith(prometheus.Labels{"event": "x"})
		require.NoError(t, err, "expected 'event' to be a registered label")
		_, err = miImpl.ClusterReliableFallbackLength.GetMetricWith(prometheus.Labels{"wrong_label": "x"})
		require.Error(t, err, "expected no label other than 'event' to be registered")
	})

	t.Run("metric is registered and initialized at 0", func(t *testing.T) {
		actualMetric, err := miImpl.ClusterReliableFallbackLength.GetMetricWith(prometheus.Labels{"event": string(event)})
		require.NoError(t, err)
		require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
		require.Equal(t, uint64(0), m.Histogram.GetSampleCount())
		require.Equal(t, 0.0, m.Histogram.GetSampleSum())
	})

	t.Run("metric can be observed and the registered value is correct", func(t *testing.T) {
		mi.ObserveClusterReliableFallbackLength(event, length)

		actualMetric, err := miImpl.ClusterReliableFallbackLength.GetMetricWith(prometheus.Labels{"event": string(event)})
		require.NoError(t, err)
		require.NoError(t, actualMetric.(prometheus.Histogram).Write(m))
		require.Equal(t, uint64(1), m.Histogram.GetSampleCount())
		require.InDelta(t, float64(length), m.Histogram.GetSampleSum(), 0.001)
	})
}

func TestMergeLabels(t *testing.T) {
	t.Run("combines both maps", func(t *testing.T) {
		got := mergeLabels(map[string]string{"a": "1"}, map[string]string{"b": "2"})
		require.Equal(t, prometheus.Labels{"a": "1", "b": "2"}, got)
	})

	t.Run("extra takes precedence over base", func(t *testing.T) {
		got := mergeLabels(map[string]string{"a": "1"}, map[string]string{"a": "2"})
		require.Equal(t, prometheus.Labels{"a": "2"}, got)
	})

	t.Run("handles nil maps", func(t *testing.T) {
		require.Equal(t, prometheus.Labels{}, mergeLabels(nil, nil))
	})
}

func TestNormalizeDisconnectErrCode(t *testing.T) {
	supported := []string{"1000", "1005", "1006", "1016", "4000", "4001"}
	for _, code := range supported {
		require.Equal(t, code, normalizeDisconnectErrCode(code))
	}

	unsupported := []string{
		"", "unknown", "abc", "999", "1017", "3000", "4002", "5000", "-1000",
		"+1000", "01000", "001000", " 1000", "1000 ", "1e3", "1000.0",
		strings.Repeat("0", 1500) + "1000",
		strings.Repeat("9", 100),
	}
	for _, code := range unsupported {
		require.Equal(t, "unknown", normalizeDisconnectErrCode(code), "code %q", code)
	}
}

func TestWebsocketReconnectMetricsCardinality(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics).InitBasic(t)

	configureMetrics(th)
	miImpl, ok := th.App.Metrics().(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", th.App.Metrics()))

	countSeries := func(c prometheus.Collector) int {
		ch := make(chan prometheus.Metric)
		go func() {
			c.Collect(ch)
			close(ch)
		}()
		n := 0
		for range ch {
			n++
		}
		return n
	}

	sumCounter := func(c prometheus.Collector) float64 {
		ch := make(chan prometheus.Metric)
		go func() {
			c.Collect(ch)
			close(ch)
		}()
		total := 0.0
		for metric := range ch {
			m := &prometheusModels.Metric{}
			require.NoError(t, metric.Write(m))
			total += m.GetCounter().GetValue()
		}
		return total
	}

	url := fmt.Sprintf("ws://localhost:%v", th.App.Srv().ListenAddr.Port) + model.APIURLSuffix + "/websocket"
	header := http.Header{"Authorization": []string{"Bearer " + th.Client.AuthToken}}
	reconnect := func(rawCode string) {
		query := "?connection_id=" + model.NewId() + "&sequence_number=1&disconnect_err_code=" + rawCode
		ws, _, err := websocket.DefaultDialer.Dial(url+query, header)
		require.NoError(t, err)
		require.NoError(t, ws.Close())
	}

	reconnect("1000")
	require.Eventually(t, func() bool {
		return countSeries(miImpl.WebSocketReconnectCounter) > 0 && countSeries(miImpl.WebSocketReconnectFailureCounter) > 0
	}, 5*time.Second, 20*time.Millisecond)
	baseReconnect := countSeries(miImpl.WebSocketReconnectCounter)
	baseFailure := countSeries(miImpl.WebSocketReconnectFailureCounter)
	baseReconnectTotal := sumCounter(miImpl.WebSocketReconnectCounter)
	baseFailureTotal := sumCounter(miImpl.WebSocketReconnectFailureCounter)

	rawCodes := []string{"%2B1000", "01000", "001000", strings.Repeat("0", 500) + "1000", "%2B0001000", "abc", "5000"}
	for _, rawCode := range rawCodes {
		reconnect(rawCode)
	}

	expected := float64(len(rawCodes))
	require.Eventually(t, func() bool {
		return sumCounter(miImpl.WebSocketReconnectCounter) >= baseReconnectTotal+expected &&
			sumCounter(miImpl.WebSocketReconnectFailureCounter) >= baseFailureTotal+expected
	}, 5*time.Second, 20*time.Millisecond)

	require.LessOrEqual(t, countSeries(miImpl.WebSocketReconnectCounter), baseReconnect+1)
	require.LessOrEqual(t, countSeries(miImpl.WebSocketReconnectFailureCounter), baseFailure+1)
}

func TestServerInfo(t *testing.T) {
	th := api4.SetupEnterprise(t, app.StartMetrics)

	configureMetrics(th)
	mi := th.App.Metrics()

	miImpl, ok := mi.(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", mi))

	m := &prometheusModels.Metric{}
	require.NoError(t, miImpl.ServerInfo.Write(m))

	t.Run("gauge value is always 1", func(t *testing.T) {
		require.Equal(t, 1.0, m.Gauge.GetValue())
	})

	t.Run("carries the build information as labels", func(t *testing.T) {
		labels := map[string]string{}
		for _, pair := range m.GetLabel() {
			labels[pair.GetName()] = pair.GetValue()
		}
		for key, want := range map[string]string{
			"version":               model.CurrentVersion,
			"build_number":          model.BuildNumber,
			"build_hash":            model.BuildHash,
			"build_hash_enterprise": model.BuildHashEnterprise,
		} {
			require.Contains(t, labels, key)
			require.Equal(t, want, labels[key])
		}
	})
}

// loggingMetricsByTarget returns the value of each logging metric series, keyed by metric name and target.
func loggingMetricsByTarget(t *testing.T, miImpl *MetricsInterfaceImpl) map[string]map[string]float64 {
	t.Helper()

	families, err := miImpl.Registry.Gather()
	require.NoError(t, err)

	byName := map[string]map[string]float64{}
	for _, family := range families {
		if !strings.HasPrefix(family.GetName(), "mattermost_logging_logger_") {
			continue
		}
		byTarget := map[string]float64{}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "target" {
					byTarget[label.GetValue()] = metric.GetCounter().GetValue() + metric.GetGauge().GetValue()
				}
			}
		}
		byName[family.GetName()] = byTarget
	}
	return byName
}

func TestAuditLoggerMetrics(t *testing.T) {
	// Metrics and the audit target must be configured before the server starts, because audit
	// targets are only configured once in NewServer.
	t.Setenv("MM_METRICSSETTINGS_ENABLE", "true")
	t.Setenv("MM_METRICSSETTINGS_LISTENADDRESS", ":0")
	t.Setenv(config.AdditionalAuditTargetsEnv, fmt.Sprintf(
		`{"audit_file":{"type":"file","format":"json","levels":[{"id":%d,"name":%q}],"options":{"filename":%q}}}`,
		mlog.LvlAuditAPI.ID, mlog.LvlAuditAPI.Name, filepath.Join(t.TempDir(), "audit.log"),
	))

	th := api4.SetupEnterprise(t, app.StartMetrics)

	miImpl, ok := th.App.Metrics().(*MetricsInterfaceImpl)
	require.True(t, ok, fmt.Sprintf("App.Metrics is not *MetricsInterfaceImpl, but %T", th.App.Metrics()))

	const loggedTotal = "mattermost_logging_logger_logged_total"
	auditTarget := audit.MetricsTargetPrefix + "audit_file"
	auditQueue := audit.MetricsTargetPrefix + "_logr"

	require.NoError(t, th.App.Srv().Audit.Flush())
	before := loggingMetricsByTarget(t, miImpl)[loggedTotal]

	th.App.Srv().Audit.LogRecord(mlog.LvlAuditAPI, model.AuditRecord{EventName: "test"})
	require.NoError(t, th.App.Srv().Audit.Flush())

	metrics := loggingMetricsByTarget(t, miImpl)
	require.Equal(t, before[auditTarget]+1, metrics[loggedTotal][auditTarget])
	require.Equal(t, before[auditQueue]+1, metrics[loggedTotal][auditQueue], "audit logger's own queue should be counted separately from the main logger's")

	for _, name := range []string{
		"mattermost_logging_logger_queue_used",
		loggedTotal,
		"mattermost_logging_logger_error_total",
		"mattermost_logging_logger_dropped_total",
		"mattermost_logging_logger_blocked_total",
	} {
		require.Contains(t, metrics[name], auditTarget, name)
		require.NotContains(t, metrics[name], "audit_file", "%s: audit targets should not be reported under their unprefixed name", name)
	}
}

func TestPluginV2GatewayMetricsAreServed(t *testing.T) {
	th := api4.SetupEnterpriseWithStoreMock(t, app.StartMetrics)
	mi := New(th.App.Srv().Platform(), "", "")

	for _, c := range []prometheus.Collector{gateway.GatewayRPCRequestsTotal, gateway.GatewayRPCDurationSeconds} {
		var already prometheus.AlreadyRegisteredError
		require.ErrorAs(t, mi.Registry.Register(c), &already)
	}
}

func TestPluginV2DashboardAndAlertsUseServedMetrics(t *testing.T) {
	gateway.GatewayRPCRequestsTotal.WithLabelValues("probe", "GetPost", "OK").Inc()
	gateway.GatewayRPCDurationSeconds.WithLabelValues("probe", "GetPost").Observe(0.01)

	series := regexp.MustCompile(`mattermost_pluginv2_[a-z0-9_]+`)
	served := map[string]bool{}
	scrape := func(body string) {
		for _, name := range series.FindAllString(body, -1) {
			served[name] = true
		}
	}

	// Core's part, which TestPluginV2GatewayMetricsAreServed finds in the server's registry.
	core := prometheus.NewRegistry()
	core.MustRegister(gateway.GatewayRPCRequestsTotal, gateway.GatewayRPCDurationSeconds)
	rec := httptest.NewRecorder()
	promhttp.HandlerFor(core, promhttp.HandlerOpts{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	scrape(rec.Body.String())

	// The plugin's /metrics.
	plugin := sdk.NewServer(nil)
	plugin.Metrics().ObserveRequest("MessageWillBePosted", "OK", 5*time.Millisecond)
	plugin.Metrics().ObservePanic("MessageWillBePosted")
	addr, err := plugin.StartProbeServer("127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = plugin.Close() })
	resp, err := http.Get("http://" + addr + "/metrics")
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	scrape(string(body))

	for _, file := range []string{"dashboard.json", "alerts.yaml"} {
		raw, err := os.ReadFile(filepath.Join(server.GetPackagePath(), "platform/services/pluginv2/observability", file))
		require.NoError(t, err)
		used := series.FindAllString(string(raw), -1)
		require.NotEmpty(t, used, file)
		for _, name := range used {
			require.True(t, served[name], "%s uses %s, which nothing serves", file, name)
		}
		if strings.HasSuffix(file, ".json") {
			require.True(t, json.Valid(raw))
		}
	}
}
