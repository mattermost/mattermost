// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package setup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

// withDatabase points the test setup at a real, empty PostgreSQL database.
// Systemd, the service user and directories stay on the test stubs.
func withDatabase(env *setupEnv, dsn string) {
	state := env.state
	env.inspect = inspectDatabase
	env.readActiveConfig = readActiveConfig
	env.listPeers = listClusterPeers
	env.lockDatabase = lockSetupDatabase
	env.binaryMigration = binaryLatestMigration
	env.seedDatabase = func(dsn, migrateFrom, siteURL string, newInstallPaths bool) error {
		return seedDatabase(dsn, migrateFrom, siteURL, newInstallPaths, state)
	}
	env.initSchema = func(dsn string) error {
		return initSchema(dsn, false)
	}
}

func TestSetupWithDatabase(t *testing.T) {
	if os.Getenv("TEST_DATABASE_POSTGRESQL_DSN") == "" {
		t.Skip("set TEST_DATABASE_POSTGRESQL_DSN to run setup against PostgreSQL")
	}
	settings := storetest.MakeSqlSettings(model.DatabaseDriverPostgres)
	t.Cleanup(func() { storetest.CleanupSqlSettings(settings) })
	dsn := *settings.DataSource

	env, opts, out, _ := newTestSetup(t)
	withDatabase(&env, dsn)
	opts.DatabaseURL = dsn

	t.Run("new installation seeds the configuration and the schema", func(t *testing.T) {
		require.NoError(t, runSetup(opts, env))
		require.Contains(t, out.String(), newInstallationLine)
		require.Contains(t, out.String(), "Database schema was initialized.")

		cfg, found, err := readActiveConfig(dsn)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, opts.SiteURL, *cfg.ServiceSettings.SiteURL)
		require.Equal(t, filepath.Clean(env.state.data), filepath.Clean(*cfg.FileSettings.Directory))

		vals, _, err := readEnvValues(opts.EnvFile)
		require.NoError(t, err)
		require.Equal(t, dsn, vals["MM_CONFIG"])
	})

	t.Run("second run keeps per-host settings in the env file", func(t *testing.T) {
		f, err := os.OpenFile(opts.EnvFile, os.O_APPEND|os.O_WRONLY, 0)
		require.NoError(t, err)
		_, err = f.WriteString("MM_CLUSTERSETTINGS_OVERRIDEHOSTNAME=node1\n")
		require.NoError(t, err)
		require.NoError(t, f.Close())

		out.Reset()
		require.NoError(t, runSetup(opts, env))
		require.Contains(t, out.String(), existingInstallLine)
		vals, _, err := readEnvValues(opts.EnvFile)
		require.NoError(t, err)
		require.Equal(t, "node1", vals["MM_CLUSTERSETTINGS_OVERRIDEHOSTNAME"])
	})

	t.Run("second host joins without seeding", func(t *testing.T) {
		host, hostOpts, hostOut, _ := newTestSetup(t)
		withDatabase(&host, dsn)
		hostOpts.DatabaseURL = dsn
		hostOpts.SiteURLSet = false
		require.NoError(t, runSetup(hostOpts, host))
		require.Contains(t, hostOut.String(), existingInstallLine)
		require.NotContains(t, hostOut.String(), "Configuration was stored in the database.")
	})
}
