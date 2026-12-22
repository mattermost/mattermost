// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

// The Emergency access policy: named accounts with a password of their own
// sign in with it and an authenticator app code, whatever the other policies,
// providers and MFA settings say.

func (a *App) getEmergencyAccessPolicy(where string) (*model.AuthenticationPolicy, error) {
	policy, err := a.Srv().Store().AuthenticationPolicy().GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.authentication_policy.not_found.app_error", nil, "", http.StatusNotFound).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.authentication_policy.get.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return policy, nil
}

// emergencyAccessAccount says whether an account can use emergency access:
// it is active and has a password of its own and an authenticator app.
func emergencyAccessAccount(user *model.User) *model.EmergencyAccessAccount {
	account := &model.EmergencyAccessAccount{
		UserId:           user.Id,
		Username:         user.Username,
		Active:           user.DeleteAt == 0,
		HasPassword:      hasOwnPassword(user),
		AuthenticatorApp: user.MfaActive,
	}
	account.Ready = account.Active && account.HasPassword && account.AuthenticatorApp
	return account
}

func hasOwnPassword(user *model.User) bool {
	return user.AuthService == "" && user.Password != "" && !user.IsBot && !user.IsRemote()
}

// GetEmergencyAccessAccounts lists the accounts the Emergency access policy
// names, in its order, and whether each can use it. An account that no longer
// exists is listed by its ID and is not ready.
func (a *App) GetEmergencyAccessAccounts(rctx request.CTX) ([]*model.EmergencyAccessAccount, error) {
	const where = "GetEmergencyAccessAccounts"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	policy, err := a.getEmergencyAccessPolicy(where)
	if err != nil {
		return nil, err
	}
	users, err := a.Srv().Store().User().GetMany(rctx, policy.NamedAccountIds)
	if err != nil && !isStoreErr[*store.ErrNotFound](err) {
		return nil, model.NewAppError(where, "app.emergency_access.get_accounts.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	byID := make(map[string]*model.User, len(users))
	for _, user := range users {
		byID[user.Id] = user
	}
	accounts := make([]*model.EmergencyAccessAccount, 0, len(policy.NamedAccountIds))
	for _, id := range policy.NamedAccountIds {
		if user, ok := byID[id]; ok {
			accounts = append(accounts, emergencyAccessAccount(user))
		} else {
			accounts = append(accounts, &model.EmergencyAccessAccount{UserId: id})
		}
	}
	return accounts, nil
}

// UpdateEmergencyAccessPolicy changes the Emergency access policy. The caller
// checks that the session is a system admin's. Turning it off and nothing
// else needs no license, so an expired or lower license still allows it.
func (a *App) UpdateEmergencyAccessPolicy(rctx request.CTX, patch *model.EmergencyAccessPolicyPatch) (*model.AuthenticationPolicy, error) {
	const where = "UpdateEmergencyAccessPolicy"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	if appErr := patch.IsValid(); appErr != nil {
		return nil, appErr
	}
	old, err := a.getEmergencyAccessPolicy(where)
	if err != nil {
		return nil, err
	}
	policy := patch.ApplyTo(old)
	unchanged := (&model.EmergencyAccessPolicyPatch{
		Mode:               old.Mode,
		NamedAccountIds:    old.NamedAccountIds,
		AllowedProviderIds: old.AllowedProviderIds,
	}).ApplyTo(old)
	if !policy.OnlyTurnsOff(unchanged) {
		if !model.AuthenticationPoliciesLicensed(a.Srv().License()) {
			return nil, model.NewAppError(where, "app.authentication_policy.license.app_error", nil, "", http.StatusForbidden)
		}
		if a.Srv().AuthenticationPolicy == nil {
			return nil, model.NewAppError(where, "app.authentication_policy.unavailable.app_error", nil, "", http.StatusNotImplemented)
		}
		if err = a.checkEmergencyAccounts(rctx, where, policy.NamedAccountIds); err != nil {
			return nil, err
		}
	}
	policy.UpdateAt = model.GetMillis()
	updated, err := a.Srv().Store().AuthenticationPolicy().UpdateEmergencyAccess(policy)
	if err != nil {
		return nil, model.NewAppError(where, "app.authentication_policy.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.authenticationPoliciesChanged(rctx)
	return updated, nil
}

// checkEmergencyAccounts refuses an account that cannot have a password of
// its own: one that signs in with single sign-on or AD/LDAP, a bot, a remote
// or deactivated account, or one that does not exist.
func (a *App) checkEmergencyAccounts(rctx request.CTX, where string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	users, err := a.Srv().Store().User().GetMany(rctx, ids)
	if err != nil && !isStoreErr[*store.ErrNotFound](err) {
		return model.NewAppError(where, "app.emergency_access.get_accounts.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	for _, id := range ids {
		i := slices.IndexFunc(users, func(u *model.User) bool { return u.Id == id })
		if i < 0 {
			return model.NewAppError(where, "app.emergency_access.account_not_found.app_error", nil, "user_id="+id, http.StatusBadRequest)
		}
		user := users[i]
		if user.DeleteAt != 0 || user.AuthService != "" || user.IsBot || user.IsRemote() {
			return model.NewAppError(where, "app.emergency_access.account_not_eligible.app_error", map[string]any{"Username": user.Username}, "user_id="+id, http.StatusBadRequest)
		}
	}
	return nil
}

// IssueEmergencySetupLink issues a one-time link that sets up an authenticator
// app for an account the Emergency access policy names. It replaces the
// account's links that were not used. The caller checks that the session is a
// system admin's. The link is returned once and only its digest is kept.
func (a *App) IssueEmergencySetupLink(rctx request.CTX, r *http.Request, userID, issuedBy string) (*model.EmergencySetupLinkIssue, error) {
	const where = "IssueEmergencySetupLink"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	policy, err := a.getEmergencyAccessPolicy(where)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(policy.NamedAccountIds, userID) {
		return nil, model.NewAppError(where, "app.emergency_access.not_listed.app_error", nil, "", http.StatusBadRequest)
	}
	user, err := a.Srv().Store().User().Get(rctx, userID)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, model.NewAppError(where, "app.emergency_access.account_not_found.app_error", nil, "user_id="+userID, http.StatusBadRequest).Wrap(err)
		}
		return nil, model.NewAppError(where, "app.emergency_access.get_accounts.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if user.DeleteAt != 0 || !hasOwnPassword(user) {
		return nil, model.NewAppError(where, "app.emergency_access.account_not_eligible.app_error", map[string]any{"Username": user.Username}, "", http.StatusBadRequest)
	}
	if user.MfaActive {
		return nil, model.NewAppError(where, "app.emergency_access.already_set_up.app_error", nil, "", http.StatusBadRequest)
	}

	token, err := newSignInToken(model.EmergencySetupTokenBytes)
	if err != nil {
		return nil, model.NewAppError(where, "app.emergency_access.issue.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	now := model.GetMillis()
	link := &model.EmergencySetupLink{
		Id:        model.PendingSignInDigest(token),
		UserId:    user.Id,
		IssuedBy:  issuedBy,
		CreateAt:  now,
		ExpiresAt: now + model.EmergencySetupLinkLifetime.Milliseconds(),
	}
	if err := a.Srv().Store().EmergencySetupLink().Save(link); err != nil {
		return nil, model.NewAppError(where, "app.emergency_access.issue.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.recordEmergencySetupEvent(rctx, r, model.SignInEventTypeEmergencySetupIssued, user.Id)
	a.notifyEmergencyAccess(rctx, user, issuedBy, utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader), func(T i18n.TranslateFunc, params map[string]any) string {
		return T("app.emergency_access.notify.setup_issued", params)
	})
	return &model.EmergencySetupLinkIssue{
		Link:      a.GetSiteURL() + model.EmergencySetupPagePath + "?token=" + url.QueryEscape(token),
		ExpiresAt: link.ExpiresAt,
	}, nil
}

func emergencySetupLinkInvalid(where string) error {
	return model.NewAppError(where, "app.emergency_access.setup_link_invalid.app_error", nil, "", http.StatusBadRequest)
}

func emergencyTooManyAttempts(where string) error {
	return model.NewAppError(where, "app.emergency_access.too_many_attempts.app_error", nil, "", http.StatusTooManyRequests)
}

// emergencySetupAccount reads the account a setup link is for again and
// checks it can still be set up: it is named, active, has a password of its
// own and no authenticator app yet.
func (a *App) emergencySetupAccount(rctx request.CTX, where, userID string) (*model.User, error) {
	policy, err := a.getEmergencyAccessPolicy(where)
	if err != nil {
		return nil, err
	}
	user, err := a.Srv().Store().User().Get(rctx, userID)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			return nil, emergencySetupLinkInvalid(where)
		}
		return nil, model.NewAppError(where, "app.emergency_access.get_accounts.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if !slices.Contains(policy.NamedAccountIds, user.Id) || user.DeleteAt != 0 || !hasOwnPassword(user) || user.MfaActive {
		return nil, emergencySetupLinkInvalid(where)
	}
	return user, nil
}

// RedeemEmergencySetupLink uses a setup link, once, and starts setting up the
// account's authenticator app. It needs no session and creates none.
func (a *App) RedeemEmergencySetupLink(rctx request.CTX, r *http.Request, token string) (*model.EmergencySetupStart, error) {
	const where = "RedeemEmergencySetupLink"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, err
	}
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if !a.Srv().emergencyAttempts.claim(ip) {
		return nil, emergencyTooManyAttempts(where)
	}
	failed := false
	defer func() {
		if !failed {
			a.Srv().emergencyAttempts.giveBack(ip)
		}
	}()
	confirmToken, err := newSignInToken(model.EmergencySetupTokenBytes)
	if err != nil {
		return nil, model.NewAppError(where, "app.emergency_access.redeem.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	now := model.GetMillis()
	confirmExpiresAt := now + model.EmergencySetupConfirmLifetime.Milliseconds()
	link, err := a.Srv().Store().EmergencySetupLink().Redeem(model.PendingSignInDigest(token), now, model.PendingSignInDigest(confirmToken), confirmExpiresAt)
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) || token == "" {
			failed = true
			return nil, emergencySetupLinkInvalid(where)
		}
		return nil, model.NewAppError(where, "app.emergency_access.redeem.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	user, err := a.emergencySetupAccount(rctx, where, link.UserId)
	if err != nil {
		return nil, err
	}
	secret, err := a.ch.srv.userService.GenerateMfaSecret(user)
	if err != nil {
		return nil, model.NewAppError(where, "mfa.generate_qr_code.create_code.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	a.recordEmergencySetupEvent(rctx, r, model.SignInEventTypeEmergencySetupRedeemed, user.Id)
	a.notifyEmergencyAccess(rctx, user, "", ip, func(T i18n.TranslateFunc, params map[string]any) string {
		return T("app.emergency_access.notify.setup_redeemed", params)
	})
	return &model.EmergencySetupStart{
		Secret:           secret.Secret,
		QRCode:           secret.QRCode,
		ConfirmToken:     confirmToken,
		ConfirmExpiresAt: confirmExpiresAt,
	}, nil
}

// ConfirmEmergencySetup turns on the authenticator app a redeemed setup link
// started, with a code from it. It needs no session and creates none.
func (a *App) ConfirmEmergencySetup(rctx request.CTX, r *http.Request, confirmToken, code string) error {
	const where = "ConfirmEmergencySetup"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return err
	}
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if !a.Srv().emergencyAttempts.claim(ip) {
		return emergencyTooManyAttempts(where)
	}
	failed := false
	defer func() {
		if !failed {
			a.Srv().emergencyAttempts.giveBack(ip)
		}
	}()
	digest := model.PendingSignInDigest(confirmToken)
	link, err := a.Srv().Store().EmergencySetupLink().GetByConfirmDigest(digest, model.GetMillis())
	if err != nil {
		if isStoreErr[*store.ErrNotFound](err) {
			failed = true
			return emergencySetupLinkInvalid(where)
		}
		return model.NewAppError(where, "app.emergency_access.redeem.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	user, err := a.emergencySetupAccount(rctx, where, link.UserId)
	if err != nil {
		return err
	}
	if err := a.ch.srv.userService.ActivateMfa(user, code); err != nil {
		if errors.Is(err, mfa.InvalidToken) {
			failed = true
			return model.NewAppError(where, "mfa.activate.bad_token.app_error", nil, "", http.StatusUnauthorized)
		}
		return model.NewAppError(where, "mfa.activate.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	a.InvalidateCacheForUser(user.Id)
	if err := a.Srv().Store().EmergencySetupLink().Complete(link.Id, digest); err != nil && !isStoreErr[*store.ErrNotFound](err) {
		rctx.Logger().Warn("Failed to close an emergency setup link after its authenticator app was set up", mlog.String("user_id", user.Id), mlog.Err(err))
	}

	a.recordEmergencySetupEvent(rctx, r, model.SignInEventTypeEmergencySetupCompleted, user.Id)
	a.notifyEmergencyAccess(rctx, user, "", ip, func(T i18n.TranslateFunc, params map[string]any) string {
		return T("app.emergency_access.notify.setup_completed", params)
	})
	return nil
}

func (a *App) recordEmergencySetupEvent(rctx request.CTX, r *http.Request, eventType, userID string) {
	a.RecordSignInEvent(rctx, r, false, model.SignInEvent{
		EventType: eventType,
		Result:    model.SignInResultSuccess,
		UserId:    userID,
	})
}

const emergencyInvalidCredentials = "api.user.login.emergency.invalid_credentials.app_error"

// AuthenticateEmergencySignIn checks a sign-in at the emergency access link:
// the password of an account the enforced Emergency access policy names and
// a code from its authenticator app, always. It does not read the email and
// username sign-in settings, the MFA settings or the failed attempts of the
// account: failures are limited by network address instead. Every refusal is
// the same and costs a password check, so it reveals neither which accounts
// exist nor whether a password is right; the Sign-in Log has the reason. A
// refusal still returns the account, if found, for the audit record.
func (a *App) AuthenticateEmergencySignIn(rctx request.CTX, r *http.Request, loginID, password, code string) (*model.User, *model.SignInRecord, error) {
	const where = "AuthenticateEmergencySignIn"
	if err := a.checkAuthPoliciesEnabled(where); err != nil {
		return nil, nil, err
	}
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	if !a.Srv().emergencyAttempts.claim(ip) {
		return nil, nil, emergencyTooManyAttempts(where)
	}
	failed := false
	claimedAccount := ""
	defer func() {
		if !failed {
			a.Srv().emergencyAttempts.giveBack(ip)
			if claimedAccount != "" {
				a.Srv().emergencyAttempts.giveBackAccount(claimedAccount)
			}
		}
	}()

	policies, err := a.Srv().authenticationPolicies()
	if err != nil {
		return nil, nil, signInUndecided(err)
	}

	var user *model.User
	refuse := func(reason string) (*model.User, *model.SignInRecord, error) {
		failed = true
		userID := model.SignInEventUnknownAccount
		if user != nil {
			userID = user.Id
		}
		a.RecordSignInEvent(rctx, r, utils.IsMobileRequest(r), model.SignInEvent{
			Result:         model.SignInResultRefused,
			Reason:         reason,
			UserId:         userID,
			ProviderId:     model.SignInProviderEmail,
			CredentialType: model.SignInCredentialPassword,
		})
		// The error ID is a literal here so i18n extraction keeps its catalog entry.
		return user, nil, model.NewAppError(where, "api.user.login.emergency.invalid_credentials.app_error", nil, "", http.StatusUnauthorized)
	}

	if loginID == "" || password == "" {
		return refuse(emergencyInvalidCredentials)
	}
	user, err = a.emergencySignInAccount(loginID)
	if err != nil {
		if !isStoreErr[*store.ErrNotFound](err) {
			return nil, nil, model.NewAppError(where, "app.emergency_access.get_accounts.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		user = nil
		checkDecoyPassword(rctx.Logger(), password)
		return refuse(emergencyInvalidCredentials)
	}
	// The account's own limit applies too, so attempts spread over addresses
	// still slow down. The refusal stays the masked one; the log has the reason.
	if !a.Srv().emergencyAttempts.claimAccount(user.Id) {
		checkDecoyPassword(rctx.Logger(), password)
		return refuse("app.emergency_access.too_many_attempts.app_error")
	}
	claimedAccount = user.Id
	if len(policies) == 0 || !isEmergencyAccount(policies[0], user.Id) || !hasOwnPassword(user) {
		checkDecoyPassword(rctx.Logger(), password)
		return refuse("api.user.login.emergency.not_allowed.app_error")
	}
	if err = a.checkUserPassword(user, password); err != nil {
		if model.AsAppError(err).StatusCode == http.StatusInternalServerError {
			return nil, nil, err
		}
		return refuse(emergencyInvalidCredentials)
	}
	if user.DeleteAt != 0 {
		return refuse("api.user.login.inactive.app_error")
	}
	if !user.MfaActive {
		return refuse("api.user.login.mfa_method_missing.app_error")
	}
	ok, err := mfa.New(a.Srv().Store().User()).ValidateToken(user, code)
	if err != nil {
		rctx.Logger().Warn("Could not check the authenticator app code of an emergency sign-in", mlog.String("user_id", user.Id), mlog.Err(err))
		return refuse("mfa.validate_token.authenticate.app_error")
	}
	if !ok {
		return refuse("api.user.check_user_mfa.bad_code.app_error")
	}
	return user, PasswordSignInRecord(user, true), nil
}

// emergencySignInAccount finds the account by email when the sign-in name has
// an @, and by username otherwise. Emergency access does not read the email
// and username sign-in settings.
func (a *App) emergencySignInAccount(loginID string) (*model.User, error) {
	if strings.Contains(loginID, "@") {
		return a.Srv().Store().User().GetByEmail(loginID)
	}
	return a.Srv().Store().User().GetByUsername(loginID)
}

func isEmergencyAccount(policy *model.AuthenticationPolicy, userID string) bool {
	return policy.BuiltIn == model.AuthenticationPolicyBuiltInEmergencyAccess &&
		policy.Mode == model.AuthenticationPolicyModeEnforced && slices.Contains(policy.NamedAccountIds, userID)
}

// isEmergencyAccessPolicy reports whether the policy id is the Emergency
// access policy on this node.
func (a *App) isEmergencyAccessPolicy(id string) bool {
	policies := a.Srv().authPolicies.get()
	return id != "" && len(policies) > 0 && policies[0].Id == id &&
		policies[0].BuiltIn == model.AuthenticationPolicyBuiltInEmergencyAccess
}

// reportEmergencySignIn audits a session the Emergency access policy admitted
// and tells the system admins. Neither is a setting.
func (a *App) reportEmergencySignIn(rctx request.CTX, r *http.Request, user *model.User, session *model.Session) {
	ip := utils.GetIPAddress(r, a.Config().ServiceSettings.TrustedProxyIPHeader)
	auditRec := a.MakeAuditRecord(rctx, model.AuditEventEmergencyAccessSignIn, model.AuditStatusSuccess)
	auditRec.AddMeta("user_id", user.Id)
	auditRec.AddMeta("session_id", session.Id)
	auditRec.AddMeta("ip_address", ip)
	a.LogAuditRec(rctx, auditRec, nil)
	a.notifyEmergencyAccess(rctx, user, "", ip, func(T i18n.TranslateFunc, params map[string]any) string {
		return T("app.emergency_access.notify.signed_in", params)
	})
}

// emergencyAccessMessage is the text of a report to a system admin, in the
// admin's language. params name the account, the actor and the address.
type emergencyAccessMessage func(T i18n.TranslateFunc, params map[string]any) string

// notifyEmergencyAccess tells every system admin, by a direct message from
// the system bot, what happened with emergency access. It runs in the
// background and does not hold up the request.
func (a *App) notifyEmergencyAccess(rctx request.CTX, account *model.User, actorID, ip string, message emergencyAccessMessage) {
	a.Srv().Go(func() {
		systemBot, appErr := a.GetSystemBot(rctx)
		if appErr != nil {
			// Another report may be creating the bot at the same moment.
			systemBot, appErr = a.GetSystemBot(rctx)
		}
		if appErr != nil {
			rctx.Logger().Error("Failed to get the system bot to report emergency access", mlog.Err(appErr))
			return
		}
		admins, err := a.Srv().Store().User().GetSystemAdminProfiles()
		if err != nil {
			rctx.Logger().Error("Failed to get the system admins to report emergency access", mlog.Err(err))
			return
		}
		actor := ""
		if actorID != "" {
			actor = "@" + actorID
			if user, err := a.Srv().Store().User().Get(rctx, actorID); err == nil {
				actor = "@" + user.Username
			}
		}
		if ip == "" {
			ip = emergencyUnknownAddress
		}
		for _, admin := range admins {
			if admin.IsBot || admin.DeleteAt != 0 {
				continue
			}
			channel, appErr := a.GetOrCreateDirectChannel(rctx, admin.Id, systemBot.UserId)
			if appErr != nil {
				rctx.Logger().Warn("Failed to get the direct channel to report emergency access", mlog.String("user_id", admin.Id), mlog.Err(appErr))
				continue
			}
			T := i18n.GetUserTranslations(admin.Locale)
			by := actor
			if by == "" {
				by = T("app.emergency_access.notify.local_mode")
			}
			post := &model.Post{
				ChannelId: channel.Id,
				UserId:    systemBot.UserId,
				Message: message(T, map[string]any{
					"Username":  account.Username,
					"Actor":     by,
					"IPAddress": ip,
				}),
			}
			if _, _, appErr := a.CreatePost(rctx, post, channel, model.CreatePostFlags{SetOnline: true}); appErr != nil {
				rctx.Logger().Warn("Failed to report emergency access to a system admin", mlog.String("user_id", admin.Id), mlog.Err(appErr))
			}
		}
	})
}

const emergencySetupLinkCleanupBatchSize = 1000

func doEmergencySetupLinkCleanup(s *Server) {
	if _, err := s.Store().EmergencySetupLink().DeleteExpired(model.GetMillis(), emergencySetupLinkCleanupBatchSize); err != nil {
		mlog.Warn("Error while cleaning up emergency setup links", mlog.Err(err))
	}
}
