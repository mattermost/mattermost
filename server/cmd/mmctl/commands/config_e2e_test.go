// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
	"github.com/mattermost/mattermost/server/v8/config"
)

func (s *MmctlE2ETestSuite) TestConfigResetCmdE2E() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("System admin and local reset", func(c client.Client) {
		printer.Clean()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PrivacySettings.ShowEmailAddress = false })
		resetCmd := &cobra.Command{}
		resetCmd.Flags().Bool("confirm", true, "")
		err := configResetCmdF(c, resetCmd, []string{"PrivacySettings"})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)
		config := s.th.App.Config()
		s.Require().True(*config.PrivacySettings.ShowEmailAddress)
	})

	s.Run("Reset for user without permission", func() {
		printer.Clean()
		resetCmd := &cobra.Command{}
		args := []string{"PrivacySettings"}
		resetCmd.Flags().Bool("confirm", true, "")
		err := configResetCmdF(s.th.Client, resetCmd, args)
		s.Require().NotNil(err)
		s.Assert().Errorf(err, "You do not have the appropriate permissions.")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigPatchCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	tmpFile, err := os.CreateTemp(os.TempDir(), "config_*.json")
	s.Require().Nil(err)

	invalidFile, err := os.CreateTemp(os.TempDir(), "invalid_config_*.json")
	s.Require().Nil(err)

	_, err = tmpFile.WriteString(configFilePayload)
	s.Require().Nil(err)

	defer func() {
		os.Remove(tmpFile.Name())
		os.Remove(invalidFile.Name())
	}()

	s.RunForSystemAdminAndLocal("MM-T4051 - System admin and local patch", func(c client.Client) {
		printer.Clean()

		err := configPatchCmdF(c, &cobra.Command{}, []string{tmpFile.Name()})
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("MM-T4052 - System admin and local patch with invalid file", func(c client.Client) {
		printer.Clean()

		err := configPatchCmdF(c, &cobra.Command{}, []string{invalidFile.Name()})
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("MM-T4053 - Patch config for user without permission", func() {
		printer.Clean()

		err := configPatchCmdF(s.th.Client, &cobra.Command{}, []string{tmpFile.Name()})
		s.Require().NotNil(err)
		s.Assert().Errorf(err, "You do not have the appropriate permissions.")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigGetCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	var driver string
	if d := s.th.App.Config().SqlSettings.DriverName; d != nil {
		driver = *d
	}

	s.RunForSystemAdminAndLocal("Get config value for a given key", func(c client.Client) {
		printer.Clean()

		args := []string{"SqlSettings.DriverName"}
		err := configGetCmdF(c, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Equal(driver, *(printer.GetLines()[0].(*string)))
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("Get a feature flag value", func(c client.Client) {
		platform := s.th.App.Srv().Platform()
		platform.SetConfigReadOnlyFF(false)
		original := s.th.App.Config().FeatureFlags.HealthDashboard
		s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.HealthDashboard = !original })
		defer func() {
			s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.HealthDashboard = original })
			platform.SetConfigReadOnlyFF(true)
		}()

		err := configGetCmdF(c, &cobra.Command{}, []string{"FeatureFlags.HealthDashboard"})
		s.Require().NoError(err)
		s.Require().Equal([]any{!original}, printer.GetLines())
		s.Require().Empty(printer.GetErrorLines())
	})

	s.RunForSystemAdminAndLocal("Get a cloud restricted value that isn't a pointer", func(c client.Client) {
		s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.RateLimitSettings.VaryByHeader = "X-Forwarded-For" })

		args := []string{"RateLimitSettings.VaryByHeader"}
		err := configGetCmdF(c, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Equal("X-Forwarded-For", printer.GetLines()[0])
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Get cloud restricted error for a value that isn't a pointer on a Cloud server", func() {
		s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.RateLimitSettings.VaryByHeader = "X-Forwarded-For" })
		s.th.App.Srv().SetLicense(model.NewTestLicense("cloud"))
		defer func() { s.Require().Nil(s.th.App.Srv().RemoveLicense()) }()

		args := []string{"RateLimitSettings.VaryByHeader"}
		err := configGetCmdF(s.th.SystemAdminClient, &cobra.Command{}, args)
		s.Require().EqualError(err, "accessing this config path: RateLimitSettings.VaryByHeader is restricted in a cloud environment")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Get a cloud restricted value that isn't a pointer on a Cloud server in local mode", func() {
		s.th.App.UpdateConfig(func(cfg *model.Config) { cfg.RateLimitSettings.VaryByHeader = "X-Forwarded-For" })
		s.th.App.Srv().SetLicense(model.NewTestLicense("cloud"))
		defer func() { s.Require().Nil(s.th.App.Srv().RemoveLicense()) }()
		prevLocal := viper.GetBool("local")
		viper.Set("local", true)
		defer viper.Set("local", prevLocal)

		args := []string{"RateLimitSettings.VaryByHeader"}
		err := configGetCmdF(s.th.LocalClient, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Equal("X-Forwarded-For", printer.GetLines()[0])
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("Expect error when using a nonexistent key", func(c client.Client) {
		printer.Clean()

		args := []string{"NonExistent.Key"}
		err := configGetCmdF(c, &cobra.Command{}, args)
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Get config value for a given key without permissions", func() {
		printer.Clean()

		args := []string{"SqlSettings.DriverName"}
		err := configGetCmdF(s.th.Client, &cobra.Command{}, args)
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigSetCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("Set config value for a given key", func(c client.Client) {
		printer.Clean()

		args := []string{"SqlSettings.DriverName", "postgres"}
		err := configSetCmdF(c, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)
		s.Require().Len(printer.GetLines(), 1)
		config, ok := printer.GetLines()[0].(*model.Config)
		s.Require().True(ok)
		s.Require().Equal("postgres", *(config.SqlSettings.DriverName))
	})

	s.RunForSystemAdminAndLocal("Set a list config value to multiple values and then to a single value", func(c client.Client) {
		printer.Clean()
		originalChannels := s.th.App.Config().TeamSettings.ExperimentalDefaultChannels
		defer s.th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.TeamSettings.ExperimentalDefaultChannels = originalChannels
		})

		args := []string{"TeamSettings.ExperimentalDefaultChannels", "off-topic", "town-square"}
		err := configSetCmdF(c, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Equal([]string{"off-topic", "town-square"}, s.th.App.Config().TeamSettings.ExperimentalDefaultChannels)

		printer.Clean()
		args = []string{"TeamSettings.ExperimentalDefaultChannels", "town-square"}
		err = configSetCmdF(c, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)
		s.Require().Len(printer.GetLines(), 1)
		config, ok := printer.GetLines()[0].(*model.Config)
		s.Require().True(ok)
		s.Require().Equal([]string{"town-square"}, config.TeamSettings.ExperimentalDefaultChannels)
		s.Require().Equal([]string{"town-square"}, s.th.App.Config().TeamSettings.ExperimentalDefaultChannels)
	})

	s.RunForSystemAdminAndLocal("Get error if the key doesn't exist", func(c client.Client) {
		printer.Clean()

		args := []string{"SqlSettings.WrongKey", "postgres"}
		err := configSetCmdF(c, &cobra.Command{}, args)
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Set config value for a given key without permissions", func() {
		printer.Clean()

		args := []string{"SqlSettings.DriverName", "postgres"}
		err := configSetCmdF(s.th.Client, &cobra.Command{}, args)
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("ImportSettings.Directory cannot be set via API but can via local mode", func() {
		printer.Clean()
		originalDir := *s.th.App.Config().ImportSettings.Directory

		args := []string{"ImportSettings.Directory", "./api-blocked-import"}
		err := configSetCmdF(s.th.SystemAdminClient, &cobra.Command{}, args)
		s.Require().NotNil(err)
		s.Require().Contains(err.Error(), "not allowed due to security reasons")
		s.Require().Len(printer.GetLines(), 0)

		// Verify value didn't change
		s.Require().Equal(originalDir, *s.th.App.Config().ImportSettings.Directory)

		printer.Clean()
		args = []string{"ImportSettings.Directory", "./local-allowed-import"}
		err = configSetCmdF(s.th.LocalClient, &cobra.Command{}, args)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		config, ok := printer.GetLines()[0].(*model.Config)
		s.Require().True(ok)
		s.Require().Equal("./local-allowed-import", *config.ImportSettings.Directory)

		// Reset to original
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ImportSettings.Directory = &originalDir
		})
	})
}

func (s *MmctlE2ETestSuite) TestConfigEditCmd() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("Edit a key in config", func(c client.Client) {
		printer.Clean()

		// ensure the value before editing
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableSVGs = false })

		// create a shell script to edit config
		content := `#!/bin/bash
sed -i'old' 's/\"EnableSVGs\": false/\"EnableSVGs\": true/' $1
rm $1'old'`

		file, err := os.CreateTemp(os.TempDir(), "config_edit_*.sh")
		s.Require().Nil(err)
		defer func() {
			os.Remove(file.Name())
		}()
		_, err = file.WriteString(content)
		s.Require().Nil(err)
		s.Require().Nil(file.Close())
		s.Require().Nil(os.Chmod(file.Name(), 0700))

		s.T().Setenv("EDITOR", file.Name())

		// check the value after editing
		err = configEditCmdF(c, nil, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetErrorLines(), 0)
		s.Require().Len(printer.GetLines(), 1)
		config := s.th.App.Config()
		s.Require().True(*config.ServiceSettings.EnableSVGs)
	})

	s.Run("Edit config value without permissions", func() {
		printer.Clean()

		err := configEditCmdF(s.th.Client, nil, nil)
		s.Require().NotNil(err)
		s.Require().Error(err, "You do not have the appropriate permissions.")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigShowCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("Show server configs", func(c client.Client) {
		printer.Clean()

		err := configShowCmdF(c, nil, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Show server configs without permissions", func() {
		printer.Clean()

		err := configShowCmdF(s.th.Client, nil, nil)
		s.Require().NotNil(err)
		s.Require().Error(err, "You do not have the appropriate permissions")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigReloadCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("Reload server config", func(c client.Client) {
		printer.Clean()

		err := configReloadCmdF(c, nil, nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Reload server config without permissions", func() {
		printer.Clean()

		err := configReloadCmdF(s.th.Client, nil, nil)
		s.Require().NotNil(err)
		s.Require().Error(err, "You do not have the appropriate permissions")
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigExportCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	s.RunForSystemAdminAndLocal("Get config normally", func(c client.Client) {
		printer.Clean()

		err := configExportCmdF(c, &cobra.Command{}, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Len(printer.GetErrorLines(), 0)

		m, ok := printer.GetLines()[0].(map[string]any)
		s.Require().True(ok)
		if c == s.th.LocalClient {
			// filter config is used to convert the config to a map[string]any
			// local client has unrestricted access to the config
			expectedConfig, err2 := model.FilterConfig(s.th.App.Config(), model.ConfigFilterOptions{GetConfigOptions: model.GetConfigOptions{}})
			s.Require().NoError(err2)
			s.Require().Equal(expectedConfig, m)
		} else {
			// filter config is used to convert the config to a map[string]any
			// system admin client has restricted access to the config
			expectedConfig, err2 := model.FilterConfig(s.th.App.GetSanitizedConfig(), model.ConfigFilterOptions{GetConfigOptions: model.GetConfigOptions{}})
			s.Require().NoError(err2)
			s.Require().Equal(expectedConfig, m)
		}
	})

	s.Run("Should remove masked values for system admin client", func() {
		printer.Clean()

		exportCmd := &cobra.Command{}
		exportCmd.Flags().Bool("remove-masked", true, "")
		err := configExportCmdF(s.th.SystemAdminClient, exportCmd, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		m, ok := printer.GetLines()[0].(map[string]any)
		s.Require().True(ok)
		ss, ok := m["SqlSettings"].(map[string]any)
		s.Require().True(ok)
		_, ok = ss["DataSource"]
		s.Require().False(ok)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Should retrieve configuration as-is with local client", func() {
		printer.Clean()

		exportCmd := &cobra.Command{}
		err := configExportCmdF(s.th.LocalClient, exportCmd, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		m, ok := printer.GetLines()[0].(map[string]any)
		s.Require().True(ok)
		ss, ok := m["SqlSettings"].(map[string]any)
		s.Require().True(ok)
		ds, ok := ss["DataSource"]
		s.Require().True(ok)
		cfg := s.th.App.Config()
		s.Require().Equal(*cfg.SqlSettings.DataSource, ds)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.RunForSystemAdminAndLocal("Should remove default values", func(c client.Client) {
		printer.Clean()

		exportCmd := &cobra.Command{}
		exportCmd.Flags().Bool("remove-defaults", true, "")
		err := configExportCmdF(c, exportCmd, nil)
		s.Require().Nil(err)
		s.Require().Len(printer.GetLines(), 1)
		m, ok := printer.GetLines()[0].(map[string]any)
		s.Require().True(ok)
		ss, ok := m["TeamSettings"].(map[string]any)
		s.Require().True(ok)
		_, ok = ss["MaxChannelsPerTeam"] // it's not being changed by the test suite
		s.Require().False(ok)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Get config value for a given key without permissions", func() {
		printer.Clean()

		err := configExportCmdF(s.th.Client, &cobra.Command{}, nil)
		s.Require().NotNil(err)
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func (s *MmctlE2ETestSuite) TestConfigMigrateCmdF() {
	s.SetupTestHelper().InitBasic(s.T())

	s.Run("Should fail without the --local flag", func() {
		printer.Clean()
		args := []string{"config.json", "output.json"}

		err := configMigrateCmdF(s.th.Client, &cobra.Command{}, args)
		s.Require().Error(err)
		s.Require().Equal("this command is only available in local mode. Please set the --local flag", err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Should be able to migrate config to file", func() {
		printer.Clean()
		args := []string{"config.json", "output.json"}

		cmd := &cobra.Command{}
		cmd.Flags().Bool("local", true, "")

		err := configMigrateCmdF(s.th.LocalClient, cmd, args)
		s.Require().NoError(err)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Should be able to migrate config to database", func() {
		printer.Clean()

		// Get the current database DSN from the test configuration
		currentDSN := *s.th.App.Config().SqlSettings.DataSource
		args := []string{"config.json", currentDSN}

		cmd := &cobra.Command{}
		cmd.Flags().Bool("local", true, "")

		err := configMigrateCmdF(s.th.LocalClient, cmd, args)
		s.Require().NoError(err)
		s.Require().Len(printer.GetErrorLines(), 0)
	})

	s.Run("Should fail on error when migrating config", func() {
		printer.Clean()
		args := []string{"from", "to"}

		cmd := &cobra.Command{}
		cmd.Flags().Bool("local", true, "")

		err := configMigrateCmdF(s.th.LocalClient, cmd, args)
		s.Require().Error(err)
		s.Require().Equal("Failed to migrate config store.", err.Error())
		s.Require().Len(printer.GetLines(), 0)
		s.Require().Len(printer.GetErrorLines(), 0)
	})
}

func newConfigHistoryCmd(t *testing.T, perPage int, detailed bool) *cobra.Command {
	cmd := newTestCmd(t, ConfigHistoryCmd)
	require.NoError(t, cmd.Flags().Set("per-page", strconv.Itoa(perPage)))
	require.NoError(t, cmd.Flags().Set("detailed", strconv.FormatBool(detailed)))
	return cmd
}

func newConfigRollbackCmd(t *testing.T, confirm, dryRun bool) *cobra.Command {
	cmd := newTestCmd(t, ConfigRollbackCmd)
	require.NoError(t, cmd.Flags().Set("confirm", strconv.FormatBool(confirm)))
	require.NoError(t, cmd.Flags().Set("dry-run", strconv.FormatBool(dryRun)))
	return cmd
}

// latestConfigID returns the id of the active saved configuration.
func (s *MmctlE2ETestSuite) latestConfigID() string {
	history, err := s.th.App.GetConfigHistory(0, 1)
	s.Require().NoError(err)
	s.Require().Len(history, 1)
	return history[0].Id
}

// storedConfig returns the active configuration as saved in the database. Unlike
// s.th.App.Config(), it doesn't include environment overrides.
func (s *MmctlE2ETestSuite) storedConfig() *model.Config {
	ds, err := config.NewDatabaseStore(*s.th.App.Config().SqlSettings.DataSource)
	s.Require().NoError(err)
	defer ds.Close()

	b, err := ds.Load()
	s.Require().NoError(err)
	cfg := &model.Config{}
	s.Require().NoError(json.Unmarshal(b, cfg))
	return cfg
}

func (s *MmctlE2ETestSuite) TestConfigHistoryCmd() {
	s.SetupTestHelperWithDatabaseConfigStore()
	s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
	s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })

	s.RunForSystemAdminAndLocal("List the saved configurations", func(c client.Client) {
		err := configHistoryCmdF(c, newConfigHistoryCmd(s.T(), 2, false), nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 2)
		s.Require().Empty(printer.GetErrorLines())

		entry := printer.GetLines()[0].(*model.ConfigHistoryEntry)
		s.Require().True(entry.Active)
		s.Require().Contains(entry.Changes, &model.ConfigChange{Path: "TeamSettings.SiteName", OldValue: "Old Site", NewValue: "New Site"})
	})

	s.Run("Show the old and new values", func() {
		printer.SetFormat(printer.FormatPlain)
		defer printer.SetFormat(printer.FormatJSON)

		err := configHistoryCmdF(s.th.SystemAdminClient, newConfigHistoryCmd(s.T(), 1, true), nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Contains(printer.GetLines()[0], "(active)")
		s.Require().Contains(printer.GetLines()[0], `TeamSettings.SiteName: "Old Site" -> "New Site"`)
	})

	s.Run("List the saved configurations without permission", func() {
		err := configHistoryCmdF(s.th.Client, newConfigHistoryCmd(s.T(), 2, false), nil)
		s.Require().Error(err)
		s.Require().Empty(printer.GetLines())
	})

	s.Run("Hide sensitive values", func() {
		printer.SetFormat(printer.FormatPlain)
		defer printer.SetFormat(printer.FormatJSON)
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.SMTPPassword = "old-password" })
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.SMTPPassword = "new-password" })

		err := configHistoryCmdF(s.th.SystemAdminClient, newConfigHistoryCmd(s.T(), 2, true), nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 2)
		s.Require().Contains(printer.GetLines()[0], "EmailSettings.SMTPPassword: [redacted]")
		s.Require().Contains(printer.GetLines()[1], `EmailSettings.SMTPPassword: "" -> [redacted]`)
	})

	s.Run("Mark a saved configuration that can't be read", func() {
		printer.SetFormat(printer.FormatPlain)
		defer printer.SetFormat(printer.FormatJSON)
		id := model.NewId()
		db := s.th.Server.Store().GetInternalMasterDB()
		_, err := db.Exec("INSERT INTO Configurations (Id, Value, CreateAt) VALUES ($1, $2, $3)", id, `{"ServiceSettings": {"SiteURL": 5}}`, model.GetMillis())
		s.Require().NoError(err)
		defer func() {
			_, deleteErr := db.Exec("DELETE FROM Configurations WHERE Id = $1", id)
			s.Require().NoError(deleteErr)
		}()

		err = configHistoryCmdF(s.th.SystemAdminClient, newConfigHistoryCmd(s.T(), 2, false), nil)
		s.Require().NoError(err)
		s.Require().Len(printer.GetLines(), 2)
		s.Require().NotContains(printer.GetLines()[0], "(can't be read)")
		s.Require().Contains(printer.GetLines()[1], id)
		s.Require().Contains(printer.GetLines()[1], "(can't be read)")
	})
}

func (s *MmctlE2ETestSuite) TestConfigHistoryCmdWithoutDatabaseStore() {
	s.SetupTestHelper()

	s.RunForSystemAdminAndLocal("List the saved configurations of a memory store", func(c client.Client) {
		err := configHistoryCmdF(c, newConfigHistoryCmd(s.T(), 2, false), nil)
		s.Require().ErrorContains(err, "Configuration history is only available when the configuration is stored in the database.")
		s.Require().Empty(printer.GetLines())
	})
}

func (s *MmctlE2ETestSuite) TestConfigRollbackCmd() {
	s.SetupTestHelperWithDatabaseConfigStore()

	s.RunForSystemAdminAndLocal("Roll back to a saved configuration", func(c client.Client) {
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal("Old Site", *s.th.App.Config().TeamSettings.SiteName)
		s.Require().Equal("Old Site", *s.storedConfig().TeamSettings.SiteName)
		s.Require().Len(printer.GetLines(), 1)
		s.Require().Equal(&configRollbackResult{
			ConfigId: oldConfigID,
			Changes:  []*model.ConfigChange{{Path: "TeamSettings.SiteName", OldValue: "New Site", NewValue: "Old Site"}},
		}, printer.GetLines()[0])
	})

	s.RunForSystemAdminAndLocal("List the settings that would change with --dry-run", func(c client.Client) {
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })
		activeConfigID := s.latestConfigID()

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), false, true), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal("New Site", *s.th.App.Config().TeamSettings.SiteName)
		s.Require().Equal("New Site", *s.storedConfig().TeamSettings.SiteName)
		s.Require().Equal(activeConfigID, s.latestConfigID())
		s.Require().Equal([]any{&configRollbackResult{
			ConfigId: oldConfigID,
			DryRun:   true,
			Changes:  []*model.ConfigChange{{Path: "TeamSettings.SiteName", OldValue: "New Site", NewValue: "Old Site"}},
		}}, printer.GetLines())
	})

	s.Run("Show the settings that would change and that changed", func() {
		printer.SetFormat(printer.FormatPlain)
		defer printer.SetFormat(printer.FormatJSON)
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })

		err := configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), false, true), []string{oldConfigID})
		s.Require().NoError(err)
		err = configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		err = configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), false, true), []string{oldConfigID})
		s.Require().NoError(err)
		err = configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal([]any{
			"Rolling back to saved configuration " + oldConfigID + " would change these settings:\n  TeamSettings.SiteName: \"New Site\" -> \"Old Site\"",
			"Rolled back to saved configuration " + oldConfigID + ". Changed settings:\n  TeamSettings.SiteName: \"New Site\" -> \"Old Site\"",
			"Rolling back to saved configuration " + oldConfigID + " would change no settings.",
			"Rolled back to saved configuration " + oldConfigID + ". No settings changed.",
		}, printer.GetLines())
	})

	s.RunForSystemAdminAndLocal("Restore sensitive values", func(c client.Client) {
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.SMTPPassword = "old-password" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.EmailSettings.SMTPPassword = "new-password" })

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal("old-password", *s.th.App.Config().EmailSettings.SMTPPassword)
		s.Require().Equal("old-password", *s.storedConfig().EmailSettings.SMTPPassword)
		s.Require().Equal(&configRollbackResult{
			ConfigId: oldConfigID,
			Changes:  []*model.ConfigChange{{Path: "EmailSettings.SMTPPassword", OldValue: model.FakeSetting, NewValue: model.FakeSetting}},
		}, printer.GetLines()[0])
	})

	s.RunForSystemAdminAndLocal("Restore database replicas and empty sensitive values", func(c client.Client) {
		defer s.th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.SqlSettings.DataSourceReplicas = []string{}
			cfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{}
		})
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SMTPPassword = ""
			cfg.SqlSettings.DataSourceReplicas = []string{"postgres://replica0", "postgres://replica1"}
			cfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{}
		})
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SMTPPassword = "new-password"
			cfg.SqlSettings.DataSourceReplicas = []string{"postgres://replica0"}
			cfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{{DataSource: new("postgres://replica0"), QueryAbsoluteLag: new("select 1")}}
		})

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		for _, cfg := range []*model.Config{s.th.App.Config(), s.storedConfig()} {
			s.Require().Empty(*cfg.EmailSettings.SMTPPassword)
			s.Require().Equal([]string{"postgres://replica0", "postgres://replica1"}, cfg.SqlSettings.DataSourceReplicas)
			s.Require().Empty(cfg.SqlSettings.ReplicaLagSettings)
		}

		result := printer.GetLines()[0].(*configRollbackResult)
		var paths []string
		for _, change := range result.Changes {
			paths = append(paths, change.Path)
		}
		s.Require().ElementsMatch([]string{"EmailSettings.SMTPPassword", "SqlSettings.DataSourceReplicas", "SqlSettings.ReplicaLagSettings"}, paths)
		printed, err := json.Marshal(result)
		s.Require().NoError(err)
		s.Require().NotContains(string(printed), "postgres://")
		s.Require().NotContains(string(printed), "new-password")
	})

	s.RunForSystemAdminAndLocal("Show the values of plugin settings, except sensitive ones", func(c client.Client) {
		pluginID := "com.example.rollback"
		pluginDir := filepath.Join(*s.th.App.Config().PluginSettings.Directory, pluginID)
		s.Require().NoError(os.MkdirAll(pluginDir, 0700))
		defer os.RemoveAll(pluginDir)
		manifest := `{"id": "` + pluginID + `", "settings_schema": {"settings": [{"key": "Color", "type": "text"}, {"key": "Token", "type": "text", "secret": true}]}}`
		s.Require().NoError(os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0600))
		savePluginSettings := func(color, token string) {
			s.th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.PluginSettings.Plugins[pluginID] = map[string]any{"color": color, "token": token}
			})
		}
		defer s.th.App.UpdateConfig(func(cfg *model.Config) { delete(cfg.PluginSettings.Plugins, pluginID) })

		savePluginSettings("red", "old-token")
		oldConfigID := s.latestConfigID()
		savePluginSettings("blue", "new-token")

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal(map[string]any{"color": "red", "token": "old-token"}, s.th.App.Config().PluginSettings.Plugins[pluginID])
		s.Require().Equal(&configRollbackResult{
			ConfigId: oldConfigID,
			Changes: []*model.ConfigChange{
				{Path: "PluginSettings.Plugins." + pluginID + ".color", OldValue: "blue", NewValue: "red"},
				{Path: "PluginSettings.Plugins." + pluginID + ".token", OldValue: model.FakeSetting, NewValue: model.FakeSetting},
			},
		}, printer.GetLines()[0])
	})

	s.Run("Keep the settings of plugins when rolling back to enable plugins", func() {
		pluginID := "com.example.uninstalled"
		defer s.th.App.UpdateConfig(func(cfg *model.Config) {
			delete(cfg.PluginSettings.Plugins, pluginID)
			*cfg.PluginSettings.Enable = true
		})
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Enable = true
			cfg.PluginSettings.Plugins[pluginID] = map[string]any{"key": "value"}
		})
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.Enable = false })

		err := configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		for _, cfg := range []*model.Config{s.th.App.Config(), s.storedConfig()} {
			s.Require().True(*cfg.PluginSettings.Enable)
			s.Require().Equal(map[string]any{"key": "value"}, cfg.PluginSettings.Plugins[pluginID])
		}
		s.Require().Equal(&configRollbackResult{
			ConfigId: oldConfigID,
			Changes:  []*model.ConfigChange{{Path: "PluginSettings.Enable", OldValue: false, NewValue: true}},
		}, printer.GetLines()[0])
	})

	s.Run("Keep the settings that can't be changed through the API without local mode", func() {
		defer s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ImportSettings.Directory = "./import" })
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.SiteName = "Old Site"
			*cfg.ImportSettings.Directory = "./old-import"
		})
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.SiteName = "New Site"
			*cfg.ImportSettings.Directory = "./new-import"
		})

		err := configRollbackCmdF(s.th.SystemAdminClient, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		for _, cfg := range []*model.Config{s.th.App.Config(), s.storedConfig()} {
			s.Require().Equal("Old Site", *cfg.TeamSettings.SiteName)
			s.Require().Equal("./new-import", *cfg.ImportSettings.Directory)
		}

		err = configRollbackCmdF(s.th.LocalClient, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal("./old-import", *s.th.App.Config().ImportSettings.Directory)
		s.Require().Equal("./old-import", *s.storedConfig().ImportSettings.Directory)
	})

	s.RunForSystemAdminAndLocal("Roll back to an unknown configuration", func(c client.Client) {
		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), false, false), []string{model.NewId()})
		s.Require().ErrorContains(err, "No saved configuration has this ID.")
		s.Require().Empty(printer.GetLines())
	})

	s.RunForSystemAdminAndLocal("Roll back to an invalid configuration ID", func(c client.Client) {
		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{"not-an-id"})
		s.Require().EqualError(err, "invalid configuration ID: not-an-id")
		s.Require().Empty(printer.GetLines())
	})

	s.Run("Roll back the settings the user may change", func() {
		s.th.AddPermissionToRole(s.T(), model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer s.th.RemovePermissionFromRole(s.T(), model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		s.th.AddPermissionToRole(s.T(), model.PermissionSysconsoleWriteEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer s.th.RemovePermissionFromRole(s.T(), model.PermissionSysconsoleWriteEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "" })
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
			*cfg.TeamSettings.SiteName = "Old Site"
			cfg.RateLimitSettings.VaryByHeader = "X-Old"
		})
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.SiteName = "New Site"
			cfg.RateLimitSettings.VaryByHeader = "X-New"
		})

		err := configRollbackCmdF(s.th.Client, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		for _, cfg := range []*model.Config{s.th.App.Config(), s.storedConfig()} {
			s.Require().Equal("X-Old", cfg.RateLimitSettings.VaryByHeader)
			s.Require().Equal("New Site", *cfg.TeamSettings.SiteName)
			s.Require().Equal("http://localhost:8065", *cfg.ServiceSettings.SiteURL)
		}
		s.Require().Equal(&configRollbackResult{
			ConfigId: oldConfigID,
			Changes:  []*model.ConfigChange{{Path: "RateLimitSettings.VaryByHeader", OldValue: "X-New", NewValue: "X-Old"}},
		}, printer.GetLines()[0])
	})

	s.Run("Roll back without permission", func() {
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })

		err := configRollbackCmdF(s.th.Client, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().Error(err)
		s.Require().Equal("New Site", *s.th.App.Config().TeamSettings.SiteName)
		s.Require().Equal("New Site", *s.storedConfig().TeamSettings.SiteName)
		s.Require().Empty(printer.GetLines())
	})
}

func (s *MmctlE2ETestSuite) TestConfigRollbackCmdWithEnvironmentOverrides() {
	s.T().Setenv("MM_SERVICESETTINGS_SITEURL", "http://localhost:8065")
	s.SetupTestHelperWithDatabaseConfigStore()

	s.RunForSystemAdminAndLocal("Roll back with the site URL set by an environment variable", func(c client.Client) {
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "Old Site" })
		oldConfigID := s.latestConfigID()
		s.th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.SiteName = "New Site" })

		err := configRollbackCmdF(c, newConfigRollbackCmd(s.T(), true, false), []string{oldConfigID})
		s.Require().NoError(err)
		s.Require().Equal("Old Site", *s.th.App.Config().TeamSettings.SiteName)
		s.Require().Equal("http://localhost:8065", *s.th.App.Config().ServiceSettings.SiteURL)
		stored := s.storedConfig()
		s.Require().Equal("Old Site", *stored.TeamSettings.SiteName)
		s.Require().Empty(*stored.ServiceSettings.SiteURL)
	})
}
