// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/utils/timeutils"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestGetConfig(t *testing.T) {
	th := Setup(t)
	client := th.Client

	_, resp, err := client.GetConfig(context.Background())
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	t.Run("Get config for system admin client", func(t *testing.T) {
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)

		require.NotEqual(t, "", cfg.TeamSettings.SiteName)

		if *cfg.LdapSettings.BindPassword != model.FakeSetting && *cfg.LdapSettings.BindPassword != "" {
			require.FailNow(t, "did not sanitize properly")
		}
		require.Equal(t, model.FakeSetting, *cfg.FileSettings.PublicLinkSalt, "did not sanitize properly")

		if *cfg.FileSettings.AmazonS3SecretAccessKey != model.FakeSetting && *cfg.FileSettings.AmazonS3SecretAccessKey != "" {
			require.FailNow(t, "did not sanitize properly")
		}
		if *cfg.EmailSettings.SMTPPassword != model.FakeSetting && *cfg.EmailSettings.SMTPPassword != "" {
			require.FailNow(t, "did not sanitize properly")
		}
		if *cfg.GitLabSettings.Secret != model.FakeSetting && *cfg.GitLabSettings.Secret != "" {
			require.FailNow(t, "did not sanitize properly")
		}
		require.Equal(t, model.FakeSetting, *cfg.SqlSettings.DataSource, "did not sanitize properly")
		if !strings.Contains(strings.Join(cfg.SqlSettings.DataSourceReplicas, " "), model.FakeSetting) && len(cfg.SqlSettings.DataSourceReplicas) != 0 {
			require.FailNow(t, "did not sanitize properly")
		}
		if !strings.Contains(strings.Join(cfg.SqlSettings.DataSourceSearchReplicas, " "), model.FakeSetting) && len(cfg.SqlSettings.DataSourceSearchReplicas) != 0 {
			require.FailNow(t, "did not sanitize properly")
		}
	})

	t.Run("Get config for local client", func(t *testing.T) {
		cfg, _, err := th.LocalClient.GetConfig(context.Background())
		require.NoError(t, err)

		require.NotEqual(t, model.FakeSetting, *cfg.SqlSettings.DataSource)
		require.NotEqual(t, model.FakeSetting, *cfg.FileSettings.PublicLinkSalt)
	})
}

func TestGetConfigWithAccessTag(t *testing.T) {
	th := Setup(t)

	// set some values so that we know they're not blank
	mockVaryByHeader := model.NewId()
	mockSupportEmail := model.NewId() + "@mattermost.com"
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.RateLimitSettings.VaryByHeader = mockVaryByHeader
		cfg.SupportSettings.SupportEmail = &mockSupportEmail
	})

	_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
	require.NoError(t, err)

	// add read sysconsole environment config
	th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
	defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)

	cfg, _, err := th.Client.GetConfig(context.Background())
	require.NoError(t, err)

	t.Run("Cannot read value without permission", func(t *testing.T) {
		assert.Nil(t, cfg.SupportSettings.SupportEmail)
	})

	t.Run("Can read value with permission", func(t *testing.T) {
		assert.Equal(t, mockVaryByHeader, cfg.RateLimitSettings.VaryByHeader)
	})

	t.Run("Contains Feature Flags", func(t *testing.T) {
		assert.NotNil(t, cfg.FeatureFlags)
	})
}

func TestGetConfigAnyFlagsAccess(t *testing.T) {
	th := Setup(t)

	_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
	require.NoError(t, err)
	_, resp, _ := th.Client.GetConfig(context.Background())

	t.Run("Check permissions error with no sysconsole read permission", func(t *testing.T) {
		CheckForbiddenStatus(t, resp)
	})

	// add read sysconsole environment config
	th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
	defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)

	cfg, _, err := th.Client.GetConfig(context.Background())
	require.NoError(t, err)
	t.Run("Can read value with permission", func(t *testing.T) {
		assert.NotNil(t, cfg.FeatureFlags)
		assert.NotNil(t, cfg.ExperimentalSettings.RestrictSystemAdmin)
	})
}

