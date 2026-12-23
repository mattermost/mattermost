// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

const firefoxUserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:120.0) Gecko/20100101 Firefox/120.0"

func signInRequestContext(th *TestHelper) request.CTX {
	return th.Context.WithIPAddress("192.0.2.7").WithUserAgent(firefoxUserAgent)
}

func decidedBy(policyID string, change func(*model.AuthenticationPolicyOutcome)) *model.AuthenticationPolicyVerdict {
	verdict := &model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: model.AuthenticationPolicyOutcome{PolicyId: policyID}}
	if change != nil {
		change(&verdict.AuthenticationPolicyOutcome)
	}
	return verdict
}

func requireTotp(o *model.AuthenticationPolicyOutcome) {
	o.MfaRequired = true
	o.MfaMethods = []string{model.SignInMfaTOTP}
	o.IfNoMethod = model.AuthenticationPolicyIfNoMethodSetUp
}

// createAppTestPolicy saves a custom policy for verdicts to name.
func createAppTestPolicy(t *testing.T, th *TestHelper, name string, providers ...string) *model.AuthenticationPolicy {
	t.Helper()
	policy := newAppTestPolicy(name)
	if len(providers) > 0 {
		policy.AllowedProviderIds = providers
	}
	saved, err := th.App.CreateAuthenticationPolicy(th.Context, policy)
	require.NoError(t, err)
	return saved
}

func defaultPolicyID(t *testing.T, th *TestHelper) string {
	t.Helper()
	policies, err := th.App.Srv().authenticationPolicies()
	require.NoError(t, err)
	return policies[len(policies)-1].Id
}

// passwordUser returns a new account with a password the test knows.
func passwordUser(t *testing.T, th *TestHelper) (*model.User, string) {
	t.Helper()
	password := model.NewTestPassword()
	id := model.NewId()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         "success+" + id + "@simulator.amazonses.com",
		Username:      "un_" + id,
		Password:      password,
		EmailVerified: true,
	})
	require.Nil(t, appErr)
	return user, password
}

func withAuthenticatorApp(t *testing.T, th *TestHelper, user *model.User) (*model.User, string) {
	t.Helper()
	secret, appErr := th.App.ch.srv.userService.GenerateMfaSecret(user)
	require.NoError(t, appErr)
	require.NoError(t, th.App.Srv().Store().User().UpdateMfaActive(user.Id, true))
	th.App.InvalidateCacheForUser(user.Id)
	user, getErr := th.App.GetUser(th.Context, user.Id)
	require.Nil(t, getErr)
	return user, secret.Secret
}

func failedAttempts(t *testing.T, th *TestHelper, userID string) int {
	t.Helper()
	user, err := th.App.Srv().Store().User().Get(RequestContextWithMaster(th.Context), userID)
	require.NoError(t, err)
	return user.FailedAttempts
}

func TestDecideSignIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	custom := createAppTestPolicy(t, th, "Admins")
	checker.decide(decidedBy(custom.Id, nil), nil)
	rctx := signInRequestContext(th)

	t.Run("asks the policies with the verified sign-in from the request", func(t *testing.T) {
		verdict, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientDesktop)
		require.NoError(t, appErr)
		require.NotNil(t, verdict)
		assert.Equal(t, custom.Id, verdict.PolicyId)

		evaluations := checker.evaluations()
		last := evaluations[len(evaluations)-1]
		assert.Equal(t, th.BasicUser.Id, last.Subject.ID)
		assert.Contains(t, last.Subject.Roles, model.SystemUserRoleId)
		assert.Equal(t, model.AuthenticationPolicySignIn{
			ProviderId: model.SignInProviderSaml,
			IPAddress:  "192.0.2.7",
			Client:     model.SignInClientDesktop,
			Browser:    "Firefox",
		}, last.SignIn)
	})

	t.Run("an Intune sign-in is one at the account's provider", func(t *testing.T) {
		user := *th.BasicUser
		user.AuthService = model.ServiceOffice365
		_, appErr := th.App.decideSignIn(rctx, &user, IntuneSignInRecord(), model.SignInClientMobile)
		require.NoError(t, appErr)
		evaluations := checker.evaluations()
		assert.Equal(t, model.SignInProviderOffice365, evaluations[len(evaluations)-1].SignIn.ProviderId)
	})

	t.Run("paths that are not sign-in providers are not decided", func(t *testing.T) {
		before := len(checker.evaluations())
		for _, provider := range []string{model.SignInProviderCloud, model.SignInProviderPlugin, model.SignInProviderAccessToken, model.SignInProviderOAuthApp} {
			verdict, appErr := th.App.decideSignIn(rctx, th.BasicUser, &model.SignInRecord{ProviderId: provider}, model.SignInClientWeb)
			require.NoError(t, appErr)
			assert.Nil(t, verdict, provider)
		}
		assert.Len(t, checker.evaluations(), before)
	})

	t.Run("a sign-in without a record is refused", func(t *testing.T) {
		_, err := th.App.decideSignIn(rctx, th.BasicUser, nil, model.SignInClientWeb)
		requireAppErrorID(t, err, "app.authentication_policy.evaluate.app_error", http.StatusServiceUnavailable)
		_, err = th.App.SecondStepOwed(rctx, th.BasicUser, nil, model.SignInClientMobile)
		require.Error(t, err)
	})

	t.Run("the Default policy reads the MFA page in effect", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = true
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
			*cfg.ServiceSettings.AskMfaAfterSingleSignOn = true
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableMultifactorAuthentication = false
				*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
				*cfg.ServiceSettings.AskMfaAfterSingleSignOn = false
			})
		})
		_, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientWeb)
		require.NoError(t, appErr)

		checker.mu.Lock()
		evaluated := checker.evalPolicies[len(checker.evalPolicies)-1]
		checker.mu.Unlock()
		assert.Equal(t, model.AuthenticationPolicySettings{
			EnableMultifactorAuthentication:       new(true),
			EnforceMultifactorAuthentication:      new(true),
			GuestEnforceMultifactorAuthentication: new(false),
			AskMfaAfterSingleSignOn:               new(true),
		}, evaluated.Settings)

		cached, err := th.App.Srv().authenticationPolicies()
		require.NoError(t, err)
		assert.Nil(t, cached[len(cached)-1].Settings.AskMfaAfterSingleSignOn, "the cached Default policy is not changed")
	})

	t.Run("a failed evaluation refuses the sign-in", func(t *testing.T) {
		checker.decide(nil, errors.New("evaluator broke"))
		t.Cleanup(func() { checker.decide(decidedBy(custom.Id, nil), nil) })
		_, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientWeb)
		require.Error(t, appErr)
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", model.AsAppError(appErr).Id)
		assert.Equal(t, http.StatusServiceUnavailable, model.AsAppError(appErr).StatusCode)
	})

	t.Run("without the evaluator only Default may decide", func(t *testing.T) {
		th.App.Srv().AuthenticationPolicy = nil
		t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = checker })

		_, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientWeb)
		require.Error(t, appErr, "an enforced custom policy cannot be skipped")
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", model.AsAppError(appErr).Id)

		off := custom.Clone()
		off.Mode = model.AuthenticationPolicyModeOff
		_, err := th.App.UpdateAuthenticationPolicy(th.Context, off)
		require.NoError(t, err, "turning a policy off needs no evaluator")
		t.Cleanup(func() {
			th.App.Srv().AuthenticationPolicy = checker
			_, restoreErr := th.App.UpdateAuthenticationPolicy(th.Context, custom)
			require.NoError(t, restoreErr)
		})

		verdict, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientWeb)
		require.NoError(t, appErr)
		assert.Nil(t, verdict, "today's checks apply")
	})

	t.Run("with the flag off nothing is decided", func(t *testing.T) {
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().platform.SetMultiAuthPolicyEnabled(true) })
		verdict, appErr := th.App.decideSignIn(rctx, th.BasicUser, samlSignIn(), model.SignInClientWeb)
		require.NoError(t, appErr)
		assert.Nil(t, verdict)
	})
}

