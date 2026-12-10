// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	eMocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestSearchAllowedActionsForCurrentUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
	}).InitBasic(t)

	// rctx carrying a real session for BasicUser, required by the
	// session-subject build path.
	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
	require.Nil(t, appErr)
	rctx := th.Context.WithSession(session)

	channelResource := model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id}

	enableABAC := func(t *testing.T) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
	}
	disableABAC := func(t *testing.T) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})
	}

	withMockACS := func(t *testing.T) *eMocks.AccessControlServiceInterface {
		t.Helper()
		mockACS := &eMocks.AccessControlServiceInterface{}
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = original })
		return mockACS
	}

	t.Run("invalid request returns bad request", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: "", ID: th.BasicChannel.Id},
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 400, appErr.StatusCode)
	})

	t.Run("empty resource ID on channel resource returns bad request", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 400, appErr.StatusCode)
	})

	t.Run("empty resource ID on system-level resource is accepted", func(t *testing.T) {
		disableABAC(t)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
		})
		require.Nil(t, appErr)
		require.Empty(t, resp.Decisions)
	})

	t.Run("unsupported action returns bad request", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{"definitely_not_a_real_action"},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 400, appErr.StatusCode)
	})

	t.Run("action with wrong resource type returns bad request", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeTeam, ID: th.BasicTeam.Id},
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 400, appErr.StatusCode)
	})

	t.Run("ABAC inactive returns allowed and evaluated", func(t *testing.T) {
		disableABAC(t)
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = nil
		defer func() { th.App.Srv().ch.AccessControl = original }()

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions: []string{
				model.AccessControlPolicyActionUploadFileAttachment,
				model.AccessControlPolicyActionDownloadFileAttachment,
				model.AccessControlPolicyActionCreateBurnOnReadPost},
		})
		require.Nil(t, appErr)
		require.Len(t, resp.Decisions, 3)
		for _, action := range []string{
			model.AccessControlPolicyActionUploadFileAttachment,
			model.AccessControlPolicyActionDownloadFileAttachment,
			model.AccessControlPolicyActionCreateBurnOnReadPost} {
			require.True(t, resp.Decisions[action].Evaluated, action)
			require.True(t, resp.Decisions[action].Allowed, action)
			require.Empty(t, resp.Decisions[action].Reason, action)
		}
	})

	t.Run("ABAC allow returns allowed", func(t *testing.T) {
		enableABAC(t)
		mockACS := withMockACS(t)

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == th.BasicChannel.Id && req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Nil(t, appErr)
		require.True(t, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
		require.True(t, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Evaluated)
	})

	t.Run("ABAC deny returns not allowed", func(t *testing.T) {
		enableABAC(t)
		mockACS := withMockACS(t)

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == th.BasicChannel.Id && req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Nil(t, appErr)
		require.False(t, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
		require.True(t, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Evaluated)
	})

	t.Run("evaluation error fails closed for sensitive action", func(t *testing.T) {
		enableABAC(t)
		mockACS := withMockACS(t)

		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{}, model.NewAppError("test", "test.error", nil, "", 500))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionDownloadFileAttachment},
		})
		require.Nil(t, appErr)
		d := resp.Decisions[model.AccessControlPolicyActionDownloadFileAttachment]
		require.False(t, d.Allowed)
		require.True(t, d.Evaluated)
		require.Equal(t, model.RenderDecisionReasonRestrictedByPolicy, d.Reason)
	})

	t.Run("builds subject once and evaluates once per action", func(t *testing.T) {
		enableABAC(t)
		mockACS := withMockACS(t)

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == th.BasicChannel.Id
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions: []string{
				model.AccessControlPolicyActionUploadFileAttachment,
				model.AccessControlPolicyActionDownloadFileAttachment,
				model.AccessControlPolicyActionCreateBurnOnReadPost},
		})
		require.Nil(t, appErr)
		require.Len(t, resp.Decisions, 3)
		mockACS.AssertNumberOfCalls(t, "AccessEvaluation", 3)
	})

	for _, want := range []bool{true, false} {
		t.Run(fmt.Sprintf("render decision matches enforcement (pdp=%v)", want), func(t *testing.T) {
			enableABAC(t)
			mockACS := withMockACS(t)

			mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
				return req.Resource.ID == th.BasicChannel.Id && req.Action == model.AccessControlPolicyActionUploadFileAttachment
			})).Return(model.AccessDecision{Decision: want}, (*model.AppError)(nil))

			resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
				Resource: channelResource,
				Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			})
			require.Nil(t, appErr)

			enforced := th.App.HasPermissionToChannelAction(rctx, th.BasicUser.Id, th.BasicUser.Roles, th.BasicChannel.Id, model.AccessControlPolicyActionUploadFileAttachment)
			require.Equal(t, enforced, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
			require.Equal(t, want, enforced)
		})
	}

	// --- Discovery mode ---

	t.Run("discovery mode ABAC inactive returns all registry actions in results", func(t *testing.T) {
		disableABAC(t)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
		})
		require.Nil(t, appErr)
		require.Len(t, resp.Decisions, 6)
		require.Len(t, resp.Results, 6)
		resultNames := make(map[string]bool, len(resp.Results))
		for _, r := range resp.Results {
			resultNames[r.Action.Name] = true
		}
		require.True(t, resultNames[model.AccessControlPolicyActionUploadFileAttachment])
		require.True(t, resultNames[model.AccessControlPolicyActionDownloadFileAttachment])
		require.True(t, resultNames[model.AccessControlPolicyActionChannelReadAccess])
		require.True(t, resultNames[model.AccessControlPolicyActionChannelWriteAccess])
		require.True(t, resultNames[model.AccessControlPolicyActionChannelManagementAccess])
		require.True(t, resultNames[model.AccessControlPolicyActionCreateBurnOnReadPost])
	})

	t.Run("discovery mode ABAC active permitted in results denied excluded", func(t *testing.T) {
		enableABAC(t)
		// channel_read_access is answered by its enforcement gate, which only reaches the
		// PDP under Enterprise Advanced and when a policy governs the action.
		originalLicense := th.App.Srv().License()
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		t.Cleanup(func() { th.App.Srv().SetLicense(originalLicense) })
		mockACS := withMockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).
			Return(true, (*model.AppError)(nil))

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionDownloadFileAttachment ||
				req.Action == model.AccessControlPolicyActionCreateBurnOnReadPost
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionChannelReadAccess
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionChannelWriteAccess
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionChannelManagementAccess
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
		})
		require.Nil(t, appErr)
		require.Len(t, resp.Decisions, 6)
		require.Len(t, resp.Results, 1)
		require.Equal(t, model.AccessControlPolicyActionUploadFileAttachment, resp.Results[0].Action.Name)
	})

	t.Run("channel permission actions are allowed without Enterprise Advanced, as enforcement allows them", func(t *testing.T) {
		enableABAC(t)
		originalLicense := th.App.Srv().License()
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		t.Cleanup(func() { th.App.Srv().SetLicense(originalLicense) })
		// No expectations: consulting the PDP for these actions would panic the mock.
		withMockACS(t)

		actions := []string{
			model.AccessControlPolicyActionChannelReadAccess,
			model.AccessControlPolicyActionChannelWriteAccess,
			model.AccessControlPolicyActionChannelManagementAccess,
		}
		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  actions,
		})
		require.Nil(t, appErr)
		for _, action := range actions {
			require.True(t, resp.Decisions[action].Allowed, action)
		}
	})

	t.Run("discovery mode wrong resource type returns empty candidates without error", func(t *testing.T) {
		disableABAC(t)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeTeam, ID: th.BasicTeam.Id},
			// No actions → discovery mode, but no registry entries for team type.
		})
		require.Nil(t, appErr)
		require.Empty(t, resp.Decisions)
		require.Empty(t, resp.Results)
	})

	t.Run("discovery mode results order is deterministic", func(t *testing.T) {
		disableABAC(t)

		var firstOrder []string
		for i := range 5 {
			resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
				Resource: channelResource,
			})
			require.Nil(t, appErr)
			names := make([]string, len(resp.Results))
			for j, r := range resp.Results {
				names[j] = r.Action.Name
			}
			if i == 0 {
				firstOrder = names
			} else {
				require.Equal(t, firstOrder, names, "Results order changed on iteration %d", i)
			}
		}
	})

	t.Run("results is empty slice not nil when all denied", func(t *testing.T) {
		enableABAC(t)
		mockACS := withMockACS(t)

		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Nil(t, appErr)
		require.Empty(t, resp.Results)

		// Wire check: "results":[] not "results":null
		wire, err := json.Marshal(resp)
		require.NoError(t, err)
		require.Contains(t, string(wire), `"results":[]`)
		require.Contains(t, string(wire), `"decisions":{`)
	})

	t.Run("subject matching session user is accepted", func(t *testing.T) {
		disableABAC(t)

		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Subject:  &model.ActionSearchSubject{ID: session.UserId},
		})
		require.Nil(t, appErr)
	})

	t.Run("subject not matching session user returns 403", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Subject:  &model.ActionSearchSubject{ID: model.NewId()},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 403, appErr.StatusCode)
	})

	t.Run("subject invalid ID format returns 400 from IsValid", func(t *testing.T) {
		_, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Subject:  &model.ActionSearchSubject{ID: "not-a-valid-id"},
		})
		require.NotNil(t, appErr)
		require.Equal(t, 400, appErr.StatusCode)
	})
}

