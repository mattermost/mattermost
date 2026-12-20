// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"maps"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// HookTimeoutClass classifies a plugin hook into one of the four Task 4-Lite
// watchdog timeout classes (or excluded for HTTP context-managed hooks).
type HookTimeoutClass string

const (
	HookTimeoutClassExcluded    HookTimeoutClass = "excluded"
	HookTimeoutClassSync        HookTimeoutClass = "sync"
	HookTimeoutClassInteractive HookTimeoutClass = "interactive"
	HookTimeoutClassAsync       HookTimeoutClass = "async"
	HookTimeoutClassLifecycle   HookTimeoutClass = "lifecycle"

	defaultInteractiveTimeout = 60 * time.Second
	defaultAsyncTimeout       = 60 * time.Second
	defaultLifecycleTimeout   = 300 * time.Second
)

// ClassifyHookTimeout returns the Task 4-Lite timeout class for the given hook name.
// A trailing "WithRPCErr" suffix is stripped so guarded and ordinary variants share
// the exact same classification and override lookup key.
func ClassifyHookTimeout(hookName string) HookTimeoutClass {
	base := strings.TrimSuffix(hookName, "WithRPCErr")
	switch base {
	case "ServeHTTP", "ServeMetrics", "Implemented":
		return HookTimeoutClassExcluded
	case "ExecuteCommand", "FileWillBeUploaded":
		return HookTimeoutClassInteractive
	case "MessageHasBeenPosted",
		"MessageHasBeenUpdated",
		"MessageHasBeenDeleted",
		"ReactionHasBeenAdded",
		"ReactionHasBeenRemoved",
		"UserHasJoinedChannel",
		"UserHasLeftChannel",
		"UserHasJoinedTeam",
		"UserHasLeftTeam",
		"ChannelHasBeenCreated",
		"UserHasBeenCreated",
		"UserHasBeenDeactivated",
		"UserHasLoggedIn",
		"PreferencesHaveChanged",
		"PropertyValuesHaveBeenUpdated",
		"OnPluginClusterEvent",
		"OnWebSocketConnect",
		"OnWebSocketDisconnect",
		"WebSocketMessageHasBeenPosted",
		"OnLicenseChanged",
		"OnCloudLimitsUpdated":
		return HookTimeoutClassAsync
	case "OnActivate",
		"OnInstall",
		"OnDeactivate",
		"OnConfigurationChange",
		"RunDataRetention",
		"GenerateSupportData",
		"OnSendDailyTelemetry",
		"OnSharedChannelsSyncMsg",
		"OnSharedChannelsAttachmentSyncMsg",
		"OnSharedChannelsProfileImageSyncMsg":
		return HookTimeoutClassLifecycle
	default:
		return HookTimeoutClassSync
	}
}

type hookWatchdogConfig struct {
	mode                string
	syncTimeout         time.Duration
	onDeactivateTimeout time.Duration
	overrides           map[string]int
}

func defaultHookWatchdogConfig() *hookWatchdogConfig {
	return &hookWatchdogConfig{
		mode:                model.PluginSettingsDefaultHookTimeoutMode,
		syncTimeout:         time.Duration(model.PluginSettingsDefaultHookTimeoutSeconds) * time.Second,
		onDeactivateTimeout: time.Duration(model.PluginSettingsDefaultOnDeactivateTimeoutSeconds) * time.Second,
	}
}

// hookWatchdog implements the Task 4-Lite non-abandoning hook deadline watchdog.
// It never cancels or abandons net/rpc calls; it only records timeout metrics
// and emits structured slow-hook warnings when a hook exceeds its threshold.
type hookWatchdog struct {
	cfg atomic.Pointer[hookWatchdogConfig]
}

func newHookWatchdog() *hookWatchdog {
	w := &hookWatchdog{}
	w.cfg.Store(defaultHookWatchdogConfig())
	return w
}

// UpdateConfig atomically replaces the live watchdog configuration from PluginSettings.
func (w *hookWatchdog) UpdateConfig(settings model.PluginSettings) {
	next := defaultHookWatchdogConfig()
	if settings.HookTimeoutMode != nil && *settings.HookTimeoutMode != "" {
		next.mode = *settings.HookTimeoutMode
	}
	if settings.HookTimeoutSeconds != nil {
		next.syncTimeout = time.Duration(*settings.HookTimeoutSeconds) * time.Second
	}
	if settings.OnDeactivateTimeoutSeconds != nil && *settings.OnDeactivateTimeoutSeconds > 0 {
		next.onDeactivateTimeout = time.Duration(*settings.OnDeactivateTimeoutSeconds) * time.Second
	}
	if len(settings.HookTimeouts) > 0 {
		next.overrides = make(map[string]int, len(settings.HookTimeouts))
		maps.Copy(next.overrides, settings.HookTimeouts)
	}
	w.cfg.Store(next)
}

