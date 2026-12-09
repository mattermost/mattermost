// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

// setupEmergencyAccessAPI makes the mock evaluator decide like the enterprise
// one: an account the enforced Emergency access policy names gets its
// outcome, and everyone else the Default policy.
func setupEmergencyAccessAPI(t *testing.T) *TestHelper {
	t.Helper()
	th := setupAuthenticationPoliciesAPI(t)
	defaultPolicy := builtInPolicy(t, th, model.AuthenticationPolicyBuiltInDefault)
	checker := th.App.Srv().AuthenticationPolicy.(*mocks.AuthenticationPolicyInterface)
	checker.On("Evaluate", mock.Anything, mock.Anything, mock.Anything).Return(
		func(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest, _ *model.License) (*model.AuthenticationPolicyVerdict, error) {
			emergency := policies[0]
			if emergency.Mode == model.AuthenticationPolicyModeEnforced && slices.Contains(emergency.NamedAccountIds, request.Subject.ID) {
				return &model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: model.AuthenticationPolicyOutcome{
					PolicyId:    emergency.Id,
					MfaRequired: true,
					MfaMethods:  []string{model.SignInMfaTOTP},
					IfNoMethod:  model.AuthenticationPolicyIfNoMethodRefuse,
				}}, nil
			}
			return &model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: model.AuthenticationPolicyOutcome{PolicyId: defaultPolicy.Id}}, nil
		})
	_, appErr := th.App.GetSystemBot(th.Context)
	require.Nil(t, appErr)
	return th
}

// emergencyCode is the authenticator app code of the current 30 second
// window, or of a later one, since a code is accepted only once.
func emergencyCode(secret string, windowsLater ...int64) string {
	window := time.Now().UTC().Unix() / 30
	for _, later := range windowsLater {
		window += later
	}
	return fmt.Sprintf("%06d", mfa.ComputeCode(secret, window))
}

// setUpEmergencyAccount names a new account in the Emergency access policy and
// sets up its authenticator app through the setup link routes.
func setUpEmergencyAccount(t *testing.T, th *TestHelper) (*model.User, string) {
	t.Helper()
	ctx := context.Background()
	user := th.CreateUser(t)
	_, _, err := th.SystemAdminClient.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{
		Mode:            model.AuthenticationPolicyModeEnforced,
		NamedAccountIds: append(builtInPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess).NamedAccountIds, user.Id),
	})
	require.NoError(t, err)

	issue, _, err := th.SystemAdminClient.IssueEmergencySetupLink(ctx, user.Id)
	require.NoError(t, err)
	link, err := url.Parse(issue.Link)
	require.NoError(t, err)

	anonymous := th.CreateClient()
	start, _, err := anonymous.RedeemEmergencySetupLink(ctx, link.Query().Get("token"))
	require.NoError(t, err)
	_, err = anonymous.ConfirmEmergencySetup(ctx, start.ConfirmToken, emergencyCode(start.Secret))
	require.NoError(t, err)
	return user, start.Secret
}

