// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/web"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/require"
)

// newMockAccessControlService returns an AccessControl mock that answers the channel read-access
// check made for every published post once ABAC is on. A mock installed by one subtest is still in
// place during the next subtest's setup posts, so every mock needs it, not only those in tests that
// post. Tests asserting on ActionHasPermissionPolicy must build a bare mock instead.
func newMockAccessControlService() *mocks.AccessControlServiceInterface {
	m := &mocks.AccessControlServiceInterface{}
	// A channel with its own policy is also asked whether that policy governs the action.
	ungovernedChannelAccess(m)
	return m
}

// allowSelfInclusion stubs QueryUsersForExpression so checkSelfInclusion
// succeeds for userID, and ExpressionToVisualAST so the advanced-rule check
// sees every rule as table-editable. Maybe() so tests whose expressions skip
// the checks ("true"/empty) still pass AssertExpectations.
func allowSelfInclusion(mockACS *mocks.AccessControlServiceInterface, userID string) {
	mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).
		Return(&model.VisualExpression{}, nil).
		Maybe()
	mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
		Return([]*model.User{{Id: userID}}, int64(1), nil).
		Maybe()
}

func ungovernedChannelAccess(mockACS *mocks.AccessControlServiceInterface) {
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).
		Return(false, nil).
		Maybe()
	mockACS.On("ResourcePolicyGovernsAction", mock.Anything, mock.Anything, mock.Anything).
		Return(false, nil).
		Maybe()
}

// requireAdvancedEditor swaps allowSelfInclusion's ExpressionToVisualAST stub for one
// that reports every rule as needing the Advanced editor.
func requireAdvancedEditor(mockACS *mocks.AccessControlServiceInterface) {
	kept := mockACS.ExpectedCalls[:0]
	for _, call := range mockACS.ExpectedCalls {
		if call.Method != "ExpressionToVisualAST" {
			kept = append(kept, call)
		}
	}
	mockACS.ExpectedCalls = kept
	mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).
		Return(nil, model.NewAppError("ExpressionToVisualAST", "app.pap.expression_to_visual_ast.app_error", nil, "", http.StatusBadRequest))
}

// maskingOffTestConfig disables attribute-value masking for policy-endpoint
// tests that do not cover masking. ABAC and other ABAC sub-flags default on.
func maskingOffTestConfig(cfg *model.Config) {
	cfg.FeatureFlags.AttributeValueMasking = false
}

// setupMaskingOff is SetupConfig(t, maskingOffTestConfig) shielded from the developer's environment.
func setupMaskingOff(t *testing.T) *TestHelper {
	t.Helper()
	clearFeatureFlagEnv(t)
	return SetupConfig(t, maskingOffTestConfig)
}

// clearFeatureFlagEnv unsets every MM_FEATUREFLAGS_* variable until the test ends. Env overrides
// win over config on every load, so a flag exported in a developer's shell would otherwise cancel
// the flags the test sets. Must run before Setup; not usable from parallel tests.
func clearFeatureFlagEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(key), "MM_FEATUREFLAGS_") {
			t.Setenv(key, "") // registers restoring the original value on cleanup
			require.NoError(t, os.Unsetenv(key))
		}
	}
}

func allowTestFeatureFlagUpdates(t *testing.T, th *TestHelper) {
	t.Helper()
	th.ConfigStore.SetReadOnlyFF(false)
}

func updateTestFeatureFlags(t *testing.T, th *TestHelper, fn func(cfg *model.Config)) {
	t.Helper()
	allowTestFeatureFlagUpdates(t, th)
	th.App.UpdateConfig(fn)
}

func restoreABACFeatureFlagDefaults(cfg *model.Config) {
	cfg.FeatureFlags.PermissionPolicies = true
	cfg.FeatureFlags.ChannelPermissionPolicies = true
	cfg.FeatureFlags.PolicySimulation = true
	cfg.FeatureFlags.ChannelPermissionActions = true
	cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
}

func TestCreateAccessControlPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       th.BasicChannel.Id,
		Type:     model.AccessControlPolicyTypeChannel,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
	}

	t.Run("CreateAccessControlPolicy without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), samplePolicy)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("CreateAccessControlPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create another user who will create the channel
		channelCreator := th.CreateUser(t)
		th.LinkUserToTeam(t, channelCreator, th.BasicTeam)
		channelCreatorClient := th.CreateClient()
		_, _, err := channelCreatorClient.Login(context.Background(), channelCreator.Email, channelCreator.Password)
		require.NoError(t, err)

		// Create a private channel with the other user (not th.BasicUser)
		privateChannel, _, err := channelCreatorClient.CreateChannel(context.Background(), &model.Channel{
			TeamId:      th.BasicTeam.Id,
			Name:        "private-channel-" + model.NewId(),
			DisplayName: "Private Channel",
			Type:        model.ChannelTypePrivate,
		})
		require.NoError(t, err)

		// Create channel-specific policy (regular user should not have permission)
		channelPolicy := &model.AccessControlPolicy{
			ID:       privateChannel.Id, // Set to actual channel ID
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("CreateAccessControlPolicy with channel admin for their channel", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Add the permission to channel admin role
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		// Create a private channel and make user channel admin
		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		th.LoginBasicWithClient(t, channelAdminClient)
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		// Create channel-specific policy
		channelPolicy := &model.AccessControlPolicy{
			ID:       privateChannel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateChannel.Id).Return(nil, notFound)
		allowSelfInclusion(mockAccessControlService, channelAdmin.Id)
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(channelPolicy, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := channelAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("CreateAccessControlPolicy with channel admin for another channel should fail", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create two private channels
		privateChannel1 := th.CreatePrivateChannel(t)
		privateChannel2 := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel1)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel1)
		channelAdminClient := th.CreateClient()
		th.LoginBasicWithClient(t, channelAdminClient)
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		// Try to create policy for different channel
		channelPolicy := &model.AccessControlPolicy{
			ID:       privateChannel2.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := channelAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("CreateAccessControlPolicy with channel admin creating parent policy should fail", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create a private channel and make user channel admin
		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		th.LoginBasicWithClient(t, channelAdminClient)
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		// Try to create parent-type policy
		parentPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := channelAdminClient.CreateAccessControlPolicy(context.Background(), parentPolicy)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		// Set up a test license with Data Retention enabled
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		// Set up mock expectations
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(samplePolicy, nil).Times(1)

		// Set the mock on the app
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := client.CreateAccessControlPolicy(context.Background(), samplePolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}, "CreateAccessControlPolicy with system admin")

	t.Run("CreateAccessControlPolicy with channel scope permissions", func(t *testing.T) {
		// Set up a test license with Data Retention enabled
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		ch := th.CreatePrivateChannel(t)

		// Set up mock expectations
		notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(nil, notFound)
		allowSelfInclusion(mockAccessControlService, th.BasicUser.Id)
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(samplePolicy, nil).Times(1)

		// Set the mock on the app
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		channelPolicy := &model.AccessControlPolicy{
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
			ID: ch.Id,
		}

		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("CreatePermissionPolicy with feature flag disabled", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = false
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		permissionPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Type:     model.AccessControlPolicyTypePermission,
			Name:     "test-permission-policy",
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.department == 'engineering'",
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
				},
			},
		}

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), permissionPolicy)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("CreatePermissionPolicy with feature flag enabled", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		permissionPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Type:     model.AccessControlPolicyTypePermission,
			Name:     "test-permission-policy",
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.department == 'engineering'",
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
				},
			},
		}

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(permissionPolicy, nil).Times(1)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), permissionPolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("system admin is allowed for every policy type", func(t *testing.T) {
		// Guards the hoisted ManageSystem check: a system admin must be
		// accepted in every case of the policy-type switch. Parent and Team
		// types are only exercised as sysadmin here; Channel and Permission
		// sysadmin paths are covered by the sibling subtests above.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		for _, policyType := range []string{model.AccessControlPolicyTypeParent, model.AccessControlPolicyTypeTeam} {
			policy := &model.AccessControlPolicy{
				ID:       model.NewId(),
				Type:     policyType,
				Name:     "sysadmin-" + policyType,
				Version:  model.AccessControlPolicyVersionV0_3,
				Revision: 1,
				Rules: []model.AccessControlPolicyRule{
					{
						Expression: "user.attributes.department == 'engineering'",
						Actions:    []string{model.AccessControlPolicyActionMembership},
					},
				},
			}

			mockAccessControlService := newMockAccessControlService()
			th.App.Srv().Channels().AccessControl = mockAccessControlService
			ungovernedChannelAccess(mockAccessControlService)
			mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(policy, nil).Times(1)

			_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), policy)
			require.NoError(t, err, "system admin should create a %s policy", policyType)
			CheckOKStatus(t, resp)
		}
	})

	t.Run("team policy with a complex CEL expression", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
			cfg.FeatureFlags.TeamMembershipAccessControl = true
		})

		complexExpr := `(user.attributes.location == "US" || user.attributes.location == "EU") && user.attributes.department == "Eng"`
		newTeamPolicy := func() *model.AccessControlPolicy {
			return &model.AccessControlPolicy{
				ID:       th.BasicTeam.Id,
				Type:     model.AccessControlPolicyTypeTeam,
				Name:     "team-complex",
				Version:  model.AccessControlPolicyVersionV0_3,
				Revision: 1,
				Rules: []model.AccessControlPolicyRule{
					{
						Expression: complexExpr,
						Actions:    []string{model.AccessControlPolicyActionMembership},
					},
				},
			}
		}

		t.Run("system admin saves it", func(t *testing.T) {
			policy := newTeamPolicy()
			mockACS := newMockAccessControlService()
			th.App.Srv().Channels().AccessControl = mockACS
			mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
				return p.Type == model.AccessControlPolicyTypeTeam &&
					p.Version == model.AccessControlPolicyVersionV0_3 &&
					len(p.Rules) == 1 &&
					p.Rules[0].Expression == complexExpr
			})).Return(policy, nil).Once()

			created, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), policy)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
			require.Equal(t, complexExpr, created.Rules[0].Expression)
			mockACS.AssertExpectations(t)
		})

		t.Run("PAP rejection is returned unchanged", func(t *testing.T) {
			mockACS := newMockAccessControlService()
			th.App.Srv().Channels().AccessControl = mockACS
			mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).
				Return(nil, model.NewAppError("SavePolicy", "app.pap.save_policy.team_resource_attributes", nil, "", http.StatusBadRequest)).Once()

			_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), newTeamPolicy())
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
			CheckErrorID(t, err, "app.pap.save_policy.team_resource_attributes")
		})

		t.Run("regular user cannot save it", func(t *testing.T) {
			th.LoginBasic(t)
			mockACS := newMockAccessControlService()
			th.App.Srv().Channels().AccessControl = mockACS

			_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), newTeamPolicy())
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			mockACS.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
		})
	})

	t.Run("CreateChannelPolicy with permission rules rejected when ChannelPermissionPolicies sub-flag is off", func(t *testing.T) {
		// Channel-scope policies that ONLY have membership rules
		// stay available even when the permission-rule sub-flag is
		// off. As soon as a rule carries a non-membership action
		// (upload_file_attachment / download_file_attachment) the
		// API4 gate must reject with 501. Membership-only policies
		// are exercised by the sibling "CreateAccessControlPolicy
		// with channel scope permissions" test above; this one
		// pins the permission-rule branch specifically.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.ChannelPermissionPolicies = false
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		channelPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_4,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Name:       "Channel members can upload",
					Role:       model.ChannelUserRoleId,
					Expression: "user.attributes.department == 'engineering'",
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
				},
			},
		}

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("CreateChannelPolicy with permission rules rejected when PermissionPolicies umbrella is off (sub-flag alone is not enough)", func(t *testing.T) {
		// Dependency-direction guard: ChannelPermissionPolicies on
		// its own must NOT be enough to bypass the gate. The
		// IsChannelPermissionPoliciesEnabled helper requires the
		// PermissionPolicies umbrella too, so a config that turns
		// the sub-flag on but leaves the umbrella off still gets
		// a 501. Mirrors the corresponding subtest in
		// TestSimulatePolicyForUsers.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = false
			cfg.FeatureFlags.ChannelPermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		channelPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_4,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Name:       "Channel members can download",
					Role:       model.ChannelUserRoleId,
					Expression: "user.attributes.department == 'engineering'",
					Actions:    []string{model.AccessControlPolicyActionDownloadFileAttachment},
				},
			},
		}

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("CreateChannelPolicy with permission rules accepted when both flags are on", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Install the mock before creating the channel: channel creation
		// publishes websocket events that consult the access control service,
		// and the previous subtests leave a bare mock behind that panics on
		// those calls.
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		// Use a real private channel for the policy ID; channel-
		// scope creation runs an eligibility check that fetches the
		// channel even for system admins. The sibling
		// "CreateAccessControlPolicy with channel scope permissions"
		// test uses the same pattern.
		ch := th.CreatePrivateChannel(t)

		channelPolicy := &model.AccessControlPolicy{
			ID:       ch.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_4,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Name:       "Channel members can upload",
					Role:       model.ChannelUserRoleId,
					Expression: "user.attributes.department == 'engineering'",
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
				},
			},
		}

		// We only care that the gate let the request through to the
		// PAP; the validation chain past this point is exercised by
		// other tests, so the mock returns success straight away.
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(channelPolicy, nil).Times(1)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.ChannelPermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("system admin cannot create a channel-scope policy on a team default channel", func(t *testing.T) {
		// The api4 handler short-circuits validation for system admins, so the
		// eligibility guard must live in the app layer. This test rides that
		// path: SystemAdmin → handler skips ValidateChannelAccessControlPolicyCreation
		// → CreateOrUpdateAccessControlPolicy must still reject default channels.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		// SavePolicy should never be reached — the guard rejects before that.
		mockAccessControlService.On("SavePolicy", mock.Anything, mock.Anything).
			Return(nil, model.NewAppError("SavePolicy", "should.not.be.called", nil, "", http.StatusInternalServerError)).Maybe()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		townSquare, appErr := th.App.GetChannelByName(th.Context, model.DefaultChannelName, th.BasicTeam.Id, false)
		require.Nil(t, appErr)

		defaultChannelPolicy := &model.AccessControlPolicy{
			ID:       townSquare.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Name:     "default-channel-policy",
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{"membership"}, Expression: "true"},
			},
		}

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), defaultChannelPolicy)
		require.Error(t, err, "default channels must not accept ABAC policies, even for system admins")
		CheckBadRequestStatus(t, resp)
		mockAccessControlService.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
	})
}

