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

func newAPITestSessionPolicy(name string) *model.SessionPolicy {
	return &model.SessionPolicy{Name: name, MaxLengthWebHours: new(8), MaxConcurrentSessions: new(3)}
}

func TestSessionPoliciesAPI(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		ctx := context.Background()
		saved, resp, err := client.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Contractors"))
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		assert.True(t, model.IsValidId(saved.Id))

		list, _, err := client.GetSessionPolicies(ctx)
		require.NoError(t, err)
		require.Len(t, list, 3)
		assert.Equal(t, model.SessionPolicyBuiltInDefault, list[0].BuiltIn)
		assert.Equal(t, model.SessionPolicyBuiltInSSO, list[1].BuiltIn)
		assert.Equal(t, saved.Id, list[2].Id)

		got, _, err := client.GetSessionPolicy(ctx, saved.Id)
		require.NoError(t, err)
		assert.Equal(t, saved, got)

		saved.MaxLengthMobileHours = new(0)
		updated, _, err := client.UpdateSessionPolicy(ctx, saved)
		require.NoError(t, err)
		assert.Equal(t, new(0), updated.MaxLengthMobileHours)

		check, _, err := client.CheckSessionPolicy(ctx, &model.SessionPolicy{
			Name: "One", MaxConcurrentSessions: new(1), WhenLimitReached: model.SessionPolicyWhenLimitRefuseNew,
		})
		require.NoError(t, err)
		assert.Equal(t, []string{model.SessionPolicyWarningRefuseAtOneSession}, check.Warnings)

		defaultSession := list[0]
		defaultSession.MaxLengthWebHours = new(40)
		_, _, err = client.UpdateSessionPolicy(ctx, defaultSession)
		require.NoError(t, err)
		assert.Equal(t, 40, *th.App.Config().ServiceSettings.SessionLengthWebInHours)

		_, err = client.DeleteSessionPolicy(ctx, saved.Id)
		require.NoError(t, err)
		_, resp, err = client.GetSessionPolicy(ctx, saved.Id)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	}, "create, read, change, check and delete")

	t.Run("bad requests", func(t *testing.T) {
		ctx := context.Background()
		client := th.SystemAdminClient
		policy, _, err := client.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Contractors"))
		require.NoError(t, err)

		other := policy.Clone()
		other.Id = model.NewId()
		resp, err := client.DoAPIPut(ctx, "/session_policies/"+policy.Id, `{"id":"`+other.Id+`"}`)
		require.Error(t, err)
		CheckBadRequestStatus(t, model.BuildResponse(resp))

		for _, call := range []func() (*http.Response, error){
			func() (*http.Response, error) { return client.DoAPIPost(ctx, "/session_policies", "{") },
			func() (*http.Response, error) { return client.DoAPIPost(ctx, "/session_policies/check", "{") },
			func() (*http.Response, error) { return client.DoAPIPut(ctx, "/session_policies/"+policy.Id, "{") },
			func() (*http.Response, error) {
				return client.DoAPIPost(ctx, "/session_policies/check", `{"id":"bad"}`)
			},
		} {
			resp, callErr := call()
			require.Error(t, callErr)
			CheckBadRequestStatus(t, model.BuildResponse(resp))
		}

		_, resp2, err := client.GetSessionPolicy(ctx, "bad")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)
		resp2, err = client.DeleteSessionPolicy(ctx, "bad")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)
		_, resp2, err = client.UpdateSessionPolicy(ctx, &model.SessionPolicy{Id: "bad"})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)
		_, resp2, err = client.UpdateSessionPolicy(ctx, &model.SessionPolicy{Id: model.NewId(), Name: "Gone"})
		require.Error(t, err)
		CheckNotFoundStatus(t, resp2)
		_, resp2, err = client.CheckSessionPolicy(ctx, &model.SessionPolicy{Id: model.NewId(), Name: "Gone"})
		require.Error(t, err)
		CheckNotFoundStatus(t, resp2)
		_, resp2, err = client.CreateSessionPolicy(ctx, &model.SessionPolicy{Name: ""})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)
		_, resp2, err = client.CheckSessionPolicy(ctx, &model.SessionPolicy{Name: ""})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)
		policy.MaxAgeHours = new(-1)
		_, resp2, err = client.UpdateSessionPolicy(ctx, policy)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp2)

		attaching := newAPITestPolicy("Contractors")
		attaching.SessionPolicyId = policy.Id
		_, _, err = client.CreateAuthenticationPolicy(ctx, attaching)
		require.NoError(t, err)
		resp2, err = client.DeleteSessionPolicy(ctx, policy.Id)
		require.Error(t, err)
		assert.Equal(t, http.StatusConflict, resp2.StatusCode)
		CheckErrorID(t, err, "app.session_policy.attached.app_error")
	})
}

