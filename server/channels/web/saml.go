// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const maxSAMLResponseSize = 2 * 1024 * 1024 // 2MB

// maxRelayStatePropsSize is a sanity bound on the signed relayProps payload size. It isn't tied
// to any storage constraint (RelayState is no longer persisted) - it just keeps a maliciously
// large redirect_to from bloating the RelayState round-tripped through the IdP indefinitely.
const maxRelayStatePropsSize = 4096

func (w *Web) InitSaml() {
	w.MainRouter.Handle("/login/sso/saml", w.APIHandler(loginWithSaml)).Methods(http.MethodGet)
	w.MainRouter.Handle("/login/sso/saml", w.APIHandlerTrustRequester(completeSaml)).Methods(http.MethodPost)
}

func loginWithSaml(c *Context, w http.ResponseWriter, r *http.Request) {
	samlInterface := c.App.Saml()

	if samlInterface == nil {
		c.Err = model.NewAppError("loginWithSaml", "api.user.saml.not_available.app_error", nil, "", http.StatusFound)
		return
	}

	tokenID := r.URL.Query().Get("t")
	inviteId := r.URL.Query().Get("id")

	action := r.URL.Query().Get("action")
	isMobile := action == model.OAuthActionMobile
	redirectURL := html.EscapeString(r.URL.Query().Get("redirect_to"))
	// Optional SAML challenge parameters for mobile code-exchange
	state := r.URL.Query().Get("state")
	codeChallenge := r.URL.Query().Get("code_challenge")
	codeChallengeMethod := r.URL.Query().Get("code_challenge_method")
	relayProps := map[string]string{}
	relayState := ""

	if action != "" {
		if tokenID != "" {
			relayProps["invite_token"] = tokenID
		} else if inviteId != "" {
			relayProps["invite_id"] = inviteId
		}
		relayProps["action"] = action
		if action == model.OAuthActionEmailToSSO {
			relayProps["email_token"] = r.URL.Query().Get("email_token")
		}
	}

	if redirectURL != "" {
		if isMobile && !utils.IsValidMobileAuthRedirectURL(c.App.Config(), redirectURL) {
			invalidSchemeErr := model.NewAppError("loginWithOAuth", "api.invalid_custom_url_scheme", nil, "", http.StatusBadRequest)
			utils.RenderMobileError(c.App.Config(), w, invalidSchemeErr, redirectURL)
			return
		}
		relayProps["redirect_to"] = redirectURL
	}

	// Forward SAML challenge values via RelayState so the complete step can prefer code-exchange
	if isMobile {
		if state != "" {
			relayProps["state"] = state
		}
		if codeChallenge != "" {
			relayProps["code_challenge"] = codeChallenge
		}
		if codeChallengeMethod != "" {
			relayProps["code_challenge_method"] = codeChallengeMethod
		}
	}

	desktopToken := r.URL.Query().Get("desktop_token")
	if desktopToken != "" {
		relayProps["desktop_token"] = desktopToken
	}

	relayProps[model.UserAuthServiceIsMobile] = strconv.FormatBool(isMobile)

	if len(relayProps) > 0 {
		if size := len(model.MapToJSON(relayProps)); size > maxRelayStatePropsSize {
			c.Err = model.NewAppError("loginWithSaml", "api.user.saml.relay_state_too_long.app_error", nil, "", http.StatusBadRequest)
			return
		}

		relayState = model.SignSamlRelayState(c.App.SamlRelayStateSigningKey(), relayProps)
	}

	data, err := samlInterface.BuildRequest(c.AppContext, relayState)
	if err != nil {
		c.Err = err
		return
	}
	w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
	http.Redirect(w, r, data.URL, http.StatusFound)
}

// samlPendingSignInResume is where completeSaml would have sent the person,
// for a sign-in that first owes a second step.
func samlPendingSignInResume(c *Context, relayProps map[string]string, redirectURL string, hasRedirectURL bool) model.PendingSignInResume {
	action := relayProps["action"]
	isMobile := action == model.OAuthActionMobile
	if desktopToken := relayProps["desktop_token"]; desktopToken != "" {
		return model.PendingSignInResume{
			Flow:              model.PendingSignInFlowDesktop,
			RedirectURL:       c.GetSiteURLHeader() + "/login/desktop",
			DesktopRedirectTo: relayProps["redirect_to"],
			IsDesktopDev:      strings.HasPrefix(desktopToken, "dev-"),
		}
	}
	if isMobile && hasRedirectURL {
		if relayProps["code_challenge"] != "" && c.App.Config().FeatureFlags.MobileSSOCodeExchange {
			return model.PendingSignInResume{
				Flow:                model.PendingSignInFlowMobileCode,
				RedirectURL:         redirectURL,
				State:               relayProps["state"],
				CodeChallenge:       relayProps["code_challenge"],
				CodeChallengeMethod: relayProps["code_challenge_method"],
			}
		}
		return model.PendingSignInResume{Flow: model.PendingSignInFlowMobile, RedirectURL: redirectURL, IsMobile: true, IsSaml: true}
	}

	resume := model.PendingSignInResume{Flow: model.PendingSignInFlowWeb, RedirectURL: redirectURL, IsMobile: isMobile, IsSaml: true}
	if !hasRedirectURL {
		resume.RedirectURL = c.GetSiteURLHeader()
		if action == model.OAuthActionEmailToSSO {
			resume.RedirectURL += "/login?extra=signin_change"
		}
	}
	return resume
}

