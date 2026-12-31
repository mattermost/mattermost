// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/channels/web"
)

// InitPasskey registers the passkey endpoints. Those that register, verify, rename or delete a passkey,
// log a user in, revoke passkey sessions or export user data make their audit record before any
// check, so a refused request is logged as a failure too. Reads and ceremony begins change no passkey
// and start no session, so they are not audit-logged.
func (api *API) InitPasskey() {
	api.BaseRoutes.User.Handle("/passkeys", api.APISessionRequired(getPasskeys)).Methods(http.MethodGet)
	api.BaseRoutes.User.Handle("/passkeys/registration/begin", api.RateLimitedHandler(api.APISessionRequired(beginPasskeyRegistration), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/registration/finish", api.RateLimitedHandler(api.APISessionRequired(finishPasskeyRegistration), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/verification/begin", api.RateLimitedHandler(api.APISessionRequired(beginPasskeyVerification), loginRateLimit())).Methods(http.MethodPost)
	api.BaseRoutes.User.Handle("/passkeys/verification/finish", api.RateLimitedHandler(api.APISessionRequired(finishPasskeyVerification), loginRateLimit())).Methods(http.MethodPost)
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
// fallback, never add or rename one. The admin override isn't available to OAuth app sessions,
// which carry the user's roles.
func requireOwnPasskeysOrSystemAdmin(c *Context) bool {
	c.RequireUserId()
	if c.Err != nil {
		return false
	}

	if c.Params.UserId != c.AppContext.Session().UserId && (c.AppContext.Session().IsOAuth || !c.IsSystemAdmin()) {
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

	var user *model.User
	signedIn := false
	defer func() {
		if c.Err == nil || signedIn || app.SignInRefusalRecorded(c.Err) {
			return
		}
		c.App.RecordSignInRefusal(c.AppContext, r, app.SignInRefusal{
			Reason:   c.Err.Id,
			User:     user,
			SignIn:   app.PasskeySignInRecord(),
			IsMobile: utils.IsMobileRequest(r),
		})
	}()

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
		SignIn:      app.PasskeySignInRecord(),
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
	signedIn = true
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

	var finish model.PasskeyRegistrationFinish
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

	passkey, err := c.App.FinishPasskeyRegistration(c.AppContext, c.AppContext.Session(), finish.CeremonyId, finish.Name, r.UserAgent(), finish.Credential)
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.AddEventResultState(passkey)
	auditRec.Success()
	c.LogAuditWithUserId(passkey.UserId, "success")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(passkey); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

// beginPasskeyVerification and finishPasskeyVerification check that this device holds one of the
// caller's own passkeys, so the post-login prompt can record it as enrolled. They sit behind the
// enrollment gate because only that prompt uses them. Finishing starts no session, so nothing here
// needs login enabled. Like registration, the ceremony is bound to the request's own session.
func beginPasskeyVerification(c *Context, w http.ResponseWriter, r *http.Request) {
	if !requirePasskeyEnrollment(c) {
		return
	}

	options, err := c.App.BeginPasskeyVerification(c.AppContext, c.AppContext.Session())
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	if err := json.NewEncoder(w).Encode(options); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
	}
}

func finishPasskeyVerification(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventVerifyPasskey, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	// Resolved before the gate, so the record names the account rather than "me".
	c.RequireUserId()
	model.AddEventParameterToAuditRec(auditRec, "user_id", c.Params.UserId)

	if !requirePasskeyEnrollment(c) {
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

	// A refusal after the passkey is verified still returns it, for this record.
	passkey, err := c.App.FinishPasskeyVerification(c.AppContext, c.AppContext.Session(), finish.CeremonyId, finish.Credential)
	if passkey != nil {
		auditRec.AddMeta("passkey_id", passkey.Id)
	}
	if err != nil {
		c.Err = model.AsAppError(err)
		return
	}

	auditRec.Success()
	ReturnStatusOK(w)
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

	if c.AppContext.Session().IsOAuth {
		c.SetPermissionError(model.PermissionEditOtherUsers)
		c.Err.DetailedError += ", attempted access by oauth app"
		return
	}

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
// can end passkey sessions whether or not passkey login is on, including after the flag or license
// goes off, when sessions started while it was on still exist.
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