func TestEmergencyAccessAPI(t *testing.T) {
	th := setupEmergencyAccessAPI(t)
	ctx := context.Background()

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		user := th.CreateUser(t)
		policy, _, err := client.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{
			Mode:            model.AuthenticationPolicyModeEnforced,
			NamedAccountIds: []string{user.Id},
		})
		require.NoError(t, err)
		assert.Equal(t, model.AuthenticationPolicyModeEnforced, policy.Mode)
		assert.Equal(t, []string{user.Id}, []string(policy.NamedAccountIds))

		accounts, _, err := client.GetEmergencyAccessAccounts(ctx)
		require.NoError(t, err)
		require.Len(t, accounts, 1)
		assert.Equal(t, model.EmergencyAccessAccount{UserId: user.Id, Username: user.Username, Active: true, HasPassword: true}, *accounts[0])

		issue, resp, err := client.IssueEmergencySetupLink(ctx, user.Id)
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		assert.Contains(t, issue.Link, model.EmergencySetupPagePath+"?token=")

		_, _, err = client.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{Mode: model.AuthenticationPolicyModeOff, NamedAccountIds: []string{}})
		require.NoError(t, err)
	})

	t.Run("a delegated admin can only read", func(t *testing.T) {
		user := th.CreateUser(t)
		for _, permission := range []string{
			model.PermissionSysconsoleReadAuthenticationPolicies.Id,
			model.PermissionSysconsoleWriteAuthenticationPolicies.Id,
		} {
			th.AddPermissionToRole(t, permission, model.SystemUserRoleId)
			t.Cleanup(func() { th.RemovePermissionFromRole(t, permission, model.SystemUserRoleId) })
		}

		_, _, err := th.Client.GetEmergencyAccessAccounts(ctx)
		require.NoError(t, err)

		_, resp, err := th.Client.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{
			Mode:            model.AuthenticationPolicyModeEnforced,
			NamedAccountIds: []string{th.BasicUser.Id},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		assert.Equal(t, model.AuthenticationPolicyModeOff, builtInPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess).Mode)

		_, resp, err = th.Client.IssueEmergencySetupLink(ctx, user.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("a member cannot read the accounts", func(t *testing.T) {
		_, resp, err := th.Client.GetEmergencyAccessAccounts(ctx)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("a bad body is refused", func(t *testing.T) {
		for name, send := range map[string]func() (*http.Response, error){
			"policy": func() (*http.Response, error) {
				return th.SystemAdminClient.DoAPIPut(ctx, "/authentication_policies/emergency_access", "{")
			},
			"sign-in": func() (*http.Response, error) { return th.CreateClient().DoAPIPost(ctx, "/users/login/emergency", "{") },
			"redeem": func() (*http.Response, error) {
				return th.CreateClient().DoAPIPost(ctx, "/users/login/emergency/setup/redeem", "{")
			},
			"confirm": func() (*http.Response, error) {
				return th.CreateClient().DoAPIPost(ctx, "/users/login/emergency/setup/confirm", "{")
			},
		} {
			t.Run(name, func(t *testing.T) {
				r, err := send()
				require.Error(t, err)
				require.NotNil(t, r)
				defer r.Body.Close()
				assert.Equal(t, http.StatusBadRequest, r.StatusCode)
			})
		}
	})

	t.Run("signs in for one hour, telling refusals apart only after the password", func(t *testing.T) {
		user, secret := setUpEmergencyAccount(t, th)
		client := th.CreateClient()

		_, resp, err := client.LoginEmergency(ctx, &model.EmergencySignIn{LoginId: th.BasicUser.Username, Password: "not the password", Token: "000000"})
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.emergency.invalid_credentials.app_error")

		_, resp, err = client.LoginEmergency(ctx, &model.EmergencySignIn{LoginId: th.BasicUser.Username, Password: th.BasicUser.Password, Token: "000000"})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.emergency.not_allowed.app_error")

		signedIn, _, err := client.LoginEmergency(ctx, &model.EmergencySignIn{LoginId: user.Username, Password: user.Password, Token: emergencyCode(secret, 1)})
		require.NoError(t, err)
		assert.Equal(t, user.Id, signedIn.Id)
		assert.Empty(t, signedIn.Password)
		require.NotEmpty(t, client.AuthToken)

		session, appErr := th.App.GetSession(client.AuthToken)
		require.Nil(t, appErr)
		assert.Equal(t, "true", session.Props[model.SessionPropEmergencyAccess])
		assert.InDelta(t, session.CreateAt+time.Hour.Milliseconds(), session.ExpiresAt, float64(time.Minute.Milliseconds()))

		me, _, err := client.GetMe(ctx, "")
		require.NoError(t, err)
		assert.Equal(t, user.Id, me.Id)
	})

	t.Run("the setup link routes need no session and work once", func(t *testing.T) {
		user := th.CreateUser(t)
		_, _, err := th.SystemAdminClient.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{
			Mode:            model.AuthenticationPolicyModeEnforced,
			NamedAccountIds: []string{user.Id},
		})
		require.NoError(t, err)
		issue, _, err := th.SystemAdminClient.IssueEmergencySetupLink(ctx, user.Id)
		require.NoError(t, err)
		link, err := url.Parse(issue.Link)
		require.NoError(t, err)
		token := link.Query().Get("token")

		anonymous := th.CreateClient()
		start, _, err := anonymous.RedeemEmergencySetupLink(ctx, token)
		require.NoError(t, err)
		assert.Empty(t, anonymous.AuthToken, "a setup link never signs anyone in")

		_, resp, err := anonymous.RedeemEmergencySetupLink(ctx, token)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error")

		_, err = anonymous.ConfirmEmergencySetup(ctx, start.ConfirmToken, emergencyCode(start.Secret))
		require.NoError(t, err)
		assert.Empty(t, anonymous.AuthToken)

		_, resp, err = th.SystemAdminClient.IssueEmergencySetupLink(ctx, user.Id)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.emergency_access.already_set_up.app_error")
	})
}

func TestEmergencyAccessAPIFlagOff(t *testing.T) {
	th := Setup(t).InitBasic(t)
	ctx := context.Background()
	require.False(t, th.App.Srv().Platform().MultiAuthPolicyEnabled())

	_, resp, err := th.SystemAdminClient.UpdateEmergencyAccessPolicy(ctx, &model.EmergencyAccessPolicyPatch{Mode: model.AuthenticationPolicyModeOff})
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	_, resp, err = th.SystemAdminClient.GetEmergencyAccessAccounts(ctx)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	_, resp, err = th.SystemAdminClient.IssueEmergencySetupLink(ctx, th.BasicUser.Id)
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)

	client := th.CreateClient()
	_, resp, err = client.LoginEmergency(ctx, &model.EmergencySignIn{LoginId: th.BasicUser.Username, Password: th.BasicUser.Password, Token: "000000"})
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	_, resp, err = client.RedeemEmergencySetupLink(ctx, "token")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
	resp, err = client.ConfirmEmergencySetup(ctx, "token", "000000")
	require.Error(t, err)
	CheckNotImplementedStatus(t, resp)
}
