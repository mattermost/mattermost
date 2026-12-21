// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/config"
)

var hiddenCSRFPattern = regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)

func newPluginHandoffContext(t *testing.T, th *TestHelper, session *model.Session, path string) *Context {
	t.Helper()
	var rctx request.CTX = request.NewContext(
		t.Context(),
		model.NewId(),
		"127.0.0.1",
		"",
		path,
		"Mozilla/5.0",
		"en",
		i18n.T,
	)
	if session != nil {
		rctx = rctx.WithSession(session)
	}
	c := &Context{
		App:        th.App,
		Params:     &Params{},
		AppContext: rctx,
		Logger:     th.TestLogger,
	}
	c.SetSiteURLHeader(testSiteURL)
	return c
}

func extractCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, ck := range cookies {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func TestPluginAuthHandoffInterstitialAndConsume(t *testing.T) {
	th := Setup(t).InitBasic(t)

	auditPath := filepath.Join(t.TempDir(), "audit.log")
	auditCfg, err := config.MloggerConfigFromAuditConfig(model.ExperimentalAuditSettings{
		FileEnabled: model.NewPointer(true),
		FileName:    model.NewPointer(auditPath),
	}, nil)
	require.NoError(t, err)
	require.NoError(t, th.App.Srv().Audit.Configure(auditCfg))

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.TeamSettings.SiteName = "Hub Test"
	})

	t.Run("no session: GET shows interstitial without consuming; POST creates flagged session and redirects", func(t *testing.T) {
		targetPath := "/plugins/com.mattermost.agents/oauth/start?provider=atlassian"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		// 1. GET renders interstitial and does not consume token or set session cookies.
		cGet := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+token.Token, nil)
		getPluginAuthHandoff(cGet, recGet, reqGet)

		require.Equal(t, http.StatusOK, recGet.Code)
		assert.Equal(t, "text/html; charset=utf-8", recGet.Header().Get("Content-Type"))
		assert.Equal(t, "no-store", recGet.Header().Get("Cache-Control"))
		assert.Equal(t, "DENY", recGet.Header().Get("X-Frame-Options"))
		assert.Contains(t, recGet.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")

		body := recGet.Body.String()
		assert.Contains(t, body, "Continue to /plugins/com.mattermost.agents/oauth/start as @"+th.BasicUser.Username+" on Hub Test?")
		assert.NotContains(t, body, "provider=atlassian", "query string should not be echoed in display prompt")
		assert.Contains(t, body, `method="POST"`)

		// Must NOT set MMAUTHTOKEN on GET.
		assert.Nil(t, extractCookie(recGet.Result().Cookies(), model.SessionCookieToken))

		// CSRF cookie must be scoped to this handoff and match hidden form input.
		csrfCookie := extractCookie(recGet.Result().Cookies(), pluginHandoffCSRFCookieName(token.Token))
		require.NotNil(t, csrfCookie)
		assert.True(t, csrfCookie.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, csrfCookie.SameSite)
		assert.NotContains(t, csrfCookie.Name, token.Token, "CSRF cookie name must not leak raw handoff token")
		matches := hiddenCSRFPattern.FindStringSubmatch(body)
		require.Len(t, matches, 2)
		assert.Equal(t, csrfCookie.Value, matches[1])

		// Token must still exist (unconsumed).
		_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
		require.NoError(t, err)

		// 2. POST without CSRF fails with 403 and does NOT consume token.
		formNoCSRF := url.Values{"token": {token.Token}}
		cBadPost := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recBadPost := httptest.NewRecorder()
		reqBadPost := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(formNoCSRF.Encode()))
		reqBadPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		consumePluginAuthHandoff(cBadPost, recBadPost, reqBadPost)
		require.Equal(t, http.StatusForbidden, recBadPost.Code)
		assert.Nil(t, extractCookie(recBadPost.Result().Cookies(), model.SessionCookieToken))
		_, err = th.App.Srv().Store().Token().GetByToken(token.Token)
		require.NoError(t, err, "failed CSRF check must not consume token")

		// 3. Valid POST consumes token, creates session with handoff prop, sets cookies, and redirects.
		form := url.Values{
			"token":      {token.Token},
			"csrf_token": {csrfCookie.Value},
			"code":       {app.PluginAuthHandoffTokenCode(token)},
		}
		cPost := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(csrfCookie)
		consumePluginAuthHandoff(cPost, recPost, reqPost)

		require.Equal(t, http.StatusSeeOther, recPost.Code)
		assert.Equal(t, targetPath, recPost.Header().Get("Location"))

		authCookie := extractCookie(recPost.Result().Cookies(), model.SessionCookieToken)
		require.NotNil(t, authCookie)
		require.NotNil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieUser))
		require.NotNil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieCsrf))

		// Verify created session is flagged in session props.
		createdSession, sessErr := th.App.GetSession(authCookie.Value)
		require.Nil(t, sessErr)
		assert.Equal(t, th.BasicUser.Id, createdSession.UserId)
		assert.Equal(t, "true", createdSession.Props[model.SessionPropPluginAuthHandoff])

		// Token is gone and cannot be reused.
		cReplay := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recReplay := httptest.NewRecorder()
		reqReplay := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqReplay.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqReplay.AddCookie(csrfCookie)
		consumePluginAuthHandoff(cReplay, recReplay, reqReplay)
		assert.Equal(t, http.StatusUnauthorized, recReplay.Code)

		// Verify audit records exist and never contain the raw token or query string.
		require.NoError(t, th.App.Srv().Audit.Flush())
		auditBytes, readErr := os.ReadFile(auditPath)
		require.NoError(t, readErr)
		auditContent := string(auditBytes)
		assert.NotContains(t, auditContent, token.Token, "audit log must never contain handoff token")
		assert.NotContains(t, auditContent, "provider=atlassian", "audit log must strip query string from target_path")

		var sawInterstitial, sawSessionCreated bool
		for line := range strings.SplitSeq(strings.TrimSpace(auditContent), "\n") {
			if line == "" {
				continue
			}
			var rec map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &rec))
			if rec[model.AuditKeyEventName] != model.AuditEventConsumePluginAuthHandoff {
				continue
			}
			meta := rec[model.AuditKeyMeta].(map[string]any)
			if meta["outcome"] == "interstitial_shown" && rec[model.AuditKeyStatus] == model.AuditStatusSuccess {
				sawInterstitial = true
			}
			if meta["outcome"] == "session_created" && rec[model.AuditKeyStatus] == model.AuditStatusSuccess {
				sawSessionCreated = true
				actor := rec[model.AuditKeyActor].(map[string]any)
				assert.Equal(t, th.BasicUser.Id, actor["user_id"])
				assert.Equal(t, createdSession.Id, actor["session_id"])
				event := rec[model.AuditKeyEvent].(map[string]any)
				params := event["parameters"].(map[string]any)
				assert.Equal(t, "/plugins/com.mattermost.agents/oauth/start", params["target_path"])
			}
		}
		assert.True(t, sawInterstitial, "expected interstitial_shown audit record")
		assert.True(t, sawSessionCreated, "expected session_created audit record")
	})

	t.Run("multiple concurrent pending handoffs use independent CSRF cookies", func(t *testing.T) {
		tokenA, _, errA := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, "/plugins/pluginA/oauth")
		require.NoError(t, errA)
		tokenB, _, errB := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, "/plugins/pluginB/oauth")
		require.NoError(t, errB)

		recGetA := httptest.NewRecorder()
		getPluginAuthHandoff(newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff"), recGetA, httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+tokenA.Token, nil))
		require.Equal(t, http.StatusOK, recGetA.Code)
		cookieA := extractCookie(recGetA.Result().Cookies(), pluginHandoffCSRFCookieName(tokenA.Token))
		require.NotNil(t, cookieA)

		recGetB := httptest.NewRecorder()
		getPluginAuthHandoff(newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff"), recGetB, httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+tokenB.Token, nil))
		require.Equal(t, http.StatusOK, recGetB.Code)
		cookieB := extractCookie(recGetB.Result().Cookies(), pluginHandoffCSRFCookieName(tokenB.Token))
		require.NotNil(t, cookieB)
		assert.NotEqual(t, cookieA.Name, cookieB.Name)

		// Confirm A while browser holds both cookies; A succeeds and clears only A's cookie.
		formA := url.Values{"token": {tokenA.Token}, "csrf_token": {cookieA.Value}, "code": {app.PluginAuthHandoffTokenCode(tokenA)}}
		reqPostA := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(formA.Encode()))
		reqPostA.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPostA.AddCookie(cookieA)
		reqPostA.AddCookie(cookieB)
		recPostA := httptest.NewRecorder()
		consumePluginAuthHandoff(newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff"), recPostA, reqPostA)
		require.Equal(t, http.StatusSeeOther, recPostA.Code)
		assert.Equal(t, "/plugins/pluginA/oauth", recPostA.Header().Get("Location"))
		assert.Nil(t, extractCookie(recPostA.Result().Cookies(), cookieB.Name), "confirming A must not clear B's CSRF cookie")

		// Confirm B afterwards; B also succeeds.
		formB := url.Values{"token": {tokenB.Token}, "csrf_token": {cookieB.Value}, "code": {app.PluginAuthHandoffTokenCode(tokenB)}}
		reqPostB := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(formB.Encode()))
		reqPostB.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPostB.AddCookie(cookieB)
		recPostB := httptest.NewRecorder()
		consumePluginAuthHandoff(newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff"), recPostB, reqPostB)
		require.Equal(t, http.StatusSeeOther, recPostB.Code)
		assert.Equal(t, "/plugins/pluginB/oauth", recPostB.Header().Get("Location"))
	})

	t.Run("same user session: GET consumes and redirects without creating a new session", func(t *testing.T) {
		targetPath := "/plugins/github/oauth/connect"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		existingSession, sessErr := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.BasicUser.Id,
			Roles:  th.BasicUser.GetRawRoles(),
		})
		require.Nil(t, sessErr)

		sessionsBefore, err := th.App.GetSessions(th.Context, th.BasicUser.Id)
		require.Nil(t, err)

		c := newPluginHandoffContext(t, th, existingSession, "/auth/plugin_handoff")
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+token.Token, nil)
		getPluginAuthHandoff(c, rec, req)

		require.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, targetPath, rec.Header().Get("Location"))
		assert.Nil(t, extractCookie(rec.Result().Cookies(), model.SessionCookieToken), "must not issue a new session cookie")

		sessionsAfter, err := th.App.GetSessions(th.Context, th.BasicUser.Id)
		require.Nil(t, err)
		assert.Len(t, sessionsAfter, len(sessionsBefore), "must not create a new session")

		// Token must be consumed.
		_, storeErr := th.App.Srv().Store().Token().GetByToken(token.Token)
		assert.Error(t, storeErr)
	})

	t.Run("different user session: GET and POST refuse with clear message and do not sign in", func(t *testing.T) {
		targetPath := "/plugins/jira/oauth/connect"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		otherSession, sessErr := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.SystemAdminUser.Id,
			Roles:  th.SystemAdminUser.GetRawRoles(),
		})
		require.Nil(t, sessErr)

		// GET refuses with 409 and clear message.
		cGet := newPluginHandoffContext(t, th, otherSession, "/auth/plugin_handoff")
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+token.Token, nil)
		getPluginAuthHandoff(cGet, recGet, reqGet)

		require.Equal(t, http.StatusConflict, recGet.Code)
		assert.Contains(t, recGet.Body.String(), "@"+th.SystemAdminUser.Username)
		assert.Contains(t, recGet.Body.String(), "@"+th.BasicUser.Username)
		assert.Nil(t, extractCookie(recGet.Result().Cookies(), model.SessionCookieToken))

		// Token must NOT be consumed.
		_, storeErr := th.App.Srv().Store().Token().GetByToken(token.Token)
		require.NoError(t, storeErr)

		// POST as different user also refuses with 409 without consuming or signing in.
		csrfVal := model.NewRandomString(pluginHandoffCSRFTokenSize)
		form := url.Values{"token": {token.Token}, "csrf_token": {csrfVal}}
		cPost := newPluginHandoffContext(t, th, otherSession, "/auth/plugin_handoff")
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(&http.Cookie{Name: pluginHandoffCSRFCookieName(token.Token), Value: csrfVal})
		consumePluginAuthHandoff(cPost, recPost, reqPost)

		require.Equal(t, http.StatusConflict, recPost.Code)
		assert.Nil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
		_, storeErr = th.App.Srv().Store().Token().GetByToken(token.Token)
		require.NoError(t, storeErr)
	})

	t.Run("concurrent POST consume only creates one session", func(t *testing.T) {
		targetPath := "/plugins/zoom/oauth/connect"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		csrfVal := model.NewRandomString(pluginHandoffCSRFTokenSize)
		const workers = 10
		var successes atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})

		for range workers {
			wg.Go(func() {
				<-start
				form := url.Values{"token": {token.Token}, "csrf_token": {csrfVal}, "code": {app.PluginAuthHandoffTokenCode(token)}}
				c := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.AddCookie(&http.Cookie{Name: pluginHandoffCSRFCookieName(token.Token), Value: csrfVal})
				consumePluginAuthHandoff(c, rec, req)
				if rec.Code == http.StatusSeeOther {
					successes.Add(1)
				}
			})
		}

		close(start)
		wg.Wait()

		assert.Equal(t, int32(1), successes.Load())
	})

	t.Run("expired token rejected on GET and POST", func(t *testing.T) {
		expiredGet := model.NewToken(model.TokenTypePluginAuthHandoff, `{"user_id":"`+th.BasicUser.Id+`","target_path":"/plugins/myplugin/oauth"}`)
		expiredGet.CreateAt = model.GetMillis() - model.PluginAuthHandoffExpiryTime - 5000
		require.NoError(t, th.App.Srv().Store().Token().Save(expiredGet))

		cGet := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token="+expiredGet.Token, nil)
		getPluginAuthHandoff(cGet, recGet, reqGet)
		assert.Equal(t, http.StatusUnauthorized, recGet.Code)
		assert.Nil(t, extractCookie(recGet.Result().Cookies(), model.SessionCookieToken))

		// Use a separate expired token for POST so we test POST expiry directly.
		expiredPost := model.NewToken(model.TokenTypePluginAuthHandoff, `{"user_id":"`+th.BasicUser.Id+`","target_path":"/plugins/myplugin/oauth"}`)
		expiredPost.CreateAt = model.GetMillis() - model.PluginAuthHandoffExpiryTime - 5000
		require.NoError(t, th.App.Srv().Store().Token().Save(expiredPost))

		csrfVal := model.NewRandomString(pluginHandoffCSRFTokenSize)
		form := url.Values{"token": {expiredPost.Token}, "csrf_token": {csrfVal}}
		cPost := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(&http.Cookie{Name: pluginHandoffCSRFCookieName(expiredPost.Token), Value: csrfVal})
		consumePluginAuthHandoff(cPost, recPost, reqPost)
		assert.Equal(t, http.StatusUnauthorized, recPost.Code)
		assert.Nil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
	})

	t.Run("deactivated user rejected on consume", func(t *testing.T) {
		user, createErr := th.App.CreateUser(th.Context, &model.User{
			Email:         "deactivated-" + model.NewId() + "@example.com",
			Username:      "deact" + model.NewId(),
			Password:      model.NewTestPassword(),
			EmailVerified: true,
		})
		require.Nil(t, createErr)
		token, _, tokenErr := th.App.CreatePluginAuthHandoffToken(th.Context, user, "/plugins/myplugin/oauth")
		require.NoError(t, tokenErr)

		_, appErr := th.App.UpdateActive(th.Context, user, false)
		require.Nil(t, appErr)

		csrfVal := model.NewRandomString(pluginHandoffCSRFTokenSize)
		form := url.Values{"token": {token.Token}, "csrf_token": {csrfVal}}
		cPost := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, testSiteURL+"/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(&http.Cookie{Name: pluginHandoffCSRFCookieName(token.Token), Value: csrfVal})
		consumePluginAuthHandoff(cPost, recPost, reqPost)

		assert.Equal(t, http.StatusUnauthorized, recPost.Code)
		assert.Nil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
	})

	t.Run("subpath install sets form action and cookie path under subpath", func(t *testing.T) {
		origSiteURL := *th.App.Config().ServiceSettings.SiteURL
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "https://mattermost.example.com/subpath"
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = origSiteURL
			})
		})

		targetPath := "/subpath/plugins/github/oauth/connect"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		cGet := newPluginHandoffContext(t, th, nil, "/subpath/auth/plugin_handoff")
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, "https://mattermost.example.com/subpath/auth/plugin_handoff?token="+token.Token, nil)
		getPluginAuthHandoff(cGet, recGet, reqGet)

		require.Equal(t, http.StatusOK, recGet.Code)
		assert.Contains(t, recGet.Body.String(), `action="/subpath/auth/plugin_handoff"`)
		csrfCookie := extractCookie(recGet.Result().Cookies(), pluginHandoffCSRFCookieName(token.Token))
		require.NotNil(t, csrfCookie)
		assert.Equal(t, "/subpath/auth/plugin_handoff", csrfCookie.Path)
	})

	t.Run("feature flag disabled returns 501", func(t *testing.T) {
		th.App.Srv().Platform().SetConfigReadOnlyFF(false)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAuthHandoff = false
		})
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.FeatureFlags.PluginAuthHandoff = true
			})
			th.App.Srv().Platform().SetConfigReadOnlyFF(true)
		})

		cGet := newPluginHandoffContext(t, th, nil, "/auth/plugin_handoff")
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, testSiteURL+"/auth/plugin_handoff?token=abc", nil)
		getPluginAuthHandoff(cGet, recGet, reqGet)
		assert.Equal(t, http.StatusNotImplemented, recGet.Code)
	})

	t.Run("router dispatches GET and POST /auth/plugin_handoff ahead of static catch-all", func(t *testing.T) {
		targetPath := "/plugins/routerplugin/oauth/start"
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		// GET via RootRouter
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, "/auth/plugin_handoff?token="+token.Token, nil)
		th.App.Srv().RootRouter.ServeHTTP(recGet, reqGet)
		require.Equal(t, http.StatusOK, recGet.Code)
		assert.Contains(t, recGet.Body.String(), "Continue to /plugins/routerplugin/oauth/start as @"+th.BasicUser.Username)

		csrfCookie := extractCookie(recGet.Result().Cookies(), pluginHandoffCSRFCookieName(token.Token))
		require.NotNil(t, csrfCookie)

		// POST via RootRouter
		form := url.Values{"token": {token.Token}, "csrf_token": {csrfCookie.Value}, "code": {app.PluginAuthHandoffTokenCode(token)}}
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, "/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(csrfCookie)
		th.App.Srv().RootRouter.ServeHTTP(recPost, reqPost)
		require.Equal(t, http.StatusSeeOther, recPost.Code)
		assert.Equal(t, targetPath, recPost.Header().Get("Location"))
		require.NotNil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
	})
}

