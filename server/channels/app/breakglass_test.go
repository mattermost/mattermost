// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// emergencySessionPolicyID is a session policy the test evaluator hands to
// emergency sign-ins, which must never keep it.
var emergencySessionPolicyID = model.NewId()

// emergencyEvaluator decides like the enterprise evaluator: an account the
// enforced Emergency access policy names gets its outcome, and everyone else
// gets otherwise, or an error when it is nil.
func emergencyEvaluator(checker *fakePolicyChecker, otherwise *model.AuthenticationPolicyVerdict) {
	checker.mu.Lock()
	defer checker.mu.Unlock()
	checker.verdict = func(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest) (*model.AuthenticationPolicyVerdict, error) {
		if emergency := policies[0]; isEmergencyAccount(emergency, request.Subject.ID) {
			return decidedBy(emergency.Id, func(o *model.AuthenticationPolicyOutcome) {
				o.MfaRequired = true
				o.MfaMethods = []string{model.SignInMfaTOTP}
				o.IfNoMethod = model.AuthenticationPolicyIfNoMethodRefuse
				o.SessionPolicyId = emergencySessionPolicyID
				if request.SignIn.ProviderId != model.SignInProviderEmail && !slices.Contains(emergency.AllowedProviderIds, request.SignIn.ProviderId) {
					o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
				}
			}), nil
		}
		if otherwise == nil {
			return nil, errors.New("the identity provider is down")
		}
		v := *otherwise
		return &v, nil
	}
}

func setupEmergencyAccess(t *testing.T) (*TestHelper, *fakePolicyChecker) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	emergencyEvaluator(checker, decidedBy(defaultPolicyID(t, th), nil))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.TrustedProxyIPHeader = []string{model.HeaderForwarded}
	})
	_, appErr := th.App.GetSystemBot(th.Context)
	require.Nil(t, appErr)
	return th, checker
}

func enableEmergencyAccess(t *testing.T, th *TestHelper, ids ...string) *model.AuthenticationPolicy {
	t.Helper()
	policy, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
		Mode:            model.AuthenticationPolicyModeEnforced,
		NamedAccountIds: ids,
	})
	require.NoError(t, err)
	return policy
}

// emergencyAccount returns a new account the Emergency access policy names,
// with its password and the secret of its authenticator app.
func emergencyAccount(t *testing.T, th *TestHelper, others ...string) (*model.User, string, string) {
	t.Helper()
	user, password := passwordUser(t, th)
	user, secret := withAuthenticatorApp(t, th, user)
	enableEmergencyAccess(t, th, append(others, user.Id)...)
	return user, password, secret
}

func ssoUser(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	user := th.CreateUser(t)
	authData := model.NewId()
	_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.UserAuthServiceSaml, &authData, user.Email, true)
	require.NoError(t, err)
	th.App.InvalidateCacheForUser(user.Id)
	user, appErr := th.App.GetUser(th.Context, user.Id)
	require.Nil(t, appErr)
	return user
}

func emergencyRequest(ip string) *http.Request {
	return signInTestRequest(firefoxUserAgent, ip)
}

func emergencySignIn(th *TestHelper, ip, loginID, password, code string) (*model.Session, error) {
	r := emergencyRequest(ip)
	user, signIn, err := th.App.AuthenticateEmergencySignIn(th.Context, r, loginID, password, code)
	if err != nil {
		return nil, err
	}
	session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), r, user, model.LoginOptions{SignIn: signIn, EmergencyAccess: true})
	if appErr != nil {
		return nil, appErr
	}
	return session, nil
}

// requireEmergencyRefused checks that the person sees the one refusal there is
// and that the Sign-in Log has the reason.
func requireEmergencyRefused(t *testing.T, th *TestHelper, err error, reason string) {
	t.Helper()
	requireAppErrorID(t, err, emergencyInvalidCredentials, http.StatusUnauthorized)
	events := signInEventsOf(t, th, model.SignInEventFilter{Result: model.SignInResultRefused, PerPage: model.SignInEventsPerPageMax})
	require.True(t, slices.ContainsFunc(events, func(e *model.SignInEvent) bool { return e.Reason == reason }), "no refusal logged with reason %s", reason)
}

