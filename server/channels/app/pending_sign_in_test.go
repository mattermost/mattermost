// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

func samlSignIn() *model.SignInRecord {
	return &model.SignInRecord{
		ProviderId:        model.SignInProviderSaml,
		CredentialType:    model.SignInCredentialSSO,
		MfaMethod:         model.SignInMfaNone,
		ProviderSessionId: "_idx",
	}
}

func webResume() model.PendingSignInResume {
	return model.PendingSignInResume{Flow: model.PendingSignInFlowWeb, RedirectURL: "http://localhost:8065/team", IsSaml: true}
}

func owe(purpose string) SecondStepPolicy {
	return func(request.CTX, *model.User, *model.SignInRecord) (string, error) { return purpose, nil }
}

// setupPendingSignIn turns the flag and MFA on. The global MFA switch is
// turned off again by the tests that need it.
func setupPendingSignIn(t *testing.T) *TestHelper {
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		th.App.Srv().SetSecondStepPolicy(nil)
	})
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })
	return th
}

// userWithAuthenticatorApp returns a new account and its secret. A code is
// accepted once, so each test that completes a sign-in uses its own account.
func userWithAuthenticatorApp(t *testing.T, th *TestHelper, active bool) (*model.User, string) {
	t.Helper()
	user := th.CreateUser(t)
	secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
	require.Nil(t, appErr)
	if active {
		require.NoError(t, th.App.Srv().Store().User().UpdateMfaActive(user.Id, true))
	}
	th.App.InvalidateCacheForUser(user.Id)
	user, appErr = th.App.GetUser(th.Context, user.Id)
	require.Nil(t, appErr)
	return user, secret.Secret
}

func totpCode(secret string) string {
	return fmt.Sprintf("%06d", mfa.ComputeCode(secret, time.Now().UTC().Unix()/30))
}

func wrongCode(secret string) string {
	return fmt.Sprintf("%06d", (mfa.ComputeCode(secret, time.Now().UTC().Unix()/30)+500000)%1000000)
}

func countSessions(t *testing.T, th *TestHelper, userID string) int {
	t.Helper()
	sessions, err := th.App.Srv().Store().Session().GetSessions(th.Context, userID)
	require.NoError(t, err)
	return len(sessions)
}

func completeRequest() (*httptest.ResponseRecorder, *http.Request) {
	return httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v4/users/login/pending/complete", nil)
}

func TestSecondStepOwed(t *testing.T) {
	th := setupPendingSignIn(t)

	purpose, appErr := th.App.SecondStepOwed(th.Context, th.BasicUser, samlSignIn(), model.SignInClientWeb)
	require.NoError(t, appErr)
	assert.Empty(t, purpose, "nothing is owed until a policy says so")

	th.App.Srv().SetSecondStepPolicy(owe(model.PendingSignInPurposeSecondStep))
	purpose, appErr = th.App.SecondStepOwed(th.Context, th.BasicUser, samlSignIn(), model.SignInClientWeb)
	require.NoError(t, appErr)
	assert.Equal(t, model.PendingSignInPurposeSecondStep, purpose)

	th.App.Srv().SetSecondStepPolicy(owe("anything"))
	_, appErr = th.App.SecondStepOwed(th.Context, th.BasicUser, samlSignIn(), model.SignInClientWeb)
	require.Error(t, appErr)
	assert.Equal(t, "app.pending_sign_in.purpose.app_error", model.AsAppError(appErr).Id)

	policyErr := model.NewAppError("policy", "policy.error", nil, "", http.StatusInternalServerError)
	th.App.Srv().SetSecondStepPolicy(func(request.CTX, *model.User, *model.SignInRecord) (string, error) { return "", policyErr })
	_, appErr = th.App.SecondStepOwed(th.Context, th.BasicUser, samlSignIn(), model.SignInClientWeb)
	assert.Equal(t, policyErr, appErr)

	th.App.Srv().SetSecondStepPolicy(owe(model.PendingSignInPurposeSecondStep))
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
	purpose, appErr = th.App.SecondStepOwed(th.Context, th.BasicUser, samlSignIn(), model.SignInClientWeb)
	require.NoError(t, appErr)
	assert.Empty(t, purpose, "with the flag off nothing is ever owed")
}

