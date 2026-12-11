// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestEvaluateClientConfigOverrides(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.SystemSettingPolicies = true
	}).InitBasic(t)

	enableSystemSettingABAC := func(t *testing.T, target *TestHelper) *mocks.AccessControlServiceInterface {
		t.Helper()
		ok := target.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		target.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})

		mockACS := &mocks.AccessControlServiceInterface{}
		original := target.App.Srv().Channels().AccessControl
		target.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() {
			target.App.Srv().Channels().AccessControl = original
		})
		return mockACS
	}

	sessionCtx := func(target *TestHelper, user *model.User) request.CTX {
		var props model.StringMap
		if user.IsBot {
			props = model.StringMap{model.SessionPropIsBot: model.SessionPropIsBotValue}
		}
		return request.EmptyContext(target.Server.Log()).WithSession(&model.Session{
			Id:     model.NewId(),
			UserId: user.Id,
			Roles:  user.GetRawRoles(),
			Props:  props,
		})
	}

	t.Run("returns empty map without calling PDP when unlicensed, ABAC disabled, flag disabled, or unauthenticated", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th)
		rctx := sessionCtx(th, th.BasicUser)

		overrides, err := th.App.EvaluateClientConfigOverrides(request.EmptyContext(th.Server.Log()))
		require.NoError(t, err)
		assert.Empty(t, overrides)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(false)
		})
		overrides, err = th.App.EvaluateClientConfigOverrides(rctx)
		require.NoError(t, err)
		assert.Empty(t, overrides)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		overrides, err = th.App.EvaluateClientConfigOverrides(rctx)
		require.NoError(t, err)
		assert.Empty(t, overrides)

		mockACS.AssertNotCalled(t, "RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)

		flagDisabledTH := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.SystemSettingPolicies = false
		}).InitBasic(t)
		flagDisabledMock := enableSystemSettingABAC(t, flagDisabledTH)
		overrides, err = flagDisabledTH.App.EvaluateClientConfigOverrides(sessionCtx(flagDisabledTH, flagDisabledTH.BasicUser))
		require.NoError(t, err)
		assert.Empty(t, overrides)
		flagDisabledMock.AssertNotCalled(t, "RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything)
		flagDisabledMock.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)
	})

	t.Run("short-circuits before building subject when role has no system_setting policies", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(false, nil).Once()

		bot, appErr := th.App.CreateBot(th.Context, &model.Bot{
			Username: "settingbot" + model.NewId()[:6],
			OwnerId:  th.BasicUser.Id,
		})
		require.Nil(t, appErr)
		t.Cleanup(func() { _ = th.App.PermanentDeleteBot(th.Context, bot.UserId) })
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)

		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, true).
			Return(false, nil).Once()

		// Use a nonexistent user ID on the member session so BuildAccessControlSubjectForSession
		// would error if it were reached.
		noSubjectCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
			Id:     model.NewId(),
			UserId: model.NewId(),
			Roles:  model.SystemUserRoleId,
		})
		overrides, err := th.App.EvaluateClientConfigOverrides(noSubjectCtx)
		require.NoError(t, err)
		assert.Empty(t, overrides)

		overrides, err = th.App.EvaluateClientConfigOverrides(sessionCtx(th, botUser))
		require.NoError(t, err)
		assert.Empty(t, overrides)

		mockACS.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("builds subject and returns PDP overrides when role has policies", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th)
		expected := map[string]string{"MobileEnableBiometrics": "true"}

		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemAdminRoleId, false).
			Return(true, nil).Once()
		mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.MatchedBy(func(sub model.Subject) bool {
			return sub.ID == th.SystemAdminUser.Id &&
				sub.RoleForScope(model.AccessControlSubjectScopeSystem) == model.SystemAdminRoleId
		})).Return(expected, nil).Once()

		overrides, err := th.App.EvaluateClientConfigOverrides(sessionCtx(th, th.SystemAdminUser))
		require.NoError(t, err)
		assert.Equal(t, expected, overrides)
		mockACS.AssertExpectations(t)
	})

	t.Run("fails closed on RoleHasSystemSettingPolicies or EvaluateSystemSettingPolicies error", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th)

		lookupFailure := model.NewAppError("RoleHasSystemSettingPolicies", "app.pdp.role_has_system_setting_policies.app_error", nil, "cache failure", http.StatusInternalServerError)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(true, lookupFailure).Once()

		overrides, err := th.App.EvaluateClientConfigOverrides(sessionCtx(th, th.BasicUser))
		require.Error(t, err)
		assert.Equal(t, lookupFailure, model.AsAppError(err))
		assert.Nil(t, overrides)

		evalFailure := model.NewAppError("EvaluateSystemSettingPolicies", "app.pdp.access_evaluation.system_setting_policy.app_error", nil, "engine failure", http.StatusInternalServerError)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(true, nil).Once()
		mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.MatchedBy(func(sub model.Subject) bool {
			return sub.ID == th.BasicUser.Id
		})).Return(nil, evalFailure).Once()

		overrides, err = th.App.EvaluateClientConfigOverrides(sessionCtx(th, th.BasicUser))
		require.Error(t, err)
		assert.Equal(t, evalFailure, model.AsAppError(err))
		assert.Nil(t, overrides)

		mockACS.AssertExpectations(t)
	})
}
