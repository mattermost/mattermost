// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

type watchdogTestMetrics struct {
	timeoutCh   chan string
	timeoutHits atomic.Int64
}

func newWatchdogTestMetrics() *watchdogTestMetrics {
	return &watchdogTestMetrics{timeoutCh: make(chan string, 16)}
}

func (m *watchdogTestMetrics) ObservePluginHookDuration(pluginID, hookName string, success bool, elapsed float64) {
}

func (m *watchdogTestMetrics) IncrementPluginHookTimeoutCounter(pluginID, hookName string) {
	m.timeoutHits.Add(1)
	select {
	case m.timeoutCh <- pluginID + ":" + hookName:
	default:
	}
}

func (m *watchdogTestMetrics) ObservePluginMultiHookIterationDuration(pluginID string, elapsed float64) {
}
func (m *watchdogTestMetrics) ObservePluginMultiHookDuration(elapsed float64) {}
func (m *watchdogTestMetrics) ObservePluginAPIDuration(pluginID, apiName string, success bool, elapsed float64) {
}

func TestClassifyHookTimeout(t *testing.T) {
	tests := []struct {
		hook  string
		class HookTimeoutClass
	}{
		{"ServeHTTP", HookTimeoutClassExcluded},
		{"ServeMetrics", HookTimeoutClassExcluded},
		{"Implemented", HookTimeoutClassExcluded},
		{"MessageWillBePosted", HookTimeoutClassSync},
		{"MessageWillBePostedWithRPCErr", HookTimeoutClassSync},
		{"MessageWillBeUpdatedWithRPCErr", HookTimeoutClassSync},
		{"ChannelMemberWillBeAddedWithRPCErr", HookTimeoutClassSync},
		{"UserWillLogIn", HookTimeoutClassSync},
		{"NotificationWillBePushed", HookTimeoutClassSync},
		{"ExecuteCommand", HookTimeoutClassInteractive},
		{"FileWillBeUploaded", HookTimeoutClassInteractive},
		{"MessageHasBeenPosted", HookTimeoutClassAsync},
		{"ReactionHasBeenAdded", HookTimeoutClassAsync},
		{"OnPluginClusterEvent", HookTimeoutClassAsync},
		{"OnActivate", HookTimeoutClassLifecycle},
		{"OnDeactivate", HookTimeoutClassLifecycle},
		{"OnConfigurationChange", HookTimeoutClassLifecycle},
		{"RunDataRetention", HookTimeoutClassLifecycle},
		{"GenerateSupportData", HookTimeoutClassLifecycle},
		{"OnSendDailyTelemetry", HookTimeoutClassLifecycle},
		{"OnSharedChannelsSyncMsg", HookTimeoutClassLifecycle},
	}

	for _, tc := range tests {
		require.Equal(t, tc.class, ClassifyHookTimeout(tc.hook), "hook=%s", tc.hook)
	}
}

func TestHookWatchdogResolveTimeout(t *testing.T) {
	w := newHookWatchdog()

	// Defaults (log mode, 30/60/60/300s).
	d, cls, ok := w.ResolveTimeout("github", "MessageWillBePosted")
	require.True(t, ok)
	require.Equal(t, HookTimeoutClassSync, cls)
	require.Equal(t, 30*time.Second, d)

	d, cls, ok = w.ResolveTimeout("jira", "ExecuteCommand")
	require.True(t, ok)
	require.Equal(t, HookTimeoutClassInteractive, cls)
	require.Equal(t, 60*time.Second, d)

	d, cls, ok = w.ResolveTimeout("mattermost-ai", "MessageHasBeenPosted")
	require.True(t, ok)
	require.Equal(t, HookTimeoutClassAsync, cls)
	require.Equal(t, 60*time.Second, d)

	d, cls, ok = w.ResolveTimeout("playbooks", "OnActivate")
	require.True(t, ok)
	require.Equal(t, HookTimeoutClassLifecycle, cls)
	require.Equal(t, 300*time.Second, d)

	_, cls, ok = w.ResolveTimeout("github", "ServeHTTP")
	require.False(t, ok)
	require.Equal(t, HookTimeoutClassExcluded, cls)

	// Per-plugin and per-plugin:hook overrides + exempt (0 / -1) + live reload.
	modeLog := model.PluginSettingsHookTimeoutModeLog
	syncSecs := 15
	deactSecs := 45
	w.UpdateConfig(model.PluginSettings{
		HookTimeoutMode:            &modeLog,
		HookTimeoutSeconds:         &syncSecs,
		OnDeactivateTimeoutSeconds: &deactSecs,
		HookTimeouts: map[string]int{
			"mattermost-ai":              120,
			"github:MessageWillBePosted": 45,
			"com.mattermost.calls":       0,
			"boards:MessageWillBePosted": -1,
		},
	})

	require.Equal(t, 45*time.Second, w.OnDeactivateTimeout())

	d, _, ok = w.ResolveTimeout("other", "MessageWillBePosted")
	require.True(t, ok)
	require.Equal(t, 15*time.Second, d)

	d, _, ok = w.ResolveTimeout("mattermost-ai", "MessageHasBeenPosted")
	require.True(t, ok)
	require.Equal(t, 120*time.Second, d)

	// WithRPCErr inherits base hook override.
	d, _, ok = w.ResolveTimeout("github", "MessageWillBePostedWithRPCErr")
	require.True(t, ok)
	require.Equal(t, 45*time.Second, d)

	// 0 and -1 exempt the plugin/hook.
	_, _, ok = w.ResolveTimeout("com.mattermost.calls", "NotificationWillBePushed")
	require.False(t, ok)
	_, _, ok = w.ResolveTimeout("boards", "MessageWillBePostedWithRPCErr")
	require.False(t, ok)

	// Off mode disables all watchdogs immediately on live reload.
	modeOff := model.PluginSettingsHookTimeoutModeOff
	w.UpdateConfig(model.PluginSettings{HookTimeoutMode: &modeOff})
	_, _, ok = w.ResolveTimeout("github", "MessageWillBePosted")
	require.False(t, ok)
}