func TestStartPendingSignIn(t *testing.T) {
	th := setupPendingSignIn(t)

	t.Run("stores only digests and creates no session", func(t *testing.T) {
		user, _ := userWithAuthenticatorApp(t, th, true)
		resume := model.PendingSignInResume{Flow: model.PendingSignInFlowDesktop, RedirectURL: "http://localhost:8065/login/desktop"}
		token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), model.PendingSignInPurposeSecondStep, resume, "client-token")
		require.NoError(t, appErr)
		raw, err := base64.RawURLEncoding.DecodeString(token)
		require.NoError(t, err)
		assert.Len(t, raw, model.PendingSignInTokenBytes)

		_, err = th.App.Srv().Store().PendingSignIn().Get(token, model.GetMillis())
		require.Error(t, err, "the raw token is not the key")
		pending, err := th.App.Srv().Store().PendingSignIn().Get(model.PendingSignInDigest(token), model.GetMillis())
		require.NoError(t, err)
		assert.Equal(t, user.Id, pending.UserId)
		assert.Equal(t, model.PendingSignInDigest("client-token"), pending.Binding)
		assert.Equal(t, *samlSignIn(), pending.SignInRecord)
		assert.InDelta(t, model.PendingSignInLifetime.Milliseconds(), pending.ExpiresAt-pending.CreateAt, 1)
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("refused with the flag off", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		_, appErr := th.App.StartPendingSignIn(th.Context, th.BasicUser, samlSignIn(), model.PendingSignInPurposeSecondStep, webResume(), "")
		require.Error(t, appErr)
		assert.Equal(t, http.StatusNotFound, model.AsAppError(appErr).StatusCode)
	})

	t.Run("refused without a sign-in record or with a bad purpose", func(t *testing.T) {
		_, appErr := th.App.StartPendingSignIn(th.Context, th.BasicUser, nil, model.PendingSignInPurposeSecondStep, webResume(), "")
		require.Error(t, appErr)
		_, appErr = th.App.StartPendingSignIn(th.Context, th.BasicUser, samlSignIn(), "anything", webResume(), "")
		require.Error(t, appErr)
		assert.Equal(t, "model.pending_sign_in.is_valid.purpose.app_error", model.AsAppError(appErr).Id)
	})
}

func TestCompletePendingSignInWeb(t *testing.T) {
	th := setupPendingSignIn(t)
	user, secret := userWithAuthenticatorApp(t, th, true)

	before := model.GetMillis()
	token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), model.PendingSignInPurposeSecondStep, webResume(), "")
	require.NoError(t, appErr)

	status, appErr := th.App.GetPendingSignInStatus(token)
	require.NoError(t, appErr)
	assert.Equal(t, model.PendingSignInPurposeSecondStep, status.Purpose)
	assert.False(t, status.Desktop)
	require.Zero(t, countSessions(t, th, user.Id), "a pending sign-in is never a session")

	w, r := completeRequest()
	result, appErr := th.App.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: totpCode(secret)})
	require.NoError(t, appErr)
	assert.Equal(t, "http://localhost:8065/team", result.RedirectURL)
	assert.Equal(t, user.Id, result.UserId)

	sessions, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	rec := sessions[0].SignInRecord()
	assert.GreaterOrEqual(t, rec.SignedInAt, before, "the sign-in time is when the second step completed")
	rec.SignedInAt = 0
	want := *samlSignIn()
	want.MfaMethod = model.SignInMfaTOTP
	assert.Equal(t, want, rec)
	assert.Equal(t, "true", sessions[0].Props[model.UserAuthServiceIsSaml])

	var sessionCookie bool
	for _, c := range w.Result().Cookies() {
		sessionCookie = sessionCookie || (c.Name == model.SessionCookieToken && c.Value == sessions[0].Token)
	}
	assert.True(t, sessionCookie, "the web flow signs the browser in")

	t.Run("replay is refused", func(t *testing.T) {
		w, r := completeRequest()
		_, appErr := th.App.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: totpCode(secret)})
		require.Error(t, appErr)
		assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
		assert.Equal(t, 1, countSessions(t, th, user.Id))
	})
}