// OnDeactivateTimeout returns the configured OnDeactivate teardown wait duration.
func (w *hookWatchdog) OnDeactivateTimeout() time.Duration {
	if w == nil {
		return time.Duration(model.PluginSettingsDefaultOnDeactivateTimeoutSeconds) * time.Second
	}
	return w.cfg.Load().onDeactivateTimeout
}

// ResolveTimeout determines the effective watchdog threshold for a (pluginID, hookName) pair.
// Returns enabled=false when the watchdog is off, the hook is excluded, or an override <= 0 exempts it.
func (w *hookWatchdog) ResolveTimeout(pluginID, hookName string) (time.Duration, HookTimeoutClass, bool) {
	class := ClassifyHookTimeout(hookName)
	if w == nil || class == HookTimeoutClassExcluded {
		return 0, class, false
	}

	cfg := w.cfg.Load()
	if cfg.mode == model.PluginSettingsHookTimeoutModeOff {
		return 0, class, false
	}

	base := strings.TrimSuffix(hookName, "WithRPCErr")
	if len(cfg.overrides) > 0 {
		if secs, ok := cfg.overrides[pluginID+":"+base]; ok {
			if secs <= 0 {
				return 0, class, false
			}
			return time.Duration(secs) * time.Second, class, true
		}
		if secs, ok := cfg.overrides[pluginID]; ok {
			if secs <= 0 {
				return 0, class, false
			}
			return time.Duration(secs) * time.Second, class, true
		}
	}

	switch class {
	case HookTimeoutClassInteractive:
		return defaultInteractiveTimeout, class, true
	case HookTimeoutClassAsync:
		return defaultAsyncTimeout, class, true
	case HookTimeoutClassLifecycle:
		return defaultLifecycleTimeout, class, true
	default:
		if cfg.syncTimeout <= 0 {
			return 0, class, false
		}
		return cfg.syncTimeout, class, true
	}
}

type hookWatchdogHandle struct {
	timer    *time.Timer
	timedOut *atomic.Bool
	pluginID string
	hookName string
	timeout  time.Duration
	logger   *mlog.Logger
}

func (w *hookWatchdog) startWithTimeout(pluginID, hookName string, timeout time.Duration, class HookTimeoutClass, logger *mlog.Logger, metrics metricsInterface) hookWatchdogHandle {
	timedOut := &atomic.Bool{}
	timer := time.AfterFunc(timeout, func() {
		timedOut.Store(true)
		if metrics != nil {
			metrics.IncrementPluginHookTimeoutCounter(pluginID, hookName)
		}
		if logger != nil {
			logger.Warn("Plugin hook exceeded watchdog timeout",
				mlog.String("plugin_id", pluginID),
				mlog.String("hook_name", hookName),
				mlog.String("timeout_class", string(class)),
				mlog.Duration("timeout", timeout),
			)
		}
	})
	return hookWatchdogHandle{
		timer:    timer,
		timedOut: timedOut,
		pluginID: pluginID,
		hookName: hookName,
		timeout:  timeout,
		logger:   logger,
	}
}

// Start begins a non-abandoning watchdog timer for the hook invocation if enabled.
func (w *hookWatchdog) Start(pluginID, hookName string, logger *mlog.Logger, metrics metricsInterface) hookWatchdogHandle {
	timeout, class, enabled := w.ResolveTimeout(pluginID, hookName)
	if !enabled {
		return hookWatchdogHandle{}
	}
	return w.startWithTimeout(pluginID, hookName, timeout, class, logger, metrics)
}

// Stop cancels the watchdog timer if it has not yet fired; if it already fired,
// logs the eventual completion duration for operator diagnostics.
func (h hookWatchdogHandle) Stop(startTime time.Time) {
	if h.timer == nil {
		return
	}
	if !h.timer.Stop() && h.timedOut != nil && h.timedOut.Load() && h.logger != nil {
		h.logger.Warn("Slow plugin hook completed after watchdog timeout",
			mlog.String("plugin_id", h.pluginID),
			mlog.String("hook_name", h.hookName),
			mlog.Duration("elapsed", time.Since(startTime)),
			mlog.Duration("timeout", h.timeout),
		)
	}
}