func TestSignInOwes(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Partners", model.SignInProviderEmail, model.SignInProviderSaml)

	withApp := &model.User{MfaActive: true}
	without := &model.User{}
	none := samlSignIn()
	providerMfa := &model.SignInRecord{ProviderId: model.SignInProviderSaml, MfaMethod: model.SignInMfaProvider}

	tests := []struct {
		name    string
		user    *model.User
		signIn  *model.SignInRecord
		outcome model.AuthenticationPolicyOutcome
		owed    string
		errId   string
		status  int
	}{
		{name: "nothing required", user: without, signIn: none},
		{name: "MFA the provider reported counts", user: without, signIn: providerMfa,
			outcome: model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP, model.SignInMfaProvider}}},
		{name: "an authenticator app the account has is a second step", user: withApp, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}}, owed: model.PendingSignInPurposeSecondStep},
		{name: "without a method one is set up", user: without, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp}, owed: model.PendingSignInPurposeSetup},
		{name: "without a method the policy can refuse", user: without, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodRefuse},
			errId:   "api.user.login.mfa_method_missing.app_error", status: http.StatusForbidden},
		{name: "an authenticator app does not stand in for provider MFA", user: withApp, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{MfaRequired: true, MfaMethods: []string{model.SignInMfaProvider}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp},
			errId:   "api.user.login.mfa_method_missing.app_error", status: http.StatusForbidden},
		{name: "a provider the policy does not allow", user: withApp, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{PolicyId: policy.Id, Refusal: model.AuthenticationPolicyRefusalProviderNotAllowed},
			errId:   "api.user.login.provider_not_allowed.app_error", status: http.StatusForbidden},
		{name: "a condition that refuses", user: withApp, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{Refusal: model.AuthenticationPolicyRefusalConditionRefused},
			errId:   "api.user.login.condition_refused.app_error", status: http.StatusForbidden},
		{name: "a refusal this server does not know refuses", user: withApp, signIn: none,
			outcome: model.AuthenticationPolicyOutcome{Refusal: "from_the_future"},
			errId:   "app.authentication_policy.evaluate.app_error", status: http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			owed, appErr := th.App.signInOwes(tc.user, tc.signIn, &tc.outcome)
			if tc.errId != "" {
				require.Error(t, appErr)
				assert.Equal(t, tc.errId, model.AsAppError(appErr).Id)
				assert.Equal(t, tc.status, model.AsAppError(appErr).StatusCode)
				return
			}
			require.NoError(t, appErr)
			assert.Equal(t, tc.owed, owed)
		})
	}

	t.Run("a provider refusal names the providers the policy allows", func(t *testing.T) {
		assert.Equal(t, "email and password, SAML", th.App.allowedProviderNames(policy.Id))
	})
}