func TestReloadConfig(t *testing.T) {
	th := Setup(t)
	client := th.Client

	t.Run("as system user", func(t *testing.T) {
		resp, err := client.ReloadConfig(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, err := client.ReloadConfig(context.Background())
		require.NoError(t, err)
	}, "as system admin and local mode")

	t.Run("as restricted system admin", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		resp, err := client.ReloadConfig(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestUpdateConfig(t *testing.T) {
	th := Setup(t)
	client := th.Client

	cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	_, resp, err := client.UpdateConfig(context.Background(), cfg)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		SiteName := th.App.Config().TeamSettings.SiteName

		*cfg.TeamSettings.SiteName = "MyFancyName"
		cfg, _, err = client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		require.Equal(t, "MyFancyName", *cfg.TeamSettings.SiteName, "It should update the SiteName")

		//Revert the change
		cfg.TeamSettings.SiteName = SiteName
		cfg, _, err = client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		require.Equal(t, SiteName, cfg.TeamSettings.SiteName, "It should update the SiteName")

		t.Run("Should set defaults for missing fields", func(t *testing.T) {
			_, err = th.SystemAdminClient.DoAPIPut(context.Background(), "/config", "{}")
			require.NoError(t, err)
		})

		t.Run("Should fail with validation error if invalid config setting is passed", func(t *testing.T) {
			//Revert the change
			badcfg := cfg.Clone()
			badcfg.PasswordSettings.MinimumLength = new(4)
			_, resp, err = client.UpdateConfig(context.Background(), badcfg)
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
			CheckErrorID(t, err, "model.config.is_valid.password_length.app_error")
		})
	})

	t.Run("Ensure PluginSettings.EnableUploads settings are protected", func(t *testing.T) {
		t.Run("sysadmin", func(t *testing.T) {
			oldEnableUploads := *th.App.Config().PluginSettings.EnableUploads
			*cfg.PluginSettings.EnableUploads = !oldEnableUploads

			cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldEnableUploads, *cfg.PluginSettings.EnableUploads)
			assert.Equal(t, oldEnableUploads, *th.App.Config().PluginSettings.EnableUploads)

			cfg.PluginSettings.EnableUploads = nil
			cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldEnableUploads, *cfg.PluginSettings.EnableUploads)
			assert.Equal(t, oldEnableUploads, *th.App.Config().PluginSettings.EnableUploads)
		})

		t.Run("local mode", func(t *testing.T) {
			oldEnableUploads := *th.App.Config().PluginSettings.EnableUploads
			*cfg.PluginSettings.EnableUploads = !oldEnableUploads

			cfg, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.NotEqual(t, oldEnableUploads, *cfg.PluginSettings.EnableUploads)
			assert.NotEqual(t, oldEnableUploads, *th.App.Config().PluginSettings.EnableUploads)

			cfg.PluginSettings.EnableUploads = nil
			cfg, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldEnableUploads, *cfg.PluginSettings.EnableUploads)
			assert.Equal(t, oldEnableUploads, *th.App.Config().PluginSettings.EnableUploads)
		})
	})

	t.Run("Should not be able to modify PluginSettings.SignaturePublicKeyFiles", func(t *testing.T) {
		t.Run("sysadmin", func(t *testing.T) {
			oldPublicKeys := th.App.Config().PluginSettings.SignaturePublicKeyFiles
			cfg.PluginSettings.SignaturePublicKeyFiles = append(cfg.PluginSettings.SignaturePublicKeyFiles, "new_signature")

			cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldPublicKeys, cfg.PluginSettings.SignaturePublicKeyFiles)
			assert.Equal(t, oldPublicKeys, th.App.Config().PluginSettings.SignaturePublicKeyFiles)

			cfg.PluginSettings.SignaturePublicKeyFiles = nil
			cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldPublicKeys, cfg.PluginSettings.SignaturePublicKeyFiles)
			assert.Equal(t, oldPublicKeys, th.App.Config().PluginSettings.SignaturePublicKeyFiles)
		})

		t.Run("local mode", func(t *testing.T) {
			oldPublicKeys := th.App.Config().PluginSettings.SignaturePublicKeyFiles
			cfg.PluginSettings.SignaturePublicKeyFiles = append(cfg.PluginSettings.SignaturePublicKeyFiles, "new_signature")

			cfg, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.NotEqual(t, oldPublicKeys, cfg.PluginSettings.SignaturePublicKeyFiles)
			assert.NotEqual(t, oldPublicKeys, th.App.Config().PluginSettings.SignaturePublicKeyFiles)

			cfg.PluginSettings.SignaturePublicKeyFiles = nil
			cfg, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			assert.Equal(t, oldPublicKeys, cfg.PluginSettings.SignaturePublicKeyFiles)
			assert.Equal(t, oldPublicKeys, th.App.Config().PluginSettings.SignaturePublicKeyFiles)
		})
	})

	t.Run("Should not be able to modify PluginSettings.MarketplaceURL if EnableUploads is disabled", func(t *testing.T) {
		oldURL := "hello.com"
		newURL := "new.com"
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.EnableUploads = false
			*cfg.PluginSettings.MarketplaceURL = oldURL
		})

		cfg2 := th.App.Config().Clone()
		*cfg2.PluginSettings.MarketplaceURL = newURL

		cfg2, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg2)
		require.NoError(t, err)
		assert.Equal(t, oldURL, *cfg2.PluginSettings.MarketplaceURL)

		// Allowing uploads
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.EnableUploads = true
			*cfg.PluginSettings.MarketplaceURL = oldURL
		})

		cfg2 = th.App.Config().Clone()
		*cfg2.PluginSettings.MarketplaceURL = newURL

		cfg2, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg2)
		require.NoError(t, err)
		assert.Equal(t, newURL, *cfg2.PluginSettings.MarketplaceURL)
	})

	t.Run("Should not be able to modify ComplianceSettings.Directory in cloud", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicense("cloud"))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		cfg2 := th.App.Config().Clone()
		*cfg2.ComplianceSettings.Directory = "hellodir"

		_, resp, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg2)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("Should not be able to modify ImportSettings.Directory", func(t *testing.T) {
		t.Run("sysadmin", func(t *testing.T) {
			oldDirectory := *th.App.Config().ImportSettings.Directory
			cfg2 := th.App.Config().Clone()
			*cfg2.ImportSettings.Directory = "./new-import-dir"

			cfg2, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg2)
			require.NoError(t, err)
			assert.Equal(t, oldDirectory, *cfg2.ImportSettings.Directory)
			assert.Equal(t, oldDirectory, *th.App.Config().ImportSettings.Directory)

			cfg2.ImportSettings.Directory = nil
			cfg2, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg2)
			require.NoError(t, err)
			assert.Equal(t, oldDirectory, *cfg2.ImportSettings.Directory)
			assert.Equal(t, oldDirectory, *th.App.Config().ImportSettings.Directory)
		})

		t.Run("local mode", func(t *testing.T) {
			oldDirectory := *th.App.Config().ImportSettings.Directory
			cfg2 := th.App.Config().Clone()
			newDirectory := "./new-import-dir"
			*cfg2.ImportSettings.Directory = newDirectory

			cfg2, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg2)
			require.NoError(t, err)
			assert.Equal(t, newDirectory, *cfg2.ImportSettings.Directory)
			assert.Equal(t, newDirectory, *th.App.Config().ImportSettings.Directory)

			cfg2.ImportSettings.Directory = nil
			cfg2, _, err = th.LocalClient.UpdateConfig(context.Background(), cfg2)
			require.NoError(t, err)
			assert.Equal(t, oldDirectory, *cfg2.ImportSettings.Directory)
			assert.Equal(t, oldDirectory, *th.App.Config().ImportSettings.Directory)
		})
	})

	t.Run("System Admin should not be able to clear Site URL", func(t *testing.T) {
		siteURL := cfg.ServiceSettings.SiteURL
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.ServiceSettings.SiteURL = siteURL })

		nonEmptyURL := "http://localhost"
		cfg.ServiceSettings.SiteURL = &nonEmptyURL

		// Set the SiteURL
		cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		require.Equal(t, nonEmptyURL, *cfg.ServiceSettings.SiteURL)

		// Check that the Site URL can't be cleared
		cfg.ServiceSettings.SiteURL = new("")
		cfg, resp, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "api.config.update_config.clear_siteurl.app_error")
		// Check that the Site URL wasn't cleared
		cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		require.Equal(t, nonEmptyURL, *cfg.ServiceSettings.SiteURL)
	})

	t.Run("Should keep the settings of plugins that aren't shown unless they are sent", func(t *testing.T) {
		pluginDir := filepath.Join(*th.App.Config().PluginSettings.Directory, "com.example.installed")
		require.NoError(t, os.MkdirAll(pluginDir, 0700))
		defer os.RemoveAll(pluginDir)
		require.NoError(t, os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"id": "com.example.installed"}`), 0600))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Plugins["com.example.installed"] = map[string]any{"key": "installed"}
			cfg.PluginSettings.Plugins["com.example.uninstalled"] = map[string]any{"key": "uninstalled"}
			cfg.PluginSettings.Plugins["com.example.replaced"] = map[string]any{"key": "old"}
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			delete(cfg.PluginSettings.Plugins, "com.example.installed")
			delete(cfg.PluginSettings.Plugins, "com.example.uninstalled")
			delete(cfg.PluginSettings.Plugins, "com.example.replaced")
		})

		cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		require.Contains(t, cfg.PluginSettings.Plugins, "com.example.installed")
		require.NotContains(t, cfg.PluginSettings.Plugins, "com.example.uninstalled")
		require.NotContains(t, cfg.PluginSettings.Plugins, "com.example.replaced")

		delete(cfg.PluginSettings.Plugins, "com.example.installed")
		cfg.PluginSettings.Plugins["com.example.replaced"] = map[string]any{"key": "new"}
		_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		plugins := th.App.Config().PluginSettings.Plugins
		require.NotContains(t, plugins, "com.example.installed")
		require.Equal(t, map[string]any{"key": "uninstalled"}, plugins["com.example.uninstalled"])
		require.Equal(t, map[string]any{"key": "new"}, plugins["com.example.replaced"])
	})
}

func TestSaveConfigAllowedThemes(t *testing.T) {
	legacy := []string{" old-theme ", ""}
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.ThemeSettings.AllowedThemes = legacy
	})
	client := th.SystemAdminClient
	ctx := t.Context()

	t.Run("unchanged legacy list does not block unrelated edits", func(t *testing.T) {
		cfg, _, err := client.PatchConfig(ctx, &model.Config{TeamSettings: model.TeamSettings{SiteName: new("Patched site")}})
		require.NoError(t, err)
		require.Equal(t, legacy, cfg.ThemeSettings.AllowedThemes)
		require.Equal(t, "Patched site", *cfg.TeamSettings.SiteName)

		// The System Console trims entries and drops blanks when submitting a form.
		cfg.ThemeSettings.AllowedThemes = []string{"old-theme"}
		cfg.TeamSettings.SiteName = new("Updated site")
		cfg, _, err = client.UpdateConfig(ctx, cfg)
		require.NoError(t, err)
		require.Equal(t, []string{"old-theme"}, cfg.ThemeSettings.AllowedThemes)
		require.Equal(t, "Updated site", *cfg.TeamSettings.SiteName)
	})

	t.Run("changed all-unrecognized list is rejected by update and patch", func(t *testing.T) {
		invalid := []string{" default ", "", "missing"}
		cfg, _, err := client.GetConfig(ctx)
		require.NoError(t, err)
		before := cfg.ThemeSettings.AllowedThemes
		cfg.ThemeSettings.AllowedThemes = invalid
		_, resp, err := client.UpdateConfig(ctx, cfg)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.save_config.allowed_themes.app_error")

		_, resp, err = client.PatchConfig(ctx, &model.Config{ThemeSettings: model.ThemeSettings{AllowedThemes: invalid}})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.save_config.allowed_themes.app_error")
		require.Equal(t, before, th.App.Config().ThemeSettings.AllowedThemes)
	})

	t.Run("can correct a legacy list", func(t *testing.T) {
		themes := []string{"unknown", "  ONYX "}
		cfg, _, err := client.PatchConfig(ctx, &model.Config{ThemeSettings: model.ThemeSettings{AllowedThemes: themes}})
		require.NoError(t, err)
		require.Equal(t, themes, cfg.ThemeSettings.AllowedThemes)
	})
}

func TestSaveConfigDefaultSchemeThemes(t *testing.T) {
	th := Setup(t)
	client := th.SystemAdminClient
	ctx := t.Context()

	t.Run("a preset of the other scheme is rejected by update and patch", func(t *testing.T) {
		cfg, _, err := client.GetConfig(ctx)
		require.NoError(t, err)
		cfg.ThemeSettings.DefaultLightTheme = new("onyx")
		_, resp, err := client.UpdateConfig(ctx, cfg)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "model.config.is_valid.theme_settings.default_light_theme.app_error")

		_, resp, err = client.PatchConfig(ctx, &model.Config{ThemeSettings: model.ThemeSettings{DefaultDarkTheme: new("denim")}})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "model.config.is_valid.theme_settings.default_dark_theme.app_error")
		require.Empty(t, *th.App.Config().ThemeSettings.DefaultLightTheme)
		require.Empty(t, *th.App.Config().ThemeSettings.DefaultDarkTheme)
	})

	t.Run("presets of the matching scheme are saved", func(t *testing.T) {
		cfg, _, err := client.PatchConfig(ctx, &model.Config{ThemeSettings: model.ThemeSettings{
			DefaultFollowOSAppearance: new(false),
			DefaultLightTheme:         new("sapphire"),
			DefaultDarkTheme:          new("indigo"),
		}})
		require.NoError(t, err)
		require.False(t, *cfg.ThemeSettings.DefaultFollowOSAppearance)
		require.Equal(t, "sapphire", *cfg.ThemeSettings.DefaultLightTheme)
		require.Equal(t, "indigo", *cfg.ThemeSettings.DefaultDarkTheme)
	})
}

func TestGetConfigWithoutManageSystemPermission(t *testing.T) {
	th := Setup(t)
	_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
	require.NoError(t, err)

	t.Run("any sysconsole read permission provides config read access", func(t *testing.T) {
		// forbidden by default
		_, resp, err := th.Client.GetConfig(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		// add any sysconsole read permission
		th.AddPermissionToRole(t, model.SysconsoleReadPermissions[0].Id, model.SystemUserRoleId)
		_, _, err = th.Client.GetConfig(context.Background())
		// should be readable now
		require.NoError(t, err)
	})
}

func TestUpdateConfigWithoutManageSystemPermission(t *testing.T) {
	th := Setup(t)
	_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
	require.NoError(t, err)

	// add read sysconsole integrations config
	th.AddPermissionToRole(t, model.PermissionSysconsoleReadIntegrationsIntegrationManagement.Id, model.SystemUserRoleId)
	defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadIntegrationsIntegrationManagement.Id, model.SystemUserRoleId)

	t.Run("sysconsole read permission does not provides config write access", func(t *testing.T) {
		// should be readable because has a sysconsole read permission
		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)

		_, resp, err := th.Client.UpdateConfig(context.Background(), cfg)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("the wrong write permission does not grant access", func(t *testing.T) {
		// should be readable because has a sysconsole read permission
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)

		originalValue := *cfg.ServiceSettings.AllowCorsFrom

		// add the wrong write permission
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteAboutEditionAndLicense.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAboutEditionAndLicense.Id, model.SystemUserRoleId)

		// try update a config value allowed by sysconsole WRITE integrations
		mockVal := model.NewId()
		cfg.ServiceSettings.AllowCorsFrom = &mockVal
		_, _, err = th.Client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		// ensure the config setting was not updated
		cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Equal(t, *cfg.ServiceSettings.AllowCorsFrom, originalValue)
	})

	t.Run("config value is writeable by specific system console permission", func(t *testing.T) {
		// should be readable because has a sysconsole read permission
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)

		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)

		// try update a config value allowed by sysconsole WRITE integrations
		mockVal := model.NewId()
		cfg.ServiceSettings.AllowCorsFrom = &mockVal
		_, _, err = th.Client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		// ensure the config setting was updated
		cfg, _, err = th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Equal(t, *cfg.ServiceSettings.AllowCorsFrom, mockVal)
	})

	t.Run("the site URL is kept for a user who can't read it", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://localhost:8065" })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "" })
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.Nil(t, cfg.ServiceSettings.SiteURL)

		mockVal := model.NewId()
		cfg.ServiceSettings.AllowCorsFrom = &mockVal
		_, _, err = th.Client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		assert.Equal(t, mockVal, *th.App.Config().ServiceSettings.AllowCorsFrom)
		assert.Equal(t, "http://localhost:8065", *th.App.Config().ServiceSettings.SiteURL)
	})
}

func TestConfigFilterDoesNotLogUnrecognizedAccessTag(t *testing.T) {
	th := Setup(t)

	const unrecognizedTagMsg = "Unrecognized config permissions tag value."

	captureLogs := func(t *testing.T) *mlog.Buffer {
		t.Helper()
		buffer := &mlog.Buffer{}
		require.NoError(t, mlog.AddWriterTarget(th.TestLogger, buffer, true, mlog.StdAll...))
		return buffer
	}

	t.Run("system admin patch", func(t *testing.T) {
		buffer := captureLogs(t)

		siteName := model.NewId()
		_, _, err := th.SystemAdminClient.PatchConfig(context.Background(), &model.Config{
			TeamSettings: model.TeamSettings{SiteName: &siteName},
		})
		require.NoError(t, err)
		require.Equal(t, siteName, *th.App.Config().TeamSettings.SiteName)

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, buffer, mlog.LvlWarn.Name, unrecognizedTagMsg)
	})

	t.Run("system admin update", func(t *testing.T) {
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		buffer := captureLogs(t)

		siteName := model.NewId()
		cfg.TeamSettings.SiteName = &siteName
		_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		require.Equal(t, siteName, *th.App.Config().TeamSettings.SiteName)

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, buffer, mlog.LvlWarn.Name, unrecognizedTagMsg)
	})

	t.Run("update by user with a system console write permission but without manage_system", func(t *testing.T) {
		_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
		require.NoError(t, err)
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadIntegrationsCors.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteIntegrationsCors.Id, model.SystemUserRoleId)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		buffer := captureLogs(t)

		allowCorsFrom := model.NewId()
		cfg.ServiceSettings.AllowCorsFrom = &allowCorsFrom
		_, _, err = th.Client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		require.Equal(t, allowCorsFrom, *th.App.Config().ServiceSettings.AllowCorsFrom)

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, buffer, mlog.LvlWarn.Name, unrecognizedTagMsg)
	})

	t.Run("environment config read by user without system console read permissions", func(t *testing.T) {
		_, _, err := th.Client.Login(context.Background(), th.BasicUser.Username, th.BasicUser.Password)
		require.NoError(t, err)
		buffer := captureLogs(t)

		envConfig, _, err := th.Client.GetEnvironmentConfig(context.Background())
		require.NoError(t, err)
		require.Empty(t, envConfig)

		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertNoLog(t, buffer, mlog.LvlWarn.Name, unrecognizedTagMsg)
	})
}

func TestUpdateConfigMessageExportSpecialHandling(t *testing.T) {
	th := Setup(t)

	messageExportEnabled := *th.App.Config().MessageExportSettings.EnableExport
	messageExportTimestamp := *th.App.Config().MessageExportSettings.ExportFromTimestamp

	defer th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.MessageExportSettings.EnableExport = messageExportEnabled
		*cfg.MessageExportSettings.ExportFromTimestamp = messageExportTimestamp
	})

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.MessageExportSettings.EnableExport = false
		*cfg.MessageExportSettings.ExportFromTimestamp = int64(0)
	})

	// Turn it on, timestamp should be updated.
	cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	*cfg.MessageExportSettings.EnableExport = true
	_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	require.NoError(t, err)

	assert.True(t, *th.App.Config().MessageExportSettings.EnableExport)
	assert.NotEqual(t, int64(0), *th.App.Config().MessageExportSettings.ExportFromTimestamp)

	// Turn it off, timestamp should be cleared.
	cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	*cfg.MessageExportSettings.EnableExport = false
	_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	require.NoError(t, err)

	assert.False(t, *th.App.Config().MessageExportSettings.EnableExport)
	assert.Equal(t, int64(0), *th.App.Config().MessageExportSettings.ExportFromTimestamp)

	// Set a value from the config file.
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.MessageExportSettings.EnableExport = false
		*cfg.MessageExportSettings.ExportFromTimestamp = int64(12345)
	})

	// Turn it on, timestamp should *not* be updated.
	cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	*cfg.MessageExportSettings.EnableExport = true
	_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	require.NoError(t, err)

	assert.True(t, *th.App.Config().MessageExportSettings.EnableExport)
	assert.Equal(t, int64(12345), *th.App.Config().MessageExportSettings.ExportFromTimestamp)

	// Turn it off, timestamp should be cleared.
	cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	*cfg.MessageExportSettings.EnableExport = false
	_, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	require.NoError(t, err)

	assert.False(t, *th.App.Config().MessageExportSettings.EnableExport)
	assert.Equal(t, int64(0), *th.App.Config().MessageExportSettings.ExportFromTimestamp)
}

func TestUpdateConfigRestrictSystemAdmin(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

	t.Run("Restrict flag should be honored for sysadmin", func(t *testing.T) {
		originalCfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)

		cfg := originalCfg.Clone()
		*cfg.TeamSettings.SiteName = "MyFancyName"          // Allowed
		*cfg.ServiceSettings.SiteURL = "http://example.com" // Ignored

		returnedCfg, _, err := th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		require.Equal(t, "MyFancyName", *returnedCfg.TeamSettings.SiteName)
		require.Equal(t, *originalCfg.ServiceSettings.SiteURL, *returnedCfg.ServiceSettings.SiteURL)

		actualCfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)

		require.Equal(t, returnedCfg, actualCfg)
	})

	t.Run("Restrict flag should be ignored by local mode", func(t *testing.T) {
		originalCfg, _, err := th.LocalClient.GetConfig(context.Background())
		require.NoError(t, err)

		cfg := originalCfg.Clone()
		*cfg.TeamSettings.SiteName = "MyFancyName"          // Allowed
		*cfg.ServiceSettings.SiteURL = "http://example.com" // Ignored

		returnedCfg, _, err := th.LocalClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)

		require.Equal(t, "MyFancyName", *returnedCfg.TeamSettings.SiteName)
		require.Equal(t, "http://example.com", *returnedCfg.ServiceSettings.SiteURL)
	})
}

// unsetSMTPServerEnvOverride clears the CI-provided SMTP server override so the test can control that setting.
func unsetSMTPServerEnvOverride(t *testing.T) {
	t.Helper()
	t.Setenv("MM_EMAILSETTINGS_SMTPSERVER", "")
	require.NoError(t, os.Unsetenv("MM_EMAILSETTINGS_SMTPSERVER"))
}

func TestUpdateConfigRecoveryEmailSettingsRequireManageSystem(t *testing.T) {
	unsetSMTPServerEnvOverride(t)
	th := Setup(t)
	th.LoginSystemManager(t)

	const (
		baselineSiteURL    = "http://baseline.example.com"
		baselineSMTPUser   = "baseline-user"
		baselineSMTPPass   = "baseline-password"
		baselineSMTPServer = "baseline-smtp.example.com"
		baselineSMTPPort   = "10025"
		baselineSiteName   = "BaselineName"

		changedSiteURL    = "http://changed.example.com"
		changedSMTPUser   = "changed-user"
		changedSMTPPass   = "changed-password"
		changedSMTPServer = "changed-smtp.example.com"
		changedSMTPPort   = "2525"
		changedSiteName   = "ChangedName"
	)

	resetConfig := func(t *testing.T) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ExperimentalSettings.RestrictSystemAdmin = false
			*cfg.TeamSettings.SiteName = baselineSiteName
			*cfg.ServiceSettings.SiteURL = baselineSiteURL
			*cfg.EmailSettings.EnableSMTPAuth = false
			*cfg.EmailSettings.SMTPUsername = baselineSMTPUser
			*cfg.EmailSettings.SMTPPassword = baselineSMTPPass
			*cfg.EmailSettings.SMTPServer = baselineSMTPServer
			*cfg.EmailSettings.SMTPPort = baselineSMTPPort
			*cfg.EmailSettings.ConnectionSecurity = model.ConnSecurityNone
			*cfg.EmailSettings.SkipServerCertificateVerification = false
		})
	}

	applyChanges := func(cfg *model.Config) {
		cfg.TeamSettings.SiteName = new(changedSiteName)
		cfg.ServiceSettings.SiteURL = new(changedSiteURL)
		cfg.EmailSettings.EnableSMTPAuth = new(true)
		cfg.EmailSettings.SMTPUsername = new(changedSMTPUser)
		cfg.EmailSettings.SMTPPassword = new(changedSMTPPass)
		cfg.EmailSettings.SMTPServer = new(changedSMTPServer)
		cfg.EmailSettings.SMTPPort = new(changedSMTPPort)
		cfg.EmailSettings.ConnectionSecurity = new(model.ConnSecurityTLS)
		cfg.EmailSettings.SkipServerCertificateVerification = new(true)
	}

	// SMTPPassword is masked on read, so it is only checked against the server-side config.
	assertProtectedUnchanged := func(t *testing.T, cfg *model.Config, checkPassword bool) {
		t.Helper()
		assert.Equal(t, baselineSiteURL, *cfg.ServiceSettings.SiteURL, "ServiceSettings.SiteURL")
		assert.False(t, *cfg.EmailSettings.EnableSMTPAuth, "EmailSettings.EnableSMTPAuth")
		assert.Equal(t, baselineSMTPUser, *cfg.EmailSettings.SMTPUsername, "EmailSettings.SMTPUsername")
		if checkPassword {
			assert.Equal(t, baselineSMTPPass, *cfg.EmailSettings.SMTPPassword, "EmailSettings.SMTPPassword")
		}
		assert.Equal(t, baselineSMTPServer, *cfg.EmailSettings.SMTPServer, "EmailSettings.SMTPServer")
		assert.Equal(t, baselineSMTPPort, *cfg.EmailSettings.SMTPPort, "EmailSettings.SMTPPort")
		assert.Equal(t, model.ConnSecurityNone, *cfg.EmailSettings.ConnectionSecurity, "EmailSettings.ConnectionSecurity")
		assert.False(t, *cfg.EmailSettings.SkipServerCertificateVerification, "EmailSettings.SkipServerCertificateVerification")
	}

	assertProtectedChanged := func(t *testing.T, cfg *model.Config, checkPassword bool) {
		t.Helper()
		assert.Equal(t, changedSiteURL, *cfg.ServiceSettings.SiteURL, "ServiceSettings.SiteURL")
		assert.True(t, *cfg.EmailSettings.EnableSMTPAuth, "EmailSettings.EnableSMTPAuth")
		assert.Equal(t, changedSMTPUser, *cfg.EmailSettings.SMTPUsername, "EmailSettings.SMTPUsername")
		if checkPassword {
			assert.Equal(t, changedSMTPPass, *cfg.EmailSettings.SMTPPassword, "EmailSettings.SMTPPassword")
		}
		assert.Equal(t, changedSMTPServer, *cfg.EmailSettings.SMTPServer, "EmailSettings.SMTPServer")
		assert.Equal(t, changedSMTPPort, *cfg.EmailSettings.SMTPPort, "EmailSettings.SMTPPort")
		assert.Equal(t, model.ConnSecurityTLS, *cfg.EmailSettings.ConnectionSecurity, "EmailSettings.ConnectionSecurity")
		assert.True(t, *cfg.EmailSettings.SkipServerCertificateVerification, "EmailSettings.SkipServerCertificateVerification")
	}

	t.Run("system manager update is ignored for protected fields", func(t *testing.T) {
		resetConfig(t)
		t.Cleanup(func() { resetConfig(t) })

		cfg, _, err := th.SystemManagerClient.GetConfig(context.Background())
		require.NoError(t, err)
		applyChanges(cfg)

		returnedCfg, resp, err := th.SystemManagerClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		assert.Equal(t, changedSiteName, *returnedCfg.TeamSettings.SiteName)
		assertProtectedUnchanged(t, returnedCfg, false)

		serverCfg := th.App.Config()
		assert.Equal(t, changedSiteName, *serverCfg.TeamSettings.SiteName)
		assertProtectedUnchanged(t, serverCfg, true)
	})

	t.Run("system manager patch is ignored for protected fields", func(t *testing.T) {
		resetConfig(t)
		t.Cleanup(func() { resetConfig(t) })

		patch := &model.Config{}
		applyChanges(patch)

		returnedCfg, resp, err := th.SystemManagerClient.PatchConfig(context.Background(), patch)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		assert.Equal(t, changedSiteName, *returnedCfg.TeamSettings.SiteName)
		assertProtectedUnchanged(t, returnedCfg, false)

		serverCfg := th.App.Config()
		assert.Equal(t, changedSiteName, *serverCfg.TeamSettings.SiteName)
		assertProtectedUnchanged(t, serverCfg, true)
	})

	for name, client := range map[string]*model.Client4{
		"system admin": th.SystemAdminClient,
		"local mode":   th.LocalClient,
	} {
		t.Run(name+" update changes protected fields", func(t *testing.T) {
			resetConfig(t)
			t.Cleanup(func() { resetConfig(t) })

			cfg, _, err := client.GetConfig(context.Background())
			require.NoError(t, err)
			applyChanges(cfg)

			returnedCfg, resp, err := client.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			assert.Equal(t, changedSiteName, *returnedCfg.TeamSettings.SiteName)
			assertProtectedChanged(t, returnedCfg, false)

			serverCfg := th.App.Config()
			assert.Equal(t, changedSiteName, *serverCfg.TeamSettings.SiteName)
			assertProtectedChanged(t, serverCfg, true)
		})

		t.Run(name+" patch changes protected fields", func(t *testing.T) {
			resetConfig(t)
			t.Cleanup(func() { resetConfig(t) })

			patch := &model.Config{}
			applyChanges(patch)

			returnedCfg, resp, err := client.PatchConfig(context.Background(), patch)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			assert.Equal(t, changedSiteName, *returnedCfg.TeamSettings.SiteName)
			assertProtectedChanged(t, returnedCfg, false)

			serverCfg := th.App.Config()
			assert.Equal(t, changedSiteName, *serverCfg.TeamSettings.SiteName)
			assertProtectedChanged(t, serverCfg, true)
		})
	}
}

func TestUpdateConfigRecoveryEmailSettingsCustomRoleWithoutManageSystem(t *testing.T) {
	unsetSMTPServerEnvOverride(t)
	th := Setup(t).InitBasic(t)

	for _, permissionID := range []string{
		model.PermissionSysconsoleWriteEnvironmentSMTP.Id,
		model.PermissionSysconsoleReadEnvironmentSMTP.Id,
		model.PermissionSysconsoleWriteEnvironmentWebServer.Id,
		model.PermissionSysconsoleReadEnvironmentWebServer.Id,
		model.PermissionSysconsoleWriteAuthenticationSaml.Id,
		model.PermissionSysconsoleReadAuthenticationSaml.Id,
	} {
		th.AddPermissionToRole(t, permissionID, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, permissionID, model.SystemUserRoleId)
	}

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://baseline.example.com"
		*cfg.ServiceSettings.EnableInsecureOutgoingConnections = false
		*cfg.EmailSettings.SMTPServer = "baseline-smtp.example.com"
		*cfg.EmailSettings.SMTPPassword = "baseline-password"
	})

	for name, send := range map[string]func(cfg *model.Config) (*model.Response, error){
		"update": func(cfg *model.Config) (*model.Response, error) {
			_, resp, err := th.Client.UpdateConfig(context.Background(), cfg)
			return resp, err
		},
		"patch": func(cfg *model.Config) (*model.Response, error) {
			_, resp, err := th.Client.PatchConfig(context.Background(), cfg)
			return resp, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := &model.Config{}
			if name == "update" {
				cfg = th.App.Config().Clone()
			}
			cfg.ServiceSettings.SiteURL = new("http://changed.example.com")
			cfg.ServiceSettings.EnableInsecureOutgoingConnections = new(true)
			cfg.EmailSettings.SMTPServer = new("changed-smtp.example.com")
			cfg.EmailSettings.SMTPPassword = new("changed-password")

			resp, err := send(cfg)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			serverCfg := th.App.Config()
			assert.True(t, *serverCfg.ServiceSettings.EnableInsecureOutgoingConnections, "unprotected environment_web_server field should be writable")
			assert.Equal(t, "http://baseline.example.com", *serverCfg.ServiceSettings.SiteURL)
			assert.Equal(t, "baseline-smtp.example.com", *serverCfg.EmailSettings.SMTPServer)
			assert.Equal(t, "baseline-password", *serverCfg.EmailSettings.SMTPPassword)

			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableInsecureOutgoingConnections = false })
		})
	}

	t.Run("read access is unaffected", func(t *testing.T) {
		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "http://baseline.example.com", *cfg.ServiceSettings.SiteURL)
		assert.Equal(t, "baseline-smtp.example.com", *cfg.EmailSettings.SMTPServer)
		assert.Equal(t, model.FakeSetting, *cfg.EmailSettings.SMTPPassword)
	})
}

// unsetElasticsearchConnectionURLEnvOverride clears the CI-provided Elasticsearch URL override so the test can control that setting.
func unsetElasticsearchConnectionURLEnvOverride(t *testing.T) {
	t.Helper()
	t.Setenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL", "")
	require.NoError(t, os.Unsetenv("MM_ELASTICSEARCHSETTINGS_CONNECTIONURL"))
}

func TestUpdateConfigBackendConnectionSettingsRequireManageSystem(t *testing.T) {
	unsetElasticsearchConnectionURLEnvOverride(t)
	th := Setup(t)
	th.LoginSystemManager(t)

	const (
		baselineMaxFileSize    = int64(50 * 1024 * 1024)
		baselineTimeout        = int64(30000)
		baselinePartSize       = int64(model.FileSettingsDefaultS3UploadPartSizeBytes)
		baselineStorageClass   = model.StorageClassStandard
		baselinePresignExpires = int64(3600)
		baselineMaxIdleConns   = 50
		baselineIgnoredPurge   = ".baseline*"

		changedMaxFileSize    = int64(75 * 1024 * 1024)
		changedTimeout        = int64(45000)
		changedPartSize       = int64(model.FileSettingsDefaultS3UploadPartSizeBytes * 2)
		changedStorageClass   = model.StorageClassStandardIA
		changedPresignExpires = int64(7200)
		changedMaxIdleConns   = 60
		changedIgnoredPurge   = ".changed*"
	)

	origSQLDataSource := *th.App.Config().SqlSettings.DataSource

	resetConfig := func(t *testing.T) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ExperimentalSettings.RestrictSystemAdmin = false

			// FileSettings main store (protected)
			*cfg.FileSettings.DriverName = model.ImageDriverLocal
			*cfg.FileSettings.Directory = "./baseline-data/"
			*cfg.FileSettings.AmazonS3AccessKeyId = "baseline-s3-key"
			*cfg.FileSettings.AmazonS3SecretAccessKey = "baseline-s3-secret"
			*cfg.FileSettings.AmazonS3Bucket = "baseline-s3-bucket"
			*cfg.FileSettings.AmazonS3PathPrefix = "baseline-s3-prefix"
			*cfg.FileSettings.AmazonS3Region = "us-east-1"
			*cfg.FileSettings.AmazonS3Endpoint = "baseline-s3.example.com"
			*cfg.FileSettings.AmazonS3SSL = true
			*cfg.FileSettings.AmazonS3SignV2 = false
			*cfg.FileSettings.AmazonS3SSE = false
			*cfg.FileSettings.AmazonS3Trace = false
			*cfg.FileSettings.AzureStorageAccount = "baselineacct"
			*cfg.FileSettings.AzureAuthMode = model.AzureAuthModeSharedKey
			*cfg.FileSettings.AzureAccessKey = "baseline-azure-key"
			*cfg.FileSettings.AzureContainer = "baseline-container"
			*cfg.FileSettings.AzurePathPrefix = "baseline-azure-prefix"
			*cfg.FileSettings.AzureCloud = model.AzureCloudCommercial
			*cfg.FileSettings.AzureEndpoint = "https://baseline-azure.example.com/"
			*cfg.FileSettings.AzureSSL = true

			// FileSettings export store (protected)
			*cfg.FileSettings.DedicatedExportStore = false
			*cfg.FileSettings.ExportDriverName = model.ImageDriverLocal
			*cfg.FileSettings.ExportDirectory = "./baseline-export/"
			*cfg.FileSettings.ExportAmazonS3AccessKeyId = "baseline-exp-s3-key"
			*cfg.FileSettings.ExportAmazonS3SecretAccessKey = "baseline-exp-s3-secret"
			*cfg.FileSettings.ExportAmazonS3Bucket = "baseline-exp-s3-bucket"
			*cfg.FileSettings.ExportAmazonS3PathPrefix = "baseline-exp-s3-prefix"
			*cfg.FileSettings.ExportAmazonS3Region = "us-east-1"
			*cfg.FileSettings.ExportAmazonS3Endpoint = "baseline-exp-s3.example.com"
			*cfg.FileSettings.ExportAmazonS3SSL = true
			*cfg.FileSettings.ExportAmazonS3SignV2 = false
			*cfg.FileSettings.ExportAmazonS3SSE = false
			*cfg.FileSettings.ExportAmazonS3Trace = false
			*cfg.FileSettings.ExportAzureStorageAccount = "baselineexpacct"
			*cfg.FileSettings.ExportAzureAuthMode = model.AzureAuthModeSharedKey
			*cfg.FileSettings.ExportAzureAccessKey = "baseline-exp-azure-key"
			*cfg.FileSettings.ExportAzureContainer = "baseline-exp-container"
			*cfg.FileSettings.ExportAzurePathPrefix = "baseline-exp-azure-prefix"
			*cfg.FileSettings.ExportAzureCloud = model.AzureCloudCommercial
			*cfg.FileSettings.ExportAzureEndpoint = "https://baseline-exp-azure.example.com/"
			*cfg.FileSettings.ExportAzureSSL = true

			// FileSettings unrestricted
			*cfg.FileSettings.MaxFileSize = baselineMaxFileSize
			*cfg.FileSettings.AmazonS3RequestTimeoutMilliseconds = baselineTimeout
			*cfg.FileSettings.AmazonS3UploadPartSizeBytes = baselinePartSize
			*cfg.FileSettings.AmazonS3StorageClass = baselineStorageClass
			*cfg.FileSettings.AzureRequestTimeoutMilliseconds = baselineTimeout
			*cfg.FileSettings.ExportAmazonS3RequestTimeoutMilliseconds = baselineTimeout
			*cfg.FileSettings.ExportAmazonS3PresignExpiresSeconds = baselinePresignExpires
			*cfg.FileSettings.ExportAmazonS3UploadPartSizeBytes = baselinePartSize
			*cfg.FileSettings.ExportAmazonS3StorageClass = baselineStorageClass
			*cfg.FileSettings.ExportAzureRequestTimeoutMilliseconds = baselineTimeout
			*cfg.FileSettings.ExportAzurePresignExpiresSeconds = baselinePresignExpires

			// SqlSettings (protected + unrestricted)
			*cfg.SqlSettings.DriverName = model.DatabaseDriverPostgres
			*cfg.SqlSettings.DataSource = origSQLDataSource
			cfg.SqlSettings.DataSourceReplicas = []string{"postgres://baseline-replica:5432/mm"}
			cfg.SqlSettings.DataSourceSearchReplicas = []string{"postgres://baseline-search:5432/mm"}
			cfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{{
				DataSource: new("postgres://baseline-lag:5432/mm"),
			}}
			*cfg.SqlSettings.MaxIdleConns = baselineMaxIdleConns

			// ElasticsearchSettings (protected + unrestricted)
			*cfg.ElasticsearchSettings.ConnectionURL = "http://baseline-es.example.com:9200"
			*cfg.ElasticsearchSettings.Backend = model.ElasticsearchSettingsESBackend
			*cfg.ElasticsearchSettings.Username = "baseline-es-user"
			*cfg.ElasticsearchSettings.Password = "baseline-es-pass"
			*cfg.ElasticsearchSettings.Sniff = false
			*cfg.ElasticsearchSettings.SkipTLSVerification = false
			*cfg.ElasticsearchSettings.CA = "/baseline/ca.pem"
			*cfg.ElasticsearchSettings.ClientCert = "/baseline/cert.pem"
			*cfg.ElasticsearchSettings.ClientKey = "/baseline/key.pem"
			*cfg.ElasticsearchSettings.IgnoredPurgeIndexes = baselineIgnoredPurge
		})
	}

	applyChanges := func(cfg *model.Config, changeSQLDriver bool) {
		// FileSettings main store (protected)
		cfg.FileSettings.DriverName = new(model.ImageDriverS3)
		cfg.FileSettings.Directory = new("./changed-data/")
		cfg.FileSettings.AmazonS3AccessKeyId = new("changed-s3-key")
		cfg.FileSettings.AmazonS3SecretAccessKey = new("changed-s3-secret")
		cfg.FileSettings.AmazonS3Bucket = new("changed-s3-bucket")
		cfg.FileSettings.AmazonS3PathPrefix = new("changed-s3-prefix")
		cfg.FileSettings.AmazonS3Region = new("us-west-2")
		cfg.FileSettings.AmazonS3Endpoint = new("changed-s3.example.com")
		cfg.FileSettings.AmazonS3SSL = new(false)
		cfg.FileSettings.AmazonS3SignV2 = new(true)
		cfg.FileSettings.AmazonS3SSE = new(true)
		cfg.FileSettings.AmazonS3Trace = new(true)
		cfg.FileSettings.AzureStorageAccount = new("changedacct")
		cfg.FileSettings.AzureAuthMode = new(model.AzureAuthModeDefaultCredential)
		cfg.FileSettings.AzureAccessKey = new("changed-azure-key")
		cfg.FileSettings.AzureContainer = new("changed-container")
		cfg.FileSettings.AzurePathPrefix = new("changed-azure-prefix")
		cfg.FileSettings.AzureCloud = new(model.AzureCloudGovernment)
		cfg.FileSettings.AzureEndpoint = new("https://changed-azure.example.com/")
		cfg.FileSettings.AzureSSL = new(false)

		// FileSettings export store (protected)
		cfg.FileSettings.DedicatedExportStore = new(true)
		cfg.FileSettings.ExportDriverName = new(model.ImageDriverS3)
		cfg.FileSettings.ExportDirectory = new("./changed-export/")
		cfg.FileSettings.ExportAmazonS3AccessKeyId = new("changed-exp-s3-key")
		cfg.FileSettings.ExportAmazonS3SecretAccessKey = new("changed-exp-s3-secret")
		cfg.FileSettings.ExportAmazonS3Bucket = new("changed-exp-s3-bucket")
		cfg.FileSettings.ExportAmazonS3PathPrefix = new("changed-exp-s3-prefix")
		cfg.FileSettings.ExportAmazonS3Region = new("us-west-2")
		cfg.FileSettings.ExportAmazonS3Endpoint = new("changed-exp-s3.example.com")
		cfg.FileSettings.ExportAmazonS3SSL = new(false)
		cfg.FileSettings.ExportAmazonS3SignV2 = new(true)
		cfg.FileSettings.ExportAmazonS3SSE = new(true)
		cfg.FileSettings.ExportAmazonS3Trace = new(true)
		cfg.FileSettings.ExportAzureStorageAccount = new("changedexpacct")
		cfg.FileSettings.ExportAzureAuthMode = new(model.AzureAuthModeDefaultCredential)
		cfg.FileSettings.ExportAzureAccessKey = new("changed-exp-azure-key")
		cfg.FileSettings.ExportAzureContainer = new("changed-exp-container")
		cfg.FileSettings.ExportAzurePathPrefix = new("changed-exp-azure-prefix")
		cfg.FileSettings.ExportAzureCloud = new(model.AzureCloudGovernment)
		cfg.FileSettings.ExportAzureEndpoint = new("https://changed-exp-azure.example.com/")
		cfg.FileSettings.ExportAzureSSL = new(false)

		// FileSettings unrestricted
		cfg.FileSettings.MaxFileSize = new(changedMaxFileSize)
		cfg.FileSettings.AmazonS3RequestTimeoutMilliseconds = new(changedTimeout)
		cfg.FileSettings.AmazonS3UploadPartSizeBytes = new(changedPartSize)
		cfg.FileSettings.AmazonS3StorageClass = new(changedStorageClass)
		cfg.FileSettings.AzureRequestTimeoutMilliseconds = new(changedTimeout)
		cfg.FileSettings.ExportAmazonS3RequestTimeoutMilliseconds = new(changedTimeout)
		cfg.FileSettings.ExportAmazonS3PresignExpiresSeconds = new(changedPresignExpires)
		cfg.FileSettings.ExportAmazonS3UploadPartSizeBytes = new(changedPartSize)
		cfg.FileSettings.ExportAmazonS3StorageClass = new(changedStorageClass)
		cfg.FileSettings.ExportAzureRequestTimeoutMilliseconds = new(changedTimeout)
		cfg.FileSettings.ExportAzurePresignExpiresSeconds = new(changedPresignExpires)

		// SqlSettings (protected + unrestricted)
		if changeSQLDriver {
			cfg.SqlSettings.DriverName = new("other-driver")
		}
		cfg.SqlSettings.DataSource = new("postgres://attacker:pass@other-host:5432/db?sslmode=disable")
		cfg.SqlSettings.DataSourceReplicas = []string{"postgres://changed-replica:5432/mm"}
		cfg.SqlSettings.DataSourceSearchReplicas = []string{"postgres://changed-search:5432/mm"}
		cfg.SqlSettings.ReplicaLagSettings = []*model.ReplicaLagSettings{{
			DataSource: new("postgres://changed-lag:5432/mm"),
		}}
		cfg.SqlSettings.MaxIdleConns = new(changedMaxIdleConns)

		// ElasticsearchSettings (protected + unrestricted)
		cfg.ElasticsearchSettings.ConnectionURL = new("http://changed-es.example.com:9200")
		cfg.ElasticsearchSettings.Backend = new(model.ElasticsearchSettingsOSBackend)
		cfg.ElasticsearchSettings.Username = new("changed-es-user")
		cfg.ElasticsearchSettings.Password = new("changed-es-pass")
		cfg.ElasticsearchSettings.Sniff = new(true)
		cfg.ElasticsearchSettings.SkipTLSVerification = new(true)
		cfg.ElasticsearchSettings.CA = new("/changed/ca.pem")
		cfg.ElasticsearchSettings.ClientCert = new("/changed/cert.pem")
		cfg.ElasticsearchSettings.ClientKey = new("/changed/key.pem")
		cfg.ElasticsearchSettings.IgnoredPurgeIndexes = new(changedIgnoredPurge)
	}

	assertUnrestrictedChanged := func(t *testing.T, cfg *model.Config) {
		t.Helper()
		assert.Equal(t, changedMaxFileSize, *cfg.FileSettings.MaxFileSize)
		assert.Equal(t, changedTimeout, *cfg.FileSettings.AmazonS3RequestTimeoutMilliseconds)
		assert.Equal(t, changedPartSize, *cfg.FileSettings.AmazonS3UploadPartSizeBytes)
		assert.Equal(t, changedStorageClass, *cfg.FileSettings.AmazonS3StorageClass)
		assert.Equal(t, changedTimeout, *cfg.FileSettings.AzureRequestTimeoutMilliseconds)
		assert.Equal(t, changedTimeout, *cfg.FileSettings.ExportAmazonS3RequestTimeoutMilliseconds)
		assert.Equal(t, changedPresignExpires, *cfg.FileSettings.ExportAmazonS3PresignExpiresSeconds)
		assert.Equal(t, changedPartSize, *cfg.FileSettings.ExportAmazonS3UploadPartSizeBytes)
		assert.Equal(t, changedStorageClass, *cfg.FileSettings.ExportAmazonS3StorageClass)
		assert.Equal(t, changedTimeout, *cfg.FileSettings.ExportAzureRequestTimeoutMilliseconds)
		assert.Equal(t, changedPresignExpires, *cfg.FileSettings.ExportAzurePresignExpiresSeconds)
		assert.Equal(t, changedMaxIdleConns, *cfg.SqlSettings.MaxIdleConns)
		assert.Equal(t, changedIgnoredPurge, *cfg.ElasticsearchSettings.IgnoredPurgeIndexes)
	}

	assertProtectedUnchanged := func(t *testing.T, cfg *model.Config) {
		t.Helper()
		assert.Equal(t, model.ImageDriverLocal, *cfg.FileSettings.DriverName)
		assert.Equal(t, "./baseline-data/", *cfg.FileSettings.Directory)
		assert.Equal(t, "baseline-s3-key", *cfg.FileSettings.AmazonS3AccessKeyId)
		assert.Equal(t, "baseline-s3-secret", *cfg.FileSettings.AmazonS3SecretAccessKey)
		assert.Equal(t, "baseline-s3-bucket", *cfg.FileSettings.AmazonS3Bucket)
		assert.Equal(t, "baseline-s3-prefix", *cfg.FileSettings.AmazonS3PathPrefix)
		assert.Equal(t, "us-east-1", *cfg.FileSettings.AmazonS3Region)
		assert.Equal(t, "baseline-s3.example.com", *cfg.FileSettings.AmazonS3Endpoint)
		assert.True(t, *cfg.FileSettings.AmazonS3SSL)
		assert.False(t, *cfg.FileSettings.AmazonS3SignV2)
		assert.False(t, *cfg.FileSettings.AmazonS3SSE)
		assert.False(t, *cfg.FileSettings.AmazonS3Trace)
		assert.Equal(t, "baselineacct", *cfg.FileSettings.AzureStorageAccount)
		assert.Equal(t, model.AzureAuthModeSharedKey, *cfg.FileSettings.AzureAuthMode)
		assert.Equal(t, "baseline-azure-key", *cfg.FileSettings.AzureAccessKey)
		assert.Equal(t, "baseline-container", *cfg.FileSettings.AzureContainer)
		assert.Equal(t, "baseline-azure-prefix", *cfg.FileSettings.AzurePathPrefix)
		assert.Equal(t, model.AzureCloudCommercial, *cfg.FileSettings.AzureCloud)
		assert.Equal(t, "https://baseline-azure.example.com/", *cfg.FileSettings.AzureEndpoint)
		assert.True(t, *cfg.FileSettings.AzureSSL)

		assert.False(t, *cfg.FileSettings.DedicatedExportStore)
		assert.Equal(t, model.ImageDriverLocal, *cfg.FileSettings.ExportDriverName)
		assert.Equal(t, "./baseline-export/", *cfg.FileSettings.ExportDirectory)
		assert.Equal(t, "baseline-exp-s3-key", *cfg.FileSettings.ExportAmazonS3AccessKeyId)
		assert.Equal(t, "baseline-exp-s3-secret", *cfg.FileSettings.ExportAmazonS3SecretAccessKey)
		assert.Equal(t, "baseline-exp-s3-bucket", *cfg.FileSettings.ExportAmazonS3Bucket)
		assert.Equal(t, "baseline-exp-s3-prefix", *cfg.FileSettings.ExportAmazonS3PathPrefix)
		assert.Equal(t, "us-east-1", *cfg.FileSettings.ExportAmazonS3Region)
		assert.Equal(t, "baseline-exp-s3.example.com", *cfg.FileSettings.ExportAmazonS3Endpoint)
		assert.True(t, *cfg.FileSettings.ExportAmazonS3SSL)
		assert.False(t, *cfg.FileSettings.ExportAmazonS3SignV2)
		assert.False(t, *cfg.FileSettings.ExportAmazonS3SSE)
		assert.False(t, *cfg.FileSettings.ExportAmazonS3Trace)
		assert.Equal(t, "baselineexpacct", *cfg.FileSettings.ExportAzureStorageAccount)
		assert.Equal(t, model.AzureAuthModeSharedKey, *cfg.FileSettings.ExportAzureAuthMode)
		assert.Equal(t, "baseline-exp-azure-key", *cfg.FileSettings.ExportAzureAccessKey)
		assert.Equal(t, "baseline-exp-container", *cfg.FileSettings.ExportAzureContainer)
		assert.Equal(t, "baseline-exp-azure-prefix", *cfg.FileSettings.ExportAzurePathPrefix)
		assert.Equal(t, model.AzureCloudCommercial, *cfg.FileSettings.ExportAzureCloud)
		assert.Equal(t, "https://baseline-exp-azure.example.com/", *cfg.FileSettings.ExportAzureEndpoint)
		assert.True(t, *cfg.FileSettings.ExportAzureSSL)

		assert.Equal(t, model.DatabaseDriverPostgres, *cfg.SqlSettings.DriverName)
		assert.Equal(t, origSQLDataSource, *cfg.SqlSettings.DataSource)
		assert.Equal(t, []string{"postgres://baseline-replica:5432/mm"}, cfg.SqlSettings.DataSourceReplicas)
		assert.Equal(t, []string{"postgres://baseline-search:5432/mm"}, cfg.SqlSettings.DataSourceSearchReplicas)
		require.Len(t, cfg.SqlSettings.ReplicaLagSettings, 1)
		assert.Equal(t, "postgres://baseline-lag:5432/mm", *cfg.SqlSettings.ReplicaLagSettings[0].DataSource)

		assert.Equal(t, "http://baseline-es.example.com:9200", *cfg.ElasticsearchSettings.ConnectionURL)
		assert.Equal(t, model.ElasticsearchSettingsESBackend, *cfg.ElasticsearchSettings.Backend)
		assert.Equal(t, "baseline-es-user", *cfg.ElasticsearchSettings.Username)
		assert.Equal(t, "baseline-es-pass", *cfg.ElasticsearchSettings.Password)
		assert.False(t, *cfg.ElasticsearchSettings.Sniff)
		assert.False(t, *cfg.ElasticsearchSettings.SkipTLSVerification)
		assert.Equal(t, "/baseline/ca.pem", *cfg.ElasticsearchSettings.CA)
		assert.Equal(t, "/baseline/cert.pem", *cfg.ElasticsearchSettings.ClientCert)
		assert.Equal(t, "/baseline/key.pem", *cfg.ElasticsearchSettings.ClientKey)
	}

	assertProtectedChanged := func(t *testing.T, cfg *model.Config) {
		t.Helper()
		assert.Equal(t, model.ImageDriverS3, *cfg.FileSettings.DriverName)
		assert.Equal(t, "./changed-data/", *cfg.FileSettings.Directory)
		assert.Equal(t, "changed-s3-key", *cfg.FileSettings.AmazonS3AccessKeyId)
		assert.Equal(t, "changed-s3-secret", *cfg.FileSettings.AmazonS3SecretAccessKey)
		assert.Equal(t, "changed-s3-bucket", *cfg.FileSettings.AmazonS3Bucket)
		assert.Equal(t, "changed-s3-prefix", *cfg.FileSettings.AmazonS3PathPrefix)
		assert.Equal(t, "us-west-2", *cfg.FileSettings.AmazonS3Region)
		assert.Equal(t, "changed-s3.example.com", *cfg.FileSettings.AmazonS3Endpoint)
		assert.False(t, *cfg.FileSettings.AmazonS3SSL)
		assert.True(t, *cfg.FileSettings.AmazonS3SignV2)
		assert.True(t, *cfg.FileSettings.AmazonS3SSE)
		assert.True(t, *cfg.FileSettings.AmazonS3Trace)
		assert.Equal(t, "changedacct", *cfg.FileSettings.AzureStorageAccount)
		assert.Equal(t, model.AzureAuthModeDefaultCredential, *cfg.FileSettings.AzureAuthMode)
		assert.Equal(t, "changed-azure-key", *cfg.FileSettings.AzureAccessKey)
		assert.Equal(t, "changed-container", *cfg.FileSettings.AzureContainer)
		assert.Equal(t, "changed-azure-prefix", *cfg.FileSettings.AzurePathPrefix)
		assert.Equal(t, model.AzureCloudGovernment, *cfg.FileSettings.AzureCloud)
		assert.Equal(t, "https://changed-azure.example.com/", *cfg.FileSettings.AzureEndpoint)
		assert.False(t, *cfg.FileSettings.AzureSSL)

		assert.True(t, *cfg.FileSettings.DedicatedExportStore)
		assert.Equal(t, model.ImageDriverS3, *cfg.FileSettings.ExportDriverName)
		assert.Equal(t, "./changed-export/", *cfg.FileSettings.ExportDirectory)
		assert.Equal(t, "changed-exp-s3-key", *cfg.FileSettings.ExportAmazonS3AccessKeyId)
		assert.Equal(t, "changed-exp-s3-secret", *cfg.FileSettings.ExportAmazonS3SecretAccessKey)
		assert.Equal(t, "changed-exp-s3-bucket", *cfg.FileSettings.ExportAmazonS3Bucket)
		assert.Equal(t, "changed-exp-s3-prefix", *cfg.FileSettings.ExportAmazonS3PathPrefix)
		assert.Equal(t, "us-west-2", *cfg.FileSettings.ExportAmazonS3Region)
		assert.Equal(t, "changed-exp-s3.example.com", *cfg.FileSettings.ExportAmazonS3Endpoint)
		assert.False(t, *cfg.FileSettings.ExportAmazonS3SSL)
		assert.True(t, *cfg.FileSettings.ExportAmazonS3SignV2)
		assert.True(t, *cfg.FileSettings.ExportAmazonS3SSE)
		assert.True(t, *cfg.FileSettings.ExportAmazonS3Trace)
		assert.Equal(t, "changedexpacct", *cfg.FileSettings.ExportAzureStorageAccount)
		assert.Equal(t, model.AzureAuthModeDefaultCredential, *cfg.FileSettings.ExportAzureAuthMode)
		assert.Equal(t, "changed-exp-azure-key", *cfg.FileSettings.ExportAzureAccessKey)
		assert.Equal(t, "changed-exp-container", *cfg.FileSettings.ExportAzureContainer)
		assert.Equal(t, "changed-exp-azure-prefix", *cfg.FileSettings.ExportAzurePathPrefix)
		assert.Equal(t, model.AzureCloudGovernment, *cfg.FileSettings.ExportAzureCloud)
		assert.Equal(t, "https://changed-exp-azure.example.com/", *cfg.FileSettings.ExportAzureEndpoint)
		assert.False(t, *cfg.FileSettings.ExportAzureSSL)

		assert.Equal(t, "postgres://attacker:pass@other-host:5432/db?sslmode=disable", *cfg.SqlSettings.DataSource)
		assert.Equal(t, []string{"postgres://changed-replica:5432/mm"}, cfg.SqlSettings.DataSourceReplicas)
		assert.Equal(t, []string{"postgres://changed-search:5432/mm"}, cfg.SqlSettings.DataSourceSearchReplicas)
		require.Len(t, cfg.SqlSettings.ReplicaLagSettings, 1)
		assert.Equal(t, "postgres://changed-lag:5432/mm", *cfg.SqlSettings.ReplicaLagSettings[0].DataSource)

		assert.Equal(t, "http://changed-es.example.com:9200", *cfg.ElasticsearchSettings.ConnectionURL)
		assert.Equal(t, model.ElasticsearchSettingsOSBackend, *cfg.ElasticsearchSettings.Backend)
		assert.Equal(t, "changed-es-user", *cfg.ElasticsearchSettings.Username)
		assert.Equal(t, "changed-es-pass", *cfg.ElasticsearchSettings.Password)
		assert.True(t, *cfg.ElasticsearchSettings.Sniff)
		assert.True(t, *cfg.ElasticsearchSettings.SkipTLSVerification)
		assert.Equal(t, "/changed/ca.pem", *cfg.ElasticsearchSettings.CA)
		assert.Equal(t, "/changed/cert.pem", *cfg.ElasticsearchSettings.ClientCert)
		assert.Equal(t, "/changed/key.pem", *cfg.ElasticsearchSettings.ClientKey)
	}

	t.Run("system manager update ignores protected fields and writes unrestricted fields", func(t *testing.T) {
		resetConfig(t)
		t.Cleanup(func() { resetConfig(t) })

		cfg, _, err := th.SystemManagerClient.GetConfig(context.Background())
		require.NoError(t, err)
		applyChanges(cfg, true)

		_, resp, err := th.SystemManagerClient.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		serverCfg := th.App.Config()
		assertUnrestrictedChanged(t, serverCfg)
		assertProtectedUnchanged(t, serverCfg)
	})

	t.Run("system manager patch ignores protected fields and writes unrestricted fields", func(t *testing.T) {
		resetConfig(t)
		t.Cleanup(func() { resetConfig(t) })

		patch := &model.Config{}
		applyChanges(patch, true)

		_, resp, err := th.SystemManagerClient.PatchConfig(context.Background(), patch)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		serverCfg := th.App.Config()
		assertUnrestrictedChanged(t, serverCfg)
		assertProtectedUnchanged(t, serverCfg)
	})

	t.Run("system manager read access is unaffected", func(t *testing.T) {
		resetConfig(t)
		t.Cleanup(func() { resetConfig(t) })

		cfg, _, err := th.SystemManagerClient.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Equal(t, model.ImageDriverLocal, *cfg.FileSettings.DriverName)
		assert.Equal(t, "./baseline-data/", *cfg.FileSettings.Directory)
		assert.Equal(t, model.FakeSetting, *cfg.FileSettings.AmazonS3SecretAccessKey)
		assert.Equal(t, model.DatabaseDriverPostgres, *cfg.SqlSettings.DriverName)
		assert.Equal(t, "http://baseline-es.example.com:9200", *cfg.ElasticsearchSettings.ConnectionURL)
		assert.Equal(t, model.FakeSetting, *cfg.ElasticsearchSettings.Password)
	})

	for name, client := range map[string]*model.Client4{
		"system admin": th.SystemAdminClient,
		"local mode":   th.LocalClient,
	} {
		t.Run(name+" update changes protected fields", func(t *testing.T) {
			resetConfig(t)
			t.Cleanup(func() { resetConfig(t) })

			cfg, _, err := client.GetConfig(context.Background())
			require.NoError(t, err)
			applyChanges(cfg, false)

			_, resp, err := client.UpdateConfig(context.Background(), cfg)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			serverCfg := th.App.Config()
			assertUnrestrictedChanged(t, serverCfg)
			assertProtectedChanged(t, serverCfg)
		})

		t.Run(name+" patch changes protected fields", func(t *testing.T) {
			resetConfig(t)
			t.Cleanup(func() { resetConfig(t) })

			patch := &model.Config{}
			applyChanges(patch, false)

			_, resp, err := client.PatchConfig(context.Background(), patch)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			serverCfg := th.App.Config()
			assertUnrestrictedChanged(t, serverCfg)
			assertProtectedChanged(t, serverCfg)
		})

		t.Run(name+" patch reaches SqlSettings.DriverName validation", func(t *testing.T) {
			resetConfig(t)
			t.Cleanup(func() { resetConfig(t) })

			patch := &model.Config{
				SqlSettings: model.SqlSettings{
					DriverName: new("other-driver"),
				},
			}
			_, resp, err := client.PatchConfig(context.Background(), patch)
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
		})
	}
}

func TestRestoreHistoricalConfigBackendConnectionSettingsRequireManageSystem(t *testing.T) {
	unsetElasticsearchConnectionURLEnvOverride(t)
	th := SetupWithDatabaseConfigStore(t)
	th.LoginSystemManager(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.FileSettings.Directory = "./old-data/"
		*cfg.FileSettings.MaxFileSize = int64(50 * 1024 * 1024)
		cfg.SqlSettings.DataSourceReplicas = []string{"postgres://old-replica:5432/mm"}
		*cfg.SqlSettings.MaxIdleConns = 40
		*cfg.ElasticsearchSettings.ConnectionURL = "http://old-es.example.com:9200"
		*cfg.ElasticsearchSettings.IgnoredPurgeIndexes = ".old*"
	})
	history, err := th.App.GetConfigHistory(0, 1)
	require.NoError(t, err)
	require.Len(t, history, 1)
	oldConfigID := history[0].Id

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.FileSettings.Directory = "./new-data/"
		*cfg.FileSettings.MaxFileSize = int64(80 * 1024 * 1024)
		cfg.SqlSettings.DataSourceReplicas = []string{"postgres://new-replica:5432/mm"}
		*cfg.SqlSettings.MaxIdleConns = 60
		*cfg.ElasticsearchSettings.ConnectionURL = "http://new-es.example.com:9200"
		*cfg.ElasticsearchSettings.IgnoredPurgeIndexes = ".new*"
	})

	_, resp, err := th.SystemManagerClient.RestoreHistoricalConfig(context.Background(), oldConfigID, false)
	require.NoError(t, err)
	CheckOKStatus(t, resp)

	serverCfg := th.App.Config()
	assert.Equal(t, "./new-data/", *serverCfg.FileSettings.Directory)
	assert.Equal(t, int64(50*1024*1024), *serverCfg.FileSettings.MaxFileSize)
	assert.Equal(t, []string{"postgres://new-replica:5432/mm"}, serverCfg.SqlSettings.DataSourceReplicas)
	assert.Equal(t, 40, *serverCfg.SqlSettings.MaxIdleConns)
	assert.Equal(t, "http://new-es.example.com:9200", *serverCfg.ElasticsearchSettings.ConnectionURL)
	assert.Equal(t, ".old*", *serverCfg.ElasticsearchSettings.IgnoredPurgeIndexes)
}

func TestEnableSecurityFixAlertFollowsSiteNoticesPermissions(t *testing.T) {
	th := Setup(t).InitBasic(t)

	grant := func(t *testing.T, permissionIDs ...string) {
		t.Helper()
		for _, permissionID := range permissionIDs {
			th.AddPermissionToRole(t, permissionID, model.SystemUserRoleId)
			t.Cleanup(func() { th.RemovePermissionFromRole(t, permissionID, model.SystemUserRoleId) })
		}
	}

	restoreDefaults := func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableSecurityFixAlert = true
			*cfg.ExperimentalSettings.RestrictSystemAdmin = false
		})
	}

	reset := func(t *testing.T) {
		restoreDefaults()
		t.Cleanup(restoreDefaults)
	}

	disableSecurityFixAlert := func(t *testing.T, client *model.Client4) {
		t.Helper()
		_, resp, err := client.PatchConfig(context.Background(), &model.Config{
			ServiceSettings: model.ServiceSettings{EnableSecurityFixAlert: new(false)},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}

	t.Run("SMTP permissions neither read nor write it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadEnvironmentSMTP.Id, model.PermissionSysconsoleWriteEnvironmentSMTP.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Nil(t, cfg.ServiceSettings.EnableSecurityFixAlert)

		disableSecurityFixAlert(t, th.Client)
		assert.True(t, *th.App.Config().ServiceSettings.EnableSecurityFixAlert)
	})

	t.Run("Notices read permission reads it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadSiteNotices.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.ServiceSettings.EnableSecurityFixAlert)
		assert.True(t, *cfg.ServiceSettings.EnableSecurityFixAlert)

		_, resp, err := th.Client.PatchConfig(context.Background(), &model.Config{
			ServiceSettings: model.ServiceSettings{EnableSecurityFixAlert: new(false)},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		assert.True(t, *th.App.Config().ServiceSettings.EnableSecurityFixAlert)
	})

	t.Run("Notices write permission writes it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadSiteNotices.Id, model.PermissionSysconsoleWriteSiteNotices.Id)

		disableSecurityFixAlert(t, th.Client)
		assert.False(t, *th.App.Config().ServiceSettings.EnableSecurityFixAlert)
	})

	t.Run("RestrictSystemAdmin makes it read-only for delegated and system admins", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadSiteNotices.Id, model.PermissionSysconsoleWriteSiteNotices.Id)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.ServiceSettings.EnableSecurityFixAlert)

		disableSecurityFixAlert(t, th.Client)
		assert.True(t, *th.App.Config().ServiceSettings.EnableSecurityFixAlert)

		disableSecurityFixAlert(t, th.SystemAdminClient)
		assert.True(t, *th.App.Config().ServiceSettings.EnableSecurityFixAlert)
	})
}

func TestPasskeySettingsFollowPasskeysPermissions(t *testing.T) {
	th := Setup(t).InitBasic(t)

	grant := func(t *testing.T, permissionIDs ...string) {
		t.Helper()
		for _, permissionID := range permissionIDs {
			th.AddPermissionToRole(t, permissionID, model.SystemUserRoleId)
			t.Cleanup(func() { th.RemovePermissionFromRole(t, permissionID, model.SystemUserRoleId) })
		}
	}

	reset := func(t *testing.T) {
		restore := func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = false })
		}
		restore()
		t.Cleanup(restore)
	}

	enablePasskeyLogin := func(t *testing.T) {
		t.Helper()
		_, resp, err := th.Client.PatchConfig(context.Background(), &model.Config{
			ServiceSettings: model.ServiceSettings{EnablePasskeyLogin: new(true)},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}

	t.Run("MFA permissions neither read nor write it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadAuthenticationMfa.Id, model.PermissionSysconsoleWriteAuthenticationMfa.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Nil(t, cfg.ServiceSettings.EnablePasskeyLogin)

		enablePasskeyLogin(t)
		assert.False(t, *th.App.Config().ServiceSettings.EnablePasskeyLogin)
	})

	t.Run("Passkeys write permission writes it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadAuthenticationPasskeys.Id, model.PermissionSysconsoleWriteAuthenticationPasskeys.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.ServiceSettings.EnablePasskeyLogin)

		enablePasskeyLogin(t)
		assert.True(t, *th.App.Config().ServiceSettings.EnablePasskeyLogin)
	})
}

func TestSiteHealthAutomaticChecksPermissions(t *testing.T) {
	th := Setup(t).InitBasic(t)

	grant := func(t *testing.T, permissionIDs ...string) {
		t.Helper()
		for _, permissionID := range permissionIDs {
			th.AddPermissionToRole(t, permissionID, model.SystemUserRoleId)
			t.Cleanup(func() { th.RemovePermissionFromRole(t, permissionID, model.SystemUserRoleId) })
		}
	}

	restoreDefaults := func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.SiteHealthSettings.EnableAutomaticChecks = true
			*cfg.ExperimentalSettings.RestrictSystemAdmin = false
		})
	}

	reset := func(t *testing.T) {
		restoreDefaults()
		t.Cleanup(restoreDefaults)
	}

	turnOff := func(t *testing.T, client *model.Client4) {
		t.Helper()
		_, resp, err := client.PatchConfig(context.Background(), &model.Config{
			SiteHealthSettings: model.SiteHealthSettings{EnableAutomaticChecks: new(false)},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}

	t.Run("other System Console permissions neither read nor write it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadEnvironmentSMTP.Id, model.PermissionSysconsoleWriteEnvironmentSMTP.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Nil(t, cfg.SiteHealthSettings.EnableAutomaticChecks)

		turnOff(t, th.Client)
		assert.True(t, *th.App.Config().SiteHealthSettings.EnableAutomaticChecks)
	})

	t.Run("Site Statistics read permission reads it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadReportingSiteStatistics.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.SiteHealthSettings.EnableAutomaticChecks)
		assert.True(t, *cfg.SiteHealthSettings.EnableAutomaticChecks)
	})

	t.Run("Site Statistics write permission doesn't write it without manage_system", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadReportingSiteStatistics.Id, model.PermissionSysconsoleWriteReportingSiteStatistics.Id)

		turnOff(t, th.Client)
		assert.True(t, *th.App.Config().SiteHealthSettings.EnableAutomaticChecks)
	})

	t.Run("system admin writes it", func(t *testing.T) {
		reset(t)

		turnOff(t, th.SystemAdminClient)
		assert.False(t, *th.App.Config().SiteHealthSettings.EnableAutomaticChecks)
	})

	t.Run("RestrictSystemAdmin keeps system admins from writing it, but not local mode", func(t *testing.T) {
		reset(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })

		turnOff(t, th.SystemAdminClient)
		assert.True(t, *th.App.Config().SiteHealthSettings.EnableAutomaticChecks)

		turnOff(t, th.LocalClient)
		assert.False(t, *th.App.Config().SiteHealthSettings.EnableAutomaticChecks)
	})

	t.Run("hidden on Cloud", func(t *testing.T) {
		reset(t)
		th.App.Srv().SetLicense(model.NewTestLicense("cloud"))
		t.Cleanup(func() { require.Nil(t, th.App.Srv().RemoveLicense()) })

		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Nil(t, cfg.SiteHealthSettings.EnableAutomaticChecks)
	})
}

func TestDisableDatabaseSearchFollowsSearchPagePermissions(t *testing.T) {
	th := Setup(t).InitBasic(t)

	grant := func(t *testing.T, permissionIDs ...string) {
		t.Helper()
		for _, permissionID := range permissionIDs {
			th.AddPermissionToRole(t, permissionID, model.SystemUserRoleId)
			t.Cleanup(func() { th.RemovePermissionFromRole(t, permissionID, model.SystemUserRoleId) })
		}
	}

	reset := func(t *testing.T) {
		restoreDefaults := func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.SqlSettings.DisableDatabaseSearch = false })
		}
		restoreDefaults()
		t.Cleanup(restoreDefaults)
	}

	disableDatabaseSearch := func(t *testing.T) {
		t.Helper()
		_, resp, err := th.Client.PatchConfig(context.Background(), &model.Config{
			SqlSettings: model.SqlSettings{DisableDatabaseSearch: new(true)},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}

	t.Run("Database permissions neither read nor write it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadEnvironmentDatabase.Id, model.PermissionSysconsoleWriteEnvironmentDatabase.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Nil(t, cfg.SqlSettings.DisableDatabaseSearch)

		disableDatabaseSearch(t)
		assert.False(t, *th.App.Config().SqlSettings.DisableDatabaseSearch)
	})

	t.Run("Elasticsearch read permission reads it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadEnvironmentElasticsearch.Id)

		cfg, _, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.SqlSettings.DisableDatabaseSearch)
		assert.False(t, *cfg.SqlSettings.DisableDatabaseSearch)
	})

	t.Run("Elasticsearch write permission writes it", func(t *testing.T) {
		reset(t)
		grant(t, model.PermissionSysconsoleReadEnvironmentElasticsearch.Id, model.PermissionSysconsoleWriteEnvironmentElasticsearch.Id)

		disableDatabaseSearch(t)
		assert.True(t, *th.App.Config().SqlSettings.DisableDatabaseSearch)
	})
}

func TestUpdateConfigDiffInAuditRecord(t *testing.T) {
	logFile, err := os.CreateTemp("", "adv.log")
	require.NoError(t, err)
	defer os.Remove(logFile.Name())

	options := []app.Option{app.WithLicense(model.NewTestLicense("advanced_logging"))}
	th := SetupWithServerOptionsAndConfig(t, options, func(cfg *model.Config) {
		cfg.ExperimentalAuditSettings.FileEnabled = new(true)
		cfg.ExperimentalAuditSettings.FileName = new(logFile.Name())
	})

	cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
	require.NoError(t, err)

	timeoutVal := *cfg.ServiceSettings.ReadTimeout
	cfg.ServiceSettings.ReadTimeout = new(timeoutVal + 1)
	cfg, _, err = th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	require.NoError(t, err)
	defer th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.ReadTimeout = new(timeoutVal)
	})
	require.Equal(t, timeoutVal+1, *cfg.ServiceSettings.ReadTimeout)

	// Forcing a flush before attempting to read log's content.
	err = th.Server.Audit.Flush()
	require.NoError(t, err)

	require.NoError(t, logFile.Sync())

	data, err := io.ReadAll(logFile)
	require.NoError(t, err)
	require.NotEmpty(t, data)

	entry := FindAuditEntry(string(data), "updateConfig", "")
	require.NotNil(t, entry, "should find an updateConfig audit entry")
	// Verify config diffs are in the raw entry
	require.Contains(t, fmt.Sprintf("%v", entry.Raw),
		fmt.Sprintf("actual_val:%d", timeoutVal+1))
	require.Contains(t, fmt.Sprintf("%v", entry.Raw),
		fmt.Sprintf("base_val:%d", timeoutVal))
}

func TestGetEnvironmentConfig(t *testing.T) {
	// These MUST be t.Setenv (not UpdateConfig) because GetEnvironmentConfig
	// returns only config values sourced from environment variables.
	// t.Setenv prevents t.Parallel — intentionally serial.
	t.Setenv("MM_SERVICESETTINGS_SITEURL", "http://example.mattermost.com")
	t.Setenv("MM_SERVICESETTINGS_ENABLECUSTOMEMOJI", "true")

	th := Setup(t)

	t.Run("as system admin", func(t *testing.T) {
		SystemAdminClient := th.SystemAdminClient

		envConfig, _, err := SystemAdminClient.GetEnvironmentConfig(context.Background())
		require.NoError(t, err)

		serviceSettings, ok := envConfig["ServiceSettings"]
		require.True(t, ok, "should've returned ServiceSettings")

		serviceSettingsAsMap, ok := serviceSettings.(map[string]any)
		require.True(t, ok, "should've returned ServiceSettings as a map")

		siteURL, ok := serviceSettingsAsMap["SiteURL"]
		require.True(t, ok, "should've returned ServiceSettings.SiteURL")

		siteURLAsBool, ok := siteURL.(bool)
		require.True(t, ok, "should've returned ServiceSettings.SiteURL as a boolean")
		require.True(t, siteURLAsBool, "should've returned ServiceSettings.SiteURL as true")

		enableCustomEmoji, ok := serviceSettingsAsMap["EnableCustomEmoji"]
		require.True(t, ok, "should've returned ServiceSettings.EnableCustomEmoji")

		enableCustomEmojiAsBool, ok := enableCustomEmoji.(bool)
		require.True(t, ok, "should've returned ServiceSettings.EnableCustomEmoji as a boolean")
		require.True(t, enableCustomEmojiAsBool, "should've returned ServiceSettings.EnableCustomEmoji as true")

		_, ok = envConfig["TeamSettings"]
		require.False(t, ok, "should not have returned TeamSettings")
	})

	t.Run("as team admin", func(t *testing.T) {
		TeamAdminClient := th.CreateClient()
		th.LoginTeamAdminWithClient(t, TeamAdminClient)

		envConfig, _, err := TeamAdminClient.GetEnvironmentConfig(context.Background())
		require.NoError(t, err)
		require.Empty(t, envConfig)
	})

	t.Run("as regular user", func(t *testing.T) {
		client := th.Client

		envConfig, _, err := client.GetEnvironmentConfig(context.Background())
		require.NoError(t, err)
		require.Empty(t, envConfig)
	})

	t.Run("as not-regular user", func(t *testing.T) {
		client := th.CreateClient()

		_, resp, err := client.GetEnvironmentConfig(context.Background())
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})
}

func TestGetClientConfig(t *testing.T) {
	th := Setup(t)

	testKey := "supersecretkey"
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.GoogleDeveloperKey = testKey })

	t.Run("with session", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.GoogleDeveloperKey = testKey
		})

		client := th.Client

		config, _, err := client.GetClientConfig(context.Background(), "")
		require.NoError(t, err)

		require.NotEmpty(t, config["Version"], "config not returned correctly")
		require.Equal(t, testKey, config["GoogleDeveloperKey"])
		require.Contains(t, config, "FileLevel")
		require.Contains(t, config, "BuildDate")
	})

	t.Run("without session", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.GoogleDeveloperKey = testKey
		})

		client := th.CreateClient()

		config, _, err := client.GetClientConfig(context.Background(), "")
		require.NoError(t, err)

		require.NotEmpty(t, config["Version"], "config not returned correctly")
		require.Empty(t, config["GoogleDeveloperKey"], "config should be missing developer key")
		require.NotContains(t, config, "FileLevel", "logging settings should not be exposed before login")
		require.NotContains(t, config, "BuildDate", "build details should not be exposed before login")
	})

	t.Run("format=old (backward compatibility)", func(t *testing.T) {
		client := th.Client

		resp, err := client.DoAPIGet(context.Background(), "/config/client?format=old", "")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var config map[string]string
		err = json.NewDecoder(resp.Body).Decode(&config)
		require.NoError(t, err)
		require.NotEmpty(t, config["Version"], "config not returned correctly")
	})

	t.Run("format=junk (ignored)", func(t *testing.T) {
		client := th.Client

		resp, err := client.DoAPIGet(context.Background(), "/config/client?format=junk", "")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var config map[string]string
		err = json.NewDecoder(resp.Body).Decode(&config)
		require.NoError(t, err)
		require.NotEmpty(t, config["Version"], "config not returned correctly")
	})
}

func TestPatchConfig(t *testing.T) {
	th := Setup(t)

	// Ensure ConsoleLevel is set to DEBUG
	config := model.Config{LogSettings: model.LogSettings{
		ConsoleLevel: new("DEBUG"),
	}}
	_, _, err := th.SystemAdminClient.PatchConfig(context.Background(), &config)
	require.NoError(t, err)

	t.Run("config is missing", func(t *testing.T) {
		_, response, err := th.Client.PatchConfig(context.Background(), nil)
		require.Error(t, err)
		CheckBadRequestStatus(t, response)
	})

	t.Run("user is not system admin", func(t *testing.T) {
		_, response, err := th.Client.PatchConfig(context.Background(), &model.Config{})
		require.Error(t, err)
		CheckForbiddenStatus(t, response)
	})

	t.Run("should not update the restricted fields when restrict toggle is on for sysadmin", func(t *testing.T) {
		*th.App.Config().ExperimentalSettings.RestrictSystemAdmin = true

		config := model.Config{LogSettings: model.LogSettings{
			ConsoleLevel: new("INFO"),
		}}

		updatedConfig, _, _ := th.SystemAdminClient.PatchConfig(context.Background(), &config)

		assert.Equal(t, "DEBUG", *updatedConfig.LogSettings.ConsoleLevel)
	})

	t.Run("should not bypass the restrict toggle if local client", func(t *testing.T) {
		*th.App.Config().ExperimentalSettings.RestrictSystemAdmin = true

		config := model.Config{LogSettings: model.LogSettings{
			ConsoleLevel: new("INFO"),
		}}

		oldConfig, _, _ := th.LocalClient.GetConfig(context.Background())
		updatedConfig, _, _ := th.LocalClient.PatchConfig(context.Background(), &config)

		assert.Equal(t, "INFO", *updatedConfig.LogSettings.ConsoleLevel)
		// reset the config
		_, _, err := th.LocalClient.UpdateConfig(context.Background(), oldConfig)
		require.NoError(t, err)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		t.Run("check if config is valid", func(t *testing.T) {
			config := model.Config{PasswordSettings: model.PasswordSettings{
				MinimumLength: new(4),
			}}

			_, response, err := client.PatchConfig(context.Background(), &config)

			assert.Equal(t, http.StatusBadRequest, response.StatusCode)
			assert.Error(t, err)
			CheckErrorID(t, err, "model.config.is_valid.password_length.app_error")
		})

		t.Run("should patch the config", func(t *testing.T) {
			*th.App.Config().ExperimentalSettings.RestrictSystemAdmin = false
			th.App.UpdateConfig(func(cfg *model.Config) { cfg.TeamSettings.ExperimentalDefaultChannels = []string{"some-channel"} })

			oldConfig, _, err := client.GetConfig(context.Background())
			require.NoError(t, err)

			assert.False(t, *oldConfig.PasswordSettings.Lowercase)
			assert.NotEqual(t, 15, *oldConfig.PasswordSettings.MinimumLength)
			assert.Equal(t, "DEBUG", *oldConfig.LogSettings.ConsoleLevel)
			assert.True(t, oldConfig.PluginSettings.PluginStates["com.mattermost.nps"].Enable)

			states := make(map[string]*model.PluginState)
			states["com.mattermost.nps"] = &model.PluginState{Enable: *new(false)}
			config := model.Config{PasswordSettings: model.PasswordSettings{
				Lowercase:     new(true),
				MinimumLength: new(15),
			}, LogSettings: model.LogSettings{
				ConsoleLevel: new("INFO"),
			},
				TeamSettings: model.TeamSettings{
					ExperimentalDefaultChannels: []string{"another-channel"},
				},
				PluginSettings: model.PluginSettings{
					PluginStates: states,
				},
			}

			_, response, err := client.PatchConfig(context.Background(), &config)
			require.NoError(t, err)

			updatedConfig, _, err := client.GetConfig(context.Background())
			require.NoError(t, err)
			assert.True(t, *updatedConfig.PasswordSettings.Lowercase)
			assert.Equal(t, "INFO", *updatedConfig.LogSettings.ConsoleLevel)
			assert.Equal(t, []string{"another-channel"}, updatedConfig.TeamSettings.ExperimentalDefaultChannels)
			assert.False(t, updatedConfig.PluginSettings.PluginStates["com.mattermost.nps"].Enable)
			assert.Equal(t, "no-cache, no-store, must-revalidate", response.Header.Get("Cache-Control"))

			// reset the config
			_, _, err = client.UpdateConfig(context.Background(), oldConfig)
			require.NoError(t, err)
		})

		t.Run("should sanitize config", func(t *testing.T) {
			config := model.Config{PasswordSettings: model.PasswordSettings{
				Symbol: new(true),
			}}

			updatedConfig, _, err := client.PatchConfig(context.Background(), &config)
			require.NoError(t, err)

			assert.Equal(t, model.FakeSetting, *updatedConfig.SqlSettings.DataSource)
		})

		t.Run("not allowing to toggle enable uploads for plugin via api", func(t *testing.T) {
			config := model.Config{PluginSettings: model.PluginSettings{
				EnableUploads: new(true),
			}}

			updatedConfig, resp, err := client.PatchConfig(context.Background(), &config)
			if client == th.LocalClient {
				require.NoError(t, err)
				CheckOKStatus(t, resp)
				assert.Equal(t, true, *updatedConfig.PluginSettings.EnableUploads)
			} else {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
			}
		})

		t.Run("not allowing to change import directory via api, unless local mode", func(t *testing.T) {
			oldDirectory := *th.App.Config().ImportSettings.Directory
			config := model.Config{ImportSettings: model.ImportSettings{
				Directory: new("./new-import-dir"),
			}}

			updatedConfig, resp, err := client.PatchConfig(context.Background(), &config)
			if client == th.LocalClient {
				require.NoError(t, err)
				CheckOKStatus(t, resp)
				assert.Equal(t, "./new-import-dir", *updatedConfig.ImportSettings.Directory)
			} else {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
			}

			// Reset for local mode
			if client == th.LocalClient {
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ImportSettings.Directory = oldDirectory
				})
			}
		})
	})

	t.Run("Should not be able to modify PluginSettings.MarketplaceURL if EnableUploads is disabled", func(t *testing.T) {
		oldURL := "hello.com"
		newURL := "new.com"
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.EnableUploads = false
			*cfg.PluginSettings.MarketplaceURL = oldURL
		})

		cfg := th.App.Config().Clone()
		*cfg.PluginSettings.MarketplaceURL = newURL

		_, _, err := th.SystemAdminClient.PatchConfig(context.Background(), cfg)
		require.Error(t, err)

		// Allowing uploads
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.EnableUploads = true
			*cfg.PluginSettings.MarketplaceURL = oldURL
		})

		cfg = th.App.Config().Clone()
		*cfg.PluginSettings.MarketplaceURL = newURL

		cfg, _, err = th.SystemAdminClient.PatchConfig(context.Background(), cfg)
		require.NoError(t, err)
		assert.Equal(t, newURL, *cfg.PluginSettings.MarketplaceURL)
	})

	t.Run("Should not be able to modify PluginSettings.SignaturePublicKeyFiles", func(t *testing.T) {
		// Mirror the behavior of the full update endpoint (TestUpdateConfig):
		// changes to this field are silently preserved, not rejected.
		oldPublicKeys := th.App.Config().PluginSettings.SignaturePublicKeyFiles

		cfg := th.App.Config().Clone()
		cfg.PluginSettings.SignaturePublicKeyFiles = append(cfg.PluginSettings.SignaturePublicKeyFiles, "new_signature")

		updatedConfig, _, err := th.SystemAdminClient.PatchConfig(context.Background(), cfg)
		require.NoError(t, err)
		assert.Equal(t, oldPublicKeys, updatedConfig.PluginSettings.SignaturePublicKeyFiles)
		assert.Equal(t, oldPublicKeys, th.App.Config().PluginSettings.SignaturePublicKeyFiles)
	})

	t.Run("System Admin should not be able to clear Site URL", func(t *testing.T) {
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		siteURL := cfg.ServiceSettings.SiteURL
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.ServiceSettings.SiteURL = siteURL })

		// Set the SiteURL
		nonEmptyURL := "http://localhost"
		config := model.Config{
			ServiceSettings: model.ServiceSettings{
				SiteURL: new(nonEmptyURL),
			},
		}
		updatedConfig, _, err := th.SystemAdminClient.PatchConfig(context.Background(), &config)
		require.NoError(t, err)
		require.Equal(t, nonEmptyURL, *updatedConfig.ServiceSettings.SiteURL)

		// Check that the Site URL can't be cleared
		config = model.Config{
			ServiceSettings: model.ServiceSettings{
				SiteURL: new(""),
			},
		}
		_, resp, err := th.SystemAdminClient.PatchConfig(context.Background(), &config)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "api.config.update_config.clear_siteurl.app_error")

		// Check that the Site URL wasn't cleared
		cfg, _, err = th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		require.Equal(t, nonEmptyURL, *cfg.ServiceSettings.SiteURL)

		// Check that sending an empty config returns no error.
		_, _, err = th.SystemAdminClient.PatchConfig(context.Background(), &model.Config{})
		require.NoError(t, err)
	})

	t.Run("should preserve plugin configs when toggling plugin enable off then on", func(t *testing.T) {
		// Have some plugin settings setup
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Enable = new(true)
			cfg.PluginSettings.Plugins = map[string]map[string]any{
				"com.example.oauth-plugin": {
					"clientid":     "test-client-id",
					"clientsecret": "test-client-secret",
				},
			}
		})

		// First PATCH: disable the plugin subsystem
		disablePatch := &model.Config{}
		disablePatch.PluginSettings.Enable = new(false)
		disabledResponse, _, err := th.SystemAdminClient.PatchConfig(context.Background(), disablePatch)
		require.NoError(t, err)
		// The sanitized response returns an empty Plugins map when plugins are disabled
		assert.Empty(t, disabledResponse.PluginSettings.Plugins)

		// Second PATCH: re-enable plugins using the response from the first PATCH
		disabledResponse.PluginSettings.Enable = new(true)
		_, _, err = th.SystemAdminClient.PatchConfig(context.Background(), &model.Config{
			PluginSettings: disabledResponse.PluginSettings,
		})
		require.NoError(t, err)

		// Plugin configs must survive the round-trip unchanged
		storedCfg := th.App.Config()
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.oauth-plugin")
		assert.Equal(t, "test-client-id", storedCfg.PluginSettings.Plugins["com.example.oauth-plugin"]["clientid"])
	})

	t.Run("local client should preserve plugin configs when toggling plugin enable off then on", func(t *testing.T) {
		// Have some plugin settings setup
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Enable = new(true)
			cfg.PluginSettings.Plugins = map[string]map[string]any{
				"com.example.oauth-plugin": {
					"clientid":     "test-client-id",
					"clientsecret": "test-client-secret",
				},
			}
		})

		// First PATCH: disable the plugin subsystem
		disablePatch := &model.Config{}
		disablePatch.PluginSettings.Enable = new(false)
		disabledResponse, _, err := th.LocalClient.PatchConfig(context.Background(), disablePatch)
		require.NoError(t, err)
		// The sanitized response returns an empty Plugins map when plugins are disabled
		assert.Empty(t, disabledResponse.PluginSettings.Plugins)

		// Second PATCH: re-enable plugins using the response from the first PATCH
		disabledResponse.PluginSettings.Enable = new(true)
		_, _, err = th.LocalClient.PatchConfig(context.Background(), &model.Config{
			PluginSettings: disabledResponse.PluginSettings,
		})
		require.NoError(t, err)

		// Plugin configs must survive the round-trip unchanged
		storedCfg := th.App.Config()
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.oauth-plugin")
		assert.Equal(t, "test-client-id", storedCfg.PluginSettings.Plugins["com.example.oauth-plugin"]["clientid"])
	})

	t.Run("should preserve plugin configs absent from patch due to partial sync", func(t *testing.T) {
		// Start with multiple plugins configured.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Enable = new(true)
			cfg.PluginSettings.Plugins = map[string]map[string]any{
				"com.example.plugin-a": {"token": "token-a"},
				"com.example.plugin-b": {"token": "token-b"},
			}
		})

		// simulate a client receives a partial sanitized config with only plugin-a, and PATCHes it back. Plugin-b should survive.
		patch := &model.Config{}
		patch.PluginSettings.Enable = new(true)
		patch.PluginSettings.Plugins = map[string]map[string]any{
			"com.example.plugin-a": {"token": "token-a-updated"},
		}
		_, _, err := th.SystemAdminClient.PatchConfig(context.Background(), patch)
		require.NoError(t, err)

		// All plugin configs must survive; only the synced plugin was in the patch.
		storedCfg := th.App.Config()
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.plugin-a")
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.plugin-b")
		assert.Equal(t, "token-a-updated", storedCfg.PluginSettings.Plugins["com.example.plugin-a"]["token"])
		assert.Equal(t, "token-b", storedCfg.PluginSettings.Plugins["com.example.plugin-b"]["token"])
	})

	t.Run("should preserve plugin configs absent from patch due to partial sync while using local client", func(t *testing.T) {
		// Start with multiple plugins configured.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.PluginSettings.Enable = new(true)
			cfg.PluginSettings.Plugins = map[string]map[string]any{
				"com.example.plugin-a": {"token": "token-a"},
				"com.example.plugin-b": {"token": "token-b"},
			}
		})

		// Simulate a client receives a partial sanitized config with only plugin-a, and PATCHes it back. Plugin-b should survive.
		patch := &model.Config{}
		patch.PluginSettings.Enable = new(true)
		patch.PluginSettings.Plugins = map[string]map[string]any{
			"com.example.plugin-a": {"token": "token-a-updated"},
		}
		_, _, err := th.LocalClient.PatchConfig(context.Background(), patch)
		require.NoError(t, err)

		// All plugin configs must survive; only the synced plugin was in the patch.
		storedCfg := th.App.Config()
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.plugin-a")
		require.Contains(t, storedCfg.PluginSettings.Plugins, "com.example.plugin-b")
		assert.Equal(t, "token-a-updated", storedCfg.PluginSettings.Plugins["com.example.plugin-a"]["token"])
		assert.Equal(t, "token-b", storedCfg.PluginSettings.Plugins["com.example.plugin-b"]["token"])
	})
}

func TestConfigNilPluginStateEntry(t *testing.T) {
	const installedPluginID = "testplugin"
	const arbitraryPluginID = "com.example.someplugin"

	patchWithNilState := func(t *testing.T, th *TestHelper, pluginID string) (*model.Config, *model.Response, error) {
		patch := &model.Config{PluginSettings: model.PluginSettings{
			PluginStates: map[string]*model.PluginState{pluginID: nil},
		}}
		return th.SystemAdminClient.PatchConfig(context.Background(), patch)
	}

	updateWithNilState := func(t *testing.T, th *TestHelper, pluginID string) (*model.Config, *model.Response, error) {
		cfg, _, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		cfg.PluginSettings.PluginStates[pluginID] = nil
		return th.SystemAdminClient.UpdateConfig(context.Background(), cfg)
	}

	testCases := []struct {
		name            string
		pluginID        string
		installPlugin   bool
		saveWithNilFunc func(t *testing.T, th *TestHelper, pluginID string) (*model.Config, *model.Response, error)
	}{
		{name: "patch config, arbitrary plugin id", pluginID: arbitraryPluginID, saveWithNilFunc: patchWithNilState},
		{name: "patch config, installed plugin", pluginID: installedPluginID, installPlugin: true, saveWithNilFunc: patchWithNilState},
		{name: "update config, arbitrary plugin id", pluginID: arbitraryPluginID, saveWithNilFunc: updateWithNilState},
		{name: "update config, installed plugin", pluginID: installedPluginID, installPlugin: true, saveWithNilFunc: updateWithNilState},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			th := Setup(t)

			if tc.installPlugin {
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.PluginSettings.Enable = true
					*cfg.PluginSettings.EnableUploads = true
					*cfg.PluginSettings.RequirePluginSignature = false
				})

				path, _ := fileutils.FindDir("tests")
				tarData, err := os.ReadFile(filepath.Join(path, "testplugin.tar.gz"))
				require.NoError(t, err)

				manifest, _, err := th.SystemAdminClient.UploadPlugin(context.Background(), bytes.NewReader(tarData))
				require.NoError(t, err)
				t.Cleanup(func() { os.RemoveAll("plugins/" + installedPluginID) })
				require.Equal(t, installedPluginID, manifest.Id)

				_, err = th.SystemAdminClient.EnablePlugin(context.Background(), installedPluginID)
				require.NoError(t, err)
			}

			returnedCfg, resp, err := tc.saveWithNilFunc(t, th, tc.pluginID)
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			_, present := returnedCfg.PluginSettings.PluginStates[tc.pluginID]
			assert.False(t, present, "returned config should not contain a nil plugin state entry")

			_, _, err = th.SystemAdminClient.GetConfig(context.Background())
			require.NoError(t, err, "server should remain available after saving the config")

			storedStates := th.App.Config().PluginSettings.PluginStates
			_, present = storedStates[tc.pluginID]
			assert.False(t, present, "stored config should not contain a nil plugin state entry")
			for id, state := range storedStates {
				assert.NotNilf(t, state, "stored PluginStates[%q] must not be nil", id)
			}

			if tc.installPlugin {
				statuses, _, err := th.SystemAdminClient.GetPluginStatuses(context.Background())
				require.NoError(t, err)
				var found bool
				for _, status := range statuses {
					if status.PluginId == installedPluginID {
						found = true
						assert.Equal(t, model.PluginStateNotRunning, status.State)
					}
				}
				assert.True(t, found, "installed plugin should still be reported")
			}
		})
	}
}

func TestMigrateConfig(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("LocalClient", func(t *testing.T) {
		cfg := &model.Config{}
		cfg.SetDefaults()

		file, err := json.MarshalIndent(cfg, "", "  ")
		require.NoError(t, err)

		err = os.WriteFile("from.json", file, 0644)
		require.NoError(t, err)

		defer os.Remove("from.json")

		f, err := config.NewStoreFromDSN("from.json", false, nil, false)
		require.NoError(t, err)
		defer func() {
			err = f.RemoveFile("from.json")
			require.NoError(t, err)
		}()

		_, err = config.NewStoreFromDSN("to.json", false, nil, true)
		require.NoError(t, err)
		defer func() {
			err = f.RemoveFile("to.json")
			require.NoError(t, err)
		}()

		_, err = th.LocalClient.MigrateConfig(context.Background(), "from.json", "to.json")
		require.NoError(t, err)
	})
}

// setupConfigHistory saves two configurations that change a plain setting, a sensitive
// setting, a setting basic users can be allowed to read, and a cloud restricted setting.
func setupConfigHistory(t *testing.T) *TestHelper {
	th := SetupWithDatabaseConfigStore(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.TeamSettings.SiteName = "Old Site"
		*cfg.EmailSettings.SMTPPassword = "old-password"
		cfg.RateLimitSettings.VaryByHeader = "X-Old"
		*cfg.ServiceSettings.TLSStrictTransport = false
	})
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.TeamSettings.SiteName = "New Site"
		*cfg.EmailSettings.SMTPPassword = "new-password"
		cfg.RateLimitSettings.VaryByHeader = "X-New"
		*cfg.ServiceSettings.TLSStrictTransport = true
	})

	return th
}

func findConfigChange(changes []*model.ConfigChange, path string) *model.ConfigChange {
	for _, change := range changes {
		if change.Path == path {
			return change
		}
	}
	return nil
}

func TestGetConfigHistory(t *testing.T) {
	th := setupConfigHistory(t)

	t.Run("requires a system console read permission", func(t *testing.T) {
		_, resp, err := th.Client.GetConfigHistory(context.Background(), 0, 2)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		entries, _, err := client.GetConfigHistory(context.Background(), 0, 2)
		require.NoError(t, err)
		require.Len(t, entries, 2)
		assert.True(t, entries[0].Active)
		assert.False(t, entries[1].Active)

		siteName := findConfigChange(entries[0].Changes, "TeamSettings.SiteName")
		require.NotNil(t, siteName)
		assert.Equal(t, "Old Site", siteName.OldValue)
		assert.Equal(t, "New Site", siteName.NewValue)

		smtpPassword := findConfigChange(entries[0].Changes, "EmailSettings.SMTPPassword")
		require.NotNil(t, smtpPassword, "a changed sensitive setting should be listed")
		assert.Equal(t, model.FakeSetting, smtpPassword.OldValue)
		assert.Equal(t, model.FakeSetting, smtpPassword.NewValue)
	}, "lists the changes with sensitive values masked")

	t.Run("pages through the history", func(t *testing.T) {
		entries, _, err := th.SystemAdminClient.GetConfigHistory(context.Background(), 0, 2)
		require.NoError(t, err)
		require.Len(t, entries, 2)

		page, _, err := th.SystemAdminClient.GetConfigHistory(context.Background(), 1, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, entries[1], page[0], "the oldest entry on a page should still list its changes")
	})

	t.Run("lists a configuration that can't be loaded", func(t *testing.T) {
		entries, _, err := th.SystemAdminClient.GetConfigHistory(context.Background(), 0, 2)
		require.NoError(t, err)
		require.Len(t, entries, 2)

		// Saved between the two newest configurations.
		id := model.NewId()
		db := th.Server.Store().GetInternalMasterDB()
		_, err = db.Exec("INSERT INTO Configurations (Id, Value, CreateAt) VALUES ($1, $2, $3)", id, `{"ServiceSettings": {"SiteURL": 5}}`, entries[1].CreateAt+1)
		require.NoError(t, err)
		defer func() {
			_, deleteErr := db.Exec("DELETE FROM Configurations WHERE Id = $1", id)
			require.NoError(t, deleteErr)
		}()

		page, _, err := th.SystemAdminClient.GetConfigHistory(context.Background(), 0, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, entries[0].Id, page[0].Id)
		assert.Nil(t, page[0].Changes, "the changes from a configuration that can't be loaded aren't known")

		page, _, err = th.SystemAdminClient.GetConfigHistory(context.Background(), 1, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, id, page[0].Id)
		assert.True(t, page[0].Unreadable)
		assert.Nil(t, page[0].Changes)

		page, _, err = th.SystemAdminClient.GetConfigHistory(context.Background(), 2, 1)
		require.NoError(t, err)
		require.Len(t, page, 1)
		assert.Equal(t, entries[1], page[0])

		_, resp, err := th.SystemAdminClient.GetHistoricalConfig(context.Background(), id)
		require.Error(t, err)
		CheckInternalErrorStatus(t, resp)
	})

	t.Run("lists only the settings the user may read", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)

		entries, _, err := th.Client.GetConfigHistory(context.Background(), 0, 1)
		require.NoError(t, err)
		require.Len(t, entries, 1)

		varyByHeader := findConfigChange(entries[0].Changes, "RateLimitSettings.VaryByHeader")
		require.NotNil(t, varyByHeader)
		assert.Equal(t, "X-Old", varyByHeader.OldValue)
		assert.Equal(t, "X-New", varyByHeader.NewValue)
		assert.Nil(t, findConfigChange(entries[0].Changes, "TeamSettings.SiteName"))
	})

	t.Run("hides cloud restricted settings in cloud", func(t *testing.T) {
		entries, _, err := th.SystemAdminClient.GetConfigHistory(context.Background(), 0, 1)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.NotNil(t, findConfigChange(entries[0].Changes, "ServiceSettings.TLSStrictTransport"))

		th.App.Srv().SetLicense(model.NewTestLicense("cloud"))
		defer func() {
			appErr := th.App.Srv().RemoveLicense()
			require.Nil(t, appErr)
		}()

		entries, _, err = th.SystemAdminClient.GetConfigHistory(context.Background(), 0, 1)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Nil(t, findConfigChange(entries[0].Changes, "ServiceSettings.TLSStrictTransport"))
		assert.NotNil(t, findConfigChange(entries[0].Changes, "TeamSettings.SiteName"))
	})
}

func TestSupportPacketConfigHistory(t *testing.T) {
	th := setupConfigHistory(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.SqlSettings.DataSourceSearchReplicas = []string{"postgres://replica-user:replica-password@search-replica:5432/mattermost?sslmode=disable"}
	})

	noCPUProfile := time.Duration(0)
	generate := func(t *testing.T) model.SupportPacketConfigHistory {
		t.Helper()
		for _, file := range th.App.GenerateSupportPacket(th.Context, &model.SupportPacketOptions{CPUProfileDuration: &noCPUProfile}) {
			if file.Filename == model.SupportPacketConfigHistoryFileName {
				var history model.SupportPacketConfigHistory
				require.NoError(t, json.Unmarshal(file.Body, &history))
				return history
			}
		}
		require.FailNow(t, "the Support Packet has no "+model.SupportPacketConfigHistoryFileName)
		return nil
	}

	t.Run("lists the changes sanitized as sanitized_config.json is", func(t *testing.T) {
		latest, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, latest, 1)

		history := generate(t)
		require.GreaterOrEqual(t, len(history), 2)
		assert.Equal(t, latest[0].Id, history[0].Id)
		assert.True(t, history[0].Active)
		for _, entry := range history {
			savedAt, parseErr := timeutils.ParseFormatedMillis(entry.SavedAt)
			require.NoError(t, parseErr)
			assert.Equal(t, entry.CreateAt, savedAt)
		}

		replicas := findConfigChange(history[0].Changes, "SqlSettings.DataSourceSearchReplicas")
		require.NotNil(t, replicas)
		newReplicas, ok := replicas.NewValue.([]any)
		require.True(t, ok, "unexpected value %#v", replicas.NewValue)
		require.Len(t, newReplicas, 1)
		assert.Contains(t, newReplicas[0], "search-replica:5432", "the host should stay visible, as in sanitized_config.json")
		assert.NotContains(t, newReplicas[0], "replica-password")

		siteName := findConfigChange(history[1].Changes, "TeamSettings.SiteName")
		require.NotNil(t, siteName)
		assert.Equal(t, "Old Site", siteName.OldValue)
		assert.Equal(t, "New Site", siteName.NewValue)

		smtpPassword := findConfigChange(history[1].Changes, "EmailSettings.SMTPPassword")
		require.NotNil(t, smtpPassword, "a changed sensitive setting should be listed")
		assert.Equal(t, model.FakeSetting, smtpPassword.OldValue)
		assert.Equal(t, model.FakeSetting, smtpPassword.NewValue)
	})

	t.Run("lists only the ten latest configurations", func(t *testing.T) {
		for i := range 11 {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.TeamSettings.SiteName = fmt.Sprintf("Site %d", i)
			})
		}

		history := generate(t)
		require.Len(t, history, 10)
		siteName := findConfigChange(history[9].Changes, "TeamSettings.SiteName")
		require.NotNil(t, siteName, "the oldest configuration listed should still list its changes")
		assert.Equal(t, "Site 0", siteName.OldValue)
		assert.Equal(t, "Site 1", siteName.NewValue)
	})

	t.Run("lists only the configurations saved in the last 14 days", func(t *testing.T) {
		entries, err := th.App.GetConfigHistory(0, 100)
		require.NoError(t, err)
		require.Greater(t, len(entries), 3)

		db := th.Server.Store().GetInternalMasterDB()
		age := func(t *testing.T, entries []*config.HistoryEntry, by time.Duration) {
			t.Helper()
			for _, entry := range entries {
				_, err := db.Exec("UPDATE Configurations SET CreateAt = CreateAt - $1 WHERE Id = $2", by.Milliseconds(), entry.Id)
				require.NoError(t, err)
			}
		}
		fifteenDays := 15 * 24 * time.Hour

		age(t, entries[2:], fifteenDays)
		defer age(t, entries[2:], -fifteenDays)

		history := generate(t)
		require.Len(t, history, 2)
		assert.Equal(t, entries[0].Id, history[0].Id)
		assert.Equal(t, entries[1].Id, history[1].Id)
		siteName := findConfigChange(history[1].Changes, "TeamSettings.SiteName")
		require.NotNil(t, siteName, "the oldest configuration listed should still list its changes")
		assert.Equal(t, "Site 8", siteName.OldValue)
		assert.Equal(t, "Site 9", siteName.NewValue)

		age(t, entries[:2], fifteenDays)
		defer age(t, entries[:2], -fifteenDays)

		history = generate(t)
		assert.NotNil(t, history, "the file should be included when nothing was saved recently")
		assert.Empty(t, history)
	})
}

func TestSupportPacketConfigHistoryNotSupported(t *testing.T) {
	th := Setup(t)

	noCPUProfile := time.Duration(0)
	var filenames []string
	for _, file := range th.App.GenerateSupportPacket(th.Context, &model.SupportPacketOptions{CPUProfileDuration: &noCPUProfile}) {
		filenames = append(filenames, file.Filename)
		if file.Filename == model.SupportPacketErrorFile {
			assert.NotContains(t, string(file.Body), "configuration history", "a configuration store without history should not add a warning")
		}
	}
	assert.Contains(t, filenames, model.SupportPacketJobsFileName, "the rest of the packet should still be generated")
	assert.NotContains(t, filenames, model.SupportPacketConfigHistoryFileName, "a configuration store without history should have no "+model.SupportPacketConfigHistoryFileName)
}

func TestGetHistoricalConfig(t *testing.T) {
	th := setupConfigHistory(t)

	history, err := th.App.GetConfigHistory(0, 2)
	require.NoError(t, err)
	require.Len(t, history, 2)
	oldConfigID := history[1].Id

	t.Run("requires a system console read permission", func(t *testing.T) {
		_, resp, err := th.Client.GetHistoricalConfig(context.Background(), oldConfigID)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("sanitizes the configuration for a system admin", func(t *testing.T) {
		cfg, _, err := th.SystemAdminClient.GetHistoricalConfig(context.Background(), oldConfigID)
		require.NoError(t, err)
		assert.Equal(t, "Old Site", *cfg.TeamSettings.SiteName)
		assert.Equal(t, model.FakeSetting, *cfg.EmailSettings.SMTPPassword)
		assert.Equal(t, model.FakeSetting, *cfg.SqlSettings.DataSource)
	})

	t.Run("returns the configuration unsanitized in local mode", func(t *testing.T) {
		cfg, _, err := th.LocalClient.GetHistoricalConfig(context.Background(), oldConfigID)
		require.NoError(t, err)
		assert.Equal(t, "Old Site", *cfg.TeamSettings.SiteName)
		assert.Equal(t, "old-password", *cfg.EmailSettings.SMTPPassword)
	})

	t.Run("returns only the settings the user may read", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)

		cfg, _, err := th.Client.GetHistoricalConfig(context.Background(), oldConfigID)
		require.NoError(t, err)
		assert.Equal(t, "X-Old", cfg.RateLimitSettings.VaryByHeader)
		assert.Nil(t, cfg.TeamSettings.SiteName)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.GetHistoricalConfig(context.Background(), model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
		CheckErrorID(t, err, "app.config.history.not_found.app_error")

		_, resp, err = client.GetHistoricalConfig(context.Background(), "notanid")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	}, "unknown or invalid id")
}

func TestRestoreHistoricalConfig(t *testing.T) {
	th := setupConfigHistory(t)

	history, err := th.App.GetConfigHistory(0, 2)
	require.NoError(t, err)
	require.Len(t, history, 2)
	oldConfigID := history[1].Id

	saveNewConfig := func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.SiteName = "New Site"
			*cfg.EmailSettings.SMTPPassword = "new-password"
			cfg.RateLimitSettings.VaryByHeader = "X-New"
			*cfg.ServiceSettings.TLSStrictTransport = true
		})
	}

	t.Run("requires a system console write permission", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)

		_, resp, err := th.Client.RestoreHistoricalConfig(context.Background(), oldConfigID, false)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		assert.Equal(t, "X-New", th.App.Config().RateLimitSettings.VaryByHeader)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		saveNewConfig()

		changes, _, err := client.RestoreHistoricalConfig(context.Background(), oldConfigID, false)
		require.NoError(t, err)
		assert.Equal(t, "Old Site", *th.App.Config().TeamSettings.SiteName)
		assert.Equal(t, "old-password", *th.App.Config().EmailSettings.SMTPPassword)

		siteName := findConfigChange(changes, "TeamSettings.SiteName")
		require.NotNil(t, siteName)
		assert.Equal(t, "New Site", siteName.OldValue)
		assert.Equal(t, "Old Site", siteName.NewValue)
		smtpPassword := findConfigChange(changes, "EmailSettings.SMTPPassword")
		require.NotNil(t, smtpPassword, "a changed sensitive setting should be listed")
		assert.Equal(t, model.FakeSetting, smtpPassword.OldValue)
		assert.Equal(t, model.FakeSetting, smtpPassword.NewValue)

		latest, _, err := client.GetConfigHistory(context.Background(), 0, 1)
		require.NoError(t, err)
		require.Len(t, latest, 1)
		assert.Equal(t, changes, latest[0].Changes, "the changes should be those the history lists for the restore")

		changes, _, err = client.RestoreHistoricalConfig(context.Background(), oldConfigID, false)
		require.NoError(t, err)
		assert.NotNil(t, changes)
		assert.Empty(t, changes)
	}, "restores the saved configuration, including sensitive values")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		saveNewConfig()
		latest, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, latest, 1)

		changes, _, err := client.RestoreHistoricalConfig(context.Background(), oldConfigID, true)
		require.NoError(t, err)
		assert.NotNil(t, findConfigChange(changes, "TeamSettings.SiteName"))
		assert.NotNil(t, findConfigChange(changes, "EmailSettings.SMTPPassword"))
		assert.Equal(t, "New Site", *th.App.Config().TeamSettings.SiteName)
		assert.Equal(t, "new-password", *th.App.Config().EmailSettings.SMTPPassword)

		dryRunLatest, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, dryRunLatest, 1)
		assert.Equal(t, latest[0].Id, dryRunLatest[0].Id, "a dry run should save nothing")
	}, "lists the changes without saving them in a dry run")

	t.Run("invalid historical theme list is rejected by both dry run and restore", func(t *testing.T) {
		previous := th.App.Config().ThemeSettings.AllowedThemes
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.ThemeSettings.AllowedThemes = previous })
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.ThemeSettings.AllowedThemes = []string{"old-theme"} })
		legacy, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, legacy, 1)
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.ThemeSettings.AllowedThemes = []string{"denim"} })

		th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
			for _, dryRun := range []bool{true, false} {
				_, resp, err := client.RestoreHistoricalConfig(t.Context(), legacy[0].Id, dryRun)
				require.Error(t, err)
				CheckBadRequestStatus(t, resp)
				CheckErrorID(t, err, "app.save_config.allowed_themes.app_error")
				require.Equal(t, []string{"denim"}, th.App.Config().ThemeSettings.AllowedThemes)
			}
		})
	})

	t.Run("rejects an invalid or empty dry_run value", func(t *testing.T) {
		saveNewConfig()

		for _, query := range []string{"dry_run=ture", "dry_run=", "dry_run"} {
			resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/config/history/"+oldConfigID+"/restore?"+query, "")
			require.Error(t, err, query)
			CheckBadRequestStatus(t, model.BuildResponse(resp))
			assert.Equal(t, "New Site", *th.App.Config().TeamSettings.SiteName, query)
		}
	})

	t.Run("restores only the settings the user may change", func(t *testing.T) {
		saveNewConfig()
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteEnvironmentRateLimiting.Id, model.SystemUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteEnvironmentRateLimiting.Id, model.SystemUserRoleId)

		changes, _, err := th.Client.RestoreHistoricalConfig(context.Background(), oldConfigID, false)
		require.NoError(t, err)
		assert.Equal(t, "X-Old", th.App.Config().RateLimitSettings.VaryByHeader)
		assert.Equal(t, "New Site", *th.App.Config().TeamSettings.SiteName)
		assert.Equal(t, "new-password", *th.App.Config().EmailSettings.SMTPPassword)
		assert.Equal(t, []*model.ConfigChange{{Path: "RateLimitSettings.VaryByHeader", OldValue: "X-New", NewValue: "X-Old"}}, changes)
	})

	t.Run("keeps the settings that can't be changed through the API, except in local mode", func(t *testing.T) {
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ImportSettings.Directory = model.ImportSettingsDefaultDirectory })
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ImportSettings.Directory = "./old-import" })
		latest, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, latest, 1)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ImportSettings.Directory = "./new-import" })

		_, _, err = th.SystemAdminClient.RestoreHistoricalConfig(context.Background(), latest[0].Id, false)
		require.NoError(t, err)
		assert.Equal(t, "./new-import", *th.App.Config().ImportSettings.Directory)

		_, _, err = th.LocalClient.RestoreHistoricalConfig(context.Background(), latest[0].Id, false)
		require.NoError(t, err)
		assert.Equal(t, "./old-import", *th.App.Config().ImportSettings.Directory)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.RestoreHistoricalConfig(context.Background(), model.NewId(), false)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
		CheckErrorID(t, err, "app.config.history.not_found.app_error")

		_, resp, err = client.RestoreHistoricalConfig(context.Background(), "notanid", false)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	}, "unknown or invalid id")
}

func TestPluginDirectoriesCannotBeChangedThroughAPI(t *testing.T) {
	th := SetupWithDatabaseConfigStore(t)
	ctx := t.Context()

	originalDirectory := *th.App.Config().PluginSettings.Directory
	originalClientDirectory := *th.App.Config().PluginSettings.ClientDirectory
	resetDirectories := func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Directory = originalDirectory
			*cfg.PluginSettings.ClientDirectory = originalClientDirectory
		})
	}
	t.Cleanup(resetDirectories)

	th.LoginBasic(t)
	for _, permission := range []string{model.PermissionSysconsoleReadPlugins.Id, model.PermissionSysconsoleWritePlugins.Id} {
		th.AddPermissionToRole(t, permission, model.SystemUserRoleId)
		t.Cleanup(func() { th.RemovePermissionFromRole(t, permission, model.SystemUserRoleId) })
	}

	fields := []struct {
		name  string
		field func(cfg *model.Config) **string
	}{
		{"Directory", func(cfg *model.Config) **string { return &cfg.PluginSettings.Directory }},
		{"ClientDirectory", func(cfg *model.Config) **string { return &cfg.PluginSettings.ClientDirectory }},
	}
	clients := []struct {
		name   string
		client *model.Client4
	}{
		{"system admin", th.SystemAdminClient},
		{"user with plugin settings write permission", th.Client},
	}

	t.Run("update keeps the stored value", func(t *testing.T) {
		for _, f := range fields {
			for _, c := range clients {
				t.Run(f.name+"/"+c.name, func(t *testing.T) {
					defer resetDirectories()
					original := **f.field(th.App.Config())

					cfg, _, err := c.client.GetConfig(ctx)
					require.NoError(t, err)
					*f.field(cfg) = new(t.TempDir())

					updated, _, err := c.client.UpdateConfig(ctx, cfg)
					require.NoError(t, err)
					assert.Equal(t, original, **f.field(th.App.Config()))
					require.NotNil(t, *f.field(updated))
					assert.Equal(t, original, **f.field(updated))
				})
			}
		}
	})

	t.Run("patch rejects a different value", func(t *testing.T) {
		for _, f := range fields {
			for _, c := range clients {
				t.Run(f.name+"/"+c.name, func(t *testing.T) {
					defer resetDirectories()
					original := **f.field(th.App.Config())

					patch := &model.Config{}
					*f.field(patch) = new(t.TempDir())
					_, resp, err := c.client.PatchConfig(ctx, patch)
					require.Error(t, err)
					CheckForbiddenStatus(t, resp)
					CheckErrorID(t, err, "api.config.update_config.not_allowed_security.app_error")
					assert.Equal(t, original, **f.field(th.App.Config()))
				})
			}
		}
	})

	t.Run("patch accepts the current value", func(t *testing.T) {
		for _, f := range fields {
			for _, c := range clients {
				t.Run(f.name+"/"+c.name, func(t *testing.T) {
					original := **f.field(th.App.Config())

					patch := &model.Config{}
					*f.field(patch) = new(original)
					_, resp, err := c.client.PatchConfig(ctx, patch)
					require.NoError(t, err)
					CheckOKStatus(t, resp)
					assert.Equal(t, original, **f.field(th.App.Config()))
				})
			}
		}
	})

	t.Run("local mode can change them", func(t *testing.T) {
		for _, f := range fields {
			t.Run(f.name+"/update", func(t *testing.T) {
				defer resetDirectories()
				newDirectory := t.TempDir()

				cfg, _, err := th.LocalClient.GetConfig(ctx)
				require.NoError(t, err)
				*f.field(cfg) = new(newDirectory)

				_, _, err = th.LocalClient.UpdateConfig(ctx, cfg)
				require.NoError(t, err)
				assert.Equal(t, newDirectory, **f.field(th.App.Config()))
			})

			t.Run(f.name+"/patch", func(t *testing.T) {
				defer resetDirectories()
				newDirectory := t.TempDir()

				patch := &model.Config{}
				*f.field(patch) = new(newDirectory)
				_, _, err := th.LocalClient.PatchConfig(ctx, patch)
				require.NoError(t, err)
				assert.Equal(t, newDirectory, **f.field(th.App.Config()))
			})
		}
	})

	t.Run("restore keeps the current values, except in local mode", func(t *testing.T) {
		defer resetDirectories()
		oldDirectory, oldClientDirectory := t.TempDir(), t.TempDir()
		newDirectory, newClientDirectory := t.TempDir(), t.TempDir()

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Directory = oldDirectory
			*cfg.PluginSettings.ClientDirectory = oldClientDirectory
		})
		saved, err := th.App.GetConfigHistory(0, 1)
		require.NoError(t, err)
		require.Len(t, saved, 1)
		setNewDirectories := func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.PluginSettings.Directory = newDirectory
				*cfg.PluginSettings.ClientDirectory = newClientDirectory
			})
		}

		for _, c := range clients {
			t.Run(c.name, func(t *testing.T) {
				setNewDirectories()

				_, _, err := c.client.RestoreHistoricalConfig(ctx, saved[0].Id, false)
				require.NoError(t, err)
				assert.Equal(t, newDirectory, *th.App.Config().PluginSettings.Directory)
				assert.Equal(t, newClientDirectory, *th.App.Config().PluginSettings.ClientDirectory)
			})
		}

		t.Run("local mode", func(t *testing.T) {
			setNewDirectories()

			_, _, err := th.LocalClient.RestoreHistoricalConfig(ctx, saved[0].Id, false)
			require.NoError(t, err)
			assert.Equal(t, oldDirectory, *th.App.Config().PluginSettings.Directory)
			assert.Equal(t, oldClientDirectory, *th.App.Config().PluginSettings.ClientDirectory)
		})
	})
}

func TestConfigHistoryNotSupported(t *testing.T) {
	th := Setup(t)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.GetConfigHistory(context.Background(), 0, 10)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "app.config.history.not_supported.app_error")

		_, resp, err = client.GetHistoricalConfig(context.Background(), model.NewId())
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "app.config.history.not_supported.app_error")

		_, resp, err = client.RestoreHistoricalConfig(context.Background(), model.NewId(), false)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "app.config.history.not_supported.app_error")
	}, "memory store")
}

func TestConfigDelegatedAccessEvaluation(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
	th.LoginBasic(t)

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

	originalActions := model.AccessControlActions
	t.Cleanup(func() { model.AccessControlActions = originalActions })

	originalACS := th.App.Srv().Channels().AccessControl
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = originalACS })

	initialHeader := "X-Initial-" + model.NewId()
	initialSupportEmail := model.NewId() + "@mattermost.com"
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.RateLimitSettings.VaryByHeader = initialHeader
		cfg.SupportSettings.SupportEmail = &initialSupportEmail
	})

	t.Run("delegated read allows reading only governed section and denies patch without write", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS

		model.AccessControlActions = []model.ActionEntry{
			{
				Name:         "read_rate_limiting",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionSysconsoleReadEnvironmentRateLimiting.Id},
			},
		}

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "read_rate_limiting" && req.Subject.ID == th.BasicUser.Id
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		cfg, resp, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, initialHeader, cfg.RateLimitSettings.VaryByHeader)
		require.Nil(t, cfg.SupportSettings.SupportEmail)

		patchedHeader := "X-Denied-" + model.NewId()
		_, resp, err = th.Client.PatchConfig(context.Background(), &model.Config{
			RateLimitSettings: model.RateLimitSettings{VaryByHeader: patchedHeader},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("delegated write allows patching only governed section while restricting denied system admin", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS

		model.AccessControlActions = []model.ActionEntry{
			{
				Name:         "manage_rate_limiting",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions: []string{
					model.PermissionSysconsoleReadEnvironmentRateLimiting.Id,
					model.PermissionSysconsoleWriteEnvironmentRateLimiting.Id,
				},
			},
		}

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "manage_rate_limiting" && req.Subject.ID == th.BasicUser.Id
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "manage_rate_limiting" && req.Subject.ID == th.SystemAdminUser.Id
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		delegatedHeader := "X-Delegated-" + model.NewId()
		unauthorizedSupportEmail := "blocked@mattermost.com"
		patched, resp, err := th.Client.PatchConfig(context.Background(), &model.Config{
			RateLimitSettings: model.RateLimitSettings{VaryByHeader: delegatedHeader},
			SupportSettings:   model.SupportSettings{SupportEmail: &unauthorizedSupportEmail},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, delegatedHeader, patched.RateLimitSettings.VaryByHeader)
		require.Equal(t, initialSupportEmail, *th.App.Config().SupportSettings.SupportEmail)

		adminBlockedHeader := "X-AdminBlocked-" + model.NewId()
		_, resp, err = th.SystemAdminClient.PatchConfig(context.Background(), &model.Config{
			RateLimitSettings: model.RateLimitSettings{VaryByHeader: adminBlockedHeader},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, delegatedHeader, th.App.Config().RateLimitSettings.VaryByHeader)
	})

	t.Run("evaluation error fails closed and preserves error on response", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS

		model.AccessControlActions = []model.ActionEntry{
			{
				Name:         "errored_read_rate_limiting",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionSysconsoleReadEnvironmentRateLimiting.Id},
			},
		}

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "errored_read_rate_limiting"
		})).Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.error", nil, "", http.StatusInternalServerError))

		_, resp, err := th.Client.GetConfig(context.Background())
		require.Error(t, err)
		CheckInternalErrorStatus(t, resp)
		CheckErrorID(t, err, "app.pdp.error")

		adminCfg, resp, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, adminCfg.RateLimitSettings.VaryByHeader)
	})
}
