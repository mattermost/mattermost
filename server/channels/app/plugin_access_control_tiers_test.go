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
	"github.com/mattermost/mattermost/server/public/shared/request"

	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

type pluginAccessControlTierCase struct {
	name string
	// nilService leaves Channels.AccessControl nil.
	nilService bool
	flag       bool
	// sku is the license SKU; empty means no license.
	sku string
	// abacEnabled sets AccessControlSettings.EnableAttributeBasedAccessControl.
	abacEnabled         bool
	wantPolicies        bool
	wantConditions      bool
	wantAutocompleteErr bool
}

var pluginAccessControlTierCases = []pluginAccessControlTierCase{
	{name: "nil service", nilService: true, flag: true, sku: model.LicenseShortSkuEnterpriseAdvanced, abacEnabled: true},
	{name: "flag on, unlicensed", flag: true, wantPolicies: true, wantAutocompleteErr: true},
	{name: "flag on, EA with ABAC", flag: true, sku: model.LicenseShortSkuEnterpriseAdvanced, abacEnabled: true, wantPolicies: true, wantConditions: true},
	{name: "flag on, EA with ABAC off", flag: true, sku: model.LicenseShortSkuEnterpriseAdvanced, wantPolicies: true, wantAutocompleteErr: true},
	{name: "flag on, Professional with ABAC on", flag: true, sku: model.LicenseShortSkuProfessional, abacEnabled: true, wantPolicies: true, wantAutocompleteErr: true},
	{name: "flag off, EA with ABAC", sku: model.LicenseShortSkuEnterpriseAdvanced, abacEnabled: true, wantPolicies: true, wantConditions: true},
	{name: "flag off, no license"},
	{name: "flag off, Professional with ABAC on", sku: model.LicenseShortSkuProfessional, abacEnabled: true},
	{name: "flag off, EA with ABAC off", sku: model.LicenseShortSkuEnterpriseAdvanced},
}

// applyPluginAccessControlTierCase puts th in the license, ABAC and service
// state tc describes. The feature flag is fixed at server start, so th must
// already match tc.flag.
func applyPluginAccessControlTierCase(t *testing.T, th *TestHelper, tc pluginAccessControlTierCase) *mocks.AccessControlServiceInterface {
	t.Helper()
	require.Equal(t, tc.flag, th.App.Config().FeatureFlags.PluginAccessControlAllTiers)

	if tc.sku == "" {
		th.App.Srv().SetLicense(nil)
	} else {
		require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(tc.sku)))
	}
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = tc.abacEnabled
	})

	original := th.App.Srv().ch.AccessControl
	t.Cleanup(func() {
		th.App.Srv().ch.AccessControl = original
		th.App.Srv().SetLicense(nil)
	})
	if tc.nilService {
		th.App.Srv().ch.AccessControl = nil
		return nil
	}
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	return mockACS
}

func setupPluginAccessControlTierHelpers(t *testing.T) (flagOn, flagOff *TestHelper) {
	t.Helper()
	flagOn = SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAccessControlAllTiers = true
	}).InitBasic(t)
	flagOff = setupPluginAccessControlFlagOff(t)
	return flagOn, flagOff
}

func TestPluginAccessControlAvailable(t *testing.T) {
	flagOn, flagOff := setupPluginAccessControlTierHelpers(t)

	for _, tc := range pluginAccessControlTierCases {
		t.Run(tc.name, func(t *testing.T) {
			th := flagOff
			if tc.flag {
				th = flagOn
			}
			applyPluginAccessControlTierCase(t, th, tc)

			assert.Equal(t, tc.wantPolicies, th.App.pluginAccessControlAvailable())
			assert.Equal(t, tc.wantConditions, th.App.pluginAccessControlConditionsAvailable())
		})
	}
}

func TestGetPluginAccessControlCapabilities(t *testing.T) {
	flagOn, flagOff := setupPluginAccessControlTierHelpers(t)

	for _, tc := range pluginAccessControlTierCases {
		t.Run(tc.name, func(t *testing.T) {
			th := flagOff
			if tc.flag {
				th = flagOn
			}
			mockACS := applyPluginAccessControlTierCase(t, th, tc)

			caps := th.App.GetPluginAccessControlCapabilities()
			assert.Equal(t, &model.PluginAccessControlCapabilities{
				PoliciesAvailable:   tc.wantPolicies,
				ConditionsAvailable: tc.wantConditions,
			}, caps)
			if mockACS != nil {
				// Capabilities come from the two helpers; no enterprise call.
				assert.Empty(t, mockACS.Calls)
			}

			api := th.SetupPluginAPIWithPluginContext(t)
			assert.Equal(t, caps, api.GetAccessControlCapabilities())
		})
	}
}

