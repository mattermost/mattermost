// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

const desktopAppUserAgent = "Mozilla/5.0 Mattermost/5.9.0 Chrome/120.0 Electron/28.0.0"

func hoursFromNow(hours int) int64 {
	return model.GetMillis() + int64(hours)*time.Hour.Milliseconds()
}

// requireExpiresAround checks an end time worked out a moment ago.
func requireExpiresAround(t *testing.T, want, got int64) {
	t.Helper()
	assert.InDelta(t, want, got, float64(time.Minute.Milliseconds()))
}

func saveSessionPolicy(t *testing.T, th *TestHelper, policy *model.SessionPolicy) *model.SessionPolicy {
	t.Helper()
	saved, err := th.App.CreateSessionPolicy(th.Context, policy)
	require.NoError(t, err)
	return saved
}

func updateSessionPolicy(t *testing.T, th *TestHelper, policy *model.SessionPolicy) {
	t.Helper()
	_, err := th.App.UpdateSessionPolicy(th.Context, policy)
	require.NoError(t, err)
}

// policyLiveSession saves a session under the session policy, signed in and
// last active the given time ago.
func policyLiveSession(t *testing.T, th *TestHelper, userID, sessionPolicyID string, props model.StringMap, signedInAgo, activeAgo time.Duration) *model.Session {
	t.Helper()
	session := &model.Session{UserId: userID, Roles: model.SystemUserRoleId, Props: props, SessionPolicyId: sessionPolicyID}
	session.SetSignInRecord(model.SignInRecord{
		ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone,
		SignedInAt: model.GetMillis() - signedInAgo.Milliseconds(),
	})
	session.ExpiresAt = hoursFromNow(1000)
	saved, err := th.App.Srv().Store().Session().Save(th.Context, session)
	require.NoError(t, err)
	now := model.GetMillis()
	_, err = th.GetSqlStore().GetMaster().Exec("UPDATE Sessions SET CreateAt = $1, LastActivityAt = $2 WHERE Id = $3",
		now-signedInAgo.Milliseconds(), now-activeAgo.Milliseconds(), saved.Id)
	require.NoError(t, err)
	th.App.ClearSessionCacheForUser(userID)
	saved.CreateAt, saved.LastActivityAt = now-signedInAgo.Milliseconds(), now-activeAgo.Milliseconds()
	return saved
}

// onlyDefault leaves Default as the one authentication policy this node
// enforces, until the test ends.
func onlyDefault(t *testing.T, th *TestHelper) {
	t.Helper()
	policies := th.App.Srv().authPolicies.get()
	th.App.Srv().authPolicies.set(policies[len(policies)-1:])
	t.Cleanup(th.App.Srv().refreshAuthenticationPolicies)
}

func signedInWith(client string) model.StringMap {
	return model.StringMap{model.SessionPropSignInClient: client}
}

func TestSignInGetsItsSessionPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setStoredSessionSettings(th, 100, 200, false)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Contractors")
	contractors := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Contractors", MaxLengthWebHours: new(8), MaxLengthDesktopHours: new(12), MaxLengthMobileHours: new(0)})
	capped := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Capped", MaxLengthWebHours: new(100), ExtendWithActivity: new(true), MaxAgeHours: new(10)})
	defaultPolicy := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
	ssoPolicy := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInSSO)

	for name, tc := range map[string]struct {
		sessionPolicyID string
		userAgent       string
		opts            model.LoginOptions
		wantPolicyID    string
		wantClient      string
		wantHours       int
	}{
		"its authentication policy's session policy":             {contractors.Id, firefoxUserAgent, model.LoginOptions{}, contractors.Id, model.SignInClientWeb, 8},
		"the length for its client":                              {contractors.Id, desktopAppUserAgent, model.LoginOptions{}, contractors.Id, model.SignInClientDesktop, 12},
		"capped at its maximum age":                              {capped.Id, firefoxUserAgent, model.LoginOptions{}, capped.Id, model.SignInClientWeb, 10},
		"Default for a password sign-in":                         {"", firefoxUserAgent, model.LoginOptions{}, defaultPolicy.Id, model.SignInClientWeb, 100},
		"Default's mobile length":                                {"", firefoxUserAgent, model.LoginOptions{IsMobile: true}, defaultPolicy.Id, model.SignInClientMobile, 200},
		"Single sign-on for SAML and magic link":                 {"", firefoxUserAgent, model.LoginOptions{IsSaml: true}, ssoPolicy.Id, model.SignInClientWeb, 33},
		"Single sign-on for OpenID, GitLab, Google and Entra ID": {"", desktopAppUserAgent, model.LoginOptions{IsOAuthUser: true}, ssoPolicy.Id, model.SignInClientDesktop, 33},
		"Default's mobile length after a single sign-on":         {"", firefoxUserAgent, model.LoginOptions{IsOAuthUser: true, IsMobile: true}, ssoPolicy.Id, model.SignInClientMobile, 200},
	} {
		t.Run(name, func(t *testing.T) {
			checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = tc.sessionPolicyID }), nil)
			tc.opts.SignIn = PasswordSignInRecord(th.BasicUser, false)
			w := httptest.NewRecorder()
			session, appErr := th.App.DoLogin(th.Context, w, signInTestRequest(tc.userAgent, "192.0.2.60"), th.BasicUser, tc.opts)
			require.Nil(t, appErr)
			assert.Equal(t, tc.wantPolicyID, session.SessionPolicyId)
			assert.Equal(t, tc.wantClient, session.Props[model.SessionPropSignInClient])
			requireExpiresAround(t, hoursFromNow(tc.wantHours), session.ExpiresAt)
		})
	}

	t.Run("a client its policy does not allow is refused and logged", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = contractors.Id }), nil)
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.61"), user,
			model.LoginOptions{IsMobile: true, SignIn: PasswordSignInRecord(user, false)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.login.client_not_allowed.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.True(t, SignInRefusalRecorded(appErr))
		assert.Zero(t, countSessions(t, th, user.Id))
		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, appErr.Id, events[0].Reason)
		assert.Equal(t, policy.Id, events[0].PolicyId)
	})

	t.Run("a session policy that cannot be read refuses the sign-in", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = model.NewId() }), nil)
		_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.62"), user,
			model.LoginOptions{SignIn: PasswordSignInRecord(user, false)})
		require.NotNil(t, appErr)
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", appErr.Id)
		assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("a policy another node just created is read again", func(t *testing.T) {
		created, err := th.App.Srv().Store().AuthenticationPolicy().SaveSessionPolicy(&model.SessionPolicy{Id: model.NewId(), Name: "Elsewhere", MaxLengthWebHours: new(5)})
		require.NoError(t, err)
		checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = created.Id }), nil)
		session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.63"), th.BasicUser,
			model.LoginOptions{SignIn: PasswordSignInRecord(th.BasicUser, false)})
		require.Nil(t, appErr)
		assert.Equal(t, created.Id, session.SessionPolicyId)
		requireExpiresAround(t, hoursFromNow(5), session.ExpiresAt)
	})

	t.Run("without the policy evaluator the built-in policies apply", func(t *testing.T) {
		th.App.Srv().AuthenticationPolicy = nil
		onlyDefault(t, th)
		defer func() { th.App.Srv().AuthenticationPolicy = checker }()
		session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.64"), th.BasicUser,
			model.LoginOptions{IsSaml: true, SignIn: PasswordSignInRecord(th.BasicUser, false)})
		require.Nil(t, appErr)
		assert.Empty(t, session.AuthPolicyId)
		assert.Equal(t, ssoPolicy.Id, session.SessionPolicyId)
	})

	t.Run("with the flag off Session Lengths apply", func(t *testing.T) {
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.65"), th.BasicUser,
			model.LoginOptions{IsOAuthUser: true})
		require.Nil(t, appErr)
		assert.Empty(t, session.SessionPolicyId)
		requireExpiresAround(t, hoursFromNow(*th.App.Config().ServiceSettings.SessionLengthSSOInHours), session.ExpiresAt)
	})
}

func TestLiveSessionUnderSessionPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setStoredSessionSettings(th, 100, 200, false)
	setupAuthenticationPolicies(t, th)
	userID := th.BasicUser.Id

	fixed := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Fixed", MaxLengthWebHours: new(8), ExtendWithActivity: new(false), IdleTimeoutMinutes: new(30)})
	extending := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Extending", MaxLengthWebHours: new(8), ExtendWithActivity: new(true), IdleTimeoutMinutes: new(30), MaxAgeHours: new(24)})
	noDesktop := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "No desktop", MaxLengthDesktopHours: new(0)})

	web, desktop := signedInWith(model.SignInClientWeb), signedInWith(model.SignInClientDesktop)
	mobile := model.StringMap{model.SessionPropSignInClient: model.SignInClientMobile, model.UserAuthServiceIsMobile: "true"}
	for name, tc := range map[string]struct {
		policyID               string
		props                  model.StringMap
		signedInAgo, activeAgo time.Duration
		ends                   bool
	}{
		"within its length":                 {fixed.Id, web, 7 * time.Hour, time.Minute, false},
		"past its length":                   {fixed.Id, web, 9 * time.Hour, time.Minute, true},
		"idle past its timeout":             {fixed.Id, web, time.Hour, 31 * time.Minute, true},
		"a mobile session has no idle time": {fixed.Id, mobile, time.Hour, 31 * time.Minute, false},
		"extended by activity":              {extending.Id, web, 20 * time.Hour, time.Hour, false},
		"no idle timeout while extending":   {extending.Id, web, 2 * time.Hour, time.Hour, false},
		"past its maximum age":              {extending.Id, web, 25 * time.Hour, time.Minute, true},
		"its client no longer allowed":      {noDesktop.Id, desktop, time.Minute, time.Minute, true},
	} {
		t.Run(name, func(t *testing.T) {
			session := policyLiveSession(t, th, userID, tc.policyID, tc.props, tc.signedInAgo, tc.activeAgo)
			got, appErr := th.App.GetSession(session.Token)
			if !tc.ends {
				require.Nil(t, appErr)
				assert.Equal(t, session.Id, got.Id)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
			require.Eventually(t, func() bool { return liveSession(t, th, session.Id) == nil }, 5*time.Second, 20*time.Millisecond, "the session is revoked")
		})
	}

	t.Run("an edit applies to live sessions at once", func(t *testing.T) {
		policy := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Edited", MaxLengthWebHours: new(8), ExtendWithActivity: new(false)})
		session := policyLiveSession(t, th, userID, policy.Id, web, 5*time.Hour, time.Minute)
		_, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)

		policy.MaxLengthWebHours = new(4)
		updateSessionPolicy(t, th, policy)
		_, appErr = th.App.GetSession(session.Token)
		require.NotNil(t, appErr)
	})

	t.Run("a session whose policy is gone takes its built-in policy", func(t *testing.T) {
		gone := model.NewId()
		withinDefault := policyLiveSession(t, th, userID, gone, web, 50*time.Hour, time.Minute)
		_, appErr := th.App.GetSession(withinDefault.Token)
		require.Nil(t, appErr, "Default's web length is 100 hours")

		pastSSO := policyLiveSession(t, th, userID, gone, model.StringMap{model.UserAuthServiceIsSaml: "true"}, 50*time.Hour, 40*time.Hour)
		_, appErr = th.App.GetSession(pastSSO.Token)
		require.NotNil(t, appErr, "Single sign-on's length is 33 hours")
	})

	t.Run("a session from before session policies keeps Session Lengths", func(t *testing.T) {
		session := policyLiveSession(t, th, userID, "", web, 9*time.Hour, time.Minute)
		_, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
	})

	t.Run("with the flag off a session policy is not applied", func(t *testing.T) {
		session := policyLiveSession(t, th, userID, fixed.Id, web, 9*time.Hour, time.Minute)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		_, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
	})

	t.Run("emergency access has no session policy", func(t *testing.T) {
		props := signedInWith(model.SignInClientWeb)
		props[model.SessionPropEmergencyAccess] = "true"
		session := policyLiveSession(t, th, userID, fixed.Id, props, 9*time.Hour, time.Minute)
		assert.Nil(t, th.App.sessionPolicyOf(session))
	})

	t.Run("without any policy read Session Lengths apply", func(t *testing.T) {
		session := policyLiveSession(t, th, userID, model.NewId(), web, time.Minute, time.Minute)
		th.App.Srv().authPolicies.setSessionPolicies(nil)
		_, renameErr := th.GetSqlStore().GetMaster().Exec(`ALTER TABLE SessionPolicies RENAME TO SessionPoliciesGone`)
		require.NoError(t, renameErr)
		defer func() {
			_, restoreErr := th.GetSqlStore().GetMaster().Exec(`ALTER TABLE SessionPoliciesGone RENAME TO SessionPolicies`)
			require.NoError(t, restoreErr)
			require.NoError(t, th.App.Srv().loadAuthenticationPolicies())
		}()
		assert.Nil(t, th.App.sessionPolicyOf(session))
	})
}

func TestSessionLengthUnderSessionPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setStoredSessionSettings(th, 100, 200, false)
	setupAuthenticationPolicies(t, th)
	userID := th.BasicUser.Id

	extending := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Extending", MaxLengthWebHours: new(8), MaxLengthDesktopHours: new(6), MaxLengthMobileHours: new(48), ExtendWithActivity: new(true), MaxAgeHours: new(24)})
	fixed := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Fixed", MaxLengthWebHours: new(8), ExtendWithActivity: new(false)})

	t.Run("the length is its client's", func(t *testing.T) {
		for client, hours := range map[string]int{model.SignInClientWeb: 8, model.SignInClientDesktop: 6, model.SignInClientMobile: 48} {
			session := &model.Session{SessionPolicyId: extending.Id, Props: signedInWith(client)}
			assert.Equal(t, int64(hours)*time.Hour.Milliseconds(), th.App.GetSessionLengthInMillis(session), client)
		}
	})

	t.Run("an extended session ends no later than its maximum age", func(t *testing.T) {
		session := policyLiveSession(t, th, userID, extending.Id, signedInWith(model.SignInClientWeb), 20*time.Hour, time.Minute)
		session.ExpiresAt = hoursFromNow(1)
		require.True(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session))
		requireExpiresAround(t, hoursFromNow(4), session.ExpiresAt)

		assert.False(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session), "nothing is left to extend")
	})

	t.Run("a policy that does not extend is not extended", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = true })
		session := policyLiveSession(t, th, userID, fixed.Id, signedInWith(model.SignInClientWeb), time.Hour, time.Minute)
		session.ExpiresAt = hoursFromNow(1)
		assert.False(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session))
	})

	t.Run("attaching a device gives the policy's mobile length", func(t *testing.T) {
		session := policyLiveSession(t, th, userID, extending.Id, signedInWith(model.SignInClientWeb), 23*time.Hour, time.Minute)
		assert.Equal(t, 48, th.App.MobileSessionLengthHours(session))
		th.App.SetSessionExpireInHours(session, 48)
		requireExpiresAround(t, hoursFromNow(1), session.ExpiresAt)

		fixedSession := policyLiveSession(t, th, userID, fixed.Id, signedInWith(model.SignInClientWeb), time.Hour, time.Minute)
		assert.Equal(t, 200, th.App.MobileSessionLengthHours(fixedSession), "Default's mobile length")
		th.App.SetSessionExpireInHours(fixedSession, 4)
		assert.Equal(t, fixedSession.CreateAt+4*time.Hour.Milliseconds(), fixedSession.ExpiresAt, "counted from sign-in when not extending")

		legacy := &model.Session{}
		assert.Equal(t, 200, th.App.MobileSessionLengthHours(legacy))
	})

	t.Run("the cookie lasts as long as the session", func(t *testing.T) {
		cookieMaxAge := func(session *model.Session) int {
			w := httptest.NewRecorder()
			th.App.AttachSessionCookies(th.Context.WithSession(session), w, httptest.NewRequest(http.MethodGet, "/", nil))
			for _, c := range w.Result().Cookies() {
				if c.Name == model.SessionCookieToken {
					return c.MaxAge
				}
			}
			require.Fail(t, "no session cookie")
			return 0
		}

		session := &model.Session{Token: model.NewId(), SessionPolicyId: fixed.Id, ExpiresAt: hoursFromNow(8)}
		assert.InDelta(t, 8*60*60, cookieMaxAge(session), 60)
		session.ExpiresAt = model.GetMillis() - 1
		assert.Equal(t, -1, cookieMaxAge(session), "an ended session's cookie is deleted")

		assert.Equal(t, 100*60*60, cookieMaxAge(&model.Session{Token: model.NewId()}), "Session Lengths' web length")
	})
}

func TestAccessTokensUnderSessionPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setStoredSessionSettings(th, 100, 200, false)
	checker := setupAuthenticationPolicies(t, th)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })
	policy := createAppTestPolicy(t, th, "Admins")
	noTokens := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "No tokens", AccessTokens: model.SessionPolicyAccessTokensNotAllowed})
	tokens := saveSessionPolicy(t, th, &model.SessionPolicy{Name: "Tokens", AccessTokens: model.SessionPolicyAccessTokensAllowed})
	decide := func(sessionPolicyID string) {
		checker.mu.Lock()
		defer checker.mu.Unlock()
		checker.simErr = nil
		checker.simVerdict = decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = sessionPolicyID })
	}
	createToken := func(userID string) (*model.UserAccessToken, *model.AppError) {
		return th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{UserId: userID, Description: "test"})
	}

	t.Run("a token its policy does not allow is not created", func(t *testing.T) {
		decide(noTokens.Id)
		_, appErr := createToken(th.BasicUser.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.user_access_token.session_policy.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Equal(t, model.SignInProviderEmail, checker.simUsers[0].ProviderId)
	})

	t.Run("a token is refused when the policies cannot decide", func(t *testing.T) {
		checker.mu.Lock()
		checker.simErr = errors.New("evaluator down")
		checker.mu.Unlock()
		_, appErr := createToken(th.BasicUser.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.user_access_token.session_policy_unavailable.app_error", appErr.Id)
		assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
	})

	t.Run("a token session made while the flag was off is checked", func(t *testing.T) {
		decide(tokens.Id)
		token, appErr := createToken(th.BasicUser.Id)
		require.Nil(t, appErr)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		before, appErr := th.App.GetSession(token.Token)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		require.Nil(t, appErr)
		require.Empty(t, before.SessionPolicyId)

		decide(noTokens.Id)
		_, appErr = th.App.GetSession(token.Token)
		require.NotNil(t, appErr)
		require.Eventually(t, func() bool { return liveSession(t, th, before.Id) == nil }, 5*time.Second, 20*time.Millisecond)
		_, appErr = th.App.GetSession(token.Token)
		require.NotNil(t, appErr)

		decide(tokens.Id)
		checked, appErr := th.App.GetSession(token.Token)
		require.Nil(t, appErr)
		assert.Equal(t, tokens.Id, checked.SessionPolicyId)
	})

	t.Run("a token stops working once its policy forbids tokens", func(t *testing.T) {
		decide(tokens.Id)
		token, appErr := createToken(th.BasicUser.Id)
		require.Nil(t, appErr)
		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, appErr)
		assert.Equal(t, policy.Id, session.AuthPolicyId)
		assert.Equal(t, tokens.Id, session.SessionPolicyId)

		tokens.AccessTokens = model.SessionPolicyAccessTokensNotAllowed
		updateSessionPolicy(t, th, tokens)
		_, appErr = th.App.GetSession(token.Token)
		require.NotNil(t, appErr)
		require.Eventually(t, func() bool { return liveSession(t, th, session.Id) == nil }, 5*time.Second, 20*time.Millisecond)

		_, appErr = th.App.GetSession(token.Token)
		require.NotNil(t, appErr, "a new session for the token is refused too")
		assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
		tokens.AccessTokens = model.SessionPolicyAccessTokensAllowed
		updateSessionPolicy(t, th, tokens)
	})

	t.Run("re-evaluation ends a token session whose policies changed", func(t *testing.T) {
		decide(tokens.Id)
		user := th.CreateUser(t)
		token, appErr := createToken(user.Id)
		require.Nil(t, appErr)
		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, appErr)

		require.NoError(t, reevaluate(th, user.Id))
		assert.NotNil(t, liveSession(t, th, session.Id), "the same policies keep it")

		decide("")
		require.NoError(t, reevaluate(th, user.Id))
		assert.Nil(t, liveSession(t, th, session.Id))
		session, appErr = th.App.GetSession(token.Token)
		require.Nil(t, appErr, "Default allows tokens")
		assert.Equal(t, builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault).Id, session.SessionPolicyId)
	})

	t.Run("bots are not decided by session policies", func(t *testing.T) {
		decide(noTokens.Id)
		bot := th.CreateBot(t)
		token, appErr := createToken(bot.UserId)
		require.Nil(t, appErr)
		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, appErr)
		assert.Empty(t, session.SessionPolicyId)
	})

	t.Run("the emergency policy leaves tokens to Default", func(t *testing.T) {
		emergency := th.emergencyPolicy(t)
		checker.mu.Lock()
		checker.simVerdict = decidedBy(emergency.Id, nil)
		checker.mu.Unlock()
		authPolicyID, sessionPolicy, err := th.App.accessTokenPolicies(th.Context, th.BasicUser)
		require.NoError(t, err)
		assert.Empty(t, authPolicyID)
		assert.Equal(t, model.SessionPolicyBuiltInDefault, sessionPolicy.BuiltIn)
	})

	t.Run("a verdict with no result refuses the token", func(t *testing.T) {
		checker.mu.Lock()
		checker.simVerdict = nil
		checker.mu.Unlock()
		_, _, err := th.App.accessTokenPolicies(th.Context, th.BasicUser)
		require.Error(t, err)
	})

	t.Run("without the policy evaluator Default decides tokens", func(t *testing.T) {
		th.App.Srv().AuthenticationPolicy = nil
		onlyDefault(t, th)
		defer func() { th.App.Srv().AuthenticationPolicy = checker }()
		authPolicyID, sessionPolicy, err := th.App.accessTokenPolicies(th.Context, th.BasicUser)
		require.NoError(t, err)
		assert.Empty(t, authPolicyID)
		assert.Equal(t, model.SessionPolicyBuiltInDefault, sessionPolicy.BuiltIn)

		enforced := newAppTestPolicy("Enforced")
		enforced.Mode = model.AuthenticationPolicyModeEnforced
		th.App.Srv().authPolicies.set(append([]*model.AuthenticationPolicy{enforced}, th.App.Srv().authPolicies.get()...))
		_, _, err = th.App.accessTokenPolicies(th.Context, th.BasicUser)
		require.Error(t, err)
	})

	t.Run("with the flag off session policies decide nothing", func(t *testing.T) {
		decide(noTokens.Id)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
		_, appErr := createToken(th.BasicUser.Id)
		require.Nil(t, appErr)
	})
}

