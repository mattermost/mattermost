// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

const pendingSignInCleanupBatchSize = 1000

// Wrong authenticator codes on a pending sign-in slow the account down across
// all its pending sign-ins, not only per pending sign-in: starting a new
// single sign-on sign-in must not buy five fresh guesses. The account is
// never locked out; attempts just take longer, by more each time, for as
// long as the failures keep coming. Each node keeps its own count.
const (
	pendingCodeFailureWindow = 15 * time.Minute
	pendingCodeSlowDelay     = 5 * time.Second
	pendingCodeMaxDelay      = time.Minute
)

type pendingCodeAttempts struct {
	mu       sync.Mutex
	failures map[string]pendingCodeFailures
	now      func() int64
	sleep    func(time.Duration)
}

type pendingCodeFailures struct {
	count int
	since int64
}

func (l *pendingCodeAttempts) millis() int64 {
	if l.now != nil {
		return l.now()
	}
	return model.GetMillis()
}

// wait holds an attempt back by the delay the account's failures have earned.
func (l *pendingCodeAttempts) wait(userID string) {
	l.mu.Lock()
	f, ok := l.failures[userID]
	l.mu.Unlock()
	if !ok || l.millis()-f.since >= pendingCodeFailureWindow.Milliseconds() {
		return
	}
	if f.count <= model.PendingSignInMaxAttempts {
		return
	}
	delay := min(time.Duration(f.count-model.PendingSignInMaxAttempts)*pendingCodeSlowDelay, pendingCodeMaxDelay)
	sleep := l.sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	sleep(delay)
}

// recordFailure counts one more wrong code against the account.
func (l *pendingCodeAttempts) recordFailure(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	f, ok := l.failures[userID]
	if !ok || now-f.since >= pendingCodeFailureWindow.Milliseconds() {
		f = pendingCodeFailures{since: now}
	}
	f.count++
	if l.failures == nil {
		l.failures = map[string]pendingCodeFailures{}
	}
	l.failures[userID] = f
}

// clear forgets the account's failures after a code checked out.
func (l *pendingCodeAttempts) clear(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, userID)
}

// SecondStepPolicy says what a sign-in that passed its first step still owes
// before a session may be created: a model.PendingSignInPurpose* value, or
// empty for nothing.
type SecondStepPolicy func(rctx request.CTX, user *model.User, signIn *model.SignInRecord) (string, error)

// SetSecondStepPolicy replaces what decides the second step. Unset, the
// authentication policies decide it.
func (s *Server) SetSecondStepPolicy(policy SecondStepPolicy) {
	if policy == nil {
		s.secondStepPolicy.Store(nil)
		return
	}
	s.secondStepPolicy.Store(&policy)
}

// SecondStepOwed says what a single sign-on sign-in from client still owes,
// before any desktop token, mobile redirect or session exists. A sign-in its
// authentication policy refuses is refused here. With the MultiAuthPolicy
// flag off nothing is ever owed, so every sign-in completes as before.
func (a *App) SecondStepOwed(rctx request.CTX, user *model.User, signIn *model.SignInRecord, client string) (string, error) {
	if !a.MultiAuthPolicyEnabled() {
		return "", nil
	}
	var purpose string
	var err error
	if policy := a.Srv().secondStepPolicy.Load(); policy != nil {
		purpose, err = (*policy)(rctx, user, signIn)
	} else {
		purpose, err = a.secondStepOfPolicies(rctx, user, signIn, client)
	}
	if err != nil {
		return "", err
	}
	if purpose != "" && !model.IsPendingSignInPurpose(purpose) {
		return "", model.NewAppError("SecondStepOwed", "app.pending_sign_in.purpose.app_error", nil, "purpose="+purpose, http.StatusInternalServerError)
	}
	return purpose, nil
}

func (a *App) secondStepOfPolicies(rctx request.CTX, user *model.User, signIn *model.SignInRecord, client string) (string, error) {
	isMobile := client == model.SignInClientMobile
	verdict, err := a.decideSignIn(rctx, user, signIn, client)
	if err != nil {
		a.recordSignInDecisionRefusal(rctx, nil, user, signIn, isMobile, nil, err)
		return "", err
	}
	if verdict == nil {
		return "", nil
	}
	purpose, err := a.signInOwes(user, signIn, &verdict.AuthenticationPolicyOutcome)
	if err != nil {
		a.recordSignInDecisionRefusal(rctx, nil, user, signIn, isMobile, verdict, err)
		return "", err
	}
	return purpose, nil
}