func TestPendingCodeAttemptsSlowDownByAccount(t *testing.T) {
	now := int64(1_000_000)
	var waited []time.Duration
	l := &pendingCodeAttempts{now: func() int64 { return now }, sleep: func(d time.Duration) { waited = append(waited, d) }}

	l.wait("user1")
	assert.Empty(t, waited)

	for range model.PendingSignInMaxAttempts {
		l.recordFailure("user1")
	}
	l.wait("user1")
	assert.Empty(t, waited, "the first attempts are not slowed")

	l.recordFailure("user1")
	l.wait("user1")
	assert.Equal(t, []time.Duration{pendingCodeSlowDelay}, waited)

	l.recordFailure("user1")
	l.wait("user1")
	require.Len(t, waited, 2)
	assert.Equal(t, 2*pendingCodeSlowDelay, waited[1])

	for range 100 {
		l.recordFailure("user1")
	}
	l.wait("user1")
	assert.Equal(t, pendingCodeMaxDelay, waited[len(waited)-1], "the delay is capped")

	l.clear("user1")
	before := len(waited)
	l.wait("user1")
	assert.Len(t, waited, before, "a checked-out code clears the failures")

	for range model.PendingSignInMaxAttempts + 1 {
		l.recordFailure("user1")
	}
	now += pendingCodeFailureWindow.Milliseconds()
	l.wait("user1")
	assert.Len(t, waited, before, "failures older than the window no longer slow the account")
}