func TestPluginAuthHandoffRequiresDesktopCode(t *testing.T) {
	th := Setup(t).InitBasic(t)

	confirm := func(t *testing.T, token string, code *string) *httptest.ResponseRecorder {
		t.Helper()
		recGet := httptest.NewRecorder()
		reqGet := httptest.NewRequest(http.MethodGet, "/auth/plugin_handoff?token="+token, nil)
		th.App.Srv().RootRouter.ServeHTTP(recGet, reqGet)
		require.Equal(t, http.StatusOK, recGet.Code)
		assert.Contains(t, recGet.Body.String(), `name="code"`)

		csrfCookie := extractCookie(recGet.Result().Cookies(), pluginHandoffCSRFCookieName(token))
		require.NotNil(t, csrfCookie)
		matches := hiddenCSRFPattern.FindStringSubmatch(recGet.Body.String())
		require.Len(t, matches, 2)

		form := url.Values{"token": {token}, "csrf_token": {matches[1]}}
		if code != nil {
			form.Set("code", *code)
		}
		recPost := httptest.NewRecorder()
		reqPost := httptest.NewRequest(http.MethodPost, "/auth/plugin_handoff", strings.NewReader(form.Encode()))
		reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reqPost.AddCookie(csrfCookie)
		th.App.Srv().RootRouter.ServeHTTP(recPost, reqPost)
		return recPost
	}

	targetPath := "/plugins/com.github.manland.mattermost-plugin-github/oauth/connect"

	t.Run("confirming without the Desktop code does not create a session", func(t *testing.T) {
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		recPost := confirm(t, token.Token, nil)

		assert.Nil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken), "got %d, Location %q", recPost.Code, recPost.Header().Get("Location"))
		assert.Equal(t, http.StatusForbidden, recPost.Code)
	})

	t.Run("confirming with a different code does not create a session and uses up the link", func(t *testing.T) {
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		wrong := "000000"
		if app.PluginAuthHandoffTokenCode(token) == wrong {
			wrong = "111111"
		}
		recPost := confirm(t, token.Token, &wrong)

		assert.Equal(t, http.StatusForbidden, recPost.Code)
		assert.Nil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
		_, storeErr := th.App.Srv().Store().Token().GetByToken(token.Token)
		assert.Error(t, storeErr)
	})

	t.Run("confirming with the Desktop code creates a session and redirects", func(t *testing.T) {
		token, _, appErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, targetPath)
		require.NoError(t, appErr)

		code := app.PluginAuthHandoffTokenCode(token)
		require.Len(t, code, 6)
		recPost := confirm(t, token.Token, &code)

		require.Equal(t, http.StatusSeeOther, recPost.Code)
		assert.Equal(t, targetPath, recPost.Header().Get("Location"))
		require.NotNil(t, extractCookie(recPost.Result().Cookies(), model.SessionCookieToken))
	})

	t.Run("browser already signed in as the token owner is redirected without a code", func(t *testing.T) {
		sess, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Roles: th.BasicUser.GetRawRoles()})
		require.Nil(t, appErr)

		token, _, tErr := th.App.CreatePluginAuthHandoffToken(th.Context, th.BasicUser, "/plugins/routerplugin/oauth/start")
		require.NoError(t, tErr)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/auth/plugin_handoff?token="+token.Token, nil)
		req.AddCookie(&http.Cookie{Name: model.SessionCookieToken, Value: sess.Token})
		th.App.Srv().RootRouter.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusFound, rec.Code)
		assert.Equal(t, "/plugins/routerplugin/oauth/start", rec.Header().Get("Location"))
	})
}
