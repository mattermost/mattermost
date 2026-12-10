// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/require"
)

func TestSearchAccessControlDecisionActions(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
	}).InitBasic(t)

	channelResource := model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id}

	t.Run("requires a session", func(t *testing.T) {
		client := th.CreateClient() // unauthenticated
		_, resp, err := client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})

	t.Run("unsupported action returns bad request", func(t *testing.T) {
		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{"definitely_not_a_real_action"},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("invalid request returns bad request", func(t *testing.T) {
		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: "", ID: th.BasicChannel.Id},
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("unsupported resource type returns bad request", func(t *testing.T) {
		// A non-channel resource type must be rejected outright rather than silently skipping
		// the resource-access check. Discovery mode (no actions) previously returned an empty 200.
		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeTeam, ID: th.BasicTeam.Id},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("returns allowed when ABAC is inactive", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		out, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment, model.AccessControlPolicyActionDownloadFileAttachment},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, out.Decisions, 2)
		require.True(t, out.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
		require.True(t, out.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Evaluated)
	})

	t.Run("returns PDP deny for the session user", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		mockACS := &mocks.AccessControlServiceInterface{}
		original := th.App.Srv().Channels().AccessControl
		th.App.Srv().Channels().AccessControl = mockACS
		defer func() { th.App.Srv().Channels().AccessControl = original }()

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Resource.ID == th.BasicChannel.Id && req.Action == model.AccessControlPolicyActionUploadFileAttachment
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		out, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.False(t, out.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
		require.True(t, out.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Evaluated)
		require.Empty(t, out.Results) // denied actions must not appear in the AuthZEN results list
	})

	t.Run("discovery mode returns all actions when ABAC inactive", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		out, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		// upload_file_attachment, download_file_attachment, channel_read_access,
		// channel_write_access, channel_management_access and
		// create_burn_on_read_post.
		require.Len(t, out.Decisions, 6)
		require.Len(t, out.Results, 6)
	})

	t.Run("subject not matching session user returns 403", func(t *testing.T) {
		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Subject:  &model.ActionSearchSubject{ID: model.NewId()},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("subject matching session user is accepted", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		out, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Subject:  &model.ActionSearchSubject{ID: th.BasicUser.Id},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.True(t, out.Decisions[model.AccessControlPolicyActionUploadFileAttachment].Allowed)
	})

	t.Run("non-member of private channel returns 403", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})
		// Create a private channel as system admin; BasicUser is not a member.
		privateCh, _, err := th.SystemAdminClient.CreateChannel(context.Background(), &model.Channel{
			TeamId:      th.BasicTeam.Id,
			Name:        model.NewId(),
			DisplayName: "Private Not Member",
			Type:        model.ChannelTypePrivate,
		})
		require.NoError(t, err)

		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: privateCh.Id},
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("page field accepted and ignored", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		out, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: channelResource,
			Actions:  []string{model.AccessControlPolicyActionUploadFileAttachment},
			Page:     &model.ActionSearchPage{NextToken: "tok"},
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Nil(t, out.Page)
	})
}

// The composer resolves its disabled state through this endpoint, so
// channel_write_access has to be evaluated and listed in discovery mode.
func TestSearchAccessControlDecisionActionsChannelWriteAccess(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
	}).InitBasic(t)

	channelResource := model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id}

	targeted, _, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
		Resource: channelResource,
		Actions:  []string{model.AccessControlPolicyActionChannelWriteAccess},
	})
	require.NoError(t, err)
	require.Contains(t, targeted.Decisions, model.AccessControlPolicyActionChannelWriteAccess)
	// ABAC is inactive in this fixture, so the registry default applies — the
	// composer must not grey itself out on a server with the feature switched off.
	require.True(t, targeted.Decisions[model.AccessControlPolicyActionChannelWriteAccess].Allowed)

	discovered, _, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
		Resource: channelResource,
	})
	require.NoError(t, err)
	require.Contains(t, discovered.Decisions, model.AccessControlPolicyActionChannelWriteAccess)
	require.Contains(t, discovered.Decisions, model.AccessControlPolicyActionChannelReadAccess)
}