func TestDoLoginEnforcesAuthenticationPolicies(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Admins")
	sessionPolicyID := createAppTestSessionPolicy(t, th, "Admin sessions").Id
	r := signInTestRequest(firefoxUserAgent, "192.0.2.50")

	login := func(user *model.User, signIn *model.SignInRecord) (*model.Session, *model.AppError) {
		return th.App.DoLogin(th.Context, httptest.NewRecorder(), r, user, model.LoginOptions{SignIn: signIn})
	}

	t.Run("a refused sign-in gets no session and is logged with its policy", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalConditionRefused
		}), nil)

		_, appErr := login(user, samlSignIn())
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.login.condition_refused.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.True(t, SignInRefusalRecorded(appErr))
		assert.Zero(t, countSessions(t, th, user.Id))

		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, model.SignInResultRefused, events[0].Result)
		assert.Equal(t, appErr.Id, events[0].Reason)
		assert.Equal(t, policy.Id, events[0].PolicyId)
		assert.Equal(t, model.SignInProviderSaml, events[0].ProviderId)
	})

	t.Run("an admitted sign-in carries its policies and the report-only results", func(t *testing.T) {
		user := th.CreateUser(t)
		refusing, asking, broken := model.NewId(), model.NewId(), model.NewId()
		checker.decide(decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.SessionPolicyId = sessionPolicyID
			o.MfaRequired = true
			o.MfaMethods = []string{model.SignInMfaProvider}
		}), nil)
		checker.mu.Lock()
		decide := checker.verdict
		checker.verdict = func(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest) (*model.AuthenticationPolicyVerdict, error) {
			verdict, err := decide(policies, request)
			verdict.ReportOnly = []model.AuthenticationPolicyOutcome{
				{PolicyId: refusing, Refusal: model.AuthenticationPolicyRefusalProviderNotAllowed},
				{PolicyId: asking, MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}, IfNoMethod: model.AuthenticationPolicyIfNoMethodSetUp},
				{PolicyId: broken, Error: "no such function"},
			}
			return verdict, err
		}
		checker.mu.Unlock()

		session, appErr := login(user, &model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaProvider})
		require.Nil(t, appErr)
		assert.Equal(t, policy.Id, session.AuthPolicyId)
		assert.Equal(t, sessionPolicyID, session.SessionPolicyId)
		assert.Empty(t, session.Props[model.SessionPropMfaSetUpOwed])

		stored, err := th.App.Srv().Store().Session().Get(th.Context, session.Id)
		require.NoError(t, err)
		assert.Equal(t, policy.Id, stored.AuthPolicyId)

		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, model.SignInResultSuccess, events[0].Result)
		assert.Equal(t, policy.Id, events[0].PolicyId)
		assert.Equal(t, []model.SignInReportOnlyEntry{
			{PolicyId: refusing, Result: model.SignInResultRefused, Reason: "api.user.login.provider_not_allowed.app_error"},
			{PolicyId: asking, Result: model.SignInResultSuccess, Reason: model.PendingSignInPurposeSetup},
			{PolicyId: broken, Result: model.SignInResultError},
		}, events[0].ReportOnly)
	})

	t.Run("a second step still owed refuses", func(t *testing.T) {
		user, _ := withAuthenticatorApp(t, th, th.CreateUser(t))
		checker.decide(decidedBy(policy.Id, requireTotp), nil)
		_, appErr := login(user, samlSignIn())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.authentication_policy.second_step_owed.app_error", appErr.Id)
		assert.Zero(t, countSessions(t, th, user.Id))
	})

	t.Run("MFA to set up restricts the session until it is set up", func(t *testing.T) {
		user := th.CreateUser(t)
		checker.decide(decidedBy(policy.Id, requireTotp), nil)
		session, appErr := login(user, PasswordSignInRecord(user, false))
		require.Nil(t, appErr)
		assert.Equal(t, "true", session.Props[model.SessionPropMfaSetUpOwed])

		rctx := th.Context.WithSession(session).WithPath("/api/v4/channels")
		appErr = th.App.MFARequired(rctx, http.MethodGet)
		require.NotNil(t, appErr)
		assert.Equal(t, "api.context.mfa_required.app_error", appErr.Id)
		require.Nil(t, th.App.MFARequired(th.Context.WithSession(session).WithPath("/api/v4/users/me"), http.MethodGet))

		withAuthenticatorApp(t, th, user)
		require.Nil(t, th.App.MFARequired(rctx, http.MethodGet))
	})

	t.Run("a policy that decides nothing leaves today's sign-in", func(t *testing.T) {
		user := th.CreateUser(t)
		th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().platform.SetMultiAuthPolicyEnabled(true) })
		before := len(checker.evaluations())
		session, appErr := login(user, samlSignIn())
		require.Nil(t, appErr)
		assert.Empty(t, session.AuthPolicyId)
		assert.Len(t, checker.evaluations(), before)
	})
}

func TestMFARequiredByAuthenticationPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setupAuthenticationPolicies(t, th)
	custom := createAppTestPolicy(t, th, "Admins")
	th.App.Srv().SetLicense(model.NewTestLicense("mfa"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
	})
	t.Cleanup(func() {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMultifactorAuthentication = false
			*cfg.ServiceSettings.EnforceMultifactorAuthentication = false
		})
	})
	user := th.CreateUser(t)
	session := func(policyID string, owed bool) request.CTX {
		s := &model.Session{Id: model.NewId(), UserId: user.Id, ProviderId: model.SignInProviderEmail, AuthPolicyId: policyID, Props: model.StringMap{}}
		if owed {
			s.Props[model.SessionPropMfaSetUpOwed] = "true"
		}
		return th.Context.WithSession(s).WithPath("/api/v4/channels")
	}

	tests := []struct {
		name     string
		rctx     request.CTX
		required bool
	}{
		{name: "a session the Default policy admitted keeps the MFA page's enforcement", rctx: session(defaultPolicyID(t, th), false), required: true},
		{name: "a session from before Release 1A keeps the MFA page's enforcement", rctx: session("", false), required: true},
		{name: "a custom policy that asked for nothing is not held to the MFA page", rctx: session(custom.Id, false)},
		{name: "a custom policy that asked for set-up restricts the session", rctx: session(custom.Id, true), required: true},
		{name: "a session of a deleted policy is held to what it was told", rctx: session(model.NewId(), false)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			appErr := th.App.MFARequired(tc.rctx, http.MethodGet)
			if tc.required {
				require.NotNil(t, appErr)
				assert.Equal(t, "api.context.mfa_required.app_error", appErr.Id)
				return
			}
			assert.Nil(t, appErr)
		})
	}

	t.Run("an account that cannot be read is refused", func(t *testing.T) {
		s := &model.Session{Id: model.NewId(), UserId: model.NewId(), AuthPolicyId: custom.Id, Props: model.StringMap{model.SessionPropMfaSetUpOwed: "true"}}
		appErr := th.App.MFARequired(th.Context.WithSession(s).WithPath("/api/v4/channels"), http.MethodGet)
		require.NotNil(t, appErr)
		assert.Equal(t, "api.context.get_user.app_error", appErr.Id)
	})

	t.Run("before the policies are loaded the MFA page decides", func(t *testing.T) {
		th.App.Srv().authPolicies.set(nil)
		t.Cleanup(func() { require.NoError(t, th.App.Srv().loadAuthenticationPolicies()) })
		appErr := th.App.MFARequired(session(custom.Id, false), http.MethodGet)
		require.NotNil(t, appErr)
		assert.Equal(t, "api.context.mfa_required.app_error", appErr.Id)
	})
}

func TestLdapSignInWithPolicyMfa(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Directory")
	license := model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)
	license.Features.LDAP = new(true)
	th.App.Srv().SetLicense(license)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.LdapSettings.Enable = new(true)
		cfg.LdapSettings.LdapServer = new("localhost")
		cfg.LdapSettings.BaseDN = new("dc=mm,dc=test,dc=com")
		cfg.LdapSettings.EmailAttribute = new("mail")
		cfg.LdapSettings.UsernameAttribute = new("uid")
		cfg.LdapSettings.IdAttribute = new("uid")
		cfg.LdapSettings.LoginIdAttribute = new("uid")
	})
	t.Cleanup(func() { th.App.UpdateConfig(func(cfg *model.Config) { cfg.LdapSettings.Enable = new(false) }) })

	authData := model.NewId()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         "ldap-" + authData + "@example.com",
		Username:      "ldap" + authData,
		AuthService:   model.UserAuthServiceLdap,
		AuthData:      &authData,
		EmailVerified: true,
	})
	require.Nil(t, appErr)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })
	user, secret := withAuthenticatorApp(t, th, user)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })

	password := model.NewTestPassword()
	ldap := &mocks.LdapInterface{}
	ldap.On("DoLogin", mock.Anything, authData, password).Return(user, nil)
	ldap.On("GetUser", mock.Anything, user.Username).Return(user, nil)
	th.App.Channels().Ldap = ldap
	t.Cleanup(func() { th.App.Channels().Ldap = nil })
	rctx := signInRequestContext(th)

	t.Run("a policy that requires MFA checks the code with the global switch off", func(t *testing.T) {
		checker.decide(decidedBy(policy.Id, requireTotp), nil)
		_, _, err := th.App.AuthenticateUserForPasswordSignIn(rctx, "", user.Username, password, "")
		require.Error(t, err)
		assert.Equal(t, "mfa.validate_token.authenticate.app_error", model.AsAppError(err).Id)

		_, signIn, err := th.App.AuthenticateUserForPasswordSignIn(rctx, "", user.Username, password, totpCode(secret))
		require.NoError(t, err)
		assert.Equal(t, &model.SignInRecord{ProviderId: model.SignInProviderLdap, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP}, signIn)

		evaluations := checker.evaluations()
		assert.Equal(t, model.SignInProviderLdap, evaluations[len(evaluations)-1].SignIn.ProviderId)
	})

	t.Run("a policy that does not require MFA leaves the code unchecked", func(t *testing.T) {
		checker.decide(decidedBy(policy.Id, nil), nil)
		_, signIn, err := th.App.AuthenticateUserForPasswordSignIn(rctx, "", user.Username, password, "")
		require.NoError(t, err)
		assert.Equal(t, model.SignInMfaNone, signIn.MfaMethod)
	})
}