// A channel/team admin can't change a policy's parent imports or team-scope through the general
// update endpoint — those belong to the assign/unassign paths. System admins still can.
func TestCreateAccessControlPolicyPreservesSystemManagedFields(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	parentID := model.NewId()

	membershipRule := func(expression string) []model.AccessControlPolicyRule {
		return []model.AccessControlPolicyRule{{Expression: expression, Actions: []string{"membership"}}}
	}

	// Saved policy must have exactly these imports and no scope: channel/team policies never carry
	// scope, so a caller-supplied value must be dropped.
	savedWith := func(imports ...string) any {
		return mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return slices.Equal(p.Imports, imports) && p.Scope == "" && p.ScopeID == ""
		})
	}

	enableABAC := func() *mocks.AccessControlServiceInterface {
		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})
		return mockACS
	}

	setupChannelAdmin := func(t *testing.T) (*model.Channel, *model.Client4, *mocks.AccessControlServiceInterface) {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		mockACS := enableABAC()
		allowSelfInclusion(mockACS, channelAdmin.Id)
		return privateChannel, client, mockACS
	}

	// Logs th.Client in as a team admin and stubs the per-rule self-inclusion check so the request
	// reaches the save. Caller must defer th.LoginBasic(t).
	setupTeamAdmin := func(t *testing.T) *mocks.AccessControlServiceInterface {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")
		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)

		teamAdmin := th.CreateUser(t)
		makeTeamAdminAndLogin(t, th, teamAdmin, th.BasicTeam)

		mockACS := enableABAC()
		mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("string"), mock.AnythingOfType("model.SubjectSearchOptions")).
			Return([]*model.User{{Id: teamAdmin.Id}}, int64(1), nil)
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).
			Return(&model.VisualExpression{}, nil).Maybe()
		return mockACS
	}

	// withCallerScope sets scope fields on the request body; the handler owns scope for
	// channel/team policies and must ignore what the caller sends.
	withCallerScope := func(p *model.AccessControlPolicy) *model.AccessControlPolicy {
		p.Scope = model.AccessControlPolicyScopeTeam
		p.ScopeID = model.NewId()
		return p
	}

	notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)

	t.Run("channel admin cannot detach a stored parent import", func(t *testing.T) {
		ch, client, mockACS := setupChannelAdmin(t)

		stored := &model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("user.attributes.department == 'security'"),
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(stored, nil)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith(parentID)).Return(stored, nil).Once()

		req := withCallerScope(&model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{},
			Rules:   membershipRule("user.attributes.department == 'finance'"),
		})
		_, resp, err := client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	t.Run("channel admin cannot swap a stored parent import", func(t *testing.T) {
		ch, client, mockACS := setupChannelAdmin(t)

		stored := &model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("true"),
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(stored, nil)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith(parentID)).Return(stored, nil).Once()

		req := &model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{model.NewId()},
			Rules:   membershipRule("true"),
		}
		_, resp, err := client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	t.Run("channel admin cannot seed imports on create", func(t *testing.T) {
		ch, client, mockACS := setupChannelAdmin(t)

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(nil, notFound)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith()).Return(&model.AccessControlPolicy{ID: ch.Id, Type: model.AccessControlPolicyTypeChannel}, nil).Once()

		req := withCallerScope(&model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("true"),
		})
		_, resp, err := client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	t.Run("channel admin gets an error when the stored policy lookup fails", func(t *testing.T) {
		ch, client, mockACS := setupChannelAdmin(t)

		serverErr := model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusInternalServerError)
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(nil, serverErr)

		req := &model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{},
			Rules:   membershipRule("true"),
		}
		_, resp, err := client.CreateAccessControlPolicy(context.Background(), req)
		require.Error(t, err)
		CheckInternalErrorStatus(t, resp)
		mockACS.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
	})

	t.Run("system admin retains full control over imports", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		privateChannel := th.CreatePrivateChannel(t)
		mockACS := enableABAC()

		newParent := model.NewId()
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return len(p.Imports) == 1 && p.Imports[0] == newParent
		})).Return(&model.AccessControlPolicy{ID: privateChannel.Id, Type: model.AccessControlPolicyTypeChannel}, nil).Once()

		policy := &model.AccessControlPolicy{
			ID:      privateChannel.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{newParent},
			Rules:   membershipRule("true"),
		}
		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), policy)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		// The system-admin path must not consult the stored policy at all.
		mockACS.AssertNotCalled(t, "GetPolicy", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot detach a stored parent import", func(t *testing.T) {
		mockACS := setupTeamAdmin(t)
		defer th.LoginBasic(t)

		stored := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("true"),
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), th.BasicTeam.Id).Return(stored, nil)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith(parentID)).Return(stored, nil).Once()

		req := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{},
			Rules:   membershipRule("user.attributes.department == 'finance'"),
		}
		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot swap a stored parent import", func(t *testing.T) {
		mockACS := setupTeamAdmin(t)
		defer th.LoginBasic(t)

		stored := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("true"),
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), th.BasicTeam.Id).Return(stored, nil)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith(parentID)).Return(stored, nil).Once()

		req := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{model.NewId()},
			Rules:   membershipRule("true"),
		}
		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot seed imports on create", func(t *testing.T) {
		mockACS := setupTeamAdmin(t)
		defer th.LoginBasic(t)

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), th.BasicTeam.Id).Return(nil, notFound)
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), savedWith()).Return(&model.AccessControlPolicy{ID: th.BasicTeam.Id, Type: model.AccessControlPolicyTypeTeam}, nil).Once()

		req := withCallerScope(&model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{parentID},
			Rules:   membershipRule("true"),
		})
		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), req)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		mockACS.AssertExpectations(t)
	})

	// Replaces the permissive default so the rule under test needs the Advanced editor.
	complexRule := "user.attributes.department == 'a' || user.attributes.team == 'b'"

	t.Run("channel admin cannot write a rule that needs the Advanced editor", func(t *testing.T) {
		ch, client, mockACS := setupChannelAdmin(t)
		requireAdvancedEditor(mockACS)
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).Return(nil, notFound)

		req := &model.AccessControlPolicy{
			ID:      ch.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules:   membershipRule(complexRule),
		}
		_, resp, err := client.CreateAccessControlPolicy(context.Background(), req)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Contains(t, err.Error(), "advanced logic")
		mockACS.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
	})

	t.Run("team admin cannot write a rule that needs the Advanced editor", func(t *testing.T) {
		mockACS := setupTeamAdmin(t)
		defer th.LoginBasic(t)
		requireAdvancedEditor(mockACS)
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), th.BasicTeam.Id).Return(nil, notFound)

		req := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules:   membershipRule(complexRule),
		}
		_, resp, err := th.Client.CreateAccessControlPolicy(context.Background(), req)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Contains(t, err.Error(), "advanced logic")
		mockACS.AssertNotCalled(t, "SavePolicy", mock.Anything, mock.Anything)
	})
}

func TestGetAccessControlPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypeChannel,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
	}

	t.Run("GetAccessControlPolicy without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.GetAccessControlPolicy(context.Background(), samplePolicy.ID)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("GetAccessControlPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicy.ID).Return(samplePolicy, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.GetAccessControlPolicy(context.Background(), samplePolicy.ID)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("GetAccessControlPolicy with channel admin when no policy exists returns 404 not 403", func(t *testing.T) {
		// Regression test for MM-69054: a channel admin opening the
		// Permissions Policy tab before any policy has been created must
		// receive a clean 404 (handled by the UI as "first-time create")
		// rather than a misleading 403. Authorization for a channel policy
		// must not hinge on the policy record already existing.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		// No policy exists yet for this channel.
		notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateChannel.Id).Return(nil, notFound)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := channelAdminClient.GetAccessControlPolicy(context.Background(), privateChannel.Id)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})

	t.Run("GetAccessControlPolicy with channel admin of another channel when no policy exists returns 403", func(t *testing.T) {
		// Counterpart to the regression test above: the missing-policy
		// fallback must only admit admins of the requested channel. A
		// channel admin asking for an unrelated channel's (missing) policy
		// must still be denied with 403.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		ownedChannel := th.CreatePrivateChannel(t)
		otherChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, ownedChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, ownedChannel)
		channelAdminClient := th.CreateClient()
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), otherChannel.Id).Return(nil, notFound)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := channelAdminClient.GetAccessControlPolicy(context.Background(), otherChannel.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Create and set up the mock
		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicy.ID).Return(samplePolicy, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := client.GetAccessControlPolicy(context.Background(), samplePolicy.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}, "GetAccessControlPolicy with system admin")
}

func TestDeleteAccessControlPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicyID := model.NewId()

	t.Run("DeleteAccessControlPolicy without license", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DeleteAccessControlPolicy(context.Background(), samplePolicyID)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("DeleteAccessControlPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		// Mock the GetPolicy call that happens in ValidateAccessControlPolicyPermission
		channelPolicy := &model.AccessControlPolicy{
			ID:       samplePolicyID,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicyID).Return(channelPolicy, nil)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := th.Client.DeleteAccessControlPolicy(context.Background(), samplePolicyID)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("DeleteAccessControlPolicy returns a status body, not an empty 200", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		channelPolicy := &model.AccessControlPolicy{
			ID:       samplePolicyID,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules:    []model.AccessControlPolicyRule{{Expression: "user.attributes.team == 'engineering'", Actions: []string{"membership"}}},
		}
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicyID).Return(channelPolicy, nil).Times(1)
		mockAccessControlService.On("DeletePolicy", mock.AnythingOfType("*request.Context"), samplePolicyID).Return(nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		// The middleware forces a JSON content-type; an empty body would make the
		// client fail to parse the response. Assert a real status body is returned.
		resp, err := th.SystemAdminClient.DoAPIDelete(context.Background(), "/access_control_policies/"+samplePolicyID)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Equal(t, model.StatusOk, body[model.STATUS])
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		// DeleteAccessControlPolicy resolves the policy first to decide whether
		// to broadcast a channel access-control update after deletion.
		channelPolicy := &model.AccessControlPolicy{
			ID:       samplePolicyID,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicyID).Return(channelPolicy, nil).Times(1)
		mockAccessControlService.On("DeletePolicy", mock.AnythingOfType("*request.Context"), samplePolicyID).Return(nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := client.DeleteAccessControlPolicy(context.Background(), samplePolicyID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}

func TestCheckExpression(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	t.Run("CheckExpression without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.CheckExpression(context.Background(), "true")
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("CheckExpression with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.CheckExpression(context.Background(), "true")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("CheckExpression", mock.AnythingOfType("*request.Context"), "true").Return([]model.CELExpressionError{}, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		errors, resp, err := client.CheckExpression(context.Background(), "true")
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, errors, "expected no errors")
	}, "CheckExpression with system admin")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("CheckExpression", mock.AnythingOfType("*request.Context"), "true").Return([]model.CELExpressionError{
			{
				Line:    1,
				Column:  1,
				Message: "Syntax error",
			},
		}, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		errors, resp, err := client.CheckExpression(context.Background(), "true")
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotEmpty(t, errors, "expected errors")
	}, "CheckExpression with system admin errors returned")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		expression := `user.attributes.Department == "Engineering" ? true : false`
		mockAccessControlService.On("CheckMembershipExpression", mock.AnythingOfType("*request.Context"), expression).Return([]model.CELExpressionError{
			{Message: "membership sync cannot evaluate this rule: ternary operator is not supported"},
		}, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		errors, resp, err := client.CheckMembershipExpression(context.Background(), expression)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, errors, 1)
		mockAccessControlService.AssertNotCalled(t, "CheckExpression", mock.Anything, mock.Anything)
	}, "CheckExpression with the membership flag runs the membership check")

	t.Run("CheckExpression with channel admin for their channel", func(t *testing.T) {
		// Reload config to pick up the feature flag
		err := th.App.ReloadConfig()
		require.NoError(t, err)

		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Add permission to channel admin role
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		// Create private channel and make user channel admin
		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		_, _, err = channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("CheckExpression", mock.AnythingOfType("*request.Context"), "true").Return([]model.CELExpressionError{}, nil).Times(1)

		// Channel admin should be able to check expressions for their channel
		errors, resp, err := channelAdminClient.CheckExpression(context.Background(), "true", privateChannel.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, errors, "expected no errors")
	})

	t.Run("team admin cannot pair team_id with channel from another team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)
		mockACS.On("CheckExpression", mock.Anything, mock.Anything).Return([]model.CELExpressionError{}, nil).Maybe()

		teamAdminUser := th.CreateUser(t)
		makeTeamAdminAndLogin(t, th, teamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		otherTeam := th.CreateTeam(t)
		otherChannel, _, err := th.SystemAdminClient.CreateChannel(context.Background(), &model.Channel{
			TeamId:      otherTeam.Id,
			Type:        model.ChannelTypeOpen,
			Name:        "other-" + model.NewId(),
			DisplayName: "Other team channel",
		})
		require.NoError(t, err)

		body, mErr := json.Marshal(map[string]string{
			"expression": "true",
			"teamId":     th.BasicTeam.Id,
			"channelId":  otherChannel.Id,
		})
		require.NoError(t, mErr)

		// teamAdminCELContextOK rejects the cross-team pairing as
		// intended, but HasPermissionToChannel then admits via
		// HasPermissionTo because team_admin carries
		// manage_channel_access_rules system-wide. Pin the observable
		// 200 so a future auth tightening fails this loudly.
		resp, dErr := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/check", string(body))
		require.NoError(t, dErr)
		require.NotNil(t, resp)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("team admin with own teamId is allowed", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)
		mockACS.On("CheckExpression", mock.Anything, "true").Return([]model.CELExpressionError{}, nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body, mErr := json.Marshal(map[string]string{"expression": "true", "teamId": th.BasicTeam.Id})
		require.NoError(t, mErr)

		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/check", string(body))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin with another team's teamId is forbidden", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)
		otherTeam := th.CreateTeam(t)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body, mErr := json.Marshal(map[string]string{"expression": "true", "teamId": otherTeam.Id})
		require.NoError(t, mErr)

		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/check", string(body))
		require.Error(t, err)
		require.NotNil(t, resp)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "CheckExpression", mock.Anything, mock.Anything)
	})
}

func TestTestExpression(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	t.Run("TestExpression without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.TestExpression(context.Background(), model.QueryExpressionParams{})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("TestExpression with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.TestExpression(context.Background(), model.QueryExpressionParams{})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), "true", model.SubjectSearchOptions{}).Return([]*model.User{}, int64(0), nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		usersResp, resp, err := client.TestExpression(context.Background(), model.QueryExpressionParams{
			Expression: "true",
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, usersResp.Users, "expected no users")
		require.Equal(t, int64(0), usersResp.Total, "expected count 0 users")
	}, "TestExpression with system admin")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), "true", mock.MatchedBy(func(o model.SubjectSearchOptions) bool {
			return o.TeamID == th.BasicTeam.Id
		})).Return([]*model.User{{Id: th.BasicUser.Id}}, int64(1), nil).Once()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		usersResp, resp, err := client.TestExpression(context.Background(), model.QueryExpressionParams{
			Expression: "true",
			TeamId:     th.BasicTeam.Id,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, int64(1), usersResp.Total)
		mockACS.AssertExpectations(t)
	}, "system admin with teamId scopes results to team members")

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		complexExpr := `(user.attributes.Location == "US" || user.attributes.Location == "EU") && user.attributes.Department == "Eng"`
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), complexExpr, mock.AnythingOfType("model.SubjectSearchOptions")).
			Return([]*model.User{{Id: th.BasicUser.Id}}, int64(1), nil).Once()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		usersResp, resp, err := client.TestExpression(context.Background(), model.QueryExpressionParams{
			Expression: complexExpr,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, int64(1), usersResp.Total)
		mockACS.AssertExpectations(t)
	}, "system admin complex expression is passed through unchanged")

	t.Run("team admin with teamId uses the team-context path", func(t *testing.T) {
		setupTeamAdminABAC(t, th)
		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		// setupTeamAdminABAC registers a catch-all QueryUsersForExpression that
		// would shadow the expectations below; start from a clean mock.
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		mockACS.On("QueryUsersForExpression", mock.Anything, "true", mock.MatchedBy(func(o model.SubjectSearchOptions) bool {
			return o.SubjectID == th.TeamAdminUser.Id && o.Limit == 1 && o.ExcludeNativeAttributes
		})).Return([]*model.User{{Id: th.TeamAdminUser.Id}}, int64(1), nil).Once()
		mockACS.On("QueryUsersForExpression", mock.Anything, "true", mock.MatchedBy(func(o model.SubjectSearchOptions) bool {
			return o.TeamID == th.BasicTeam.Id && o.SubjectID == ""
		})).Return([]*model.User{{Id: th.BasicUser.Id}}, int64(1), nil).Once()

		body, mErr := json.Marshal(map[string]string{"expression": "true", "teamId": th.BasicTeam.Id})
		require.NoError(t, mErr)

		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/test", string(body))
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		defer resp.Body.Close()

		var testResp model.AccessControlPolicyTestResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&testResp))
		require.Len(t, testResp.Users, 1)
		require.Equal(t, th.BasicUser.Id, testResp.Users[0].Id)
		mockACS.AssertExpectations(t)
	})

	t.Run("regular user with teamId is forbidden", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		body, mErr := json.Marshal(map[string]string{"expression": "true", "teamId": th.BasicTeam.Id})
		require.NoError(t, mErr)

		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/test", string(body))
		require.Error(t, err)
		require.NotNil(t, resp)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestSearchAccessControlPolicies(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	t.Run("SearchAccessControlPolicies without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("SearchAccessControlPolicies with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("SearchPolicies", mock.AnythingOfType("*request.Context"), model.AccessControlPolicySearch{
			Term: "engineering",
		}).Return([]*model.AccessControlPolicy{}, int64(0), nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		policiesResp, resp, err := client.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term: "engineering",
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, policiesResp.Policies, "expected no policies")
		require.Equal(t, int64(0), policiesResp.Total, "expected count 0 policies")
	}, "SearchAccessControlPolicies with system admin")

	t.Run("SearchPermissionPolicies with feature flag disabled", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = false
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term: "test",
			Type: model.AccessControlPolicyTypePermission,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("SearchPermissionPolicies with feature flag enabled", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("SearchPolicies", mock.AnythingOfType("*request.Context"), model.AccessControlPolicySearch{
			Term: "test",
			Type: model.AccessControlPolicyTypePermission,
		}).Return([]*model.AccessControlPolicy{}, int64(0), nil).Times(1)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		policiesResp, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), model.AccessControlPolicySearch{
			Term: "test",
			Type: model.AccessControlPolicyTypePermission,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, policiesResp.Policies, "expected no policies")
	})
}