func TestSearchAccessControlDecisionActionsChannelManagementAccess(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
	}).InitBasic(t)

	channelResource := model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id}

	targeted, _, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
		Resource: channelResource,
		Actions:  []string{model.AccessControlPolicyActionChannelManagementAccess},
	})
	require.NoError(t, err)
	require.Contains(t, targeted.Decisions, model.AccessControlPolicyActionChannelManagementAccess)
	// ABAC is inactive in this fixture, so the registry default applies — Channel
	// Settings must not go read-only on a server with the feature switched off.
	require.True(t, targeted.Decisions[model.AccessControlPolicyActionChannelManagementAccess].Allowed)

	discovered, _, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
		Resource: channelResource,
	})
	require.NoError(t, err)
	require.Contains(t, discovered.Decisions, model.AccessControlPolicyActionChannelManagementAccess)
}

func TestGetDelegatedAdminActions(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.SessionAttributes = true
	})
	th.LoginBasic(t)

	setActions := func(t *testing.T, entries []model.ActionEntry) {
		t.Helper()
		prev := append([]model.ActionEntry(nil), model.AccessControlActions...)
		model.AccessControlActions = entries
		t.Cleanup(func() {
			model.AccessControlActions = prev
		})
	}

	t.Run("requires a session", func(t *testing.T) {
		_, resp, err := th.CreateClient().GetDelegatedAdminActions(context.Background())
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
	})

	t.Run("empty registry returns empty results slice and omits decisions", func(t *testing.T) {
		setActions(t, nil)

		out, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, model.Resource{Type: model.AccessControlPolicyTypePermission, ID: ""}, out.Resource)
		require.NotNil(t, out.Results)
		require.Empty(t, out.Results)

		r, err := th.Client.DoAPIGet(context.Background(), "/access_control/decisions/actions/admin", "")
		require.NoError(t, err)
		defer r.Body.Close()
		var raw map[string]json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		require.Contains(t, raw, "results")
		require.NotContains(t, raw, "decisions")
	})

	t.Run("ABAC inactive returns only RBAC-permitted admin actions and permissions", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		sysUserRole, appErr := th.App.GetRoleByName(th.Context, model.SystemUserRoleId)
		require.Nil(t, appErr)
		origPerms := append([]string(nil), sysUserRole.Permissions...)
		sysUserRole.Permissions = append(append([]string(nil), origPerms...), model.PermissionReadJobs.Id)
		_, appErr = th.App.UpdateRole(sysUserRole)
		require.Nil(t, appErr)
		t.Cleanup(func() {
			r, err := th.App.GetRoleByName(th.Context, model.SystemUserRoleId)
			require.Nil(t, err)
			r.Permissions = origPerms
			_, err = th.App.UpdateRole(r)
			require.Nil(t, err)
		})

		setActions(t, []model.ActionEntry{
			{
				Name:         "delegable_jobs",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionReadJobs.Id, model.PermissionManageJobs.Id},
			},
			{
				Name:         "non_admin_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        false,
				Permissions:  []string{model.PermissionReadJobs.Id},
			},
			{
				Name:         model.AccessControlPolicyActionUploadFileAttachment,
				ResourceType: model.AccessControlPolicyTypeChannel,
				Grantable:    false,
				Admin:        true,
				Permissions:  []string{model.PermissionUploadFile.Id},
			},
		})

		userOut, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.DelegatedAction{
			{
				Name:        "delegable_jobs",
				Permissions: []string{model.PermissionReadJobs.Id},
			},
		}, userOut.Results)

		adminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.DelegatedAction{
			{
				Name:        "delegable_jobs",
				Permissions: []string{model.PermissionReadJobs.Id, model.PermissionManageJobs.Id},
			},
		}, adminOut.Results)
	})

	t.Run("ABAC inactive fails closed only for actions governed by a stored permission policy", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})

		saved, storeErr := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      model.NewId(),
			Name:    "core-permission-policy",
			Type:    model.AccessControlPolicyTypePermission,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
					Expression: "true",
				},
			},
		})
		require.NoError(t, storeErr)
		t.Cleanup(func() {
			require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, saved.ID))
		})

		setActions(t, []model.ActionEntry{
			{
				Name:         model.AccessControlPolicyActionUploadFileAttachment,
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionReadJobs.Id, model.PermissionManageJobs.Id},
			},
			{
				Name:         "ungoverned_admin_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    false,
				Admin:        true,
				Permissions:  []string{model.PermissionCreateComplianceExportJob.Id},
			},
		})

		userOut, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, userOut.Results)

		adminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.DelegatedAction{
			{
				Name:        "ungoverned_admin_action",
				Permissions: []string{model.PermissionCreateComplianceExportJob.Id},
			},
		}, adminOut.Results)
	})

	t.Run("ABAC active evaluates only governed actions and fails closed on errors", func(t *testing.T) {
		require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
		t.Cleanup(func() { _ = th.App.Srv().RemoveLicense() })

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})

		mockACS := &mocks.AccessControlServiceInterface{}
		originalACS := th.App.Srv().Channels().AccessControl
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = originalACS })

		setActions(t, []model.ActionEntry{
			{
				Name:         "ungoverned_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionReadJobs.Id},
			},
			{
				Name:         "run_compliance_export",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions: []string{
					model.PermissionCreateComplianceExportJob.Id,
					model.PermissionReadComplianceExportJob.Id,
				},
			},
			{
				Name:         "restrict_only_admin",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    false,
				Admin:        true,
				Permissions:  []string{model.PermissionManageJobs.Id},
			},
			{
				Name:         "policy_lookup_errored_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionCreateBot.Id},
			},
			{
				Name:         "eval_errored_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionDownloadComplianceExportResult.Id},
			},
		})

		mockACS.On("ActionHasPermissionPolicy", mock.Anything, "ungoverned_action").Return(false, (*model.AppError)(nil))
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, "run_compliance_export").Return(true, (*model.AppError)(nil))
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, "restrict_only_admin").Return(true, (*model.AppError)(nil))
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, "policy_lookup_errored_action").Return(true, model.NewAppError("ActionHasPermissionPolicy", "app.pdp.error", nil, "", http.StatusInternalServerError))
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, "eval_errored_action").Return(true, (*model.AppError)(nil))

		var capturedSubject model.Subject
		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "run_compliance_export" && req.Subject.ID == th.BasicUser.Id
		})).Run(func(args mock.Arguments) {
			capturedSubject = args.Get(1).(model.AccessRequest).Subject
		}).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "run_compliance_export" && req.Subject.ID == th.SystemAdminUser.Id
		})).Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "restrict_only_admin"
		})).Return(model.AccessDecision{Decision: true}, (*model.AppError)(nil))

		mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
			return req.Action == "eval_errored_action"
		})).Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.error", nil, "", http.StatusInternalServerError))

		delegatedOut, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.DelegatedAction{
			{
				Name: "run_compliance_export",
				Permissions: []string{
					model.PermissionCreateComplianceExportJob.Id,
					model.PermissionReadComplianceExportJob.Id,
				},
			},
		}, delegatedOut.Results)
		require.Equal(t, th.BasicUser.Id, capturedSubject.ID)
		require.Equal(t, th.BasicUser.Email, capturedSubject.Email)
		require.Equal(t, model.SystemUserRoleId, capturedSubject.RoleForScope(model.AccessControlSubjectScopeSystem))

		restrictedAdminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.DelegatedAction{
			{
				Name:        "ungoverned_action",
				Permissions: []string{model.PermissionReadJobs.Id},
			},
			{
				Name:        "restrict_only_admin",
				Permissions: []string{model.PermissionManageJobs.Id},
			},
		}, restrictedAdminOut.Results)
	})
}
