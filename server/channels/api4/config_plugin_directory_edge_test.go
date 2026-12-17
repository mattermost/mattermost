// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestPluginDirectoriesConfigEdgeCases(t *testing.T) {
	th := Setup(t)
	ctx := t.Context()

	th.LoginBasic(t)
	for _, permission := range []string{model.PermissionSysconsoleReadPlugins.Id, model.PermissionSysconsoleWritePlugins.Id} {
		th.AddPermissionToRole(t, permission, model.SystemUserRoleId)
		t.Cleanup(func() { th.RemovePermissionFromRole(t, permission, model.SystemUserRoleId) })
	}

	originalDirectory := *th.App.Config().PluginSettings.Directory
	originalClientDirectory := *th.App.Config().PluginSettings.ClientDirectory
	assertUnchanged := func(t *testing.T) {
		t.Helper()
		assert.Equal(t, originalDirectory, *th.App.Config().PluginSettings.Directory)
		assert.Equal(t, originalClientDirectory, *th.App.Config().PluginSettings.ClientDirectory)
	}
	resetDirectories := func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Directory = originalDirectory
			*cfg.PluginSettings.ClientDirectory = originalClientDirectory
		})
	}
	t.Cleanup(resetDirectories)

	clients := []struct {
		name   string
		client *model.Client4
	}{
		{"system admin", th.SystemAdminClient},
		{"user with plugin settings write permission", th.Client},
	}
	fields := []string{"Directory", "ClientDirectory"}

	readStatus := func(t *testing.T, r *http.Response, err error) int {
		t.Helper()
		if r == nil {
			t.Fatalf("no response received: %v", err)
		}
		defer r.Body.Close()
		_, _ = io.Copy(io.Discard, r.Body)
		return r.StatusCode
	}

	t.Run("update with a null value keeps the stored value", func(t *testing.T) {
		for _, field := range fields {
			for _, c := range clients {
				t.Run(field+"/"+c.name, func(t *testing.T) {
					defer resetDirectories()
					r, err := c.client.DoAPIGet(ctx, "/config", "")
					require.NoError(t, err)
					var cfg map[string]any
					require.NoError(t, json.NewDecoder(r.Body).Decode(&cfg))
					r.Body.Close()

					pluginSettings, ok := cfg["PluginSettings"].(map[string]any)
					require.True(t, ok)
					pluginSettings[field] = nil
					body, err := json.Marshal(cfg)
					require.NoError(t, err)

					r, err = c.client.DoAPIPut(ctx, "/config", string(body))
					assert.Equal(t, http.StatusOK, readStatus(t, r, err))
					assertUnchanged(t)
				})
			}
		}
	})

	t.Run("patch with a null value keeps the stored value", func(t *testing.T) {
		for _, field := range fields {
			for _, c := range clients {
				t.Run(field+"/"+c.name, func(t *testing.T) {
					defer resetDirectories()
					r, err := c.client.DoAPIPut(ctx, "/config/patch", `{"PluginSettings":{"`+field+`":null}}`)
					assert.Equal(t, http.StatusOK, readStatus(t, r, err))
					assertUnchanged(t)
				})
			}
		}
	})

	t.Run("patch with an empty or differently cased value is rejected", func(t *testing.T) {
		bodies := map[string]string{
			"empty Directory":           `{"PluginSettings":{"Directory":""}}`,
			"empty ClientDirectory":     `{"PluginSettings":{"ClientDirectory":""}}`,
			"lowercase directory key":   `{"pluginsettings":{"directory":"` + t.TempDir() + `"}}`,
			"lowercase clientdirectory": `{"pluginsettings":{"clientdirectory":"` + t.TempDir() + `"}}`,
		}
		for name, body := range bodies {
			for _, c := range clients {
				t.Run(name+"/"+c.name, func(t *testing.T) {
					defer resetDirectories()
					r, err := c.client.DoAPIPut(ctx, "/config/patch", body)
					assert.Equal(t, http.StatusForbidden, readStatus(t, r, err))
					assertUnchanged(t)
				})
			}
		}
	})

	t.Run("patch of other plugin settings is not rejected", func(t *testing.T) {
		for _, c := range clients {
			t.Run(c.name, func(t *testing.T) {
				defer resetDirectories()
				enableHealthCheck := *th.App.Config().PluginSettings.EnableHealthCheck
				r, err := c.client.DoAPIPut(ctx, "/config/patch", `{"PluginSettings":{"EnableHealthCheck":`+strconv.FormatBool(enableHealthCheck)+`}}`)
				assert.Equal(t, http.StatusOK, readStatus(t, r, err))
				assertUnchanged(t)
			})
		}
	})
}
