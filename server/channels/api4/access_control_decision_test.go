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
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/jobs"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck"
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

	t.Run("empty registry returns empty results slice and decisions map", func(t *testing.T) {
		setActions(t, nil)

		out, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, model.Resource{Type: model.AccessControlPolicyTypePermission, ID: ""}, out.Resource)
		require.NotNil(t, out.Results)
		require.Empty(t, out.Results)
		require.NotNil(t, out.Decisions)
		require.Empty(t, out.Decisions)

		r, err := th.Client.DoAPIGet(context.Background(), "/access_control/decisions/actions/admin", "")
		require.NoError(t, err)
		defer r.Body.Close()
		var raw map[string]json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		require.Contains(t, raw, "results")
		require.Contains(t, raw, "decisions")
	})

	t.Run("ABAC inactive requires all action permissions under RBAC", func(t *testing.T) {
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
				Name:         "read_jobs_admin",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionReadJobs.Id},
			},
			{
				Name:         "manage_jobs_admin",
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
		require.Equal(t, []model.ActionSearchResult{
			{Action: model.ActionSearchResultAction{Name: "read_jobs_admin"}},
		}, userOut.Results)
		require.Equal(t, map[string]model.RenderPermissionDecision{
			"read_jobs_admin":   {Allowed: true, Evaluated: true},
			"manage_jobs_admin": {Allowed: false, Evaluated: true},
		}, userOut.Decisions)

		adminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.ActionSearchResult{
			{Action: model.ActionSearchResultAction{Name: "read_jobs_admin"}},
			{Action: model.ActionSearchResultAction{Name: "manage_jobs_admin"}},
		}, adminOut.Results)
		require.Equal(t, map[string]model.RenderPermissionDecision{
			"read_jobs_admin":   {Allowed: true, Evaluated: true},
			"manage_jobs_admin": {Allowed: true, Evaluated: true},
		}, adminOut.Decisions)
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
		require.Equal(t, []model.ActionSearchResult{
			{Action: model.ActionSearchResultAction{Name: "ungoverned_admin_action"}},
		}, adminOut.Results)
		require.Equal(t, map[string]model.RenderPermissionDecision{
			model.AccessControlPolicyActionUploadFileAttachment: {Allowed: false, Evaluated: true},
			"ungoverned_admin_action":                           {Allowed: true, Evaluated: true},
		}, adminOut.Decisions)
	})

	t.Run("ABAC active builds caller Subject to delegate, restrict, and fail closed", func(t *testing.T) {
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
				Name:         "errored_action",
				ResourceType: model.AccessControlPolicyTypePermission,
				Grantable:    true,
				Admin:        true,
				Permissions:  []string{model.PermissionDownloadComplianceExportResult.Id},
			},
		})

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
			return req.Action == "errored_action"
		})).Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.error", nil, "", http.StatusInternalServerError))

		delegatedOut, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.ActionSearchResult{
			{Action: model.ActionSearchResultAction{Name: "run_compliance_export"}},
		}, delegatedOut.Results)
		require.Equal(t, map[string]model.RenderPermissionDecision{
			"run_compliance_export": {Allowed: true, Evaluated: true},
			"restrict_only_admin":   {Allowed: false, Evaluated: true},
			"errored_action":        {Allowed: false, Evaluated: true},
		}, delegatedOut.Decisions)
		require.Equal(t, th.BasicUser.Id, capturedSubject.ID)
		require.Equal(t, th.BasicUser.Email, capturedSubject.Email)
		require.Equal(t, model.SystemUserRoleId, capturedSubject.RoleForScope(model.AccessControlSubjectScopeSystem))

		restrictedAdminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, []model.ActionSearchResult{
			{Action: model.ActionSearchResultAction{Name: "restrict_only_admin"}},
		}, restrictedAdminOut.Results)
		require.Equal(t, map[string]model.RenderPermissionDecision{
			"run_compliance_export": {Allowed: false, Evaluated: true},
			"restrict_only_admin":   {Allowed: true, Evaluated: true},
			"errored_action":        {Allowed: false, Evaluated: true},
		}, restrictedAdminOut.Decisions)
	})
}

