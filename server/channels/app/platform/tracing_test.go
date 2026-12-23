// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/services/tracing"
)

const unlicensedTracingLog = "Tracing is enabled but stays off"

// newTracingService runs New with tracing enabled and an endpoint that counts as contacted once
// anything connects to it.
func newTracingService(t *testing.T, update func(*model.Config), options ...Option) (ps *PlatformService, contacted <-chan struct{}, logs func() string) {
	t.Helper()
	if testing.Short() {
		t.SkipNow()
	}
	t.Setenv(LicenseEnv, "")
	dbStore, dbSettings := setupDBStore(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	connected := make(chan struct{})
	go func() {
		if conn, acceptErr := listener.Accept(); acceptErr == nil {
			_ = conn.Close()
			close(connected)
		}
	}()

	configStore := config.NewTestMemoryStore()
	cfg := configStore.Get()
	cfg.SqlSettings = *dbSettings
	*cfg.FileSettings.Directory = t.TempDir()
	*cfg.LogSettings.EnableSentry = false
	*cfg.LogSettings.EnableFile = true
	*cfg.LogSettings.FileLocation = t.TempDir()
	logFile := config.GetLogFileLocation(*cfg.LogSettings.FileLocation)
	*cfg.MetricsSettings.Enable = false
	*cfg.TracingSettings.Enable = true
	*cfg.TracingSettings.OTLPEndpoint = listener.Addr().String()
	*cfg.TracingSettings.Insecure = true
	*cfg.TracingSettings.SamplingRatio = 1
	if update != nil {
		update(cfg)
	}
	_, _, err = configStore.Set(cfg)
	require.NoError(t, err)

	options = append([]Option{
		ConfigStore(configStore),
		DisableGlobalLogger(),
	}, options...)
	ps, err = New(ServiceConfig{Store: dbStore}, options...)
	require.NoError(t, err)
	require.NoError(t, ps.Start(nil))
	t.Cleanup(func() {
		_ = ps.Shutdown()
		_ = ps.ShutdownTracing()
		_ = ps.ShutdownConfig()
	})

	return ps, connected, func() string {
		require.NoError(t, ps.Logger().Flush())
		data, readErr := os.ReadFile(logFile)
		require.NoError(t, readErr)
		require.Contains(t, string(data), "Server is initializing")
		return string(data)
	}
}

func setBuild(t *testing.T, number, enterpriseReady string) {
	oldNumber, oldReady := model.BuildNumber, model.BuildEnterpriseReady
	model.BuildNumber, model.BuildEnterpriseReady = number, enterpriseReady
	t.Cleanup(func() { model.BuildNumber, model.BuildEnterpriseReady = oldNumber, oldReady })
}

func recordTestSpan(ps *PlatformService) {
	_, span := ps.Tracing().StartSampledTrace(context.Background(), tracing.Site{}, "test")
	span.End()
}

func requireNotContacted(t *testing.T, contacted <-chan struct{}) {
	t.Helper()
	select {
	case <-contacted:
		require.Fail(t, "connected to the collector")
	default:
	}
}

func requireContacted(t *testing.T, contacted <-chan struct{}) {
	t.Helper()
	select {
	case <-contacted:
	case <-time.After(10 * time.Second):
		require.Fail(t, "didn't connect to the collector")
	}
}

func TestTracingLicense(t *testing.T) {
	t.Run("off without a license, then follows license changes", func(t *testing.T) {
		setBuild(t, "1", "true")
		ps, contacted, logs := newTracingService(t, nil, StartMetrics())

		assert.False(t, ps.tracing.Enabled())
		assert.Contains(t, logs(), unlicensedTracingLog)

		ps.SetLicense(model.NewTestLicenseWithFalseDefaults("metrics"))
		assert.False(t, ps.tracing.Enabled(), "the license lacks the metrics feature")
		recordTestSpan(ps)
		requireNotContacted(t, contacted)

		ps.SetLicense(model.NewTestLicense("metrics"))
		assert.True(t, ps.tracing.Enabled())
		recordTestSpan(ps)

		start := time.Now()
		ps.SetLicense(nil)
		assert.Less(t, time.Since(start), time.Second, "a license change doesn't wait for the flush")
		assert.False(t, ps.tracing.Enabled())
		requireContacted(t, contacted)
	})

	t.Run("on with a license at startup", func(t *testing.T) {
		setBuild(t, "1", "true")
		license := filepath.Join(t.TempDir(), "test.mattermost-license")
		require.NoError(t, os.WriteFile(license, validTestLicense, 0600))
		ps, _, logs := newTracingService(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.LicenseFileLocation = license
		}, StartMetrics())

		require.NotNil(t, ps.License())
		assert.True(t, ps.tracing.Enabled())
		assert.NotContains(t, logs(), unlicensedTracingLog)
	})

	t.Run("on in a dev build", func(t *testing.T) {
		setBuild(t, "dev", "false")
		ps, contacted, logs := newTracingService(t, nil, StartMetrics())

		assert.True(t, ps.tracing.Enabled())
		assert.NotContains(t, logs(), unlicensedTracingLog)
		recordTestSpan(ps)
		_ = ps.ShutdownTracing()
		requireContacted(t, contacted)
	})
}

func TestTracingLiveSettings(t *testing.T) {
	setBuild(t, "dev", "false")
	ps, _, _ := newTracingService(t, func(cfg *model.Config) {
		*cfg.TracingSettings.SamplingRatio = 0
	}, StartMetrics())

	header := http.Header{"Traceparent": {"00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"}}
	sampled := func() (newTrace, incoming bool) {
		_, span := ps.Tracing().StartSpan(context.Background(), tracing.Site{}, "test")
		defer span.End()
		_, request := ps.Tracing().StartRequestSpan(context.Background(), tracing.Site{}, "test", header)
		defer request.End()
		return span.Sampled(), request.Sampled()
	}

	newTrace, incoming := sampled()
	assert.False(t, newTrace)
	assert.False(t, incoming)

	ps.UpdateConfig(func(cfg *model.Config) { *cfg.TracingSettings.TrustIncomingTraceContext = true })
	newTrace, incoming = sampled()
	assert.False(t, newTrace)
	assert.True(t, incoming)

	ps.UpdateConfig(func(cfg *model.Config) { *cfg.TracingSettings.SamplingRatio = 1 })
	newTrace, _ = sampled()
	assert.True(t, newTrace)

	ps.UpdateConfig(func(cfg *model.Config) {
		*cfg.TracingSettings.Enable = false
		*cfg.TracingSettings.SamplingRatio = 0
		*cfg.TracingSettings.TrustIncomingTraceContext = false
	})
	assert.True(t, ps.Tracing().Enabled(), "turning tracing off waits for the restart")
	newTrace, incoming = sampled()
	assert.False(t, newTrace, "live settings saved together with Enable=false apply immediately")
	assert.False(t, incoming, "live settings saved together with Enable=false apply immediately")
}

func TestTracingOff(t *testing.T) {
	setBuild(t, "dev", "false")

	t.Run("disabled", func(t *testing.T) {
		ps, contacted, _ := newTracingService(t, func(cfg *model.Config) {
			*cfg.TracingSettings.Enable = false
		}, StartMetrics())

		ps.SetLicense(model.NewTestLicense("metrics"))
		assert.False(t, ps.tracing.Enabled())
		recordTestSpan(ps)
		require.NoError(t, ps.ShutdownTracing())
		requireNotContacted(t, contacted)
	})

	t.Run("one-off command", func(t *testing.T) {
		ps, _, _ := newTracingService(t, nil)
		assert.False(t, ps.tracing.Enabled())
	})
}