func TestPasswordSignInWithPolicyMfa(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Admins")
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })
	rctx := signInRequestContext(th)

	t.Run("a policy that requires MFA checks the code with the global switch off", func(t *testing.T) {
		user, password := passwordUser(t, th)
		user, secret := withAuthenticatorApp(t, th, user)
		checker.decide(decidedBy(policy.Id, requireTotp), nil)

		_, _, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, "")
		require.Error(t, appErr)
		assert.Equal(t, "mfa.validate_token.authenticate.app_error", model.AsAppError(appErr).Id, "an empty code is the prompt for one")
		assert.Zero(t, failedAttempts(t, th, user.Id))

		_, _, appErr = th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, wrongCode(secret))
		require.Error(t, appErr)
		assert.Equal(t, "api.user.check_user_mfa.bad_code.app_error", model.AsAppError(appErr).Id)
		assert.Equal(t, 1, failedAttempts(t, th, user.Id), "a wrong code is a failed attempt")

		_, signIn, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, totpCode(secret))
		require.NoError(t, appErr)
		assert.Equal(t, model.SignInMfaTOTP, signIn.MfaMethod)
		assert.Zero(t, failedAttempts(t, th, user.Id))

		session, loginErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), signInTestRequest(firefoxUserAgent, "192.0.2.7"), user, model.LoginOptions{SignIn: signIn})
		require.Nil(t, loginErr)
		assert.Equal(t, policy.Id, session.AuthPolicyId)
		assert.Equal(t, model.SignInMfaTOTP, session.MfaMethod)
	})

	t.Run("a policy that does not require MFA leaves the code unchecked", func(t *testing.T) {
		user, password := passwordUser(t, th)
		user, _ = withAuthenticatorApp(t, th, user)
		checker.decide(decidedBy(policy.Id, nil), nil)

		_, signIn, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, "")
		require.NoError(t, appErr)
		assert.Equal(t, model.SignInMfaNone, signIn.MfaMethod)
	})

	t.Run("an account without an authenticator app is not asked for a code", func(t *testing.T) {
		user, password := passwordUser(t, th)
		checker.decide(decidedBy(policy.Id, requireTotp), nil)
		before := len(checker.evaluations())
		_, signIn, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, "")
		require.NoError(t, appErr)
		assert.Equal(t, model.SignInMfaNone, signIn.MfaMethod)
		assert.Len(t, checker.evaluations(), before, "the policy is asked at session creation")
	})

	t.Run("policies that cannot decide refuse without counting an attempt", func(t *testing.T) {
		user, password := passwordUser(t, th)
		user, secret := withAuthenticatorApp(t, th, user)
		checker.decide(nil, errors.New("evaluator broke"))

		_, _, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", password, totpCode(secret))
		require.Error(t, appErr)
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", model.AsAppError(appErr).Id)
		assert.True(t, SignInRefusalRecorded(model.AsAppError(appErr)))
		assert.Zero(t, failedAttempts(t, th, user.Id))

		events := signInEventsOf(t, th, model.SignInEventFilter{UserId: user.Id})
		require.Len(t, events, 1)
		assert.Equal(t, model.AsAppError(appErr).Id, events[0].Reason)
		assert.Equal(t, "192.0.2.7", events[0].IpAddress)
		assert.Equal(t, firefoxUserAgent, events[0].UserAgent)
	})

	t.Run("a wrong password is refused before any policy is asked", func(t *testing.T) {
		user, _ := passwordUser(t, th)
		user, _ = withAuthenticatorApp(t, th, user)
		checker.decide(decidedBy(policy.Id, requireTotp), nil)
		before := len(checker.evaluations())
		_, _, appErr := th.App.AuthenticateUserForPasswordSignIn(rctx, user.Id, "", "wrong", "")
		require.Error(t, appErr)
		assert.Equal(t, "api.user.check_user_password.invalid.app_error", model.AsAppError(appErr).Id)
		assert.Len(t, checker.evaluations(), before)
	})
}