// The render decision must match enforcement for DMs and GMs: channelAccessGateApplies
// never consults the PDP for them, so a system-scoped rule that denies every session
// on some platform must not report a DM as unreadable or unwritable. A client that
// trusts the render decision would otherwise disable a composer for a post the server
// accepts.
func TestSearchAllowedActionsExemptsDirectAndGroupChannels(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
	}).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
	// channel_read_access is answered by its enforcement gate, which needs Enterprise Advanced.
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))

	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
	require.Nil(t, appErr)
	rctx := th.Context.WithSession(session)

	dm := th.CreateDmChannel(t, th.BasicUser2)
	gm := th.CreateGroupChannel(t, th.BasicUser2, th.CreateUser(t))

	// Deny everything the PDP is asked, the way a system rule such as
	// user.session.user_agent_platform != "Android" does for an Android session.
	withDenyAllACS := func(t *testing.T) *eMocks.AccessControlServiceInterface {
		t.Helper()
		mockACS := &eMocks.AccessControlServiceInterface{}
		mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))
		// The channel_read_access gate evaluates only a governed action.
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).
			Return(true, (*model.AppError)(nil)).Maybe()
		original := th.App.Srv().ch.AccessControl
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = original })
		return mockACS
	}

	channelAccessActions := []string{
		model.AccessControlPolicyActionChannelReadAccess,
		model.AccessControlPolicyActionChannelWriteAccess,
		model.AccessControlPolicyActionChannelManagementAccess,
	}

	for name, channel := range map[string]*model.Channel{"DM": dm, "GM": gm} {
		t.Run(name+" is allowed both channel-access actions without consulting the PDP", func(t *testing.T) {
			mockACS := withDenyAllACS(t)

			resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
				Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: channel.Id},
				Actions:  channelAccessActions,
			})
			require.Nil(t, appErr)

			for _, action := range channelAccessActions {
				d := resp.Decisions[action]
				require.True(t, d.Allowed, "%s must be allowed in a %s", action, name)
				require.True(t, d.Evaluated)
				require.Empty(t, d.Reason)
			}
			require.Len(t, resp.Results, len(channelAccessActions))
			mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
		})
	}

	t.Run("the exemption does not extend to other actions in the same request", func(t *testing.T) {
		mockACS := withDenyAllACS(t)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: dm.Id},
			Actions: []string{
				model.AccessControlPolicyActionChannelWriteAccess,
				model.AccessControlPolicyActionUploadFileAttachment,
			},
		})
		require.Nil(t, appErr)

		require.True(t, resp.Decisions[model.AccessControlPolicyActionChannelWriteAccess].Allowed)
		require.False(t, resp.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed,
			"file-attachment rules still apply in a DM; only the channel-access actions are exempt")
		mockACS.AssertCalled(t, "AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == model.AccessControlPolicyActionUploadFileAttachment
		}))
	})

	t.Run("a regular channel is still evaluated", func(t *testing.T) {
		withDenyAllACS(t)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id},
			Actions:  channelAccessActions,
		})
		require.Nil(t, appErr)

		for _, action := range channelAccessActions {
			require.False(t, resp.Decisions[action].Allowed, "%s must still be denied in an ordinary channel", action)
		}
	})

	// The management gate never binds manage_system, so the render decision must not
	// report a denial the gate would not make. The other actions still bind admins.
	t.Run("a system admin is allowed channel_management_access without consulting the PDP", func(t *testing.T) {
		withDenyAllACS(t)

		adminSession, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.SystemAdminUser.Id,
			Roles:  model.SystemAdminRoleId + " " + model.SystemUserRoleId,
			Props:  model.StringMap{},
		})
		require.Nil(t, appErr)

		resp, appErr := th.App.SearchAllowedActionsForCurrentUser(th.Context.WithSession(adminSession), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id},
			Actions:  channelAccessActions,
		})
		require.Nil(t, appErr)

		management := resp.Decisions[model.AccessControlPolicyActionChannelManagementAccess]
		require.True(t, management.Allowed)
		require.True(t, management.Evaluated)
		require.False(t, resp.Decisions[model.AccessControlPolicyActionChannelWriteAccess].Allowed,
			"only channel_management_access exempts system admins")
		require.False(t, resp.Decisions[model.AccessControlPolicyActionChannelReadAccess].Allowed)
	})
}