// TestPluginAccessControlFlagOnUnlicensed pins that with the flag on, an
// unlicensed server hands plugin policy calls to the enterprise service.
func TestPluginAccessControlFlagOnUnlicensed(t *testing.T) {
	flagOn, _ := setupPluginAccessControlTierHelpers(t)
	th := flagOn
	userID := th.BasicUser.Id
	unlicensed := pluginAccessControlTierCase{name: "unlicensed", flag: true}

	t.Run("evaluation calls the service instead of the existence fallback", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)

		tests := []struct {
			name     string
			decision model.AccessDecision
			saveRow  bool
			wantAllow,
			wantNoPolicy bool
		}{
			// A stored row would make the fallback return evaluation_unavailable.
			{"allow with a stored row", model.AccessDecision{Decision: true}, true, true, false},
			{"deny with a stored row", model.AccessDecision{Decision: false}, true, false, false},
			{"no_policy", model.NewNoPolicyAccessDecision(), false, true, true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resourceID := model.NewId()
				if tc.saveRow {
					savePluginPolicyRow(t, th, validPluginPolicy(resourceID))
				}
				mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
					return req.Resource.ID == resourceID && req.Subject.ID == userID
				})).Return(tc.decision, nil).Once()

				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, testAgentResourceType, resourceID, testAgentAction)
				require.Nil(t, appErr)
				assert.Equal(t, tc.wantAllow, decision.Decision)
				assert.Equal(t, tc.wantNoPolicy, decision.IsNoPolicy())
			})
		}
		mockACS.AssertExpectations(t)
	})

	t.Run("evaluator error with a stored row still fails closed", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)
		resourceID := model.NewId()
		savePluginPolicyRow(t, th, validPluginPolicy(resourceID))
		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "boom", http.StatusInternalServerError)).Once()

		decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, testAgentResourceType, resourceID, testAgentAction)
		require.Nil(t, decision)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)
		assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("access evaluations call the service", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)
		resourceID := model.NewId()
		savePluginPolicyRow(t, th, validPluginPolicy(resourceID))
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == resourceID
		})).Return(model.AccessDecision{Decision: true}, nil).Once()

		resp, err := th.App.EvaluatePluginAccessEvaluations(th.Context, testAgentsPluginID, &model.AccessEvaluationsRequest{
			Subject:     model.AccessSubject{Type: model.AccessSubjectTypeUser, ID: userID},
			Resource:    &model.AccessResource{Type: testAgentResourceType, ID: resourceID},
			Evaluations: []model.AccessEvaluationItem{{Action: &model.AccessAction{Name: testAgentAction}}},
		})
		require.NoError(t, err)
		require.Len(t, resp.Evaluations, 1)
		assert.True(t, resp.Evaluations[0].Decision)
		mockACS.AssertExpectations(t)
	})

	t.Run("save calls SavePolicy", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)
		adminID := th.SystemAdminUser.Id
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = false
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.FeatureFlags.AttributeValueMasking = true
			})
		})

		p := validPluginPolicy(model.NewId())
		p.Rules[0].Expression = `user.id == "` + userID + `"`
		mockACS.On("SavePolicy", mock.MatchedBy(func(c request.CTX) bool {
			return c.Session() != nil && c.Session().UserId == adminID
		}), mock.Anything).Return(p, nil).Once()

		saved, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, adminID, p)
		require.Nil(t, appErr)
		assert.Equal(t, p.ID, saved.ID)
		mockACS.AssertNotCalled(t, "GetPolicy", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})
}