func TestCompletePendingSignInRefusals(t *testing.T) {
	th := setupPendingSignIn(t)

	start := func(t *testing.T, user *model.User, purpose string, resume model.PendingSignInResume, clientToken string) string {
		t.Helper()
		token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), purpose, resume, clientToken)
		require.NoError(t, appErr)
		return token
	}
	complete := func(token string, completion model.PendingSignInCompletion) *model.AppError {
		w, r := completeRequest()
		_, err := th.App.CompletePendingSignIn(th.Context, w, r, token, &completion)
		return model.AsAppError(err)
	}
	attempts := func(t *testing.T, token string) int {
		t.Helper()
		pending, err := th.App.Srv().Store().PendingSignIn().Get(model.PendingSignInDigest(token), model.GetMillis())
		require.NoError(t, err)
		return pending.Attempts
	}

	t.Run("an unknown token", func(t *testing.T) {
		for _, token := range []string{"", "unknown"} {
			appErr := complete(token, model.PendingSignInCompletion{Code: "123456"})
			require.NotNil(t, appErr)
			assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
			assert.Equal(t, http.StatusUnauthorized, model.AsAppError(appErr).StatusCode)
		}
	})

	t.Run("five wrong codes end the pending sign-in", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		for i := 1; i < model.PendingSignInMaxAttempts; i++ {
			code := wrongCode(secret)
			if i == 2 {
				code = "not a code"
			}
			appErr := complete(token, model.PendingSignInCompletion{Code: code})
			require.NotNil(t, appErr)
			assert.Equal(t, "api.user.check_user_mfa.bad_code.app_error", model.AsAppError(appErr).Id)
			assert.Equal(t, i, attempts(t, token))
		}
		appErr := complete(token, model.PendingSignInCompletion{Code: wrongCode(secret)})
		require.NotNil(t, appErr)

		appErr = complete(token, model.PendingSignInCompletion{Code: totpCode(secret)})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id, "even the right code is too late")
		assert.Zero(t, countSessions(t, th, user.Id))

		events, err := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{UserId: user.Id})
		require.NoError(t, err)
		require.NotEmpty(t, events)
		assert.Equal(t, model.SignInResultRefused, events[0].Result)
		assert.Equal(t, model.SignInProviderSaml, events[0].ProviderId)
	})

	t.Run("a desktop sign-in needs the same client token", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		resume := model.PendingSignInResume{Flow: model.PendingSignInFlowDesktop, RedirectURL: "http://localhost:8065/login/desktop"}
		token := start(t, user, model.PendingSignInPurposeSecondStep, resume, "client-token")

		for i, clientToken := range []string{"", "other-token"} {
			appErr := complete(token, model.PendingSignInCompletion{Code: totpCode(secret), ClientToken: clientToken})
			require.NotNil(t, appErr)
			assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
			assert.Equal(t, i+1, attempts(t, token), "a mismatch counts as an attempt")
		}
		_, appErr := th.App.GeneratePendingSignInMfaSecret(th.Context, token, "other-token")
		require.Error(t, appErr)
		assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("an expired pending sign-in", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		_, err := th.App.Srv().Store().PendingSignIn().Consume(model.PendingSignInDigest(token), model.GetMillis())
		require.NoError(t, err)
		expired := &model.PendingSignIn{
			Id: model.PendingSignInDigest(token), UserId: user.Id, SignInRecord: *samlSignIn(),
			Purpose: model.PendingSignInPurposeSecondStep, Resume: webResume(),
			CreateAt: model.GetMillis() - 2*model.PendingSignInLifetime.Milliseconds(), ExpiresAt: model.GetMillis() - 1,
		}
		require.NoError(t, th.App.Srv().Store().PendingSignIn().Save(expired))

		appErr := complete(token, model.PendingSignInCompletion{Code: totpCode(secret)})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
		_, err = th.App.GetPendingSignInStatus(token)
		require.Error(t, err)

		doPendingSignInCleanup(th.App.Srv())
		_, err = th.App.Srv().Store().PendingSignIn().Get(expired.Id, expired.CreateAt)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr, "the cleanup removed the expired row")
	})

	t.Run("an account deactivated meanwhile", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)

		appErr = complete(token, model.PendingSignInCompletion{Code: totpCode(secret)})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pending_sign_in.invalid.app_error", model.AsAppError(appErr).Id)
		_, err := th.App.Srv().Store().PendingSignIn().Get(model.PendingSignInDigest(token), model.GetMillis())
		require.Error(t, err, "the pending sign-in is gone")
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("a second step without an authenticator app", func(t *testing.T) {
		user := th.CreateUser(t)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		appErr := complete(token, model.PendingSignInCompletion{Code: "123456"})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pending_sign_in.no_method.app_error", model.AsAppError(appErr).Id)

		_, err := th.App.GeneratePendingSignInMfaSecret(th.Context, token, "")
		require.Error(t, err)
		assert.Equal(t, "app.pending_sign_in.not_setup.app_error", model.AsAppError(err).Id, "only a set-up may add an app")
	})

	t.Run("the code is checked with the global MFA switch off", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })

		appErr := complete(token, model.PendingSignInCompletion{Code: wrongCode(secret)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.check_user_mfa.bad_code.app_error", model.AsAppError(appErr).Id)
		require.Nil(t, complete(token, model.PendingSignInCompletion{Code: totpCode(secret)}))
		assert.Equal(t, 1, countSessions(t, th, user.Id))
	})

	t.Run("refused with the flag off", func(t *testing.T) {
		user, secret := userWithAuthenticatorApp(t, th, true)
		token := start(t, user, model.PendingSignInPurposeSecondStep, webResume(), "")
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)

		appErr := complete(token, model.PendingSignInCompletion{Code: totpCode(secret)})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, model.AsAppError(appErr).StatusCode)
		_, err := th.App.GetPendingSignInStatus(token)
		require.Error(t, err)
		assert.Zero(t, countSessions(t, th, user.Id))
	})
}

