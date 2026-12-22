// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/go-multierror"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

var PluginFiltersCmd = &cobra.Command{
	Use:   "filters",
	Short: "Manage Plugin v2 hook filters",
}

var PluginFiltersSuspendCmd = &cobra.Command{
	Use:   "suspend [plugins]",
	Short: "Suspend fail-closed hook filters for plugins (local break-glass)",
	Long:  "Immediately suspend active fail-closed hook filters for one or more plugins via the local UNIX socket, restoring traffic even while plugin pods crash-loop. Only available in local mode.",
	Example: `  plugin filters suspend --local com.mattermost.dlp-guard
  plugin filters suspend --local com.mattermost.dlp-guard com.mattermost.compliance`,
	Args:              cobra.MinimumNArgs(1),
	PreRun:            localOnlyPrecheck,
	RunE:              withClient(pluginFiltersSuspendCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginDBCmd = &cobra.Command{
	Use:   "db",
	Short: "Inspect Plugin v2 database access and provisioning diagnostics",
}

var PluginDBStatusCmd = &cobra.Command{
	Use:   "status [plugin-id]",
	Short: "Show Plugin v2 database access and provisioning status",
	Long:  "Inspect the database access (none, own_tables, all_tables), isolation level, PG slug, schema, roles, and gatekeeper provisioning status for all plugins or a single plugin.",
	Example: `  plugin db status
  plugin db status com.mattermost.plugin-boards
  plugin db status --local --json`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              withClient(pluginDBStatusCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginDBDoctorCmd = &cobra.Command{
	Use:   "doctor [plugin-id]",
	Short: "Verify Plugin v2 database provisioning and Core-table privilege isolation",
	Long:  "Run PostgreSQL 16+ gatekeeper and privilege isolation checks (verifying own_tables plugin roles hold zero grants on Core public tables and privileged plugins have explicit approval).",
	Example: `  plugin db doctor
  plugin db doctor com.mattermost.plugin-boards
  plugin db doctor --local --json`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              withClient(pluginDBDoctorCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginDBRotateCmd = &cobra.Command{
	Use:   "rotate [plugin-id]",
	Short: "Verify and report database credential rotation readiness for a Plugin v2 plugin",
	Long:  "Inspect active database roles and rotation readiness for a Plugin v2 plugin and verify gatekeeper health.",
	Example: `  plugin db rotate com.mattermost.plugin-boards
  plugin db rotate com.mattermost.plugin-boards --json`,
	Args:              cobra.ExactArgs(1),
	RunE:              withClient(pluginDBDoctorCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginDBRevokeCmd = &cobra.Command{
	Use:               "revoke [plugin-id]",
	Short:             "Revoke Plugin v2 database access by suspending filters and disabling the plugin",
	Long:              "Revoke active database runtime access for a Plugin v2 plugin by suspending fail-closed filters and disabling the plugin.",
	Example:           `  plugin db revoke com.mattermost.plugin-boards`,
	Args:              cobra.ExactArgs(1),
	RunE:              withClient(pluginDisableCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginDBGrantsCmd = &cobra.Command{
	Use:   "grants [plugin-id]",
	Short: "Inspect Plugin v2 database schema and role grants",
	Long:  "Show database access, schema, role names, and Core-table privilege isolation grants for one or all plugins.",
	Example: `  plugin db grants
  plugin db grants com.mattermost.plugin-boards --json`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              withClient(pluginDBStatusCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginV2Cmd = &cobra.Command{
	Use:   "v2",
	Short: "Plugin v2 runtime diagnostics",
}

var PluginV2StatusCmd = &cobra.Command{
	Use:   "status [plugin-id]",
	Short: "Show per-plugin v2 runtime diagnostics",
	Long:  "Display Plugin v2 runtime diagnostics including execution mode, runtime, database access, endpoints, filter counts, and live health check status.",
	Example: `  plugin v2 status
  plugin v2 status com.mattermost.plugin-jira
  plugin v2 status --local --json`,
	Args:              cobra.MaximumNArgs(1),
	RunE:              withClient(pluginV2StatusCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

func init() {
	PluginFiltersCmd.AddCommand(PluginFiltersSuspendCmd)
	PluginDBCmd.AddCommand(
		PluginDBStatusCmd,
		PluginDBDoctorCmd,
		PluginDBRotateCmd,
		PluginDBRevokeCmd,
		PluginDBGrantsCmd,
	)
	PluginV2Cmd.AddCommand(PluginV2StatusCmd)

	PluginCmd.AddCommand(
		PluginFiltersCmd,
		PluginDBCmd,
		PluginV2Cmd,
	)
}

func isJSONOutput(cmd *cobra.Command) bool {
	format, _ := cmd.Flags().GetString("format")
	jsonFlag, _ := cmd.Flags().GetBool("json")
	return format == printer.FormatJSON || jsonFlag
}

func pluginFiltersSuspendCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	var multiErr *multierror.Error
	jsonOut := isJSONOutput(cmd)

	for _, pluginID := range args {
		resp, _, err := c.SuspendPluginFilters(context.TODO(), pluginID)
		if err != nil {
			printer.PrintError("Unable to suspend filters for plugin: " + pluginID + ". Error: " + err.Error())
			multiErr = multierror.Append(multiErr, err)
			continue
		}
		if jsonOut {
			printer.Print(resp)
		} else {
			printer.Print(fmt.Sprintf("Suspended %d fail-closed filter(s) for plugin: %s", resp.SuspendedFilters, resp.PluginId))
			if resp.Warning != "" {
				printer.PrintError("The suspension works on this server but may not reach the other servers or survive a restart: " + resp.Warning)
			}
		}
	}

	return multiErr.ErrorOrNil()
}

func pluginV2StatusCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	pluginID := ""
	if len(args) > 0 {
		pluginID = args[0]
	}

	diagnostics, _, err := c.GetPluginV2Statuses(context.TODO(), pluginID)
	if err != nil {
		return fmt.Errorf("unable to get plugin v2 status: %w", err)
	}

	if isJSONOutput(cmd) {
		printer.Print(diagnostics)
		return nil
	}

	if len(diagnostics) == 0 {
		printer.Print("No plugins found")
		return nil
	}

	for _, d := range diagnostics {
		endpoints := "none"
		if len(d.Endpoints) > 0 {
			endpoints = strings.Join(d.Endpoints, ",")
		}
		line := fmt.Sprintf(
			"%s: mode=%s runtime=%s database_access=%s health=%s state=%s endpoints=[%s] filters=(active=%d closed=%d suspended=%d)",
			d.PluginId,
			d.Mode,
			d.Runtime,
			orNone(d.DatabaseAccess),
			d.Health,
			d.StateName,
			endpoints,
			d.ActiveFilters,
			d.ClosedFilters,
			d.SuspendedFilters,
		)
		if d.HealthError != "" {
			line += fmt.Sprintf(" error=%q", d.HealthError)
		}
		printer.Print(line)
	}
	return nil
}

func pluginDBStatusCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	pluginID := ""
	if len(args) > 0 {
		pluginID = args[0]
	}

	statuses, _, err := c.GetPluginV2DBStatus(context.TODO(), pluginID)
	if err != nil {
		return fmt.Errorf("unable to get plugin db status: %w", err)
	}

	if isJSONOutput(cmd) {
		printer.Print(statuses)
		return nil
	}

	if len(statuses) == 0 {
		printer.Print("No plugins found")
		return nil
	}

	for _, st := range statuses {
		schema := st.SchemaName
		if schema == "" {
			schema = "-"
		}
		owner := st.OwnerRole
		if owner == "" {
			owner = "-"
		}
		line := fmt.Sprintf(
			"%s: database_access=%s isolation=%s pg_slug=%s schema=%s owner=%s provisioned=%t bootstrap_ready=%t",
			st.PluginId,
			orNone(st.DatabaseAccess),
			st.IsolationLevel,
			st.PGSlug,
			schema,
			owner,
			st.Provisioned,
			st.BootstrapReady,
		)
		if st.Privileged {
			line += fmt.Sprintf(" privileged_approved=%t", st.PrivilegedApproved)
		}
		printer.Print(line)
	}
	return nil
}

func pluginDBDoctorCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	pluginID := ""
	if len(args) > 0 {
		pluginID = args[0]
	}

	report, _, err := c.RunPluginV2DBDoctor(context.TODO(), pluginID)
	if err != nil {
		return fmt.Errorf("unable to run plugin db doctor: %w", err)
	}

	if isJSONOutput(cmd) {
		printer.Print(report)
	} else {
		overall := "HEALTHY"
		if !report.Healthy {
			overall = "UNHEALTHY"
		}
		printer.Print(fmt.Sprintf("Plugin DB Doctor: %s (bootstrap_ready=%t pg_version_num=%d)", overall, report.BootstrapReady, report.PGVersionNum))
		for _, chk := range report.Checks {
			prefix := "[global]"
			if chk.PluginId != "" {
				prefix = "[" + chk.PluginId + "]"
			}
			line := fmt.Sprintf("  %s %s %s: %s", strings.ToUpper(chk.Status), prefix, chk.Check, chk.Message)
			if len(chk.Violations) > 0 {
				line += fmt.Sprintf(" violations=[%s]", strings.Join(chk.Violations, ", "))
			}
			printer.Print(line)
		}
	}

	if !report.Healthy {
		return fmt.Errorf("plugin db doctor reported one or more failing checks")
	}
	return nil
}
