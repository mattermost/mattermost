// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"time"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/sessionpolicy"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// effectiveSessionPolicies gives, by ID, the limits that apply under each
// session policy this node enforces.
func (s *Server) effectiveSessionPolicies() (map[string]*model.SessionPolicy, error) {
	if _, err := s.sessionPolicies(); err != nil {
		return nil, err
	}
	return s.authPolicies.effectiveSessionPolicies(s.platform.Config()), nil
}

// effectiveSessionPolicy returns the limits that apply under the session
// policy id. With reload, a policy this node has not seen is read again, as
// for a sign-in just after another node created it.
func (s *Server) effectiveSessionPolicy(id string, reload bool) (*model.SessionPolicy, error) {
	effective, err := s.effectiveSessionPolicies()
	if err != nil {
		return nil, err
	}
	if policy, ok := effective[id]; ok {
		return policy, nil
	}
	if reload {
		if err := s.loadAuthenticationPolicies(); err != nil {
			return nil, errors.Wrap(ErrSessionPolicyUnavailable, err.Error())
		}
		if policy, ok := s.authPolicies.effectiveSessionPolicies(s.platform.Config())[id]; ok {
			return policy, nil
		}
	}
	return nil, errors.Wrapf(ErrSessionPolicyUnavailable, "no session policy %s", id)
}

// builtInSessionPolicy returns the limits of the built-in policy for a single
// sign-on, or of Default. It is nil before the built-in policies are made,
// while Session Lengths still hold their limits.
func (s *Server) builtInSessionPolicy(sso bool) (*model.SessionPolicy, error) {
	builtIn := model.SessionPolicyBuiltInDefault
	if sso {
		builtIn = model.SessionPolicyBuiltInSSO
	}
	effective, err := s.effectiveSessionPolicies()
	if err != nil {
		return nil, err
	}
	for _, policy := range effective {
		if policy.BuiltIn == builtIn {
			return policy, nil
		}
	}
	return nil, nil
}

// resolveSessionPolicy returns the session policy id names, or without one
// the built-in policy for a single sign-on or Default, if made.
func (s *Server) resolveSessionPolicy(id string, sso bool) (*model.SessionPolicy, error) {
	if id != "" {
		return s.effectiveSessionPolicy(id, true)
	}
	return s.builtInSessionPolicy(sso)
}

// admitSessionPolicy gives a sign-in its session policy: the one its
// authentication policy attaches, or the built-in Single sign-on or Default
// policy. A client the policy does not allow refuses the sign-in, and so does
// a policy that cannot be read. Emergency access has none.
func (a *App) admitSessionPolicy(admission *signInAdmission, opts model.LoginOptions) error {
	if !a.MultiAuthPolicyEnabled() || admission.emergency {
		return nil
	}
	id := ""
	if admission.verdict != nil {
		id = admission.verdict.SessionPolicyId
	}
	policy, err := a.Srv().resolveSessionPolicy(id, opts.IsOAuthUser || opts.IsSaml)
	if err != nil {
		return signInUndecided(err)
	}
	if policy == nil {
		return nil
	}
	if policy.LengthHours(admission.client) == 0 {
		return model.NewAppError("admitSessionPolicy", "api.user.login.client_not_allowed.app_error", nil, "client="+admission.client, http.StatusForbidden)
	}
	admission.sessionPolicy = policy
	return nil
}

// sessionLengthHours is how long a session made by the sign-in lasts: its
// session policy's length for its client, or Session Lengths' without one.
func (s *signInAdmission) sessionLengthHours(cfg *model.Config, opts model.LoginOptions) int {
	switch {
	case s.sessionPolicy != nil:
		return s.sessionPolicy.LengthHours(s.client)
	case opts.IsMobile:
		return *cfg.ServiceSettings.SessionLengthMobileInHours
	case opts.IsOAuthUser || opts.IsSaml:
		return *cfg.ServiceSettings.SessionLengthSSOInHours
	default:
		return *cfg.ServiceSettings.SessionLengthWebInHours
	}
}

