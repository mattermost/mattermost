// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

// setupAuthenticationPoliciesAPI starts a server with the MultiAuthPolicy flag
// on and an Enterprise license. The enterprise expression check is a mock that
// accepts every policy.
func setupAuthenticationPoliciesAPI(t *testing.T) *TestHelper {
	t.Helper()
	th := setupCopiedSettingsAPI(t)
	checker := &mocks.AuthenticationPolicyInterface{}
	checker.On("CheckPolicy", mock.Anything, mock.Anything).Return(nil)
	th.App.Srv().AuthenticationPolicy = checker
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	return th
}

func newAPITestPolicy(name string) *model.AuthenticationPolicy {
	return &model.AuthenticationPolicy{
		Name:               name,
		Mode:               model.AuthenticationPolicyModeEnforced,
		Who:                `"system_admin" in user.roles`,
		MfaRequired:        true,
		MfaMethods:         model.StringArray{model.SignInMfaTOTP},
		IfNoMethod:         model.AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: model.StringArray{model.SignInProviderEmail},
	}
}

func builtInPolicy(t *testing.T, th *TestHelper, builtIn string) *model.AuthenticationPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltIn(builtIn)
	require.NoError(t, err)
	return policy
}

func TestAuthenticationPoliciesAPI(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		created, resp, err := client.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Admins"))
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		assert.True(t, model.IsValidId(created.Id))

		other, _, err := client.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Others"))
		require.NoError(t, err)

		list, _, err := client.GetAuthenticationPolicies(ctx)
		require.NoError(t, err)
		require.Len(t, list, 4)
		assert.Equal(t, model.AuthenticationPolicyBuiltInEmergencyAccess, list[0].BuiltIn)
		assert.Equal(t, created.Id, list[1].Id)
		assert.Equal(t, model.AuthenticationPolicyBuiltInDefault, list[3].BuiltIn)

		got, _, err := client.GetAuthenticationPolicy(ctx, created.Id)
		require.NoError(t, err)
		assert.Equal(t, "Admins", got.Name)

		got.Name = "System admins"
		updated, _, err := client.UpdateAuthenticationPolicy(ctx, got)
		require.NoError(t, err)
		assert.Equal(t, "System admins", updated.Name)

		ordered, _, err := client.ReorderAuthenticationPolicies(ctx, []string{other.Id, created.Id})
		require.NoError(t, err)
		assert.Equal(t, other.Id, ordered[1].Id)

		_, err = client.DeleteAuthenticationPolicy(ctx, created.Id)
		require.NoError(t, err)
		_, err = client.DeleteAuthenticationPolicy(ctx, other.Id)
		require.NoError(t, err)
		_, resp, err = client.GetAuthenticationPolicy(ctx, created.Id)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)
	})

	t.Run("built-in policies are refused here", func(t *testing.T) {
		emergency := builtInPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess)
		changed := newAPITestPolicy("Mine")
		changed.Id = emergency.Id
		_, resp, err := th.SystemAdminClient.UpdateAuthenticationPolicy(ctx, changed)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.authentication_policy.built_in.app_error")

		resp, err = th.SystemAdminClient.DeleteAuthenticationPolicy(ctx, builtInPolicy(t, th, model.AuthenticationPolicyBuiltInDefault).Id)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("bad requests", func(t *testing.T) {
		created, _, err := th.SystemAdminClient.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Body"))
		require.NoError(t, err)
		mismatched := created.Clone()
		mismatched.Id = model.NewId()
		mismatchedBody, err := json.Marshal(mismatched)
		require.NoError(t, err)

		for name, send := range map[string]func() (*http.Response, error){
			"broken update": func() (*http.Response, error) {
				return th.SystemAdminClient.DoAPIPut(ctx, "/authentication_policies/"+created.Id, "{")
			},
			"broken create": func() (*http.Response, error) {
				return th.SystemAdminClient.DoAPIPost(ctx, "/authentication_policies", "not json")
			},
			"broken order": func() (*http.Response, error) {
				return th.SystemAdminClient.DoAPIPut(ctx, "/authentication_policies/order", "[")
			},
			"body id differs from the path": func() (*http.Response, error) {
				return th.SystemAdminClient.DoAPIPut(ctx, "/authentication_policies/"+created.Id, string(mismatchedBody))
			},
		} {
			t.Run(name, func(t *testing.T) {
				r, sendErr := send()
				require.Error(t, sendErr)
				require.NotNil(t, r)
				defer r.Body.Close()
				assert.Equal(t, http.StatusBadRequest, r.StatusCode)
			})
		}

		_, resp, err := th.SystemAdminClient.ReorderAuthenticationPolicies(ctx, []string{model.NewId()})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.authentication_policy.order.app_error")
	})
}