func derefAccounts(accounts []*model.EmergencyAccessAccount) []model.EmergencyAccessAccount {
	out := make([]model.EmergencyAccessAccount, 0, len(accounts))
	for _, account := range accounts {
		out = append(out, *account)
	}
	return out
}

func requireAppErrorID(t *testing.T, err error, id string, status int) {
	t.Helper()
	require.Error(t, err)
	appErr := model.AsAppError(err)
	assert.Equal(t, id, appErr.Id)
	assert.Equal(t, status, appErr.StatusCode)
}

func systemBotMessages(t *testing.T, th *TestHelper, userID string) []string {
	t.Helper()
	bot, appErr := th.App.GetSystemBot(th.Context)
	require.Nil(t, appErr)
	channel, appErr := th.App.GetOrCreateDirectChannel(th.Context, userID, bot.UserId)
	require.Nil(t, appErr)
	posts, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{ChannelId: channel.Id, PerPage: 100})
	require.Nil(t, appErr)
	messages := make([]string, 0, len(posts.Posts))
	for _, post := range posts.Posts {
		messages = append(messages, post.Message)
	}
	return messages
}

func requireAdminsTold(t *testing.T, th *TestHelper, text string) {
	t.Helper()
	require.Eventually(t, func() bool {
		return slices.ContainsFunc(systemBotMessages(t, th, th.SystemAdminUser.Id), func(m string) bool { return strings.Contains(m, text) })
	}, 10*time.Second, 50*time.Millisecond, "system admins are told: %s", text)
}

func TestUpdateEmergencyAccessPolicy(t *testing.T) {
	th, checker := setupEmergencyAccess(t)

	t.Run("turning it on names accounts with a password", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		policy, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode:               model.AuthenticationPolicyModeEnforced,
			NamedAccountIds:    []string{user.Id},
			AllowedProviderIds: []string{model.SignInProviderSaml},
		})
		require.NoError(t, err)
		assert.Equal(t, model.AuthenticationPolicyModeEnforced, policy.Mode)
		assert.Equal(t, model.StringArray{user.Id}, policy.NamedAccountIds)
		assert.Equal(t, model.StringArray{model.SignInProviderEmail, model.SignInProviderSaml}, policy.AllowedProviderIds,
			"username and password is always allowed")
		assert.Equal(t, model.StringArray{model.SignInMfaTOTP}, policy.MfaMethods)

		cached, err := th.App.Srv().authenticationPolicies()
		require.NoError(t, err)
		assert.True(t, isEmergencyAccount(cached[0], user.Id), "this node enforces it at once")
	})

	t.Run("an account without a password of its own is refused", func(t *testing.T) {
		sso := ssoUser(t, th)
		_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{sso.Id},
		})
		requireAppErrorID(t, err, "app.emergency_access.account_not_eligible.app_error", http.StatusBadRequest)

		bot := th.CreateBot(t)
		_, err = th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{bot.UserId},
		})
		requireAppErrorID(t, err, "app.emergency_access.account_not_eligible.app_error", http.StatusBadRequest)

		gone, _ := passwordUser(t, th)
		_, appErr := th.App.UpdateActive(th.Context, gone, false)
		require.Nil(t, appErr)
		_, err = th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{gone.Id},
		})
		requireAppErrorID(t, err, "app.emergency_access.account_not_eligible.app_error", http.StatusBadRequest)

		_, err = th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{model.NewId()},
		})
		requireAppErrorID(t, err, "app.emergency_access.account_not_found.app_error", http.StatusBadRequest)
	})

	t.Run("there is no report-only mode", func(t *testing.T) {
		_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{Mode: model.AuthenticationPolicyModeReportOnly})
		requireAppErrorID(t, err, "model.emergency_access_policy.is_valid.mode.app_error", http.StatusBadRequest)
	})

	t.Run("without the license it can only be turned off", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enabled := enableEmergencyAccess(t, th, user.Id)
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional))
		defer th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))

		_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{},
		})
		requireAppErrorID(t, err, "app.authentication_policy.license.app_error", http.StatusForbidden)

		off, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeOff, NamedAccountIds: enabled.NamedAccountIds,
		})
		require.NoError(t, err)
		assert.Equal(t, model.AuthenticationPolicyModeOff, off.Mode)
		assert.Equal(t, enabled.NamedAccountIds, off.NamedAccountIds)
	})

	t.Run("without the evaluator it can only be turned off", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enabled := enableEmergencyAccess(t, th, user.Id)
		th.App.Srv().AuthenticationPolicy = nil
		defer func() { th.App.Srv().AuthenticationPolicy = checker }()
		_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{},
		})
		requireAppErrorID(t, err, "app.authentication_policy.unavailable.app_error", http.StatusNotImplemented)
		_, err = th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeOff, NamedAccountIds: enabled.NamedAccountIds,
		})
		require.NoError(t, err)
	})

	t.Run("flag off", func(t *testing.T) {
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		_, err := th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{Mode: model.AuthenticationPolicyModeOff})
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
		_, err = th.App.GetEmergencyAccessAccounts(th.Context)
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	})
}