// sessionPolicyOf returns the limits that apply to a live session, or nil
// when Session Lengths' apply: the flag is off, the session has no session
// policy, or it is emergency access. A session whose policy was deleted takes
// the built-in policy of its sign-in until re-evaluation moves it.
func (a *App) sessionPolicyOf(session *model.Session) *model.SessionPolicy {
	if session == nil || session.SessionPolicyId == "" || !a.MultiAuthPolicyEnabled() || isEmergencyAccessSession(session) {
		return nil
	}
	policy, err := a.Srv().effectiveSessionPolicy(session.SessionPolicyId, false)
	if err == nil {
		return policy
	}
	fallback, fallbackErr := a.Srv().builtInSessionPolicy(session.IsSSOLogin())
	if fallbackErr != nil || fallback == nil {
		a.Log().Error("No session policy can be read for a session; Session Lengths apply to it", mlog.String("session_id", session.Id), mlog.Err(fallbackErr))
		return nil
	}
	a.Log().Warn("A session's session policy is gone; its built-in policy applies", mlog.String("session_id", session.Id), mlog.String("session_policy_id", session.SessionPolicyId))
	return fallback
}

// sessionEndReason says why a live session must end now, or is empty. Under
// a session policy that is its client no longer allowed, its length, its
// maximum age, its idle timeout on web and desktop, or, for an access token,
// tokens not being allowed; otherwise Session Lengths' idle timeout.
func (a *App) sessionEndReason(session *model.Session) string {
	if a.accessTokenNeverChecked(session) {
		return "access token not checked by a session policy"
	}
	policy := a.sessionPolicyOf(session)
	if policy == nil {
		if a.isSessionIdleTimedOut(session) {
			return "idle timeout"
		}
		return ""
	}
	now := model.GetMillis()
	switch {
	case session.IsUserAccessToken():
		if !policy.AllowsAccessTokens() {
			return "access tokens not allowed by the session policy"
		}
	case sessionpolicy.EndsUnder(session, policy, now):
		return "past the session policy's limits"
	case !session.IsMobileApp() && sessionpolicy.IdleTimedOut(session, policy, now):
		return "idle timeout"
	}
	return ""
}

// accessTokenNeverChecked reports whether an access token's session was made
// while the MultiAuthPolicy flag was off, so no session policy decided it. It
// lasts for decades, so it is ended and the token's next use is checked.
func (a *App) accessTokenNeverChecked(session *model.Session) bool {
	if session == nil || !a.MultiAuthPolicyEnabled() || !session.IsUserAccessToken() || session.IsBotUser() || session.SessionPolicyId != "" {
		return false
	}
	policy, err := a.Srv().builtInSessionPolicy(false)
	return err == nil && policy != nil
}

// extendsWithActivity reports whether a session's end moves out with each
// use.
func (a *App) extendsWithActivity(policy *model.SessionPolicy) bool {
	if policy != nil {
		return model.SafeDereference(policy.ExtendWithActivity)
	}
	return *a.Config().ServiceSettings.ExtendSessionLengthWithActivity
}

// setSessionPolicyExpiry gives a live session under a session policy an end
// hours away, from now when the policy extends with activity, and no later
// than its maximum age. It reports whether the session has a session policy.
func (a *App) setSessionPolicyExpiry(session *model.Session, hours int) bool {
	policy := a.sessionPolicyOf(session)
	if policy == nil {
		return false
	}
	from := session.CreateAt
	if from == 0 || a.extendsWithActivity(policy) {
		from = model.GetMillis()
	}
	session.ExpiresAt = sessionpolicy.CapExpiresAt(policy, sessionpolicy.SignedInAt(session), from+int64(hours)*time.Hour.Milliseconds())
	return true
}

// sessionCookieMaxAgeSeconds is how long the browser keeps the session
// cookie: until the session ends under its session policy, or Session
// Lengths' web length. A session already over gets -1, which deletes it.
func (a *App) sessionCookieMaxAgeSeconds(session *model.Session) int {
	if a.sessionPolicyOf(session) != nil {
		if seconds := (session.ExpiresAt - model.GetMillis()) / time.Second.Milliseconds(); seconds > 0 {
			return int(seconds)
		}
		return -1
	}
	return *a.Config().ServiceSettings.SessionLengthWebInHours * 60 * 60
}

// MobileSessionLengthHours is the length a session gets when a mobile device
// is attached to it. It is 0 when the session policy allows no mobile
// sessions.
func (a *App) MobileSessionLengthHours(session *model.Session) int {
	if policy := a.sessionPolicyOf(session); policy != nil {
		return policy.LengthHours(model.SignInClientMobile)
	}
	return *a.Config().ServiceSettings.SessionLengthMobileInHours
}