func TestSecondStepOwedByAuthenticationPolicies(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Admins")
	rctx := signInRequestContext(th)
	withApp, _ := withAuthenticatorApp(t, th, th.CreateUser(t))

	tests := []struct {
		name    string
		user    *model.User
		verdict *model.AuthenticationPolicyVerdict
		purpose string
		errId   string
	}{
		{name: "nothing owed", user: th.BasicUser, verdict: decidedBy(policy.Id, nil)},
		{name: "a second step with the authenticator app", user: withApp, verdict: decidedBy(policy.Id, requireTotp), purpose: model.PendingSignInPurposeSecondStep},
		{name: "setting up an authenticator app", user: th.BasicUser, verdict: decidedBy(policy.Id, requireTotp), purpose: model.PendingSignInPurposeSetup},
		{name: "a refusal before any token or redirect", user: withApp, verdict: decidedBy(policy.Id, func(o *model.AuthenticationPolicyOutcome) {
			o.Refusal = model.AuthenticationPolicyRefusalProviderNotAllowed
		}), errId: "api.user.login.provider_not_allowed.app_error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checker.decide(tc.verdict, nil)
			purpose, err := th.App.SecondStepOwed(rctx, tc.user, samlSignIn(), model.SignInClientMobile)
			if tc.errId != "" {
				require.Error(t, err)
				assert.Equal(t, tc.errId, model.AsAppError(err).Id)
				events := signInEventsOf(t, th, model.SignInEventFilter{UserId: tc.user.Id, Result: model.SignInResultRefused})
				require.NotEmpty(t, events)
				assert.Equal(t, model.SignInClientMobile, checker.evaluations()[len(checker.evaluations())-1].SignIn.Client)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.purpose, purpose)
		})
	}

	t.Run("policies that cannot decide refuse", func(t *testing.T) {
		checker.decide(nil, errors.New("evaluator broke"))
		_, err := th.App.SecondStepOwed(rctx, withApp, samlSignIn(), model.SignInClientWeb)
		require.Error(t, err)
		assert.Equal(t, "app.authentication_policy.evaluate.app_error", model.AsAppError(err).Id)
	})
}

func TestMfaSetUpByAuthenticationPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	checker := setupAuthenticationPolicies(t, th)
	policy := createAppTestPolicy(t, th, "Admins")
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = false })

	ssoUser := func(t *testing.T) *model.User {
		t.Helper()
		user := th.CreateUser(t)
		_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.UserAuthServiceSaml, new("saml-"+user.Id), "", true)
		require.NoError(t, err)
		th.App.InvalidateCacheForUser(user.Id)
		user, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		return user
	}

	t.Run("a single sign-on account sets up an authenticator app its policy counts", func(t *testing.T) {
		user := ssoUser(t)
		checker.simVerdict = decidedBy(policy.Id, requireTotp)
		secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
		require.Nil(t, appErr)
		require.Nil(t, th.App.ActivateMfa(th.Context, user.Id, totpCode(secret.Secret)))
		user, appErr = th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		assert.True(t, user.MfaActive)

		checker.mu.Lock()
		assert.Equal(t, model.SignInProviderSaml, checker.simUsers[0].ProviderId)
		assert.Nil(t, checker.simSignIn, "set-up does not depend on the network or client")
		checker.mu.Unlock()
	})

	t.Run("a policy with a condition that may require MFA counts", func(t *testing.T) {
		conditional := newAppTestPolicy("Off network")
		conditional.MfaRequired = false
		conditional.MfaMethods = nil
		conditional.ExtraConditions = []model.AuthenticationPolicyCondition{{Expression: `signin.client == "mobile"`, Outcome: model.AuthenticationPolicyOutcomeRequireMfa}}
		saved, err := th.App.CreateAuthenticationPolicy(th.Context, conditional)
		require.NoError(t, err)
		checker.simVerdict = decidedBy(saved.Id, nil)
		_, appErr := th.App.GenerateMfaSecret(th.Context, ssoUser(t).Id)
		require.Nil(t, appErr)
	})

	t.Run("without a policy that counts it set-up stays limited", func(t *testing.T) {
		checker.simVerdict = decidedBy(defaultPolicyID(t, th), nil)
		_, appErr := th.App.GenerateMfaSecret(th.Context, th.BasicUser.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, "mfa.mfa_disabled.app_error", appErr.Id)

		appErr = th.App.ActivateMfa(th.Context, ssoUser(t).Id, "123456")
		require.NotNil(t, appErr)
		assert.Equal(t, "api.user.activate_mfa.email_and_ldap_only.app_error", appErr.Id)

		appErr = th.App.ActivateMfa(th.Context, th.BasicUser.Id, "123456")
		require.NotNil(t, appErr)
		assert.Equal(t, "mfa.mfa_disabled.app_error", appErr.Id)
	})

	t.Run("a policy that cannot be checked leaves set-up limited", func(t *testing.T) {
		checker.simErr = errors.New("evaluator broke")
		t.Cleanup(func() { checker.simErr = nil })
		_, appErr := th.App.GenerateMfaSecret(th.Context, th.BasicUser.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, "mfa.mfa_disabled.app_error", appErr.Id)
	})
}

func TestMayCountAuthenticatorApp(t *testing.T) {
	requireOn := func(expr string) []model.AuthenticationPolicyCondition {
		return []model.AuthenticationPolicyCondition{{Expression: expr, Outcome: model.AuthenticationPolicyOutcomeRequireMfa}}
	}
	tests := []struct {
		name   string
		policy model.AuthenticationPolicy
		want   bool
	}{
		{name: "requires MFA with every method", policy: model.AuthenticationPolicy{MfaRequired: true}, want: true},
		{name: "requires MFA counting the authenticator app", policy: model.AuthenticationPolicy{MfaRequired: true, MfaMethods: []string{model.SignInMfaTOTP}}, want: true},
		{name: "requires provider MFA only", policy: model.AuthenticationPolicy{MfaRequired: true, MfaMethods: []string{model.SignInMfaProvider}}},
		{name: "a condition requires MFA", policy: model.AuthenticationPolicy{ExtraConditions: requireOn("true")}, want: true},
		{name: "a condition only refuses", policy: model.AuthenticationPolicy{ExtraConditions: []model.AuthenticationPolicyCondition{{Expression: "true", Outcome: model.AuthenticationPolicyOutcomeRefuse}}}},
		{name: "no MFA", policy: model.AuthenticationPolicy{}},
		{name: "a built-in policy", policy: model.AuthenticationPolicy{BuiltIn: model.AuthenticationPolicyBuiltInDefault, MfaRequired: true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, mayCountAuthenticatorApp(&tc.policy))
		})
	}
}

func requireAppErrorID(t *testing.T, err error, id string, status int) {
	t.Helper()
	require.Error(t, err)
	appErr := model.AsAppError(err)
	assert.Equal(t, id, appErr.Id)
	assert.Equal(t, status, appErr.StatusCode)
}