func TestGetEmergencyAccessAccounts(t *testing.T) {
	th, _ := setupEmergencyAccess(t)

	ready, _, _ := emergencyAccount(t, th)
	noApp, _ := passwordUser(t, th)
	deactivated, _, _ := emergencyAccount(t, th)
	_, appErr := th.App.UpdateActive(th.Context, deactivated, false)
	require.Nil(t, appErr)
	gone := model.NewId()
	_, err := th.App.Srv().Store().AuthenticationPolicy().UpdateEmergencyAccess((&model.EmergencyAccessPolicyPatch{
		Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{ready.Id, noApp.Id, deactivated.Id, gone},
	}).ApplyTo(th.emergencyPolicy(t)))
	require.NoError(t, err)

	accounts, err := th.App.GetEmergencyAccessAccounts(th.Context)
	require.NoError(t, err)
	assert.ElementsMatch(t, []model.EmergencyAccessAccount{
		{UserId: ready.Id, Username: ready.Username, Active: true, HasPassword: true, AuthenticatorApp: true, Ready: true},
		{UserId: noApp.Id, Username: noApp.Username, Active: true, HasPassword: true},
		{UserId: deactivated.Id, Username: deactivated.Username, HasPassword: true, AuthenticatorApp: true},
		{UserId: gone},
	}, derefAccounts(accounts))
}

