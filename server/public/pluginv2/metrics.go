// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// SDKMetrics tracks per-method SDK gRPC server metrics labeled by plugin_id.
type SDKMetrics struct {
	mu       sync.RWMutex
	pluginID string
	requests map[string]int64
	panics   map[string]int64
	durSum   map[string]float64
}

// NewSDKMetrics creates a metrics recorder labeled with pluginID.
func NewSDKMetrics(pluginID string) *SDKMetrics {
	if strings.TrimSpace(pluginID) == "" {
		pluginID = "unknown"
	}
	return &SDKMetrics{
		pluginID: pluginID,
		requests: make(map[string]int64),
		panics:   make(map[string]int64),
		durSum:   make(map[string]float64),
	}
}

// PluginID returns the plugin_id label attached to all metric series.
func (m *SDKMetrics) PluginID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.pluginID
}

// SetPluginID updates the plugin_id label attached to all metric series.
func (m *SDKMetrics) SetPluginID(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	m.mu.Lock()
	m.pluginID = id
	m.mu.Unlock()
}

// ObserveRequest records a completed gRPC hook invocation.
func (m *SDKMetrics) ObserveRequest(method, code string, dur time.Duration) {
	key := method + "|" + code
	m.mu.Lock()
	m.requests[key]++
	m.durSum[method] += dur.Seconds()
	m.mu.Unlock()
}

// ObservePanic records a recovered panic in a gRPC hook handler.
func (m *SDKMetrics) ObservePanic(method string) {
	m.mu.Lock()
	m.panics[method]++
	m.mu.Unlock()
}

// PanicCount returns total recovered panics for a method (or all methods when method == "").
func (m *SDKMetrics) PanicCount(method string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if method != "" {
		return m.panics[method]
	}
	var total int64
	for _, n := range m.panics {
		total += n
	}
	return total
}

// WritePrometheus writes all SDK metric series in Prometheus text exposition format,
// ensuring every series carries the plugin_id label.
func (m *SDKMetrics) WritePrometheus(w io.Writer) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	pid := escapePromLabel(m.pluginID)

	for _, k := range slices.Sorted(maps.Keys(m.requests)) {
		method, code, _ := strings.Cut(k, "|")
		if _, err := fmt.Fprintf(w, "mattermost_pluginv2_sdk_hook_requests_total{plugin_id=%q,method=%q,code=%q} %d\n",
			pid, escapePromLabel(method), escapePromLabel(code), m.requests[k]); err != nil {
			return err
		}
	}

	for _, method := range slices.Sorted(maps.Keys(m.durSum)) {
		if _, err := fmt.Fprintf(w, "mattermost_pluginv2_sdk_hook_duration_seconds_sum{plugin_id=%q,method=%q} %.6f\n",
			pid, escapePromLabel(method), m.durSum[method]); err != nil {
			return err
		}
	}

	for _, method := range slices.Sorted(maps.Keys(m.panics)) {
		if _, err := fmt.Fprintf(w, "mattermost_pluginv2_sdk_panics_total{plugin_id=%q,method=%q} %d\n",
			pid, escapePromLabel(method), m.panics[method]); err != nil {
			return err
		}
	}
	return nil
}

func escapePromLabel(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}
