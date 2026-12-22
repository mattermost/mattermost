// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestPluginV2DBDoctorReadsTheApproval(t *testing.T) {
	const pluginID = "com.example.reports"
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.EnablePluginV2 = true
		*cfg.PluginSettings.AllowPrivilegedPlugins = true
	})
	require.NoError(t, th.Server.ensurePluginV2Services())
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: pluginID, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2,
		Endpoints: []string{"127.0.0.1:1"}, DatabaseAccess: "all_tables",
	}))
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()

	check := func(name string) *model.PluginV2DBDoctorCheck {
		report, err := th.App.RunPluginV2DBDoctor(t.Context(), pluginID)
		require.NoError(t, err)
		for _, c := range report.Checks {
			if c.PluginId == pluginID && c.Check == name {
				return c
			}
		}
		require.Fail(t, "missing check", name)
		return nil
	}
	assert.Equal(t, "fail", check("privileged_approval").Status)
	// The test server connects as a superuser.
	assert.Equal(t, "fail", check("all_tables_access").Status)

	_, err := th.App.ApprovePluginV2PermissionsFromAPI(t.Context(), pluginID, "admin", &model.PluginV2ApproveRequest{PrivilegedAcknowledged: true})
	require.NoError(t, err)
	assert.Equal(t, "pass", check("privileged_approval").Status)

	statuses, err := th.App.GetPluginV2DBStatus(pluginID)
	require.NoError(t, err)
	require.Len(t, statuses, 1)
	assert.True(t, statuses[0].PrivilegedApproved)
	assert.False(t, statuses[0].Provisioned)
}