// TestSavePluginAccessControlPolicyExistenceProbe pins that the create-vs-update
// probe reads the store on both flag states and never asks the service, whose
// unlicensed GetPolicy answers a missing row with a license error.
func TestSavePluginAccessControlPolicyExistenceProbe(t *testing.T) {
	flagOn, flagOff := setupPluginAccessControlTierHelpers(t)

	tests := []struct {
		name       string
		flag       bool
		sku        string
		plant      func(id string) *model.AccessControlPolicy
		getErr     error
		wantSave   bool
		wantErrID  string
		wantStatus int
	}{
		{name: "flag on unlicensed, new policy", flag: true, wantSave: true},
		{name: "flag on unlicensed, own-type row", flag: true, plant: validPluginPolicy, wantSave: true},
		{name: "flag on unlicensed, foreign-type row", flag: true, plant: validForeignTypePolicy, wantErrID: "app.access_control.plugin.type_conflict.app_error", wantStatus: http.StatusBadRequest},
		{name: "flag on unlicensed, store error", flag: true, getErr: errors.New("db down"), wantErrID: "app.pap.get_policy.app_error", wantStatus: http.StatusInternalServerError},
		{name: "flag off EA with ABAC, new policy", sku: model.LicenseShortSkuEnterpriseAdvanced, wantSave: true},
		{name: "flag off EA with ABAC, foreign-type row", sku: model.LicenseShortSkuEnterpriseAdvanced, plant: validForeignTypePolicy, wantErrID: "app.access_control.plugin.type_conflict.app_error", wantStatus: http.StatusBadRequest},
		{name: "flag off EA with ABAC, store error", sku: model.LicenseShortSkuEnterpriseAdvanced, getErr: errors.New("db down"), wantErrID: "app.pap.get_policy.app_error", wantStatus: http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := flagOff
			if tc.flag {
				th = flagOn
			}
			mockACS := applyPluginAccessControlTierCase(t, th, pluginAccessControlTierCase{
				name: tc.name, flag: tc.flag, sku: tc.sku, abacEnabled: tc.sku != "",
			})
			adminID := th.SystemAdminUser.Id
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.FeatureFlags.AttributeValueMasking = false
			})
			t.Cleanup(func() {
				th.App.UpdateConfig(func(cfg *model.Config) {
					cfg.FeatureFlags.AttributeValueMasking = true
				})
			})

			p := validPluginPolicy(model.NewId())
			p.Rules[0].Expression = `user.id == "` + th.BasicUser.Id + `"`
			if tc.plant != nil {
				savePluginPolicyRow(t, th, tc.plant(p.ID))
			}
			if tc.getErr != nil {
				spyOnPolicyStore(t, th).getErr = tc.getErr
			}
			if tc.wantSave {
				mockACS.On("SavePolicy", mock.Anything, mock.Anything).Return(p, nil).Once()
			}

			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, adminID, p)
			if tc.wantSave {
				require.Nil(t, appErr)
			} else {
				require.NotNil(t, appErr)
				assert.Equal(t, tc.wantErrID, appErr.Id)
				assert.Equal(t, tc.wantStatus, appErr.StatusCode)
				mockACS.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
			}
			mockACS.AssertNotCalled(t, "GetPolicy", mock.Anything, mock.Anything)
			mockACS.AssertExpectations(t)
		})
	}
}

func TestGetPluginAccessControlFieldsAutocompleteTiers(t *testing.T) {
	flagOn, flagOff := setupPluginAccessControlTierHelpers(t)

	for _, tc := range pluginAccessControlTierCases {
		if tc.nilService {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			th := flagOff
			if tc.flag {
				th = flagOn
			}
			applyPluginAccessControlTierCase(t, th, tc)

			fields, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, th.BasicUser.Id, "", 10)
			if tc.wantAutocompleteErr {
				require.NotNil(t, appErr)
				assert.Equal(t, "app.access_control.plugin.conditions_unavailable.app_error", appErr.Id)
				assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
				assert.Nil(t, fields)
				return
			}
			require.Nil(t, appErr)
			assert.NotEmpty(t, fields)
		})
	}

	t.Run("invalid acting user is rejected before availability", func(t *testing.T) {
		applyPluginAccessControlTierCase(t, flagOn, pluginAccessControlTierCase{name: "unlicensed", flag: true})
		_, appErr := flagOn.App.GetPluginAccessControlFieldsAutocomplete(flagOn.Context, testAgentsPluginID, model.NewId(), "", 10)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)
	})
}

