// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/avct/uasurfer"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/sessionpolicy"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

// SignInPolicyRefusals are the refusals of a sign-in by its authentication
// policy or its session limit. They are made only after the credentials were
// verified, so the sign-in route shows them as they are.
var SignInPolicyRefusals = []string{
	"api.user.login.provider_not_allowed.app_error",
	"api.user.login.condition_refused.app_error",
	"api.user.login.mfa_method_missing.app_error",
	"api.user.login.client_not_allowed.app_error",
	"api.user.login.session_limit_reached.app_error",
}

// signInDecisionErrors are refused sign-ins whose Sign-in Log row is written
// where they are refused.
var signInDecisionErrors = append([]string{
	"app.authentication_policy.evaluate.app_error",
	"app.authentication_policy.second_step_owed.app_error",
	"api.user.login.emergency.not_allowed.app_error",
}, SignInPolicyRefusals...)

// SignInRefusalRecorded reports whether err refused a sign-in whose Sign-in
// Log row is already written.
func SignInRefusalRecorded(err *model.AppError) bool {
	return err != nil && slices.Contains(signInDecisionErrors, err.Id)
}

func isSignInUndecided(err error) bool {
	appErr, ok := errors.AsType[*model.AppError](err)
	return ok && appErr.Id == "app.authentication_policy.evaluate.app_error"
}

var signInProviderNames = map[string]string{
	model.SignInProviderEmail:     "email and password",
	model.SignInProviderLdap:      "AD/LDAP",
	model.SignInProviderSaml:      "SAML",
	model.SignInProviderOpenId:    "OpenID Connect",
	model.SignInProviderGitLab:    "GitLab",
	model.SignInProviderGoogle:    "Google",
	model.SignInProviderOffice365: "Entra ID",
	model.SignInProviderMagicLink: "magic link",
	model.SignInProviderPasskey:   "passkey",
}

// signInPolicyProvider is the provider a policy reads for a sign-in, or
// empty for a path that is not a sign-in provider, which no authentication
// policy decides. An Intune sign-in is one at the account's provider.
func signInPolicyProvider(user *model.User, signIn *model.SignInRecord) string {
	switch signIn.ProviderId {
	case model.SignInProviderIntune:
		return model.SignInProviderOfAccount(user)
	case model.SignInProviderCloud, model.SignInProviderPlugin, model.SignInProviderAccessToken, model.SignInProviderOAuthApp:
		return ""
	}
	return signIn.ProviderId
}

// policySignIn is what a policy's conditions read about a sign-in, taken from
// its request: the address through the trusted proxy header, and the browser
// from the user agent.
func policySignIn(rctx request.CTX, provider, client string) model.AuthenticationPolicySignIn {
	ua := rctx.UserAgent()
	return model.AuthenticationPolicySignIn{
		ProviderId: provider,
		IPAddress:  rctx.IPAddress(),
		Client:     client,
		Browser:    getBrowserName(uasurfer.Parse(ua), ua),
	}
}

// policiesForEvaluation lays the MFA page as it is in effect, environment
// variables included, over the Default policy.
func (a *App) policiesForEvaluation(policies []*model.AuthenticationPolicy) []*model.AuthenticationPolicy {
	last := len(policies) - 1
	if last < 0 || policies[last].BuiltIn != model.AuthenticationPolicyBuiltInDefault {
		return policies
	}
	cfg := a.Config()
	defaultPolicy := policies[last].Clone()
	defaultPolicy.Settings = model.AuthenticationPolicySettings{
		EnableMultifactorAuthentication:       new(*cfg.ServiceSettings.EnableMultifactorAuthentication),
		EnforceMultifactorAuthentication:      new(*cfg.ServiceSettings.EnforceMultifactorAuthentication),
		GuestEnforceMultifactorAuthentication: new(*cfg.GuestAccountsSettings.EnforceMultifactorAuthentication),
		AskMfaAfterSingleSignOn:               new(*cfg.ServiceSettings.AskMfaAfterSingleSignOn),
	}
	out := slices.Clone(policies)
	out[last] = defaultPolicy
	return out
}

// onlyDefaultDecides reports whether no policy but Default can decide a
// sign-in, so a server without the policy evaluator can run today's checks.
func onlyDefaultDecides(policies []*model.AuthenticationPolicy) bool {
	return !slices.ContainsFunc(policies, func(p *model.AuthenticationPolicy) bool {
		return p.BuiltIn != model.AuthenticationPolicyBuiltInDefault && p.Mode == model.AuthenticationPolicyModeEnforced
	})
}

