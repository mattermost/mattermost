// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"crypto/subtle"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const (
	pluginHandoffCSRFCookie       = "MMPLUGINHANDOFFCSRF"
	pluginHandoffCSRFCookieMaxAge = 120 // seconds
	pluginHandoffCSRFTokenSize    = 32
)

var pluginHandoffInterstitialTmpl = template.Must(template.New("plugin_auth_handoff").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Title}}</title>
<style>
  body {
    margin: 0;
    padding: 24px;
    background-color: #f4f5f7;
    color: #1e325c;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: calc(100vh - 48px);
  }
  .card {
    background: #ffffff;
    border-radius: 8px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
    max-width: 480px;
    width: 100%;
    padding: 32px;
    box-sizing: border-box;
  }
  h1 {
    font-size: 20px;
    line-height: 28px;
    margin: 0 0 16px;
    font-weight: 600;
  }
  p {
    font-size: 14px;
    line-height: 22px;
    margin: 0 0 16px;
    color: #3f4350;
    word-break: break-word;
  }
  .warning {
    font-size: 13px;
    color: #5d6474;
    margin-bottom: 24px;
  }
  button {
    background-color: #1c58d9;
    color: #ffffff;
    border: 0;
    border-radius: 4px;
    padding: 10px 20px;
    font-size: 14px;
    font-weight: 600;
    cursor: pointer;
  }
  button:hover {
    background-color: #1648b3;
  }
  label {
    display: block;
    font-size: 14px;
    font-weight: 600;
    margin-bottom: 8px;
  }
  input[type="text"] {
    display: block;
    box-sizing: border-box;
    width: 100%;
    padding: 8px 12px;
    margin-bottom: 16px;
    font-size: 16px;
    letter-spacing: 2px;
    border: 1px solid #c7cad1;
    border-radius: 4px;
  }
</style>
</head>
<body>
  <main class="card">
    <h1>{{.Title}}</h1>
    <p>{{.Prompt}}</p>
    <p class="warning">{{.Warning}}</p>
    <form method="POST" action="{{.ActionPath}}">
      <input type="hidden" name="token" value="{{.Token}}">
      <input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
      <label for="code">{{.CodeLabel}}</label>
      <input type="text" id="code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required autofocus>
      <button type="submit">{{.ButtonLabel}}</button>
    </form>
  </main>
</body>
</html>
`))

var pluginHandoffErrorTmpl = template.Must(template.New("plugin_auth_handoff_error").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>{{.Title}}</title>
<style>
  body {
    margin: 0;
    padding: 24px;
    background-color: #f4f5f7;
    color: #1e325c;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: calc(100vh - 48px);
  }
  .card {
    background: #ffffff;
    border-radius: 8px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
    max-width: 480px;
    width: 100%;
    padding: 32px;
    box-sizing: border-box;
  }
  h1 {
    font-size: 20px;
    line-height: 28px;
    margin: 0 0 16px;
    font-weight: 600;
  }
  p {
    font-size: 14px;
    line-height: 22px;
    margin: 0;
    color: #3f4350;
    word-break: break-word;
  }
</style>
</head>
<body>
  <main class="card">
    <h1>{{.Title}}</h1>
    <p>{{.Message}}</p>
  </main>
</body>
</html>
`))

func (w *Web) InitPluginAuthHandoff() {
	w.MainRouter.Handle("/auth/plugin_handoff", w.APIHandler(getPluginAuthHandoff)).Methods(http.MethodGet)
	// POST comes from the interstitial HTML form with an unauthenticated browser
	// session (or existing browser session) and is protected by our double-submit
	// CSRF cookie + form token check.
	w.MainRouter.Handle("/auth/plugin_handoff", w.APIHandlerTrustRequester(consumePluginAuthHandoff)).Methods(http.MethodPost)
}

func setPluginHandoffSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func pluginHandoffActionPath(config *model.Config) string {
	subpath, _ := utils.GetSubpathFromConfig(config)
	return path.Join(subpath, "auth/plugin_handoff")
}

func pluginHandoffCSRFCookieName(tokenStr string) string {
	return pluginHandoffCSRFCookie + "_" + tokenDigest(tokenStr)
}

