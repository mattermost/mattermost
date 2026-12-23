// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

func TestCallsRunsInAPodOnlyWithRTCD(t *testing.T) {
	enterprise := model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)
	cloud := model.NewTestLicenseSKU(model.LicenseShortSkuProfessional, "cloud")
	professional := model.NewTestLicenseSKU(model.LicenseShortSkuProfessional)
	const address = "https://rtcd.example.com:8045"

	for name, tc := range map[string]struct {
		pluginID string
		license  *model.License
		settings map[string]any
		env      map[string]string
		want     PluginMode
	}{
		"not configured":              {license: enterprise, want: PluginMode1InProcessV1},
		"empty setting":               {license: enterprise, settings: map[string]any{"rtcdserviceurl": " "}, want: PluginMode1InProcessV1},
		"setting":                     {license: enterprise, settings: map[string]any{"rtcdserviceurl": address}, want: PluginMode2RemoteRunner},
		"setting in its own spelling": {license: enterprise, settings: map[string]any{"RTCDServiceURL": address}, want: PluginMode2RemoteRunner},
		"environment":                 {license: enterprise, env: map[string]string{"MM_CALLS_RTCD_SERVICE_URL": address}, want: PluginMode2RemoteRunner},
		"deprecated environment":      {license: enterprise, env: map[string]string{"MM_CALLS_RTCD_URL": address}, want: PluginMode2RemoteRunner},
		"cloud license":               {license: cloud, settings: map[string]any{"rtcdserviceurl": address}, want: PluginMode2RemoteRunner},
		"license without rtcd":        {license: professional, settings: map[string]any{"rtcdserviceurl": address}, want: PluginMode1InProcessV1},
		"no license":                  {settings: map[string]any{"rtcdserviceurl": address}, want: PluginMode1InProcessV1},
		"another plugin":              {pluginID: "com.example.other", want: PluginMode2RemoteRunner},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("MM_CALLS_RTCD_SERVICE_URL", "")
			t.Setenv("MM_CALLS_RTCD_URL", "")
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			th := SetupConfig(t, func(cfg *model.Config) {
				cfg.PluginSettings.Plugins[model.PluginIdCalls] = tc.settings
				cfg.ServiceSettings.EnableDeveloper = new(false)
			})
			th.App.Srv().SetLicense(tc.license)

			entry := &registry.PluginEntry{PluginID: model.PluginIdCalls, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner}
			if tc.pluginID != "" {
				entry.PluginID = tc.pluginID
			}
			assert.Equal(t, tc.want, th.App.ch.pluginPlacement(&model.Manifest{Id: entry.PluginID}, entry))
		})
	}
}

func TestCallsSwitchesToItsPodAndBackWithRTCD(t *testing.T) {
	t.Setenv("MM_CALLS_RTCD_SERVICE_URL", "")
	t.Setenv("MM_CALLS_RTCD_URL", "")
	th := setupRunnerSwitch(t, model.PluginIdCalls)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	th.approve()
	rt := th.App.ch.GetPluginRuntime()
	start := transport.RunnerStart{Version: "1.0.0", Host: "pod", Run: model.NewId()}

	answer, err := rt.runnerMayActivate(model.PluginIdCalls, start)
	require.NoError(t, err)
	assert.Contains(t, answer.Refused, "rtcd")
	assert.True(t, rt.v1.IsActive(model.PluginIdCalls), "Calls stopped although it has to stay in Mode 1")
	assert.Nil(t, th.record())

	setAddress := func(address string) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Plugins[model.PluginIdCalls] = map[string]any{"rtcdserviceurl": address}
		})
	}
	setAddress("https://rtcd.example.com:8045")
	th.waitForYes(start)
	answer, err = rt.runnerActivated(model.PluginIdCalls, start)
	require.NoError(t, err)
	require.True(t, answer.Yes)
	require.False(t, rt.v1.IsActive(model.PluginIdCalls))

	setAddress("")
	th.waitForMode1()
	assert.Nil(t, th.record())
	answer, err = rt.runnerMayActivate(model.PluginIdCalls, start)
	require.NoError(t, err)
	assert.Contains(t, answer.Refused, "rtcd")
}