func signInUndecided(err error) error {
	return model.NewAppError("decideSignIn", "app.authentication_policy.evaluate.app_error", nil, "", http.StatusServiceUnavailable).Wrap(err)
}

// decideSignIn asks the authentication policies about a sign-in whose
// credentials were verified. A nil verdict decides nothing and leaves today's
// checks: the MultiAuthPolicy flag is off, the path is not a sign-in
// provider, or a server without the policy evaluator has only Default to
// apply. Anything else that keeps the policies from deciding, a missing
// sign-in record included, refuses the sign-in.
func (a *App) decideSignIn(rctx request.CTX, user *model.User, signIn *model.SignInRecord, client string) (*model.AuthenticationPolicyVerdict, error) {
	if !a.MultiAuthPolicyEnabled() {
		return nil, nil
	}
	if signIn == nil {
		return nil, signInUndecided(errors.New("no sign-in record"))
	}
	provider := signInPolicyProvider(user, signIn)
	if provider == "" {
		return nil, nil
	}
	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return nil, signInUndecided(err)
	}
	checker := a.Srv().AuthenticationPolicy
	if checker == nil {
		if onlyDefaultDecides(policies) {
			return nil, nil
		}
		return nil, signInUndecided(errors.New("no authentication policy evaluator"))
	}
	subject, err := a.authenticationPolicySubject(rctx, user)
	if err != nil {
		return nil, signInUndecided(err)
	}
	verdict, err := checker.Evaluate(a.policiesForEvaluation(policies), model.AuthenticationPolicyRequest{
		Subject: subject,
		SignIn:  policySignIn(rctx, provider, client),
	}, a.Srv().License())
	if err != nil {
		return nil, signInUndecided(err)
	}
	return verdict, nil
}

// signInOwes says what an outcome asks of a sign-in beyond its first step: a
// second step with an authenticator app the account has, or setting one up.
// A refusal, and MFA the account has no method for, refuse the sign-in.
func (a *App) signInOwes(user *model.User, signIn *model.SignInRecord, outcome *model.AuthenticationPolicyOutcome) (string, error) {
	const where = "signInOwes"
	switch outcome.Refusal {
	case "":
	case model.AuthenticationPolicyRefusalProviderNotAllowed:
		return "", model.NewAppError(where, "api.user.login.provider_not_allowed.app_error", map[string]any{"Providers": a.allowedProviderNames(outcome.PolicyId)}, "", http.StatusForbidden)
	case model.AuthenticationPolicyRefusalConditionRefused:
		return "", model.NewAppError(where, "api.user.login.condition_refused.app_error", nil, "", http.StatusForbidden)
	default:
		return "", model.NewAppError(where, "app.authentication_policy.evaluate.app_error", nil, "refusal="+outcome.Refusal, http.StatusServiceUnavailable)
	}

	if !outcome.MfaRequired || slices.Contains(outcome.MfaMethods, signIn.MfaMethod) {
		return "", nil
	}
	if slices.Contains(outcome.MfaMethods, model.SignInMfaTOTP) {
		if user.MfaActive {
			return model.PendingSignInPurposeSecondStep, nil
		}
		if outcome.IfNoMethod != model.AuthenticationPolicyIfNoMethodRefuse {
			return model.PendingSignInPurposeSetup, nil
		}
	}
	return "", model.NewAppError(where, "api.user.login.mfa_method_missing.app_error", nil, "", http.StatusForbidden)
}

