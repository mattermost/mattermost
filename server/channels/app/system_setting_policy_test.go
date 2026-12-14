// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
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

const (
	testSettingKeyBiometrics    = "MobileEnableBiometrics"
	testSettingKeyScreenCapture = "MobilePreventScreenCapture"
)

func registerTestSystemSettingDefs(t *testing.T) {
	t.Helper()
	prevDefs := model.SystemSettingDefinitions
	t.Cleanup(func() {
		model.SystemSettingDefinitions = prevDefs
	})
	boolDef := model.SystemSettingDefinition{
		Validate: func(val any) error {
			if _, ok := val.(bool); !ok {
				return errors.New("must be bool")
			}
			return nil
		},
		Format: func(val any) string {
			if val.(bool) {
				return "true"
			}
			return "false"
		},
	}
	model.SystemSettingDefinitions = map[string]model.SystemSettingDefinition{
		testSettingKeyBiometrics:    boolDef,
		testSettingKeyScreenCapture: boolDef,
	}
}

func newSystemSettingRule(expr string, values map[string]any, actions ...string) model.AccessControlPolicyRule {
	r := model.AccessControlPolicyRule{
		Actions:    actions,
		Expression: expr,
	}
	r.SetValues(values)
	return r
}

func TestExpressionReferencesResourceRoot(t *testing.T) {
	cases := []struct {
		name string
		expr string
		want bool
	}{
		{name: "direct resource attributes", expr: `resource.attributes.region == "us"`, want: true},
		{name: "whitespace around dot", expr: `user.attributes.dept == "eng" && resource . attributes.region == "us"`, want: true},
		{name: "string literal double quotes", expr: `user.attributes.dept == "resource.attributes.region"`, want: false},
		{name: "string literal single quotes", expr: `user.attributes.dept == 'resource.attributes.region'`, want: false},
		{name: "escaped quote inside literal", expr: `user.attributes.dept == "foo\"resource.attributes"`, want: false},
		{name: "field named resource under user", expr: `user.attributes.resource.name == "x"`, want: false},
		{name: "identifier prefix resource_type", expr: `user.session.resource_type == "mobile"`, want: false},
		{name: "normal user and session expression", expr: `user.attributes.dept == "finance" && user.session.vpn_active == "true"`, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, expressionReferencesResourceRoot(tc.expr))
		})
	}
}

type replicaLagPoliciesStoreWrapper struct {
	store.Store
	policies store.AccessControlPolicyStore
}

func (s *replicaLagPoliciesStoreWrapper) AccessControlPolicy() store.AccessControlPolicyStore {
	return s.policies
}

type replicaLagPolicyStore struct {
	store.AccessControlPolicyStore
	replica []*model.AccessControlPolicy
}

func (s *replicaLagPolicyStore) GetByType(rctx request.CTX, policyType string, cursor model.AccessControlPolicyCursor, limit int) ([]*model.AccessControlPolicy, error) {
	if store.HasMaster(rctx.Context()) {
		return s.AccessControlPolicyStore.GetByType(rctx, policyType, cursor, limit)
	}
	var filtered []*model.AccessControlPolicy
	for _, p := range s.replica {
		if p.Type == policyType {
			filtered = append(filtered, p)
		}
	}
	return filtered, nil
}

func (s *replicaLagPolicyStore) SearchPolicies(rctx request.CTX, opts model.AccessControlPolicySearch) ([]*model.AccessControlPolicy, int64, error) {
	if opts.Type != model.AccessControlPolicyTypeSystemSetting {
		return s.AccessControlPolicyStore.SearchPolicies(rctx, opts)
	}
	var filtered []*model.AccessControlPolicy
	for _, p := range s.replica {
		if p.Type == opts.Type {
			filtered = append(filtered, p)
		}
	}
	return filtered, int64(len(filtered)), nil
}

