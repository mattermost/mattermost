// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
)

func TestRevertToPrepackagedPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	testsPath, found := fileutils.FindDir("tests")
	require.True(t, found, "failed to find tests directory")

	// setup starts a server with testplugin enabled. With prepackaged, testplugin 0.0.1 is
	// prepackaged; with uploaded, testplugin 0.0.2 is in the file store as if uploaded.
	setup := func(t *testing.T, prepackaged, uploaded bool) *TestHelper {
		t.Helper()

		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.PluginSettings.SignaturePublicKeyFiles = []string{
				filepath.Join(testsPath, "development-private-key.asc"),
			}
		})

		dir := filepath.Join(th.tempWorkspace, prepackagedPluginsDir)
		require.NoError(t, os.Mkdir(dir, os.ModePerm))

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Enable = true
			*cfg.PluginSettings.EnableRemoteMarketplace = false
			*cfg.PluginSettings.AutomaticPrepackagedPlugins = true
			cfg.PluginSettings.PluginStates["testplugin"] = &model.PluginState{Enable: true}
		})

		if prepackaged {
			for _, name := range []string{"testplugin.tar.gz", "testplugin.tar.gz.sig"} {
				require.NoError(t, testlib.CopyFile(filepath.Join(testsPath, name), filepath.Join(dir, name)))
			}
		}

		if uploaded {
			fileStoreDir := filepath.Join(*th.App.Config().FileSettings.Directory, fileStorePluginFolder)
			require.NoError(t, testlib.CopyFile(filepath.Join(testsPath, "testplugin-v0.0.2.tar.gz"), filepath.Join(fileStoreDir, "testplugin.tar.gz")))
			require.NoError(t, testlib.CopyFile(filepath.Join(testsPath, "testplugin-v0.0.2.tar.gz.sig"), filepath.Join(fileStoreDir, "testplugin.tar.gz.sig")))
		}

		startPlugins(t, th)

		return th
	}

	installedVersion := func(t *testing.T, th *TestHelper, pluginID string) string {
		t.Helper()

		available, err := th.App.GetPluginsEnvironment().Available()
		require.NoError(t, err)
		for _, p := range available {
			if p.Manifest != nil && p.Manifest.Id == pluginID {
				return p.Manifest.Version
			}
		}
		return ""
	}

	revertVersion := func(t *testing.T, th *TestHelper, pluginID string) string {
		t.Helper()

		statuses, appErr := th.App.GetClusterPluginStatuses()
		require.Nil(t, appErr)
		for _, s := range statuses {
			if s.PluginId == pluginID {
				return s.RevertVersion
			}
		}
		return ""
	}

	expectNotInFileStore := func(t *testing.T, th *TestHelper, pluginID string) {
		t.Helper()

		fileStoreDir := filepath.Join(*th.App.Config().FileSettings.Directory, fileStorePluginFolder)
		require.NoFileExists(t, filepath.Join(fileStoreDir, fmt.Sprintf("%s.tar.gz", pluginID)))
		require.NoFileExists(t, filepath.Join(fileStoreDir, fmt.Sprintf("%s.tar.gz.sig", pluginID)))
	}

	t.Run("reverts an uploaded plugin to its prepackaged version", func(t *testing.T) {
		th := setup(t, true, true)
		require.Equal(t, "0.0.2", installedVersion(t, th, "testplugin"))
		require.Equal(t, "0.0.1", revertVersion(t, th, "testplugin"))

		manifest, appErr := th.App.RevertToPrepackagedPlugin("testplugin")
		require.Nil(t, appErr)
		require.Equal(t, "0.0.1", manifest.Version)

		require.Equal(t, "0.0.1", installedVersion(t, th, "testplugin"))
		expectNotInFileStore(t, th, "testplugin")
		require.Empty(t, revertVersion(t, th, "testplugin"))
		require.True(t, th.App.Config().PluginSettings.PluginStates["testplugin"].Enable, "the plugin should stay enabled")

		// A restart installs the prepackaged version again.
		startPlugins(t, th)
		require.Equal(t, "0.0.1", installedVersion(t, th, "testplugin"))
	})

	t.Run("keeps a disabled plugin disabled", func(t *testing.T) {
		th := setup(t, true, true)
		require.Nil(t, th.App.DisablePlugin("testplugin"))

		_, appErr := th.App.RevertToPrepackagedPlugin("testplugin")
		require.Nil(t, appErr)

		require.Equal(t, "0.0.1", installedVersion(t, th, "testplugin"))
		require.False(t, th.App.Config().PluginSettings.PluginStates["testplugin"].Enable)
		require.False(t, th.App.GetPluginsEnvironment().IsActive("testplugin"))
	})

	t.Run("refuses a plugin that was not uploaded", func(t *testing.T) {
		th := setup(t, true, false)
		require.Equal(t, "0.0.1", installedVersion(t, th, "testplugin"))
		require.Empty(t, revertVersion(t, th, "testplugin"))

		_, appErr := th.App.RevertToPrepackagedPlugin("testplugin")
		require.NotNil(t, appErr)
		require.Equal(t, "app.plugin.revert.not_in_filestore.app_error", appErr.Id)
	})

	t.Run("refuses a plugin that is not prepackaged", func(t *testing.T) {
		th := setup(t, false, true)
		require.Equal(t, "0.0.2", installedVersion(t, th, "testplugin"))
		require.Empty(t, revertVersion(t, th, "testplugin"))

		_, appErr := th.App.RevertToPrepackagedPlugin("testplugin")
		require.NotNil(t, appErr)
		require.Equal(t, "app.plugin.revert.not_prepackaged.app_error", appErr.Id)
		require.Equal(t, "0.0.2", installedVersion(t, th, "testplugin"))
	})

	t.Run("refuses while automatic prepackaged plugins is off", func(t *testing.T) {
		th := setup(t, true, true)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.AutomaticPrepackagedPlugins = false
		})
		require.Empty(t, revertVersion(t, th, "testplugin"))

		_, appErr := th.App.RevertToPrepackagedPlugin("testplugin")
		require.NotNil(t, appErr)
		require.Equal(t, "app.plugin.revert.automatic_prepackaged_disabled.app_error", appErr.Id)
		require.Equal(t, "0.0.2", installedVersion(t, th, "testplugin"))
	})

	t.Run("cluster message installs the prepackaged version", func(t *testing.T) {
		th := setup(t, true, true)

		th.App.ch.revertPluginFromClusterMessage("testplugin")

		require.Equal(t, "0.0.1", installedVersion(t, th, "testplugin"))
	})

	t.Run("cluster message keeps the plugin if nothing is prepackaged", func(t *testing.T) {
		th := setup(t, false, true)

		th.App.ch.revertPluginFromClusterMessage("testplugin")

		require.Equal(t, "0.0.2", installedVersion(t, th, "testplugin"))
	})
}

// startPlugins runs the plugin startup steps that decide what is installed: syncing the file
// store, then processing the prepackaged plugins.
func startPlugins(t *testing.T, th *TestHelper) {
	t.Helper()

	require.Nil(t, th.App.ch.syncPlugins())
	require.NoError(t, th.App.ch.processPrepackagedPlugins(filepath.Join(th.tempWorkspace, prepackagedPluginsDir)))
}