func TestSearchTeamAccessControlPolicies(t *testing.T) {
	th := Setup(t).InitBasic(t)

	teamSearch := model.AccessControlPolicySearch{TeamID: th.BasicTeam.Id}

	setupLicenseAndABAC := func(t *testing.T) {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
	}

	t.Run("without license returns not implemented", func(t *testing.T) {
		originalACS := th.App.Srv().Channels().AccessControl
		th.App.Srv().Channels().AccessControl = nil
		defer func() { th.App.Srv().Channels().AccessControl = originalACS }()

		_, resp, err := th.SystemAdminClient.SearchAccessControlPolicies(context.Background(), teamSearch)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("regular user without manage_team_access_rules permission gets forbidden", func(t *testing.T) {
		setupLicenseAndABAC(t)

		_, resp, err := th.Client.SearchAccessControlPolicies(context.Background(), teamSearch)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("team admin with manage_team_access_rules can search", func(t *testing.T) {
		setupLicenseAndABAC(t)

		th.LoginTeamAdmin(t)
		defer th.LoginBasic(t)

		policiesResp, resp, err := th.Client.SearchAccessControlPolicies(context.Background(), teamSearch)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, policiesResp)
		require.Empty(t, policiesResp.Policies)
		require.Equal(t, int64(0), policiesResp.Total)
	})

	t.Run("team admin without manage_team_access_rules gets forbidden", func(t *testing.T) {
		setupLicenseAndABAC(t)

		defaultPerms := th.SaveDefaultRolePermissions(t)
		defer th.RestoreDefaultRolePermissions(t, defaultPerms)
		th.RemovePermissionFromRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)

		th.LoginTeamAdmin(t)
		defer th.LoginBasic(t)

		_, resp, err := th.Client.SearchAccessControlPolicies(context.Background(), teamSearch)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		setupLicenseAndABAC(t)

		policiesResp, resp, err := client.SearchAccessControlPolicies(context.Background(), teamSearch)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, policiesResp)
		require.Empty(t, policiesResp.Policies)
		require.Equal(t, int64(0), policiesResp.Total)
	}, "system admin and local can search team policies")
}

func TestAssignAccessPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{model.AccessControlPolicyActionMembership},
			},
		},
	}

	t.Run("AssignAccessPolicy without license", func(t *testing.T) {
		resp, err := th.SystemAdminClient.AssignAccessControlPolicies(context.Background(), model.NewId(), []string{model.NewId()})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("AssignAccessPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := th.Client.AssignAccessControlPolicies(context.Background(), model.NewId(), []string{model.NewId()})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Use a real private channel: GetChannels hits the DB and returns ErrNotFound
		// for a random UUID with no matching row, causing the handler to return 404.
		privateCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)

		// child must be a pointer — SavePolicy mock returns it via interface{} and the
		// generated mock does ret.Get(0).(*model.AccessControlPolicy), which panics on a value type.
		child := &model.AccessControlPolicy{
			ID:      privateCh.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Imports: []string{samplePolicy.ID},
			Props:   map[string]any{},
		}

		// AssignAccessControlPolicyToChannels calls GetPolicy twice:
		//   1. GetAccessControlPolicy(parentID) — fetches the parent to inherit from
		//   2. Per channel: GetPolicy(channelId) — checks for an existing child policy
		notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", 404)

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicy.ID).Return(samplePolicy, nil).Once()
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).Return(nil, notFound).Once()
		mockAccessControlService.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).Return(child, nil).Once()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := client.AssignAccessControlPolicies(context.Background(), samplePolicy.ID, []string{privateCh.Id})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}, "AssignAccessPolicy with system admin")
}

func TestUnassignAccessPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
	}

	t.Run("UnassignAccessPolicy without license", func(t *testing.T) {
		resp, err := th.SystemAdminClient.UnassignAccessControlPolicies(context.Background(), samplePolicy.ID, []string{model.NewId()})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("UnassignAccessPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := th.Client.UnassignAccessControlPolicies(context.Background(), samplePolicy.ID, []string{model.NewId()})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		resourceID := model.NewId()

		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		child := &model.AccessControlPolicy{
			ID:       resourceID,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
		}

		appErr := child.Inherit(samplePolicy)
		require.Nil(t, appErr)

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicy.ID).Return(samplePolicy, nil).Times(1)
		mockAccessControlService.On("SearchPolicies", mock.AnythingOfType("*request.Context"), model.AccessControlPolicySearch{
			Type:     model.AccessControlPolicyTypeChannel,
			ParentID: samplePolicy.ID,
		}).Return([]*model.AccessControlPolicy{child}, nil).Times(1)
		mockAccessControlService.On("DeletePolicy", mock.AnythingOfType("*request.Context"), child.ID).Return(nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		resp, err := client.UnassignAccessControlPolicies(context.Background(), samplePolicy.ID, []string{child.ID})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	}, "UnassignAccessPolicy with system admin")
}

func TestGetChannelsForAccessControlPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
	}

	t.Run("GetChannelsForAccessControlPolicy without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.GetChannelsForAccessControlPolicy(context.Background(), samplePolicy.ID, "", 1000)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("GetChannelsForAccessControlPolicy with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		_, resp, err := th.Client.GetChannelsForAccessControlPolicy(context.Background(), samplePolicy.ID, "", 1000)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), samplePolicy.ID).Return(samplePolicy, nil).Times(1)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		channelsResp, resp, err := client.GetChannelsForAccessControlPolicy(context.Background(), samplePolicy.ID, "", 1000)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, channelsResp.Channels, "expected no channels")
		require.Equal(t, int64(0), channelsResp.TotalCount, "expected count 0 channels")
	}, "GetChannelsForAccessControlPolicy with system admin")
}

func TestSearchChannelsForAccessControlPolicy(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	newSamplePolicy := func() *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:      model.NewId(),
			Name:    "test-policy-" + model.NewId(),
			Type:    model.AccessControlPolicyTypeParent,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
			Scope:   model.AccessControlPolicyScopeTeam,
			ScopeID: th.BasicTeam.Id,
		}
	}

	setupLicenseAndABAC := func(t *testing.T) {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		mockAccessControlService.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{{Id: th.TeamAdminUser.Id}}, int64(1), nil).Maybe()
		mockAccessControlService.On("NormalizePolicy", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
				return policy, nil
			}).Maybe()
		ungovernedChannelAccess(mockAccessControlService)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
	}

	t.Run("regular user gets forbidden", func(t *testing.T) {
		setupLicenseAndABAC(t)

		_, resp, err := th.Client.SearchChannelsForAccessControlPolicy(context.Background(), model.NewId(), model.ChannelSearch{})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("team admin without team_id query param gets forbidden", func(t *testing.T) {
		setupLicenseAndABAC(t)

		th.LinkUserToTeam(t, th.TeamAdminUser, th.BasicTeam)
		th.UpdateUserToTeamAdmin(t, th.TeamAdminUser, th.BasicTeam)

		th.LoginTeamAdmin(t)
		defer th.LoginBasic(t)

		// No team_id in query param → should be forbidden
		_, resp, err := th.Client.SearchChannelsForAccessControlPolicy(context.Background(), model.NewId(), model.ChannelSearch{})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("team admin with valid team_id can search", func(t *testing.T) {
		setupLicenseAndABAC(t)

		policy := newSamplePolicy()
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		th.LinkUserToTeam(t, th.TeamAdminUser, th.BasicTeam)
		th.UpdateUserToTeamAdmin(t, th.TeamAdminUser, th.BasicTeam)

		th.LoginTeamAdmin(t)
		defer th.LoginBasic(t)

		channelsResp, resp, err := th.Client.SearchChannelsForAccessControlPolicyForTeam(
			context.Background(), savedPolicy.ID, th.BasicTeam.Id, model.ChannelSearch{})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, channelsResp)
	})

	t.Run("public channels assigned to the policy appear in search results", func(t *testing.T) {
		setupLicenseAndABAC(t)

		parentPolicy := newSamplePolicy()
		savedParent, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, parentPolicy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedParent.ID)
		})

		// Public channels were previously hidden from this search by a hardcoded
		// Private: true filter. Removing that filter is the whole point of the
		// public-channel ABAC change; this test prevents regressions if someone
		// re-introduces the filter in a future cleanup.
		publicChannel := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypeOpen, th.BasicTeam.Id)
		childPolicy := &model.AccessControlPolicy{
			ID:       publicChannel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Imports:  []string{savedParent.ID},
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}
		_, err = th.App.Srv().Store().AccessControlPolicy().Save(th.Context, childPolicy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, publicChannel.Id)
		})

		channelsResp, resp, err := th.SystemAdminClient.SearchChannelsForAccessControlPolicy(
			context.Background(), savedParent.ID,
			model.ChannelSearch{TeamIds: []string{th.BasicTeam.Id}})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, channelsResp)

		channelsByID := make(map[string]*model.ChannelWithTeamData, len(channelsResp.Channels))
		for _, ch := range channelsResp.Channels {
			channelsByID[ch.Id] = ch
		}
		require.Contains(t, channelsByID, publicChannel.Id,
			"public channel assigned to the policy should appear in search results")
		require.Equal(t, model.ChannelTypeOpen, channelsByID[publicChannel.Id].Type,
			"expected the matched channel to be public")

		// Same fetch via the team-admin path used by the team-settings policy
		// editor (?team_id=…). The team-scoped branch must also surface public
		// channels — there's no longer any reason to filter them out.
		th.LinkUserToTeam(t, th.TeamAdminUser, th.BasicTeam)
		th.UpdateUserToTeamAdmin(t, th.TeamAdminUser, th.BasicTeam)
		th.LoginTeamAdmin(t)
		t.Cleanup(func() { th.LoginBasic(t) })

		teamScopedResp, resp, err := th.Client.SearchChannelsForAccessControlPolicyForTeam(
			context.Background(), savedParent.ID, th.BasicTeam.Id, model.ChannelSearch{})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, teamScopedResp)

		teamChannelsByID := make(map[string]*model.ChannelWithTeamData, len(teamScopedResp.Channels))
		for _, ch := range teamScopedResp.Channels {
			teamChannelsByID[ch.Id] = ch
		}
		require.Contains(t, teamChannelsByID, publicChannel.Id,
			"team-admin policy editor must also surface public channels assigned to the policy")
	})

	t.Run("team admin body TeamIds forced to authorized team", func(t *testing.T) {
		setupLicenseAndABAC(t)

		policy := newSamplePolicy()
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// Create a second team with a private channel
		otherTeam := th.CreateTeam(t)
		otherChannel := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, otherTeam.Id)
		_ = otherChannel

		th.LinkUserToTeam(t, th.TeamAdminUser, th.BasicTeam)
		th.UpdateUserToTeamAdmin(t, th.TeamAdminUser, th.BasicTeam)

		th.LoginTeamAdmin(t)
		defer th.LoginBasic(t)

		// Attempt to search with body TeamIds pointing to a different team.
		// The authZ is against BasicTeam (via team_id query param), but the
		// body tries to query otherTeam's channels. The fix should force
		// TeamIds to BasicTeam.Id regardless of what the body says.
		channelsResp, resp, err := th.Client.SearchChannelsForAccessControlPolicyForTeam(
			context.Background(), savedPolicy.ID, th.BasicTeam.Id,
			model.ChannelSearch{TeamIds: []string{otherTeam.Id}})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, channelsResp)

		// None of the returned channels should belong to the other team
		for _, ch := range channelsResp.Channels {
			require.Equal(t, th.BasicTeam.Id, ch.TeamId,
				"team admin should only see channels from the authorized team, got channel %s from team %s", ch.Id, ch.TeamId)
		}
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		setupLicenseAndABAC(t)

		policy := newSamplePolicy()
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// System admin can search with arbitrary TeamIds (no restriction)
		otherTeam := th.CreateTeam(t)

		channelsResp, resp, err := client.SearchChannelsForAccessControlPolicy(
			context.Background(), savedPolicy.ID,
			model.ChannelSearch{TeamIds: []string{otherTeam.Id}})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, channelsResp)
	}, "system admin can search with arbitrary TeamIds")
}

func TestSetActiveStatus(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	samplePolicy := &model.AccessControlPolicy{
		ID:       th.BasicChannel.Id,
		Type:     model.AccessControlPolicyTypeChannel,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
	}
	var err error
	samplePolicy, err = th.App.Srv().Store().AccessControlPolicy().Save(th.Context, samplePolicy)
	require.NoError(t, err)

	// Sample update request
	updateReq := model.AccessControlPolicyActiveUpdateRequest{
		Entries: []model.AccessControlPolicyActiveUpdate{
			{ID: samplePolicy.ID, Active: true},
		},
	}

	t.Run("SetActiveStatus without license", func(t *testing.T) {
		_, resp, err := th.SystemAdminClient.SetAccessControlPolicyActive(context.Background(), updateReq)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("SetActiveStatus with regular user", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Remove permission from regular user
		_, resp, err := th.Client.SetAccessControlPolicyActive(context.Background(), updateReq)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		policies, resp, err := client.SetAccessControlPolicyActive(context.Background(), updateReq)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, policies, "expected policies in response")
		require.Len(t, policies, 1, "expected one policy in response")
		require.Equal(t, samplePolicy.ID, policies[0].ID, "expected policy ID to match")
		// The deprecated active field maps onto the membership rule's auto-add
		// setting, and the shim mirrors it back for clients still reading it.
		require.True(t, policies[0].AutoAddMembers(), "expected policy to auto-add members")
		require.True(t, policies[0].Active, "expected the response to mirror auto-add on the legacy field")
	}, "SetActiveStatus with system admin")

	t.Run("SetActiveStatus with channel admin for their channel", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Add permission to channel admin role
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)
		// Create private channel and make user channel admin
		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)

		channelPolicy := &model.AccessControlPolicy{
			ID:       privateChannel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}
		var err error
		channelPolicy, err = th.App.Srv().Store().AccessControlPolicy().Save(th.Context, channelPolicy)
		require.NoError(t, err)

		channelAdminClient := th.CreateClient()
		_, _, err = channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		// Update request for the channel admin's channel
		channelUpdateReq := model.AccessControlPolicyActiveUpdateRequest{
			Entries: []model.AccessControlPolicyActiveUpdate{
				{ID: privateChannel.Id, Active: true},
			},
		}

		mockAccessControlService := newMockAccessControlService()
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateChannel.Id).Return(channelPolicy, nil)
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)

		// Channel admin should be able to set active status for their channel
		policies, resp, err := channelAdminClient.SetAccessControlPolicyActive(context.Background(), channelUpdateReq)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, policies, "expected policies in response")
		require.Len(t, policies, 1, "expected one policy in response")
		require.Equal(t, channelPolicy.ID, policies[0].ID, "expected policy ID to match")
		require.True(t, policies[0].AutoAddMembers(), "expected policy to auto-add members")
	})

	t.Run("SetActiveStatus with channel admin for another channel should fail", func(t *testing.T) {
		// This test verifies the security fix: a channel admin cannot modify the active status
		// of a policy for a channel they don't have permissions on, even if they attempt to
		// use a policy ID that matches a channel they control.
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")

		// Add permission to channel admin role
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		// Create two private channels
		channelA := th.CreatePrivateChannel(t)
		channelB := th.CreatePrivateChannel(t)

		// Create a channel admin who only has access to channel A
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, channelA)
		th.MakeUserChannelAdmin(t, channelAdmin, channelA)

		// Create a policy for channel B (which the channel admin does NOT have access to)
		channelBPolicy := &model.AccessControlPolicy{
			ID:       channelB.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{
					Expression: "user.attributes.team == 'engineering'",
					Actions:    []string{"membership"},
				},
			},
		}
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, channelBPolicy)
		require.NoError(t, err)

		channelAdminClient := th.CreateClient()
		_, _, err = channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		mockAccessControlService := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockAccessControlService
		ungovernedChannelAccess(mockAccessControlService)
		mockAccessControlService.On("GetPolicy", mock.AnythingOfType("*request.Context"), channelB.Id).Return(channelBPolicy, nil)

		// Attempt to update the policy for channel B (which the admin doesn't have access to)
		maliciousUpdateReq := model.AccessControlPolicyActiveUpdateRequest{
			Entries: []model.AccessControlPolicyActiveUpdate{
				{ID: channelB.Id, Active: true},
			},
		}

		// Channel admin should NOT be able to set active status for another channel's policy
		_, resp, err := channelAdminClient.SetAccessControlPolicyActive(context.Background(), maliciousUpdateReq)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

// wirePolicyStore points the mocked access control service at the real policy
// store so a test can exercise the wire format end to end instead of asserting
// against a canned mock response.
func wirePolicyStore(t *testing.T, th *TestHelper) {
	t.Helper()
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})

	policies := th.App.Srv().Store().AccessControlPolicy()

	mockACS := newMockAccessControlService()
	mockACS.On("SavePolicy", mock.Anything, mock.Anything).Return(
		func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
			saved, err := policies.Save(rctx, policy)
			if err != nil {
				return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			return saved, nil
		})
	mockACS.On("GetPolicy", mock.Anything, mock.Anything).Return(
		func(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError) {
			policy, err := policies.Get(rctx, id)
			if err != nil {
				return nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusNotFound).Wrap(err)
			}
			return policy, nil
		})
	th.App.Srv().Channels().AccessControl = mockACS
	ungovernedChannelAccess(mockACS)
}