// accessTokenPolicies finds the policies that decide a person's access
// tokens: the authentication policy for their account's provider, whatever
// the network and client, and its session policy or Default.
func (a *App) accessTokenPolicies(rctx request.CTX, user *model.User) (string, *model.SessionPolicy, error) {
	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return "", nil, err
	}
	authPolicyID, sessionPolicyID := "", ""
	switch {
	case a.Srv().AuthenticationPolicy != nil:
		verdict, verdictErr := a.accountVerdict(rctx, a.policiesForEvaluation(policies), user)
		if verdictErr != nil {
			return "", nil, verdictErr
		}
		if verdict == nil {
			return "", nil, errors.New("the authentication policies decided nothing about the account")
		}
		if !a.isEmergencyAccessPolicy(verdict.PolicyId) {
			authPolicyID, sessionPolicyID = verdict.PolicyId, verdict.SessionPolicyId
		}
	case !onlyDefaultDecides(policies):
		return "", nil, errors.New("no authentication policy evaluator")
	}
	policy, err := a.Srv().resolveSessionPolicy(sessionPolicyID, false)
	return authPolicyID, policy, err
}

// checkAccessTokensAllowed refuses an access token of a person whose session
// policy does not allow them, or whose policy cannot be worked out. Bots are
// not decided by session policies.
func (a *App) checkAccessTokensAllowed(rctx request.CTX, user *model.User, status int) (string, *model.SessionPolicy, error) {
	if !a.MultiAuthPolicyEnabled() || user.IsBot {
		return "", nil, nil
	}
	authPolicyID, policy, err := a.accessTokenPolicies(rctx, user)
	if err != nil {
		return "", nil, model.NewAppError("checkAccessTokensAllowed", "app.user_access_token.session_policy_unavailable.app_error", nil, "", http.StatusServiceUnavailable).Wrap(err)
	}
	if policy == nil {
		return "", nil, nil
	}
	if !policy.AllowsAccessTokens() {
		return "", nil, model.NewAppError("checkAccessTokensAllowed", "app.user_access_token.session_policy.app_error", nil, "session_policy_id="+policy.Id, status)
	}
	return authPolicyID, policy, nil
}

// createSignInSession creates a sign-in session, enforcing the session
// policy's concurrent session limit when one is set. Emergency access sessions
// are never counted or refused.
func (a *App) createSignInSession(rctx request.CTX, r *http.Request, user *model.User, opts model.LoginOptions, admission *signInAdmission, session *model.Session) (*model.Session, error) {
	if !a.MultiAuthPolicyEnabled() || admission.emergency || admission.sessionPolicy == nil || admission.sessionPolicy.ConcurrentSessionLimit() <= 0 {
		created, appErr := a.CreateSession(rctx, session)
		if appErr != nil {
			appErr.StatusCode = http.StatusInternalServerError
			return nil, appErr
		}
		return created, nil
	}

	if user.IsRemote() {
		return nil, model.NewAppError("login", "api.user.login.remote_users.login.error", nil, "", http.StatusUnauthorized)
	}

	limit := admission.sessionPolicy.ConcurrentSessionLimit()
	refuse := admission.sessionPolicy.RefusesNewSignInAtLimit()
	created, ended, err := a.ch.srv.platform.CreateSessionWithinLimit(rctx, session, limit, refuse)
	if err != nil {
		if isStoreErr[*store.ErrLimitExceeded](err) {
			limitErr := model.NewAppError("createSignInSession", "api.user.login.session_limit_reached.app_error", nil, "session_policy_id="+admission.sessionPolicy.Id, http.StatusForbidden)
			a.recordSignInDecisionRefusal(rctx, r, user, opts.SignIn, opts.IsMobile, admission.verdict, limitErr)
			return nil, limitErr
		}
		if isStoreErr[*store.ErrInvalidInput](err) {
			return nil, model.NewAppError("CreateSession", "app.session.save.existing.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		return nil, model.NewAppError("CreateSession", "app.session.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	for _, evicted := range ended {
		a.Srv().Go(func() {
			a.sendMobileWipeSignal(rctx, evicted)
		})
		evictEvent := model.SignInEvent{
			EventType:  model.SignInEventTypeSessionEvicted,
			Result:     model.SignInResultSuccess,
			Reason:     "session_limit_reached",
			UserId:     user.Id,
			SessionId:  evicted.Id,
			ProviderId: evicted.ProviderId,
			MfaMethod:  evicted.MfaMethod,
		}
		if admission.verdict != nil {
			evictEvent.PolicyId = admission.verdict.PolicyId
		}
		a.RecordSignInEvent(rctx, r, opts.IsMobile, evictEvent)
	}

	return created, nil
}