// newSignInToken returns size random bytes as a URL-safe token.
func newSignInToken(size int) (string, error) {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// StartPendingSignIn holds a sign-in that owes a second step and returns the
// raw token for the browser's cookie. clientToken is the desktop app's token
// when the desktop app started the sign-in.
func (a *App) StartPendingSignIn(rctx request.CTX, user *model.User, signIn *model.SignInRecord, purpose string, resume model.PendingSignInResume, clientToken string) (string, error) {
	if !a.MultiAuthPolicyEnabled() {
		return "", model.NewAppError("StartPendingSignIn", "app.pending_sign_in.disabled.app_error", nil, "", http.StatusNotFound)
	}
	if signIn == nil {
		return "", model.NewAppError("StartPendingSignIn", "app.pending_sign_in.save.app_error", nil, "no sign-in record", http.StatusInternalServerError)
	}

	token, err := newSignInToken(model.PendingSignInTokenBytes)
	if err != nil {
		return "", model.NewAppError("StartPendingSignIn", "app.pending_sign_in.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	record := *signIn
	record.SignedInAt = 0
	now := model.GetMillis()
	pending := &model.PendingSignIn{
		Id:           model.PendingSignInDigest(token),
		UserId:       user.Id,
		SignInRecord: record,
		Purpose:      purpose,
		Resume:       resume,
		CreateAt:     now,
		ExpiresAt:    now + model.PendingSignInLifetime.Milliseconds(),
	}
	if resume.Flow == model.PendingSignInFlowDesktop {
		pending.Binding = model.PendingSignInDigest(clientToken)
	}
	if err := a.Srv().Store().PendingSignIn().Save(pending); err != nil {
		if _, ok := errors.AsType[*model.AppError](err); ok {
			return "", err
		}
		return "", model.NewAppError("StartPendingSignIn", "app.pending_sign_in.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return token, nil
}

func invalidPendingSignIn(where string) error {
	return model.NewAppError(where, "app.pending_sign_in.invalid.app_error", nil, "", http.StatusUnauthorized)
}

// getPendingSignIn reads the pending sign-in for a raw token and checks the
// desktop client token it is bound to. A wrong client token counts as an
// attempt.
func (a *App) getPendingSignIn(where, token, clientToken string, checkBinding bool) (*model.PendingSignIn, error) {
	if !a.MultiAuthPolicyEnabled() {
		return nil, model.NewAppError(where, "app.pending_sign_in.disabled.app_error", nil, "", http.StatusNotFound)
	}
	if token == "" {
		return nil, invalidPendingSignIn(where)
	}
	pending, err := a.Srv().Store().PendingSignIn().Get(model.PendingSignInDigest(token), model.GetMillis())
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, invalidPendingSignIn(where)
		}
		return nil, model.NewAppError(where, "app.pending_sign_in.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if pending.Attempts >= model.PendingSignInMaxAttempts {
		return nil, invalidPendingSignIn(where)
	}
	if checkBinding && pending.Binding != "" &&
		subtle.ConstantTimeCompare([]byte(pending.Binding), []byte(model.PendingSignInDigest(clientToken))) != 1 {
		if _, err := a.Srv().Store().PendingSignIn().CountAttempt(pending.Id, model.PendingSignInMaxAttempts); err != nil {
			return nil, model.NewAppError(where, "app.pending_sign_in.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		return nil, invalidPendingSignIn(where)
	}
	return pending, nil
}

// GetPendingSignInStatus is what the second-step page shows.
func (a *App) GetPendingSignInStatus(token string) (*model.PendingSignInStatus, error) {
	pending, err := a.getPendingSignIn("GetPendingSignInStatus", token, "", false)
	if err != nil {
		return nil, err
	}
	return pending.Status(), nil
}

// pendingSignInUser is the account of a pending sign-in as it is now. One
// that was disabled meanwhile ends the pending sign-in.
func (a *App) pendingSignInUser(rctx request.CTX, where string, pending *model.PendingSignIn) (*model.User, error) {
	user, err := a.Srv().Store().User().Get(RequestContextWithMaster(rctx), pending.UserId)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			return nil, model.NewAppError(where, "app.pending_sign_in.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		user = nil
	}
	if user == nil || checkUserNotDisabled(user) != nil || user.IsBot {
		if _, err := a.Srv().Store().PendingSignIn().Consume(pending.Id, model.GetMillis()); err != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
				rctx.Logger().Warn("Could not remove the pending sign-in of a disabled account", mlog.Err(err))
			}
		}
		return nil, invalidPendingSignIn(where)
	}
	return user, nil
}

// GeneratePendingSignInMfaSecret starts the set-up of an authenticator app
// for a pending sign-in whose account has no method that counts.
func (a *App) GeneratePendingSignInMfaSecret(rctx request.CTX, token, clientToken string) (*model.MfaSecret, error) {
	const where = "GeneratePendingSignInMfaSecret"
	pending, err := a.getPendingSignIn(where, token, clientToken, true)
	if err != nil {
		return nil, err
	}
	if pending.Purpose != model.PendingSignInPurposeSetup {
		return nil, model.NewAppError(where, "app.pending_sign_in.not_setup.app_error", nil, "", http.StatusBadRequest)
	}
	user, err := a.pendingSignInUser(rctx, where, pending)
	if err != nil {
		return nil, err
	}
	if user.MfaActive {
		return nil, model.NewAppError(where, "app.pending_sign_in.not_setup.app_error", nil, "", http.StatusBadRequest)
	}
	secret, err := a.ch.srv.userService.GenerateMfaSecret(user)
	if err != nil {
		return nil, model.NewAppError(where, "mfa.generate_qr_code.create_code.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return secret, nil
}

// isTOTPCodeFormat reports whether code can be an authenticator app code, so
// that a typing mistake counts as a wrong code rather than an error.
func isTOTPCodeFormat(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// checkPendingSignInCode checks the authenticator app code against the
// account's secret, whatever the global MFA switch says: a second step that is
// owed is never skipped.
func (a *App) checkPendingSignInCode(rctx request.CTX, r *http.Request, where string, pending *model.PendingSignIn, user *model.User, code string) error {
	if user.MfaSecret == "" || (pending.Purpose == model.PendingSignInPurposeSecondStep && !user.MfaActive) {
		return model.NewAppError(where, "app.pending_sign_in.no_method.app_error", nil, "", http.StatusBadRequest)
	}

	// Wrong codes made the account wait before, across every pending sign-in
	// it has, so a fresh single sign-on sign-in buys no quick guesses.
	a.Srv().pendingCodeAttempts.wait(user.Id)

	// The attempt is counted before the code is checked, so that codes sent
	// together cannot pass the limit.
	claimed, err := a.Srv().Store().PendingSignIn().CountAttempt(pending.Id, model.PendingSignInMaxAttempts)
	if err != nil {
		return model.NewAppError(where, "app.pending_sign_in.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if !claimed {
		return invalidPendingSignIn(where)
	}

	code = strings.TrimSpace(code)
	ok := false
	if isTOTPCodeFormat(code) {
		ok, err = mfa.New(a.Srv().Store().User()).ValidateToken(user, code)
		if err != nil {
			return model.NewAppError(where, "mfa.validate_token.authenticate.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}
	if ok {
		a.Srv().pendingCodeAttempts.clear(user.Id)
		return nil
	}

	a.Srv().pendingCodeAttempts.recordFailure(user.Id)
	record := pending.SignInRecord
	a.RecordSignInRefusal(rctx, r, SignInRefusal{
		Reason:   "api.user.check_user_mfa.bad_code.app_error",
		User:     user,
		SignIn:   &record,
		IsMobile: pending.Resume.IsMobile,
	})
	return model.NewAppError(where, "api.user.check_user_mfa.bad_code.app_error", nil, "", http.StatusUnauthorized)
}

// CompletePendingSignIn checks the second step, consumes the pending sign-in
// and finishes the sign-in as the first step would have: a desktop token, a
// mobile redirect or a web session. Only then is a session created.
func (a *App) CompletePendingSignIn(rctx request.CTX, w http.ResponseWriter, r *http.Request, token string, completion *model.PendingSignInCompletion) (*model.PendingSignInResult, error) {
	const where = "CompletePendingSignIn"
	pending, err := a.getPendingSignIn(where, token, completion.ClientToken, true)
	if err != nil {
		return nil, err
	}
	user, err := a.pendingSignInUser(rctx, where, pending)
	if err != nil {
		return nil, err
	}
	if err = a.checkPendingSignInCode(rctx, r, where, pending, user, completion.Code); err != nil {
		return nil, err
	}

	consumed, err := a.Srv().Store().PendingSignIn().Consume(pending.Id, model.GetMillis())
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, invalidPendingSignIn(where)
		}
		return nil, model.NewAppError(where, "app.pending_sign_in.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if consumed.Purpose == model.PendingSignInPurposeSetup && !user.MfaActive {
		if err = a.Srv().Store().User().UpdateMfaActive(user.Id, true); err != nil {
			return nil, model.NewAppError(where, "mfa.activate.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		a.InvalidateCacheForUser(user.Id)
		user.MfaActive = true
	}

	record := consumed.SignInRecord
	record.MfaMethod = model.SignInMfaTOTP
	result, err := a.resumePendingSignIn(rctx, w, r, user, &record, consumed.Resume, completion.ClientToken)
	if err != nil {
		return nil, err
	}
	result.UserId = user.Id
	return result, nil
}

func (a *App) resumePendingSignIn(rctx request.CTX, w http.ResponseWriter, r *http.Request, user *model.User, signIn *model.SignInRecord, resume model.PendingSignInResume, clientToken string) (*model.PendingSignInResult, error) {
	switch resume.Flow {
	case model.PendingSignInFlowDesktop:
		serverToken, appErr := a.GenerateAndSaveDesktopToken(time.Now().Unix(), user, signIn)
		if appErr != nil {
			return nil, appErr
		}
		query := map[string]string{"client_token": clientToken, "server_token": *serverToken}
		if resume.DesktopRedirectTo != "" {
			query["redirect_to"] = resume.DesktopRedirectTo
		}
		if resume.IsDesktopDev {
			query["isDesktopDev"] = "true"
		}
		return &model.PendingSignInResult{RedirectURL: utils.AppendQueryParamsToURL(resume.RedirectURL, query)}, nil

	case model.PendingSignInFlowMobileCode:
		extraProps := map[string]string{
			"user_id":               user.Id,
			"state":                 resume.State,
			"code_challenge":        resume.CodeChallenge,
			"code_challenge_method": resume.CodeChallengeMethod,
		}
		if rec := a.EncodeHandoffSignInRecord(signIn); rec != "" {
			extraProps[HandoffSignInRecordKey] = rec
		}
		code, appErr := a.CreateSamlRelayToken(model.TokenTypeSSOCodeExchange, model.MapToJSON(extraProps))
		if appErr != nil {
			return nil, appErr
		}
		return &model.PendingSignInResult{RedirectURL: utils.AppendQueryParamsToURL(resume.RedirectURL, map[string]string{
			"login_code": code.Token,
			"srv":        a.GetSiteURL(),
		})}, nil
	}

	session, appErr := a.DoLogin(rctx, w, r, user, model.LoginOptions{
		IsMobile:    resume.IsMobile,
		IsSaml:      resume.IsSaml,
		IsOAuthUser: resume.IsOAuthUser,
		SignIn:      signIn,
	})
	if appErr != nil {
		return nil, appErr
	}

	if resume.Flow == model.PendingSignInFlowMobile {
		return &model.PendingSignInResult{RedirectURL: utils.AppendQueryParamsToURL(resume.RedirectURL, map[string]string{
			model.SessionCookieToken: session.Token,
			model.SessionCookieCsrf:  session.GetCSRF(),
			"srv":                    a.GetSiteURL(),
		})}, nil
	}

	a.AttachSessionCookies(rctx.WithSession(session), w, r)
	return &model.PendingSignInResult{RedirectURL: resume.RedirectURL}, nil
}

// PendingSignInCookie is the cookie that carries a pending sign-in's raw
// token, valid on the server's own path for as long as the pending sign-in.
func (a *App) PendingSignInCookie(r *http.Request, token string) *http.Cookie {
	subpath, _ := utils.GetSubpathFromConfig(a.Config())
	maxAge := int(model.PendingSignInLifetime.Seconds())
	if token == "" {
		maxAge = -1
	}
	return &http.Cookie{
		Name:     model.PendingSignInCookie,
		Value:    token,
		Path:     subpath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   GetProtocol(r) == "https",
		SameSite: http.SameSiteLaxMode,
	}
}

func doPendingSignInCleanup(s *Server) {
	if _, err := s.Store().PendingSignIn().DeleteExpired(model.GetMillis(), pendingSignInCleanupBatchSize); err != nil {
		mlog.Warn("Error while cleaning up pending sign-ins", mlog.Err(err))
	}
}