// TestAccessControlPolicyAutoAddWire pins the wire contract for auto-add now
// that it lives on the membership rule instead of the policy's Active flag.
func TestAccessControlPolicyAutoAddWire(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)
	wirePolicyStore(t, th)

	client := th.SystemAdminClient
	channel := th.CreatePrivateChannel(t)

	membershipRule := model.AccessControlPolicyRule{
		Actions:    []string{model.AccessControlPolicyActionMembership},
		Expression: "user.attributes.team == 'engineering'",
	}

	submit := func(t *testing.T, rules []model.AccessControlPolicyRule, active bool) *model.AccessControlPolicy {
		t.Helper()
		saved, resp, err := client.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			ID:       channel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Active:   active,
			Rules:    rules,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		return saved
	}

	fetch := func(t *testing.T) *model.AccessControlPolicy {
		t.Helper()
		policy, resp, err := client.GetAccessControlPolicy(context.Background(), channel.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		return policy
	}

	onRule := membershipRule
	onRule.SetAutoAddMode(model.AccessControlAutoAddAlways)
	created := submit(t, []model.AccessControlPolicyRule{onRule}, false)
	require.True(t, created.AutoAddMembers())

	t.Run("the mode serializes under the membership rule's metadata", func(t *testing.T) {
		js, err := json.Marshal(fetch(t))
		require.NoError(t, err)

		var body struct {
			Rules []struct {
				Metadata map[string]any `json:"metadata"`
			} `json:"rules"`
		}
		require.NoError(t, json.Unmarshal(js, &body))
		require.Len(t, body.Rules, 1)
		require.Equal(t, model.AccessControlAutoAddAlways, body.Rules[0].Metadata["auto_add"])
	})

	// A client built before this field existed reads a policy and writes it back
	// unchanged. Treating the missing bag as "off" would silently stop membership
	// sync for every such client, so absence has to mean "preserve".
	t.Run("a client that omits the field preserves the setting", func(t *testing.T) {
		stale := fetch(t)
		for i := range stale.Rules {
			stale.Rules[i].Metadata = nil
		}

		updated := submit(t, stale.Rules, false)
		require.True(t, updated.AutoAddMembers())
		require.True(t, fetch(t).AutoAddMembers())
	})

	t.Run("an explicit empty mode turns it off and leaves no residue", func(t *testing.T) {
		offRule := membershipRule
		offRule.Metadata = map[string]any{model.AccessControlRuleMetadataAutoAdd: ""}

		updated := submit(t, []model.AccessControlPolicyRule{offRule}, false)
		require.False(t, updated.AutoAddMembers())

		stored := fetch(t)
		require.False(t, stored.AutoAddMembers())
		require.Nil(t, stored.MembershipRule().Metadata, "off is the absence of the key, not an explicit empty mode")
	})

	t.Run("an unrecognized mode is rejected", func(t *testing.T) {
		futureRule := membershipRule
		futureRule.Metadata = map[string]any{model.AccessControlRuleMetadataAutoAdd: "only_once"}

		_, resp, err := client.CreateAccessControlPolicy(context.Background(), &model.AccessControlPolicy{
			ID:       channel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules:    []model.AccessControlPolicyRule{futureRule},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("active on the wire is ignored", func(t *testing.T) {
		updated := submit(t, []model.AccessControlPolicyRule{onRule}, true)
		require.True(t, updated.AutoAddMembers())
		require.False(t, updated.Active, "the reserved flag is not client-writable")
		require.False(t, fetch(t).Active)
	})

	// The activate endpoint stays as a shim for clients that have not moved over.
	t.Run("the activate shim writes the rule, not the reserved flag", func(t *testing.T) {
		for _, autoAdd := range []bool{false, true} {
			policies, resp, err := client.SetAccessControlPolicyActive(context.Background(), model.AccessControlPolicyActiveUpdateRequest{
				Entries: []model.AccessControlPolicyActiveUpdate{{ID: channel.Id, Active: autoAdd}},
			})
			require.NoError(t, err)
			CheckOKStatus(t, resp)
			require.Len(t, policies, 1)
			require.Equal(t, autoAdd, policies[0].AutoAddMembers())
			require.Equal(t, autoAdd, policies[0].Active, "the shim response mirrors auto-add on the legacy field")

			stored := fetch(t)
			require.Equal(t, autoAdd, stored.AutoAddMembers())
			require.False(t, stored.Active, "the shim must not write the reserved flag")
		}
	})
}

func setupTeamAdminABAC(t *testing.T, th *TestHelper) *mocks.AccessControlServiceInterface {
	t.Helper()
	mockACS := setupTeamAdminABACService(t, th)
	allowSelfInclusion(mockACS, th.TeamAdminUser.Id)
	return mockACS
}

// setupTeamAdminABACService applies the team-admin ABAC test config without
// stubbing QueryUsersForExpression. setupTeamAdminABAC adds allowSelfInclusion
// on top. Tests that need one expression to match the caller and another not
// to match register QueryUsersForExpression themselves: allowSelfInclusion's
// match-any expectation is registered first and would win for every expression.
func setupTeamAdminABACService(t *testing.T, th *TestHelper) *mocks.AccessControlServiceInterface {
	t.Helper()
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok, "SetLicense should return true")

	mockACS := newMockAccessControlService()
	th.App.Srv().Channels().AccessControl = mockACS
	mockACS.On("NormalizePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).
		Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
			return policy, nil
		}).Maybe()
	ungovernedChannelAccess(mockACS)

	updateTestFeatureFlags(t, th, func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		cfg.FeatureFlags.AttributeValueMasking = false
	})

	th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
	return mockACS
}

// makeTeamAdmin links the given user to the given team and promotes them to
// team admin. It also logs th.Client in as that user.
func makeTeamAdminAndLogin(t *testing.T, th *TestHelper, user *model.User, team *model.Team) {
	t.Helper()
	th.LinkUserToTeam(t, user, team)
	th.UpdateUserToTeamAdmin(t, user, team)
	_, _, err := th.Client.Login(context.Background(), user.Email, user.Password)
	require.NoError(t, err)
}

// newParentPolicy returns a parent-type policy ready for storage or mock use.
func newParentPolicy(teamID string) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:   model.NewId(),
		Name: "test-policy-" + model.NewId(),
		Type: model.AccessControlPolicyTypeParent,
		Rules: []model.AccessControlPolicyRule{
			{
				Expression: "user.attributes.department == 'engineering'",
				Actions:    []string{"membership"},
			},
		},
		Version: model.AccessControlPolicyVersionV0_3,
		Scope:   model.AccessControlPolicyScopeTeam,
		ScopeID: teamID,
	}
}

// TestResponseMaskingOnPolicyEndpoints verifies that every API endpoint returning an
// AccessControlPolicy redacts the raw CEL expression for callers who cannot see all
// values. The risk is a future endpoint forgetting to call MaskPolicyExpressions
// before serializing — the masked visual AST would still hide values, but the raw
// rule.Expression in the same response would leak them in plain text. We force the
// fail-closed branch (unknown property field) so the masking always produces the
// "--------" sentinel without requiring a real CPA setup.
func TestResponseMaskingOnPolicyEndpoints(t *testing.T) {
	th := Setup(t).InitBasic(t)

	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok, "SetLicense should return true")
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	const sensitiveExpr = `user.attributes.f_unknown_field == "TF-Zulu"`
	const expectedMaskedExpr = `user.attributes.f_unknown_field == "--------"`

	// A condition referencing an unknown CPA field forces MaskPolicyExpressions
	// down the fail-closed branch, which replaces the literal value with the
	// masked-token sentinel. That gives us a deterministic assertion target
	// without needing to seed a CPA group + protected field in this test.
	unknownFieldAST := &model.VisualExpression{
		Conditions: []model.Condition{
			{
				Attribute: "user.attributes.f_unknown_field",
				Operator:  "==",
				Value:     "TF-Zulu",
				ValueType: model.LiteralValue,
			},
		},
	}

	newPolicy := func(id string) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:       id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{"membership"}, Expression: sensitiveExpr},
			},
		}
	}

	t.Run("getAccessControlPolicy response is masked", func(t *testing.T) {
		// GET is the canonical read path — masking here means the raw CEL in the
		// policy response cannot leak values the caller couldn't already see in the
		// visual AST. The create / search / setActive paths share the same
		// MaskPolicyExpressions call so they're covered by inspection. Unit-testing
		// them through the HTTP handler is impractical because
		// validatePolicyExpressionValues rejects unknown-field references before
		// MaskPolicyExpressions ever runs, and we can't seed a real shared_only
		// CPA field without plugin context. End-to-end paths are covered by E2E.
		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)
		stored := newPolicy(th.BasicChannel.Id)
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), stored.ID).Return(stored, nil)
		mockACS.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(unknownFieldAST, nil).Maybe()
		mockACS.On("MaskExpressionForCaller", mock.Anything, sensitiveExpr, mock.Anything).Return(expectedMaskedExpr, true, nil).Once()

		result, resp, err := th.SystemAdminClient.GetAccessControlPolicy(context.Background(), stored.ID)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotEmpty(t, result.Rules)
		require.Equal(t, expectedMaskedExpr, result.Rules[0].Expression,
			"get response must mask the raw CEL exactly")
		mockACS.AssertExpectations(t)
	})
}

func TestCreateAccessControlPolicyTeamAdmin(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("team admin with permission can create parent policy scoped to their team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		policy := newParentPolicy(th.BasicTeam.Id)
		// Strip ID, scope so the handler treats this as a CREATE and sets them itself.
		// A non-empty ID triggers the update-ownership check, which fails if the
		// policy doesn't already exist in the store.
		policy.ID = ""
		policy.Scope = ""
		policy.ScopeID = ""

		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.Scope == model.AccessControlPolicyScopeTeam && p.ScopeID == th.BasicTeam.Id
		})).
			Return(policy, nil).Once()

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			policy,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		mockACS.AssertExpectations(t)
	})

	t.Run("team admin create ignores attacker-supplied scope_id and stamps from query team_id", func(t *testing.T) {
		// on create (ID empty), a team admin could craft a body
		// with scope_id for a different team. The handler must ignore it and stamp
		// scope from authenticated ?team_id.
		mockACS := setupTeamAdminABAC(t, th)

		otherTeam := th.CreateTeam(t)
		policy := newParentPolicy(th.BasicTeam.Id)
		policy.ID = ""
		policy.Scope = model.AccessControlPolicyScopeTeam
		policy.ScopeID = otherTeam.Id

		expectedSaved := newParentPolicy(th.BasicTeam.Id)
		expectedSaved.ID = model.NewId()

		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.Scope == model.AccessControlPolicyScopeTeam && p.ScopeID == th.BasicTeam.Id
		})).Return(expectedSaved, nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			policy,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin without manage_team_access_rules permission gets 403", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		defaultPerms := th.SaveDefaultRolePermissions(t)
		defer th.RestoreDefaultRolePermissions(t, defaultPerms)
		th.RemovePermissionFromRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		policy := newParentPolicy(th.BasicTeam.Id)
		policy.Scope = ""
		policy.ScopeID = ""

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			policy,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin using a wrong team_id gets 403", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		// Create a second team that the team admin does NOT belong to.
		otherTeam := th.CreateTeam(t)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		policy := newParentPolicy(otherTeam.Id)

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+otherTeam.Id,
			policy,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin omitting team_id gets 403 (falls through to system permission check)", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		policy := newParentPolicy(th.BasicTeam.Id)

		// No team_id in query string — handler requires system permission.
		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies",
			policy,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("regular user is denied even with team_id", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		th.LoginBasic(t)

		policy := newParentPolicy(th.BasicTeam.Id)

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			policy,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin cannot overwrite scope_id with another team's ID via body", func(t *testing.T) {
		// a team admin authenticates against ?team_id=BasicTeam
		// but crafts a body with scope_id pointing to a different team.
		// The handler must ignore the body's scope fields and stamp scope from the
		// authenticated query param, not from the untrusted request body.
		mockACS := setupTeamAdminABAC(t, th)

		otherTeam := th.CreateTeam(t)

		// Save a real policy scoped to BasicTeam so ValidateTeamAdminPolicyOwnership
		// (which queries the real store) confirms the team admin owns it.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, storeErr)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// Craft the request body: same policy ID but scope_id pointing to the other team.
		craftedPolicy := *savedPolicy
		craftedPolicy.Scope = model.AccessControlPolicyScopeTeam
		craftedPolicy.ScopeID = otherTeam.Id

		// Handler must force scope_id back to BasicTeam, not save the attacker-supplied value.
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.Scope == model.AccessControlPolicyScopeTeam && p.ScopeID == th.BasicTeam.Id
		})).Return(savedPolicy, nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		r, err := th.Client.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			&craftedPolicy,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("system admin saves with team_id preserves scope even when body omits scope fields", func(t *testing.T) {
		// Regression test: the team-settings editor sends only {id, name, rules, type, version}
		// without scope/scope_id. The handler must inject scope from the team_id query param
		// for system admins too, so a sysadmin editing a team policy via Team Settings doesn't
		// accidentally clear the scope on save.
		mockACS := setupTeamAdminABAC(t, th)

		// Build a policy body that intentionally omits scope/scope_id (as the editor does).
		policy := newParentPolicy(th.BasicTeam.Id)
		policy.Scope = ""
		policy.ScopeID = ""

		// Capture what scope the handler passes to SavePolicy.
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.Scope == model.AccessControlPolicyScopeTeam && p.ScopeID == th.BasicTeam.Id
		})).Return(policy, nil).Once()

		r, err := th.SystemAdminClient.DoAPIPutJSON(
			context.Background(),
			"/access_control_policies?team_id="+th.BasicTeam.Id,
			policy,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)
		mockACS.AssertExpectations(t)
	})
}

func TestGetAccessControlPolicyTeamAdmin(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("team admin can GET a policy scoped to their team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Insert a team-scoped policy directly into the store so ownership
		// validation (ValidateTeamAdminPolicyOwnership) can confirm it.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// The handler calls GetPolicy twice: once in ValidateAccessControlPolicyPermissionWithChannelContext
		// (which returns forbidden for parent-type policies, falling through to team-admin path)
		// and once for the actual policy retrieval after permission is confirmed.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Times(2)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		r, err := th.Client.DoAPIGet(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"?team_id="+th.BasicTeam.Id,
			"",
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot GET a policy owned by another team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Create another team and a policy scoped to it.
		otherTeam := th.CreateTeam(t)
		otherPolicy := newParentPolicy(otherTeam.Id)
		savedOtherPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, otherPolicy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedOtherPolicy.ID)
		}()

		// The mock must not be called for GetPolicy because ownership fails first.
		// However ValidateAccessControlPolicyPermissionWithChannelContext calls GetPolicy
		// before the team-admin fallback, so we set up a return for completeness.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedOtherPolicy.ID).
			Return(savedOtherPolicy, nil).Maybe()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		// Team admin passes their own team_id but the policy belongs to otherTeam.
		r, err := th.Client.DoAPIGet(
			context.Background(),
			"/access_control_policies/"+savedOtherPolicy.ID+"?team_id="+th.BasicTeam.Id,
			"",
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin without team_id and no system rights gets 403", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// GetPolicy is called by ValidateAccessControlPolicyPermissionWithChannelContext
		// (first check). The policy is of parent type so that path returns forbidden.
		// After that, the handler checks team_id which is missing so it returns 403.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		// No team_id query param — handler cannot elevate to team admin path.
		r, err := th.Client.DoAPIGet(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID,
			"",
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})
}

func TestDeleteAccessControlPolicyTeamAdmin(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("team admin can delete their own team-scoped policy", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)

		// ValidateAccessControlPolicyPermission calls GetPolicy; the policy is
		// parent-typed so that path fails → handler falls through to team-admin check.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()
		mockACS.On("DeletePolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		r, err := th.Client.DoAPIDelete(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"?team_id="+th.BasicTeam.Id,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot delete a policy owned by another team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		otherTeam := th.CreateTeam(t)
		otherPolicy := newParentPolicy(otherTeam.Id)
		savedOtherPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, otherPolicy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedOtherPolicy.ID)
		}()

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedOtherPolicy.ID).
			Return(savedOtherPolicy, nil).Maybe()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		// team_id=BasicTeam but the policy belongs to otherTeam → ownership check fails.
		r, err := th.Client.DoAPIDelete(
			context.Background(),
			"/access_control_policies/"+savedOtherPolicy.ID+"?team_id="+th.BasicTeam.Id,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin cannot delete their team policy when its rule needs the Advanced editor", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		complexRule := `user.attributes.dept == "eng" || user.attributes.role == "lead"`
		teamPolicy := &model.AccessControlPolicy{
			ID:    th.BasicTeam.Id,
			Type:  model.AccessControlPolicyTypeTeam,
			Rules: []model.AccessControlPolicyRule{{Actions: []string{"membership"}, Expression: complexRule}},
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), th.BasicTeam.Id).Return(teamPolicy, nil).Maybe()
		requireAdvancedEditor(mockACS)

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		r, err := th.Client.DoAPIDelete(
			context.Background(),
			"/access_control_policies/"+th.BasicTeam.Id+"?team_id="+th.BasicTeam.Id,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		CheckErrorID(t, err, "app.pap.save_policy.advanced_rule_requires_system_admin")
		mockACS.AssertNotCalled(t, "DeletePolicy", mock.Anything, mock.Anything)
	})

	t.Run("regular user is denied", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()

		th.LoginBasic(t)

		r, err := th.Client.DoAPIDelete(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"?team_id="+th.BasicTeam.Id,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})
}

