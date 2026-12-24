// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

// requestSiteURL is the site URL the callbacks see, from the host of an
// httptest request, while SiteURL is not set.
const requestSiteURL = "http://example.com"

func oweSecondStep(th *TestHelper, purpose string) {
	th.App.Srv().SetSecondStepPolicy(func(request.CTX, *model.User, *model.SignInRecord) (string, error) {
		return purpose, nil
	})
}

func countUserSessions(t *testing.T, th *TestHelper, userID string) int {
	t.Helper()
	sessions, err := th.App.Srv().Store().Session().GetSessions(th.Context, userID)
	require.NoError(t, err)
	return len(sessions)
}

// pausedSignIn checks that the response sent the browser to the second-step
// page with the pending sign-in's cookie, and returns the raw token and the
// stored pending sign-in.
func pausedSignIn(t *testing.T, th *TestHelper, res *httptest.ResponseRecorder) (string, *url.URL, *model.PendingSignIn) {
	t.Helper()
	require.Equal(t, http.StatusFound, res.Code, res.Body.String())
	location, err := url.Parse(res.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, model.PendingSignInPagePath, location.Path)

	var cookie *http.Cookie
	for _, c := range res.Result().Cookies() {
		require.NotEqual(t, model.SessionCookieToken, c.Name, "no session before the second step")
		if c.Name == model.PendingSignInCookie {
			cookie = c
		}
	}
	require.NotNil(t, cookie, "the pending sign-in's cookie is set")
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)

	pending, err := th.App.Srv().Store().PendingSignIn().Get(model.PendingSignInDigest(cookie.Value), model.GetMillis())
	require.NoError(t, err)
	return cookie.Value, location, pending
}

func newSignInUser(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:    "second-step-" + model.NewId() + "@example.com",
		Username: "secondstep" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, appErr)
	return user
}

func setupSecondStepAccount(t *testing.T, th *TestHelper, user *model.User) string {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })
	secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
	require.Nil(t, appErr)
	require.NoError(t, th.App.Srv().Store().User().UpdateMfaActive(user.Id, true))
	th.App.InvalidateCacheForUser(user.Id)
	return secret.Secret
}

func TestCompleteSamlPausesForSecondStep(t *testing.T) {
	t.Setenv("MM_FEATUREFLAGS_MOBILESSOCODEEXCHANGE", "true")
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	oweSecondStep(th, model.PendingSignInPurposeSecondStep)
	t.Cleanup(func() { th.App.Srv().SetSecondStepPolicy(nil) })

	complete := func(t *testing.T, user *model.User, props map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		fakeSaml.On("DoLogin", mock.Anything, mock.Anything, mock.Anything).Return(user, nil, false, nil).Once()
		return postCompleteSaml(t, th, "dummy-encoded-xml", model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), props))
	}

	t.Run("web, then completing the second step signs in", func(t *testing.T) {
		user := newSignInUser(t, th)
		secret := setupSecondStepAccount(t, th, user)

		token, location, pending := pausedSignIn(t, th, complete(t, user, map[string]string{"action": model.OAuthActionLogin}))
		assert.Empty(t, location.Query().Get("client_token"))
		assert.Equal(t, user.Id, pending.UserId)
		assert.Equal(t, model.PendingSignInPurposeSecondStep, pending.Purpose)
		assert.Equal(t, model.SignInProviderSaml, pending.SignInRecord.ProviderId)
		assert.Equal(t, model.PendingSignInResume{Flow: model.PendingSignInFlowWeb, RedirectURL: requestSiteURL, IsSaml: true}, pending.Resume)
		assert.Zero(t, countUserSessions(t, th, user.Id))

		code := fmt.Sprintf("%06d", mfa.ComputeCode(secret, time.Now().UTC().Unix()/30))
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v4/users/login/pending/complete", nil)
		_, appErr := th.App.CompletePendingSignIn(th.Context, res, req, token, &model.PendingSignInCompletion{Code: code})
		require.NoError(t, appErr)
		s := sessionFromCookie(t, th, res)
		assert.Equal(t, user.Id, s.UserId)
		assert.Equal(t, model.SignInMfaTOTP, s.MfaMethod)
	})

	t.Run("desktop app", func(t *testing.T) {
		token, location, pending := pausedSignIn(t, th, complete(t, th.BasicUser, map[string]string{
			"action":        model.OAuthActionLogin,
			"desktop_token": "dev-client-token",
			"redirect_to":   "/team",
		}))
		assert.NotEmpty(t, token)
		assert.Equal(t, "dev-client-token", location.Query().Get("client_token"))
		assert.Equal(t, model.PendingSignInDigest("dev-client-token"), pending.Binding)
		assert.Equal(t, model.PendingSignInResume{
			Flow:              model.PendingSignInFlowDesktop,
			RedirectURL:       requestSiteURL + "/login/desktop",
			DesktopRedirectTo: "/team",
			IsDesktopDev:      true,
		}, pending.Resume)
	})

	t.Run("mobile code exchange", func(t *testing.T) {
		_, _, pending := pausedSignIn(t, th, complete(t, th.BasicUser, map[string]string{
			"action":                model.OAuthActionMobile,
			"redirect_to":           "mmauth://callback",
			"state":                 "s",
			"code_challenge":        "challenge",
			"code_challenge_method": "S256",
		}))
		assert.Equal(t, model.PendingSignInResume{
			Flow:                model.PendingSignInFlowMobileCode,
			RedirectURL:         "mmauth://callback",
			State:               "s",
			CodeChallenge:       "challenge",
			CodeChallengeMethod: "S256",
		}, pending.Resume)
	})

	t.Run("mobile redirect", func(t *testing.T) {
		_, _, pending := pausedSignIn(t, th, complete(t, th.BasicUser, map[string]string{
			"action":      model.OAuthActionMobile,
			"redirect_to": "mmauth://callback",
		}))
		assert.Equal(t, model.PendingSignInResume{Flow: model.PendingSignInFlowMobile, RedirectURL: "mmauth://callback", IsMobile: true, IsSaml: true}, pending.Resume)
	})

	t.Run("switch from email", func(t *testing.T) {
		_, _, pending := pausedSignIn(t, th, complete(t, th.BasicUser, map[string]string{"action": model.OAuthActionEmailToSSO}))
		assert.Equal(t, requestSiteURL+"/login?extra=signin_change", pending.Resume.RedirectURL)
	})

	t.Run("a failing decision refuses the sign-in", func(t *testing.T) {
		th.App.Srv().SetSecondStepPolicy(func(request.CTX, *model.User, *model.SignInRecord) (string, error) {
			return "", model.NewAppError("policy", "policy.error", nil, "", http.StatusInternalServerError)
		})
		defer oweSecondStep(th, model.PendingSignInPurposeSecondStep)
		user := newSignInUser(t, th)
		res := complete(t, user, map[string]string{"action": model.OAuthActionLogin})
		for _, c := range res.Result().Cookies() {
			assert.NotEqual(t, model.SessionCookieToken, c.Name)
			assert.NotEqual(t, model.PendingSignInCookie, c.Name)
		}
		assert.Zero(t, countUserSessions(t, th, user.Id))
	})

	t.Run("with the flag off the sign-in completes as before", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		user := newSignInUser(t, th)
		res := complete(t, user, map[string]string{"action": model.OAuthActionLogin})
		assert.Equal(t, user.Id, sessionFromCookie(t, th, res).UserId)
	})
}

