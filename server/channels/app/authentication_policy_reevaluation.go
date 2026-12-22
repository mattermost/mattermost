// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// Job data of a session re-evaluation. A job names the people whose roles,
// groups, email or attributes changed, or none for a change to the policies,
// which re-evaluates everyone. The session of whoever made the change is
// never ended by it.
const (
	reevaluationUserIDs       = "user_ids"
	reevaluationExemptSession = "exempt_session_id"

	reevaluationUsersPerJob = 100
	reevaluationBatchSize   = 500
)

// What re-evaluating a session does to it.
const (
	reevaluationKeep   = "keep"
	reevaluationUpdate = "update"
	reevaluationEnd    = "end"
)

func (s *Server) sessionReevaluationEnabled() bool {
	return s.platform.MultiAuthPolicyEnabled() && s.AuthenticationPolicy != nil
}

// requestSessionReevaluation asks for the sessions of userIDs, or of everyone
// when it is empty, to be re-evaluated in the background. The change that
// asks for it is already saved, so a job that cannot be created is logged
// and the sessions are re-evaluated at the next change or sign-in. Requests
// for people are gathered for a moment, so a sync that changes many people
// makes few jobs.
func (a *App) requestSessionReevaluation(rctx request.CTX, userIDs []string) {
	srv := a.Srv()
	if !srv.sessionReevaluationEnabled() || srv.Jobs == nil {
		return
	}
	exempt := ""
	if session := rctx.Session(); session != nil {
		exempt = session.Id
	}
	if len(userIDs) == 0 {
		srv.createSessionReevaluationJob(map[string]string{}, exempt)
		return
	}
	srv.sessionReevaluations.add(exempt, userIDs, srv.flushSessionReevaluations)
}

func (s *Server) flushSessionReevaluations() {
	for exempt, userIDs := range s.sessionReevaluations.take() {
		for chunk := range slices.Chunk(userIDs, reevaluationUsersPerJob) {
			s.createSessionReevaluationJob(map[string]string{reevaluationUserIDs: strings.Join(chunk, ",")}, exempt)
		}
	}
}

func (s *Server) createSessionReevaluationJob(data map[string]string, exempt string) {
	if exempt != "" {
		data[reevaluationExemptSession] = exempt
	}
	if _, appErr := s.Jobs.CreateJob(request.EmptyContext(s.Log()), model.JobTypeAuthSessionReevaluation, data); appErr != nil {
		s.Log().Error("Failed to ask for sessions to be re-evaluated against the authentication policies", mlog.Err(appErr))
	}
}

// reevaluationQueue gathers the people whose sessions to re-evaluate, by the
// session exempt from it, until the next flush.
type reevaluationQueue struct {
	mu      sync.Mutex
	pending map[string]map[string]struct{}
	timer   *time.Timer
	stopped bool
	delay   time.Duration
}

const reevaluationGatherDelay = time.Second

func (q *reevaluationQueue) add(exempt string, userIDs []string, flush func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return
	}
	if q.pending == nil {
		q.pending = map[string]map[string]struct{}{}
	}
	if q.pending[exempt] == nil {
		q.pending[exempt] = map[string]struct{}{}
	}
	for _, id := range userIDs {
		q.pending[exempt][id] = struct{}{}
	}
	if q.timer == nil {
		delay := q.delay
		if delay == 0 {
			delay = reevaluationGatherDelay
		}
		q.timer = time.AfterFunc(delay, flush)
	}
}

func (q *reevaluationQueue) take() map[string][]string {
	q.mu.Lock()
	defer q.mu.Unlock()
	pending := q.pending
	q.pending = nil
	q.timer = nil
	if q.stopped {
		return nil
	}
	userIDs := make(map[string][]string, len(pending))
	for exempt, ids := range pending {
		userIDs[exempt] = slices.Sorted(maps.Keys(ids))
	}
	return userIDs
}

// stop drops what is still gathered; those sessions are re-evaluated at the
// next change or sign-in.
func (q *reevaluationQueue) stop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.stopped = true
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	q.pending = nil
}

// requestUserSessionReevaluation re-evaluates one person's sessions after a
// change to what a policy's "who" reads about them.
func (a *App) requestUserSessionReevaluation(rctx request.CTX, userID string) {
	if userID == "" {
		return
	}
	a.requestSessionReevaluation(rctx, []string{userID})
}

type sessionReevaluation struct {
	action          string
	reason          string
	authPolicyID    string
	sessionPolicyID string
	dropSetUpOwed   bool
}