func TestHookWatchdogNonAbandoningBehavior(t *testing.T) {
	w := newHookWatchdog()
	m := newWatchdogTestMetrics()

	// The 20ms watchdog fires while the hook is still running.
	start := time.Now()
	h := w.startWithTimeout("com.example.slow", "MessageWillBePosted", 20*time.Millisecond, HookTimeoutClassSync, nil, m)

	select {
	case key := <-m.timeoutCh:
		require.Equal(t, "com.example.slow:MessageWillBePosted", key)
	case <-time.After(1 * time.Second):
		t.Fatal("expected watchdog timeout metric to fire")
	}

	// Hook finishes after timeout; Stop completes cleanly without panicking or cancelling work.
	time.Sleep(15 * time.Millisecond)
	h.Stop(start)
	require.Equal(t, int64(1), m.timeoutHits.Load())

	// Fast hook cancels timer before firing -> 0 timeout metrics.
	startFast := time.Now()
	hFast := w.startWithTimeout("com.example.fast", "MessageWillBePosted", 500*time.Millisecond, HookTimeoutClassSync, nil, m)
	hFast.Stop(startFast)
	time.Sleep(25 * time.Millisecond)
	require.Equal(t, int64(1), m.timeoutHits.Load())
}

func BenchmarkHookWatchdogLayer(b *testing.B) {
	w := newHookWatchdog()
	m := newWatchdogTestMetrics()

	b.Run("off", func(b *testing.B) {
		modeOff := model.PluginSettingsHookTimeoutModeOff
		w.UpdateConfig(model.PluginSettings{HookTimeoutMode: &modeOff})
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			h := w.Start("github", "MessageWillBePosted", nil, m)
			h.Stop(start)
		}
	})

	b.Run("log", func(b *testing.B) {
		modeLog := model.PluginSettingsHookTimeoutModeLog
		w.UpdateConfig(model.PluginSettings{HookTimeoutMode: &modeLog})
		b.ResetTimer()
		for b.Loop() {
			start := time.Now()
			h := w.Start("github", "MessageWillBePosted", nil, m)
			h.Stop(start)
		}
	})
}

func TestHooksTimerLayerCoversAllHooks(t *testing.T) {
	var _ Hooks = (*hooksTimerLayer)(nil)

	hooksType := reflect.TypeFor[Hooks]()
	layerType := reflect.TypeFor[*hooksTimerLayer]()
	require.Greater(t, hooksType.NumMethod(), 0)
	for method := range hooksType.Methods() {
		_, ok := layerType.MethodByName(method.Name)
		require.True(t, ok, "hooksTimerLayer missing wrapper for Hooks.%s", method.Name)
	}
}

func TestPluginV2SettingsAndFlagDefaults(t *testing.T) {
	var cfg model.Config
	cfg.SetDefaults()

	require.NotNil(t, cfg.PluginSettings.EnablePluginV2)
	require.False(t, *cfg.PluginSettings.EnablePluginV2)
	require.NotNil(t, cfg.PluginSettings.EnablePluginV2Mode3)
	require.False(t, *cfg.PluginSettings.EnablePluginV2Mode3)
	require.NotNil(t, cfg.PluginSettings.AllowPrivilegedPlugins)
	require.False(t, *cfg.PluginSettings.AllowPrivilegedPlugins)
	require.NotNil(t, cfg.PluginSettings.AllowedPrivilegedCapabilities)
	require.Empty(t, cfg.PluginSettings.AllowedPrivilegedCapabilities)
	require.False(t, cfg.FeatureFlags.PluginV2Gateway)
}

func TestManifestDatabaseAccessValidation(t *testing.T) {
	for _, access := range []string{"", "all_tables"} {
		m := &model.Manifest{
			Id:   "com.example.valid",
			Name: "Valid Plugin",
			Permissions: &model.ManifestPermissions{
				DatabaseAccess: access,
			},
		}
		require.NoError(t, m.IsValid(), "expected %q to be valid", access)
	}
	for access, wantErr := range map[string]string{
		"own_tables": "not supported yet",
		"none":       "invalid database_access",
		"privileged": "invalid database_access",
		"ALL_TABLES": "invalid database_access",
	} {
		m := &model.Manifest{
			Id:   "com.example.invalid",
			Name: "Invalid Plugin",
			Permissions: &model.ManifestPermissions{
				DatabaseAccess: access,
			},
		}
		require.ErrorContains(t, m.IsValid(), wantErr, access)
	}
}
