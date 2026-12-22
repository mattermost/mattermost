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
				DatabaseAccess:   "own_tables",
				IsolationLevel:   "isolated",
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
			`com.mattermost.plugin-boards: mode=mode2-v1-remote-runner runtime=runner database_access=own_tables health=unhealthy state=failed_to_start endpoints=[none] filters=(active=0 closed=0 suspended=1) error="connection refused"`,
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

func (s *MmctlUnitTestSuite) TestPluginDBStatusCmd() {
	s.Run("Plain output for none, own_tables, and all_tables", func() {
		printer.Clean()
		statuses := []*model.PluginV2DBStatus{
			{
				PluginId:       "com.mattermost.plugin-jira",
				DatabaseAccess: "",
				IsolationLevel: "none",
				PGSlug:         "plugin_jira_1a2b3c4d",
				BootstrapReady: true,
			},
			{
				PluginId:       "com.mattermost.plugin-boards",
				DatabaseAccess: "own_tables",
				IsolationLevel: "isolated",
				PGSlug:         "plugin_boar_deadbeef",
				SchemaName:     "mm_p_plugin_boar_deadbeef",
				OwnerRole:      "mm_p_plugin_boar_deadbeef_o",
				Provisioned:    true,
				BootstrapReady: true,
			},
			{
				PluginId:           "com.mattermost.plugin-legacy",
				DatabaseAccess:     "all_tables",
				IsolationLevel:     "shared",
				PGSlug:             "plugin_lega_cafebabe",
				SchemaName:         "mm_p_plugin_lega_cafebabe",
				OwnerRole:          "mm_p_plugin_lega_cafebabe_o",
				Privileged:         true,
				PrivilegedApproved: true,
				Provisioned:        true,
				BootstrapReady:     true,
			},
		}

		s.client.
			EXPECT().
			GetPluginV2DBStatus(context.TODO(), "").
			Return(statuses, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginDBStatusCmd)
		err := pluginDBStatusCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 3)
		s.Require().Equal(
			"com.mattermost.plugin-jira: database_access=none isolation=none pg_slug=plugin_jira_1a2b3c4d schema=- owner=- provisioned=false bootstrap_ready=true",
			printer.GetLines()[0],
		)
		s.Require().Equal(
			"com.mattermost.plugin-boards: database_access=own_tables isolation=isolated pg_slug=plugin_boar_deadbeef schema=mm_p_plugin_boar_deadbeef owner=mm_p_plugin_boar_deadbeef_o provisioned=true bootstrap_ready=true",
			printer.GetLines()[1],
		)
		s.Require().Equal(
			"com.mattermost.plugin-legacy: database_access=all_tables isolation=shared pg_slug=plugin_lega_cafebabe schema=mm_p_plugin_lega_cafebabe owner=mm_p_plugin_lega_cafebabe_o provisioned=true bootstrap_ready=true privileged_approved=true",
			printer.GetLines()[2],
		)
	})

	s.Run("JSON output for single plugin", func() {
		printer.Clean()
		statuses := []*model.PluginV2DBStatus{
			{
				PluginId:       "com.mattermost.plugin-boards",
				DatabaseAccess: "own_tables",
			},
		}

		s.client.
			EXPECT().
			GetPluginV2DBStatus(context.TODO(), "com.mattermost.plugin-boards").
			Return(statuses, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := &cobra.Command{}
		cmd.Flags().Bool("json", true, "")
		err := pluginDBStatusCmdF(s.client, cmd, []string{"com.mattermost.plugin-boards"})
		s.Require().NoError(err)
		s.Require().Equal([]any{statuses}, printer.GetLines())
	})

	s.Run("API error", func() {
		printer.Clean()
		s.client.
			EXPECT().
			GetPluginV2DBStatus(context.TODO(), "").
			Return(nil, &model.Response{StatusCode: http.StatusInternalServerError}, errors.New("db err")).
			Times(1)

		cmd := newTestCmd(s.T(), PluginDBStatusCmd)
		err := pluginDBStatusCmdF(s.client, cmd, nil)
		s.Require().EqualError(err, "unable to get plugin db status: db err")
	})
}