// ReevaluateAuthenticationSessions applies the authentication policies as
// they are now to the live sessions they decided. A session that is now
// refused, or falls short of MFA its policy requires, is ended; one that
// meets a different policy is moved to it. An access token's session whose
// person now gets other policies is ended, so its next use is checked again.
// Sessions without a sign-in record, emergency access, bot and OAuth sessions
// and the exempt session are left alone, and so is any session that cannot be
// evaluated.
func (a *App) ReevaluateAuthenticationSessions(rctx request.CTX, data model.StringMap) error {
	if !a.Srv().sessionReevaluationEnabled() {
		return nil
	}
	// The job can run on a node that has not yet heard of the change.
	if err := a.Srv().loadAuthSettingsOverlay(); err != nil {
		return err
	}
	if err := a.Srv().loadAuthenticationPolicies(); err != nil {
		return err
	}
	a.invalidateAttributeViewCache()
	a.refreshAttributeViewIfStale(rctx)
	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return err
	}
	var userIDs []string
	if ids := data[reevaluationUserIDs]; ids != "" {
		userIDs = strings.Split(ids, ",")
	}
	exempt := data[reevaluationExemptSession]

	var evaluated, ended, updated, failed int
	users := map[string]*model.User{}
	afterID := ""
	for {
		sessions, storeErr := a.Srv().Store().Session().GetForReevaluation(afterID, userIDs, model.GetMillis(), reevaluationBatchSize)
		if storeErr != nil {
			return storeErr
		}
		for _, session := range sessions {
			afterID = session.Id
			if session.Id == exempt || !reevaluated(session) {
				continue
			}
			user, ok := users[session.UserId]
			if !ok {
				user, storeErr = a.Srv().Store().User().Get(rctx, session.UserId)
				if storeErr != nil && !isStoreErr[*store.ErrNotFound](storeErr) {
					return storeErr
				}
				users[session.UserId] = user
			}
			if user == nil || user.DeleteAt != 0 {
				continue
			}
			evaluated++
			outcome, evalErr := a.reevaluateSession(rctx, policies, session, user)
			if evalErr != nil {
				failed++
				rctx.Logger().Warn("Could not re-evaluate a session; it is left as it is", mlog.String("user_id", session.UserId), mlog.String("session_id", session.Id), mlog.Err(evalErr))
				continue
			}
			switch outcome.action {
			case reevaluationEnd:
				if appErr := a.RevokeSession(rctx, session); appErr != nil {
					failed++
					rctx.Logger().Error("Failed to end a session its authentication policy no longer allows", mlog.String("user_id", session.UserId), mlog.String("session_id", session.Id), mlog.Err(appErr))
					continue
				}
				ended++
				rctx.Logger().Info("Ended a session its authentication policy no longer allows",
					mlog.String("user_id", session.UserId), mlog.String("session_id", session.Id),
					mlog.String("policy_id", outcome.authPolicyID), mlog.String("reason", outcome.reason))
			case reevaluationUpdate:
				if updateErr := a.updateReevaluatedSession(session, outcome); updateErr != nil {
					failed++
					rctx.Logger().Error("Failed to move a session to the policies that now decide it", mlog.String("user_id", session.UserId), mlog.String("session_id", session.Id), mlog.Err(updateErr))
					continue
				}
				updated++
			}
		}
		if len(sessions) < reevaluationBatchSize {
			break
		}
	}
	rctx.Logger().Info("Re-evaluated sessions against the authentication policies",
		mlog.Int("evaluated", evaluated), mlog.Int("ended", ended), mlog.Int("updated", updated), mlog.Int("failed", failed))
	if failed > 0 {
		return fmt.Errorf("%d sessions could not be re-evaluated", failed)
	}
	return nil
}

// reevaluated reports whether re-evaluation can change the session. OAuth and
// bot sessions record no MFA; emergency access is decided at its own sign-in
// and lasts an hour. An access token's session is re-evaluated once a session
// policy decides it.
func reevaluated(session *model.Session) bool {
	if session.IsUserAccessToken() {
		return session.SessionPolicyId != "" && !session.IsBotUser()
	}
	return session.HasSignInRecord() && session.AuthPolicyId != "" &&
		!session.IsOAuth && !session.IsBotUser() &&
		!isEmergencyAccessSession(session)
}

