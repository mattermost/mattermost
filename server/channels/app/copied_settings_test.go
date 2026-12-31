// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/config"
)

func setupCopiedSettings(t *testing.T, th *TestHelper) {
	t.Helper()
	resetAuthSettings(t, th)
	setStoredSessionSettings(th, 100, 200, false)
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
	require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
}

func builtInSessionPolicy(t *testing.T, th *TestHelper, builtIn string) *model.SessionPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltInSessionPolicy(builtIn)
	require.NoError(t, err)
	return policy
}

func appErrorId(t *testing.T, err error) string {
	t.Helper()
	require.Error(t, err)
	return model.AsAppError(err).Id
}

func TestCopiedSettingsWriteThrough(t *testing.T) {
	t.Run("saving config writes a copied setting to the database and leaves config", func(t *testing.T) {
		cluster := &captureClusterMock{}
		th := SetupWithClusterMock(t, cluster)
		setupCopiedSettings(t, th)
		cluster.reset()

		cfg := th.App.Config().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 12
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
		*cfg.ServiceSettings.SessionLengthSSOInHours = 44
		_, newCfg, appErr := th.App.SaveConfig(cfg, true)
		require.Nil(t, appErr)

		assert.Equal(t, 12, *newCfg.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 12, *th.App.Config().ServiceSettings.SessionLengthWebInHours, "reading config shows the effective value")
		stored := th.App.Srv().platform.StoredConfig()
		assert.Equal(t, 100, *stored.ServiceSettings.SessionLengthWebInHours, "the stored config keeps its value")
		assert.False(t, *stored.ServiceSettings.EnforceMultifactorAuthentication)
		assert.Equal(t, 33, *stored.ServiceSettings.SessionLengthSSOInHours)

		assert.Equal(t, new(12), builtInSessionPolicy(t, th, model.SessionPolicyBuiltInDefault).MaxLengthWebHours)
		assert.Equal(t, new(44), builtInSessionPolicy(t, th, model.SessionPolicyBuiltInSSO).MaxLengthWebHours)
		defaultPolicy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, new(true), defaultPolicy.Settings.EnforceMultifactorAuthentication)

		var sent int
		for _, msg := range cluster.snapshot() {
			if msg.Event == model.ClusterEventAuthSettingsChanged {
				sent++
			}
		}
		assert.Equal(t, 1, sent, "the other nodes read the policies again")

		status, err := th.App.GetCopiedSettingsStatus()
		require.NoError(t, err)
		assert.Empty(t, status.DriftedKeys, "a change through the API is not a difference in config")
	})

	t.Run("a plugin that saves config writes to the database", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)

		api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "copiedsettings"})
		cfg := api.GetConfig()
		*cfg.ServiceSettings.SessionLengthMobileInHours = 21
		require.Nil(t, api.SaveConfig(cfg))

		assert.Equal(t, 21, *api.GetConfig().ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, new(21), builtInSessionPolicy(t, th, model.SessionPolicyBuiltInDefault).MaxLengthMobileHours)
		assert.Equal(t, 200, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthMobileInHours)
	})

	t.Run("a config sent by another node is not a change", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)
		setDefaultSessionMobileHours(t, th, 300)
		require.NoError(t, th.App.ReloadAuthSettings())

		peerCfg := th.App.Srv().platform.StoredConfig().Clone()
		require.Equal(t, 200, *peerCfg.ServiceSettings.SessionLengthMobileInHours)
		*peerCfg.TeamSettings.SiteName = "Peer"
		_, _, appErr := th.App.SaveConfig(peerCfg, false)
		require.Nil(t, appErr)

		assert.Equal(t, new(300), builtInSessionPolicy(t, th, model.SessionPolicyBuiltInDefault).MaxLengthMobileHours)
		assert.Equal(t, 300, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, "Peer", *th.App.Config().TeamSettings.SiteName, "the rest of the peer's config applies")
	})

	t.Run("a database failure fails the save", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)
		_, err := th.GetSqlStore().GetMaster().Exec(`DELETE FROM SessionPolicies`)
		require.NoError(t, err)

		cfg := th.App.Config().Clone()
		*cfg.ServiceSettings.SessionLengthWebInHours = 12
		_, _, appErr := th.App.SaveConfig(cfg, true)
		require.NotNil(t, appErr)
		assert.Equal(t, 100, *th.App.Config().ServiceSettings.SessionLengthWebInHours)
	})

	t.Run("with the flag off config is saved as before", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, false)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthWebInHours = 12 })
		assert.Equal(t, 12, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthWebInHours)
	})
}

