// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func simulatedUser(t *testing.T, checker *fakePolicyChecker, userID string) model.AuthenticationPolicySimulationUser {
	t.Helper()
	for _, u := range checker.simUsers {
		if u.Subject.ID == userID {
			return u
		}
	}
	require.Failf(t, "user not simulated", "user %s", userID)
	return model.AuthenticationPolicySimulationUser{}
}

func TestSimulateAuthenticationPolicies(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)

	saved, err := th.App.CreateAuthenticationPolicy(newAppTestPolicy("Saved"))
	require.NoError(t, err)

	t.Run("named people, with what who reads", func(t *testing.T) {
		group := th.CreateGroup(t)
		_, appErr := th.App.UpsertGroupMember(group.Id, th.BasicUser.Id)
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateActive(th.Context, th.BasicUser2, true)
		require.Nil(t, appErr)
		sso := th.CreateUser(t)
		_, err := th.App.Srv().Store().User().UpdateAuthData(sso.Id, model.UserAuthServiceSaml, model.NewPointer("sso-"+sso.Id), "", false)
		require.NoError(t, err)
		require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderSaml, &model.ProviderMfaMapping{AuthnContext: []string{"mfa"}}))
		require.NoError(t, th.App.Srv().Store().User().UpdateMfaActive(th.BasicUser2.Id, true))

		signIn := &model.AuthenticationPolicySignIn{IPAddress: "10.0.0.1", Client: model.AuthenticationPolicyClientWeb}
		sim, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{
			UserIds: []string{th.BasicUser.Id, th.BasicUser2.Id, sso.Id},
			SignIn:  signIn,
		})
		require.NoError(t, err)
		assert.Len(t, sim.Users, 3, "named people get their verdicts")
		assert.Equal(t, signIn, checker.simSignIn)
		require.Len(t, checker.simPolicies, 3)
		assert.Equal(t, saved.Id, checker.simPolicies[1].Id)

		basic := simulatedUser(t, checker, th.BasicUser.Id)
		assert.Equal(t, model.SignInProviderEmail, basic.ProviderId)
		assert.True(t, basic.HasPassword)
		assert.Equal(t, []string{group.Id}, basic.Subject.Groups)
		assert.Contains(t, basic.Subject.Roles, model.SystemUserRoleId)
		assert.Equal(t, th.BasicUser.Email, basic.Subject.Email)
		assert.False(t, basic.MfaSetUp.Totp)

		assert.True(t, simulatedUser(t, checker, th.BasicUser2.Id).MfaSetUp.Totp)

		ssoUser := simulatedUser(t, checker, sso.Id)
		assert.Equal(t, model.SignInProviderSaml, ssoUser.ProviderId)
		assert.False(t, ssoUser.HasPassword)
		assert.True(t, ssoUser.MfaSetUp.ProviderMfa, "SAML has values mapped")
		assert.Empty(t, ssoUser.Subject.Groups)
	})

	t.Run("everyone active, without per-person verdicts", func(t *testing.T) {
		inactive := th.CreateUser(t)
		_, appErr := th.App.UpdateActive(th.Context, inactive, false)
		require.Nil(t, appErr)
		bot := th.CreateBot(t)

		sim, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{})
		require.NoError(t, err)
		assert.Empty(t, sim.Users)
		assert.False(t, sim.Truncated)
		assert.Nil(t, checker.simSignIn, "conditions are not checked without a sign-in")
		ids := map[string]bool{}
		for _, u := range checker.simUsers {
			ids[u.Subject.ID] = true
		}
		assert.True(t, ids[th.BasicUser.Id])
		assert.True(t, ids[th.SystemAdminUser.Id])
		assert.False(t, ids[inactive.Id], "inactive people cannot sign in")
		assert.False(t, ids[bot.UserId], "bots never sign in")
	})

	t.Run("a draft replaces its saved policy", func(t *testing.T) {
		draft := saved.Clone()
		draft.Name = "Draft"
		_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{Policy: draft, UserIds: []string{th.BasicUser.Id}})
		require.NoError(t, err)
		require.Len(t, checker.simPolicies, 3)
		assert.Equal(t, "Draft", checker.simPolicies[1].Name)
		stored, err := th.App.GetAuthenticationPolicy(saved.Id)
		require.NoError(t, err)
		assert.Equal(t, "Saved", stored.Name, "nothing is saved")
	})

	t.Run("a new draft goes just above Default", func(t *testing.T) {
		draft := newAppTestPolicy("New")
		_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{Policy: draft, UserIds: []string{th.BasicUser.Id}})
		require.NoError(t, err)
		require.Len(t, checker.simPolicies, 4)
		assert.Equal(t, "New", checker.simPolicies[2].Name)
		assert.True(t, model.IsValidId(checker.simPolicies[2].Id))
		assert.Equal(t, model.AuthenticationPolicyBuiltInDefault, checker.simPolicies[3].BuiltIn)
		assert.Empty(t, draft.Id, "the caller's draft is left alone")
	})

	t.Run("refusals", func(t *testing.T) {
		emergency := builtInAuthPolicy(t, th, model.AuthenticationPolicyBuiltInEmergencyAccess)
		for name, tc := range map[string]struct {
			request *model.AuthenticationPolicySimulationRequest
			errId   string
		}{
			"too many people": {
				request: &model.AuthenticationPolicySimulationRequest{UserIds: make([]string, model.AuthenticationPolicySimulationMaxUserIds+1)},
				errId:   "model.authentication_policy_simulation.is_valid.user_ids.app_error",
			},
			"a bad user id": {
				request: &model.AuthenticationPolicySimulationRequest{UserIds: []string{"nope"}},
				errId:   "model.authentication_policy_simulation.is_valid.user_ids.app_error",
			},
			"a draft of an unknown policy": {
				request: &model.AuthenticationPolicySimulationRequest{Policy: func() *model.AuthenticationPolicy {
					p := newAppTestPolicy("Unknown")
					p.Id = model.NewId()
					return p
				}()},
				errId: "app.authentication_policy.not_found.app_error",
			},
			"a draft of a built-in policy": {
				request: &model.AuthenticationPolicySimulationRequest{Policy: func() *model.AuthenticationPolicy {
					p := newAppTestPolicy("Mine")
					p.Id = emergency.Id
					return p
				}()},
				errId: "app.authentication_policy.built_in.app_error",
			},
			"an invalid draft": {
				request: &model.AuthenticationPolicySimulationRequest{Policy: &model.AuthenticationPolicy{Name: "Empty"}},
				errId:   "model.authentication_policy.is_valid.mode.app_error",
			},
		} {
			t.Run(name, func(t *testing.T) {
				_, err := th.App.SimulateAuthenticationPolicies(th.Context, tc.request)
				assert.Equal(t, tc.errId, appErrorId(t, err))
			})
		}

		t.Run("a draft that does not compile", func(t *testing.T) {
			checker.err = errors.New("who: syntax error")
			t.Cleanup(func() { checker.err = nil })
			_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{Policy: newAppTestPolicy("Broken")})
			assert.Equal(t, "app.authentication_policy.expression.app_error", appErrorId(t, err))
		})

		t.Run("a draft without a license, while saved policies can still be tested", func(t *testing.T) {
			th.App.Srv().SetLicense(nil)
			t.Cleanup(func() { th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)) })
			_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{Policy: newAppTestPolicy("Draft")})
			assert.Equal(t, "app.authentication_policy.license.app_error", appErrorId(t, err))
			_, err = th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{UserIds: []string{th.BasicUser.Id}})
			require.NoError(t, err)
		})

		t.Run("the simulation fails", func(t *testing.T) {
			checker.simErr = model.ErrAuthenticationPoliciesNotReady
			t.Cleanup(func() { checker.simErr = nil })
			_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{})
			assert.Equal(t, "app.authentication_policy.simulate.app_error", appErrorId(t, err))
		})

		t.Run("no enterprise package", func(t *testing.T) {
			th.App.Srv().AuthenticationPolicy = nil
			t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = checker })
			_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{})
			assert.Equal(t, "app.authentication_policy.unavailable.app_error", appErrorId(t, err))
		})

		t.Run("the flag is off", func(t *testing.T) {
			th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
			t.Cleanup(func() { th.App.Srv().platform.SetMultiAuthPolicyEnabled(true) })
			_, err := th.App.SimulateAuthenticationPolicies(th.Context, &model.AuthenticationPolicySimulationRequest{})
			assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
		})
	})
}

func builtInAuthPolicy(t *testing.T, th *TestHelper, builtIn string) *model.AuthenticationPolicy {
	t.Helper()
	p, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltIn(builtIn)
	require.NoError(t, err)
	return p
}
