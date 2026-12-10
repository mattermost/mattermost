// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"time"

	"github.com/avct/uasurfer"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

// Refusals from one address for one reason within this window share a row.
const signInRefusalCollapseWindow = time.Hour

// RecordSignInEvent writes a row of the Sign-in Log while the MultiAuthPolicy
// flag is on. It never fails the sign-in: a row that cannot be written goes to
// the audit log instead. The request, or without one the request context,
// supplies the client, user agent and network address.
func (a *App) RecordSignInEvent(rctx request.CTX, r *http.Request, isMobile bool, event model.SignInEvent) {
	if !a.MultiAuthPolicyEnabled() {
		return
	}
	if event.EventType == "" {
		event.EventType = model.SignInEventTypeSignIn
	}
	if r != nil {
		event.UserAgent = r.UserAgent()
		event.IpAddress = utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	} else {
		event.UserAgent = rctx.UserAgent()
		event.IpAddress = rctx.IPAddress()
	}
	event.ClientType = SignInClientOfUserAgent(event.UserAgent, isMobile)
	event.PreSave()

	if event.Result == model.SignInResultRefused && event.IpAddress != "" {
		since := event.CreateAt - signInRefusalCollapseWindow.Milliseconds()
		counted, err := a.Srv().Store().SignInEvent().CountRepeat(event.IpAddress, event.Reason, since, event.CreateAt)
		if err != nil {
			a.auditUnwrittenSignInEvent(rctx, &event, err)
			return
		}
		if counted {
			return
		}
	}

	if _, err := a.Srv().Store().SignInEvent().Save(&event); err != nil {
		a.auditUnwrittenSignInEvent(rctx, &event, err)
	}
}

func (a *App) auditUnwrittenSignInEvent(rctx request.CTX, event *model.SignInEvent, err error) {
	rctx.Logger().Warn("Failed to write a Sign-in Log row; it goes to the audit log instead", mlog.String("user_id", event.UserId), mlog.Err(err))
	status := model.AuditStatusSuccess
	if event.Result != model.SignInResultSuccess {
		status = model.AuditStatusFail
	}
	rec := a.MakeAuditRecord(rctx, model.AuditEventSignInEvent, status)
	rec.AddEventResultState(event)
	a.LogAuditRec(rctx, rec, nil)
}

// SignInRefusal is what is known about a refused sign-in.
type SignInRefusal struct {
	// Reason is the error id the server refused with, before any masking.
	Reason string
	// User is the account, once the server found it.
	User *model.User
	// Id and LoginId are what the person typed, used only to find the
	// account. They are never stored, since people type passwords there.
	Id, LoginId string
	// SignIn is set once the credentials were verified.
	SignIn *model.SignInRecord
	// ProviderId and CredentialType are what was tried, when SignIn is not
	// set. A password's provider follows from the account once it is found.
	ProviderId     string
	CredentialType string
	IsMobile       bool
}

// RecordSignInRefusal writes the Sign-in Log row of a refused sign-in. An
// account that cannot be found is the unknown-account sentinel.
func (a *App) RecordSignInRefusal(rctx request.CTX, r *http.Request, refusal SignInRefusal) {
	if !a.MultiAuthPolicyEnabled() {
		return
	}
	user := refusal.User
	if user == nil {
		user = a.signInRefusalAccount(rctx, refusal.Id, refusal.LoginId)
	}
	event := model.SignInEvent{
		Result:         model.SignInResultRefused,
		Reason:         refusal.Reason,
		UserId:         model.SignInEventUnknownAccount,
		ProviderId:     refusal.ProviderId,
		CredentialType: refusal.CredentialType,
	}
	if user != nil {
		event.UserId = user.Id
	}
	switch {
	case refusal.SignIn != nil:
		event.ProviderId = refusal.SignIn.ProviderId
		event.CredentialType = refusal.SignIn.CredentialType
		event.MfaMethod = refusal.SignIn.MfaMethod
		event.IdTokenCheck = refusal.SignIn.IdTokenCheck
	case refusal.CredentialType == model.SignInCredentialPassword && user != nil:
		event.ProviderId = passwordSignInProvider(user)
	}
	a.RecordSignInEvent(rctx, r, refusal.IsMobile, event)
}

// signInRefusalAccount looks the account up in the database only, so a
// refusal costs no extra AD/LDAP query.
func (a *App) signInRefusalAccount(rctx request.CTX, id, loginId string) *model.User {
	var user *model.User
	var err error
	switch {
	case id != "":
		if !model.IsValidId(id) {
			return nil
		}
		user, err = a.Srv().Store().User().Get(rctx, id)
	case loginId != "":
		user, err = a.Srv().Store().User().GetForLogin(loginId, true, true)
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	return user
}

func signInClientType(r *http.Request, isMobile bool) string {
	return SignInClientOfUserAgent(r.UserAgent(), isMobile)
}

// SignInClientOfUserAgent is the SignInClient* value of a request's user agent.
func SignInClientOfUserAgent(ua string, isMobile bool) string {
	if isMobile {
		return model.SignInClientMobile
	}
	if getBrowserName(uasurfer.Parse(ua), ua) == "Desktop App" {
		return model.SignInClientDesktop
	}
	return model.SignInClientWeb
}

// GetSignInEvents returns rows of the Sign-in Log matching filter.
func (a *App) GetSignInEvents(filter *model.SignInEventFilter) ([]*model.SignInEvent, error) {
	if err := a.checkAuthPoliciesEnabled("GetSignInEvents"); err != nil {
		return nil, err
	}
	events, err := a.Srv().Store().SignInEvent().Search(filter)
	if err != nil {
		return nil, model.NewAppError("GetSignInEvents", "app.sign_in_event.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return events, nil
}

// GetOIDCIDTokenWarnings returns the recorded ID-token check warning counts
// for the given OAuth/OIDC service (defaults to OpenID Connect).
func (a *App) GetOIDCIDTokenWarnings(service string) (*model.IdTokenCheckStats, error) {
	if err := a.checkAuthPoliciesEnabled("GetOIDCIDTokenWarnings"); err != nil {
		return nil, err
	}
	if service == "" {
		service = model.ServiceOpenid
	}
	stats, err := a.GetIdTokenCheckStats(service)
	if err != nil {
		return nil, model.NewAppError("GetOIDCIDTokenWarnings", "app.sign_in_event.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return stats, nil
}