// newFileConfigServer starts a server whose config is the file at path, with
// the MultiAuthPolicy flag on.
func newFileConfigServer(t *testing.T, th *TestHelper, path string, edit func(cfg *model.Config)) *Server {
	t.Helper()
	fileStore, err := config.NewFileStore(path, true)
	require.NoError(t, err)
	configStore, err := config.NewStoreFromBacking(fileStore, nil, false)
	require.NoError(t, err)
	cfg := configStore.Get().Clone()
	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	*cfg.ServiceSettings.SessionLengthWebInHours = 100
	*cfg.ServiceSettings.SessionLengthMobileInHours = 200
	cfg.SqlSettings = th.App.Config().SqlSettings
	_, _, err = configStore.Set(cfg)
	require.NoError(t, err)
	if edit != nil {
		// Written by hand, as a read-only config cannot be saved.
		edited := configStore.GetNoEnv().Clone()
		edit(edited)
		data, marshalErr := json.Marshal(edited)
		require.NoError(t, marshalErr)
		require.NoError(t, os.WriteFile(path, data, 0600))
	}

	t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
	require.NoError(t, configStore.Load())
	s, err := NewServer(ConfigStore(configStore), DisableGlobalLogger())
	require.NoError(t, err)
	t.Cleanup(s.Shutdown)
	require.True(t, s.platform.MultiAuthPolicyEnabled())
	return s
}