func TestComplianceExportDelegation(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.SessionAttributes = true
		cfg.FeatureFlags.HealthDashboard = true
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		*cfg.MessageExportSettings.EnableExport = true
		*cfg.MessageExportSettings.DownloadExportResults = true
		*cfg.MessageExportSettings.DailyRunTime = "01:00"
		*cfg.ComplianceSettings.Enable = true
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))

	worker := jobs.NewSimpleWorker(model.JobTypeMessageExport, th.Server.Jobs, func(mlog.LoggerIFace, *model.Job) error { return nil }, func(*model.Config) bool { return false })
	th.Server.Jobs.RegisterJobType(model.JobTypeMessageExport, worker, nil)

	mockCompliance := &mocks.ComplianceInterface{}
	mockCompliance.On("RunComplianceJob", mock.Anything, mock.Anything).Return((*model.AppError)(nil)).Maybe()
	origCompliance := th.App.Srv().Channels().Compliance
	th.App.Srv().Channels().Compliance = mockCompliance
	t.Cleanup(func() {
		th.App.Srv().Channels().Compliance = origCompliance
	})

	deniedClient := th.CreateClient()
	th.LoginBasic2WithClient(t, deniedClient)
	th.LoginSystemManager(t)

	mockACS := &mocks.AccessControlServiceInterface{}
	origACS := th.App.Srv().Channels().AccessControl
	th.App.Srv().Channels().AccessControl = mockACS
	t.Cleanup(func() {
		th.App.Srv().Channels().AccessControl = origACS
	})

	delegatedUsers := map[string]bool{
		th.BasicUser.Id: true,
	}
	mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Action == model.AccessControlPolicyActionComplianceExport &&
			req.Resource.Type == model.AccessControlPolicyTypePermission &&
			req.Resource.ID == ""
	})).Return(func(_ request.CTX, req model.AccessRequest) model.AccessDecision {
		return model.AccessDecision{Decision: delegatedUsers[req.Subject.ID]}
	}, (*model.AppError)(nil))

	t.Run("admin action decisions reflect policy delegation and admin restriction", func(t *testing.T) {
		delegatedOut, resp, err := th.Client.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, model.RenderPermissionDecision{Allowed: true, Evaluated: true}, delegatedOut.Decisions[model.AccessControlPolicyActionComplianceExport])

		deniedOut, resp, err := deniedClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, model.RenderPermissionDecision{Allowed: false, Evaluated: true}, deniedOut.Decisions[model.AccessControlPolicyActionComplianceExport])

		restrictedAdminOut, resp, err := th.SystemAdminClient.GetDelegatedAdminActions(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, model.RenderPermissionDecision{Allowed: false, Evaluated: true}, restrictedAdminOut.Decisions[model.AccessControlPolicyActionComplianceExport])
	})

	t.Run("config read and patch follow compliance_export policy", func(t *testing.T) {
		cfg, resp, err := th.Client.GetConfig(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, cfg.MessageExportSettings.DailyRunTime)
		require.Equal(t, "01:00", *cfg.MessageExportSettings.DailyRunTime)

		patch := &model.Config{}
		patch.MessageExportSettings.DailyRunTime = model.NewPointer("03:30")
		patched, resp, err := th.Client.PatchConfig(context.Background(), patch)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotNil(t, patched.MessageExportSettings.DailyRunTime)
		require.Equal(t, "03:30", *patched.MessageExportSettings.DailyRunTime)

		_, resp, err = deniedClient.GetConfig(context.Background())
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = deniedClient.PatchConfig(context.Background(), patch)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		adminCfg, resp, err := th.SystemAdminClient.GetConfig(context.Background())
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Nil(t, adminCfg.MessageExportSettings.DailyRunTime)
	})

	t.Run("job create, read, manage, cancel, and download follow compliance_export policy", func(t *testing.T) {
		created, resp, err := th.Client.CreateJob(context.Background(), &model.Job{Type: model.JobTypeMessageExport})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		t.Cleanup(func() {
			_, _ = th.App.Srv().Store().Job().Delete(created.Id)
		})

		got, resp, err := th.Client.GetJob(context.Background(), created.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, created.Id, got.Id)

		byType, resp, err := th.Client.GetJobsByType(context.Background(), model.JobTypeMessageExport, 0, 10)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotEmpty(t, byType)

		resp, err = th.Client.UpdateJobStatus(context.Background(), created.Id, model.JobStatusCancelRequested, false)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		second, resp, err := th.Client.CreateJob(context.Background(), &model.Job{Type: model.JobTypeMessageExport})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		t.Cleanup(func() {
			_, _ = th.App.Srv().Store().Job().Delete(second.Id)
		})

		resp, err = th.Client.CancelJob(context.Background(), second.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		// Download passes the permission gate and reaches the is_downloadable check (400, not 403).
		dlResp, err := th.Client.DoAPIGet(context.Background(), "/jobs/"+created.Id+"/download", "")
		require.Error(t, err)
		if dlResp != nil {
			dlResp.Body.Close()
		}
		require.Equal(t, http.StatusBadRequest, dlResp.StatusCode)

		for name, client := range map[string]*model.Client4{
			"non-matching member":     deniedClient,
			"restricted system admin": th.SystemAdminClient,
		} {
			t.Run(name+" is denied", func(t *testing.T) {
				_, resp, err := client.CreateJob(context.Background(), &model.Job{Type: model.JobTypeMessageExport})
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				_, resp, err = client.GetJob(context.Background(), created.Id)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				_, resp, err = client.GetJobsByType(context.Background(), model.JobTypeMessageExport, 0, 10)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				resp, err = client.UpdateJobStatus(context.Background(), created.Id, model.JobStatusCanceled, true)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				resp, err = client.CancelJob(context.Background(), created.Id)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				dlResp, err := client.DoAPIGet(context.Background(), "/jobs/"+created.Id+"/download", "")
				require.Error(t, err)
				if dlResp != nil {
					dlResp.Body.Close()
				}
				require.Equal(t, http.StatusForbidden, dlResp.StatusCode)
			})
		}
	})

	t.Run("legacy compliance report endpoints follow compliance_export policy", func(t *testing.T) {
		report, resp, err := th.Client.CreateComplianceReport(context.Background(), &model.Compliance{
			Desc:    "Delegated compliance report",
			Type:    model.ComplianceTypeAdhoc,
			StartAt: model.GetMillis() - 60_000,
			EndAt:   model.GetMillis(),
		})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)

		reports, resp, err := th.Client.GetComplianceReports(context.Background(), 0, 10)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.NotEmpty(t, reports)

		gotReport, resp, err := th.Client.GetComplianceReport(context.Background(), report.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Equal(t, report.Id, gotReport.Id)

		for name, client := range map[string]*model.Client4{
			"non-matching member":     deniedClient,
			"restricted system admin": th.SystemAdminClient,
		} {
			t.Run(name+" is denied", func(t *testing.T) {
				_, resp, err := client.CreateComplianceReport(context.Background(), &model.Compliance{
					Desc:    "Denied report",
					Type:    model.ComplianceTypeAdhoc,
					StartAt: model.GetMillis() - 60_000,
					EndAt:   model.GetMillis(),
				})
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				_, resp, err = client.GetComplianceReports(context.Background(), 0, 10)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				_, resp, err = client.GetComplianceReport(context.Background(), report.Id)
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)

				dlResp, err := client.DoAPIGet(context.Background(), "/compliance/reports/"+report.Id+"/download", "")
				require.Error(t, err)
				if dlResp != nil {
					dlResp.Body.Close()
				}
				require.Equal(t, http.StatusForbidden, dlResp.StatusCode)
			})
		}
	})

	t.Run("health findings include compliance export findings when delegated", func(t *testing.T) {
		exportFinding := newHealthFinding("EXPORT_GR_TIMEOUT_LOW", healthcheck.SurfaceProduct)
		exportFinding.Area = model.AreaCompliance
		exportFinding.Subject = "MessageExportSettings.GlobalRelaySettings.SMTPServerTimeout"
		exportFinding.Fingerprint = healthcheck.Fingerprint(exportFinding.Code, exportFinding.Subject, "")

		exportJobFinding := newHealthFinding("JOB_FAILED", healthcheck.SurfaceProduct)
		exportJobFinding.Area = model.AreaJobs
		exportJobFinding.Subject = model.JobTypeMessageExport
		exportJobFinding.Fingerprint = healthcheck.Fingerprint(exportJobFinding.Code, exportJobFinding.Subject, "")

		storeHealthFindings(t, th, exportFinding, exportJobFinding)

		before, resp, err := th.SystemManagerClient.GetHealthFindings(context.Background(), model.HealthFindingFilter{})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Empty(t, findingFingerprints(before.Findings))

		delegatedUsers[th.SystemManagerUser.Id] = true
		t.Cleanup(func() {
			delete(delegatedUsers, th.SystemManagerUser.Id)
		})

		after, resp, err := th.SystemManagerClient.GetHealthFindings(context.Background(), model.HealthFindingFilter{})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.ElementsMatch(t, []string{exportFinding.Fingerprint, exportJobFinding.Fingerprint}, findingFingerprints(after.Findings))
	})
}