func TestEmergencySignIn(t *testing.T) {
	th, checker := setupEmergencyAccess(t)

	t.Run("signs in while username and password sign-in is off, for one hour", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.EnableSignInWithEmail = false
			*cfg.EmailSettings.EnableSignInWithUsername = false
			*cfg.ServiceSettings.EnableMultifactorAuthentication = false
			*cfg.ServiceSettings.ExtendSessionLengthWithActivity = true
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.EnableSignInWithEmail = true
			*cfg.EmailSettings.EnableSignInWithUsername = true
			*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
		})

		before := model.GetMillis()
		session, err := emergencySignIn(th, "198.51.100.1", user.Username, password, totpCode(secret))
		require.NoError(t, err)
		emergency, err := th.App.Srv().authenticationPolicies()
		require.NoError(t, err)
		assert.Equal(t, emergency[0].Id, session.AuthPolicyId)
		assert.Equal(t, "true", session.Props[model.SessionPropEmergencyAccess])
		assert.Empty(t, session.SessionPolicyId, "no session policy applies")
		assert.Equal(t, model.SignInMfaTOTP, session.MfaMethod)
		assert.InDelta(t, before+time.Hour.Milliseconds(), session.ExpiresAt, float64(time.Minute.Milliseconds()))

		nearlyOver := model.GetMillis() + time.Minute.Milliseconds()
		session.ExpiresAt = nearlyOver
		assert.False(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session), "its length is never extended")
		th.App.SetSessionExpireInHours(session, 720)
		assert.Equal(t, nearlyOver, session.ExpiresAt, "attaching a device does not lengthen it")

		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, model.SignInResultSuccess, events[0].Result)
		assert.Equal(t, emergency[0].Id, events[0].PolicyId)
		requireAdminsTold(t, th, "Emergency access was used: @"+user.Username+" signed in from 198.51.100.1")
	})

	t.Run("signs in by email while the identity provider is down", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		emergencyEvaluator(checker, nil)
		defer emergencyEvaluator(checker, decidedBy(defaultPolicyID(t, th), nil))

		other, _ := passwordUser(t, th)
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), emergencyRequest("198.51.100.2"), other, model.LoginOptions{SignIn: PasswordSignInRecord(other, false)})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", appErr.Id)

		_, err := emergencySignIn(th, "198.51.100.2", strings.ToUpper(user.Email), password, totpCode(secret))
		require.NoError(t, err)
	})

	t.Run("a policy nobody can meet does not apply to it", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		strict := createAppTestPolicy(t, th, "Nobody", model.SignInProviderSaml)
		defer func() { require.NoError(t, th.App.DeleteAuthenticationPolicy(th.Context, strict.Id)) }()
		emergencyEvaluator(checker, decidedBy(strict.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
		}))
		defer emergencyEvaluator(checker, decidedBy(defaultPolicyID(t, th), nil))

		other, otherPassword := passwordUser(t, th)
		r := emergencyRequest("198.51.100.3")
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), r, other, model.LoginOptions{SignIn: PasswordSignInRecord(other, false)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.login.provider_not_allowed.app_error", appErr.Id)
		_, err := emergencySignIn(th, "198.51.100.3", other.Username, otherPassword, "000000")
		requireEmergencyRefused(t, th, err, "api.user.login.emergency.not_allowed.app_error")

		_, err = emergencySignIn(th, "198.51.100.3", user.Username, password, totpCode(secret))
		require.NoError(t, err)
	})

	t.Run("the authenticator app code is always checked", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })

		_, err := emergencySignIn(th, "198.51.100.4", user.Username, password, "")
		requireEmergencyRefused(t, th, err, "mfa.validate_token.authenticate.app_error")
		_, err = emergencySignIn(th, "198.51.100.4", user.Username, password, wrongCode(secret))
		requireEmergencyRefused(t, th, err, "api.user.check_user_mfa.bad_code.app_error")
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("refusals are all the same, whether the password is right or wrong", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		sso := ssoUser(t, th)
		other, otherPassword := passwordUser(t, th)
		for i, attempt := range []struct{ loginID, password string }{
			{user.Username, "wrong"},
			{"nobody-" + model.NewId(), "wrong"},
			{sso.Username, "wrong"},
			{other.Username, "wrong"},
			{other.Username, otherPassword},
			{user.Username, ""},
			{"", "wrong"},
		} {
			_, err := emergencySignIn(th, fmt.Sprintf("198.51.100.%d", 20+i), attempt.loginID, attempt.password, totpCode(secret))
			requireAppErrorID(t, err, "api.user.login.emergency.invalid_credentials.app_error", http.StatusUnauthorized)
		}

		refused := signInEventsOf(t, th, model.SignInEventFilter{Result: model.SignInResultRefused, PerPage: model.SignInEventsPerPageMax})
		assert.True(t, slices.ContainsFunc(refused, func(e *model.SignInEvent) bool {
			return e.UserId == model.SignInEventUnknownAccount && e.Reason == "api.user.login.emergency.invalid_credentials.app_error"
		}), "an unknown account is logged as unknown")

		_, wrongCodeErr := emergencySignIn(th, "198.51.100.40", user.Username, password, wrongCode(secret))
		_, wrongPasswordErr := emergencySignIn(th, "198.51.100.40", user.Username, "wrong", totpCode(secret))
		assert.Equal(t, model.AsAppError(wrongPasswordErr).ToJSON(), model.AsAppError(wrongCodeErr).ToJSON())
		fresh, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		assert.Zero(t, fresh.FailedAttempts, "the account's failed attempts are never counted")
	})

	t.Run("an account locked by failed sign-ins can still use it", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		require.NoError(t, th.App.Srv().Store().User().UpdateFailedPasswordAttempts(user.Id, *th.App.Config().ServiceSettings.MaximumLoginAttempts))
		th.App.InvalidateCacheForUser(user.Id)
		_, err := emergencySignIn(th, "198.51.100.5", user.Username, password, totpCode(secret))
		require.NoError(t, err)
	})

	t.Run("an account the policy does not name, or not ready, cannot", func(t *testing.T) {
		listed, listedPassword := passwordUser(t, th)
		other, otherPassword := passwordUser(t, th)
		_, otherSecret := withAuthenticatorApp(t, th, other)
		enableEmergencyAccess(t, th, listed.Id)

		_, err := emergencySignIn(th, "198.51.100.6", other.Username, otherPassword, totpCode(otherSecret))
		requireEmergencyRefused(t, th, err, "api.user.login.emergency.not_allowed.app_error")
		_, err = emergencySignIn(th, "198.51.100.6", listed.Username, listedPassword, "123456")
		requireEmergencyRefused(t, th, err, "api.user.login.mfa_method_missing.app_error")

		_, err = th.App.UpdateEmergencyAccessPolicy(th.Context, &model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeOff, NamedAccountIds: []string{listed.Id},
		})
		require.NoError(t, err)
		_, err = emergencySignIn(th, "198.51.100.6", listed.Username, listedPassword, "123456")
		requireEmergencyRefused(t, th, err, "api.user.login.emergency.not_allowed.app_error")
	})

	t.Run("a deactivated account cannot", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)
		_, err := emergencySignIn(th, "198.51.100.7", user.Username, password, totpCode(secret))
		requireEmergencyRefused(t, th, err, "api.user.login.inactive.app_error")
	})

	t.Run("failures are limited by network address and by account", func(t *testing.T) {
		user, password, secret := emergencyAccount(t, th)
		for range emergencyMaxFailures {
			_, err := emergencySignIn(th, "198.51.100.8", user.Username, "wrong", "")
			requireAppErrorID(t, err, "api.user.login.emergency.invalid_credentials.app_error", http.StatusUnauthorized)
		}
		_, err := emergencySignIn(th, "198.51.100.8", user.Username, password, totpCode(secret))
		requireAppErrorID(t, err, "app.emergency_access.too_many_attempts.app_error", http.StatusTooManyRequests)

		// The account's own limit holds it up from another address too, with
		// the same masked refusal.
		_, err = emergencySignIn(th, "198.51.100.9", user.Username, password, totpCode(secret))
		requireAppErrorID(t, err, "api.user.login.emergency.invalid_credentials.app_error", http.StatusUnauthorized)
	})

	t.Run("the emergency link needs the Emergency access policy to decide", func(t *testing.T) {
		other, _ := passwordUser(t, th)
		r := emergencyRequest("198.51.100.10")
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), r, other, model.LoginOptions{
			SignIn: PasswordSignInRecord(other, true), EmergencyAccess: true,
		})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.login.emergency.not_allowed.app_error", appErr.Id)
		assert.True(t, SignInRefusalRecorded(appErr))
		assert.Zero(t, countSessions(t, th, other.Id))
	})

	t.Run("a sign-in on the usual page that the policy decides is an emergency session too", func(t *testing.T) {
		user, _, _ := emergencyAccount(t, th)
		r := emergencyRequest("198.51.100.11")
		session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), r, user, model.LoginOptions{SignIn: PasswordSignInRecord(user, true)})
		require.Nil(t, appErr)
		assert.Equal(t, "true", session.Props[model.SessionPropEmergencyAccess])
		assert.InDelta(t, model.GetMillis()+time.Hour.Milliseconds(), session.ExpiresAt, float64(time.Minute.Milliseconds()))
	})

	t.Run("flag off", func(t *testing.T) {
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		_, err := emergencySignIn(th, "198.51.100.12", "anyone", "anything", "")
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	})
}