func TestCopiedSettingsWithConfigFile(t *testing.T) {
	t.Run("a change through the API leaves config.json byte-for-byte", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		path := filepath.Join(t.TempDir(), "config.json")
		s := newFileConfigServer(t, th, path, nil)
		before, err := os.ReadFile(path)
		require.NoError(t, err)

		a := New(ServerConnector(s.Channels()))
		cfg := a.Config().Clone()
		*cfg.ServiceSettings.SessionLengthMobileInHours = 21
		_, _, appErr := a.SaveConfig(cfg, true)
		require.Nil(t, appErr)
		assert.Equal(t, 21, *a.Config().ServiceSettings.SessionLengthMobileInHours)

		after, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, string(before), string(after))
	})

	t.Run("read-only config still allows changes to the copied settings", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		path := filepath.Join(t.TempDir(), "config.json")
		s := newFileConfigServer(t, th, path, func(cfg *model.Config) {
			*cfg.ClusterSettings.Enable = true
			*cfg.ClusterSettings.ReadOnlyConfig = true
		})
		before, err := os.ReadFile(path)
		require.NoError(t, err)

		a := New(ServerConnector(s.Channels()))
		cfg := a.Config().Clone()
		*cfg.ServiceSettings.SessionLengthMobileInHours = 21
		_, _, appErr := a.SaveConfig(cfg, true)
		require.Nil(t, appErr)
		assert.Equal(t, 21, *a.Config().ServiceSettings.SessionLengthMobileInHours)

		cfg = a.Config().Clone()
		*cfg.TeamSettings.SiteName = "Elsewhere"
		_, _, appErr = a.SaveConfig(cfg, true)
		require.NotNil(t, appErr, "other settings stay read-only")
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

		_, err = a.WriteBackCopiedSettings()
		assert.Equal(t, "app.copied_settings.read_only.app_error", appErrorId(t, err), "and so does writing back to config")

		defaultSession, err := s.Store().AuthenticationPolicy().GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		defaultSession, err = a.GetSessionPolicy(defaultSession.Id)
		require.NoError(t, err)
		defaultSession.MaxLengthWebHours = new(31)
		_, err = a.UpdateSessionPolicy(th.Context, defaultSession)
		require.NoError(t, err, "the session policy editor changes Default too")
		assert.Equal(t, 31, *a.Config().ServiceSettings.SessionLengthWebInHours)

		after, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, string(before), string(after))
	})

	t.Run("a hand edit is reported at reload and can be imported or overwritten", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		path := filepath.Join(t.TempDir(), "config.json")
		s := newFileConfigServer(t, th, path, nil)
		a := New(ServerConnector(s.Channels()))

		edited := a.Srv().platform.StoredConfig().Clone()
		*edited.ServiceSettings.SessionLengthMobileInHours = 250
		*edited.ServiceSettings.SessionLengthWebInHours = 150
		data, err := json.Marshal(edited)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, data, 0600))
		require.NoError(t, a.ReloadConfig())

		assert.Equal(t, 200, *a.Config().ServiceSettings.SessionLengthMobileInHours, "a hand edit has no effect")
		status, err := a.GetCopiedSettingsStatus()
		require.NoError(t, err)
		assert.Equal(t, []string{model.CopiedSettingSessionLengthWeb, model.CopiedSettingSessionLengthMobile}, status.DriftedKeys)

		status, err = a.ImportCopiedSettings([]string{model.CopiedSettingSessionLengthMobile})
		require.NoError(t, err)
		assert.Equal(t, []string{model.CopiedSettingSessionLengthWeb}, status.DriftedKeys)
		assert.Equal(t, 250, *a.Config().ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, 100, *a.Config().ServiceSettings.SessionLengthWebInHours)

		_, err = a.WriteBackCopiedSettings()
		require.NoError(t, err)
		file, err := os.ReadFile(path)
		require.NoError(t, err)
		var written model.Config
		require.NoError(t, json.Unmarshal(file, &written))
		assert.Equal(t, 100, *written.ServiceSettings.SessionLengthWebInHours, "the database value is written back")
		assert.Equal(t, 250, *written.ServiceSettings.SessionLengthMobileInHours)
		status, err = a.GetCopiedSettingsStatus()
		require.NoError(t, err)
		assert.Empty(t, status.DriftedKeys)
	})
}

func TestCopiedSettingsDriftReport(t *testing.T) {
	th := Setup(t)
	setupCopiedSettings(t, th)
	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, copiedSettingsDriftWarning)

	// A restart with the flag off lets config change, and the next start with
	// the flag on finds the difference.
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
	require.NoError(t, th.App.Srv().platform.SetConfigOverlay(nil))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthMobileInHours = 250 })
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
	require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())

	require.NoError(t, th.TestLogger.Flush())
	testlib.AssertLog(t, th.LogBuffer, mlog.LvlWarn.Name, copiedSettingsDriftWarning)
	status, err := th.App.GetCopiedSettingsStatus()
	require.NoError(t, err)
	assert.Equal(t, []string{model.CopiedSettingSessionLengthMobile}, status.DriftedKeys)
	assert.Equal(t, model.Release1ACopiedSettings, status.CopiedKeys)
	assert.NotZero(t, status.CopiedAt)
	assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

	t.Run("a record that cannot be read is logged", func(t *testing.T) {
		_, err := th.GetSqlStore().GetMaster().Exec(`DELETE FROM SettingsCopyRecords`)
		require.NoError(t, err)
		require.NoError(t, th.App.ReloadConfig())
		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertLog(t, th.LogBuffer, mlog.LvlError.Name, "Failed to read the settings copy record to compare it with config")
	})
}

