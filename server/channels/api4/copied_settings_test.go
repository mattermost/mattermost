// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// setupCopiedSettingsAPI starts a server with the MultiAuthPolicy flag on, so
// its start copies the MFA and Session Lengths settings into the database.
// turnOnMultiAuthPolicy makes the server the test sets up next start with
// authentication policies on and only the built-in ones.
func turnOnMultiAuthPolicy(t *testing.T) {
	t.Helper()
	clearTables := func() {
		for _, table := range []string{"SettingsCopyRecords", "AuthenticationPolicies", "SessionPolicies"} {
			_, err := mainHelper.GetSQLStore().GetMaster().Exec("DELETE FROM " + table)
			require.NoError(t, err)
		}
		_, err := mainHelper.GetSQLStore().GetMaster().Exec("DELETE FROM Jobs WHERE Type = $1", model.JobTypeAuthSessionReevaluation)
		require.NoError(t, err)
	}
	clearTables()
	t.Cleanup(clearTables)
	t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
}

func setupCopiedSettingsAPI(t *testing.T) *TestHelper {
	t.Helper()
	turnOnMultiAuthPolicy(t)
	th := Setup(t).InitBasic(t)
	require.True(t, th.App.Srv().Platform().MultiAuthPolicyEnabled())
	return th
}

func defaultSessionPolicy(t *testing.T, th *TestHelper) *model.SessionPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
	require.NoError(t, err)
	return policy
}

func TestCopiedSettingsConfigWriteThrough(t *testing.T) {
	th := setupCopiedSettingsAPI(t)
	storedWeb := *th.App.Srv().Platform().StoredConfig().ServiceSettings.SessionLengthWebInHours
	storedMobile := *th.App.Srv().Platform().StoredConfig().ServiceSettings.SessionLengthMobileInHours

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		cfg, _, err := client.GetConfig(context.Background())
		require.NoError(t, err)
		web := *cfg.ServiceSettings.SessionLengthWebInHours + 1
		*cfg.ServiceSettings.SessionLengthWebInHours = web
		updated, _, err := client.UpdateConfig(context.Background(), cfg)
		require.NoError(t, err)
		assert.Equal(t, web, *updated.ServiceSettings.SessionLengthWebInHours)

		patch := &model.Config{ServiceSettings: model.ServiceSettings{SessionLengthMobileInHours: new(web + 5)}}
		patched, _, err := client.PatchConfig(context.Background(), patch)
		require.NoError(t, err)
		assert.Equal(t, web+5, *patched.ServiceSettings.SessionLengthMobileInHours)

		got, _, err := client.GetConfig(context.Background())
		require.NoError(t, err)
		assert.Equal(t, web, *got.ServiceSettings.SessionLengthWebInHours, "reading config shows the effective value")
		assert.Equal(t, web+5, *got.ServiceSettings.SessionLengthMobileInHours)

		policy := defaultSessionPolicy(t, th)
		assert.Equal(t, new(web), policy.MaxLengthWebHours)
		assert.Equal(t, new(web+5), policy.MaxLengthMobileHours)
		stored := th.App.Srv().Platform().StoredConfig()
		assert.Equal(t, storedWeb, *stored.ServiceSettings.SessionLengthWebInHours, "the stored config keeps its value")
		assert.Equal(t, storedMobile, *stored.ServiceSettings.SessionLengthMobileInHours)
	})
}

func TestCopiedSettingsAPI(t *testing.T) {
	th := setupCopiedSettingsAPI(t)
	th.LoginSystemManager(t)

	t.Run("reading follows the MFA and session pages", func(t *testing.T) {
		_, resp, err := th.Client.GetCopiedSettings(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		status, _, err := th.SystemManagerClient.GetCopiedSettings(context.Background())
		require.NoError(t, err)
		assert.Equal(t, model.Release1ACopiedSettings, status.CopiedKeys)
		assert.Empty(t, status.DriftedKeys)

		th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
			status, resp, err := client.GetCopiedSettings(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
			assert.Equal(t, model.Release1ACopiedSettings, status.CopiedKeys)
		})
	})

	t.Run("import and write-back need a system admin", func(t *testing.T) {
		for _, client := range []*model.Client4{th.Client, th.SystemManagerClient} {
			_, resp, err := client.ImportCopiedSettings(context.Background(), []string{model.CopiedSettingSessionLengthWeb})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			_, resp, err = client.WriteBackCopiedSettings(context.Background())
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		}
	})

	t.Run("import", func(t *testing.T) {
		th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
			status, _, err := client.ImportCopiedSettings(context.Background(), []string{model.CopiedSettingSessionLengthMobile})
			require.NoError(t, err)
			assert.Empty(t, status.DriftedKeys)
			stored := *th.App.Srv().Platform().StoredConfig().ServiceSettings.SessionLengthMobileInHours
			assert.Equal(t, new(stored), defaultSessionPolicy(t, th).MaxLengthMobileHours)

			_, resp, err := client.ImportCopiedSettings(context.Background(), []string{"ServiceSettings.SiteURL"})
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
			_, resp, err = client.ImportCopiedSettings(context.Background(), nil)
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
		})

		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/config/copied_settings/import", "not json")
		require.Error(t, err)
		CheckBadRequestStatus(t, model.BuildResponse(resp))
	})

	t.Run("write-back", func(t *testing.T) {
		th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
			web := *th.App.Config().ServiceSettings.SessionLengthWebInHours + 3
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthWebInHours = web })
			require.NotEqual(t, web, *th.App.Srv().Platform().StoredConfig().ServiceSettings.SessionLengthWebInHours)

			status, _, err := client.WriteBackCopiedSettings(context.Background())
			require.NoError(t, err)
			assert.Empty(t, status.DriftedKeys)
			assert.Equal(t, web, *th.App.Srv().Platform().StoredConfig().ServiceSettings.SessionLengthWebInHours)
		})
	})

	t.Run("not available with the flag off", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true) })
		_, resp, err := th.SystemAdminClient.GetCopiedSettings(context.Background())
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}