func TestAuthenticationPoliciesAPIPermissions(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()
	client := th.Client

	existing, _, err := th.SystemAdminClient.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Existing"))
	require.NoError(t, err)

	t.Run("a member can do nothing", func(t *testing.T) {
		_, resp, err := client.GetAuthenticationPolicies(ctx)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.GetAuthenticationPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Mine"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.UpdateAuthenticationPolicy(ctx, existing)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		_, resp, err = client.ReorderAuthenticationPolicies(ctx, []string{existing.Id})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		resp, err = client.DeleteAuthenticationPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.AddPermissionToRole(t, model.PermissionSysconsoleReadAuthenticationPolicies.Id, model.SystemUserRoleId)
	t.Cleanup(func() {
		th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadAuthenticationPolicies.Id, model.SystemUserRoleId)
	})

	t.Run("the read permission reads only", func(t *testing.T) {
		list, _, err := client.GetAuthenticationPolicies(ctx)
		require.NoError(t, err)
		assert.Len(t, list, 3)
		_, _, err = client.GetAuthenticationPolicy(ctx, existing.Id)
		require.NoError(t, err)
		_, resp, err := client.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Mine"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	th.AddPermissionToRole(t, model.PermissionSysconsoleWriteAuthenticationPolicies.Id, model.SystemUserRoleId)
	t.Cleanup(func() {
		th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAuthenticationPolicies.Id, model.SystemUserRoleId)
	})
	sessions := defaultSessionPolicy(t, th)

	t.Run("the write permission changes policies but attaches no session policy", func(t *testing.T) {
		// Mine does not affect system admins, so no manage_system is needed.
		minePolicy := newAPITestPolicy("Mine")
		minePolicy.Who = `"system_guest" in user.roles`
		mine, _, err := client.CreateAuthenticationPolicy(ctx, minePolicy)
		require.NoError(t, err)

		withSession := newAPITestPolicy("With sessions")
		withSession.Who = minePolicy.Who
		withSession.SessionPolicyId = sessions.Id
		_, resp, err := client.CreateAuthenticationPolicy(ctx, withSession)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		mine.SessionPolicyId = sessions.Id
		_, resp, err = client.UpdateAuthenticationPolicy(ctx, mine)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		// Reordering above the policy that affects system admins needs
		// manage_system too.
		_, resp, err = client.ReorderAuthenticationPolicies(ctx, []string{mine.Id, existing.Id})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, err = client.DeleteAuthenticationPolicy(ctx, mine.Id)
		require.NoError(t, err)
	})

	t.Run("manage_system is needed for changes that affect system admins", func(t *testing.T) {
		_, resp, err := client.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Admins policy"))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = client.UpdateAuthenticationPolicy(ctx, existing)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		resp, err = client.DeleteAuthenticationPolicy(ctx, existing.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("built-in policies stay out of reach of the page permission", func(t *testing.T) {
		emergency := builtInPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess)
		changed := newAPITestPolicy("Mine")
		changed.Id = emergency.Id
		_, resp, err := client.UpdateAuthenticationPolicy(ctx, changed)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		assert.Equal(t, model.AuthenticationPolicyModeOff, builtInPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess).Mode)
	})

	th.AddPermissionToRole(t, model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
	t.Cleanup(func() {
		th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
	})

	t.Run("the session policies permission attaches session policies", func(t *testing.T) {
		withSession := newAPITestPolicy("With sessions")
		withSession.Who = `"system_guest" in user.roles`
		withSession.SessionPolicyId = sessions.Id
		saved, _, err := client.CreateAuthenticationPolicy(ctx, withSession)
		require.NoError(t, err)
		assert.Equal(t, sessions.Id, saved.SessionPolicyId)

		th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAuthenticationSessionPolicies.Id, model.SystemUserRoleId)
		saved.Name = "Renamed"
		_, _, err = client.UpdateAuthenticationPolicy(ctx, saved)
		require.NoError(t, err, "an edit that keeps the session policy needs no session policy permission")
	})
}

func TestAuthenticationPoliciesAPIFlagOff(t *testing.T) {
	th := Setup(t).InitBasic(t)
	ctx := context.Background()
	require.False(t, th.App.Srv().Platform().MultiAuthPolicyEnabled())

	_, resp, err := th.SystemAdminClient.GetAuthenticationPolicies(ctx)
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)
	CheckErrorID(t, err, "app.authentication_policy.disabled.app_error")

	_, resp, err = th.SystemAdminClient.CreateAuthenticationPolicy(ctx, newAPITestPolicy("New"))
	require.Error(t, err)
	CheckNotFoundStatus(t, resp)
}

