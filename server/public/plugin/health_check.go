// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	HealthCheckInterval           = 30 * time.Second // How often the health check should run
	HealthCheckDeactivationWindow = 60 * time.Minute // How long we wait for num fails to occur before deactivating the plugin
	HealthCheckPingFailLimit      = 3                // How many times we call RPC ping in a row before it is considered a failure
	HealthCheckNumRestartsLimit   = 3                // How many times we restart a plugin before we deactivate it
)

// HealthCheckTarget holds plugins that do not run in the Environment but that the health check job
// restarts under the same rules.
type HealthCheckTarget interface {
	Active() []*model.BundleInfo
	PerformHealthCheck(id string) error
	RestartPlugin(id string) error
	// DeactivateFailed stops a plugin that failed too often.
	DeactivateFailed(id string)
}

type PluginHealthCheckJob struct {
	cancel            chan struct{}
	cancelled         chan struct{}
	cancelOnce        sync.Once
	env               *Environment
	failureTimestamps sync.Map
}

// run continuously performs health checks on all active plugins, on a timer.
func (job *PluginHealthCheckJob) run() {
	mlog.Debug("Plugin health check job starting.")
	defer close(job.cancelled)

	ticker := time.NewTicker(HealthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			activePlugins := job.env.Active()
			if other := job.env.healthCheckTarget; other != nil {
				activePlugins = append(activePlugins, other.Active()...)
			}
			for _, plugin := range activePlugins {
				job.CheckPlugin(plugin.Manifest.Id)
			}
		case <-job.cancel:
			return
		}
	}
}

// CheckPlugin determines the plugin's health status, then handles the error or success case.
// If the plugin passes the health check, do nothing.
// If the plugin fails the health check, the function either restarts or deactivates the plugin, based on the quantity and frequency of its failures.
func (job *PluginHealthCheckJob) CheckPlugin(id string) {
	target := job.targetFor(id)
	err := target.PerformHealthCheck(id)
	if err == nil {
		return
	}

	mlog.Warn("Health check failed for plugin", mlog.String("plugin_id", id), mlog.Err(err))
	timestamps := job.getStoredTimestamps(id)
	timestamps = append(timestamps, time.Now())

	if shouldDeactivatePlugin(timestamps) {
		mlog.Debug("Deactivating plugin due to multiple crashes", mlog.String("plugin_id", id))
		target.DeactivateFailed(id)

		// Reset timestamp state for this plugin
		job.failureTimestamps.Delete(id)
	} else {
		mlog.Debug("Restarting plugin due to failed health check", mlog.String("plugin_id", id))
		if err := target.RestartPlugin(id); err != nil {
			mlog.Error("Failed to restart plugin", mlog.String("plugin_id", id), mlog.Err(err))
		}

		// Store this failure so we can continue to monitor the plugin
		job.failureTimestamps.Store(id, removeStaleTimestamps(timestamps))
	}
}

func (job *PluginHealthCheckJob) targetFor(id string) HealthCheckTarget {
	if other := job.env.healthCheckTarget; other != nil {
		if slices.ContainsFunc(other.Active(), func(b *model.BundleInfo) bool { return b.Manifest.Id == id }) {
			return other
		}
	}
	return job.env
}

// getStoredTimestamps returns the stored failure timestamps for a plugin.
func (job *PluginHealthCheckJob) getStoredTimestamps(id string) []time.Time {
	timestamps, ok := job.failureTimestamps.Load(id)
	if !ok {
		timestamps = []time.Time{}
	}
	return timestamps.([]time.Time)
}

func newPluginHealthCheckJob(env *Environment) *PluginHealthCheckJob {
	return &PluginHealthCheckJob{
		cancel:    make(chan struct{}),
		cancelled: make(chan struct{}),
		env:       env,
	}
}

func (job *PluginHealthCheckJob) Cancel() {
	job.cancelOnce.Do(func() {
		close(job.cancel)
	})
	<-job.cancelled
}

// shouldDeactivatePlugin determines if a plugin needs to be deactivated after the plugin has failed (HealthCheckNumRestartsLimit) times,
// within the configured time window (HealthCheckDeactivationWindow).
func shouldDeactivatePlugin(failedTimestamps []time.Time) bool {
	if len(failedTimestamps) < HealthCheckNumRestartsLimit {
		return false
	}

	index := len(failedTimestamps) - HealthCheckNumRestartsLimit
	return time.Since(failedTimestamps[index]) <= HealthCheckDeactivationWindow
}

// removeStaleTimestamps only keeps the last HealthCheckNumRestartsLimit items in timestamps.
func removeStaleTimestamps(timestamps []time.Time) []time.Time {
	if len(timestamps) > HealthCheckNumRestartsLimit {
		timestamps = timestamps[len(timestamps)-HealthCheckNumRestartsLimit:]
	}

	return timestamps
}