func TestGetDelegatedAdminActionsForCurrentUser(t *testing.T) {
	setActions := func(t *testing.T, entries []model.ActionEntry) {
		t.Helper()
		prev := append([]model.ActionEntry(nil), model.AccessControlActions...)
		model.AccessControlActions = entries
		t.Cleanup(func() {
			model.AccessControlActions = prev
		})
	}

	t.Run("ABAC inactive skips SearchPolicies when user holds no RBAC grants and fails closed on store error", func(t *testing.T) {
		thMock := SetupConfigWithStoreMock(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		mockStore := thMock.App.Srv().Store().(*mocks.Store)
		mockRoleStore := mocks.RoleStore{}
		mockRoleStore.On("GetByNames", []string{model.SystemUserRoleId}).Return([]*model.Role{
			{Name: model.SystemUserRoleId, Permissions: []string{}},
		}, nil)
		mockRoleStore.On("GetByNames", []string{model.SystemAdminRoleId}).Return([]*model.Role{
			{Name: model.SystemAdminRoleId, Permissions: []string{model.PermissionReadJobs.Id}},
		}, nil)
		mockStore.On("Role").Return(&mockRoleStore)

		setActions(t, []model.ActionEntry{
			{
				Name:         "run_compliance_export",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionReadJobs.Id},
			},
		})

		// AccessControlPolicy() is not registered on mockStore yet, so any call to
		// SearchPolicies for an unprivileged user would panic.
		userCtx := thMock.Context.WithSession(&model.Session{
			UserId: model.NewId(),
			Roles:  model.SystemUserRoleId,
		})
		userResp := thMock.App.GetDelegatedAdminActionsForCurrentUser(userCtx)
		require.Empty(t, userResp.Results)

		mockACPStore := mocks.AccessControlPolicyStore{}
		mockACPStore.On("SearchPolicies", mock.Anything, mock.Anything).Return(nil, int64(0), fmt.Errorf("db down"))
		mockStore.On("AccessControlPolicy").Return(&mockACPStore)

		adminCtx := thMock.Context.WithSession(&model.Session{
			UserId: model.NewId(),
			Roles:  model.SystemAdminRoleId,
		})
		adminResp := thMock.App.GetDelegatedAdminActionsForCurrentUser(adminCtx)
		require.Empty(t, adminResp.Results)
	})

	t.Run("role lookup failure on grantable permission fails closed instead of delegating to ABAC", func(t *testing.T) {
		thMock := SetupConfigWithStoreMock(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		require.True(t, thMock.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

		mockStore := thMock.App.Srv().Store().(*mocks.Store)
		mockRoleStore := mocks.RoleStore{}
		mockRoleStore.On("GetByNames", mock.Anything).Return(nil, fmt.Errorf("role store down"))
		mockStore.On("Role").Return(&mockRoleStore)

		mockACS := &eMocks.AccessControlServiceInterface{}
		thMock.App.Srv().Channels().AccessControl = mockACS

		setActions(t, []model.ActionEntry{
			{
				Name:         "run_compliance_export",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionCreateComplianceExportJob.Id},
			},
		})

		userID := model.NewId()
		rctx := thMock.Context.WithSession(&model.Session{
			UserId: userID,
			Roles:  model.SystemUserRoleId,
		}).WithSubject(&model.Subject{
			ID:   userID,
			Type: "user",
		})

		resp := thMock.App.GetDelegatedAdminActionsForCurrentUser(rctx)
		require.Empty(t, resp.Results)
	})
}
