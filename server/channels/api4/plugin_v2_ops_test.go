// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
)

func TestPluginV2BreakGlassAndDiagnosticsAPI(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
	})

	ctx := context.Background()

	t.Run("suspend plugin filters is local-mode only", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.SuspendPluginFilters(ctx, "com.mattermost.guard")
		require.Error(t, err)
		assert.NotEqual(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("local suspend filters clears fail-closed entries", func(t *testing.T) {
		th.App.EvaluatePluginV2Consent(contract.SurfaceSystemConsole, &model.Manifest{Id: "com.mattermost.guard"}) // starts the v2 services
		fs := th.Server.PluginV2FilterStore()
		require.NotNil(t, fs)

		pluginID := "com.mattermost.dead-guard"
		fs.RegisterStatic(filters.HookFilterEntry{
			PluginID:   pluginID,
			HookName:   "MessageWillBePosted",
			FailPolicy: filters.FailClosed,
		})
		fs.RegisterStatic(filters.HookFilterEntry{
			PluginID:   pluginID,
			HookName:   "MessageWillBeUpdated",
			FailPolicy: filters.FailOpen,
		})

		res, resp, err := th.LocalClient.SuspendPluginFilters(ctx, pluginID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, pluginID, res.PluginId)
		require.Equal(t, 1, res.SuspendedFilters)

		active, closed, suspended := fs.SummaryForPlugin(pluginID)
		assert.Equal(t, 1, active)
		assert.Equal(t, 0, closed)
		assert.Equal(t, 1, suspended)
	})

	t.Run("local break-glass disable suspends fail-closed filters even if plugin not installed", func(t *testing.T) {
		fs := th.Server.PluginV2FilterStore()
		require.NotNil(t, fs)

		pluginID := "com.mattermost.crash-loop-plugin"
		fs.RegisterStatic(filters.HookFilterEntry{
			PluginID:   pluginID,
			HookName:   "MessageWillBePosted",
			FailPolicy: filters.FailClosed,
		})

		resp, err := th.LocalClient.DisablePlugin(ctx, pluginID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		active, closed, suspended := fs.SummaryForPlugin(pluginID)
		assert.Equal(t, 0, active)
		assert.Equal(t, 0, closed)
		assert.Equal(t, 1, suspended)
	})

	t.Run("v2 status and db endpoints enforce sysconsole read permissions", func(t *testing.T) {
		_, resp, err := th.Client.GetPluginV2Statuses(ctx, "")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = th.Client.GetPluginV2DBStatus(ctx, "")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = th.Client.RunPluginV2DBDoctor(ctx, "")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("system admin and local client can query v2 status, db status, and db doctor", func(t *testing.T) {
		statuses, resp, err := th.SystemAdminClient.GetPluginV2Statuses(ctx, "")
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, statuses)

		dbStatuses, resp, err := th.SystemAdminClient.GetPluginV2DBStatus(ctx, "")
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, dbStatuses)

		report, resp, err := th.LocalClient.RunPluginV2DBDoctor(ctx, "")
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, report)
		require.NotEmpty(t, report.Checks)
	})
}
