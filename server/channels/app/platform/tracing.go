// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"os"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const tracingFlushTimeout = 5 * time.Second

// isMetricsLicensed reports whether Prometheus metrics and tracing are available.
func isMetricsLicensed(license *model.License) bool {
	return (license != nil && *license.Features.Metrics) || model.BuildNumber == "dev"
}

// Tracing returns the service that creates spans. It is never nil, and does nothing while tracing
// is off.
func (ps *PlatformService) Tracing() *tracing.Service {
	return ps.tracing
}

// initTracing starts tracing if it is enabled and licensed, and follows later license changes.
func (ps *PlatformService) initTracing() {
	settings := ps.Config().TracingSettings

	hostname, err := os.Hostname()
	if err != nil {
		ps.logger.Warn("Failed to get the hostname for traces", mlog.Err(err))
	}
	ps.tracing = tracing.New(settings, tracing.Identity{
		Version:   model.CurrentVersion,
		BuildHash: model.BuildHash,
		Role:      ps.processRole,
		Hostname:  hostname,
		ClusterID: ps.GetClusterId(),
	}, ps.logger)

	// One-off commands don't set startMetrics, and get neither metrics nor traces.
	if !*settings.Enable || !ps.startMetrics {
		return
	}

	if !isMetricsLicensed(ps.License()) {
		ps.logger.Warn("Tracing is enabled but stays off, because it needs a license that includes performance monitoring")
	}
	ps.updateTracing()

	ps.AddConfigListener(func(_, newConfig *model.Config) {
		// Turning tracing off needs a restart. Until then, it keeps its last settings.
		if *newConfig.TracingSettings.Enable {
			ps.tracing.UpdateSettings(newConfig.TracingSettings)
		}
	})
	ps.AddLicenseListener(func(_, _ *model.License) {
		ps.updateTracing()
	})
}

// updateTracing starts or stops tracing to match the current license.
func (ps *PlatformService) updateTracing() {
	// Makes concurrent license changes end with the state of the last one.
	ps.tracingLicenseMut.Lock()
	defer ps.tracingLicenseMut.Unlock()

	if isMetricsLicensed(ps.License()) {
		if err := ps.tracing.Start(); err != nil {
			ps.logger.Error("Failed to start tracing", mlog.Err(err))
		}
		return
	}

	if !ps.tracing.Enabled() {
		return
	}

	ps.logger.Warn("Tracing is stopped, because the license no longer includes performance monitoring")
	flush := ps.tracing.Stop()
	// In the background, so that a slow collector doesn't hold up the license change.
	ps.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), tracingFlushTimeout)
		defer cancel()
		if err := flush(ctx); err != nil {
			ps.logger.Warn("Failed to send the remaining traces", mlog.Err(err))
		}
	})
}

// ShutdownTracing turns tracing off for good, and waits a limited time for the remaining spans to be
// sent. Call it after everything that creates spans has stopped.
func (ps *PlatformService) ShutdownTracing() error {
	ctx, cancel := context.WithTimeout(context.Background(), tracingFlushTimeout)
	defer cancel()
	return ps.tracing.Shutdown(ctx)
}
