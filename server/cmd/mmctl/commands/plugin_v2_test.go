// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"net/http"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlUnitTestSuite) TestPluginFiltersSuspendCmd() {
	s.Run("LocalOnlyPrecheck is wired on suspend command", func() {
		s.Require().NotNil(PluginFiltersSuspendCmd.PreRun)
	})

	s.Run("Suspend fail-closed filters for one plugin", func() {
		printer.Clean()
		pluginID := "com.mattermost.dlp-guard"

		s.client.
			EXPECT().
			SuspendPluginFilters(context.TODO(), pluginID).
			Return(&model.PluginFilterSuspendResponse{
				PluginId:         pluginID,
				SuspendedFilters: 2,
			}, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginFiltersSuspendCmd)
		err := pluginFiltersSuspendCmdF(s.client, cmd, []string{pluginID})
		s.Require().NoError(err)
		s.Require().Empty(printer.GetErrorLines())
		s.Require().Equal([]any{"Suspended 2 fail-closed filter(s) for plugin: com.mattermost.dlp-guard"}, printer.GetLines())
	})

	s.Run("Suspend fail-closed filters with JSON output", func() {
		printer.Clean()
		pluginID := "com.mattermost.dlp-guard"
		expected := &model.PluginFilterSuspendResponse{
			PluginId:         pluginID,
			SuspendedFilters: 1,
		}

		s.client.
			EXPECT().
			SuspendPluginFilters(context.TODO(), pluginID).
			Return(expected, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := &cobra.Command{}
		cmd.Flags().Bool("json", true, "")
		err := pluginFiltersSuspendCmdF(s.client, cmd, []string{pluginID})
		s.Require().NoError(err)
		s.Require().Empty(printer.GetErrorLines())
		s.Require().Equal([]any{expected}, printer.GetLines())
	})

	s.Run("Suspend multiple plugins with partial error", func() {
		printer.Clean()
		mockErr := errors.New("socket error")

		s.client.
			EXPECT().
			SuspendPluginFilters(context.TODO(), "ok-plugin").
			Return(&model.PluginFilterSuspendResponse{
				PluginId:         "ok-plugin",
				SuspendedFilters: 1,
			}, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		s.client.
			EXPECT().
			SuspendPluginFilters(context.TODO(), "bad-plugin").
			Return(nil, &model.Response{StatusCode: http.StatusInternalServerError}, mockErr).
			Times(1)

		cmd := newTestCmd(s.T(), PluginFiltersSuspendCmd)
		err := pluginFiltersSuspendCmdF(s.client, cmd, []string{"ok-plugin", "bad-plugin"})
		s.Require().ErrorContains(err, "socket error")
		s.Require().Equal([]any{"Suspended 1 fail-closed filter(s) for plugin: ok-plugin"}, printer.GetLines())
		s.Require().Equal([]string{"Unable to suspend filters for plugin: bad-plugin. Error: socket error"}, printer.GetErrorLines())
	})
}

func (s *MmctlUnitTestSuite) TestPluginV2StatusCmd() {
	s.Run("Plain output with all diagnostic fields", func() {
		printer.Clean()
		diagnostics := []*model.PluginV2Diagnostic{
			{
				PluginId:         "com.mattermost.plugin-jira",
				Name:             "Jira",
				Version:          "4.1.0",
				Enabled:          true,
				State:            model.PluginStateRunning,
				StateName:        "running",
				Mode:             "mode4-v2-remote-mtls",
				Runtime:          "native",
				ProtocolVersion:  2,
				Placement:        "remote",
				DatabaseAccess:   "",
				IsolationLevel:   "none",
				Endpoints:        []string{"10.0.1.10:8443", "10.0.1.11:8443"},
				Health:           "healthy",
				ActiveFilters:    2,
				ClosedFilters:    1,
				SuspendedFilters: 0,
			},
			{
				PluginId:         "com.mattermost.plugin-boards",
				Name:             "Boards",
				Version:          "9.0.0",
				Enabled:          true,
				State:            model.PluginStateFailedToStart,
				StateName:        "failed_to_start",
				Mode:             "mode2-v1-remote-runner",
				Runtime:          "runner",
				ProtocolVersion:  1,
				Placement:        "remote",
				DatabaseAccess:   "all_tables",
				IsolationLevel:   "shared",
				Endpoints:        []string{},
				Health:           "unhealthy",
				HealthError:      "connection refused",
				ActiveFilters:    0,
				ClosedFilters:    0,
				SuspendedFilters: 1,
			},
		}

		s.client.
			EXPECT().
			GetPluginV2Statuses(context.TODO(), "").
			Return(diagnostics, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginV2StatusCmd)
		err := pluginV2StatusCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 2)
		s.Require().Equal(
			"com.mattermost.plugin-jira: mode=mode4-v2-remote-mtls runtime=native database_access=none health=healthy state=running endpoints=[10.0.1.10:8443,10.0.1.11:8443] filters=(active=2 closed=1 suspended=0)",
			printer.GetLines()[0],
		)
		s.Require().Equal(
			`com.mattermost.plugin-boards: mode=mode2-v1-remote-runner runtime=runner database_access=all_tables health=unhealthy state=failed_to_start endpoints=[none] filters=(active=0 closed=0 suspended=1) error="connection refused"`,
			printer.GetLines()[1],
		)
	})

	s.Run("Filter by single plugin ID in JSON mode", func() {
		printer.Clean()
		diagnostics := []*model.PluginV2Diagnostic{
			{
				PluginId:       "com.mattermost.plugin-jira",
				Mode:           "mode4-v2-remote-mtls",
				Runtime:        "native",
				DatabaseAccess: "",
				Health:         "healthy",
			},
		}

		s.client.
			EXPECT().
			GetPluginV2Statuses(context.TODO(), "com.mattermost.plugin-jira").
			Return(diagnostics, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := &cobra.Command{}
		cmd.Flags().Bool("json", true, "")
		err := pluginV2StatusCmdF(s.client, cmd, []string{"com.mattermost.plugin-jira"})
		s.Require().NoError(err)
		s.Require().Equal([]any{diagnostics}, printer.GetLines())
	})

	s.Run("Empty plugin list", func() {
		printer.Clean()
		s.client.
			EXPECT().
			GetPluginV2Statuses(context.TODO(), "").
			Return([]*model.PluginV2Diagnostic{}, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginV2StatusCmd)
		err := pluginV2StatusCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Equal([]any{"No plugins found"}, printer.GetLines())
	})

	s.Run("API error", func() {
		printer.Clean()
		s.client.
			EXPECT().
			GetPluginV2Statuses(context.TODO(), "").
			Return(nil, &model.Response{StatusCode: http.StatusInternalServerError}, errors.New("boom")).
			Times(1)

		cmd := newTestCmd(s.T(), PluginV2StatusCmd)
		err := pluginV2StatusCmdF(s.client, cmd, nil)
		s.Require().EqualError(err, "unable to get plugin v2 status: boom")
	})

	s.Run("plugin list --v2 delegates to v2 diagnostics", func() {
		printer.Clean()
		diagnostics := []*model.PluginV2Diagnostic{
			{
				PluginId:       "com.mattermost.plugin-jira",
				Mode:           "mode3-v2-local-uds",
				Runtime:        "native",
				DatabaseAccess: "",
				Health:         "healthy",
				StateName:      "running",
				Endpoints:      []string{"unix:///tmp/mm-pv2/jira.sock"},
			},
		}

		s.client.
			EXPECT().
			GetPluginV2Statuses(context.TODO(), "").
			Return(diagnostics, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginListCmd)
		s.Require().NoError(cmd.Flags().Set("v2", "true"))

		err := pluginListCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Contains(printer.GetLines()[0], "mode=mode3-v2-local-uds")
	})
}

func (s *MmctlUnitTestSuite) TestPluginDisableBreakGlassLocal() {
	s.Run("Disable plugin via local break-glass", func() {
		printer.Clean()
		pluginID := "com.mattermost.crash-loop-guard"

		s.client.
			EXPECT().
			DisablePlugin(context.TODO(), pluginID).
			Return(&model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := &cobra.Command{}
		cmd.Flags().Bool("local", true, "")
		err := pluginDisableCmdF(s.client, cmd, []string{pluginID})
		s.Require().NoError(err)
		s.Require().Equal([]any{"Disabled plugin: " + pluginID}, printer.GetLines())
	})
}