// TestPluginAccessControlFlagOffUnlicensed pins the pre-flag fallbacks: with
// the flag off and no license the enterprise service is never asked to decide
// or store anything.
func TestPluginAccessControlFlagOffUnlicensed(t *testing.T) {
	th := setupPluginAccessControlFlagOff(t)
	userID := th.BasicUser.Id
	unlicensed := pluginAccessControlTierCase{name: "unlicensed"}

	t.Run("gated evaluation is 503 and ungated is no_policy", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)
		gatedID := model.NewId()
		savePluginPolicyRow(t, th, validPluginPolicy(gatedID))

		decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, testAgentResourceType, gatedID, testAgentAction)
		require.Nil(t, decision)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
		assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)

		decision, appErr = th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, testAgentResourceType, model.NewId(), testAgentAction)
		require.Nil(t, appErr)
		assert.True(t, decision.IsNoPolicy())

		mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
	})

	t.Run("get reads the stored policy and delete removes the row without the service", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, th, unlicensed)
		mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Once()
		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)

		got, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, p.ID)
		require.Nil(t, appErr)
		assert.Equal(t, p.ID, got.ID)

		appErr = th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, userID, testAgentResourceType, p.ID)
		require.Nil(t, appErr)
		_, appErr = th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, p.ID)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

		mockACS.AssertNotCalled(t, "GetPolicy", mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "DeletePolicy", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})
}

// pluginAccessControlGatedOps are the operations that proxy straight to the
// enterprise service and so must be gated on pluginAccessControlAvailable.
func pluginAccessControlGatedOps(th *TestHelper) []struct {
	name string
	// expect registers the one service call the operation must make.
	expect func(m *mocks.AccessControlServiceInterface)
	call   func() *model.AppError
} {
	actingUserID := th.SystemAdminUser.Id
	expression := `user.id == "` + th.BasicUser.Id + `"`
	policy := validPluginPolicy(model.NewId())
	policy.Rules[0].Expression = expression

	return []struct {
		name   string
		expect func(m *mocks.AccessControlServiceInterface)
		call   func() *model.AppError
	}{
		{
			name: "save",
			expect: func(m *mocks.AccessControlServiceInterface) {
				m.On("SavePolicy", mock.Anything, mock.Anything).Return(policy, nil).Once()
			},
			call: func() *model.AppError {
				_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, policy)
				return appErr
			},
		},
		{
			name: "check expression",
			expect: func(m *mocks.AccessControlServiceInterface) {
				m.On("CheckExpression", mock.Anything, expression).Return([]model.CELExpressionError{}, nil).Once()
			},
			call: func() *model.AppError {
				_, appErr := th.App.CheckPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, testAgentResourceType, expression)
				return appErr
			},
		},
		{
			name: "check expression for search",
			expect: func(m *mocks.AccessControlServiceInterface) {
				m.On("CheckMembershipExpression", mock.Anything, expression).Return([]model.CELExpressionError{}, nil).Once()
			},
			call: func() *model.AppError {
				_, err := th.App.CheckPluginAccessControlExpressionForSearch(th.Context, testAgentsPluginID, actingUserID, testAgentResourceType, expression)
				return model.AsAppError(err)
			},
		},
		{
			name: "query users",
			expect: func(m *mocks.AccessControlServiceInterface) {
				m.On("QueryUsersForExpression", mock.Anything, expression, mock.Anything).Return([]*model.User{th.BasicUser}, int64(1), nil).Once()
			},
			call: func() *model.AppError {
				_, appErr := th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, testAgentResourceType, expression, "", "", 10)
				return appErr
			},
		},
		{
			name: "visual AST",
			expect: func(m *mocks.AccessControlServiceInterface) {
				m.On("ExpressionToVisualAST", mock.Anything, expression).Return(&model.VisualExpression{}, nil).Once()
			},
			call: func() *model.AppError {
				_, appErr := th.App.GetPluginAccessControlVisualAST(th.Context, testAgentsPluginID, actingUserID, testAgentResourceType, expression)
				return appErr
			},
		},
	}
}

