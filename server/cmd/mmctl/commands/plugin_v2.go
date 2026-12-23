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
	Long:  "Immediately suspend the fail-closed hook filters, login checks and settings checks of one or more plugins via the local UNIX socket, restoring traffic even while plugin pods crash-loop. Enabling a plugin ends its suspension. Only available in local mode.",
	Example: `  plugin filters suspend --local com.mattermost.dlp-guard
  plugin filters suspend --local com.mattermost.dlp-guard com.mattermost.compliance`,
	Args:              cobra.MinimumNArgs(1),
	PreRun:            localOnlyPrecheck,
	RunE:              withClient(pluginFiltersSuspendCmdF),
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
	PluginV2Cmd.AddCommand(PluginV2StatusCmd)

	PluginCmd.AddCommand(
		PluginFiltersCmd,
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