func TestCopiedSettingsImportAndWriteBack(t *testing.T) {
	t.Run("import takes the named keys from config", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		require.NoError(t, th.App.Srv().platform.SetConfigOverlay(nil))
		setStoredSessionSettings(th, 150, 250, true)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())

		status, err := th.App.ImportCopiedSettings([]string{model.CopiedSettingSessionLengthWeb, model.CopiedSettingEnforceMfa})
		require.NoError(t, err)
		assert.Equal(t, []string{model.CopiedSettingSessionLengthMobile}, status.DriftedKeys)
		assert.Equal(t, 150, *th.App.Config().ServiceSettings.SessionLengthWebInHours)
		assert.True(t, *th.App.Config().ServiceSettings.EnforceMultifactorAuthentication)
		assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

		record, err := th.App.Srv().Store().AuthenticationPolicy().GetSettingsCopyRecord(model.SettingsCopyRelease1A)
		require.NoError(t, err)
		assert.Equal(t, model.SettingsFingerprint(150), record.Fingerprints[model.CopiedSettingSessionLengthWeb])
	})

	t.Run("write-back writes the database values, not environment values", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SessionLengthWebInHours = 12
			*cfg.ServiceSettings.SessionLengthMobileInHours = 21
		})
		t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHMOBILEINHOURS", "7")
		require.NoError(t, th.App.ReloadConfig())
		require.Equal(t, 7, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
		require.Equal(t, 100, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthWebInHours)

		status, err := th.App.WriteBackCopiedSettings()
		require.NoError(t, err)
		assert.Empty(t, status.DriftedKeys)
		stored := th.App.Srv().platform.StoredConfig()
		assert.Equal(t, 12, *stored.ServiceSettings.SessionLengthWebInHours)
		assert.Equal(t, 21, *stored.ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, 7, *th.App.Config().ServiceSettings.SessionLengthMobileInHours, "the variable still overrides")

		// Turning the flag off now runs on the latest values.
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		require.NoError(t, th.App.Srv().platform.SetConfigOverlay(nil))
		assert.Equal(t, 12, *th.App.Config().ServiceSettings.SessionLengthWebInHours)
	})

	t.Run("refusals", func(t *testing.T) {
		th := Setup(t)
		setupCopiedSettings(t, th)

		_, err := th.App.ImportCopiedSettings(nil)
		assert.Equal(t, "app.copied_settings.no_keys.app_error", appErrorId(t, err))
		_, err = th.App.ImportCopiedSettings([]string{"ServiceSettings.SiteURL"})
		assert.Equal(t, "app.copied_settings.unknown_key.app_error", appErrorId(t, err))
		assert.Equal(t, http.StatusBadRequest, model.AsAppError(err).StatusCode)

		_, err = th.GetSqlStore().GetMaster().Exec(`DELETE FROM SessionPolicies`)
		require.NoError(t, err)
		_, err = th.App.ImportCopiedSettings([]string{model.CopiedSettingSessionLengthWeb})
		assert.Equal(t, "app.copied_settings.save.app_error", appErrorId(t, err))
		_, err = th.App.WriteBackCopiedSettings()
		assert.Equal(t, "app.copied_settings.get.app_error", appErrorId(t, err))

		_, err = th.GetSqlStore().GetMaster().Exec(`DELETE FROM SettingsCopyRecords`)
		require.NoError(t, err)
		for _, call := range []func() (*model.CopiedSettingsStatus, error){
			th.App.GetCopiedSettingsStatus,
			th.App.WriteBackCopiedSettings,
			func() (*model.CopiedSettingsStatus, error) {
				return th.App.ImportCopiedSettings([]string{model.CopiedSettingSessionLengthWeb})
			},
		} {
			_, err = call()
			assert.Equal(t, "app.copied_settings.not_copied.app_error", appErrorId(t, err))
			assert.Equal(t, http.StatusNotFound, model.AsAppError(err).StatusCode)
		}

		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		_, err = th.App.GetCopiedSettingsStatus()
		assert.Equal(t, "app.copied_settings.disabled.app_error", appErrorId(t, err))
		assert.Equal(t, http.StatusNotFound, model.AsAppError(err).StatusCode)
	})
}
