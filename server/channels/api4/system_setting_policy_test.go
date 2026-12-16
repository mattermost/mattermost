// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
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

	wireDefaultStoreMocks := func(th *TestHelper, mockACS *mocks.AccessControlServiceInterface) {
		mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
			Return(func(rctx request.CTX, p *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
				saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, p)
				if err != nil {
					if appErr, ok := errors.AsType[*model.AppError](err); ok {
						return nil, appErr
					}
					return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
				}
				return saved, nil
			}).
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
	}

	setupServer := func(t *testing.T, customize func(th *TestHelper, mockACS *mocks.AccessControlServiceInterface)) (*TestHelper, *mocks.AccessControlServiceInterface) {
		t.Helper()
		th := setupMaskingOff(t)
		mockACS := newMockAccessControlService()
		ungovernedChannelAccess(mockACS)
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything).Return().Maybe()
		th.App.Srv().Channels().AccessControl = mockACS
		th.InitBasic(t)

		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		if customize != nil {
			customize(th, mockACS)
		} else {
			wireDefaultStoreMocks(th, mockACS)
			mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).
				Return(false, nil).Maybe()
		}
		mockACS.On("SystemSettingPolicyRolesForFields", mock.Anything, mock.Anything).
			Return([]string(nil), nil).Maybe()
		mockACS.On("HasSystemSettingPolicyForSessionAttributes", mock.Anything, mock.Anything).
			Return(false, nil).Maybe()

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = false
			cfg.FeatureFlags.SystemSettingPolicies = true
			cfg.FeatureFlags.SessionAttributes = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})

		return th, mockACS
	}

	t.Run("feature flag gating across create, search, get, and delete", func(t *testing.T) {
		th, _ := setupServer(t, nil)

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

		unfilteredEnabled, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term:  "Seeded",
			Limit: 10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 2, unfilteredEnabled.Total)
		require.Len(t, unfilteredEnabled.Policies, 2)

		// Seed additional interleaved parent and system_setting policies so paginated
		// unfiltered search exercises SQL-level exclusion across multiple pages.
		pagePrefix := "SeededPage_" + model.NewId()[:8] + "_"
		idBase := model.NewId()[:25]
		var expectedParentPageIDs []string
		for i, suffix := range []string{"1", "2", "3", "4", "5", "6"} {
			id := idBase + suffix
			isSystemSetting := i%2 == 0
			var toSave *model.AccessControlPolicy
			if isSystemSetting {
				toSave = &model.AccessControlPolicy{
					ID:       id,
					Name:     pagePrefix + suffix,
					Type:     model.AccessControlPolicyTypeSystemSetting,
					Version:  model.AccessControlPolicyVersionV0_6,
					Revision: 1,
					Roles:    []string{model.SystemUserRoleId},
					Rules: []model.AccessControlPolicyRule{
						newSettingRule("true", map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
					},
				}
			} else {
				expectedParentPageIDs = append(expectedParentPageIDs, id)
				toSave = &model.AccessControlPolicy{
					ID:       id,
					Name:     pagePrefix + suffix,
					Type:     model.AccessControlPolicyTypeParent,
					Version:  model.AccessControlPolicyVersionV0_3,
					Revision: 1,
					Rules: []model.AccessControlPolicyRule{{
						Actions:    []string{model.AccessControlPolicyActionMembership},
						Expression: "true",
					}},
				}
			}
			_, extraErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, toSave)
			require.NoError(t, extraErr)
			t.Cleanup(func() {
				_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, id)
			})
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

		_, resp, err = th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: 10,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.access_control_policy.system_setting_policies.feature_disabled")

		unfilteredDisabled, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term:  "Seeded",
			Limit: 10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 4, unfilteredDisabled.Total)
		require.Len(t, unfilteredDisabled.Policies, 4)

		page1, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term:  pagePrefix,
			Limit: 2,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 3, page1.Total)
		require.Len(t, page1.Policies, 2)
		assert.Equal(t, expectedParentPageIDs[0], page1.Policies[0].ID)
		assert.Equal(t, expectedParentPageIDs[1], page1.Policies[1].ID)

		page2, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term:   pagePrefix,
			Cursor: model.AccessControlPolicyCursor{ID: page1.Policies[len(page1.Policies)-1].ID},
			Limit:  2,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.EqualValues(t, 3, page2.Total)
		require.Len(t, page2.Policies, 1)
		assert.Equal(t, expectedParentPageIDs[2], page2.Policies[0].ID)

		// Matching PermissionPolicies, sysadmins can still inspect or delete an existing policy by ID during flag rollback.
		got, resp, err := th.SystemAdminClient.GetAccessControlPolicy(context.Background(), seeded.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Equal(t, seeded.ID, got.ID)

		resp, err = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), seeded.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("search and get normalize attribute IDs and mask non-held values", func(t *testing.T) {
		var storedID string
		var rawExpr, normalizedExpr string
		maskedExpr := ""
		th, mockACS := setupServer(t, func(th *TestHelper, mockACS *mocks.AccessControlServiceInterface) {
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

			rawExpr = "user.id_" + group.ID + ".id_" + field.ID + ` == "Secret"`
			normalizedExpr = "user.attributes." + field.Name + ` == "Secret"`
			maskedExpr = "user.attributes." + field.Name + ` == "--------"`

			stored, saveErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
				ID:       model.NewId(),
				Name:     "Masked Biometrics Policy",
				Type:     model.AccessControlPolicyTypeSystemSetting,
				Version:  model.AccessControlPolicyVersionV0_6,
				Revision: 1,
				Roles:    []string{model.SystemUserRoleId},
				Rules: []model.AccessControlPolicyRule{
					newSettingRule(rawExpr, map[string]any{settingKeyBiometrics: true}, settingKeyBiometrics),
				},
			})
			require.NoError(t, saveErr)
			storedID = stored.ID
			t.Cleanup(func() {
				_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, stored.ID)
			})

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
		})

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = true
		})

		found, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Term:  "Masked Biometrics",
			Limit: 10,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, found.Policies, 1)
		assert.Equal(t, maskedExpr, found.Policies[0].Rules[0].Expression)

		got, resp, err := th.SystemAdminClient.GetAccessControlPolicy(context.Background(), storedID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, got.Rules, 1)
		assert.Equal(t, maskedExpr, got.Rules[0].Expression)
		mockACS.AssertExpectations(t)
	})

	t.Run("only system admins can create, get, delete, or search system_setting policies", func(t *testing.T) {
		th, _ := setupServer(t, nil)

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

	t.Run("CRUD and PAP rejection pass-through over HTTP", func(t *testing.T) {
		th, _ := setupServer(t, nil)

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
		assert.Equal(t, model.AccessControlPolicyVersionV0_6, created.Version)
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

		created.Rules[0].SetValues(map[string]any{settingKeyBiometrics: false})
		updated, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), created)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Equal(t, map[string]any{settingKeyBiometrics: false}, updated.Rules[0].Values())

		resp, err = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), created.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		thReject, mockRejectACS := setupServer(t, func(_ *TestHelper, mockACS *mocks.AccessControlServiceInterface) {
			mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
				Return(nil, model.NewAppError(
					"SavePolicy",
					"app.pap.save_policy.system_setting_key_exists.app_error",
					map[string]any{"Key": settingKeyBiometrics, "PolicyName": created.Name},
					"",
					http.StatusBadRequest,
				)).Once()
		})

		_, resp, err = thReject.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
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
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "A policy ("+created.Name+") already configures "+settingKeyBiometrics+".", appErr.Message)
		mockRejectACS.AssertExpectations(t)
	})

	t.Run("GET /config/client and WebSocket config_changed overrides, session attributes, and error fallback", func(t *testing.T) {
		var forceEvalError atomic.Bool
		th, _ := setupServer(t, func(th *TestHelper, mockACS *mocks.AccessControlServiceInterface) {
			wireDefaultStoreMocks(th, mockACS)

			group, appErr := th.App.GetPropertyGroup(th.Context, model.SessionAttributesPropertyGroupName)
			require.Nil(t, appErr)
			fields, appErr := th.App.SearchPropertyFields(th.Context, group.ID, model.PropertyFieldSearchOpts{PerPage: 100})
			require.Nil(t, appErr)
			for _, f := range fields {
				if f.Name == model.SessionAttributesPropertyFieldHardwareID {
					if f.Attrs == nil {
						f.Attrs = model.StringInterface{}
					}
					f.Attrs["enabled"] = true
					_, _, updAppErr := th.App.UpdatePropertyFields(th.Context, group.ID, []*model.PropertyField{f}, true, "")
					require.Nil(t, updAppErr)
					break
				}
			}

			storedPolicies := func(rctx request.CTX) []*model.AccessControlPolicy {
				policies, _, searchErr := th.App.Srv().Store().AccessControlPolicy().SearchPolicies(
					store.RequestContextWithMaster(rctx),
					model.AccessControlPolicySearch{
						Type:  model.AccessControlPolicyTypeSystemSetting,
						Limit: 100,
					},
				)
				require.NoError(t, searchErr)
				return policies
			}

			mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).
				Return(func(rctx request.CTX, role string, isBot bool) (bool, *model.AppError) {
					if isBot {
						return false, nil
					}
					return len(storedPolicies(rctx)) > 0 && (role == model.SystemUserRoleId || role == model.SystemAdminRoleId), nil
				}).Maybe()

			mockACS.On("SystemSettingPolicyRolesForFields", mock.Anything, mock.Anything).
				Return(func(rctx request.CTX, fieldIDs []string) ([]string, *model.AppError) {
					if fieldIDs != nil && len(fieldIDs) == 0 {
						return nil, nil
					}
					if len(storedPolicies(rctx)) == 0 {
						return nil, nil
					}
					return []string{model.SystemUserRoleId}, nil
				}).Maybe()

			mockACS.On("HasSystemSettingPolicyForSessionAttributes", mock.Anything, mock.Anything).
				Return(func(rctx request.CTX, attrNames []string) (bool, *model.AppError) {
					for _, p := range storedPolicies(rctx) {
						for _, r := range p.Rules {
							for _, attr := range attrNames {
								if strings.Contains(r.Expression, "user.session."+attr) {
									return true, nil
								}
							}
						}
					}
					return false, nil
				}).Maybe()

			mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).
				Return(func(rctx request.CTX, sub model.Subject) (map[string]string, *model.AppError) {
					if forceEvalError.Load() {
						return nil, model.NewAppError("EvaluateSystemSettingPolicies", "app.pdp.access_evaluation.system_setting_policy.app_error", nil, "pdp error", http.StatusInternalServerError)
					}
					policies := storedPolicies(rctx)
					if len(policies) == 0 {
						return map[string]string{}, nil
					}
					if sub.ID == th.BasicUser.Id || sub.Session[model.SessionAttributesPropertyFieldHardwareID] == "mdm-device-1" {
						overrides := map[string]string{}
						for _, p := range policies {
							for _, r := range p.Rules {
								for _, key := range r.Actions {
									def, ok := model.LookupSystemSettingDefinition(key)
									if !ok {
										continue
									}
									formatted, fmtErr := def.FormatClientValue(r.Values()[key])
									if fmtErr == nil {
										overrides[key] = formatted
									}
								}
							}
						}
						return overrides, nil
					}
					return map[string]string{}, nil
				}).Maybe()
		})

		client2 := th.CreateClient()
		_, _, err := client2.Login(context.Background(), th.BasicUser2.Email, th.BasicUser2.Password)
		require.NoError(t, err)

		wsUser1, err := th.CreateWebSocketClient()
		require.NoError(t, err)
		defer wsUser1.Close()
		wsUser1.Listen()

		wsUser2, err := th.CreateWebSocketClientWithClient(client2)
		require.NoError(t, err)
		defer wsUser2.Close()
		wsUser2.Listen()

		baseBiometrics := th.App.Srv().Platform().ClientConfigWithComputed()[settingKeyBiometrics]

		created, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			Name:  "Mobile Biometrics Live Override",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSettingRule(
					`user.attributes.dept == "finance" || user.session.hardware_id == "mdm-device-1"`,
					map[string]any{settingKeyBiometrics: true},
					settingKeyBiometrics,
				),
			},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		t.Cleanup(func() {
			_, _ = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), created.ID)
		})

		waitForBiometrics := func(ws *model.WebSocketClient, expected string) {
			t.Helper()
			deadline := time.After(5 * time.Second)
			for {
				select {
				case ev := <-ws.EventChannel:
					require.NotEqual(t, model.WebsocketEventPermissionPolicyUpdated, ev.EventType(), "saving system_setting policy must not emit permission_policy_updated")
					if ev.EventType() != model.WebsocketEventConfigChanged {
						continue
					}
					config, ok := ev.GetData()["config"].(map[string]any)
					require.True(t, ok, "expected a config map on config_changed")
					assert.NotEmpty(t, config["SiteName"], "config_changed must carry the whole client config")
					got, _ := config[settingKeyBiometrics].(string)
					if got == expected {
						return
					}
				case <-deadline:
					t.Fatalf("timed out waiting for config_changed with %s=%q", settingKeyBiometrics, expected)
				}
			}
		}

		biometrics := func(client *model.Client4) string {
			t.Helper()
			config, cfgResp, cfgErr := client.GetClientConfig(context.Background(), "")
			require.NoError(t, cfgErr)
			CheckOKStatus(t, cfgResp)
			require.NotEmpty(t, config["SiteName"])
			return config[settingKeyBiometrics]
		}

		waitForBiometrics(wsUser1, "true")
		waitForBiometrics(wsUser2, baseBiometrics)

		assert.Equal(t, "true", biometrics(th.Client))
		assert.Equal(t, baseBiometrics, biometrics(client2))
		unauthCfg, unauthResp, unauthErr := th.CreateClient().GetClientConfig(context.Background(), "")
		require.NoError(t, unauthErr)
		CheckOKStatus(t, unauthResp)
		assert.Equal(t, baseBiometrics, unauthCfg[settingKeyBiometrics], "unauthenticated config must not evaluate session overrides")
		assert.Empty(t, unauthCfg["EnableDeveloper"], "unauthenticated config returns limited client config")

		// PDP error falls back to serving the base config rather than failing client bootstrap.
		forceEvalError.Store(true)
		assert.Equal(t, baseBiometrics, biometrics(th.Client))
		forceEvalError.Store(false)

		const desktopUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_12_6) AppleWebKit/537.36 (KHTML, like Gecko) Mattermost/3.7.1 Chrome/56.0.2924.87 Electron/1.6.11 Safari/537.36"
		headerBytes, err := json.Marshal(map[string]any{model.SessionAttributesPropertyFieldHardwareID: "mdm-device-1"})
		require.NoError(t, err)
		client2.HTTPHeader = map[string]string{
			"User-Agent": desktopUserAgent,
			model.SessionAttributeHeaderClientAttributes: base64.StdEncoding.EncodeToString(headerBytes),
		}
		assert.Equal(t, "true", biometrics(client2))
		waitForBiometrics(wsUser2, "true")

		resp, err = th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), created.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		waitForBiometrics(wsUser1, baseBiometrics)
		waitForBiometrics(wsUser2, baseBiometrics)

		assert.Equal(t, baseBiometrics, biometrics(th.Client))
	})
}