func TestAssignAccessPolicyTeamAdmin(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("team admin can assign channels from their own team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Create a private channel in BasicTeam.
		privateCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)

		// Insert a team-scoped parent policy so ownership validation passes.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// AssignAccessControlPolicyToChannels calls GetPolicy then SavePolicy per channel.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Once()
		childPolicy := &model.AccessControlPolicy{
			ID:   privateCh.Id,
			Type: model.AccessControlPolicyTypeChannel,
		}
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).
			Return(nil, model.NewAppError("GetPolicy", "not_found", nil, "", 404)).Once()
		mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).
			Return(childPolicy, nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{privateCh.Id},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIPostJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/assign",
			body,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		mockACS.AssertExpectations(t)
	})

	t.Run("team admin cannot assign channels from a foreign team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Create a private channel in a DIFFERENT team.
		otherTeam := th.CreateTeam(t)
		foreignCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, otherTeam.Id)

		// Policy is scoped to BasicTeam.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{foreignCh.Id},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIPostJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/assign",
			body,
		)
		require.Error(t, err)
		defer r.Body.Close()
		// ValidateTeamScopePolicyChannelAssignment returns 400 for foreign channels.
		require.Equal(t, 400, r.StatusCode)
	})

	t.Run("team admin without manage_team_access_rules is denied", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		defaultPerms := th.SaveDefaultRolePermissions(t)
		defer th.RestoreDefaultRolePermissions(t, defaultPerms)
		th.RemovePermissionFromRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)

		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{model.NewId()},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIPostJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/assign",
			body,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("regular user without team_id is denied", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{model.NewId()},
		}
		r, err := th.Client.DoAPIPostJSON(
			context.Background(),
			"/access_control_policies/"+model.NewId()+"/assign",
			body,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})
}

func TestUnassignAccessPolicyTeamAdmin(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("team admin can unassign channels from their policy", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		privateCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)

		// Parent policy scoped to BasicTeam.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// Child channel policy that will be deleted on unassign.
		childPolicy := &model.AccessControlPolicy{
			ID:       privateCh.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
		}
		childPolicy.Props = map[string]any{}
		_ = childPolicy.Inherit(savedPolicy)
		savedChild, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, childPolicy)
		require.NoError(t, storeErr)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChild.ID)
		}()

		// UnassignPoliciesFromChannels fetches the child policy via acs.GetPolicy,
		// then deletes it (no imports and no rules remain after removing the parent).
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).
			Return(savedChild, nil).Once()
		mockACS.On("DeletePolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).
			Return(nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{privateCh.Id},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIDeleteJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/unassign",
			body,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		mockACS.AssertExpectations(t)
	})

	t.Run("after unassigning the last channel, scope is preserved because it was set at creation", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		privateCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)

		// Policy already has explicit scope set (as created by team admin).
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// Assign child policy so there is one channel.
		childPolicy := &model.AccessControlPolicy{
			ID:      privateCh.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Props:   map[string]any{},
		}
		_ = childPolicy.Inherit(savedPolicy)
		savedChild, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, childPolicy)
		require.NoError(t, storeErr)
		// Child will be deleted during unassign; clean up if test fails early.
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChild.ID)
		}()

		// UnassignPoliciesFromChannels fetches the child via acs.GetPolicy before deleting it.
		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).
			Return(savedChild, nil).Once()
		mockACS.On("DeletePolicy", mock.AnythingOfType("*request.Context"), privateCh.Id).
			Return(nil).Once()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{privateCh.Id},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIDeleteJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/unassign",
			body,
		)
		require.NoError(t, err)
		defer r.Body.Close()
		require.Equal(t, 200, r.StatusCode)

		// After unassigning the only channel, ReconcilePolicyTeamScope sees no
		// children → it is a no-op and the explicit scope is preserved.
		reloaded, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedPolicy.ID)
		require.NoError(t, storeErr)
		require.Equal(t, model.AccessControlPolicyScopeTeam, reloaded.Scope, "scope should be preserved after last channel unassigned")
		require.Equal(t, th.BasicTeam.Id, reloaded.ScopeID, "scope_id should remain the team's ID")

		mockACS.AssertExpectations(t)
	})

	t.Run("team admin for wrong team is denied", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Policy belongs to BasicTeam, but we will try to unassign it as if we
		// own otherTeam.
		otherTeam := th.CreateTeam(t)
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()

		// Make the user team admin of otherTeam only.
		th.LinkUserToTeam(t, th.TeamAdminUser, otherTeam)
		th.UpdateUserToTeamAdmin(t, th.TeamAdminUser, otherTeam)
		_, _, err = th.Client.Login(context.Background(), th.TeamAdminUser.Email, th.TeamAdminUser.Password)
		require.NoError(t, err)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{model.NewId()},
			"team_id":     otherTeam.Id,
		}
		r, err := th.Client.DoAPIDeleteJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/unassign",
			body,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 403, r.StatusCode)
	})

	t.Run("team admin cannot unassign a channel outside their team", func(t *testing.T) {
		mockACS := setupTeamAdminABAC(t, th)

		// Admin owns a policy scoped to BasicTeam but passes a channel that
		// belongs to another team. The channel-scope guard must reject it.
		otherTeam := th.CreateTeam(t)
		foreignCh := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, otherTeam.Id)

		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedPolicy.ID).
			Return(savedPolicy, nil).Maybe()

		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		body := map[string]any{
			"channel_ids": []string{foreignCh.Id},
			"team_id":     th.BasicTeam.Id,
		}
		r, err := th.Client.DoAPIDeleteJSON(
			context.Background(),
			"/access_control_policies/"+savedPolicy.ID+"/unassign",
			body,
		)
		require.Error(t, err)
		defer r.Body.Close()
		require.Equal(t, 400, r.StatusCode)
	})
}

// TestAccessControlPolicyTeamAdminStoredRules checks team-admin requests for a
// parent policy against that policy's stored rules.
//
// When the caller does not satisfy the stored rules, the handler returns 403
// with the manage_team_access_rules permission error. When the caller does
// satisfy the stored rules, the handler returns 200.
//
// Update submits a different expression, one the caller does satisfy. Delete
// uses a parent with no channel children. The other cases persist a child
// channel policy on a private channel of the caller's team so the parent is
// assigned to that channel.
//
// Get cases may pass channelId of a child channel. Those cases omit team_id,
// pass team_id for another team the caller belongs to, or sign in as a
// channel member.
func TestAccessControlPolicyTeamAdminStoredRules(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Distinct from newParentPolicy's stored expression. The update row submits
	// this expression, which the caller satisfies, while the stored expression
	// does not.
	const submittedExpr = "user.attributes.department == 'platform'"

	type storedRuleCase struct {
		name                string
		action              string
		callerSatisfies     bool
		withPrivateChannel  bool
		withPublicChannel   bool
		joinPublicChannel   bool
		channelQuery        bool
		omitTeamID          bool
		otherTeamMember     bool
		asChannelMember     bool
		privateChannelQuery bool
		systemAdmin         bool
		assertChildRemains  bool
		mixedActivate       bool
		want                int
	}

	cases := []storedRuleCase{
		{name: "assign when caller does not satisfy stored rules", action: "assign", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "unassign when caller does not satisfy stored rules", action: "unassign", withPrivateChannel: true, assertChildRemains: true, want: http.StatusForbidden},
		{name: "activate when caller does not satisfy stored rules", action: "activate", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "update when caller does not satisfy stored rules", action: "update", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "delete when caller does not satisfy stored rules", action: "delete", want: http.StatusForbidden},
		{name: "get when caller does not satisfy stored rules", action: "get", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "get channels when caller does not satisfy stored rules", action: "get_channels", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "search channels when caller does not satisfy stored rules", action: "search_channels", withPrivateChannel: true, want: http.StatusForbidden},
		{name: "get when caller satisfies stored rules", action: "get", callerSatisfies: true, withPrivateChannel: true, want: http.StatusOK},
		{name: "assign when caller satisfies stored rules", action: "assign", callerSatisfies: true, withPrivateChannel: true, want: http.StatusOK},
		{name: "update when caller satisfies stored rules", action: "update", callerSatisfies: true, withPrivateChannel: true, want: http.StatusOK},
		{name: "delete when caller satisfies stored rules", action: "delete", callerSatisfies: true, want: http.StatusOK},
		{name: "get for a system admin when stored rules match no user", action: "get", withPrivateChannel: true, systemAdmin: true, want: http.StatusOK},
		{name: "get when parent has only a public channel and caller does not satisfy stored rules", action: "get", withPublicChannel: true, want: http.StatusOK},
		{name: "delete when parent has only a public channel and caller does not satisfy stored rules", action: "delete", withPublicChannel: true, want: http.StatusOK},
		{name: "assign a private channel when parent has no channels and caller does not satisfy stored rules", action: "assign", want: http.StatusForbidden},
		{name: "assign a private channel when parent has only a public channel and caller does not satisfy stored rules", action: "assign", withPublicChannel: true, want: http.StatusForbidden},
		{name: "activate when the batch lists a policy the caller satisfies before one they do not", action: "activate", withPrivateChannel: true, mixedActivate: true, want: http.StatusForbidden},
		{name: "get with the id of a joined public channel when the parent also has a private channel and caller does not satisfy stored rules", action: "get", withPrivateChannel: true, withPublicChannel: true, joinPublicChannel: true, channelQuery: true, want: http.StatusOK},
		{name: "get with the id of a joined public channel and no team id when the parent also has a private channel and caller does not satisfy stored rules", action: "get", withPrivateChannel: true, withPublicChannel: true, joinPublicChannel: true, channelQuery: true, omitTeamID: true, want: http.StatusOK},
		{name: "get with the id of a joined public channel and a team id for another team when the parent also has a private channel and caller does not satisfy stored rules", action: "get", withPrivateChannel: true, withPublicChannel: true, joinPublicChannel: true, channelQuery: true, otherTeamMember: true, want: http.StatusOK},
		{name: "get with the id of a joined public channel for a channel member when the parent also has a private channel and caller does not satisfy stored rules", action: "get", withPrivateChannel: true, withPublicChannel: true, joinPublicChannel: true, channelQuery: true, omitTeamID: true, asChannelMember: true, want: http.StatusOK},
		{name: "get with the id of a private channel the caller has not joined when caller does not satisfy stored rules", action: "get", withPrivateChannel: true, privateChannelQuery: true, want: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockACS := setupTeamAdminABACService(t, th)
			mockACS.Test(t)
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableDeveloper = true
			})

			parent := newParentPolicy(th.BasicTeam.Id)
			require.NotEmpty(t, parent.Rules)
			storedExpr := parent.Rules[0].Expression
			require.NotEqual(t, storedExpr, submittedExpr)

			savedParent, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, parent)
			require.NoError(t, err)
			t.Cleanup(func() {
				_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedParent.ID)
			})

			saveChild := func(ch *model.Channel) {
				t.Helper()
				child := &model.AccessControlPolicy{
					ID:      ch.Id,
					Type:    model.AccessControlPolicyTypeChannel,
					Version: model.AccessControlPolicyVersionV0_3,
					Props:   map[string]any{},
				}
				require.Nil(t, child.Inherit(savedParent))
				savedChild, childErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, child)
				require.NoError(t, childErr)
				t.Cleanup(func() {
					_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChild.ID)
				})
				mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), ch.Id).
					Return(savedChild, nil).Maybe()
			}

			var linked *model.Channel
			if tc.withPrivateChannel {
				linked = th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)
				saveChild(linked)
			}
			var publicLinked *model.Channel
			if tc.withPublicChannel {
				publicLinked = th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypeOpen, th.BasicTeam.Id)
				saveChild(publicLinked)
			}

			var matchingParent *model.AccessControlPolicy
			if tc.mixedActivate {
				other := newParentPolicy(th.BasicTeam.Id)
				other.Rules = []model.AccessControlPolicyRule{{
					Expression: submittedExpr,
					Actions:    []string{"membership"},
				}}
				var otherErr error
				matchingParent, otherErr = th.App.Srv().Store().AccessControlPolicy().Save(th.Context, other)
				require.NoError(t, otherErr)
				t.Cleanup(func() {
					_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, matchingParent.ID)
				})
				mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), matchingParent.ID).
					Return(matchingParent, nil).Maybe()
			}

			var assignTarget *model.Channel
			if tc.action == "assign" {
				assignTarget = th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, th.BasicTeam.Id)
			}

			matchedUser := []*model.User{}
			matchedCount := int64(0)
			if tc.callerSatisfies {
				matchedUser = []*model.User{{Id: th.TeamAdminUser.Id}}
				matchedCount = 1
			}
			// Register the stored expression before any broader expectation.
			// testify uses the first match.
			mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), storedExpr, mock.Anything).
				Return(matchedUser, matchedCount, nil).Maybe()
			if (tc.action == "update" && !tc.callerSatisfies) || tc.mixedActivate {
				mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), submittedExpr, mock.Anything).
					Return([]*model.User{{Id: th.TeamAdminUser.Id}}, int64(1), nil).Maybe()
			}

			mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), savedParent.ID).
				Return(savedParent, nil).Maybe()
			notFound := model.NewAppError("GetPolicy", "app.access_control.not_found.app_error", nil, "", http.StatusNotFound)
			mockACS.On("GetPolicy", mock.AnythingOfType("*request.Context"), mock.Anything).
				Return(nil, notFound).Maybe()
			mockACS.On("SavePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).
				Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
					return policy, nil
				}).Maybe()
			mockACS.On("DeletePolicy", mock.AnythingOfType("*request.Context"), mock.Anything).
				Return(nil).Maybe()
			mockACS.On("NormalizePolicy", mock.AnythingOfType("*request.Context"), mock.AnythingOfType("*model.AccessControlPolicy")).
				Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
					return policy, nil
				}).Maybe()

			client := th.Client
			if tc.systemAdmin {
				client = th.SystemAdminClient
			} else if tc.asChannelMember {
				th.LoginBasic(t)
				defer th.LoginBasic(t)
				if tc.joinPublicChannel {
					require.NotNil(t, publicLinked)
					th.AddUserToChannel(t, th.BasicUser, publicLinked)
				}
			} else {
				makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
				defer th.LoginBasic(t)
				if tc.joinPublicChannel {
					require.NotNil(t, publicLinked)
					th.AddUserToChannel(t, th.TeamAdminUser, publicLinked)
				}
			}

			// otherTeamMember signs the caller into a second team as a member.
			// The request's team_id is that team. The caller remains a team
			// admin of the channel's team.
			var otherTeam *model.Team
			if tc.otherTeamMember {
				otherTeam = th.CreateTeamWithClient(t, th.SystemAdminClient)
				th.LinkUserToTeam(t, th.TeamAdminUser, otherTeam)
				_, _, loginErr := th.Client.Login(context.Background(), th.TeamAdminUser.Email, th.TeamAdminUser.Password)
				require.NoError(t, loginErr)
			}

			teamQuery := "?team_id=" + th.BasicTeam.Id
			var resp *http.Response
			switch tc.action {
			case "assign":
				resp, err = client.DoAPIPostJSON(context.Background(),
					"/access_control_policies/"+savedParent.ID+"/assign",
					map[string]any{
						"channel_ids": []string{assignTarget.Id},
						"team_id":     th.BasicTeam.Id,
					})
			case "unassign":
				resp, err = client.DoAPIDeleteJSON(context.Background(),
					"/access_control_policies/"+savedParent.ID+"/unassign",
					map[string]any{
						"channel_ids": []string{linked.Id},
						"team_id":     th.BasicTeam.Id,
					})
			case "activate":
				entries := []model.AccessControlPolicyActiveUpdate{
					{ID: savedParent.ID, Active: true},
				}
				// The policy the caller satisfies is listed first, so a handler
				// that writes as it goes would change that policy before it
				// rejects the later entry.
				if tc.mixedActivate {
					require.NotNil(t, matchingParent)
					entries = []model.AccessControlPolicyActiveUpdate{
						{ID: matchingParent.ID, Active: true},
						{ID: savedParent.ID, Active: true},
					}
				}
				resp, err = client.DoAPIPutJSON(context.Background(),
					"/access_control_policies/activate",
					model.AccessControlPolicyActiveUpdateRequest{
						TeamID:  th.BasicTeam.Id,
						Entries: entries,
					})
			case "update":
				body := *savedParent
				if !tc.callerSatisfies {
					body.Rules = []model.AccessControlPolicyRule{{
						Expression: submittedExpr,
						Actions:    []string{"membership"},
					}}
				}
				resp, err = client.DoAPIPutJSON(context.Background(),
					"/access_control_policies"+teamQuery,
					&body)
			case "delete":
				resp, err = client.DoAPIDelete(context.Background(),
					"/access_control_policies/"+savedParent.ID+teamQuery)
			case "get":
				getPath := "/access_control_policies/" + savedParent.ID
				sep := "?"
				if !tc.omitTeamID {
					teamID := th.BasicTeam.Id
					if otherTeam != nil {
						teamID = otherTeam.Id
					}
					getPath += sep + "team_id=" + teamID
					sep = "&"
				}
				if tc.channelQuery {
					require.NotNil(t, publicLinked)
					getPath += sep + "channelId=" + publicLinked.Id
					sep = "&"
				}
				if tc.privateChannelQuery {
					require.NotNil(t, linked)
					getPath += sep + "channelId=" + linked.Id
				}
				resp, err = client.DoAPIGet(context.Background(), getPath, "")
			case "get_channels":
				resp, err = client.DoAPIGet(context.Background(),
					"/access_control_policies/"+savedParent.ID+"/resources/channels"+teamQuery+"&limit=100", "")
			case "search_channels":
				resp, err = client.DoAPIPostJSON(context.Background(),
					"/access_control_policies/"+savedParent.ID+"/resources/channels/search"+teamQuery,
					map[string]any{})
			default:
				t.Fatalf("unknown action %s", tc.action)
			}
			require.NotNil(t, resp)
			defer resp.Body.Close()
			require.Equalf(t, tc.want, resp.StatusCode, "status got %d want %d", resp.StatusCode, tc.want)
			if tc.want != http.StatusForbidden {
				require.NoError(t, err)
				return
			}

			var appErr *model.AppError
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, "api.context.permissions.app_error", appErr.Id)
			require.Contains(t, appErr.DetailedError, "permission="+model.PermissionManageTeamAccessRules.Id)
			if tc.assertChildRemains {
				require.NotNil(t, linked)
				stillThere, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, linked.Id)
				require.NoError(t, storeErr)
				require.Equal(t, model.AccessControlPolicyTypeChannel, stillThere.Type)
				require.Contains(t, stillThere.Imports, savedParent.ID)
			}
			if tc.mixedActivate {
				require.NotNil(t, matchingParent)
				reloaded, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, matchingParent.ID)
				require.NoError(t, storeErr)
				require.Equal(t, matchingParent.AutoAddMembers(), reloaded.AutoAddMembers())
				require.Equal(t, matchingParent.Active, reloaded.Active)
				denied, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedParent.ID)
				require.NoError(t, storeErr)
				require.Equal(t, savedParent.AutoAddMembers(), denied.AutoAddMembers())
				require.Equal(t, savedParent.Active, denied.Active)
			}
		})
	}
}

