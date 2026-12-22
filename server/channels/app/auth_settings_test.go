// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/config"
)

// resetAuthSettings empties the policy tables, which every server in the
// package shares, and leaves this server running on its stored config.
func resetAuthSettings(t *testing.T, th *TestHelper) {
	t.Helper()
	reset := func() {
		for _, table := range []string{"SettingsCopyRecords", "AuthenticationPolicies", "SessionPolicies"} {
			_, err := th.GetSqlStore().GetMaster().Exec("DELETE FROM " + table)
			require.NoError(t, err)
		}
	}
	reset()
	t.Cleanup(func() {
		reset()
		require.NoError(t, th.App.Srv().platform.SetConfigOverlay(nil))
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
	})
}

func setStoredSessionSettings(th *TestHelper, web, mobile int, enforceMfa bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SessionLengthWebInHours = web
		*cfg.ServiceSettings.SessionLengthMobileInHours = mobile
		*cfg.ServiceSettings.SessionLengthSSOInHours = 33
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = enforceMfa
	})
}

func setDefaultSessionMobileHours(t *testing.T, th *TestHelper, hours int) {
	t.Helper()
	_, err := th.GetSqlStore().GetMaster().Exec(`UPDATE SessionPolicies SET MaxLengthMobileHours = $1 WHERE BuiltIn = 'default'`, hours)
	require.NoError(t, err)
}

func TestMultiAuthPolicySettingsFlagOff(t *testing.T) {
	th := Setup(t)
	resetAuthSettings(t, th)
	setStoredSessionSettings(th, 100, 200, true)

	require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
	require.NoError(t, th.App.ReloadAuthSettings())
	th.Server.clusterAuthSettingsChangedHandler(&model.ClusterMessage{Event: model.ClusterEventAuthSettingsChanged})

	policies := th.App.Srv().Store().AuthenticationPolicy()
	var nfErr *store.ErrNotFound
	_, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	require.ErrorAs(t, err, &nfErr, "nothing is seeded while the flag is off")
	_, err = policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	require.ErrorAs(t, err, &nfErr, "nothing is copied while the flag is off")
	assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
}

func TestMultiAuthPolicySettingsCopy(t *testing.T) {
	t.Run("the first start with the flag on copies the stored values, not environment values", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, true)
		t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHWEBINHOURS", "7")
		require.NoError(t, th.App.ReloadConfig())
		require.Equal(t, 7, *th.App.Config().ServiceSettings.SessionLengthWebInHours)

		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())

		policies := th.App.Srv().Store().AuthenticationPolicy()
		record, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
		require.NoError(t, err)
		assert.Equal(t, model.SettingsFingerprint(100), record.Fingerprints[model.CopiedSettingSessionLengthWeb])

		defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, new(100), defaultSession.MaxLengthWebHours, "the environment value is never stored")
		assert.Equal(t, new(200), defaultSession.MaxLengthMobileHours)
		sso, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
		require.NoError(t, err)
		assert.Equal(t, new(33), sso.MaxLengthWebHours)
		defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, new(true), defaultPolicy.Settings.EnforceMultifactorAuthentication)
		emergency, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
		require.NoError(t, err)
		assert.Equal(t, model.AuthenticationPolicyModeOff, emergency.Mode)

		assert.Equal(t, 7, *th.App.Config().ServiceSettings.SessionLengthWebInHours, "the environment still overrides")
		assert.Equal(t, 100, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthWebInHours)
	})

	t.Run("the database copy is laid over config and rebuilt on a cluster event", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, false)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())

		setDefaultSessionMobileHours(t, th, 300)
		assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours, "until the policies are read again")

		th.Server.clusterAuthSettingsChangedHandler(&model.ClusterMessage{Event: model.ClusterEventAuthSettingsChanged})
		assert.Equal(t, 300, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
		assert.Equal(t, 200, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthMobileInHours, "config keeps its value")

		setDefaultSessionMobileHours(t, th, 400)
		require.NoError(t, th.App.ReloadAuthSettings())
		assert.Equal(t, 400, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthSSOInHours = 1 })
		assert.Equal(t, 400, *th.App.Config().ServiceSettings.SessionLengthMobileInHours, "saving config keeps the overlay")
		assert.Equal(t, 200, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthMobileInHours)
	})

	t.Run("a node that cannot read the policies keeps the last values it read", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, false)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
		setDefaultSessionMobileHours(t, th, 300)
		require.NoError(t, th.App.ReloadAuthSettings())

		for _, table := range []string{"SessionPolicies WHERE BuiltIn = 'sso'", "SessionPolicies", "AuthenticationPolicies"} {
			_, err := th.GetSqlStore().GetMaster().Exec("DELETE FROM " + table)
			require.NoError(t, err)
			th.Server.clusterAuthSettingsChangedHandler(&model.ClusterMessage{Event: model.ClusterEventAuthSettingsChanged})
			assert.Equal(t, 300, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
			require.Error(t, th.App.ReloadAuthSettings())
		}
	})

	t.Run("a start that cannot read or write the policies fails", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		master := th.GetSqlStore().GetMaster()
		block := func(t *testing.T, table, check string) {
			_, err := master.Exec("ALTER TABLE " + table + " ADD CONSTRAINT block_auth_settings CHECK (" + check + ") NOT VALID")
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := master.Exec("ALTER TABLE " + table + " DROP CONSTRAINT IF EXISTS block_auth_settings")
				require.NoError(t, err)
			})
		}

		t.Run("seeding", func(t *testing.T) {
			block(t, "AuthenticationPolicies", "Name <> 'Default'")
			require.Error(t, th.App.Srv().setupMultiAuthPolicySettings())
		})

		t.Run("the copy record", func(t *testing.T) {
			_, err := master.Exec(`INSERT INTO SettingsCopyRecords (Id, CopiedKeys, Fingerprints, CreateAt) VALUES ($1, '{}', '{}', 1)`, model.SettingsCopyRelease1A)
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := master.Exec(`DELETE FROM SettingsCopyRecords`)
				require.NoError(t, err)
			})
			require.Error(t, th.App.Srv().setupMultiAuthPolicySettings())
		})

		t.Run("the copy", func(t *testing.T) {
			block(t, "SessionPolicies", "MaxLengthWebHours IS NULL")
			require.Error(t, th.App.Srv().setupMultiAuthPolicySettings())
			_, err := th.App.Srv().Store().AuthenticationPolicy().GetSettingsCopyRecord(model.SettingsCopyRelease1A)
			var nfErr *store.ErrNotFound
			require.ErrorAs(t, err, &nfErr, "a failed copy is not recorded, so the next start tries again")
		})

		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings(), "once the database allows it the start succeeds")
	})

	t.Run("turning the flag off runs on config, and turning it on again does not copy again", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, false)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
		setDefaultSessionMobileHours(t, th, 300)
		require.NoError(t, th.App.ReloadAuthSettings())
		require.Equal(t, 300, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

		// A restart with the flag off.
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		require.NoError(t, th.App.Srv().platform.SetConfigOverlay(nil))
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
		assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthMobileInHours = 250 })
		assert.Equal(t, 250, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)

		// A restart with the flag on again.
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
		assert.Equal(t, 300, *th.App.Config().ServiceSettings.SessionLengthMobileInHours, "the database copy applies again")
		assert.Equal(t, 250, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthMobileInHours)

		defaultSession, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, new(300), defaultSession.MaxLengthMobileHours, "the edit in config is not copied again")
	})

	t.Run("two nodes starting at once copy once", func(t *testing.T) {
		th := Setup(t)
		resetAuthSettings(t, th)
		setStoredSessionSettings(th, 100, 200, false)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Go(func() { errs[i] = th.App.Srv().setupMultiAuthPolicySettings() })
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}

		for table, want := range map[string]int{"SettingsCopyRecords": 1, "AuthenticationPolicies": 2, "SessionPolicies": 2} {
			var n int
			require.NoError(t, th.GetSqlStore().GetMaster().Get(&n, "SELECT COUNT(*) FROM "+table))
			assert.Equal(t, want, n, table)
		}
		assert.Equal(t, 200, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
	})
}