func TestCompletePendingSignInSetup(t *testing.T) {
	th := setupPendingSignIn(t)
	user := th.CreateUser(t)

	token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), model.PendingSignInPurposeSetup, webResume(), "")
	require.NoError(t, appErr)

	w, r := completeRequest()
	_, appErr = th.App.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: "123456"})
	require.Error(t, appErr)
	assert.Equal(t, "app.pending_sign_in.no_method.app_error", model.AsAppError(appErr).Id, "a code needs a secret first")

	secret, appErr := th.App.GeneratePendingSignInMfaSecret(th.Context, token, "")
	require.NoError(t, appErr)
	require.NotEmpty(t, secret.Secret)
	require.NotEmpty(t, secret.QRCode)

	w, r = completeRequest()
	_, appErr = th.App.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: totpCode(secret.Secret)})
	require.NoError(t, appErr)

	stored, err := th.App.Srv().Store().User().Get(RequestContextWithMaster(th.Context), user.Id)
	require.NoError(t, err)
	assert.True(t, stored.MfaActive, "completing the set-up turns the authenticator app on")
	assert.Equal(t, secret.Secret, stored.MfaSecret)

	sessions, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, model.SignInMfaTOTP, sessions[0].MfaMethod)
}

func TestCompletePendingSignInHandoffs(t *testing.T) {
	// Feature flags come only from the environment.
	t.Setenv("MM_FEATUREFLAGS_MOBILESSOCODEEXCHANGE", "true")
	th := setupPendingSignIn(t)
	want := *samlSignIn()
	want.MfaMethod = model.SignInMfaTOTP

	complete := func(t *testing.T, resume model.PendingSignInResume, clientToken string) (*model.User, *url.URL) {
		t.Helper()
		user, secret := userWithAuthenticatorApp(t, th, true)
		token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), model.PendingSignInPurposeSecondStep, resume, clientToken)
		require.NoError(t, appErr)
		w, r := completeRequest()
		result, appErr := th.App.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: totpCode(secret), ClientToken: clientToken})
		require.NoError(t, appErr)
		location, err := url.Parse(result.RedirectURL)
		require.NoError(t, err)
		return user, location
	}
	assertRecord := func(t *testing.T, rec *model.SignInRecord) {
		t.Helper()
		require.NotNil(t, rec)
		assert.NotZero(t, rec.SignedInAt)
		got := *rec
		got.SignedInAt = 0
		assert.Equal(t, want, got)
	}

	t.Run("desktop token", func(t *testing.T) {
		resume := model.PendingSignInResume{
			Flow:              model.PendingSignInFlowDesktop,
			RedirectURL:       "http://localhost:8065/login/desktop",
			DesktopRedirectTo: "/team/channels/town-square",
			IsDesktopDev:      true,
		}
		user, location := complete(t, resume, "dev-client-token")
		assert.Equal(t, "/login/desktop", location.Path)
		assert.Equal(t, "dev-client-token", location.Query().Get("client_token"))
		assert.Equal(t, "/team/channels/town-square", location.Query().Get("redirect_to"))
		assert.Equal(t, "true", location.Query().Get("isDesktopDev"))
		assert.Zero(t, countSessions(t, th, user.Id), "the desktop app creates the session")

		got, rec, appErr := th.App.ValidateDesktopToken(th.Context, location.Query().Get("server_token"), 0)
		require.Nil(t, appErr)
		assert.Equal(t, user.Id, got.Id)
		assertRecord(t, rec)
	})

	t.Run("mobile code exchange", func(t *testing.T) {
		resume := model.PendingSignInResume{
			Flow:                model.PendingSignInFlowMobileCode,
			RedirectURL:         "mmauth://callback",
			State:               "s",
			CodeChallenge:       "challenge",
			CodeChallengeMethod: "S256",
		}
		user, location := complete(t, resume, "")
		assert.Equal(t, "mmauth", location.Scheme)
		assert.Equal(t, th.App.GetSiteURL(), location.Query().Get("srv"))
		assert.Zero(t, countSessions(t, th, user.Id))

		code, err := th.App.Srv().Store().Token().GetByToken(location.Query().Get("login_code"))
		require.NoError(t, err)
		extra := model.MapFromJSON(strings.NewReader(code.Extra))
		assert.Equal(t, user.Id, extra["user_id"])
		assert.Equal(t, "s", extra["state"])
		assert.Equal(t, "challenge", extra["code_challenge"])
		assertRecord(t, DecodeHandoffSignInRecord(th.Context, extra[HandoffSignInRecordKey]))
	})

	t.Run("mobile redirect", func(t *testing.T) {
		resume := model.PendingSignInResume{Flow: model.PendingSignInFlowMobile, RedirectURL: "mmauth://callback", IsMobile: true, IsSaml: true}
		user, location := complete(t, resume, "")
		sessions, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
		require.NoError(t, err)
		require.Len(t, sessions, 1)
		assert.Equal(t, sessions[0].Token, location.Query().Get(model.SessionCookieToken))
		assert.Equal(t, sessions[0].GetCSRF(), location.Query().Get(model.SessionCookieCsrf))
		assert.True(t, sessions[0].IsMobileApp())
		rec := sessions[0].SignInRecord()
		assertRecord(t, &rec)
	})
}

