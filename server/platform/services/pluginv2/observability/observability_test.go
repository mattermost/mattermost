// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package observability_test

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
)

var metricSeriesRe = regexp.MustCompile(`mattermost_pluginv2_[a-z0-9_]+`)

func collectEmittedMetricSeries(t *testing.T) map[string]bool {
	t.Helper()
	emitted := make(map[string]bool)

	// Trigger Gateway metrics so Prometheus Gather includes them.
	gateway.GatewayRPCRequestsTotal.WithLabelValues("probe", "GetPost", "OK").Inc()
	gateway.GatewayRPCDurationSeconds.WithLabelValues("probe", "GetPost").Observe(0.01)

	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, fam := range families {
		name := fam.GetName()
		if !strings.HasPrefix(name, "mattermost_pluginv2_") {
			continue
		}
		emitted[name] = true
		emitted[name+"_bucket"] = true
		emitted[name+"_sum"] = true
		emitted[name+"_count"] = true
	}

	// Trigger SDK metrics so WritePrometheus includes every SDK series.
	sm := sdk.NewSDKMetrics("probe")
	sm.ObserveRequest("MessageWillBePosted", "OK", 5*time.Millisecond)
	sm.ObservePanic("MessageWillBePosted")
	var buf bytes.Buffer
	require.NoError(t, sm.WritePrometheus(&buf))
	for _, m := range metricSeriesRe.FindAllString(buf.String(), -1) {
		emitted[m] = true
	}
	return emitted
}

func TestDashboardAndAlerts_EverySeriesExistsInCode(t *testing.T) {
	emitted := collectEmittedMetricSeries(t)
	require.NotEmpty(t, emitted)

	dashBytes, err := os.ReadFile("dashboard.json")
	require.NoError(t, err)
	var dash map[string]any
	require.NoError(t, json.Unmarshal(dashBytes, &dash), "dashboard.json must be valid JSON")

	dashSeries := metricSeriesRe.FindAllString(string(dashBytes), -1)
	require.NotEmpty(t, dashSeries)
	for _, s := range dashSeries {
		require.True(t, emitted[s], "dashboard.json references unregistered metric series %q", s)
	}

	alertBytes, err := os.ReadFile("alerts.yaml")
	require.NoError(t, err)
	alertSeries := metricSeriesRe.FindAllString(string(alertBytes), -1)
	require.NotEmpty(t, alertSeries)
	for _, s := range alertSeries {
		require.True(t, emitted[s], "alerts.yaml references unregistered metric series %q", s)
	}
}