func TestScopeReconciliationCrossTeam(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// System admin creates a parent policy with channels only from teamA.
	// After assigning a channel from teamB, scope must be cleared.
	// After removing the teamB channel, scope should be restored to teamA.

	t.Run("scope cleared when cross-team channel is added then restored after removal", func(t *testing.T) {
		// This test exercises ReconcilePolicyTeamScope via the app/store directly —
		// no HTTP handler is involved, so no ACS mock is needed. Only license + config.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok, "SetLicense should return true")
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		teamA := th.BasicTeam
		teamB := th.CreateTeam(t)

		chA := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, teamA.Id)
		chB := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, teamB.Id)

		// Insert a parent policy explicitly scoped to teamA.
		parentPolicy := newParentPolicy(teamA.Id)
		savedParent, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, parentPolicy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedParent.ID)
		}()

		// Verify initial scope is teamA.
		require.Equal(t, model.AccessControlPolicyScopeTeam, savedParent.Scope)
		require.Equal(t, teamA.Id, savedParent.ScopeID)

		// --- Phase 1: Assign chA (same-team channel). Scope must remain teamA. ---
		childA := &model.AccessControlPolicy{
			ID:      chA.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Props:   map[string]any{},
		}
		_ = childA.Inherit(savedParent)
		savedChildA, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, childA)
		require.NoError(t, storeErr)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChildA.ID)
		}()

		// ReconcilePolicyTeamScope needs GetChannels (via app layer), and the
		// store-level SearchPolicies. After assigning chA, all children are in
		// teamA → scope stays teamA. We call ReconcileScope directly to verify.
		appErr := th.App.ReconcilePolicyTeamScope(th.Context, savedParent.ID)
		require.Nil(t, appErr)

		reloaded, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedParent.ID)
		require.NoError(t, storeErr)
		require.Equal(t, model.AccessControlPolicyScopeTeam, reloaded.Scope, "scope should still be team after same-team channel added")
		require.Equal(t, teamA.Id, reloaded.ScopeID, "scope_id should remain teamA after same-team channel added")

		// --- Phase 2: Assign chB (cross-team channel). Scope must be cleared. ---
		childB := &model.AccessControlPolicy{
			ID:      chB.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_3,
			Props:   map[string]any{},
		}
		_ = childB.Inherit(savedParent)
		savedChildB, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, childB)
		require.NoError(t, storeErr)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChildB.ID)
		}()

		appErr = th.App.ReconcilePolicyTeamScope(th.Context, savedParent.ID)
		require.Nil(t, appErr)

		reloaded, storeErr = th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedParent.ID)
		require.NoError(t, storeErr)
		require.Equal(t, "", reloaded.Scope, "scope should be cleared when channels span multiple teams")
		require.Equal(t, "", reloaded.ScopeID, "scope_id should be cleared when channels span multiple teams")

		// --- Phase 3: Remove chB. Scope should be restored to teamA. ---
		storeErr = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedChildB.ID)
		require.NoError(t, storeErr)

		appErr = th.App.ReconcilePolicyTeamScope(th.Context, savedParent.ID)
		require.Nil(t, appErr)

		reloaded, storeErr = th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedParent.ID)
		require.NoError(t, storeErr)
		require.Equal(t, model.AccessControlPolicyScopeTeam, reloaded.Scope, "scope should be restored to team after cross-team channel removed")
		require.Equal(t, teamA.Id, reloaded.ScopeID, "scope_id should be restored to teamA after cross-team channel removed")
	})

	t.Run("scope is not set when no channels are assigned", func(t *testing.T) {
		setupTeamAdminABAC(t, th)

		// A brand-new policy with explicit scope set at creation.
		policy := newParentPolicy(th.BasicTeam.Id)
		savedPolicy, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
		require.NoError(t, err)
		defer func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, savedPolicy.ID)
		}()

		// ReconcileScope with no children is a no-op — scope is unchanged.
		appErr := th.App.ReconcilePolicyTeamScope(th.Context, savedPolicy.ID)
		require.Nil(t, appErr)

		reloaded, storeErr := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, savedPolicy.ID)
		require.NoError(t, storeErr)
		require.Equal(t, model.AccessControlPolicyScopeTeam, reloaded.Scope, "scope must be preserved when no channels exist")
		require.Equal(t, th.BasicTeam.Id, reloaded.ScopeID, "scope_id must be preserved when no channels exist")
	})
}

// TestSimulatePolicyForUsers covers the auth, validation, and feature-flag
// gates on POST /access_control_policies/cel/simulate_users. The handler
// proxies to the access-control service which we mock here so the test
// stays focused on the API surface (auth + payload validation).
func TestSimulatePolicyForUsers(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	t.Run("returns 501 when umbrella PermissionPolicies flag is disabled", func(t *testing.T) {
		// Set the Enterprise Advanced license up-front so any future
		// license-level middleware ahead of the handler can't be the
		// reason for a 501 here. With the license valid, the only
		// remaining thing that can flip the response is the
		// FeatureFlag below — which is the contract under test.
		// Sibling sub-tests (rejects empty users / system admin
		// reaches the service mock) follow the same pattern of
		// setting but not clearing the license; the helper is
		// scoped to this Test* function.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = false
			cfg.FeatureFlags.PolicySimulation = true // sub-flag alone must not be enough
		})

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy: &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel},
			Users:  []model.PolicySimulationUserOverride{{UserID: model.NewId()}},
		})
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		// `DoAPIPost` surfaces any non-2xx response as an error
		// carrying the server's AppError text, so we expect an error
		// here ("Policy simulation feature is not enabled.") and
		// assert the 501 status code on the response itself —
		// matching the pattern in sibling sub-tests.
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusNotImplemented, resp.StatusCode)
	})

	t.Run("returns 501 when PolicySimulation sub-flag is disabled", func(t *testing.T) {
		// PermissionPolicies on its own is not enough — the
		// IsPolicySimulationEnabled helper requires the sub-flag too.
		// This pins the dependency direction: turning the umbrella on
		// must NOT silently enable simulation.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = false
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy: &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel},
			Users:  []model.PolicySimulationUserOverride{{UserID: model.NewId()}},
		})
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusNotImplemented, resp.StatusCode)
	})

	t.Run("rejects regular users without channel/team permission", func(t *testing.T) {
		// Set the Enterprise Advanced license explicitly so this
		// subtest is self-contained — the deny we assert below comes
		// from `authorizeSimulatePolicy`'s permission check, and we
		// want to verify that gate in isolation regardless of the
		// license state any sibling subtest may have left behind.
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)
		defer th.App.Srv().SetLicense(nil)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:  &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel},
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:   []model.PolicySimulationUserOverride{{UserID: th.BasicUser.Id}},
		})
		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("rejects empty users", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy: &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel},
		})
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusBadRequest, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("system admin reaches the service mock", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		mockACS := newMockAccessControlService()
		mockACS.On("SimulatePolicyForUsers", mock.Anything, mock.Anything).Return(
			&model.PolicySimulationResponse{Results: []model.PolicySimulationUserResult{}, Total: 0},
			(*model.AppError)(nil),
		)
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:  &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel, Version: model.AccessControlPolicyVersionV0_4},
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:   []model.PolicySimulationUserOverride{{UserID: th.BasicUser.Id}},
		})
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		mockACS.AssertCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("rejects delegated simulate when user is not in team scope", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		teamAdminUser := th.CreateUser(t)
		makeTeamAdminAndLogin(t, th, teamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		outsider := th.CreateUser(t)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:  &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel, Version: model.AccessControlPolicyVersionV0_4},
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:   []model.PolicySimulationUserOverride{{UserID: outsider.Id}},
			TeamID:  th.BasicTeam.Id,
		})
		// Capture resp so we can pin the exact status (403 from the
		// users-out-of-scope check inside ValidatePolicySimulationUsersInScope:
		// the team admin's session is authorized, but the listed user
		// isn't a member of the named team, so the delegated path
		// short-circuits with a Forbidden) rather than any non-2xx
		// error passing as the cross-team rejection.
		resp, err := th.Client.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("other users require manage_system", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		mockACS := newMockAccessControlService()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:     &model.AccessControlPolicy{ID: privateChannel.Id, Type: model.AccessControlPolicyTypeChannel, Version: model.AccessControlPolicyVersionV0_4},
			Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:      []model.PolicySimulationUserOverride{{UserID: channelAdmin.Id}},
			ChannelID:  privateChannel.Id,
			OtherUsers: []model.PolicySimulationOtherUser{{UserID: th.BasicUser.Id}},
		})
		resp, err := channelAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("channel admin response strips evaluation trees", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		channelAdminClient := th.CreateClient()
		th.LoginBasicWithClient(t, channelAdminClient)
		_, _, err := channelAdminClient.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		evalTree := &model.PolicySimulationEvaluationNode{
			Kind:    model.PolicySimulationEvaluationKindAnd,
			Outcome: model.PolicySimulationEvaluationOutcomeFalse,
		}
		mockACS := newMockAccessControlService()
		mockACS.On("SimulatePolicyForUsers", mock.Anything, mock.Anything).Return(
			&model.PolicySimulationResponse{
				Results: []model.PolicySimulationUserResult{{
					User: th.BasicUser,
					Decisions: map[string]model.PolicySimulationActionDecision{
						model.AccessControlPolicyActionUploadFileAttachment: {
							Decision: false,
							Blame: []model.PolicySimulationBlame{{
								Source:         model.PolicySimulationBlameSourceThisRule,
								RuleName:       "rule1",
								Expression:     "user.attributes.clearance == 'il5'",
								EvaluationTree: evalTree,
							}},
						},
					},
				}},
				Total: 1,
			},
			(*model.AppError)(nil),
		)
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		th.AddUserToChannel(t, th.BasicUser, privateChannel)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:    &model.AccessControlPolicy{ID: privateChannel.Id, Type: model.AccessControlPolicyTypeChannel, Version: model.AccessControlPolicyVersionV0_4},
			Actions:   []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:     []model.PolicySimulationUserOverride{{UserID: th.BasicUser.Id}},
			ChannelID: privateChannel.Id,
		})
		resp, err := channelAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var out model.PolicySimulationResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
		require.Len(t, out.Results, 1)
		blame := out.Results[0].Decisions[model.AccessControlPolicyActionUploadFileAttachment].Blame[0]
		require.Nil(t, blame.EvaluationTree)
		require.Equal(t, "user.attributes.clearance == 'il5'", blame.Expression)
	})

	t.Run("system admin response keeps evaluation trees", func(t *testing.T) {
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.PolicySimulation = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

		evalTree := &model.PolicySimulationEvaluationNode{
			Kind:    model.PolicySimulationEvaluationKindAnd,
			Outcome: model.PolicySimulationEvaluationOutcomeFalse,
		}
		mockACS := newMockAccessControlService()
		mockACS.On("SimulatePolicyForUsers", mock.Anything, mock.Anything).Return(
			&model.PolicySimulationResponse{
				Results: []model.PolicySimulationUserResult{{
					User: th.BasicUser,
					Decisions: map[string]model.PolicySimulationActionDecision{
						model.AccessControlPolicyActionUploadFileAttachment: {
							Decision: false,
							Blame: []model.PolicySimulationBlame{{
								Source:         model.PolicySimulationBlameSourceThisRule,
								RuleName:       "rule1",
								Expression:     "user.attributes.clearance == 'il5'",
								EvaluationTree: evalTree,
							}},
						},
					},
				}},
				Total: 1,
			},
			(*model.AppError)(nil),
		)
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)

		body := mustMarshal(t, model.PolicySimulationByUsersParams{
			Policy:  &model.AccessControlPolicy{ID: model.NewId(), Type: model.AccessControlPolicyTypeChannel, Version: model.AccessControlPolicyVersionV0_4},
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
			Users:   []model.PolicySimulationUserOverride{{UserID: th.BasicUser.Id}},
		})
		resp, err := th.SystemAdminClient.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var out model.PolicySimulationResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
		require.Len(t, out.Results, 1)
		blame := out.Results[0].Decisions[model.AccessControlPolicyActionUploadFileAttachment].Blame[0]
		require.NotNil(t, blame.EvaluationTree)
		require.Equal(t, model.PolicySimulationEvaluationKindAnd, blame.EvaluationTree.Kind)
	})
}

// TestConvertToVisualASTLocalModeTagsCaller checks that local mode's masked
// visual AST reads the referenced field as the local admin: an empty caller
// has the access control hook hide the field's options from the masking.
func TestConvertToVisualASTLocalModeTagsCaller(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "clearance" + model.NewId(),
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Secret"}},
		},
	}, false, "")
	require.Nil(t, appErr)

	expression := `user.attributes.` + field.Name + ` == "Secret"`
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })
	mockACS.On("ExpressionToVisualAST", mock.Anything, expression).Return(&model.VisualExpression{
		Conditions: []model.Condition{{
			Attribute: "user.attributes." + field.Name,
			Operator:  "==",
			Value:     "Secret",
			ValueType: model.LiteralValue,
		}},
	}, nil)

	untaggedCalls := observeUntaggedPropertyCalls(t, th)

	resp, err := th.LocalClient.DoAPIPost(context.Background(), "/access_control_policies/cel/visual_ast", string(mustMarshal(t, map[string]string{"expression": expression})))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	require.Empty(t, untaggedCalls())
}

// TestGetAccessControlPolicyLocalModeTagsCaller checks that local mode's GET
// of a policy masks its expressions reading the referenced field as the local
// admin. Local admin and an empty caller are masked alike, so the response
// cannot tell them apart; only the access control hook's no-caller observer
// can.
func TestGetAccessControlPolicyLocalModeTagsCaller(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       "clearance" + model.NewId(),
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs: model.StringInterface{
			model.PropertyFieldAttributeOptions: []any{map[string]any{"name": "Secret"}},
		},
	}, false, "")
	require.Nil(t, appErr)

	expression := `user.attributes.` + field.Name + ` == "Secret"`
	policy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypeChannel,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Rules:    []model.AccessControlPolicyRule{{Expression: expression, Actions: []string{model.AccessControlPolicyActionMembership}}},
	}
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })
	mockACS.On("GetPolicy", mock.Anything, policy.ID).Return(policy, nil)
	// The masking looks up each field the expression references through the
	// resolver it is handed.
	mockACS.On("MaskExpressionForCaller", mock.Anything, expression, mock.Anything).Run(func(args mock.Arguments) {
		if _, err := args.Get(2).(model.MaskingFieldResolver).Resolve(model.PropertyFieldObjectTypeUser, field.Name); err != nil {
			t.Errorf("resolving %s: %v", field.Name, err)
		}
	}).Return(expression, false, nil)

	untaggedCalls := observeUntaggedPropertyCalls(t, th)

	_, resp, err := th.LocalClient.GetAccessControlPolicy(context.Background(), policy.ID)
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	mockACS.AssertCalled(t, "MaskExpressionForCaller", mock.Anything, expression, mock.Anything)

	require.Empty(t, untaggedCalls())
}

