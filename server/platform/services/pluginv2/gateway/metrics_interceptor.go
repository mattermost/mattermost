// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package gateway

import (
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/status"
)

// The enterprise metrics service registers these, so that Mattermost's /metrics serves them.
var (
	GatewayRPCRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mattermost_pluginv2_gateway_rpc_requests_total",
			Help: "Total Plugin v2 CoreGatewayService gRPC requests handled.",
		},
		[]string{"plugin_id", "method", "code"},
	)

	GatewayRPCDurationSeconds = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mattermost_pluginv2_gateway_rpc_duration_seconds",
			Help:    "Duration of Plugin v2 CoreGatewayService gRPC requests in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"plugin_id", "method"},
	)
)

func observeGatewayRPC(pluginID, fullMethod string, err error, dur time.Duration) {
	if pluginID == "" {
		pluginID = "unknown"
	}
	method := fullMethod
	if idx := strings.LastIndex(fullMethod, "/"); idx >= 0 && idx+1 < len(fullMethod) {
		method = fullMethod[idx+1:]
	}
	code := status.Code(err).String()
	GatewayRPCRequestsTotal.WithLabelValues(pluginID, method, code).Inc()
	GatewayRPCDurationSeconds.WithLabelValues(pluginID, method).Observe(dur.Seconds())
}
