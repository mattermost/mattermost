// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

var ConfigCopiedSettingsCmd = &cobra.Command{
	Use:   "copied-settings",
	Short: "Manage the settings copied from config into the database",
	Long: `With the MultiAuthPolicy feature flag on, the MFA and Session Lengths settings are copied once from config into the database, and take effect from there. Changing them through the API, "config set" or a plugin changes the database; config keeps its values, so that a binary rollback or turning the flag off runs on config again. Environment variables keep overriding them.

Editing config by hand has no effect on these settings and is reported as a difference.`,
}

var ConfigCopiedSettingsShowCmd = &cobra.Command{
	Use:     "show",
	Short:   "Show the copied settings",
	Long:    "Lists the settings copied into the database and those whose value in config differs from the database. Such a value has no effect.",
	Example: "  config copied-settings show",
	Args:    cobra.NoArgs,
	RunE:    withClient(configCopiedSettingsShowCmdF),
}

var ConfigCopiedSettingsImportCmd = &cobra.Command{
	Use:   "import <setting>...",
	Short: "Take copied settings from config into the database",
	Long:  "Takes the named settings' values from config into the database, where they take effect on every server. Use it after changing them in config by hand.",
	Example: `  config copied-settings import ServiceSettings.SessionLengthWebInHours
  config copied-settings import ServiceSettings.EnforceMultifactorAuthentication GuestAccountsSettings.EnforceMultifactorAuthentication`,
	Args: cobra.MinimumNArgs(1),
	RunE: withClient(configCopiedSettingsImportCmdF),
}

var ConfigCopiedSettingsWriteBackCmd = &cobra.Command{
	Use:   "write-back",
	Short: "Write the copied settings from the database back to config",
	Long: `Writes the database values of every copied setting into config, so that a planned binary rollback, or turning the MultiAuthPolicy flag off, runs on the latest values. Values set by environment variables are not written.

Where each server of a cluster has its own config file, run it in --local mode on every server.`,
	Example: `  config copied-settings write-back
  config copied-settings write-back --confirm`,
	Args: cobra.NoArgs,
	RunE: withClient(configCopiedSettingsWriteBackCmdF),
}

func init() {
	ConfigCopiedSettingsWriteBackCmd.Flags().Bool("confirm", false, "write to config without asking for confirmation")

	ConfigCopiedSettingsCmd.AddCommand(
		ConfigCopiedSettingsShowCmd,
		ConfigCopiedSettingsImportCmd,
		ConfigCopiedSettingsWriteBackCmd,
	)
	ConfigCmd.AddCommand(ConfigCopiedSettingsCmd)
}

const copiedSettingsTemplate = `Copied settings:{{range .CopiedKeys}}
  {{.}}{{end}}
{{if .DriftedKeys}}Different in config, with no effect:{{range .DriftedKeys}}
  {{.}}{{end}}{{else}}Config matches the database.{{end}}`

func configCopiedSettingsShowCmdF(c client.Client, _ *cobra.Command, _ []string) error {
	status, _, err := c.GetCopiedSettings(context.TODO())
	if err != nil {
		return fmt.Errorf("failed to get the copied settings: %w", err)
	}
	printer.PrintT(copiedSettingsTemplate, status)
	return nil
}

func configCopiedSettingsImportCmdF(c client.Client, _ *cobra.Command, args []string) error {
	status, _, err := c.ImportCopiedSettings(context.TODO(), args)
	if err != nil {
		return fmt.Errorf("failed to import the settings from config: %w", err)
	}
	printer.PrintT(copiedSettingsTemplate, status)
	return nil
}

func configCopiedSettingsWriteBackCmdF(c client.Client, cmd *cobra.Command, _ []string) error {
	confirmFlag, _ := cmd.Flags().GetBool("confirm")
	if !confirmFlag {
		if err := getConfirmation("Are you sure you want to write the copied settings from the database into config? (YES/NO): ", false); err != nil {
			return err
		}
	}

	status, _, err := c.WriteBackCopiedSettings(context.TODO())
	if err != nil {
		return fmt.Errorf("failed to write the settings back to config: %w", err)
	}
	printer.PrintT(copiedSettingsTemplate, status)
	return nil
}