// reevaluateSession decides what the policies as they are now do to a
// session. A session Default decides keeps today's request-time MFA check,
// so enforcing MFA on the MFA page restricts it rather than ending it.
func (a *App) reevaluateSession(rctx request.CTX, policies []*model.AuthenticationPolicy, session *model.Session, user *model.User) (*sessionReevaluation, error) {
	if session.IsUserAccessToken() {
		return a.reevaluateAccessTokenSession(rctx, session, user)
	}
	record := session.SignInRecord()
	provider := signInPolicyProvider(user, &record)
	if provider == "" {
		return &sessionReevaluation{action: reevaluationKeep}, nil
	}
	subject, err := a.authenticationPolicySubject(rctx, user)
	if err != nil {
		return nil, err
	}
	verdict, err := a.Srv().AuthenticationPolicy.Evaluate(a.policiesForEvaluation(policies), model.AuthenticationPolicyRequest{
		Subject: subject,
		SignIn: model.AuthenticationPolicySignIn{
			ProviderId: provider,
			IPAddress:  session.Props[model.SessionPropSignInIPAddress],
			Client:     session.Props[model.SessionPropSignInClient],
			Browser:    session.Props[model.SessionPropSignInBrowser],
		},
	}, a.Srv().License())
	if err != nil {
		return nil, err
	}
	outcome := &verdict.AuthenticationPolicyOutcome
	if policies[0].Id == outcome.PolicyId && policies[0].BuiltIn == model.AuthenticationPolicyBuiltInEmergencyAccess {
		// A named emergency account's policy applies at its next sign-in.
		return &sessionReevaluation{action: reevaluationKeep}, nil
	}
	if outcome.Refusal != "" {
		return &sessionReevaluation{action: reevaluationEnd, reason: outcome.Refusal, authPolicyID: outcome.PolicyId}, nil
	}

	setUpOwed := session.Props[model.SessionPropMfaSetUpOwed] == "true"
	byDefault := policies[len(policies)-1].Id == outcome.PolicyId
	if !byDefault && outcome.MfaRequired && !slices.Contains(outcome.MfaMethods, record.MfaMethod) {
		stillSettingUp := setUpOwed && slices.Contains(outcome.MfaMethods, model.SignInMfaTOTP) &&
			(user.MfaActive || outcome.IfNoMethod != model.AuthenticationPolicyIfNoMethodRefuse)
		if !stillSettingUp {
			return &sessionReevaluation{action: reevaluationEnd, reason: model.AuthenticationPolicyRefusalMfaMethodMissing, authPolicyID: outcome.PolicyId}, nil
		}
	}

	sessionPolicyID := outcome.SessionPolicyId
	if sessionPolicyID == "" {
		builtIn, builtInErr := a.Srv().builtInSessionPolicy(session.IsSSOLogin())
		if builtInErr != nil {
			return nil, builtInErr
		}
		if builtIn != nil {
			sessionPolicyID = builtIn.Id
		}
	}
	result := &sessionReevaluation{
		action:          reevaluationKeep,
		authPolicyID:    outcome.PolicyId,
		sessionPolicyID: sessionPolicyID,
		dropSetUpOwed:   setUpOwed && (byDefault || !outcome.MfaRequired),
	}
	if result.authPolicyID != session.AuthPolicyId || result.sessionPolicyID != session.SessionPolicyId || result.dropSetUpOwed {
		result.action = reevaluationUpdate
	}
	return result, nil
}

// reevaluateAccessTokenSession ends the session of an access token whose
// person is now decided by other policies, so its next use is checked again.
func (a *App) reevaluateAccessTokenSession(rctx request.CTX, session *model.Session, user *model.User) (*sessionReevaluation, error) {
	authPolicyID, sessionPolicy, err := a.accessTokenPolicies(rctx, user)
	if err != nil {
		return nil, err
	}
	if sessionPolicy == nil || authPolicyID != session.AuthPolicyId || sessionPolicy.Id != session.SessionPolicyId {
		return &sessionReevaluation{action: reevaluationEnd, reason: "access token policies changed", authPolicyID: authPolicyID}, nil
	}
	return &sessionReevaluation{action: reevaluationKeep}, nil
}

func (a *App) updateReevaluatedSession(session *model.Session, outcome *sessionReevaluation) error {
	if err := a.Srv().Store().Session().UpdateAuthPolicies(session.Id, outcome.authPolicyID, outcome.sessionPolicyID); err != nil {
		return err
	}
	if outcome.dropSetUpOwed {
		delete(session.Props, model.SessionPropMfaSetUpOwed)
		if err := a.Srv().Store().Session().UpdateProps(session); err != nil {
			return err
		}
	}
	a.ClearSessionCacheForUser(session.UserId)
	return nil
}

// cpaValueChanged audits a change to a person's attributes, which a policy's
// "who" can read, and re-evaluates the sessions it can affect.
func (a *App) cpaValueChanged(rctx request.CTX, e properties.ValueAuditEvent) {
	a.auditCPAValueChange(rctx, e)
	switch {
	case e.Action == properties.ValueAuditActionBoundsRefused:
	case e.Action == properties.ValueAuditActionDeleteForField:
		a.requestSessionReevaluation(rctx, nil)
	case e.TargetType == model.PropertyFieldObjectTypeUser && e.TargetID != "":
		a.requestUserSessionReevaluation(rctx, e.TargetID)
	}
}
