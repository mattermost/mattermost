// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/channels/web"
)

// InitPasskey registers the passkey endpoints. Those that register, rename or delete a passkey, log a
// user in, revoke passkey sessions or export user data make their audit record before any check, so
// a refused request is logged as a failure too. Reads, ceremony begins, ticket issue and the "I
// already have a passkey" check change no passkey and start no session, so they are not audit-logged.
func (api *API) InitPasskey() {
	api.BaseRoutes.User.Handle("/passkeys", api.APISessionRequired(getPasskeys)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("/passkeys/registration/begin", api.RateLimitedHandler(api.APISessionRequired(beginPasskeyRegistration), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/registration/finish", api.RateLimitedHandler(api.APISessionRequired(finishPasskeyRegistration), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/enrollment/ticket", api.RateLimitedHandler(api.APISessionRequired(createPasskeyEnrollmentTicket), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/passkeys/enrollment/registration/begin", api.RateLimitedHandler(api.APIHandler(beginPasskeyRegistrationWithTicket), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/passkeys/enrollment/registration/finish", api.RateLimitedHandler(api.APIHandler(finishPasskeyRegistrationWithTicket), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/passkeys/enrollment/verification/begin", api.RateLimitedHandler(api.APIHandler(beginPasskeyVerificationWithTicket), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/passkeys/enrollment/verification/finish", api.RateLimitedHandler(api.APIHandler(finishPasskeyVerificationWithTicket), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/login/passkey/begin", api.RateLimitedHandler(api.APIHandler(beginPasskeyLogin), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/login/passkey/finish", api.RateLimitedHandler(api.APIHandler(finishPasskeyLogin), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/sessions/revoke/passkey", api.APISessionRequired(revokePasskeySessions)).Methods(http.MethodPost)
	api.BaseRoutes.Users.Handle("/passkeys/coverage", api.APISessionRequired(getPasskeyCoverage)).Methods(http.MethodGet)
	api.BaseRoutes.Users.Handle("/passkeys/coverage/export", api.APISessionRequired(startPasskeyCoverageExport)).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/{passkey_id:[A-Za-z0-9]+}", api.APISessionRequired(deletePasskey)).Methods(http.MethodDelete)
	api.BaseRoutes.User.Handle("/passkeys/{passkey_id:[A-Za-z0-9]+}", api.APISessionRequired(renamePasskey)).Methods(http.MethodPatch)
}

// requirePasskeys sets c.Err and returns false unless the caller is the user in the URL and
// passkeys are enabled for the server. The caller check comes first so another user's request
// learns nothing about the flag or license. It deliberately ignores the enrollment and login
// settings and the Site URL, so users can still list and delete passkeys they already have.
func requirePasskeys(c *Context) bool {
	c.RequireUserId()
	if c.Err != nil {
		return false
	}

	if c.Params.UserId != c.AppContext.Session().UserId {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		return false
	}

	return requirePasskeyFlagAndLicense(c)
}

// requireOwnPasskeysOrSystemAdmin is requirePasskeys, except that a system admin may also act on
// another user's passkeys. Only listing and deleting allow that: an admin can remove someone's
// fallback, never add or rename one.
func requireOwnPasskeysOrSystemAdmin(c *Context) bool {
	c.RequireUserId()
	if c.Err != nil {
		return false
	}

	if c.Params.UserId != c.AppContext.Session().UserId && !c.IsSystemAdmin() {
		c.SetPermissionError(model.PermissionManageSystem)
		return false
	}

	return requirePasskeyFlagAndLicense(c)
}

// requirePasskeyFlagAndLicense is the part of the gate that needs no caller: the Passkeys feature
// flag and an Enterprise license.
func requirePasskeyFlagAndLicense(c *Context) bool {
	if !c.App.Config().FeatureFlags.Passkeys {
		c.Err = model.NewAppError("requirePasskeys", "api.passkey.feature_disabled.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	if !model.MinimumEnterpriseLicense(c.App.Channels().License()) {
		c.Err = model.NewAppError("requirePasskeys", "api.passkey.license.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	return true
}

// requirePasskeyEnrollment is requirePasskeys plus what registering a new passkey needs: a Site URL
// that can serve as a relying party, and enrollment turned on. Login being off does not matter.
func requirePasskeyEnrollment(c *Context) bool {
	if !requirePasskeys(c) {
		return false
	}

	return requirePasskeyEnrollmentEnabled(c)
}

// requirePasskeyEnrollmentEnabled gates the ticket enrollment endpoints, which have no caller: flag,
// license, a usable Site URL, then the enrollment setting. Login being on or off does not matter.
func requirePasskeyEnrollmentEnabled(c *Context) bool {
	if !requirePasskeyFlagAndLicense(c) {
		return false
	}

	cfg := c.App.Config()
	if !model.PasskeysAvailable(cfg, c.App.Channels().License()) {
		c.Err = model.NewAppError("requirePasskeyEnrollment", "api.passkey.unavailable.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	if !*cfg.ServiceSettings.EnablePasskeyEnrollment {
		c.Err = model.NewAppError("requirePasskeyEnrollment", "api.passkey.enrollment_disabled.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	return true
}

// requirePasskeyLogin gates the sign-in endpoints, which have no caller: flag, license, a usable
// Site URL, then the login setting. Enrollment being on or off does not matter.
func requirePasskeyLogin(c *Context) bool {
	if !requirePasskeyFlagAndLicense(c) {
		return false
	}

	cfg := c.App.Config()
	if !model.PasskeysAvailable(cfg, c.App.Channels().License()) {
		c.Err = model.NewAppError("requirePasskeyLogin", "api.passkey.unavailable.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	if !*cfg.ServiceSettings.EnablePasskeyLogin {
		c.Err = model.NewAppError("requirePasskeyLogin", "api.passkey.login_disabled.app_error", nil, "", http.StatusNotImplemented)
		return false
	}

	return true
}

func beginPasskeyLogin(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyLogin(c) {
		return
	}

	options, err := c.App.BeginPasskeyLogin(c.AppContext)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(options); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// finishPasskeyLogin passes the app layer's errors through unmasked: none of them says anything about
// an account the caller does not already hold a passkey for.
func finishPasskeyLogin(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventLoginWithPasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !requirePasskeyLogin(c) {
		return
	}

	var finish model.PasskeyLoginFinish
	if err := json.NewDecoder(r.Body).Decode(&finish); err != nil {
		c.SetInvalidParamWithErr("passkey", err)
		return
	}
	if finish.CeremonyId == "" {
		c.SetInvalidParam("ceremony_id")
		return
	}
	if len(finish.Credential) == 0 {
		c.SetInvalidParam("credential")
		return
	}

	// A refusal after the passkey is identified still returns its user and passkey, for this record.
	user, passkey, err := c.App.FinishPasskeyLogin(c.AppContext, finish.CeremonyId, finish.Credential)
	if user != nil {
		auditRec.AddEventResultState(user)
	}
	if passkey != nil {
		auditRec.AddMeta("passkey_id", passkey.Id)
	}
	if err != nil {
		// Only a refusal that knows the account goes to its access history.
		if user != nil {
			c.LogAuditWithUserId(user.Id, "failure")
		}
		c.Err = model.AsAppError(err)
		return
	}

	if appErr := checkUserMaySignIn(c, user); appErr != nil {
		c.LogAuditWithUserId(user.Id, "failure")
		c.Err = appErr
		return
	}

	session, appErr := c.App.DoLogin(c.AppContext, w, r, user, model.LoginOptions{
		IsMobile:    utils.IsMobileRequest(r),
		IsOAuthUser: user.IsOAuthUser(),
		IsSaml:      user.IsSAMLUser(),
		IsPasskey:   true,
		PasskeyId:   passkey.Id,
	})
	if appErr != nil {
		c.LogAuditWithUserId(user.Id, "failure")
		c.Err = appErr
		return
	}
	c.AppContext = c.AppContext.WithSession(session)

	// DoLogin has already put the token on the response; take it back if the passkey is gone.
	if err = c.App.ConfirmPasskeySession(c.AppContext, session, passkey); err != nil {
		w.Header().Del(model.HeaderToken)
		c.LogAuditWithUserId(user.Id, "failure")
		c.Err = model.AsAppError(err)
		return
	}
	c.LogAuditWithUserId(user.Id, "success")

	if r.Header.Get(model.HeaderRequestedWith) == model.HeaderRequestedWithXML {
		c.App.AttachSessionCookies(c.AppContext, w, r)
	}

	userTermsOfService, appErr := c.App.GetUserTermsOfService(user.Id)
	if appErr != nil && appErr.StatusCode != http.StatusNotFound {
		c.Err = appErr
		return
	}
	if userTermsOfService != nil {
		user.TermsOfServiceId = userTermsOfService.TermsOfServiceId
		user.TermsOfServiceCreateAt = userTermsOfService.CreateAt
	}

	user.Sanitize(map[string]bool{})

	auditRec.Success()
	if err := json.NewEncoder(w).Encode(user); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// beginPasskeyRegistration and finishPasskeyRegistration pass the request's own session to the app:
// the ceremony is bound to the sign-in that started it, so it must not be looked up by user id.
func beginPasskeyRegistration(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollment(c) {
		return
	}

	options, err := c.App.BeginPasskeyRegistration(c.AppContext, c.AppContext.Session())
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(options); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func finishPasskeyRegistration(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventRegisterPasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !requirePasskeyEnrollment(c) {
		return
	}

	finish := decodePasskeyRegistrationFinish(c, r)
	if finish == nil {
		return
	}

	passkey, err := c.App.FinishPasskeyRegistration(c.AppContext, c.AppContext.Session(), finish.CeremonyId, finish.Name, r.UserAgent(), finish.Credential)
	writePasskeyRegistered(c, w, auditRec, passkey, err)
}

// decodePasskeyRegistrationFinish reads and validates the finish body, returning nil with c.Err set
// when it is unusable.
func decodePasskeyRegistrationFinish(c *Context, r *http.Request) *model.PasskeyRegistrationFinish {
	var finish model.PasskeyRegistrationFinish
	if err := json.NewDecoder(r.Body).Decode(&finish); err != nil {
		c.SetInvalidParamWithErr("passkey", err)
		return nil
	}
	if finish.CeremonyId == "" {
		c.SetInvalidParam("ceremony_id")
		return nil
	}
	if len(finish.Credential) == 0 {
		c.SetInvalidParam("credential")
		return nil
	}
	return &finish
}

// decodePasskeyEnrollmentTicket reads the ticket from the request body, returning "" with c.Err set
// when it is unusable.
func decodePasskeyEnrollmentTicket(c *Context, r *http.Request) string {
	var body model.PasskeyEnrollmentTicket
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		c.SetInvalidParamWithErr("ticket", err)
		return ""
	}
	if body.Ticket == "" {
		c.SetInvalidParam("ticket")
		return ""
	}
	return body.Ticket
}

func writePasskeyRegistered(c *Context, w http.ResponseWriter, auditRec *model.AuditRecord, passkey *model.Passkey, err error) {
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.AddEventResultState(passkey)
	auditRec.Success()
	// The ticket path may have no session user, so the entry goes to the passkey's owner.
	c.LogAuditWithUserId(passkey.UserId, "success")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(passkey); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// beginPasskeyRegistrationWithTicket and finishPasskeyRegistrationWithTicket never read the request's
// session: the browser page may be signed out or signed in as anyone, and the ticket alone decides
// which account gets the passkey.
func beginPasskeyRegistrationWithTicket(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollmentEnabled(c) {
		return
	}

	ticket := decodePasskeyEnrollmentTicket(c, r)
	if ticket == "" {
		return
	}

	options, err := c.App.BeginPasskeyRegistrationWithTicket(c.AppContext, ticket)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(options); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func finishPasskeyRegistrationWithTicket(c *Context, w http.ResponseWriter, r *http.Request) {
	// The actor is whoever the browser is logged in as, if anyone; the result state names the account.
	auditRec := c.MakeAuditRecord(model.AuditEventRegisterPasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	auditRec.AddMeta("enrollment_ticket", true)

	if !requirePasskeyEnrollmentEnabled(c) {
		return
	}

	finish := decodePasskeyRegistrationFinish(c, r)
	if finish == nil {
		return
	}

	passkey, ticketSessionID, err := c.App.FinishPasskeyRegistrationWithTicket(c.AppContext, finish.CeremonyId, finish.Name, r.UserAgent(), finish.Credential)
	if ticketSessionID != "" {
		auditRec.AddMeta("ticket_session_id", ticketSessionID)
	}
	writePasskeyRegistered(c, w, auditRec, passkey, err)
}

// beginPasskeyVerificationWithTicket and finishPasskeyVerificationWithTicket check that the device holds
// one of the ticket user's passkeys. Finishing starts no session, so nothing here needs login enabled.
func beginPasskeyVerificationWithTicket(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollmentEnabled(c) {
		return
	}

	ticket := decodePasskeyEnrollmentTicket(c, r)
	if ticket == "" {
		return
	}

	options, err := c.App.BeginPasskeyVerificationWithTicket(c.AppContext, ticket)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(options); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func finishPasskeyVerificationWithTicket(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollmentEnabled(c) {
		return
	}

	var finish model.PasskeyLoginFinish
	if err := json.NewDecoder(r.Body).Decode(&finish); err != nil {
		c.SetInvalidParamWithErr("passkey", err)
		return
	}
	if finish.CeremonyId == "" {
		c.SetInvalidParam("ceremony_id")
		return
	}
	if len(finish.Credential) == 0 {
		c.SetInvalidParam("credential")
		return
	}

	userID, err := c.App.FinishPasskeyVerificationWithTicket(c.AppContext, finish.CeremonyId, finish.Credential)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(model.PasskeyVerification{UserId: userID}); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// createPasskeyEnrollmentTicket hands the app the request's own session: the ticket borrows that
// session's standing when it is later redeemed, so it must not be tied to another session of the user.
func createPasskeyEnrollmentTicket(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollment(c) {
		return
	}

	ticket, err := c.App.CreatePasskeyEnrollmentTicket(c.AppContext, c.AppContext.Session())
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(ticket); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func getPasskeys(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requireOwnPasskeysOrSystemAdmin(c) {
		return
	}

	passkeys, err := c.App.GetPasskeysForUser(c.Params.UserId)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(passkeys); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func deletePasskey(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventDeletePasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	// Resolved before the gate, so a refused request's record still names the account.
	c.RequireUserId()
	passkeyID := mux.Vars(r)["passkey_id"]
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)
	model.AddEventParameterToAuditRec(auditRec, "passkey_id", passkeyID)

	if !requireOwnPasskeysOrSystemAdmin(c) {
		return
	}

	if !model.IsValidId(passkeyID) {
		c.SetInvalidURLParam("passkey_id")
		return
	}

	// A failed revoke still deleted the passkey and may have ended some sessions; record both, and
	// write the removal to the owner's access history even though the request fails.
	deleted, ended, err := c.App.DeletePasskey(c.AppContext, c.AppContext.Session().UserId, c.Params.UserId, passkeyID)
	if deleted != nil {
		auditRec.AddEventPriorState(deleted)
		auditRec.AddMeta("ended_session_ids", ended)
		if sessionUserID := c.AppContext.Session().UserId; sessionUserID == c.Params.UserId {
			c.LogAuditWithUserId(c.Params.UserId, "success")
		} else {
			// The owner can read their access history, so an admin's IP address and session stay out
			// of it; the audit record above keeps both.
			audit := &model.Audit{UserId: c.Params.UserId, Action: c.AppContext.Path(), ExtraInfo: "success session_user=" + sessionUserID}
			if saveErr := c.App.Srv().Store().Audit().Save(audit); saveErr != nil {
				c.Logger.Warn("Failed to write the passkey deletion to the owner's access history", mlog.Err(saveErr))
			}
		}
	}
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.Success()
	web.ReturnStatusOK(w)
}

// renamePasskey is allowed from a passkey session, like delete: a name adds no way to log in.
func renamePasskey(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventRenamePasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	// Resolved before the gate, so a refused request's record still names the account.
	c.RequireUserId()
	passkeyID := mux.Vars(r)["passkey_id"]
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)
	model.AddEventParameterToAuditRec(auditRec, "passkey_id", passkeyID)

	if !requirePasskeys(c) {
		return
	}

	if !model.IsValidId(passkeyID) {
		c.SetInvalidURLParam("passkey_id")
		return
	}

	var patch model.PasskeyPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		c.SetInvalidParamWithErr("passkey", err)
		return
	}

	old, renamed, err := c.App.RenamePasskey(c.Params.UserId, passkeyID, patch.Name)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.AddEventPriorState(old)
	auditRec.AddEventResultState(renamed)
	auditRec.Success()

	if err := json.NewEncoder(w).Encode(renamed); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// revokePasskeySessions ignores the flag, license and the login and enrollment settings, so an admin
// can end passkey sessions after a suspected compromise without turning passkey login off, or after
// the flag or license goes off, when sessions started while it was on still exist.
func revokePasskeySessions(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventRevokePasskeySessions, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageSystem) {
		c.SetPermissionError(model.PermissionManageSystem)
		return
	}

	if err := c.App.RevokePasskeySessions(c.AppContext); err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.Success()
	c.LogAudit("")

	ReturnStatusOK(w)
}

// requirePasskeyCoverage lets system admins see enrollment coverage whenever passkeys are licensed
// and flagged on, whatever the enrollment and login settings say, so it can be checked before an
// outage. The permission check comes first so a non-admin always gets the same 403, whatever the
// flag and license; it hides neither, since both are in the client config and license every
// logged-in user receives.
func requirePasskeyCoverage(c *Context) bool {
	if !c.IsSystemAdmin() {
		c.SetPermissionError(model.PermissionManageSystem)
		return false
	}

	return requirePasskeyFlagAndLicense(c)
}

func getPasskeyCoverage(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyCoverage(c) {
		return
	}

	coverage, err := c.App.GetPasskeyCoverage()
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(coverage); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// startPasskeyCoverageExport is audit-logged because the file lists every user's email.
func startPasskeyCoverageExport(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventExportPasskeyCoverage, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)

	if !requirePasskeyCoverage(c) {
		return
	}

	if err := c.App.StartPasskeyCoverageExport(c.AppContext); err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.Success()
	ReturnStatusOK(w)
}