func stubStoredPolicyPAP(t *testing.T, th *TestHelper) {
	t.Helper()
	mockACS := &mocks.AccessControlServiceInterface{}
	original := th.App.Srv().Channels().AccessControl
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() {
		th.App.Srv().Channels().AccessControl = original
	})

	mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
		Run(func(args mock.Arguments) {
			rctx := args.Get(0).(request.CTX)
			p := args.Get(1).(*model.AccessControlPolicy)
			_, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, p)
			require.NoError(t, err)
		}).
		Return(func(_ request.CTX, p *model.AccessControlPolicy) *model.AccessControlPolicy { return p }, nil).
		Maybe()

	mockACS.On("GetPolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) *model.AccessControlPolicy {
			p, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
			if err != nil {
				return nil
			}
			return p
		}, func(rctx request.CTX, id string) *model.AppError {
			_, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
			if err != nil {
				return model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, err.Error(), http.StatusNotFound)
			}
			return nil
		}).
		Maybe()

	mockACS.On("DeletePolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) *model.AppError {
			if err := th.App.Srv().Store().AccessControlPolicy().Delete(rctx, id); err != nil {
				return model.NewAppError("DeletePolicy", "app.pap.delete_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
			}
			return nil
		}).
		Maybe()
}

func TestValidateSystemSettingPolicyOnSave(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

	stubStoredPolicyPAP(t, th)
	adminCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})

	t.Run("does not rewrite wildcard action to membership", func(t *testing.T) {
		wildcard := &model.AccessControlPolicy{
			Name:  "Wildcard Setting Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{"*": true}, "*"),
			},
		}
		_, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, wildcard)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "model.access_policy.is_valid.system_setting_key.app_error", appErr.Id)
		appErr.Translate(i18n.T)
		assert.Contains(t, appErr.Message, "*")
	})

	t.Run("enforces global uniqueness per ClientConfig key and rejects resource selectors", func(t *testing.T) {
		first := &model.AccessControlPolicy{
			Name:  "First Mobile Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					`user.attributes.dept == "finance"`,
					map[string]any{
						testSettingKeyBiometrics:    true,
						testSettingKeyScreenCapture: true,
					},
					testSettingKeyBiometrics,
					testSettingKeyScreenCapture,
				),
			},
		}

		savedFirst, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, first)
		require.Nil(t, appErr)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedFirst.ID)
		})

		savedFirst.Rules[0].SetValues(map[string]any{
			testSettingKeyBiometrics:    false,
			testSettingKeyScreenCapture: true,
		})
		updatedFirst, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, savedFirst)
		require.Nil(t, appErr)
		assert.Equal(t, map[string]any{
			testSettingKeyBiometrics:    false,
			testSettingKeyScreenCapture: true,
		}, updatedFirst.Rules[0].Values())

		duplicate := &model.AccessControlPolicy{
			Name:  "Admin Screen Capture Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemAdminRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{testSettingKeyScreenCapture: false}, testSettingKeyScreenCapture),
			},
		}
		_, appErr = th.App.CreateOrUpdateAccessControlPolicy(adminCtx, duplicate)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.system_setting_key_exists.app_error", appErr.Id)
		appErr.Translate(i18n.T)
		assert.Equal(t, "A policy ("+savedFirst.Name+") already configures "+testSettingKeyScreenCapture+".", appErr.Message)

		withResource := &model.AccessControlPolicy{
			ID:    savedFirst.ID,
			Name:  savedFirst.Name,
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					`resource.attributes.classification == "secret"`,
					map[string]any{
						testSettingKeyBiometrics:    false,
						testSettingKeyScreenCapture: true,
					},
					testSettingKeyBiometrics,
					testSettingKeyScreenCapture,
				),
			},
		}
		_, appErr = th.App.CreateOrUpdateAccessControlPolicy(adminCtx, withResource)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.system_setting_resource_attributes", appErr.Id)
	})
}

func TestSystemSettingPolicyUniquenessReadsFromMaster(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(&replicaLagPoliciesStoreWrapper{
		Store:    originalStore,
		policies: &replicaLagPolicyStore{AccessControlPolicyStore: originalStore.AccessControlPolicy()},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	stubStoredPolicyPAP(t, th)
	adminCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})

	newPolicy := func(expr string) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			Name:  "Biometrics " + model.NewId()[:6],
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(expr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}
	}

	first, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, newPolicy(`user.attributes.dept == "a"`))
	require.Nil(t, appErr)
	t.Cleanup(func() {
		_ = originalStore.AccessControlPolicy().Delete(th.Context, first.ID)
	})

	_, appErr = th.App.CreateOrUpdateAccessControlPolicy(adminCtx, newPolicy(`user.attributes.dept == "b"`))
	require.NotNil(t, appErr, "a save right after another must see it even before the replica catches up")
	assert.Equal(t, "app.pap.save_policy.system_setting_key_exists.app_error", appErr.Id)
}

