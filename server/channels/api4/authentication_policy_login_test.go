// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

func TestLoginEnforcesAuthenticationPolicies(t *testing.T) {
	th := setupAuthenticationPoliciesAPI(t)
	checker := th.App.Srv().AuthenticationPolicy.(*mocks.AuthenticationPolicyInterface)
	policy, err := th.App.CreateAuthenticationPolicy(th.Context, newAPITestPolicy("Admins"))
	require.NoError(t, err)

	decide := func(t *testing.T, outcome model.AuthenticationPolicyOutcome) {
		t.Helper()
		outcome.PolicyId = policy.Id
		checker.ExpectedCalls = filterCalls(checker.ExpectedCalls, "Evaluate")
		checker.On("Evaluate", mock.Anything, mock.Anything, mock.Anything).
			Return(&model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: outcome}, nil)
	}
	evaluations := func() int {
		n := 0
		for _, call := range checker.Calls {
			if call.Method == "Evaluate" {
				n++
			}
		}
		return n
	}
	withApp := func(t *testing.T) (*model.User, string) {
		t.Helper()
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
		user := th.CreateUser(t)
		secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
		require.Nil(t, appErr)
		require.NoError(t, th.Server.Store().User().UpdateMfaActive(user.Id, true))
		th.App.InvalidateCacheForUser(user.Id)
		return user, secret.Secret
	}
	code := func(secret string) string {
		return fmt.Sprintf("%06d", mfa.ComputeCode(secret, time.Now().UTC().Unix()/30))
	}

	t.Run("a refusal is told only after the password is right", func(t *testing.T) {
		user := th.CreateUser(t)
		decide(t, model.AuthenticationPolicyOutcome{Refusal: model.AuthenticationPolicyRefusalProviderNotAllowed})
		client := th.CreateClient()

		before := evaluations()
		_, resp, err := client.Login(context.Background(), user.Email, "not the password")
		require.Error(t, err)
		CheckUnauthorizedStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.invalid_credentials_email_username")
		assert.Equal(t, before, evaluations(), "a wrong password never reaches the policies")

		_, resp, err = client.Login(context.Background(), user.Email, user.Password)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.provider_not_allowed.app_error")
		assert.Empty(t, client.AuthToken)

		events, searchErr := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{UserId: user.Id, PolicyId: policy.Id})
		require.NoError(t, searchErr)
		require.Len(t, events, 1, "the policy refusal is logged once")
		assert.Equal(t, "api.user.login.provider_not_allowed.app_error", events[0].Reason)

		all, searchErr := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{UserId: user.Id})
		require.NoError(t, searchErr)
		assert.Len(t, all, 2)
	})

	t.Run("a policy that cannot be evaluated refuses behind the usual message", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.ExpectedCalls = filterCalls(checker.ExpectedCalls, "Evaluate")
		checker.On("Evaluate", mock.Anything, mock.Anything, mock.Anything).Return(nil, fmt.Errorf("evaluator broke"))
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		require.Error(t, err)
		CheckErrorID(t, err, "api.user.login.invalid_credentials_email_username")
		assert.Empty(t, client.AuthToken)
	})

	t.Run("a policy asks for the authenticator app with the global switch off", func(t *testing.T) {
		user, secret := withApp(t)
		require.False(t, *th.App.Config().ServiceSettings.EnableMultifactorAuthentication)
		decide(t, model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp})
		client := th.CreateClient()

		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		require.Error(t, err)
		CheckErrorID(t, err, "mfa.validate_token.authenticate.app_error")

		_, _, err = client.LoginWithMFA(context.Background(), user.Email, user.Password, "000000")
		require.Error(t, err)
		CheckErrorID(t, err, "api.user.check_user_mfa.bad_code.app_error")

		_, _, err = client.LoginWithMFA(context.Background(), user.Email, user.Password, code(secret))
		require.NoError(t, err)
		session, sessionErr := th.App.Srv().Store().Session().Get(th.Context, client.AuthToken)
		require.NoError(t, sessionErr)
		assert.Equal(t, policy.Id, session.AuthPolicyId)
		assert.Equal(t, model.SignInMfaTOTP, session.MfaMethod)
	})

	t.Run("MFA to set up restricts the new session", func(t *testing.T) {
		user := th.CreateUser(t)
		decide(t, model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp})
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		require.NoError(t, err)

		_, _, err = client.GetMe(context.Background(), "")
		require.NoError(t, err)
		_, resp, err := client.GetTeamsForUser(context.Background(), user.Id, "")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.context.mfa_required.app_error")
	})

	t.Run("with the flag off the policies are not asked", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true) })
		decide(t, model.AuthenticationPolicyOutcome{Refusal: model.AuthenticationPolicyRefusalConditionRefused})
		before := evaluations()
		_, _, err := th.CreateClient().Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
		require.NoError(t, err)
		assert.Equal(t, before, evaluations())
	})
}

func filterCalls(calls []*mock.Call, method string) []*mock.Call {
	kept := calls[:0]
	for _, call := range calls {
		if call.Method != method {
			kept = append(kept, call)
		}
	}
	return kept
}