// TestPluginAccessControlGatesServiceProxies pins that the operations calling
// the enterprise service directly answer 501 when plugin access control is
// unavailable, without reaching the service, and call through otherwise.
func TestPluginAccessControlGatesServiceProxies(t *testing.T) {
	flagOn, flagOff := setupPluginAccessControlTierHelpers(t)
	for _, th := range []*TestHelper{flagOn, flagOff} {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = false
		})
	}

	tests := []struct {
		name            string
		tier            pluginAccessControlTierCase
		wantUnavailable bool
	}{
		{name: "flag off, unlicensed", tier: pluginAccessControlTierCase{flag: false}, wantUnavailable: true},
		{name: "flag off, Professional with ABAC on", tier: pluginAccessControlTierCase{flag: false, sku: model.LicenseShortSkuProfessional, abacEnabled: true}, wantUnavailable: true},
		{name: "flag off, EA with ABAC off", tier: pluginAccessControlTierCase{flag: false, sku: model.LicenseShortSkuEnterpriseAdvanced}, wantUnavailable: true},
		{name: "flag off, nil service", tier: pluginAccessControlTierCase{flag: false, sku: model.LicenseShortSkuEnterpriseAdvanced, abacEnabled: true, nilService: true}, wantUnavailable: true},
		{name: "flag on, nil service", tier: pluginAccessControlTierCase{flag: true, nilService: true}, wantUnavailable: true},
		{name: "flag on, unlicensed", tier: pluginAccessControlTierCase{flag: true}},
		{name: "flag off, EA with ABAC", tier: pluginAccessControlTierCase{flag: false, sku: model.LicenseShortSkuEnterpriseAdvanced, abacEnabled: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th := flagOff
			if tc.tier.flag {
				th = flagOn
			}
			for _, op := range pluginAccessControlGatedOps(th) {
				t.Run(op.name, func(t *testing.T) {
					mockACS := applyPluginAccessControlTierCase(t, th, tc.tier)
					if mockACS != nil && !tc.wantUnavailable {
						op.expect(mockACS)
					}

					appErr := op.call()
					if tc.wantUnavailable {
						require.NotNil(t, appErr)
						assert.Equal(t, "app.access_control.plugin.unavailable.app_error", appErr.Id)
						assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
						if mockACS != nil {
							assert.Empty(t, mockACS.Calls)
						}
						return
					}
					require.Nil(t, appErr)
					mockACS.AssertExpectations(t)
				})
			}
		})
	}

	t.Run("a refused save is still audited as a failure", func(t *testing.T) {
		applyPluginAccessControlTierCase(t, flagOff, pluginAccessControlTierCase{flag: false})
		capture := startPluginAuditCapture(t, flagOff)

		p := validPluginPolicy(model.NewId())
		_, appErr := flagOff.App.SavePluginAccessControlPolicy(flagOff.Context, testAgentsPluginID, flagOff.SystemAdminUser.Id, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.unavailable.app_error", appErr.Id)

		records := capture.recordsFor(model.AuditEventSavePluginAccessControlPolicy)
		require.Len(t, records, 1)
		assert.Equal(t, model.AuditStatusFail, records[0][model.AuditKeyStatus])
	})

	t.Run("an invalid acting user is rejected before availability", func(t *testing.T) {
		mockACS := applyPluginAccessControlTierCase(t, flagOff, pluginAccessControlTierCase{flag: false})

		_, appErr := flagOff.App.QueryUsersForPluginAccessControlExpression(flagOff.Context, testAgentsPluginID, model.NewId(), testAgentResourceType, "true", "", "", 10)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)
		assert.Empty(t, mockACS.Calls)
	})
}

// TestQueryUsersForPluginAccessControlExpressionTypedError pins that a typed
// enterprise error, such as conditions_unavailable, reaches the plugin with its
// own status instead of being wrapped as a 500.
func TestQueryUsersForPluginAccessControlExpressionTypedError(t *testing.T) {
	flagOn, _ := setupPluginAccessControlTierHelpers(t)
	th := flagOn
	mockACS := applyPluginAccessControlTierCase(t, th, pluginAccessControlTierCase{flag: true})
	api := th.SetupPluginAPIWithPluginContext(t)

	const expression = `user.attributes.dept == "eng"`
	conditionsUnavailable := func() *model.AppError {
		return model.NewAppError("QueryUsersForExpression", "app.access_control.plugin.conditions_unavailable.app_error", nil, "", http.StatusForbidden)
	}
	mockACS.On("QueryUsersForExpression", mock.Anything, expression, mock.Anything).
		Return(([]*model.User)(nil), int64(0), conditionsUnavailable()).Twice()

	t.Run("app layer", func(t *testing.T) {
		resp, appErr := th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, th.BasicUser.Id, testAgentResourceType, expression, "", "", 10)
		require.Nil(t, resp)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.conditions_unavailable.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("plugin API", func(t *testing.T) {
		resp, appErr := api.QueryUsersForAccessControlExpression(th.BasicUser.Id, api.manifest.Id+":agent", expression, "", "", 10)
		require.Nil(t, resp)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.conditions_unavailable.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	mockACS.AssertExpectations(t)
}