func TestCompleteOAuthPausesForSecondStep(t *testing.T) {
	th := Setup(t).InitBasic(t)
	user, complete := setupGitLabSignIn(t, th)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	oweSecondStep(th, model.PendingSignInPurposeSetup)
	t.Cleanup(func() { th.App.Srv().SetSecondStepPolicy(nil) })

	t.Run("web", func(t *testing.T) {
		_, location, pending := pausedSignIn(t, th, complete(t, ""))
		assert.Empty(t, location.Query().Get("client_token"))
		assert.Equal(t, user.Id, pending.UserId)
		assert.Equal(t, model.PendingSignInPurposeSetup, pending.Purpose)
		assert.Equal(t, model.SignInProviderGitLab, pending.SignInRecord.ProviderId)
		assert.Equal(t, model.PendingSignInFlowWeb, pending.Resume.Flow)
		assert.True(t, pending.Resume.IsOAuthUser)
		assert.Zero(t, countUserSessions(t, th, user.Id))
	})

	t.Run("desktop app", func(t *testing.T) {
		_, location, pending := pausedSignIn(t, th, complete(t, "client-token"))
		assert.Equal(t, "client-token", location.Query().Get("client_token"))
		assert.Equal(t, model.PendingSignInDigest("client-token"), pending.Binding)
		assert.Equal(t, model.PendingSignInFlowDesktop, pending.Resume.Flow)
		assert.Equal(t, requestSiteURL+"/login/desktop", pending.Resume.RedirectURL)
		assert.False(t, pending.Resume.IsDesktopDev)
	})

	t.Run("a failing decision refuses the sign-in", func(t *testing.T) {
		th.App.Srv().SetSecondStepPolicy(func(request.CTX, *model.User, *model.SignInRecord) (string, error) {
			return "", model.NewAppError("policy", "policy.error", nil, "", http.StatusInternalServerError)
		})
		defer oweSecondStep(th, model.PendingSignInPurposeSetup)
		res := complete(t, "")
		for _, c := range res.Result().Cookies() {
			assert.NotEqual(t, model.SessionCookieToken, c.Name)
			assert.NotEqual(t, model.PendingSignInCookie, c.Name)
		}
		assert.Zero(t, countUserSessions(t, th, user.Id))
	})

	t.Run("with the flag off the sign-in completes as before", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		assert.Equal(t, user.Id, sessionFromCookie(t, th, complete(t, "")).UserId)
	})
}