func setupLinkToken(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	require.NoError(t, err)
	assert.Equal(t, model.EmergencySetupPagePath, u.Path)
	return u.Query().Get("token")
}

func TestEmergencySetupLink(t *testing.T) {
	th, _ := setupEmergencyAccess(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
	admin := th.SystemAdminUser.Id

	t.Run("sets up an authenticator app once, without signing anyone in", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enableEmergencyAccess(t, th, user.Id)
		r := emergencyRequest("203.0.113.1")
		account, err := th.App.Srv().Store().User().Get(th.Context, user.Id)
		require.NoError(t, err)

		before := model.GetMillis()
		issue, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, admin)
		require.NoError(t, err)
		token := setupLinkToken(t, issue.Link)
		require.NotEmpty(t, token)
		assert.InDelta(t, before+model.EmergencySetupLinkLifetime.Milliseconds(), issue.ExpiresAt, float64(time.Minute.Milliseconds()))

		var stored []string
		require.NoError(t, th.GetSqlStore().GetMaster().Select(&stored, "SELECT Id FROM EmergencySetupLinks WHERE UserId = $1", user.Id))
		assert.Equal(t, []string{model.PendingSignInDigest(token)}, stored, "only the digest is kept")
		requireAdminsTold(t, th, "An emergency access setup link was issued for @"+user.Username+" by @"+th.SystemAdminUser.Username)

		start, err := th.App.RedeemEmergencySetupLink(th.Context, r, token)
		require.NoError(t, err)
		assert.NotEmpty(t, start.Secret)
		assert.NotEmpty(t, start.QRCode)
		assert.NotEmpty(t, start.ConfirmToken)

		_, err = th.App.RedeemEmergencySetupLink(th.Context, r, token)
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)

		err = th.App.ConfirmEmergencySetup(th.Context, r, start.ConfirmToken, wrongCode(start.Secret))
		requireAppErrorID(t, err, "mfa.activate.bad_token.app_error", http.StatusUnauthorized)
		require.NoError(t, th.App.ConfirmEmergencySetup(th.Context, r, start.ConfirmToken, totpCode(start.Secret)))
		err = th.App.ConfirmEmergencySetup(th.Context, r, start.ConfirmToken, totpCode(start.Secret))
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)

		fresh, err := th.App.Srv().Store().User().Get(th.Context, user.Id)
		require.NoError(t, err)
		assert.True(t, fresh.MfaActive)
		assert.Equal(t, account.Password, fresh.Password, "the password is never touched")
		assert.Zero(t, countSessions(t, th, user.Id), "nobody is signed in")

		var types []string
		for _, event := range signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id}) {
			types = append(types, event.EventType)
		}
		assert.ElementsMatch(t, []string{
			model.SignInEventTypeEmergencySetupIssued,
			model.SignInEventTypeEmergencySetupRedeemed,
			model.SignInEventTypeEmergencySetupCompleted,
		}, types)
		requireAdminsTold(t, th, "@"+user.Username+" set up an authenticator app for emergency access")

		accounts, err := th.App.GetEmergencyAccessAccounts(th.Context)
		require.NoError(t, err)
		require.Len(t, accounts, 1)
		assert.True(t, accounts[0].Ready)
	})

	t.Run("a new link replaces the one not used", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enableEmergencyAccess(t, th, user.Id)
		r := emergencyRequest("203.0.113.3")
		first, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, admin)
		require.NoError(t, err)
		second, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, "")
		require.NoError(t, err)

		_, err = th.App.RedeemEmergencySetupLink(th.Context, r, setupLinkToken(t, first.Link))
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)
		_, err = th.App.RedeemEmergencySetupLink(th.Context, r, setupLinkToken(t, second.Link))
		require.NoError(t, err)
		requireAdminsTold(t, th, "for @"+user.Username+" by local mode")
	})

	t.Run("an expired link does not work", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enableEmergencyAccess(t, th, user.Id)
		r := emergencyRequest("203.0.113.4")
		issue, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, admin)
		require.NoError(t, err)
		_, err = th.GetSqlStore().GetMaster().Exec("UPDATE EmergencySetupLinks SET ExpiresAt = 1 WHERE UserId = $1", user.Id)
		require.NoError(t, err)
		_, err = th.App.RedeemEmergencySetupLink(th.Context, r, setupLinkToken(t, issue.Link))
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)

		doEmergencySetupLinkCleanup(th.App.Srv())
		var left int
		require.NoError(t, th.GetSqlStore().GetMaster().Get(&left, "SELECT COUNT(*) FROM EmergencySetupLinks WHERE UserId = $1", user.Id))
		assert.Zero(t, left)
	})

	for name, change := range map[string]func(t *testing.T, user *model.User){
		"no longer named": func(t *testing.T, _ *model.User) { enableEmergencyAccess(t, th) },
		"deactivated": func(t *testing.T, user *model.User) {
			_, appErr := th.App.UpdateActive(th.Context, user, false)
			require.Nil(t, appErr)
		},
		"deleted": func(t *testing.T, user *model.User) {
			require.NoError(t, th.App.Srv().Store().User().PermanentDelete(th.Context, user.Id))
		},
		"set up another way": func(t *testing.T, user *model.User) {
			require.NoError(t, th.App.Srv().Store().User().UpdateMfaActive(user.Id, true))
		},
	} {
		t.Run("a link stops working when the account is "+name, func(t *testing.T) {
			user, _ := passwordUser(t, th)
			enableEmergencyAccess(t, th, user.Id)
			r := emergencyRequest("203.0.113.5")
			issue, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, admin)
			require.NoError(t, err)
			change(t, user)
			th.App.InvalidateCacheForUser(user.Id)
			_, err = th.App.RedeemEmergencySetupLink(th.Context, r, setupLinkToken(t, issue.Link))
			requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)
		})
	}

	t.Run("a confirmation stops working when the account is no longer named", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		enableEmergencyAccess(t, th, user.Id)
		r := emergencyRequest("203.0.113.6")
		issue, err := th.App.IssueEmergencySetupLink(th.Context, r, user.Id, admin)
		require.NoError(t, err)
		start, err := th.App.RedeemEmergencySetupLink(th.Context, r, setupLinkToken(t, issue.Link))
		require.NoError(t, err)
		enableEmergencyAccess(t, th)
		err = th.App.ConfirmEmergencySetup(th.Context, r, start.ConfirmToken, totpCode(start.Secret))
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)
	})

	t.Run("only an account that is named and can be set up gets a link", func(t *testing.T) {
		r := emergencyRequest("203.0.113.7")
		notListed, _ := passwordUser(t, th)
		withApp, _, _ := emergencyAccount(t, th)
		sso := ssoUser(t, th)
		enableEmergencyAccess(t, th, withApp.Id)
		_, err := th.App.Srv().Store().AuthenticationPolicy().UpdateEmergencyAccess((&model.EmergencyAccessPolicyPatch{
			Mode: model.AuthenticationPolicyModeEnforced, NamedAccountIds: []string{withApp.Id, sso.Id, model.NewId()},
		}).ApplyTo(th.emergencyPolicy(t)))
		require.NoError(t, err)

		_, err = th.App.IssueEmergencySetupLink(th.Context, r, notListed.Id, admin)
		requireAppErrorID(t, err, "app.emergency_access.not_listed.app_error", http.StatusBadRequest)
		_, err = th.App.IssueEmergencySetupLink(th.Context, r, withApp.Id, admin)
		requireAppErrorID(t, err, "app.emergency_access.already_set_up.app_error", http.StatusBadRequest)
		_, err = th.App.IssueEmergencySetupLink(th.Context, r, sso.Id, admin)
		requireAppErrorID(t, err, "app.emergency_access.account_not_eligible.app_error", http.StatusBadRequest)
		policy := th.emergencyPolicy(t)
		_, err = th.App.IssueEmergencySetupLink(th.Context, r, policy.NamedAccountIds[2], admin)
		requireAppErrorID(t, err, "app.emergency_access.account_not_found.app_error", http.StatusBadRequest)
	})

	t.Run("failed attempts are limited by network address", func(t *testing.T) {
		r := emergencyRequest("203.0.113.8")
		for range emergencyMaxFailures {
			_, err := th.App.RedeemEmergencySetupLink(th.Context, r, "guess")
			requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)
		}
		_, err := th.App.RedeemEmergencySetupLink(th.Context, r, "guess")
		requireAppErrorID(t, err, "app.emergency_access.too_many_attempts.app_error", http.StatusTooManyRequests)
		err = th.App.ConfirmEmergencySetup(th.Context, r, "guess", "123456")
		requireAppErrorID(t, err, "app.emergency_access.too_many_attempts.app_error", http.StatusTooManyRequests)

		r = emergencyRequest("203.0.113.9")
		err = th.App.ConfirmEmergencySetup(th.Context, r, "guess", "123456")
		requireAppErrorID(t, err, "app.emergency_access.setup_link_invalid.app_error", http.StatusBadRequest)
	})

	t.Run("flag off", func(t *testing.T) {
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		r := emergencyRequest("203.0.113.10")
		_, err := th.App.IssueEmergencySetupLink(th.Context, r, model.NewId(), admin)
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
		_, err = th.App.RedeemEmergencySetupLink(th.Context, r, "token")
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
		err = th.App.ConfirmEmergencySetup(th.Context, r, "token", "123456")
		requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	})
}