// allowedProviderNames names the providers the policy lets people sign in
// with, for its refusal.
func (a *App) allowedProviderNames(policyID string) string {
	policy := findPolicy(a.Srv().authPolicies.get(), policyID)
	if policy == nil {
		return ""
	}
	names := make([]string, 0, len(policy.AllowedProviderIds))
	for _, id := range policy.AllowedProviderIds {
		if name, ok := signInProviderNames[id]; ok {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

// passwordSignInPolicyAsksForCode reports whether the authentication policy
// of a password or AD/LDAP sign-in, whose password was just verified, requires
// the authenticator app the account has set up.
func (a *App) passwordSignInPolicyAsksForCode(rctx request.CTX, user *model.User) (bool, error) {
	isMobile := utils.IsMobileUserAgent(rctx.UserAgent())
	signIn := PasswordSignInRecord(user, false)
	verdict, err := a.decideSignIn(rctx, user, signIn, SignInClientOfUserAgent(rctx.UserAgent(), isMobile))
	if err != nil {
		a.recordSignInDecisionRefusal(rctx, nil, user, signIn, isMobile, nil, err)
		return false, err
	}
	if verdict == nil || verdict.Refusal != "" {
		return false, nil
	}
	owed, _ := a.signInOwes(user, signIn, &verdict.AuthenticationPolicyOutcome)
	return owed == model.PendingSignInPurposeSecondStep, nil
}

// signInAdmission is what the authentication policies decided about a
// sign-in that may go ahead.
type signInAdmission struct {
	verdict       *model.AuthenticationPolicyVerdict
	facts         model.AuthenticationPolicySignIn
	setUpOwed     bool
	emergency     bool
	client        string
	sessionPolicy *model.SessionPolicy
}

// admitSignIn decides a sign-in about to get a session. A second step still
// owed refuses it: every path that can take one asked for it before. Setting
// up a method still owed restricts the session until one is set up, as with
// enforced MFA today.
func (a *App) admitSignIn(rctx request.CTX, r *http.Request, user *model.User, opts model.LoginOptions) (*signInAdmission, error) {
	client := SignInClientOfUserAgent(r.UserAgent(), opts.IsMobile)
	verdict, err := a.decideSignIn(rctx, user, opts.SignIn, client)
	if err != nil {
		a.recordSignInDecisionRefusal(rctx, r, user, opts.SignIn, opts.IsMobile, nil, err)
		return nil, err
	}
	admission := &signInAdmission{client: client}
	admission.emergency = verdict != nil && a.isEmergencyAccessPolicy(verdict.PolicyId)
	if opts.EmergencyAccess && !admission.emergency {
		err = model.NewAppError("admitSignIn", "api.user.login.emergency.not_allowed.app_error", nil, "", http.StatusForbidden)
	}
	if err == nil && verdict != nil {
		var owed string
		owed, err = a.signInOwes(user, opts.SignIn, &verdict.AuthenticationPolicyOutcome)
		if err == nil && owed == model.PendingSignInPurposeSecondStep {
			err = model.NewAppError("admitSignIn", "app.authentication_policy.second_step_owed.app_error", nil, "", http.StatusForbidden)
		}
		admission.verdict = verdict
		admission.facts = policySignIn(rctx, signInPolicyProvider(user, opts.SignIn), client)
		admission.setUpOwed = owed == model.PendingSignInPurposeSetup
	}
	if err == nil {
		err = a.admitSessionPolicy(admission, opts)
	}
	if err != nil {
		a.recordSignInDecisionRefusal(rctx, r, user, opts.SignIn, opts.IsMobile, verdict, err)
		return nil, err
	}
	return admission, nil
}

// stamp writes the deciding policies on a session about to be created, and
// holds its end to its session policy's maximum age.
func (s *signInAdmission) stamp(session *model.Session) {
	if s.sessionPolicy != nil {
		session.SessionPolicyId = s.sessionPolicy.Id
		session.AddProp(model.SessionPropSignInClient, s.client)
		signedInAt := sessionpolicy.SignedInAt(session)
		if signedInAt == 0 {
			signedInAt = model.GetMillis()
		}
		session.ExpiresAt = sessionpolicy.CapExpiresAt(s.sessionPolicy, signedInAt, session.ExpiresAt)
	}
	if s.verdict == nil {
		return
	}
	session.AuthPolicyId = s.verdict.PolicyId
	session.AddProp(model.SessionPropSignInIPAddress, s.facts.IPAddress)
	session.AddProp(model.SessionPropSignInClient, s.facts.Client)
	session.AddProp(model.SessionPropSignInBrowser, s.facts.Browser)
	if s.setUpOwed {
		session.AddProp(model.SessionPropMfaSetUpOwed, "true")
	}
	if s.emergency {
		// Session policies and their limits never apply to emergency access.
		session.SessionPolicyId = ""
		session.AddProp(model.SessionPropEmergencyAccess, "true")
		session.ExpiresAt = model.GetMillis() + model.EmergencyAccessSessionHours*time.Hour.Milliseconds()
	}
}

// signInPolicyEvent fills the deciding policy and the report-only results into a
// Sign-in Log row.
func (a *App) signInPolicyEvent(event *model.SignInEvent, user *model.User, signIn *model.SignInRecord, verdict *model.AuthenticationPolicyVerdict) {
	if verdict == nil {
		return
	}
	event.PolicyId = verdict.PolicyId
	for i := range verdict.ReportOnly {
		event.ReportOnly = append(event.ReportOnly, a.reportOnlyEntry(user, signIn, &verdict.ReportOnly[i]))
	}
}

// reportOnlyEntry is what a report-only policy would have done.
func (a *App) reportOnlyEntry(user *model.User, signIn *model.SignInRecord, outcome *model.AuthenticationPolicyOutcome) model.SignInReportOnlyEntry {
	entry := model.SignInReportOnlyEntry{PolicyId: outcome.PolicyId, Result: model.SignInResultSuccess}
	if outcome.Error != "" {
		entry.Result = model.SignInResultError
		return entry
	}
	owed, err := a.signInOwes(user, signIn, outcome)
	switch {
	case err != nil:
		entry.Result = model.SignInResultRefused
		entry.Reason = model.AsAppError(err).Id
	case owed != "":
		entry.Reason = owed
	}
	return entry
}

func (a *App) recordSignInDecisionRefusal(rctx request.CTX, r *http.Request, user *model.User, signIn *model.SignInRecord, isMobile bool, verdict *model.AuthenticationPolicyVerdict, err error) {
	appErr := model.AsAppError(err)
	if appErr.StatusCode == http.StatusServiceUnavailable {
		rctx.Logger().Error("A sign-in was refused because the authentication policies could not decide it", mlog.String("user_id", user.Id), mlog.Err(appErr))
	}
	if signIn == nil {
		return
	}
	event := model.SignInEvent{
		Result:         model.SignInResultRefused,
		Reason:         appErr.Id,
		UserId:         user.Id,
		ProviderId:     signIn.ProviderId,
		MfaMethod:      signIn.MfaMethod,
		CredentialType: signIn.CredentialType,
		IdTokenCheck:   signIn.IdTokenCheck,
	}
	a.signInPolicyEvent(&event, user, signIn, verdict)
	a.RecordSignInEvent(rctx, r, isMobile, event)
}

// accountVerdict is what policies decide about the account's sign-ins on any
// network and client. It is nil when they decide nothing about the account.
func (a *App) accountVerdict(rctx request.CTX, policies []*model.AuthenticationPolicy, user *model.User) (*model.AuthenticationPolicyVerdict, error) {
	subject, err := a.authenticationPolicySubject(rctx, user)
	if err != nil {
		return nil, err
	}
	sim, err := a.Srv().AuthenticationPolicy.Simulate(policies, []model.AuthenticationPolicySimulationUser{{
		Subject:    subject,
		ProviderId: model.SignInProviderOfAccount(user),
	}}, nil, a.Srv().License())
	if err != nil {
		return nil, err
	}
	if len(sim.Users) != 1 {
		return nil, nil
	}
	return sim.Users[0].Verdict, nil
}

// policyCountsAuthenticatorApp reports whether the authentication policy that
// decides the account's sign-ins, on any network and client, can count an
// authenticator app, so the account may set one up whatever the MFA page says.
func (a *App) policyCountsAuthenticatorApp(rctx request.CTX, user *model.User) (bool, error) {
	if !a.MultiAuthPolicyEnabled() || a.Srv().AuthenticationPolicy == nil || user.IsBot {
		return false, nil
	}
	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return false, err
	}
	policies = a.policiesForEvaluation(policies)
	verdict, err := a.accountVerdict(rctx, policies, user)
	if err != nil || verdict == nil {
		return false, err
	}
	if verdict.MfaRequired && slices.Contains(verdict.MfaMethods, model.SignInMfaTOTP) {
		return true, nil
	}
	policy := findPolicy(policies, verdict.PolicyId)
	return policy != nil && mayCountAuthenticatorApp(policy), nil
}

// mayCountAuthenticatorApp reports whether a custom policy requires MFA, or
// has a condition that does, and counts an authenticator app.
func mayCountAuthenticatorApp(p *model.AuthenticationPolicy) bool {
	if p.BuiltIn != "" {
		return false
	}
	asks := p.MfaRequired || slices.ContainsFunc(p.ExtraConditions, func(c model.AuthenticationPolicyCondition) bool {
		return c.Outcome == model.AuthenticationPolicyOutcomeRequireMfa
	})
	return asks && (len(p.MfaMethods) == 0 || slices.Contains(p.MfaMethods, model.SignInMfaTOTP))
}

// mfaSetUpAllowedByPolicy is policyCountsAuthenticatorApp for set-up, where an
// error leaves set-up limited as it is without policies.
func (a *App) mfaSetUpAllowedByPolicy(rctx request.CTX, user *model.User) bool {
	counts, err := a.policyCountsAuthenticatorApp(rctx, user)
	if err != nil {
		rctx.Logger().Warn("Could not check whether the authentication policy counts an authenticator app; set-up stays limited by the MFA page", mlog.String("user_id", user.Id), mlog.Err(err))
		return false
	}
	return counts
}
