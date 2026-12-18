// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/avct/uasurfer"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// GetPasskeysForUser returns the user's passkeys, oldest first. It is not gated on the Passkeys
// feature flag or license: the API layer decides who may call it.
func (a *App) GetPasskeysForUser(userID string) ([]*model.Passkey, error) {
	passkeys, err := a.Srv().Store().Passkey().GetForUser(userID)
	if err != nil {
		return nil, model.NewAppError("GetPasskeysForUser", "app.passkey.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return passkeys, nil
}

// GetPasskeyCoverage counts the users who could add a passkey and how many of them have none.
func (a *App) GetPasskeyCoverage() (*model.PasskeyCoverage, error) {
	coverage, err := a.Srv().Store().Passkey().GetCoverage()
	if err != nil {
		return nil, model.NewAppError("GetPasskeyCoverage", "app.passkey.coverage.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return coverage, nil
}

// GetPasskeyCoveragePage returns the next page of the users GetPasskeyCoverage counts, by username.
func (a *App) GetPasskeyCoveragePage(afterUsername string, limit int) ([]*model.PasskeyCoverageRow, error) {
	rows, err := a.Srv().Store().Passkey().GetCoveragePage(afterUsername, limit)
	if err != nil {
		return nil, model.NewAppError("GetPasskeyCoveragePage", "app.passkey.coverage.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return rows, nil
}

// StartPasskeyCoverageExport starts a job that sends the session's user, in their DM with the system
// bot, a CSV of every user GetPasskeyCoverage counts, with or without a passkey.
func (a *App) StartPasskeyCoverageExport(rctx request.CTX) error {
	return a.startReportExport(rctx, model.JobTypeExportPasskeyCoverage, map[string]string{
		"requesting_user_id": rctx.Session().UserId,
	})
}

// DeletePasskey removes one of the user's passkeys and ends every session it started, on any
// client. It returns the passkey as it was and the ids of the sessions it ended, for the audit log.
// A passkey that does not exist and one that belongs to someone else give the same 404, so callers
// learn nothing about other users' passkeys.
//
// The passkey is deleted first so it cannot start new sessions. If ending a session then fails the
// passkey stays deleted, the remaining sessions are still attempted and the caller gets a 500 along
// with the passkey and the sessions that did end. Sessions with no recorded passkey id are not
// matched here. Once the passkey is deleted the user is emailed, in words that say whether they or
// someone else (actorID, a system admin) removed it; a failure to send is logged and does not
// change the result.
func (a *App) DeletePasskey(rctx request.CTX, actorID, userID, passkeyID string) (*model.Passkey, []string, error) {
	// The store delete reports no name, and the removal email needs one.
	passkey, err := a.userPasskey("DeletePasskey", userID, passkeyID)
	if err != nil {
		return nil, nil, err
	}

	if err = a.Srv().Store().Passkey().Delete(userID, passkeyID); err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, nil, model.NewAppError("DeletePasskey", "app.passkey.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, nil, model.NewAppError("DeletePasskey", "app.passkey.delete.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	// Deferred so it runs on every return below, after the sessions are revoked: a slow mail server
	// must not keep them alive.
	defer a.sendPasskeyRemovedEmail(rctx, userID, passkey.Name, actorID == userID)

	sessions, err := a.Srv().Store().Session().GetSessionsByPasskeyId(userID, passkeyID)
	if err != nil {
		return passkey, nil, model.NewAppError("DeletePasskey", "app.passkey.revoke_sessions.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	ended := []string{}
	var revokeErr error
	for _, session := range sessions {
		if appErr := a.RevokeSession(rctx, session); appErr != nil {
			revokeErr = model.NewAppError("DeletePasskey", "app.passkey.revoke_sessions.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
			continue
		}
		ended = append(ended, session.Id)
	}
	return passkey, ended, revokeErr
}

// RenamePasskey names one of the user's passkeys, after trimming surrounding spaces, and returns the
// passkey as it was and as it is now. A missing passkey and someone else's give the same 404, as in
// DeletePasskey. No email is sent: a name adds no way to log in.
func (a *App) RenamePasskey(userID, passkeyID, name string) (*model.Passkey, *model.Passkey, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > model.PasskeyNameMaxRunes {
		return nil, nil, model.NewAppError("RenamePasskey", "model.passkey.is_valid.name.app_error", nil, "", http.StatusBadRequest)
	}

	// Read for the old name, which the audit record keeps.
	old, err := a.userPasskey("RenamePasskey", userID, passkeyID)
	if err != nil {
		return nil, nil, err
	}

	if err = a.Srv().Store().Passkey().UpdateName(userID, passkeyID, name); err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return nil, nil, model.NewAppError("RenamePasskey", "app.passkey.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, nil, model.NewAppError("RenamePasskey", "app.passkey.rename.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	renamed := *old
	renamed.Name = name
	return old, &renamed, nil
}

// userPasskey returns one of the user's passkeys, read from the primary. A passkey that does not
// exist and one that belongs to someone else give the same 404.
func (a *App) userPasskey(where, userID, passkeyID string) (*model.Passkey, error) {
	passkeys, err := a.Srv().Store().Passkey().GetForUser(userID)
	if err != nil {
		return nil, model.NewAppError(where, "app.passkey.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	for _, p := range passkeys {
		if p.Id == passkeyID {
			return p, nil
		}
	}
	return nil, model.NewAppError(where, "app.passkey.not_found.app_error", nil, "", http.StatusNotFound)
}

func (a *App) sendPasskeyRemovedEmail(rctx request.CTX, userID, name string, byOwner bool) {
	user, appErr := a.GetUser(rctx, userID)
	if appErr != nil {
		rctx.Logger().Error("Unable to load user for passkey removed email", mlog.Err(appErr), mlog.String("user_id", userID))
		return
	}
	if err := a.Srv().EmailService.SendPasskeyRemovedEmail(user.Email, user.Locale, a.GetSiteURL(), name, byOwner); err != nil {
		rctx.Logger().Error("Unable to send passkey removed email", mlog.Err(err), mlog.String("user_id", userID))
	}
}

// passkeyRelyingParty builds the WebAuthn relying party from the current config. It is rebuilt on
// every call because the Site URL can change at runtime and construction is cheap. Any reason the
// library or PasskeyRPID rejects the Site URL is reported as 501, never 500: the server is
// correctly configured to refuse, not broken.
func (a *App) passkeyRelyingParty() (*webauthn.WebAuthn, error) {
	cfg := a.Config()
	siteURL := *cfg.ServiceSettings.SiteURL

	rpID, ok := model.PasskeyRPID(siteURL)
	if !ok {
		return nil, model.NewAppError("passkeyRelyingParty", "app.passkey.unavailable.app_error", nil, "", http.StatusNotImplemented)
	}

	// The origin is built from the ASCII RP ID, not the raw Site URL host, so an internationalized
	// host matches the punycode origin browsers report. PasskeyRPID already parsed siteURL.
	u, _ := url.Parse(siteURL)
	origin := u.Scheme + "://" + rpID
	if port := u.Port(); port != "" {
		origin += ":" + port
	}

	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: time.Duration(model.PasskeyCeremonyExpiryTime) * time.Millisecond}
	requireResidentKey := true
	rp, err := webauthn.New(&webauthn.Config{
		RPID:                  rpID,
		RPDisplayName:         *cfg.TeamSettings.SiteName,
		RPOrigins:             []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		// Sign-in is usernameless, so every passkey must be discoverable.
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: &requireResidentKey,
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Registration: timeout, Login: timeout},
	})
	if err != nil {
		return nil, model.NewAppError("passkeyRelyingParty", "app.passkey.unavailable.app_error", nil, "", http.StatusNotImplemented).Wrap(err)
	}
	return rp, nil
}

type passkeyUser struct {
	user     *model.User
	handle   []byte
	passkeys []*model.Passkey
}

func (u *passkeyUser) WebAuthnID() []byte { return u.handle }

func (u *passkeyUser) WebAuthnName() string { return u.user.Username }

func (u *passkeyUser) WebAuthnDisplayName() string {
	if name := u.user.GetFullName(); name != "" {
		return name
	}
	return u.user.Username
}

func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	creds := make([]webauthn.Credential, 0, len(u.passkeys))
	for _, p := range u.passkeys {
		// The flags and counter are what sign-in checks the authenticator's response against: without
		// them a synced passkey is refused as inconsistent and a cloned one is never noticed.
		cred := webauthn.Credential{
			ID:        p.CredentialId,
			PublicKey: p.PublicKey,
			Flags:     webauthn.CredentialFlags{BackupEligible: p.BackupEligible, BackupState: p.BackupState},
			Authenticator: webauthn.Authenticator{
				AAGUID:    p.AAGUID,
				SignCount: uint32(p.SignCount),
			},
		}
		if p.Transports != "" {
			for t := range strings.SplitSeq(p.Transports, ",") {
				cred.Transport = append(cred.Transport, protocol.AuthenticatorTransport(t))
			}
		}
		creds = append(creds, cred)
	}
	return creds
}

// passkeyCeremony is the server-side state of a registration, sign-in or verification ceremony,
// stored in the Extra field of the ceremony's token. The challenge lives here and never travels
// through the client. A sign-in ceremony has no user or session yet, so both ids are empty.
type passkeyCeremony struct {
	UserID      string                `json:"user_id"`
	SessionID   string                `json:"session_id"`
	SessionData *webauthn.SessionData `json:"session_data"`
}

// passkeySignedInRecently reports whether the session was started by an interactive, non-passkey
// sign-in within the recent-login window. Sessions without the login_method prop (created before
// passkeys existed, or by access tokens, OAuth apps or plugins) are never recent.
func passkeySignedInRecently(session *model.Session) bool {
	return session.Props[model.SessionPropLoginMethod] == model.SessionLoginMethodStandard &&
		model.GetMillis()-session.CreateAt <= model.PasskeyRecentLoginWindow
}

// BeginPasskeyRegistration starts a registration ceremony for the session's user. It does not check
// the Passkeys feature flag or license: the API layer decides whether the caller may get here.
func (a *App) BeginPasskeyRegistration(rctx request.CTX, session *model.Session) (*model.PasskeyRegistrationOptions, error) {
	user, appErr := a.GetUser(rctx, session.UserId)
	if appErr != nil {
		return nil, appErr
	}
	if user.IsBot || user.IsRemote() {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.user_not_allowed.app_error", nil, "", http.StatusForbidden)
	}
	if !passkeySignedInRecently(session) {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.recent_login_required.app_error", nil, "", http.StatusForbidden)
	}

	passkeys, err := a.GetPasskeysForUser(user.Id)
	if err != nil {
		return nil, err
	}
	if len(passkeys) >= model.PasskeyMaxPerUser {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.limit_reached.app_error", nil, "", http.StatusBadRequest)
	}

	rp, err := a.passkeyRelyingParty()
	if err != nil {
		return nil, err
	}

	// All of a user's passkeys share one handle, so a second authenticator maps to the same account.
	handle := make([]byte, model.PasskeyUserHandleSize)
	if len(passkeys) > 0 {
		handle = passkeys[0].UserHandle
	} else if _, err = rand.Read(handle); err != nil {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.begin_registration.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	wu := &passkeyUser{user: user, handle: handle, passkeys: passkeys}
	creds := wu.WebAuthnCredentials()
	exclusions := make([]protocol.CredentialDescriptor, len(creds))
	for i := range creds {
		exclusions[i] = creds[i].Descriptor()
	}

	creation, sessionData, err := rp.BeginRegistration(wu, webauthn.WithExclusions(exclusions))
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.begin_registration.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	options, err := json.Marshal(creation)
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.begin_registration.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	extra, err := json.Marshal(passkeyCeremony{UserID: user.Id, SessionID: session.Id, SessionData: sessionData})
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.save_ceremony.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	token := model.NewToken(model.TokenTypePasskeyRegistration, string(extra))
	if err := a.Srv().Store().Token().Save(token); err != nil {
		return nil, model.NewAppError("BeginPasskeyRegistration", "app.passkey.save_ceremony.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return &model.PasskeyRegistrationOptions{CeremonyId: token.Token, Options: options}, nil
}

// BeginPasskeyLogin starts a usernameless sign-in ceremony. It does not check the Passkeys feature
// flag, license or settings: the API layer decides whether the caller may get here.
func (a *App) BeginPasskeyLogin(rctx request.CTX) (*model.PasskeyLoginOptions, error) {
	rp, appErr := a.passkeyRelyingParty()
	if appErr != nil {
		return nil, appErr
	}

	assertion, sessionData, err := rp.BeginDiscoverableLogin()
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyLogin", "app.passkey.begin_login.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	options, err := json.Marshal(assertion)
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyLogin", "app.passkey.begin_login.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	// No user or session exists yet; the authenticator names the user when it answers.
	extra, err := json.Marshal(passkeyCeremony{SessionData: sessionData})
	if err != nil {
		return nil, model.NewAppError("BeginPasskeyLogin", "app.passkey.save_ceremony.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	token := model.NewToken(model.TokenTypePasskeyLogin, string(extra))
	if err := a.Srv().Store().Token().Save(token); err != nil {
		return nil, model.NewAppError("BeginPasskeyLogin", "app.passkey.save_ceremony.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return &model.PasskeyLoginOptions{CeremonyId: token.Token, Options: options}, nil
}

// BeginPasskeyVerification starts a ceremony that proves this device holds one of the session user's
// passkeys, so the device can be recorded as enrolled instead of getting a duplicate. The ceremony is
// bound to the given session, which must be the request's own. It creates no session, reads no login
// setting and, like BeginPasskeyRegistration, checks no feature flag or license.
func (a *App) BeginPasskeyVerification(rctx request.CTX, session *model.Session) (*model.PasskeyLoginOptions, error) {
	const where = "BeginPasskeyVerification"

	user, appErr := a.GetUser(rctx, session.UserId)
	if appErr != nil {
		return nil, appErr
	}
	passkeys, err := a.GetPasskeysForUser(user.Id)
	if err != nil {
		return nil, err
	}
	if len(passkeys) == 0 {
		return nil, model.NewAppError(where, "app.passkey.none_registered.app_error", nil, "", http.StatusBadRequest)
	}
	rp, err := a.passkeyRelyingParty()
	if err != nil {
		return nil, err
	}

	failed := func(err error) *model.AppError {
		return model.NewAppError(where, "app.passkey.begin_verification.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	// BeginLogin, unlike BeginDiscoverableLogin, lists the user's passkeys as the only acceptable ones.
	assertion, sessionData, err := rp.BeginLogin(&passkeyUser{user: user, handle: passkeys[0].UserHandle, passkeys: passkeys})
	if err != nil {
		return nil, failed(err)
	}
	options, err := json.Marshal(assertion)
	if err != nil {
		return nil, failed(err)
	}
	// The allow-list is in the options sent to the browser; kept here too it could overflow the Tokens
	// Extra column (10 passkeys with credential ids up to 1023 bytes). Finish validates against the
	// user's current passkeys instead, which refuses any credential that is not one of them.
	sessionData.AllowedCredentialIDs = nil
	extra, err := json.Marshal(passkeyCeremony{UserID: user.Id, SessionID: session.Id, SessionData: sessionData})
	if err != nil {
		return nil, failed(err)
	}

	token := model.NewToken(model.TokenTypePasskeyVerification, string(extra))
	if err := a.Srv().Store().Token().Save(token); err != nil {
		return nil, failed(err)
	}
	return &model.PasskeyLoginOptions{CeremonyId: token.Token, Options: options}, nil
}

func defaultPasskeyName(userAgent string) string {
	ua := uasurfer.Parse(userAgent)
	browser := getBrowserName(ua, userAgent)
	os := getOSName(ua, userAgent)
	switch {
	case browser == "Unknown":
		return "Passkey"
	case os == "":
		return browser
	}
	return browser + " on " + os
}

// FinishPasskeyRegistration verifies the authenticator's response to a ceremony begun by
// BeginPasskeyRegistration and stores the new passkey. Like begin, it leaves the feature flag and
// license to the API layer. The ceremony is bound to the session that began it, and that same
// session must still be a recent sign-in: another session of the same user does not qualify.
func (a *App) FinishPasskeyRegistration(rctx request.CTX, session *model.Session, ceremonyID, name, userAgent string, credential []byte) (*model.Passkey, error) {
	const where = "FinishPasskeyRegistration"

	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > model.PasskeyNameMaxRunes {
		return nil, model.NewAppError(where, "app.passkey.name_too_long.app_error", nil, "", http.StatusBadRequest)
	}
	if name == "" {
		name = defaultPasskeyName(userAgent)
	}

	invalidCeremony := func() *model.AppError {
		return model.NewAppError(where, "app.passkey.ceremony_invalid.app_error", nil, "", http.StatusBadRequest)
	}
	token, appErr := a.ConsumeTokenOnce(model.TokenTypePasskeyRegistration, ceremonyID)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, invalidCeremony()
		}
		return nil, model.NewAppError(where, "app.passkey.finish_registration.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}
	var ceremony passkeyCeremony
	if token.IsExpired() || json.Unmarshal([]byte(token.Extra), &ceremony) != nil ||
		ceremony.SessionData == nil || ceremony.UserID != session.UserId || ceremony.SessionID != session.Id {
		return nil, invalidCeremony()
	}

	// Checked again here: the session may have been recent when the ceremony began but not by now.
	if !passkeySignedInRecently(session) {
		return nil, model.NewAppError(where, "app.passkey.recent_login_required.app_error", nil, "", http.StatusForbidden)
	}

	invalidCredential := func(err error) *model.AppError {
		return model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return nil, invalidCredential(err)
	}

	user, appErr := a.GetUser(rctx, session.UserId)
	if appErr != nil {
		return nil, appErr
	}
	passkeys, err := a.GetPasskeysForUser(user.Id)
	if err != nil {
		return nil, err
	}
	rp, err := a.passkeyRelyingParty()
	if err != nil {
		return nil, err
	}
	// The library checks origin, RP ID hash, challenge and that user verification was performed.
	cred, err := rp.CreateCredential(&passkeyUser{user: user, handle: ceremony.SessionData.UserID, passkeys: passkeys}, *ceremony.SessionData, parsed)
	if err != nil {
		return nil, invalidCredential(err)
	}

	transports := make([]string, len(cred.Transport))
	for i, t := range cred.Transport {
		transports[i] = string(t)
	}
	saved, err := a.Srv().Store().Passkey().SaveIfUnderLimit(&model.Passkey{
		UserId:         user.Id,
		UserHandle:     ceremony.SessionData.UserID,
		CredentialId:   cred.ID,
		PublicKey:      cred.PublicKey,
		AAGUID:         cred.Authenticator.AAGUID,
		Transports:     strings.Join(transports, ","),
		SignCount:      int64(cred.Authenticator.SignCount),
		BackupEligible: cred.Flags.BackupEligible,
		BackupState:    cred.Flags.BackupState,
		Name:           name,
	}, model.PasskeyMaxPerUser)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrLimitExceeded](err); ok {
			return nil, model.NewAppError(where, "app.passkey.limit_reached.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		if _, ok := errors.AsType[*store.ErrConflict](err); ok {
			return nil, model.NewAppError(where, "app.passkey.already_registered.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		if _, ok := errors.AsType[*store.ErrInvalidInput](err); ok {
			return nil, model.NewAppError(where, "app.passkey.ceremony_stale.app_error", nil, "", http.StatusBadRequest).Wrap(err)
		}
		if validationErr, ok := errors.AsType[*model.AppError](err); ok {
			return nil, validationErr
		}
		return nil, model.NewAppError(where, "app.passkey.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if err := a.Srv().EmailService.SendPasskeyAddedEmail(user.Email, user.Locale, a.GetSiteURL(), saved.Name); err != nil {
		rctx.Logger().Error("Unable to send passkey added email", mlog.Err(err), mlog.String("user_id", user.Id))
	}
	return saved, nil
}

// FinishPasskeyLogin verifies the authenticator's response to a ceremony begun by BeginPasskeyLogin
// and returns the passkey's user and the passkey that signed in after the account checks password
// sign-in applies. Once the assertion is verified, a refusal (counter, account checks, recording the
// use) still returns the user and passkey along with the error, so the audit record can name them;
// any earlier error returns neither. It creates no session, checks no MFA code and leaves the user's
// failed-attempt count alone: a failed assertion is not a failed password attempt, and a passkey
// sign-in is not a reason to forgive earlier ones.
func (a *App) FinishPasskeyLogin(rctx request.CTX, ceremonyID string, credential []byte) (*model.User, *model.Passkey, error) {
	const where = "FinishPasskeyLogin"

	invalidCeremony := func() *model.AppError {
		return model.NewAppError(where, "app.passkey.ceremony_invalid.app_error", nil, "", http.StatusBadRequest)
	}
	token, appErr := a.ConsumeTokenOnce(model.TokenTypePasskeyLogin, ceremonyID)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, nil, invalidCeremony()
		}
		return nil, nil, model.NewAppError(where, "app.passkey.finish_login.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}
	var ceremony passkeyCeremony
	if token.IsExpired() || json.Unmarshal([]byte(token.Extra), &ceremony) != nil || ceremony.SessionData == nil {
		return nil, nil, invalidCeremony()
	}

	invalidCredential := func(err error) *model.AppError {
		return model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return nil, nil, model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	rp, err := a.passkeyRelyingParty()
	if err != nil {
		return nil, nil, err
	}

	// The library wraps whatever the handler returns, so the reason is carried out in these.
	var passkey *model.Passkey
	var unknownCredential bool
	var handlerAppErr *model.AppError
	handler := func(rawID, _ []byte) (webauthn.User, error) {
		var getErr error
		if passkey, getErr = a.Srv().Store().Passkey().GetByCredentialId(rawID); getErr != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](getErr); ok {
				unknownCredential = true
			} else {
				handlerAppErr = model.NewAppError(where, "app.passkey.finish_login.app_error", nil, "", http.StatusInternalServerError).Wrap(getErr)
			}
			return nil, getErr
		}
		user, appErr := a.GetUser(rctx, passkey.UserId)
		if appErr != nil {
			handlerAppErr = appErr
			return nil, appErr
		}
		return &passkeyUser{user: user, handle: passkey.UserHandle, passkeys: []*model.Passkey{passkey}}, nil
	}
	// The library checks that the user handle belongs to the passkey, the origin, RP ID hash,
	// challenge, signature and that user verification was performed.
	wu, cred, err := rp.ValidatePasskeyLogin(handler, *ceremony.SessionData, parsed)
	if err != nil {
		switch {
		case handlerAppErr != nil:
			return nil, nil, handlerAppErr
		case unknownCredential:
			return nil, nil, passkeyUnknownCredential(where, err)
		}
		return nil, nil, invalidCredential(err)
	}
	user := wu.(*passkeyUser).user

	if appErr := checkPasskeyCounter(where, parsed, cred, passkey); appErr != nil {
		return user, passkey, appErr
	}

	maxAttempts := *a.Config().ServiceSettings.MaximumLoginAttempts
	if user.AuthService == model.UserAuthServiceLdap {
		maxAttempts = *a.Config().LdapSettings.MaximumLoginAttempts
	}
	for _, err := range []error{
		checkUserNotDisabled(user),
		checkUserNotBot(user),
		checkUserLoginAttempts(user, maxAttempts),
		a.CheckUserPostflightAuthenticationCriteria(rctx, user),
	} {
		if err == nil {
			continue
		}
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			return user, passkey, appErr
		}
		return user, passkey, model.NewAppError(where, "app.passkey.finish_login.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	if appErr := a.recordPasskeyUse(where, passkey, cred); appErr != nil {
		return user, passkey, appErr
	}
	return user, passkey, nil
}

// ConfirmPasskeySession re-reads the passkey after sign-in created its session and ends the session if
// the passkey is gone. DeletePasskey deletes the row and then lists the passkey's sessions from the
// primary; sign-in writes the session to the primary and then re-reads the row from the primary. If
// this finds the row, the delete has not committed, so its later session scan sees this session; if
// the row is gone, this ends the session itself. Either way no usable session outlives its passkey.
func (a *App) ConfirmPasskeySession(rctx request.CTX, session *model.Session, passkey *model.Passkey) error {
	const where = "ConfirmPasskeySession"

	current, err := a.Srv().Store().Passkey().GetByCredentialId(passkey.CredentialId)
	if err == nil && current.Id == passkey.Id {
		return nil
	}

	revokeErr := a.RevokeSession(rctx, session)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			// A failed revoke here is only logged: the read failure is the error to report.
			if revokeErr != nil {
				rctx.Logger().Warn("Failed to revoke passkey session after a failed passkey re-check", mlog.Err(revokeErr))
			}
			return model.NewAppError(where, "app.passkey.finish_login.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
	}
	if revokeErr != nil {
		return model.NewAppError(where, "app.passkey.revoke_sessions.app_error", nil, "", http.StatusInternalServerError).Wrap(revokeErr)
	}
	return passkeyUnknownCredential(where, err)
}

// checkPasskeyCounter refuses an assertion whose counter did not increase: the authenticator may have
// been cloned. The library flags it; the explicit comparison is kept because UpdateUsage only compares
// the previous value, so a flag the library stopped raising would let a replayed counter through. A
// counter that stays at 0 is normal for synced passkeys.
func checkPasskeyCounter(where string, parsed *protocol.ParsedCredentialAssertionData, cred *webauthn.Credential, passkey *model.Passkey) error {
	presented := parsed.Response.AuthenticatorData.Counter
	if cred.Authenticator.CloneWarning || (presented != 0 && int64(presented) <= passkey.SignCount) {
		return passkeyCounterRegressed(where, errors.New("authenticator counter did not increase"))
	}
	return nil
}

// The update is compare-and-set on the counter, so a concurrent use that got there first makes
// this one counter_regressed. A miss can also mean the passkey was deleted since it was looked up,
// which is unknown_credential: the row is re-read to tell the two apart.
func (a *App) recordPasskeyUse(where string, passkey *model.Passkey, cred *webauthn.Credential) error {
	err := a.Srv().Store().Passkey().UpdateUsage(passkey.Id, passkey.SignCount, int64(cred.Authenticator.SignCount), model.GetMillis())
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
		return model.NewAppError(where, "app.passkey.update_usage.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	current, getErr := a.Srv().Store().Passkey().GetByCredentialId(passkey.CredentialId)
	switch {
	case getErr == nil && current.Id == passkey.Id:
		return passkeyCounterRegressed(where, err)
	case getErr == nil:
		return passkeyUnknownCredential(where, err)
	}
	if _, ok := errors.AsType[*store.ErrNotFound](getErr); ok {
		return passkeyUnknownCredential(where, err)
	}
	return model.NewAppError(where, "app.passkey.update_usage.app_error", nil, "", http.StatusInternalServerError).Wrap(getErr)
}

func passkeyUnknownCredential(where string, err error) error {
	return model.NewAppError(where, "app.passkey.unknown_credential.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
}

func passkeyCounterRegressed(where string, err error) error {
	return model.NewAppError(where, "app.passkey.counter_regressed.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
}

// FinishPasskeyVerification verifies the authenticator's response to a ceremony begun by
// BeginPasskeyVerification against the passkeys the session's user has now, records the use and
// returns the passkey. The ceremony must have been begun by the same session. Once the assertion is
// verified, a refusal (counter, recording the use) still returns the passkey along with the error, so
// the audit record can name it; any earlier error returns none. It creates no session and leaves the
// failed-attempt count and MFA alone.
func (a *App) FinishPasskeyVerification(rctx request.CTX, session *model.Session, ceremonyID string, credential []byte) (*model.Passkey, error) {
	const where = "FinishPasskeyVerification"

	invalidCeremony := func() *model.AppError {
		return model.NewAppError(where, "app.passkey.ceremony_invalid.app_error", nil, "", http.StatusBadRequest)
	}
	token, appErr := a.ConsumeTokenOnce(model.TokenTypePasskeyVerification, ceremonyID)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, invalidCeremony()
		}
		return nil, model.NewAppError(where, "app.passkey.finish_verification.app_error", nil, "", http.StatusInternalServerError).Wrap(appErr)
	}
	var ceremony passkeyCeremony
	if token.IsExpired() || json.Unmarshal([]byte(token.Extra), &ceremony) != nil || ceremony.SessionData == nil ||
		ceremony.UserID != session.UserId || ceremony.SessionID != session.Id {
		return nil, invalidCeremony()
	}

	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return nil, model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}
	user, appErr := a.GetUser(rctx, session.UserId)
	if appErr != nil {
		return nil, appErr
	}
	passkeys, err := a.GetPasskeysForUser(user.Id)
	if err != nil {
		return nil, err
	}
	rp, err := a.passkeyRelyingParty()
	if err != nil {
		return nil, err
	}
	// A user's passkeys share one user handle, but passkeys saved before that was enforced may each
	// carry their own, and the library refuses an assertion whose handle is not the one it is told, so
	// validate against the presented passkey alone. Looking it up among the user's own passkeys is what
	// refuses any other credential.
	var passkey *model.Passkey
	for _, p := range passkeys {
		if bytes.Equal(p.CredentialId, parsed.RawID) {
			passkey = p
			break
		}
	}
	if passkey == nil {
		return nil, model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusUnauthorized)
	}
	sessionData := *ceremony.SessionData
	sessionData.UserID = passkey.UserHandle
	cred, err := rp.ValidateLogin(&passkeyUser{user: user, handle: passkey.UserHandle, passkeys: []*model.Passkey{passkey}}, sessionData, parsed)
	if err != nil {
		return nil, model.NewAppError(where, "app.passkey.invalid_credential.app_error", nil, "", http.StatusUnauthorized).Wrap(err)
	}

	if appErr := checkPasskeyCounter(where, parsed, cred, passkey); appErr != nil {
		return passkey, appErr
	}
	return passkey, a.recordPasskeyUse(where, passkey, cred)
}