// A pending sign-in lives only in the database, so a node that did not start
// it completes it.
func TestCompletePendingSignInOnAnotherNode(t *testing.T) {
	th := setupPendingSignIn(t)
	user, secret := userWithAuthenticatorApp(t, th, true)

	token, appErr := th.App.StartPendingSignIn(th.Context, user, samlSignIn(), model.PendingSignInPurposeSecondStep, webResume(), "")
	require.NoError(t, appErr)

	configStore := config.NewTestMemoryStore()
	cfg := configStore.Get().Clone()
	cfg.SqlSettings = th.App.Config().SqlSettings
	*cfg.AnnouncementSettings.AdminNoticesEnabled = false
	*cfg.AnnouncementSettings.UserNoticesEnabled = false
	_, _, err := configStore.Set(cfg)
	require.NoError(t, err)
	t.Setenv("MM_FEATUREFLAGS_MULTIAUTHPOLICY", "true")
	require.NoError(t, configStore.Load())

	other, err := NewServer(ConfigStore(configStore), DisableGlobalLogger())
	require.NoError(t, err)
	defer other.Shutdown()
	otherApp := New(ServerConnector(other.Channels()))

	status, appErr := otherApp.GetPendingSignInStatus(token)
	require.NoError(t, appErr)
	assert.Equal(t, model.PendingSignInPurposeSecondStep, status.Purpose)

	w, r := completeRequest()
	_, appErr = otherApp.CompletePendingSignIn(th.Context, w, r, token, &model.PendingSignInCompletion{Code: totpCode(secret)})
	require.NoError(t, appErr)
	assert.Equal(t, 1, countSessions(t, th, user.Id))

	_, appErr = th.App.GetPendingSignInStatus(token)
	require.Error(t, appErr, "the first node sees it consumed")
}

func TestPendingSignInCookie(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "https://example.com/chat" })

	r := httptest.NewRequest(http.MethodGet, "https://example.com/chat/login/sso/saml", nil)
	r.Header.Set(model.HeaderForwardedProto, "https")
	cookie := th.App.PendingSignInCookie(r, "token")
	assert.Equal(t, model.PendingSignInCookie, cookie.Name)
	assert.Equal(t, "token", cookie.Value)
	assert.Equal(t, "/chat", cookie.Path)
	assert.Equal(t, int(model.PendingSignInLifetime.Seconds()), cookie.MaxAge)
	assert.True(t, cookie.HttpOnly)
	assert.True(t, cookie.Secure)
	assert.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	assert.Empty(t, cookie.Domain, "the cookie stays on the server's own host")

	cleared := th.App.PendingSignInCookie(httptest.NewRequest(http.MethodGet, "/", nil), "")
	assert.Equal(t, -1, cleared.MaxAge)
	assert.False(t, cleared.Secure)
}