func TestSystemSettingPolicyAttributeMasking(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

	rctx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})

	storedExpr := `user.attributes.Clearance == "TopSecret"`
	maskedExpr := `user.attributes.Clearance == "` + maskedTokenValue + `"`

	t.Run("locks Actions, Metadata values, and Roles when hidden literals are re-injected on multi-setting rule", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Stored TopSecret Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					storedExpr,
					map[string]any{
						testSettingKeyBiometrics:    true,
						testSettingKeyScreenCapture: true,
					},
					testSettingKeyBiometrics,
					testSettingKeyScreenCapture,
				),
			},
		}

		// Masked caller tries to flip biometrics to false, drop screen capture, and retarget Roles to system_admin.
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Renamed TopSecret Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemAdminRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					maskedExpr,
					map[string]any{testSettingKeyBiometrics: false},
					testSettingKeyBiometrics,
				),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()

		mergedHidden, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.Nil(t, mergeErr)
		assert.True(t, mergedHidden)
		assert.Equal(t, []string{model.SystemUserRoleId}, submittedPolicy.Roles)
		require.Len(t, submittedPolicy.Rules, 1)
		assert.Equal(t, storedExpr, submittedPolicy.Rules[0].Expression)
		assert.Equal(t, []string{testSettingKeyBiometrics, testSettingKeyScreenCapture}, submittedPolicy.Rules[0].Actions)
		assert.Equal(t, map[string]any{
			testSettingKeyBiometrics:    true,
			testSettingKeyScreenCapture: true,
		}, submittedPolicy.Rules[0].Values())
		mockACS.AssertExpectations(t)
	})

	t.Run("allows editing Values and Roles when caller holds all attribute values", func(t *testing.T) {
		policyID := model.NewId()
		visibleExpr := `user.attributes.Department == "Finance"`
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Finance Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(visibleExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Finance Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemGuestRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(visibleExpr, map[string]any{testSettingKeyBiometrics: false}, testSettingKeyBiometrics),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, visibleExpr, visibleExpr, mock.Anything).
			Return(visibleExpr, nil).Once()

		mergedHidden, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.Nil(t, mergeErr)
		assert.False(t, mergedHidden)
		assert.Equal(t, []string{model.SystemGuestRoleId}, submittedPolicy.Roles)
		assert.Equal(t, map[string]any{testSettingKeyBiometrics: false}, submittedPolicy.Rules[0].Values())
		mockACS.AssertExpectations(t)
	})

	t.Run("blocks dropping a stored system_setting rule that holds masked values", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Two-Rule Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyScreenCapture: true}, testSettingKeyScreenCapture),
			},
		}
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Two-Rule Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()
		mockACS.On("HasMaskedValuesForCaller", mock.Anything, storedExpr, mock.Anything).
			Return(true, nil).Once()

		_, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.NotNil(t, mergeErr)
		assert.Equal(t, http.StatusForbidden, mergeErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.forbidden", mergeErr.Id)
		mockACS.AssertExpectations(t)
	})

	t.Run("blocks adding a new unpaired rule carrying a masked token and blocks deleting a masked policy", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Protected Setting Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		submittedWithNewMaskedRule := &model.AccessControlPolicy{
			ID:    policyID,
			Name:  "Protected Setting Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyScreenCapture: true}, testSettingKeyScreenCapture),
			},
		}

		mockACS.On("ValidateExpressionValuesForCaller", mock.Anything, maskedExpr, mock.Anything).Return(nil).Twice()
		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()

		_, saveErr := th.App.CreateOrUpdateAccessControlPolicy(rctx, submittedWithNewMaskedRule)
		require.NotNil(t, saveErr)
		assert.Equal(t, http.StatusBadRequest, saveErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.masked_token_in_expression", saveErr.Id)

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("HasMaskedValuesForCaller", mock.Anything, storedExpr, mock.Anything).Return(true, nil).Once()

		delErr := th.App.DeleteAccessControlPolicy(rctx, policyID)
		require.NotNil(t, delErr)
		assert.Equal(t, http.StatusForbidden, delErr.StatusCode)
		assert.Equal(t, "app.pap.delete_policy.masked_values", delErr.Id)
		mockACS.AssertExpectations(t)
	})
}