func completeSaml(c *Context, w http.ResponseWriter, r *http.Request) {
	samlInterface := c.App.Saml()

	if samlInterface == nil {
		c.Err = model.NewAppError("completeSaml", "api.user.saml.not_available.app_error", nil, "", http.StatusFound)
		return
	}

	// Validate that the user is with SAML and all that
	encodedXML := r.FormValue("SAMLResponse")
	relayState := r.FormValue("RelayState")

	relayProps := make(map[string]string)
	if relayState != "" {
		props, err := model.VerifySamlRelayState(c.App.SamlRelayStateSigningKey(), relayState)
		if err != nil {
			c.Err = model.NewAppError("completeSaml", "api.user.authorize_oauth_user.invalid_state.app_error", nil, "", http.StatusFound).Wrap(err)
			return
		}
		relayProps = props
	}

	auditRec := c.MakeAuditRecord(model.AuditEventCompleteSaml, model.AuditStatusFail)
	defer c.LogAuditRec(auditRec)
	c.LogAudit("attempt")

	action := relayProps["action"]
	auditRec.AddMeta("action", action)

	isMobile := action == model.OAuthActionMobile
	redirectURL := ""
	hasRedirectURL := false
	if val, ok := relayProps["redirect_to"]; ok {
		redirectURL = val
		hasRedirectURL = val != ""
	}
	redirectURL = fullyQualifiedRedirectURL(c.GetSiteURLHeader(), redirectURL, c.App.Config().NativeAppSettings.AppCustomURLSchemes)

	handleError := func(err *model.AppError) {
		if isMobile && hasRedirectURL {
			err.Translate(c.AppContext.T)
			utils.RenderMobileError(c.App.Config(), w, err, redirectURL)
		} else {
			c.Err = err
			c.Err.StatusCode = http.StatusFound
		}
	}

	if len(encodedXML) > maxSAMLResponseSize {
		err := model.NewAppError("completeSaml", "api.user.authorize_oauth_user.saml_response_too_long.app_error", nil, "SAML response is too long", http.StatusBadRequest)
		handleError(err)
		return
	}

	user, assertion, userCreated, err := samlInterface.DoLogin(c.AppContext, encodedXML, relayProps)
	if user != nil {
		auditRec.AddMeta("obtained_user_id", user.Id)
		auditRec.AddMeta("obtained_user_email", user.Email)
	}
	auditRec.AddMeta("user_created", userCreated)
	if err != nil {
		c.LogAudit("fail")
		handleError(err)
		return
	}

	authErr := c.App.CheckUserAllAuthenticationCriteria(c.AppContext, user, "")
	if authErr != nil {
		handleError(model.AsAppError(authErr))
		return
	}

	switch action {
	case model.OAuthActionSignup:
		inviteToken := relayProps["invite_token"]
		inviteId := relayProps["invite_id"]
		if err = c.App.AddUserToTeamByInviteIfNeeded(c.AppContext, user, inviteToken, inviteId); err != nil {
			c.LogErrorByCode(err)
			break
		}
	case model.OAuthActionEmailToSSO:
		if revokeErr := c.App.RevokeAllSessions(c.AppContext, user.Id); revokeErr != nil {
			c.SetError(revokeErr)
			return
		}
		auditRec.AddMeta("revoked_user_id", user.Id)
		auditRec.AddMeta("revoked", "Revoked all sessions for user")

		c.LogAuditWithUserId(user.Id, "Revoked all sessions for user")
		c.App.Srv().Go(func() {
			if err := c.App.Srv().EmailService.SendSignInChangeEmail(user.Email, strings.Title(model.UserAuthServiceSaml)+" SSO", user.Locale, c.App.GetSiteURL()); err != nil {
				c.LogErrorByCode(model.NewAppError("SendSignInChangeEmail", "api.user.send_sign_in_change_email_and_forget.error", nil, "", http.StatusInternalServerError).Wrap(err))
			}
		})
	}

	pluginContext := &plugin.Context{
		RequestId:      c.AppContext.RequestId(),
		SessionId:      c.AppContext.Session().Id,
		IPAddress:      c.AppContext.IPAddress(),
		AcceptLanguage: c.AppContext.AcceptLanguage(),
		UserAgent:      c.AppContext.UserAgent(),
	}

	var hookErr error
	c.App.Channels().RunMultiHook(func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		hookErr = hooks.OnSAMLLogin(pluginContext, user, assertion)
		return hookErr == nil
	}, plugin.OnSAMLLoginID)
	if hookErr != nil {
		handleError(model.NewAppError("completeSaml", "api.user.authorize_oauth_user.saml_hook_error.app_error", nil, "", http.StatusInternalServerError).Wrap(hookErr))
		return
	}

	c.LogAuditWithUserId(user.Id, "obtained user")

	desktopToken := relayProps["desktop_token"]
	signIn := c.App.SamlSignInRecord(c.AppContext, assertion)

	paused, pauseErr := pauseForSecondStep(c, w, r, user, signIn, samlPendingSignInResume(c, relayProps, redirectURL, hasRedirectURL), desktopToken)
	if pauseErr != nil {
		handleError(pauseErr)
		return
	}
	if paused {
		auditRec.Success()
		auditRec.AddMeta("second_step_owed", true)
		c.LogAuditWithUserId(user.Id, "second step owed")
		return
	}

	// If it's a desktop login we generate a token and redirect to another endpoint to handle session creation
	if desktopToken != "" {
		serverToken, serverTokenErr := c.App.GenerateAndSaveDesktopToken(time.Now().Unix(), user, signIn)
		if serverTokenErr != nil {
			handleError(serverTokenErr)
			return
		}

		queryString := map[string]string{
			"client_token": desktopToken,
			"server_token": *serverToken,
		}
		if val, ok := relayProps["redirect_to"]; ok {
			queryString["redirect_to"] = val
		}
		if strings.HasPrefix(desktopToken, "dev-") {
			queryString["isDesktopDev"] = "true"
		}

		redirectURL = utils.AppendQueryParamsToURL(c.GetSiteURLHeader()+"/login/desktop", queryString)
		http.Redirect(w, r, redirectURL, http.StatusFound)
		return
	}

	// Decide between legacy token-in-URL vs SAML code-exchange for mobile
	samlState := relayProps["state"]
	samlChallenge := relayProps["code_challenge"]
	samlMethod := relayProps["code_challenge_method"]

	if isMobile && hasRedirectURL && samlChallenge != "" && c.App.Config().FeatureFlags.MobileSSOCodeExchange {
		// Issue one-time login_code bound to user and SAML challenge values; do not create a session here
		extraProps := map[string]string{
			"user_id":               user.Id,
			"state":                 samlState,
			"code_challenge":        samlChallenge,
			"code_challenge_method": samlMethod,
		}
		if rec := c.App.EncodeHandoffSignInRecord(signIn); rec != "" {
			extraProps[app.HandoffSignInRecordKey] = rec
		}
		extra := model.MapToJSON(extraProps)

		var code *model.Token
		code, err = c.App.CreateSamlRelayToken(model.TokenTypeSSOCodeExchange, extra)
		if err != nil {
			handleError(model.NewAppError("completeSaml", "app.recover.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err))
			return
		}

		redirectURL = utils.AppendQueryParamsToURL(redirectURL, map[string]string{
			"login_code": code.Token,
			"srv":        c.App.GetSiteURL(), // Server URL for mobile client verification
		})
		utils.RenderMobileAuthComplete(w, redirectURL)
		return
	}

	// Legacy: create a session and attach tokens (web/mobile without SAML code exchange)
	session, err := c.App.DoLogin(c.AppContext, w, r, user, model.LoginOptions{
		IsMobile: isMobile,
		IsSaml:   true,
		SignIn:   signIn,
	})
	if err != nil {
		handleError(err)
		return
	}
	c.AppContext = c.AppContext.WithSession(session)

	auditRec.Success()
	c.LogAuditWithUserId(user.Id, "success")
	c.App.AttachSessionCookies(c.AppContext, w, r)

	if hasRedirectURL {
		if isMobile {
			// Mobile clients with redirect url support
			// Always add tokens for mobile in legacy path (we only reach here if code-exchange was skipped)
			redirectURL = utils.AppendQueryParamsToURL(redirectURL, map[string]string{
				model.SessionCookieToken: c.AppContext.Session().Token,
				model.SessionCookieCsrf:  c.AppContext.Session().GetCSRF(),
				"srv":                    c.App.GetSiteURL(), // Server URL for mobile client verification (config-based, not request Host)
			})
			utils.RenderMobileAuthComplete(w, redirectURL)
		} else {
			http.Redirect(w, r, redirectURL, http.StatusFound)
		}
		return
	}

	switch action {
	// Mobile clients with web view implementation
	case model.OAuthActionMobile:
		ReturnStatusOK(w)
	case model.OAuthActionEmailToSSO:
		http.Redirect(w, r, c.GetSiteURLHeader()+"/login?extra=signin_change", http.StatusFound)
	default:
		http.Redirect(w, r, c.GetSiteURLHeader(), http.StatusFound)
	}
}