func TestCompleteSamlEnforcesAuthenticationPolicies(t *testing.T) {
	clearTables := func() {
		for _, table := range []string{"SettingsCopyRecords", "AuthenticationPolicies", "SessionPolicies"} {
			_, err := mainHelper.GetSQLStore().GetMaster().Exec("DELETE FROM " + table)
			require.NoError(t, err)
		}
	}
	clearTables()
	t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)
	t.Cleanup(clearTables)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

	checker := &mocks.AuthenticationPolicyInterface{}
	checker.On("CheckPolicy", mock.Anything, mock.Anything).Return(nil)
	th.App.Srv().AuthenticationPolicy = checker
	t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = nil })
	policy, err := th.App.CreateAuthenticationPolicy(th.Context, &model.AuthenticationPolicy{
		Name:               "Contractors",
		Mode:               model.AuthenticationPolicyModeEnforced,
		Who:                "true",
		MfaRequired:        true,
		MfaMethods:         model.StringArray{model.SignInMfaTOTP},
		IfNoMethod:         model.AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: model.StringArray{model.SignInProviderSaml},
	})
	require.NoError(t, err)

	var requests []model.AuthenticationPolicyRequest
	decide := func(outcome model.AuthenticationPolicyOutcome) {
		outcome.PolicyId = policy.Id
		checker.ExpectedCalls = nil
		checker.On("CheckPolicy", mock.Anything, mock.Anything).Return(nil)
		checker.On("Evaluate", mock.Anything, mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) {
				requests = append(requests, args.Get(1).(model.AuthenticationPolicyRequest))
			}).
			Return(&model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: outcome}, nil)
	}
	complete := func(t *testing.T, user *model.User, props map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		fakeSaml.On("DoLogin", mock.Anything, mock.Anything, mock.Anything).Return(user, nil, false, nil).Once()
		return postCompleteSaml(t, th, "dummy-encoded-xml", model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), props))
	}

	t.Run("an authenticator app the policy asks for is set up before any session", func(t *testing.T) {
		decide(model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp})
		user := newSignInUser(t, th)

		token, _, pending := pausedSignIn(t, th, complete(t, user, map[string]string{"action": model.OAuthActionLogin}))
		assert.Equal(t, model.PendingSignInPurposeSetup, pending.Purpose)
		assert.Equal(t, model.SignInProviderSaml, requests[len(requests)-1].SignIn.ProviderId)
		assert.Equal(t, model.SignInClientWeb, requests[len(requests)-1].SignIn.Client)

		secret, err := th.App.GeneratePendingSignInMfaSecret(th.Context, token, "")
		require.NoError(t, err)
		code := fmt.Sprintf("%06d", mfa.ComputeCode(secret.Secret, time.Now().UTC().Unix()/30))
		res := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v4/users/login/pending/complete", nil)
		_, err = th.App.CompletePendingSignIn(th.Context, res, req, token, &model.PendingSignInCompletion{Code: code})
		require.NoError(t, err)

		s := sessionFromCookie(t, th, res)
		assert.Equal(t, policy.Id, s.AuthPolicyId)
		assert.Equal(t, model.SignInMfaTOTP, s.MfaMethod)
		assert.Empty(t, s.Props[model.SessionPropMfaSetUpOwed])
	})

	t.Run("the mobile app is decided as the mobile client", func(t *testing.T) {
		decide(model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp})
		pausedSignIn(t, th, complete(t, newSignInUser(t, th), map[string]string{"action": model.OAuthActionMobile, "redirect_to": "mmauth://callback"}))
		assert.Equal(t, model.SignInClientMobile, requests[len(requests)-1].SignIn.Client)
	})

	t.Run("a refusal sends no token, redirect or session", func(t *testing.T) {
		decide(model.AuthenticationPolicyOutcome{Refusal: model.AuthenticationPolicyRefusalConditionRefused})
		user := newSignInUser(t, th)
		res := complete(t, user, map[string]string{"action": model.OAuthActionLogin, "desktop_token": "dev-client-token"})
		for _, c := range res.Result().Cookies() {
			assert.NotEqual(t, model.SessionCookieToken, c.Name)
			assert.NotEqual(t, model.PendingSignInCookie, c.Name)
		}
		assert.NotContains(t, res.Header().Get("Location"), "server_token")
		assert.Zero(t, countUserSessions(t, th, user.Id))

		events, err := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{UserId: user.Id})
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, policy.Id, events[0].PolicyId)
		assert.Equal(t, "api.user.login.condition_refused.app_error", events[0].Reason)
		assert.Equal(t, model.SignInClientDesktop, requests[len(requests)-1].SignIn.Client)
	})
}