func TestRecordSessionActivity(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setupAuthenticationPolicies(t, th)
	ps := th.App.Srv().Platform()

	session := policyLiveSession(t, th, th.BasicUser.Id, "", signedInWith(model.SignInClientWeb), time.Hour, time.Hour)
	updated := ps.RecordSessionActivity(session)
	require.NotNil(t, updated)
	assert.InDelta(t, model.GetMillis(), updated.LastActivityAt, float64(time.Minute.Milliseconds()))
	assert.Equal(t, updated.LastActivityAt, liveSession(t, th, session.Id).LastActivityAt)
	assert.Nil(t, ps.RecordSessionActivity(updated), "at most every few minutes")

	token := &model.Session{Id: model.NewId(), Props: model.StringMap{model.SessionPropType: model.SessionTypeUserAccessToken}}
	assert.Nil(t, ps.RecordSessionActivity(token))
	assert.Nil(t, ps.RecordSessionActivity(&model.Session{}))

	th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
	defer th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
	assert.Nil(t, ps.RecordSessionActivity(session))
}

func TestConcurrentSessionLimits(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policies, err := th.App.Srv().Store().AuthenticationPolicy().GetAll()
	require.NoError(t, err)
	var defaultPolicy, emergencyPolicy *model.AuthenticationPolicy
	for _, p := range policies {
		switch p.BuiltIn {
		case model.AuthenticationPolicyBuiltInDefault:
			defaultPolicy = p
		case model.AuthenticationPolicyBuiltInEmergencyAccess:
			emergencyPolicy = p
		}
	}
	require.NotNil(t, defaultPolicy)
	require.NotNil(t, emergencyPolicy)

	evictPolicy := saveSessionPolicy(t, th, &model.SessionPolicy{
		Id:                    model.NewId(),
		Name:                  "Two sessions evict",
		MaxConcurrentSessions: new(2),
		WhenLimitReached:      model.SessionPolicyWhenLimitEndLRU,
	})
	refusePolicy := saveSessionPolicy(t, th, &model.SessionPolicy{
		Id:                    model.NewId(),
		Name:                  "Two sessions refuse",
		MaxConcurrentSessions: new(2),
		WhenLimitReached:      model.SessionPolicyWhenLimitRefuseNew,
	})

	loginAs := func(user *model.User, policyID, sessionPolicyID string, emergency bool) (*model.Session, *model.AppError) {
		checker.decide(decidedBy(policyID, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = sessionPolicyID }), nil)
		req := httptest.NewRequest(http.MethodPost, "/api/v4/users/login", nil)
		return th.App.DoLogin(th.Context, httptest.NewRecorder(), req, user, model.LoginOptions{
			SignIn:          PasswordSignInRecord(user, false),
			EmergencyAccess: emergency,
		})
	}

	t.Run("end_lru evicts oldest and logs eviction", func(t *testing.T) {
		user := th.CreateUser(t)
		s1, appErr := loginAs(user, defaultPolicy.Id, evictPolicy.Id, false)
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(s1.Id, model.GetMillis()-5000))

		s2, appErr := loginAs(user, defaultPolicy.Id, evictPolicy.Id, false)
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(s2.Id, model.GetMillis()-1000))

		s3, appErr := loginAs(user, defaultPolicy.Id, evictPolicy.Id, false)
		require.Nil(t, appErr)
		require.NotEmpty(t, s3.Id)

		assert.Nil(t, liveSession(t, th, s1.Id), "oldest session was evicted")
		assert.NotNil(t, liveSession(t, th, s2.Id))
		assert.NotNil(t, liveSession(t, th, s3.Id))

		events, err := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{
			UserId:    user.Id,
			EventType: model.SignInEventTypeSessionEvicted,
		})
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, s1.Id, events[0].SessionId)
		assert.Equal(t, "session_limit_reached", events[0].Reason)
	})

	t.Run("refuse_new refuses at limit and logs refusal; emergency access bypasses limit", func(t *testing.T) {
		user := th.CreateUser(t)
		_, appErr := loginAs(user, defaultPolicy.Id, refusePolicy.Id, false)
		require.Nil(t, appErr)
		_, appErr = loginAs(user, defaultPolicy.Id, refusePolicy.Id, false)
		require.Nil(t, appErr)

		_, appErr = loginAs(user, defaultPolicy.Id, refusePolicy.Id, false)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Equal(t, "api.user.login.session_limit_reached.app_error", appErr.Id)

		events, err := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{
			UserId: user.Id,
			Result: model.SignInResultRefused,
		})
		require.NoError(t, err)
		require.NotEmpty(t, events)
		assert.Equal(t, "api.user.login.session_limit_reached.app_error", events[0].Reason)

		emergSess, appErr := loginAs(user, emergencyPolicy.Id, "", true)
		require.Nil(t, appErr, "emergency access is never refused by the concurrent session limit")
		assert.NotEmpty(t, emergSess.Id)
	})

	t.Run("concurrent sign-ins are serialized", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.decide(decidedBy(defaultPolicy.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = refusePolicy.Id }), nil)

		const attempts = 6
		start := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		admitted, refused := 0, 0
		for range attempts {
			wg.Go(func() {
				<-start
				req := httptest.NewRequest(http.MethodPost, "/api/v4/users/login", nil)
				_, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), req, user, model.LoginOptions{
					SignIn: PasswordSignInRecord(user, false),
				})
				mu.Lock()
				defer mu.Unlock()
				if appErr == nil {
					admitted++
				} else if assert.Equal(t, "api.user.login.session_limit_reached.app_error", appErr.Id) {
					refused++
				}
			})
		}
		close(start)
		wg.Wait()

		assert.Equal(t, 2, admitted)
		assert.Equal(t, attempts-2, refused)
	})
}