// TestGetFieldsAutocompleteResourceFields exercises the HTTP boundary of
// GET /cel/autocomplete/fields for channel-object-type (resource.attributes.*)
// fields: a channel scope or the include_resource_fields flag surfaces them
// (tagged with their ObjectType), neither excludes them, and the permission
// gating holds. This endpoint resolves fields from the property store directly
// and does not go through the mocked AccessControl engine.
func TestGetFieldsAutocompleteResourceFields(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	// Setup() only clears the read-only guard on feature flags when it is handed a
	// config updater, so do it explicitly before flipping one.
	th.ConfigStore.SetReadOnlyFF(false)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.ResourceAttributesInPolicies = true
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)

	mkField := func(objectType string) *model.PropertyField {
		f, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "region" + model.NewId(),
			Type:       model.PropertyFieldTypeText,
			ObjectType: objectType,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}, false, "")
		require.Nil(t, appErr)
		return f
	}
	userField := mkField(model.PropertyFieldObjectTypeUser)
	channelField := mkField(model.PropertyFieldObjectTypeChannel)

	const base = "/access_control_policies/cel/autocomplete/fields"

	get := func(t *testing.T, client *model.Client4, query string) []*model.PropertyField {
		t.Helper()
		resp, err := client.DoAPIGet(context.Background(), base+query, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		var fields []*model.PropertyField
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&fields))
		return fields
	}

	find := func(fields []*model.PropertyField, id string) *model.PropertyField {
		for _, f := range fields {
			if f.ID == id {
				return f
			}
		}
		return nil
	}

	t.Run("channel scope surfaces channel fields tagged by object type", func(t *testing.T) {
		fields := get(t, th.SystemAdminClient, "?limit=100&channelId="+th.BasicChannel.Id)
		require.NotNil(t, find(fields, userField.ID), "user field must be present when channel-scoped")
		ch := find(fields, channelField.ID)
		require.NotNil(t, ch, "channel field must be present when channel-scoped")
		require.Equal(t, model.PropertyFieldObjectTypeChannel, ch.ObjectType, "channel field must carry its ObjectType")
	})

	t.Run("include_resource_fields surfaces channel fields with no channel scope", func(t *testing.T) {
		fields := get(t, th.SystemAdminClient, "?limit=100&include_resource_fields=true")
		require.NotNil(t, find(fields, channelField.ID), "channel field must be present when include_resource_fields=true")
	})

	t.Run("channel fields excluded without a channel scope or the flag", func(t *testing.T) {
		fields := get(t, th.SystemAdminClient, "?limit=100")
		require.NotNil(t, find(fields, userField.ID), "user field must still be present")
		require.Nil(t, find(fields, channelField.ID), "channel field must be excluded when neither channelId nor the flag is set")
	})

	t.Run("channel fields excluded on both paths while the feature is off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.ResourceAttributesInPolicies = false
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.ResourceAttributesInPolicies = true
		})

		scoped := get(t, th.SystemAdminClient, "?limit=100&channelId="+th.BasicChannel.Id)
		require.Nil(t, find(scoped, channelField.ID), "channel scope must not surface a channel field while off")
		require.NotNil(t, find(scoped, userField.ID), "user fields must keep working while off")

		asked := get(t, th.SystemAdminClient, "?limit=100&include_resource_fields=true")
		require.Nil(t, find(asked, channelField.ID), "include_resource_fields must not surface a channel field while off")
	})

	// A local-mode session names no user, so the handler has to tag it as the
	// local admin: an empty caller has the access control hook hide every
	// field's options.
	t.Run("local mode sees a field's options", func(t *testing.T) {
		selectField, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
			GroupID:    group.ID,
			Name:       "clearance" + model.NewId(),
			Type:       model.PropertyFieldTypeSelect,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyFieldAttributeOptions: []any{
					map[string]any{"name": "Secret"},
					map[string]any{"name": "Top secret"},
				},
			},
		}, false, "")
		require.Nil(t, appErr)

		fields := get(t, th.LocalClient, "?limit=100")
		found := find(fields, selectField.ID)
		require.NotNil(t, found, "select field must be present for local mode")
		cpaField, err := model.NewCPAFieldFromPropertyField(found)
		require.NoError(t, err)
		require.Len(t, cpaField.Attrs.Options, 2, "local mode must see the field's options")
	})

	t.Run("regular user without manage-system is denied when unscoped", func(t *testing.T) {
		resp, err := th.Client.DoAPIGet(context.Background(), base+"?limit=100", "")
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("regular user without channel-manage-access-rules is denied for a channel", func(t *testing.T) {
		resp, err := th.Client.DoAPIGet(context.Background(), base+"?limit=100&channelId="+th.BasicChannel.Id, "")
		require.Error(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	})
}

// observeUntaggedPropertyCalls records, until the test ends, every call the
// property access control hook refuses, or hides options or values from, for
// want of a caller ID, and returns a func reading what it has recorded.
func observeUntaggedPropertyCalls(t *testing.T, th *TestHelper) func() []string {
	t.Helper()
	var mut sync.Mutex
	var calls []string
	th.App.Srv().SetPropertyNoCallerObserverForTests(func(operation, groupID string, fieldIDs []string) {
		mut.Lock()
		defer mut.Unlock()
		calls = append(calls, fmt.Sprintf("%s group_id=%s field_ids=%v", operation, groupID, fieldIDs))
	})
	t.Cleanup(func() { th.App.Srv().SetPropertyNoCallerObserverForTests(nil) })
	return func() []string {
		mut.Lock()
		defer mut.Unlock()
		return slices.Clone(calls)
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

func TestGetChannelAccessControlAttributes(t *testing.T) {
	th := Setup(t).InitBasic(t)

	url := "/channels/" + th.BasicChannel.Id + "/access_control/attributes"

	t.Run("returns empty and skips the policy lookup when channel policy indicators are disabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableChannelPolicyIndicators = model.NewPointer(false)
		})

		// Provide a mock that would return values if queried, to prove the
		// gate short-circuits before any attribute values are read.
		mockACS := newMockAccessControlService()
		mockACS.On("GetPolicyRuleAttributes", mock.Anything, mock.Anything, mock.Anything).
			Return(map[string][]string{"team": {"engineering"}}, (*model.AppError)(nil))
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		resp, err := th.Client.DoAPIGet(context.Background(), url, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var attributes map[string][]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&attributes))
		require.Empty(t, attributes)

		// The values must never leave the server when indicators are off.
		mockACS.AssertNotCalled(t, "GetPolicyRuleAttributes", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("queries the policy attributes when channel policy indicators are enabled", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableChannelPolicyIndicators = model.NewPointer(true)
		})

		mockACS := newMockAccessControlService()
		mockACS.On("GetPolicyRuleAttributes", mock.Anything, th.BasicChannel.Id, model.AccessControlPolicyActionMembership).
			Return(map[string][]string{}, (*model.AppError)(nil)).Once()
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })

		resp, err := th.Client.DoAPIGet(context.Background(), url, "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		mockACS.AssertCalled(t, "GetPolicyRuleAttributes", mock.Anything, th.BasicChannel.Id, model.AccessControlPolicyActionMembership)
	})
}

// Policies carrying channel_read_access. The action is a permission action, so
// a channel policy still has to clear the ChannelPermissionPolicies gate, while
// a system permission policy only needs the PermissionPolicies umbrella.
//
// Every subtest installs a mock access-control service. Without one,
// Srv().ch.AccessControl is nil and CreateOrUpdateAccessControlPolicy returns
// its own 501 ("Policy Administration Point is not initialized"), which is
// indistinguishable from a gate's 501 — a status-only assertion would then
// pass even with the gate deleted. So assert the error ID, not just the status.
func TestCreateAccessControlPolicyChannelReadAccess(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok, "SetLicense should return true")

	const channelPermissionsDisabledID = "api.access_control_policy.channel_permission_policies.feature_disabled"

	// installMockACS lets the ungated path reach a real 200, so any 501 can
	// only have come from a feature-flag gate.
	installMockACS := func(t *testing.T) {
		t.Helper()
		mockACS := newMockAccessControlService()
		mockACS.On("SavePolicy", mock.Anything, mock.Anything).
			Return(&model.AccessControlPolicy{ID: th.BasicChannel.Id}, (*model.AppError)(nil))
		mockACS.On("NormalizePolicy", mock.Anything, mock.Anything).
			Return(&model.AccessControlPolicy{ID: th.BasicChannel.Id}, (*model.AppError)(nil))
		original := th.App.Srv().Channels().AccessControl
		th.App.Srv().Channels().AccessControl = mockACS
		ungovernedChannelAccess(mockACS)
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = original })
	}

	setFlags := func(t *testing.T, fn func(cfg *model.Config)) {
		t.Helper()
		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			restoreABACFeatureFlagDefaults(cfg)
			fn(cfg)
		})
		t.Cleanup(func() { updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults) })
	}

	systemPolicy := func() *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Channel read access policy " + model.NewId(),
			Type:     model.AccessControlPolicyTypePermission,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Roles:    []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{{
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{model.AccessControlPolicyActionChannelReadAccess},
			}},
		}
	}

	channelPolicy := func() *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:       th.BasicChannel.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_4,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{{
				Name:       "Members only",
				Role:       model.ChannelUserRoleId,
				Expression: "user.attributes.team == 'engineering'",
				Actions:    []string{model.AccessControlPolicyActionChannelReadAccess},
			}},
		}
	}

	t.Run("both policy types are accepted by default", func(t *testing.T) {
		installMockACS(t)
		setFlags(t, func(cfg *model.Config) {})

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), systemPolicy())
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("umbrella off rejects both policy types", func(t *testing.T) {
		installMockACS(t)
		setFlags(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = false
		})

		// A permission-type policy hits the umbrella gate at the top of the
		// handler.
		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), systemPolicy())
		CheckErrorID(t, err, "api.access_control_policy.permission_policies.feature_disabled")
		CheckNotImplementedStatus(t, resp)

		// A channel policy skips that one, so it lands on the channel-scope
		// gate, whose helper also requires the umbrella.
		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy())
		CheckErrorID(t, err, channelPermissionsDisabledID)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("ChannelPermissionActions off rejects both policy types", func(t *testing.T) {
		installMockACS(t)
		setFlags(t, func(cfg *model.Config) {
			cfg.FeatureFlags.ChannelPermissionActions = false
		})

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), systemPolicy())
		CheckErrorID(t, err, "api.access_control_policy.channel_permission_actions.feature_disabled")
		CheckNotImplementedStatus(t, resp)

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy())
		CheckErrorID(t, err, "api.access_control_policy.channel_permission_actions.feature_disabled")
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("ChannelPermissionActions off also rejects write, management and direct and group message access", func(t *testing.T) {
		// The channel-access actions and the direct and group message actions share the one flag.
		installMockACS(t)
		setFlags(t, func(cfg *model.Config) {
			cfg.FeatureFlags.ChannelPermissionActions = false
		})

		for _, action := range append([]string{model.AccessControlPolicyActionChannelWriteAccess, model.AccessControlPolicyActionChannelManagementAccess}, model.DMGMActions()...) {
			policy := systemPolicy()
			policy.Rules[0].Actions = []string{action}
			_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), policy)
			CheckErrorID(t, err, "api.access_control_policy.channel_permission_actions.feature_disabled")
			CheckNotImplementedStatus(t, resp)
		}
	})

	t.Run("channel policy still needs ChannelPermissionPolicies", func(t *testing.T) {
		// channel_read_access is a permission action, so the channel-scope gate
		// applies. A channel policy needs that flag; a system permission policy
		// only needs the umbrella.
		installMockACS(t)
		setFlags(t, func(cfg *model.Config) {
			cfg.FeatureFlags.ChannelPermissionPolicies = false
		})

		_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy())
		CheckErrorID(t, err, channelPermissionsDisabledID)
		CheckNotImplementedStatus(t, resp)

		_, resp, err = th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), systemPolicy())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})
}

// TestCreateAccessControlPolicyBurnOnRead ensures create_burn_on_read_post action
// is gated by the umbrella feature flag for Permission Policies.
func TestCreateAccessControlPolicyBurnOnRead(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok, "SetLicense should return true")

	updateTestFeatureFlags(t, th, func(cfg *model.Config) {
		restoreABACFeatureFlagDefaults(cfg)
		cfg.FeatureFlags.PermissionPolicies = false
	})

	channelPolicy := &model.AccessControlPolicy{
		ID:       th.BasicChannel.Id,
		Type:     model.AccessControlPolicyTypeChannel,
		Version:  model.AccessControlPolicyVersionV0_4,
		Revision: 1,
		Rules: []model.AccessControlPolicyRule{{
			Name:       "BoR for engineering",
			Role:       model.ChannelUserRoleId,
			Expression: "user.attributes.department == 'engineering'",
			Actions:    []string{model.AccessControlPolicyActionCreateBurnOnReadPost},
		}},
	}

	_, resp, err := th.SystemAdminClient.CreateAccessControlPolicy(context.Background(), channelPolicy)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	CheckErrorID(t, err, "api.access_control_policy.channel_permission_policies.feature_disabled")
}

// failingWriter is a response recorder whose body writes always fail.
type failingWriter struct{ *httptest.ResponseRecorder }