func TestSessionPoliciesAPIPermissions(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()
	client := th.Client

	existing, _, err := th.SystemAdminClient.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Existing"))
	require.NoError(t, err)
	defaultSession := defaultSessionPolicy(t, th)

	t.Run("a member can do nothing", func(t *testing.T) {
		_, resp, err := client.GetSessionPolicies(ctx)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.GetSessionPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Mine"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.UpdateSessionPolicy(ctx, existing)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.CheckSessionPolicy(ctx, newAPITestSessionPolicy("Mine"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		resp, err = client.DeleteSessionPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("Session Lengths covers only the built-in policies", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadEnvironmentSessionLengths.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteEnvironmentSessionLengths.Id, model.SystemUserRoleId)
		t.Cleanup(func() {
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadEnvironmentSessionLengths.Id, model.SystemUserRoleId)
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteEnvironmentSessionLengths.Id, model.SystemUserRoleId)
		})

		list, _, err := client.GetSessionPolicies(ctx)
		require.NoError(t, err)
		require.Len(t, list, 2)
		assert.NotEmpty(t, list[0].BuiltIn)
		assert.NotEmpty(t, list[1].BuiltIn)
		_, resp, err := client.GetSessionPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		builtIn, _, err := client.GetSessionPolicy(ctx, defaultSession.Id)
		require.NoError(t, err)
		builtIn.MaxLengthMobileHours = new(11)
		_, _, err = client.UpdateSessionPolicy(ctx, builtIn)
		require.NoError(t, err)
		_, _, err = client.CheckSessionPolicy(ctx, builtIn)
		require.NoError(t, err)

		_, resp, err = client.UpdateSessionPolicy(ctx, existing)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Mine"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("the Session Policies permissions cover every policy", func(t *testing.T) {
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
		t.Cleanup(func() {
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
		})

		list, _, err := client.GetSessionPolicies(ctx)
		require.NoError(t, err)
		assert.Len(t, list, 3)
		mine, _, err := client.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Mine"))
		require.NoError(t, err)
		_, err = client.DeleteSessionPolicy(ctx, mine.Id)
		require.NoError(t, err)
	})
}

func TestSessionPoliciesAPIRestrictedAdmins(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()

	t.Run("Cloud hides and keeps the built-in limits", func(t *testing.T) {
		cloud := model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)
		cloud.Features.Cloud = new(true)
		th.App.Srv().SetLicense(cloud)
		t.Cleanup(func() { th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)) })

		list, _, err := th.SystemAdminClient.GetSessionPolicies(ctx)
		require.NoError(t, err)
		require.Len(t, list, 2)
		assert.Nil(t, list[0].MaxLengthWebHours)
		got, _, err := th.SystemAdminClient.GetSessionPolicy(ctx, list[1].Id)
		require.NoError(t, err)
		assert.Nil(t, got.MaxLengthWebHours)

		defaultSession, _, err := th.LocalClient.GetSessionPolicy(ctx, list[0].Id)
		require.NoError(t, err)
		require.NotNil(t, defaultSession.MaxLengthWebHours, "local mode sees them")
		_, resp, err := th.SystemAdminClient.UpdateSessionPolicy(ctx, defaultSession)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.session_policy.restricted.app_error")
		_, _, err = th.LocalClient.UpdateSessionPolicy(ctx, defaultSession)
		require.NoError(t, err)

		mine, _, err := th.SystemAdminClient.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Mine"))
		require.NoError(t, err, "a policy admins created is not restricted")
		assert.Equal(t, new(8), mine.MaxLengthWebHours)
	})

	t.Run("RestrictSystemAdmin keeps the built-in limits", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = false })
		})
		sso, _, err := th.SystemAdminClient.GetSessionPolicy(ctx, defaultSessionPolicy(t, th).Id)
		require.NoError(t, err)
		require.NotNil(t, sso.MaxLengthWebHours)
		_, resp, err := th.SystemAdminClient.UpdateSessionPolicy(ctx, sso)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestSessionPoliciesAPIFlagOffAndLicense(t *testing.T) {
	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		ctx := context.Background()
		_, resp, err := th.SystemAdminClient.GetSessionPolicies(ctx)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		_, resp, err = th.SystemAdminClient.GetSessionPolicy(ctx, model.NewId())
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		_, resp, err = th.SystemAdminClient.CheckSessionPolicy(ctx, newAPITestSessionPolicy("New"))
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	t.Run("an expired license still reads and deletes", func(t *testing.T) {
		th := setupAuthenticationPoliciesAPI(t)
		ctx := context.Background()
		saved, _, err := th.SystemAdminClient.CreateSessionPolicy(ctx, newAPITestSessionPolicy("Saved"))
		require.NoError(t, err)

		th.App.Srv().SetLicense(nil)
		_, resp, err := th.SystemAdminClient.CreateSessionPolicy(ctx, newAPITestSessionPolicy("New"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "app.session_policy.license.app_error")
		_, resp, err = th.SystemAdminClient.UpdateSessionPolicy(ctx, saved)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, _, err = th.SystemAdminClient.GetSessionPolicy(ctx, saved.Id)
		require.NoError(t, err)
		_, err = th.SystemAdminClient.DeleteSessionPolicy(ctx, saved.Id)
		require.NoError(t, err)
	})
}