func (s *MmctlUnitTestSuite) TestPluginDBDoctorCmd() {
	s.Run("Healthy doctor report in plain mode", func() {
		printer.Clean()
		report := &model.PluginV2DBDoctorReport{
			Healthy:        true,
			BootstrapReady: true,
			PGVersionNum:   160004,
			Checks: []*model.PluginV2DBDoctorCheck{
				{
					Check:   "postgres_version",
					Status:  "pass",
					Message: "PostgreSQL server_version_num=160004 (>= 160000 required)",
				},
				{
					PluginId: "com.mattermost.plugin-boards",
					Check:    "core_table_privilege_isolation",
					Status:   "pass",
					Message:  "own_tables roles have 0 privileges on public schema",
				},
			},
		}

		s.client.
			EXPECT().
			RunPluginV2DBDoctor(context.TODO(), "").
			Return(report, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginDBDoctorCmd)
		err := pluginDBDoctorCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 3)
		s.Require().Equal("Plugin DB Doctor: HEALTHY (bootstrap_ready=true pg_version_num=160004)", printer.GetLines()[0])
		s.Require().Contains(printer.GetLines()[1], "PASS [global] postgres_version")
		s.Require().Contains(printer.GetLines()[2], "PASS [com.mattermost.plugin-boards] core_table_privilege_isolation")
	})

	s.Run("Unhealthy doctor report with violations returns error", func() {
		printer.Clean()
		report := &model.PluginV2DBDoctorReport{
			Healthy:        false,
			BootstrapReady: true,
			PGVersionNum:   160004,
			Checks: []*model.PluginV2DBDoctorCheck{
				{
					PluginId:   "com.mattermost.bad-plugin",
					Check:      "core_table_privilege_isolation",
					Status:     "fail",
					Message:    "own_tables plugin role has 1 unauthorized grant(s) on public schema",
					Violations: []string{"mm_p_bad_o:users:SELECT"},
				},
			},
		}

		s.client.
			EXPECT().
			RunPluginV2DBDoctor(context.TODO(), "com.mattermost.bad-plugin").
			Return(report, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := newTestCmd(s.T(), PluginDBDoctorCmd)
		err := pluginDBDoctorCmdF(s.client, cmd, []string{"com.mattermost.bad-plugin"})
		s.Require().EqualError(err, "plugin db doctor reported one or more failing checks")
		s.Require().Len(printer.GetLines(), 2)
		s.Require().Contains(printer.GetLines()[0], "UNHEALTHY")
		s.Require().Contains(printer.GetLines()[1], "violations=[mm_p_bad_o:users:SELECT]")
	})

	s.Run("JSON output", func() {
		printer.Clean()
		report := &model.PluginV2DBDoctorReport{
			Healthy:        true,
			BootstrapReady: true,
			PGVersionNum:   160004,
		}

		s.client.
			EXPECT().
			RunPluginV2DBDoctor(context.TODO(), "").
			Return(report, &model.Response{StatusCode: http.StatusOK}, nil).
			Times(1)

		cmd := &cobra.Command{}
		cmd.Flags().Bool("json", true, "")
		err := pluginDBDoctorCmdF(s.client, cmd, nil)
		s.Require().NoError(err)
		s.Require().Equal([]any{report}, printer.GetLines())
	})

	s.Run("API error", func() {
		printer.Clean()
		s.client.
			EXPECT().
			RunPluginV2DBDoctor(context.TODO(), "").
			Return(nil, &model.Response{StatusCode: http.StatusInternalServerError}, errors.New("doctor err")).
			Times(1)

		cmd := newTestCmd(s.T(), PluginDBDoctorCmd)
		err := pluginDBDoctorCmdF(s.client, cmd, nil)
		s.Require().EqualError(err, "unable to run plugin db doctor: doctor err")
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