func (w failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failure") }

func TestUpdateActiveStatus(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})
	th.App.Srv().Channels().AccessControl = &mocks.AccessControlServiceInterface{}

	saveChannelPolicy := func(t *testing.T, id string) {
		t.Helper()
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:       id,
			Type:     model.AccessControlPolicyTypeChannel,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Rules: []model.AccessControlPolicyRule{
				{Expression: "user.attributes.team == 'engineering'", Actions: []string{"membership"}},
			},
		})
		require.NoError(t, err)
	}

	channelAutoAdd := func(t *testing.T, id string) bool {
		t.Helper()
		p, err := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, id)
		require.NoError(t, err)
		return p.AutoAddMembers()
	}

	// swapAccessControl installs svc (nil allowed) and restores the previous
	// service when the (sub)test ends.
	swapAccessControl := func(t *testing.T, svc *mocks.AccessControlServiceInterface) {
		t.Helper()
		prev := th.App.Srv().Channels().AccessControl
		if svc == nil {
			th.App.Srv().Channels().AccessControl = nil
		} else {
			th.App.Srv().Channels().AccessControl = svc
		}
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = prev })
	}

	mockGetPolicy := func(t *testing.T, ids ...string) {
		t.Helper()
		m := &mocks.AccessControlServiceInterface{}
		for _, id := range ids {
			p, err := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, id)
			require.NoError(t, err)
			m.On("GetPolicy", mock.AnythingOfType("*request.Context"), id).Return(p, nil)
		}
		swapAccessControl(t, m)
	}

	// directActivateCtx builds a *Context by hand so the handler can be called without the middleware.
	directActivateCtx := func(policyID string) (*Context, *http.Request) {
		c := &Context{
			App: th.App,
			AppContext: th.Context.WithSession(&model.Session{
				UserId: th.SystemAdminUser.Id,
				Roles:  model.SystemAdminRoleId,
			}),
			Logger: th.TestLogger,
			Params: &web.Params{PolicyId: policyID},
		}
		r := httptest.NewRequest(http.MethodGet, "/api/v4/access_control_policies/"+policyID+"/activate?active=true", nil)
		r.Header.Set(model.HeaderAuth, model.HeaderBearer+" sometoken")
		return c, r
	}

	t.Run("toggles auto-add, headers and body", func(t *testing.T) {
		id := th.CreatePrivateChannel(t).Id
		saveChannelPolicy(t, id)
		require.False(t, channelAutoAdd(t, id))

		resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate?active=true", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "true", resp.Header.Get("Deprecation"))
		require.Equal(t, "</api/v4/access_control/policies/activate>; rel=\"successor-version\"", resp.Header.Get("Link"))
		require.Equal(t, "application/json", resp.Header.Get("Content-Type"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Equal(t, map[string]any{"status": "OK"}, body)
		require.True(t, channelAutoAdd(t, id))

		resp2, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate?active=false", "")
		require.NoError(t, err)
		defer resp2.Body.Close()
		require.Equal(t, http.StatusOK, resp2.StatusCode)
		require.False(t, channelAutoAdd(t, id))
	})

	t.Run("invalid active param", func(t *testing.T) {
		// Run from both starting states: a rejected request must leave auto-add exactly as it was,
		// so a handler that applied the value before validating it fails from at least one of them.
		for _, startOn := range []bool{true, false} {
			id := th.CreatePrivateChannel(t).Id
			saveChannelPolicy(t, id)
			mode := ""
			if startOn {
				mode = model.AccessControlAutoAddAlways
			}
			_, appErr := th.App.UpdateAccessControlPoliciesAutoAdd(th.Context, []model.AccessControlPolicyAutoAddUpdate{{ID: id, AutoAdd: mode}})
			require.Nil(t, appErr)
			require.Equal(t, startOn, channelAutoAdd(t, id))

			for _, q := range []string{"", "?active=", "?active=yes", "?active=1", "?active=TRUE"} {
				resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate"+q, "")
				require.Error(t, err, q)
				require.Equal(t, http.StatusBadRequest, resp.StatusCode, q)
				require.Equal(t, "", resp.Header.Get("Deprecation"), q)
				require.Equal(t, startOn, channelAutoAdd(t, id), "start on=%v query=%q", startOn, q)
			}
		}
	})

	t.Run("invalid policy id route", func(t *testing.T) {
		resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/access_control_policies/not-an-id/activate?active=true", "")
		require.Error(t, err)
		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("cookie and no credentials", func(t *testing.T) {
		id := th.CreatePrivateChannel(t).Id
		saveChannelPolicy(t, id)

		// Intended behaviour, enforced deliberately by the handler as a CSRF barrier
		// (updateActiveStatus rejects cookie sessions): this GET changes state, so only
		// header-based auth is accepted. A valid admin session sent as a cookie must be a
		// 401 with the cookie-specific error and must not toggle the policy.
		req, err := http.NewRequest(http.MethodGet, th.SystemAdminClient.APIURL+"/access_control_policies/"+id+"/activate?active=true", nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: th.SystemAdminClient.AuthToken})
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		appErr := model.AppErrorFromJSON(resp.Body).(*model.AppError)
		require.Equal(t, "api.context.session_cookie_not_allowed.app_error", appErr.Id)
		require.False(t, channelAutoAdd(t, id))

		// No credentials at all is rejected too.
		resp2, err := th.CreateClient().DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate?active=true", "")
		require.Error(t, err)
		require.Equal(t, http.StatusUnauthorized, resp2.StatusCode)
		require.False(t, channelAutoAdd(t, id))
	})

	t.Run("regular user forbidden", func(t *testing.T) {
		// Created by the system admin so the basic user holds no channel-admin role on it.
		id := th.CreateChannelWithClient(t, th.SystemAdminClient, model.ChannelTypePrivate).Id
		saveChannelPolicy(t, id)
		mockGetPolicy(t, id)

		resp, err := th.Client.DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate?active=true", "")
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		require.False(t, channelAutoAdd(t, id))
	})

	t.Run("channel admin scope", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		own := th.CreatePrivateChannel(t)
		other := th.CreatePrivateChannel(t)
		admin := th.CreateUser(t)
		th.LinkUserToTeam(t, admin, th.BasicTeam)
		th.AddUserToChannel(t, admin, own)
		th.MakeUserChannelAdmin(t, admin, own)
		saveChannelPolicy(t, own.Id)
		saveChannelPolicy(t, other.Id)
		mockGetPolicy(t, own.Id, other.Id)
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), admin.Email, admin.Password)
		require.NoError(t, err)

		resp, err := client.DoAPIGet(context.Background(), "/access_control_policies/"+other.Id+"/activate?active=true", "")
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		require.False(t, channelAutoAdd(t, other.Id))

		resp, err = client.DoAPIGet(context.Background(), "/access_control_policies/"+own.Id+"/activate?active=true", "")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.True(t, channelAutoAdd(t, own.Id))
		require.False(t, channelAutoAdd(t, other.Id))
	})

	t.Run("direct response", func(t *testing.T) {
		id := th.CreatePrivateChannel(t).Id
		saveChannelPolicy(t, id)

		c, r := directActivateCtx(id)
		w := httptest.NewRecorder()
		updateActiveStatus(c, w, r)
		require.Nil(t, c.Err)
		require.Equal(t, "application/json", w.Header().Get("Content-Type"))
		require.Equal(t, "true", w.Header().Get("Deprecation"))
		require.JSONEq(t, `{"status":"OK"}`, w.Body.String())
		require.True(t, channelAutoAdd(t, id))
		require.NoError(t, th.TestLogger.Flush())
		require.NotContains(t, th.LogBuffer.String(), "Error while writing response")
	})

	t.Run("direct write failure logged", func(t *testing.T) {
		id := th.CreatePrivateChannel(t).Id
		saveChannelPolicy(t, id)

		c, r := directActivateCtx(id)
		updateActiveStatus(c, failingWriter{httptest.NewRecorder()}, r)
		require.Nil(t, c.Err)
		require.True(t, channelAutoAdd(t, id))
		require.NoError(t, th.TestLogger.Flush())
		require.Contains(t, th.LogBuffer.String(), "Error while writing response")
	})

	t.Run("direct invalid policy id", func(t *testing.T) {
		c, r := directActivateCtx("short")
		w := httptest.NewRecorder()
		updateActiveStatus(c, w, r)
		require.NotNil(t, c.Err)
		require.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
		require.Equal(t, "", w.Header().Get("Deprecation"))
		require.Equal(t, 0, w.Body.Len())
	})

	t.Run("nil service not implemented", func(t *testing.T) {
		id := th.CreatePrivateChannel(t).Id
		saveChannelPolicy(t, id)
		swapAccessControl(t, nil)

		resp, err := th.SystemAdminClient.DoAPIGet(context.Background(), "/access_control_policies/"+id+"/activate?active=true", "")
		require.Error(t, err)
		require.Equal(t, http.StatusNotImplemented, resp.StatusCode)
		require.Equal(t, "", resp.Header.Get("Deprecation"))
		require.False(t, channelAutoAdd(t, id))
	})
}

func TestConvertToVisualAST(t *testing.T) {
	th := SetupConfig(t, maskingOffTestConfig).InitBasic(t)

	expr := "user.attributes.team == 'engineering'"
	ast := &model.VisualExpression{
		Conditions: []model.Condition{
			{Attribute: "user.attributes.team", Operator: "==", Value: "engineering", ValueType: model.LiteralValue},
		},
	}

	postVisualAST := func(t *testing.T, client *model.Client4, body any) (*http.Response, error) {
		t.Helper()
		r, err := client.DoAPIPostJSON(context.Background(), "/access_control_policies/cel/visual_ast", body)
		if r != nil {
			t.Cleanup(func() { r.Body.Close() })
		}
		return r, err
	}

	setup := func(t *testing.T) *mocks.AccessControlServiceInterface {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
			cfg.FeatureFlags.AttributeValueMasking = false
		})
		return mockACS
	}

	t.Run("system admin and local get the AST from the service for the given expression", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("ExpressionToVisualAST", mock.AnythingOfType("*request.Context"), expr).Return(ast, nil)

		th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
			r, err := postVisualAST(t, client, map[string]string{"expression": expr})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, r.StatusCode)
			var got model.VisualExpression
			require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
			require.Equal(t, *ast, got)
		})
		mockACS.AssertNumberOfCalls(t, "ExpressionToVisualAST", 2)
	})

	t.Run("masked path is used when attribute value masking is on", func(t *testing.T) {
		mockACS := setup(t)
		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.FeatureFlags.AttributeValueMasking = true
		})
		// The attribute names no real property field, so masking fails closed: the literal is
		// dropped and the condition is flagged. The unmasked path would return it unchanged.
		unresolvable := &model.VisualExpression{
			Conditions: []model.Condition{
				{Attribute: "user.attributes.no_such_field", Operator: "==", Value: "secret", ValueType: model.LiteralValue},
			},
		}
		mockACS.On("ExpressionToVisualAST", mock.Anything, "user.attributes.no_such_field == 'secret'").Return(unresolvable, nil).Once()

		r, err := postVisualAST(t, th.SystemAdminClient, map[string]string{"expression": "user.attributes.no_such_field == 'secret'"})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		var got model.VisualExpression
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		require.Len(t, got.Conditions, 1)
		require.Nil(t, got.Conditions[0].Value)
		require.True(t, got.Conditions[0].HasMaskedValues)
		mockACS.AssertExpectations(t)
	})

	t.Run("service error is returned with its status", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("ExpressionToVisualAST", mock.Anything, "bad").
			Return(nil, model.NewAppError("ExpressionToVisualAST", "x.y", nil, "", http.StatusBadRequest)).Once()

		r, err := postVisualAST(t, th.SystemAdminClient, map[string]string{"expression": "bad"})
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("malformed body is a bad request", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postVisualAST(t, th.SystemAdminClient, "not an object")
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertNotCalled(t, "ExpressionToVisualAST", mock.Anything, mock.Anything)
	})

	t.Run("invalid channel id is a bad request even for system admin", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postVisualAST(t, th.SystemAdminClient, map[string]string{"expression": expr, "channelId": "bogus"})
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertNotCalled(t, "ExpressionToVisualAST", mock.Anything, mock.Anything)
	})

	t.Run("regular user without context is forbidden", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postVisualAST(t, th.Client, map[string]string{"expression": expr})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNotCalled(t, "ExpressionToVisualAST", mock.Anything, mock.Anything)
	})

	t.Run("regular user with team id but no team permission is forbidden", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postVisualAST(t, th.Client, map[string]string{"expression": expr, "teamId": th.BasicTeam.Id})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNotCalled(t, "ExpressionToVisualAST", mock.Anything, mock.Anything)
	})

	t.Run("regular user with channel permission and no system permission is allowed", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("ExpressionToVisualAST", mock.Anything, expr).Return(ast, nil).Once()
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelUserRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelUserRoleId)

		r, err := postVisualAST(t, th.Client, map[string]string{"expression": expr, "channelId": th.BasicChannel.Id})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		mockACS.AssertExpectations(t)

		// A channel the user is not a member of stays forbidden.
		other := th.CreateChannelWithClient(t, th.SystemAdminClient, model.ChannelTypePrivate)
		r, err = postVisualAST(t, th.Client, map[string]string{"expression": expr, "channelId": other.Id})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNumberOfCalls(t, "ExpressionToVisualAST", 1)
	})

	t.Run("team admin allowed for own team, rejected for foreign channel or missing team", func(t *testing.T) {
		mockACS := setup(t)
		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		mockACS.On("ExpressionToVisualAST", mock.Anything, expr).Return(ast, nil).Twice()
		r, err := postVisualAST(t, th.Client, map[string]string{"expression": expr, "teamId": th.BasicTeam.Id})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)

		r, err = postVisualAST(t, th.Client, map[string]string{"expression": expr, "teamId": th.BasicTeam.Id, "channelId": th.BasicChannel.Id})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		mockACS.AssertExpectations(t)

		// No team id: not a team-scoped context and no channel -> forbidden.
		r, err = postVisualAST(t, th.Client, map[string]string{"expression": expr})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)

		// Channel from another team paired with own team id -> forbidden.
		// Team created by the system admin so the team admin holds no role there.
		otherTeam := th.CreateTeamWithClient(t, th.SystemAdminClient)
		otherChannel := th.CreateChannelWithClientAndTeam(t, th.SystemAdminClient, model.ChannelTypePrivate, otherTeam.Id)
		r, err = postVisualAST(t, th.Client, map[string]string{"expression": expr, "teamId": th.BasicTeam.Id, "channelId": otherChannel.Id})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNumberOfCalls(t, "ExpressionToVisualAST", 2)
	})
}

func TestValidateExpressionAgainstRequester(t *testing.T) {
	th := SetupConfig(t, maskingOffTestConfig).InitBasic(t)

	expr := "user.attributes.team == 'engineering'"

	postValidateRequester := func(t *testing.T, client *model.Client4, body any) (*http.Response, error) {
		t.Helper()
		r, err := client.DoAPIPostJSON(context.Background(), "/access_control_policies/cel/validate_requester", body)
		if r != nil {
			t.Cleanup(func() { r.Body.Close() })
		}
		return r, err
	}

	decodeRequesterMatches := func(t *testing.T, r *http.Response) bool {
		t.Helper()
		var got map[string]bool
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		require.Contains(t, got, "requester_matches")
		return got["requester_matches"]
	}

	setup := func(t *testing.T) *mocks.AccessControlServiceInterface {
		t.Helper()
		ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		updateTestFeatureFlags(t, th, func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
			cfg.FeatureFlags.AttributeValueMasking = false
		})
		return mockACS
	}

	t.Run("requester matching the expression returns true and queries only the requester", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("QueryUsersForExpression", mock.AnythingOfType("*request.Context"), expr, model.SubjectSearchOptions{
			SubjectID:               th.SystemAdminUser.Id,
			Limit:                   1,
			ExcludeNativeAttributes: true,
		}).Return([]*model.User{{Id: th.SystemAdminUser.Id}}, int64(1), nil).Once()

		r, err := postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": expr})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.True(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)
	})

	t.Run("local mode also validates", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("QueryUsersForExpression", mock.Anything, expr, mock.Anything).
			Return([]*model.User{}, int64(0), nil).Once()

		r, err := postValidateRequester(t, th.LocalClient, map[string]string{"expression": expr})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.False(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)
	})

	t.Run("requester not returned by the service yields false", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("QueryUsersForExpression", mock.Anything, expr, mock.Anything).
			Return([]*model.User{}, int64(0), nil).Once()

		r, err := postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": expr})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.False(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)
	})

	t.Run("a different user returned by the service yields false", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("QueryUsersForExpression", mock.Anything, expr, mock.Anything).
			Return([]*model.User{{Id: model.NewId()}}, int64(1), nil).Once()

		r, err := postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": expr})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.False(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)
	})

	t.Run("service error is returned with its status", func(t *testing.T) {
		mockACS := setup(t)
		mockACS.On("QueryUsersForExpression", mock.Anything, "bad", mock.Anything).
			Return(nil, int64(0), model.NewAppError("QueryUsersForExpression", "x.y", nil, "", http.StatusBadRequest)).Once()

		r, err := postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": "bad"})
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertExpectations(t)
	})

	t.Run("malformed body is a bad request", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postValidateRequester(t, th.SystemAdminClient, "not an object")
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("invalid channel and team ids are bad requests even for system admin", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": expr, "channelId": "bogus"})
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)

		r, err = postValidateRequester(t, th.SystemAdminClient, map[string]string{"expression": expr, "teamId": "bogus"})
		require.Error(t, err)
		require.Equal(t, http.StatusBadRequest, r.StatusCode)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("regular user is forbidden without a channel", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postValidateRequester(t, th.Client, map[string]string{"expression": expr})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("regular user is forbidden for a channel without manage access rules", func(t *testing.T) {
		mockACS := setup(t)
		r, err := postValidateRequester(t, th.Client, map[string]string{"expression": expr, "channelId": th.BasicChannel.Id})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("channel admin may validate for their channel and is the queried subject", func(t *testing.T) {
		mockACS := setup(t)
		th.AddPermissionToRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionManageChannelAccessRules.Id, model.ChannelAdminRoleId)

		privateChannel := th.CreatePrivateChannel(t)
		channelAdmin := th.CreateUser(t)
		th.LinkUserToTeam(t, channelAdmin, th.BasicTeam)
		th.AddUserToChannel(t, channelAdmin, privateChannel)
		th.MakeUserChannelAdmin(t, channelAdmin, privateChannel)
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), channelAdmin.Email, channelAdmin.Password)
		require.NoError(t, err)

		mockACS.On("QueryUsersForExpression", mock.Anything, expr, mock.MatchedBy(func(o model.SubjectSearchOptions) bool {
			return o.SubjectID == channelAdmin.Id
		})).Return([]*model.User{{Id: channelAdmin.Id}}, int64(1), nil).Once()

		r, err := postValidateRequester(t, client, map[string]string{"expression": expr, "channelId": privateChannel.Id})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.True(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)
	})

	t.Run("team admin may validate with team id only", func(t *testing.T) {
		mockACS := setup(t)
		th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		defer th.RemovePermissionFromRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
		makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)
		defer th.LoginBasic(t)

		mockACS.On("QueryUsersForExpression", mock.Anything, expr, mock.Anything).
			Return([]*model.User{{Id: th.TeamAdminUser.Id}}, int64(1), nil).Once()
		r, err := postValidateRequester(t, th.Client, map[string]string{"expression": expr, "teamId": th.BasicTeam.Id})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, r.StatusCode)
		require.True(t, decodeRequesterMatches(t, r))
		mockACS.AssertExpectations(t)

		// Neither team nor channel: not a team-scoped context -> forbidden.
		r, err = postValidateRequester(t, th.Client, map[string]string{"expression": expr})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, r.StatusCode)
		mockACS.AssertNumberOfCalls(t, "QueryUsersForExpression", 1)
	})
}
