// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/v8/cmd/mattermost/internal/setup"
)

var SetupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Bootstrap a systemd install",
	Long: `Write /etc/mattermost/mattermost.env and point the service at PostgreSQL.

The command requires root on Linux. It never starts Mattermost and never enables the
service. Database configuration is the default. Pass --config-store file to write
/etc/mattermost/config.json instead.

On a new database it stores the configuration, initializes the schema, and saves the
Site URL. File storage, plugins, and logs are placed under /var. On an existing
database it keeps that installation's paths and only writes this host's env file
and systemd drop-in. When the mattermost user is missing, setup creates it.`,
	Example: `  sudo mattermost setup --database-url-file /root/mattermost-database.url --site-url https://mattermost.example.com --non-interactive

  sudo mattermost setup`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	// A child PersistentPreRun replaces the parent, which would otherwise warn about root.
	PersistentPreRun: func(_ *cobra.Command, _ []string) {},
	RunE:             setupCmdF,
}

func init() {
	SetupCmd.Flags().String("database-url", "", "PostgreSQL URL (postgres:// or postgresql://). Use - to read one line from stdin. A password given here is visible in the process list; prefer --database-url-file.")
	SetupCmd.Flags().String("database-url-file", "", "File containing one PostgreSQL URL. Keeps the password off the command line.")
	SetupCmd.Flags().String("config-store", setup.ConfigStoreDatabase, "Where a new installation stores configuration: database or file.")
	SetupCmd.Flags().String("site-url", "", "Site URL for a new installation. Empty is valid.")
	SetupCmd.Flags().String("migrate-from", "", "Import this configuration file when the database has no active configuration row.")
	SetupCmd.Flags().String("env-file", setup.DefaultEnvFile, "Absolute path of the systemd EnvironmentFile to write.")
	SetupCmd.Flags().Bool("non-interactive", false, "Fail instead of prompting. Creates the mattermost user when it is missing.")
	SetupCmd.Flags().Bool("no-create-user", false, "Stop when the mattermost user does not exist.")
	SetupCmd.Flags().Int("uid", 0, "uid for the mattermost user when setup creates it. An existing user is left unchanged.")
	SetupCmd.Flags().Bool("force", false, "Replace an env file that already points at a different database URL, or an existing /etc/mattermost/config.json.")
	SetupCmd.Flags().Bool("dry-run", false, "Print connectivity, schema, and port checks, then stop before writing.")
	SetupCmd.Flags().Bool("verbose", false, "Show server and migration logs.")
	RootCmd.AddCommand(SetupCmd)
}

func setupCmdF(cmd *cobra.Command, _ []string) error {
	if cfg, _ := cmd.Flags().GetString("config"); cfg != "" {
		return errors.New("mattermost setup does not use --config; pass --database-url")
	}
	databaseURL, _ := cmd.Flags().GetString("database-url")
	databaseURLFile, _ := cmd.Flags().GetString("database-url-file")
	configStore, _ := cmd.Flags().GetString("config-store")
	siteURL, _ := cmd.Flags().GetString("site-url")
	migrateFrom, _ := cmd.Flags().GetString("migrate-from")
	envFile, _ := cmd.Flags().GetString("env-file")
	nonInteractive, _ := cmd.Flags().GetBool("non-interactive")
	noCreateUser, _ := cmd.Flags().GetBool("no-create-user")
	uid, _ := cmd.Flags().GetInt("uid")
	force, _ := cmd.Flags().GetBool("force")
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	verbose, _ := cmd.Flags().GetBool("verbose")

	return setup.Run(setup.Options{
		DatabaseURL:     databaseURL,
		DatabaseURLFile: databaseURLFile,
		ConfigStore:     configStore,
		ConfigStoreSet:  cmd.Flags().Changed("config-store"),
		SiteURL:         siteURL,
		SiteURLSet:      cmd.Flags().Changed("site-url"),
		MigrateFrom:     migrateFrom,
		EnvFile:         envFile,
		NonInteractive:  nonInteractive,
		NoCreateUser:    noCreateUser,
		UID:             uid,
		UIDSet:          cmd.Flags().Changed("uid"),
		Force:           force,
		DryRun:          dryRun,
		Verbose:         verbose,
	})
}
