// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestSystemSettingPoliciesAPI(t *testing.T) {
	const (
		settingKeyBiometrics    = "MobileEnableBiometrics"
		settingKeyScreenCapture = "MobilePreventScreenCapture"
	)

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
		settingKeyBiometrics:    boolDef,
		settingKeyScreenCapture: boolDef,
	}

	newSettingRule := func(expr string, values map[string]any, actions ...string) model.AccessControlPolicyRule {
		r := model.AccessControlPolicyRule{
			Actions:    actions,
			Expression: expr,
		}
		r.SetValues(values)
		return r
	}

	th := setupMaskingOff(t).InitBasic(t)

	setupMocks := func(t *testing.T) *mocks.AccessControlServiceInterface {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = false
			cfg.FeatureFlags.SystemSettingPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})

		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() {
			th.App.Srv().Channels().AccessControl = nil
			_ = th.App.Srv().InvalidateAllCaches()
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

		mockACS.On("NormalizePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
			Return(func(_ request.CTX, p *model.AccessControlPolicy) *model.AccessControlPolicy { return p }, nil).
			Maybe()

		return mockACS
	}

	t.Run("feature flag, license, and ABAC gating across create, get, delete, and search", func(t *testing.T) {
		_ = setupMocks(t)

		seedPolicy := &model.AccessControlPolicy{
			Name:  "Seeded Scoped Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule("true", map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
			},
		}
		seeded, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), seedPolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, seeded.ID)
		})

		parentPolicy, saveErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Seeded Parent Policy",
			Type:     model.AccessControlPolicyTypeParent,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		})
		require.NoError(t, saveErr)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, parentPolicy.ID)
		})

		assertOmittedFromUnfilteredSearch := func(t *testing.T) {
			t.Helper()
			unfiltered, searchResp, searchErr := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
				Term:  "Seeded",
				Limit: 10,
			})
			require.NoError(t, searchErr)
			CheckOKStatus(t, searchResp)
			require.EqualValues(t, 1, unfiltered.Total)
			require.Len(t, unfiltered.Policies, 1)
			assert.Equal(t, parentPolicy.ID, unfiltered.Policies[0].ID)
		}

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.SystemSettingPolicies = false
		})

		policy := &model.AccessControlPolicy{
			Name:  "Disabled Flag Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule("true", map[string]any{settingKeyScreenCapture: true}, settingKeyScreenCapture),
			},
		}

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), policy)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.access_control_policy.system_setting_policies.feature_disabled")

		_, resp, err = th.SystemAdminClient.GetAccessControlPolicy(context.Background(), seeded.ID)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.access_control_policy.system_setting_policies.feature_disabled")

		resp, err = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), seeded.ID)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.access_control_policy.system_setting_policies.feature_disabled")

		_, resp, err = th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: 10,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.access_control_policy.system_setting_policies.feature_disabled")
		assertOmittedFromUnfilteredSearch(t)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.SystemSettingPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(false)
		})

		_, resp, err = th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: 10,
		})
		require.Error(t, err)
		assert.Equal(t, http.StatusNotAcceptable, resp.StatusCode)
		assertOmittedFromUnfilteredSearch(t)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)))

		_, resp, err = th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: 10,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		assertOmittedFromUnfilteredSearch(t)
	})

	t.Run("search and get normalize attribute IDs and mask non-held values", func(t *testing.T) {
		mockACS := setupMocks(t)
		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = true
		})
		t.Cleanup(func() {
			updateTestFeatureFlags(t, th, func(cfg *model.Config) {
				cfg.FeatureFlags.AttributeValueMasking = false
			})
		})

		group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
		require.Nil(t, appErr)
		field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "dept_" + model.NewId()[:8],
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}, false, "")
		require.Nil(t, appErr)

		rawExpr := "user.id_" + group.ID + ".id_" + field.ID + ` == "Secret"`
		normalizedExpr := "user.attributes." + field.Name + ` == "Secret"`
		maskedExpr := "user.attributes." + field.Name + ` == "--------"`

		stored, saveErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Masked Biometrics Policy",
			Type:     model.AccessControlPolicyTypeSystemSetting,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Roles:    []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule(rawExpr, map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
			},
		})
		require.NoError(t, saveErr)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, stored.ID)
		})

		*mockACS = *newMockAccessControlService()
		mockACS.On("NormalizePolicy", mock.Anything, mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.ID == stored.ID && len(p.Rules) == 1 && p.Rules[0].Expression == rawExpr
		})).Return(func(_ request.CTX, p *model.AccessControlPolicy) *model.AccessControlPolicy {
			clone := *p
			clone.Rules = []model.AccessControlPolicyRule{
				newSettingRule(normalizedExpr, p.Rules[0].Values(), p.Rules[0].Actions...),
			}
			return &clone
		}, nil).Once()
		mockACS.On("MaskExpressionForCaller", mock.Anything, normalizedExpr, mock.Anything).
			Return(maskedExpr, true, nil).Twice()
		mockACS.On("GetPolicy", mock.Anything, stored.ID).Return(&model.AccessControlPolicy{
			ID:      stored.ID,
			Name:    stored.Name,
			Type:    stored.Type,
			Version: stored.Version,
			Roles:   stored.Roles,
			Rules: []model.AccessControlPolicyRule{
				newSettingRule(normalizedExpr, stored.Rules[0].Values(), stored.Rules[0].Actions...),
			},
		}, nil).Once()

		found, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Term:  "Masked Biometrics",
			Limit: 10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, found.Policies, 1)
		assert.Equal(t, maskedExpr, found.Policies[0].Rules[0].Expression)

		got, resp, err := th.SystemAdminClient.GetAccessControlPolicy(context.Background(), stored.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, got.Rules, 1)
		assert.Equal(t, maskedExpr, got.Rules[0].Expression)
		mockACS.AssertExpectations(t)
	})

	t.Run("only system admins can create, get, delete, or search system_setting policies", func(t *testing.T) {
		_ = setupMocks(t)

		seeded, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			Name:  "Admin Only Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule("true", map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
			},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, seeded.ID)
		})

		attempt := &model.AccessControlPolicy{
			Name:  "Non-Admin Attempt",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule("true", map[string]any{settingKeyScreenCapture: true}, settingKeyScreenCapture),
			},
		}

		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)
		privateChannel := th.CreatePrivateChannel(t)
		t.Cleanup(func() {
			_ = th.App.PermanentDeleteChannel(th.Context, privateChannel)
		})
		th.AddUserToChannel(t, th.BasicUser2, privateChannel)
		_, updChErr := th.App.UpdateChannelMemberRoles(th.Context, privateChannel.Id, th.BasicUser2.Id, model.ChannelUserRoleId+" "+model.ChannelAdminRoleId)
		require.Nil(t, updChErr)
		_, updTeamErr := th.App.UpdateTeamMemberRoles(th.Context, th.BasicTeam.Id, th.BasicUser2.Id, model.TeamUserRoleId+" "+model.TeamAdminRoleId)
		require.Nil(t, updTeamErr)

		delegatedAdminClient := th.CreateClient()
		_, _, loginErr := delegatedAdminClient.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
		require.NoError(t, loginErr)

		for _, client := range []*model.Client4{th.Client, delegatedAdminClient} {
			_, resp, err = client.CreateAccessControlPolicy(context.Background(), attempt)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			_, resp, err = client.GetAccessControlPolicy(context.Background(), seeded.ID)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			resp, err = client.DeleteAccessControlPolicy(context.Background(), seeded.ID)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			_, resp, err = client.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
				Type:  model.AccessControlPolicyTypeSystemSetting,
				Limit: 10,
			})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		}

		teamScoped, resp, err := delegatedAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			TeamID: th.BasicTeam.Id,
			Type:   model.AccessControlPolicyTypeSystemSetting,
			Limit:  10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Empty(t, teamScoped.Policies)
		assert.Zero(t, teamScoped.Total)
	})

	t.Run("CRUD, global setting uniqueness, and resource selector rejection over HTTP", func(t *testing.T) {
		_ = setupMocks(t)

		created, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			Name:  "Mobile Biometrics Override",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule(`user.attributes.dept == "finance"`, map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
			},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, created.ID)
		})

		found, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Actions: []string{settingKeyBiometrics},
			Limit:   10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 1, found.Total)
		require.Len(t, found.Policies, 1)
		assert.Equal(t, created.ID, found.Policies[0].ID)
		assert.Equal(t, map[string]any{settingKeyBiometrics: true}, found.Policies[0].Rules[0].Values())

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			Name:  "Duplicate Biometrics Override",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemAdminRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule("true", map[string]any{settingKeyBiometrics: false}, settingKeyBiometrics),
			},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.pap.save_policy.system_setting_key_exists.app_error")

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			ID:    created.ID,
			Name:  created.Name,
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule(`resource.attributes.region == "us"`, map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
			},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.pap.save_policy.system_setting_resource_attributes")

		created.Rules[0].SetValues(map[string]any{settingKeyBiometrics: false})
		updated, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), created)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Equal(t, map[string]any{settingKeyBiometrics: false}, updated.Rules[0].Values())

		resp, err = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), created.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}