func setPluginHandoffCSRFCookie(c *Context, w http.ResponseWriter, r *http.Request, tokenStr, value string, maxAge int) {
	cookie := &http.Cookie{
		Name:     pluginHandoffCSRFCookieName(tokenStr),
		Value:    value,
		Path:     pluginHandoffActionPath(c.App.Config()),
		Domain:   c.App.GetCookieDomain(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   app.GetProtocol(r) == "https",
		SameSite: http.SameSiteLaxMode,
	}
	if maxAge > 0 {
		cookie.Expires = time.Now().Add(time.Duration(maxAge) * time.Second)
	}
	http.SetCookie(w, cookie)
}

func pluginHandoffSiteName(c *Context) string {
	if c.App.Config().TeamSettings.SiteName != nil && *c.App.Config().TeamSettings.SiteName != "" {
		return *c.App.Config().TeamSettings.SiteName
	}
	return "Mattermost"
}

func pluginHandoffDisplayTarget(targetPath string) string {
	if u, err := url.Parse(targetPath); err == nil && u.Path != "" {
		return u.Path
	}
	return targetPath
}

func renderPluginHandoffError(c *Context, w http.ResponseWriter, statusCode int, title, message string) {
	setPluginHandoffSecurityHeaders(w)
	w.WriteHeader(statusCode)
	err := pluginHandoffErrorTmpl.Execute(w, struct {
		Title   string
		Message string
	}{
		Title:   title,
		Message: message,
	})
	if err != nil {
		c.Logger.Warn("Failed to render plugin auth handoff error page", mlog.Err(err))
	}
}

func renderDifferentUserError(c *Context, w http.ResponseWriter, currentSession *model.Session, targetUser *model.User) {
	currentUsername := currentSession.UserId
	if currentUser, err := c.App.GetUser(c.AppContext, currentSession.UserId); err == nil && currentUser.Username != "" {
		currentUsername = currentUser.Username
	}
	renderPluginHandoffError(
		c,
		w,
		http.StatusConflict,
		c.AppContext.T("web.plugin_auth_handoff.different_user.title"),
		c.AppContext.T("web.plugin_auth_handoff.different_user.message", map[string]any{
			"SiteName":        pluginHandoffSiteName(c),
			"CurrentUsername": currentUsername,
			"TargetUsername":  targetUser.Username,
		}),
	)
}

func getPluginAuthHandoff(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventConsumePluginAuthHandoff, model.AuditStatusFail)
	auditRec.AddMeta("login_method", "plugin_auth_handoff")
	auditRec.AddMeta("http_method", http.MethodGet)
	defer c.LogAuditRec(auditRec)

	if !c.App.Config().FeatureFlags.PluginAuthHandoff {
		auditRec.AddMeta("outcome", "feature_disabled")
		auditRec.AddErrorCode(http.StatusNotImplemented)
		renderPluginHandoffError(
			c,
			w,
			http.StatusNotImplemented,
			c.AppContext.T("web.plugin_auth_handoff.disabled.title"),
			c.AppContext.T("web.plugin_auth_handoff.disabled.message"),
		)
		return
	}

	if c.App.Srv().RateLimiter != nil {
		rateLimitKey := c.App.Srv().RateLimiter.GenerateKey(r)
		if c.App.Srv().RateLimiter.RateLimitWriter(r.Context(), rateLimitKey, w) {
			auditRec.AddMeta("outcome", "rate_limited")
			auditRec.AddErrorCode(http.StatusTooManyRequests)
			return
		}
	}

	tokenStr := r.URL.Query().Get("token")
	if tokenStr == "" {
		auditRec.AddMeta("outcome", "missing_token")
		auditRec.AddErrorCode(http.StatusBadRequest)
		renderPluginHandoffError(
			c,
			w,
			http.StatusBadRequest,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	_, extra, getErr := c.App.GetPluginAuthHandoffToken(c.AppContext, tokenStr)
	if getErr != nil {
		appErr := model.AsAppError(getErr)
		auditRec.AddMeta("outcome", "invalid_or_expired_token")
		auditRec.AddErrorCode(appErr.StatusCode)
		renderPluginHandoffError(
			c,
			w,
			appErr.StatusCode,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	auditTargetPath := app.PluginHandoffAuditTargetPath(extra.TargetPath)
	auditRec.AddEventParameter("target_path", auditTargetPath)
	auditRec.AddEventParameter("target_user_id", extra.UserID)
	if auditRec.Actor.UserId == "" {
		auditRec.Actor.UserId = extra.UserID
	}

	targetUser, userErr := c.App.GetUser(c.AppContext, extra.UserID)
	if userErr != nil {
		auditRec.AddMeta("outcome", "user_not_found")
		auditRec.AddErrorCode(http.StatusUnauthorized)
		renderPluginHandoffError(
			c,
			w,
			http.StatusUnauthorized,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	if checkErr := c.App.CheckPluginAuthHandoffUser(c.AppContext, targetUser); checkErr != nil {
		appErr := model.AsAppError(checkErr)
		auditRec.AddMeta("outcome", "user_not_allowed")
		auditRec.AddErrorCode(appErr.StatusCode)
		renderPluginHandoffError(
			c,
			w,
			appErr.StatusCode,
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.title"),
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.message"),
		)
		return
	}

	currentSession := c.AppContext.Session()
	if currentSession != nil && currentSession.UserId != "" {
		if currentSession.UserId != extra.UserID {
			auditRec.AddMeta("outcome", "different_user_session")
			auditRec.AddErrorCode(http.StatusConflict)
			renderDifferentUserError(c, w, currentSession, targetUser)
			return
		}

		// Same user already signed in: consume the token and redirect without creating a new session.
		_, consumedExtra, consumeErr := c.App.ConsumePluginAuthHandoffToken(tokenStr)
		if consumeErr != nil {
			appErr := model.AsAppError(consumeErr)
			auditRec.AddMeta("outcome", "invalid_or_expired_token")
			auditRec.AddErrorCode(appErr.StatusCode)
			renderPluginHandoffError(
				c,
				w,
				appErr.StatusCode,
				c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
				c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
			)
			return
		}

		auditRec.AddMeta("outcome", "reused_session")
		auditRec.Success()
		c.LogAuditWithUserId(targetUser.Id, "reused_session target_path="+app.PluginHandoffAuditTargetPath(consumedExtra.TargetPath))

		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, consumedExtra.TargetPath, http.StatusFound)
		return
	}

	// No browser session: render confirmation interstitial without consuming the token.
	csrfToken := model.NewRandomString(pluginHandoffCSRFTokenSize)
	setPluginHandoffCSRFCookie(c, w, r, tokenStr, csrfToken, pluginHandoffCSRFCookieMaxAge)
	setPluginHandoffSecurityHeaders(w)

	siteName := pluginHandoffSiteName(c)
	displayTarget := pluginHandoffDisplayTarget(extra.TargetPath)

	auditRec.AddMeta("outcome", "interstitial_shown")
	auditRec.Success()

	w.WriteHeader(http.StatusOK)
	err := pluginHandoffInterstitialTmpl.Execute(w, struct {
		Title       string
		Prompt      string
		Warning     string
		ActionPath  string
		Token       string
		CSRFToken   string
		CodeLabel   string
		ButtonLabel string
	}{
		Title: c.AppContext.T("web.plugin_auth_handoff.title"),
		Prompt: c.AppContext.T("web.plugin_auth_handoff.prompt", map[string]any{
			"Target":   displayTarget,
			"Username": targetUser.Username,
			"SiteName": siteName,
		}),
		Warning:     c.AppContext.T("web.plugin_auth_handoff.warning"),
		ActionPath:  pluginHandoffActionPath(c.App.Config()),
		Token:       tokenStr,
		CSRFToken:   csrfToken,
		CodeLabel:   c.AppContext.T("web.plugin_auth_handoff.code_label"),
		ButtonLabel: c.AppContext.T("web.plugin_auth_handoff.continue_button"),
	})
	if err != nil {
		c.Logger.Warn("Failed to render plugin auth handoff interstitial", mlog.Err(err))
	}
}

func consumePluginAuthHandoff(c *Context, w http.ResponseWriter, r *http.Request) {
	auditRec := c.MakeAuditRecord(model.AuditEventConsumePluginAuthHandoff, model.AuditStatusFail)
	auditRec.AddMeta("login_method", "plugin_auth_handoff")
	auditRec.AddMeta("http_method", http.MethodPost)
	defer c.LogAuditRec(auditRec)

	if !c.App.Config().FeatureFlags.PluginAuthHandoff {
		auditRec.AddMeta("outcome", "feature_disabled")
		auditRec.AddErrorCode(http.StatusNotImplemented)
		renderPluginHandoffError(
			c,
			w,
			http.StatusNotImplemented,
			c.AppContext.T("web.plugin_auth_handoff.disabled.title"),
			c.AppContext.T("web.plugin_auth_handoff.disabled.message"),
		)
		return
	}

	if c.App.Srv().RateLimiter != nil {
		rateLimitKey := c.App.Srv().RateLimiter.GenerateKey(r)
		if c.App.Srv().RateLimiter.RateLimitWriter(r.Context(), rateLimitKey, w) {
			auditRec.AddMeta("outcome", "rate_limited")
			auditRec.AddErrorCode(http.StatusTooManyRequests)
			return
		}
	}

	if err := r.ParseForm(); err != nil {
		auditRec.AddMeta("outcome", "invalid_form")
		auditRec.AddErrorCode(http.StatusBadRequest)
		renderPluginHandoffError(
			c,
			w,
			http.StatusBadRequest,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	tokenStr := r.FormValue("token")
	if tokenStr == "" {
		auditRec.AddMeta("outcome", "missing_token")
		auditRec.AddErrorCode(http.StatusBadRequest)
		renderPluginHandoffError(
			c,
			w,
			http.StatusBadRequest,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	// Clear only this handoff's single-use interstitial CSRF cookie on POST.
	setPluginHandoffCSRFCookie(c, w, r, tokenStr, "", -1)

	csrfCookie, cookieErr := r.Cookie(pluginHandoffCSRFCookieName(tokenStr))
	formCSRF := r.FormValue("csrf_token")
	if cookieErr != nil || csrfCookie.Value == "" || formCSRF == "" || subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(formCSRF)) != 1 {
		auditRec.AddMeta("outcome", "csrf_failed")
		auditRec.AddErrorCode(http.StatusForbidden)
		renderPluginHandoffError(
			c,
			w,
			http.StatusForbidden,
			c.AppContext.T("web.plugin_auth_handoff.csrf_failed.title"),
			c.AppContext.T("web.plugin_auth_handoff.csrf_failed.message"),
		)
		return
	}

	// If a browser session already exists for a different user, refuse without
	// consuming the token or signing in.
	currentSession := c.AppContext.Session()
	if currentSession != nil && currentSession.UserId != "" {
		_, peekExtra, peekErr := c.App.GetPluginAuthHandoffToken(c.AppContext, tokenStr)
		if peekErr != nil {
			appErr := model.AsAppError(peekErr)
			auditRec.AddMeta("outcome", "invalid_or_expired_token")
			auditRec.AddErrorCode(appErr.StatusCode)
			renderPluginHandoffError(
				c,
				w,
				appErr.StatusCode,
				c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
				c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
			)
			return
		}
		auditRec.AddEventParameter("target_path", app.PluginHandoffAuditTargetPath(peekExtra.TargetPath))
		auditRec.AddEventParameter("target_user_id", peekExtra.UserID)

		if currentSession.UserId != peekExtra.UserID {
			targetUser, userErr := c.App.GetUser(c.AppContext, peekExtra.UserID)
			if userErr != nil {
				targetUser = &model.User{Username: peekExtra.UserID}
			}
			auditRec.AddMeta("outcome", "different_user_session")
			auditRec.AddErrorCode(http.StatusConflict)
			renderDifferentUserError(c, w, currentSession, targetUser)
			return
		}
	}

	_, extra, consumeErr := c.App.ConsumePluginAuthHandoffToken(tokenStr)
	if consumeErr != nil {
		appErr := model.AsAppError(consumeErr)
		auditRec.AddMeta("outcome", "invalid_or_expired_token")
		auditRec.AddErrorCode(appErr.StatusCode)
		renderPluginHandoffError(
			c,
			w,
			appErr.StatusCode,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	auditTargetPath := app.PluginHandoffAuditTargetPath(extra.TargetPath)
	auditRec.AddEventParameter("target_path", auditTargetPath)
	auditRec.AddEventParameter("target_user_id", extra.UserID)
	if auditRec.Actor.UserId == "" {
		auditRec.Actor.UserId = extra.UserID
	}

	user, userErr := c.App.GetUser(c.AppContext, extra.UserID)
	if userErr != nil {
		if userErr.StatusCode >= http.StatusInternalServerError {
			auditRec.AddMeta("outcome", "internal_error")
			auditRec.AddErrorCode(http.StatusInternalServerError)
			renderPluginHandoffError(
				c,
				w,
				http.StatusInternalServerError,
				c.AppContext.T("web.plugin_auth_handoff.internal_error.title"),
				c.AppContext.T("web.plugin_auth_handoff.internal_error.message"),
			)
			return
		}
		auditRec.AddMeta("outcome", "user_not_found")
		auditRec.AddErrorCode(http.StatusUnauthorized)
		renderPluginHandoffError(
			c,
			w,
			http.StatusUnauthorized,
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.title"),
			c.AppContext.T("web.plugin_auth_handoff.invalid_token.message"),
		)
		return
	}

	if checkErr := c.App.CheckPluginAuthHandoffUser(c.AppContext, user); checkErr != nil {
		appErr := model.AsAppError(checkErr)
		auditRec.AddMeta("outcome", "user_not_allowed")
		auditRec.AddErrorCode(appErr.StatusCode)
		renderPluginHandoffError(
			c,
			w,
			appErr.StatusCode,
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.title"),
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.message"),
		)
		return
	}

	// Same user already signed in: reuse existing session without creating a new one.
	if currentSession != nil && currentSession.UserId == extra.UserID {
		auditRec.AddMeta("outcome", "reused_session")
		auditRec.Success()
		c.LogAuditWithUserId(user.Id, "reused_session target_path="+auditTargetPath)

		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, extra.TargetPath, http.StatusSeeOther)
		return
	}

	// The token is already consumed here, so each handoff allows a single code attempt.
	formCode := strings.TrimSpace(r.FormValue("code"))
	if extra.Code == "" || subtle.ConstantTimeCompare([]byte(formCode), []byte(extra.Code)) != 1 {
		auditRec.AddMeta("outcome", "code_mismatch")
		auditRec.AddErrorCode(http.StatusForbidden)
		renderPluginHandoffError(
			c,
			w,
			http.StatusForbidden,
			c.AppContext.T("web.plugin_auth_handoff.code_mismatch.title"),
			c.AppContext.T("web.plugin_auth_handoff.code_mismatch.message"),
		)
		return
	}

	session, loginErr := c.App.DoLogin(c.AppContext, w, r, user, model.LoginOptions{
		IsOAuthUser:         user.IsOAuthUser(),
		IsSaml:              user.IsSAMLUser(),
		IsPluginAuthHandoff: true,
	})
	if loginErr != nil {
		if loginErr.StatusCode >= http.StatusInternalServerError {
			auditRec.AddMeta("outcome", "internal_error")
			auditRec.AddErrorCode(loginErr.StatusCode)
			renderPluginHandoffError(
				c,
				w,
				loginErr.StatusCode,
				c.AppContext.T("web.plugin_auth_handoff.internal_error.title"),
				c.AppContext.T("web.plugin_auth_handoff.internal_error.message"),
			)
			return
		}
		auditRec.AddMeta("outcome", "login_failed")
		auditRec.AddErrorCode(loginErr.StatusCode)
		renderPluginHandoffError(
			c,
			w,
			loginErr.StatusCode,
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.title"),
			c.AppContext.T("web.plugin_auth_handoff.user_not_allowed.message"),
		)
		return
	}

	c.AppContext = c.AppContext.WithSession(session)
	c.App.AttachSessionCookies(c.AppContext, w, r)

	auditRec.Actor.UserId = user.Id
	auditRec.Actor.SessionId = session.Id
	auditRec.AddMeta("outcome", "session_created")
	auditRec.Success()
	c.LogAuditWithUserId(user.Id, "success target_path="+auditTargetPath)

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, extra.TargetPath, http.StatusSeeOther)
}