func (th *TestHelper) emergencyPolicy(t *testing.T) *model.AuthenticationPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
	require.NoError(t, err)
	return policy
}

func TestEmergencyAttempts(t *testing.T) {
	now := int64(1_000_000)
	limiter := &emergencyAttempts{now: func() int64 { return now }}

	useUp := func(t *testing.T, l *emergencyAttempts, ip string) {
		t.Helper()
		for range emergencyMaxFailures {
			require.True(t, l.claim(ip))
		}
	}

	t.Run("an address is held up after its failures, until the window ends", func(t *testing.T) {
		useUp(t, limiter, "192.0.2.1")
		assert.False(t, limiter.claim("192.0.2.1"))
		assert.True(t, limiter.claim("192.0.2.2"))

		now += emergencyFailureWindow.Milliseconds()
		useUp(t, limiter, "192.0.2.1")
	})

	t.Run("an attempt given back does not count", func(t *testing.T) {
		for range 2 * emergencyMaxFailures {
			require.True(t, limiter.claim("192.0.2.4"))
			limiter.giveBack("192.0.2.4")
		}
		assert.NotContains(t, limiter.failures, "192.0.2.4")
	})

	t.Run("attempts made together cannot pass the limit", func(t *testing.T) {
		var wg sync.WaitGroup
		var claimed atomic.Int32
		for range 10 * emergencyMaxFailures {
			wg.Go(func() {
				if limiter.claim("192.0.2.5") {
					claimed.Add(1)
				}
			})
		}
		wg.Wait()
		assert.EqualValues(t, emergencyMaxFailures, claimed.Load())
	})

	t.Run("an IPv6 network shares one count", func(t *testing.T) {
		for i := range emergencyMaxFailures {
			require.True(t, limiter.claim(fmt.Sprintf("2001:db8:1:2::%d", i+1)))
		}
		assert.False(t, limiter.claim("2001:db8:1:2:ffff::1"))
		assert.True(t, limiter.claim("2001:db8:1:3::1"))
	})

	t.Run("an IPv4 address written as IPv6 is the same address", func(t *testing.T) {
		useUp(t, limiter, "192.0.2.6")
		assert.False(t, limiter.claim("::ffff:192.0.2.6"))
	})

	t.Run("requests without an address share one count", func(t *testing.T) {
		useUp(t, limiter, "")
		assert.False(t, limiter.claim(""))
	})

	t.Run("a full table drops its oldest addresses instead of refusing new ones", func(t *testing.T) {
		full := &emergencyAttempts{now: func() int64 { return now }}
		for i := range emergencyMaxAddresses {
			require.True(t, full.claim(fmt.Sprintf("10.%d.%d.%d", i>>16, i>>8&0xff, i&0xff)))
		}
		assert.True(t, full.claim("192.0.2.3"), "a new address is let in by dropping the oldest")
		assert.Len(t, full.failures, emergencyMaxAddresses)
		assert.NotContains(t, full.failures, "10.0.0.0", "the oldest address was dropped")
		assert.Contains(t, full.failures, "192.0.2.3")

		now += emergencyFailureWindow.Milliseconds()
		assert.True(t, full.claim("192.0.2.4"))
		assert.Len(t, full.failures, 1, "addresses whose window ended are dropped")
	})

	t.Run("an account is held up after its failures, across addresses", func(t *testing.T) {
		for range emergencyMaxFailures {
			require.True(t, limiter.claimAccount("account1"))
		}
		assert.False(t, limiter.claimAccount("account1"))
		assert.True(t, limiter.claimAccount("account2"))

		limiter.giveBackAccount("account1")
		assert.True(t, limiter.claimAccount("account1"), "an attempt given back does not count")
	})
}