func TestReloadAuthSettingsTellsTheOtherNodes(t *testing.T) {
	cluster := &captureClusterMock{}
	th := SetupWithClusterMock(t, cluster)
	resetAuthSettings(t, th)
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
	require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
	cluster.reset()

	require.NoError(t, th.App.ReloadAuthSettings())

	var sent []*model.ClusterMessage
	for _, msg := range cluster.snapshot() {
		if msg.Event == model.ClusterEventAuthSettingsChanged {
			sent = append(sent, msg)
		}
	}
	require.Len(t, sent, 1)
	assert.Equal(t, model.ClusterSendReliable, sent[0].SendType)
	assert.True(t, sent[0].WaitForAllToSend)
}

func TestRefreshAuthSettingsReadsBoth(t *testing.T) {
	th := Setup(t)
	setupAuthenticationPolicies(t, th)
	stored := builtInAuthPolicy(t, th, model.AuthenticationPolicyBuiltInDefault)
	settings := stored.Settings
	settings.EnforceMultifactorAuthentication = new(true)
	settings.EnableMultifactorAuthentication = new(true)
	raw, err := json.Marshal(settings)
	require.NoError(t, err)
	_, err = th.GetSqlStore().GetMaster().Exec("UPDATE AuthenticationPolicies SET Settings = $1 WHERE Id = $2", raw, stored.Id)
	require.NoError(t, err)

	// As the timer does, after a missed message from another node.
	th.App.Srv().refreshAuthSettings()
	assert.True(t, *th.App.Config().ServiceSettings.EnforceMultifactorAuthentication)
}

func TestMultiAuthPolicySettingsLeaveConfigFileUntouched(t *testing.T) {
	th := Setup(t)
	resetAuthSettings(t, th)

	path := filepath.Join(t.TempDir(), "config.json")
	fileStore, err := config.NewFileStore(path, true)
	require.NoError(t, err)
	configStore, err := config.NewStoreFromBacking(fileStore, nil, false)
	require.NoError(t, err)
	cfg := configStore.Get().Clone()
	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	*cfg.ServiceSettings.SessionLengthMobileInHours = 200
	cfg.SqlSettings = *mainHelper.GetSQLSettings()
	_, _, err = configStore.Set(cfg)
	require.NoError(t, err)

	t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
	require.NoError(t, configStore.Load())
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	s, err := NewServer(ConfigStore(configStore), DisableGlobalLogger())
	require.NoError(t, err)
	defer s.Shutdown()
	require.True(t, s.platform.MultiAuthPolicyEnabled())

	_, err = s.Store().AuthenticationPolicy().GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	require.NoError(t, err, "the start with the flag on made the copy")

	setDefaultSessionMobileHours(t, th, 300)
	require.NoError(t, New(ServerConnector(s.Channels())).ReloadAuthSettings())
	assert.Equal(t, 300, *s.Config().ServiceSettings.SessionLengthMobileInHours)

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "config.json is byte-for-byte as it was")
}