func TestAuthenticationPoliciesAPILicense(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()
	saved, _, err := th.SystemAdminClient.CreateAuthenticationPolicy(ctx, newAPITestPolicy("Saved"))
	require.NoError(t, err)

	th.App.Srv().SetLicense(nil)
	_, resp, err := th.SystemAdminClient.CreateAuthenticationPolicy(ctx, newAPITestPolicy("New"))
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	CheckErrorID(t, err, "app.authentication_policy.license.app_error")

	saved.Mode = model.AuthenticationPolicyModeOff
	off, _, err := th.SystemAdminClient.UpdateAuthenticationPolicy(ctx, saved)
	require.NoError(t, err)
	assert.Equal(t, model.AuthenticationPolicyModeOff, off.Mode)
	_, err = th.SystemAdminClient.DeleteAuthenticationPolicy(ctx, saved.Id)
	require.NoError(t, err)
}

func TestSimulateAuthenticationPoliciesAPI(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	ctx := context.Background()
	checker := th.App.Srv().AuthenticationPolicy.(*mocks.AuthenticationPolicyInterface)
	checker.On("Simulate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(func(policies []*model.AuthenticationPolicy, users []model.AuthenticationPolicySimulationUser, _ *model.AuthenticationPolicySignIn, _ *model.License) (*model.AuthenticationPolicySimulation, error) {
		results := make([]model.AuthenticationPolicySimulationResult, 0, len(users))
		for _, u := range users {
			results = append(results, model.AuthenticationPolicySimulationResult{UserId: u.Subject.ID, Verdict: &model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: model.AuthenticationPolicyOutcome{PolicyId: policies[len(policies)-1].Id}}})
		}
		return &model.AuthenticationPolicySimulation{Users: results, Warnings: []model.AuthenticationPolicySimulationWarning{}}, nil
	})
	request := &model.AuthenticationPolicySimulationRequest{UserIds: []string{th.BasicUser.Id}, Policy: newAPITestPolicy("Draft")}

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		sim, _, err := client.SimulateAuthenticationPolicies(ctx, request)
		require.NoError(t, err)
		require.Len(t, sim.Users, 1)
		assert.Equal(t, th.BasicUser.Id, sim.Users[0].UserId)
		assert.Equal(t, builtInPolicy(t, th, model.AuthenticationPolicyBuiltInDefault).Id, sim.Users[0].Verdict.PolicyId)
	})

	t.Run("the read permission is enough for the saved policies, a draft needs write, and nothing is saved", func(t *testing.T) {
		_, resp, err := th.Client.SimulateAuthenticationPolicies(ctx, request)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		th.AddPermissionToRole(t, model.PermissionSysconsoleReadAuthenticationPolicies.Id, model.SystemUserRoleId)
		t.Cleanup(func() {
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleReadAuthenticationPolicies.Id, model.SystemUserRoleId)
		})
		_, _, err = th.Client.SimulateAuthenticationPolicies(ctx, &model.AuthenticationPolicySimulationRequest{UserIds: request.UserIds})
		require.NoError(t, err)
		_, resp, err = th.Client.SimulateAuthenticationPolicies(ctx, request)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		th.AddPermissionToRole(t, model.PermissionSysconsoleWriteAuthenticationPolicies.Id, model.SystemUserRoleId)
		t.Cleanup(func() {
			th.RemovePermissionFromRole(t, model.PermissionSysconsoleWriteAuthenticationPolicies.Id, model.SystemUserRoleId)
		})
		_, _, err = th.Client.SimulateAuthenticationPolicies(ctx, request)
		require.NoError(t, err)
		policies, _, err := th.SystemAdminClient.GetAuthenticationPolicies(ctx)
		require.NoError(t, err)
		assert.Len(t, policies, 2)
	})

	t.Run("bad requests", func(t *testing.T) {
		r, err := th.SystemAdminClient.DoAPIPost(ctx, "/authentication_policies/simulate", "{")
		require.Error(t, err)
		require.NotNil(t, r)
		defer r.Body.Close()
		assert.Equal(t, http.StatusBadRequest, r.StatusCode)

		_, resp, err := th.SystemAdminClient.SimulateAuthenticationPolicies(ctx, &model.AuthenticationPolicySimulationRequest{UserIds: []string{"nope"}})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})
}
