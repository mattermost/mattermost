// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

const testSiteURL = "http://localhost:8065"

func callMagicLinkLogin(t *testing.T, th *TestHelper, query string, session *model.Session) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	return callMagicLinkLoginWithKey(t, th, query, session, "")
}

// callMagicLinkLoginWithKey sends the request with an X-Test-Key header, which the rate limiter
// in TestMagicLinkRateLimited varies on, so each key gets its own allowance.
func callMagicLinkLoginWithKey(t *testing.T, th *TestHelper, query string, session *model.Session, key string) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	var rctx request.CTX = request.EmptyContext(th.TestLogger)
	if session != nil {
		rctx = rctx.WithSession(session)
	}
	c := &Context{App: th.App, Params: &Params{}, AppContext: rctx}
	c.SetSiteURLHeader(testSiteURL)
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, th.App.GetSiteURL()+"/login/one_time_link?"+query, nil)
	require.NoError(t, err)
	if key != "" {
		req.Header.Set("X-Test-Key", key)
	}
	loginWithMagicLinkToken(c, rec, req)
	return c, rec
}

func saveMagicLinkToken(t *testing.T, th *TestHelper, tokenType, email string) *model.Token {
	t.Helper()
	token := model.NewToken(tokenType, model.MapToJSON(map[string]string{"email": email}))
	require.NoError(t, th.App.Srv().Store().Token().Save(token))
	return token
}

func setMagicLinkEnabled(th *TestHelper, enabled bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.GuestAccountsSettings.EnableGuestMagicLink = model.NewPointer(enabled)
	})
}

func TestMagicLinkDisabledRedirectsWithError(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, false)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, nil)

	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.Equal(t, testSiteURL+"/login?extra=login_error&message=Magic link is disabled", loc)
	assert.Empty(t, rec.Result().Cookies())
	assert.Nil(t, c.Err)
	// token must not have been consumed
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err)
}

func TestMagicLinkAlreadyLoggedIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := callMagicLinkLogin(t, th, "t="+token.Token, &model.Session{UserId: th.BasicUser.Id})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL+"/error?type=magic_link_already_logged_in", rec.Header().Get("Location"))
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err)
}

func TestMagicLinkEmptySessionUserIdIsNotLoggedIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, &model.Session{UserId: ""})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL, rec.Header().Get("Location"))
	// A session with no user id is treated as anonymous, so a new session is created.
	assert.Equal(t, th.BasicUser.Id, c.AppContext.Session().UserId)
	var found bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == model.SessionCookieToken {
			found = true
		}
	}
	assert.True(t, found, "session cookie must be set")
}

func TestMagicLinkMissingToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)

	c, rec := callMagicLinkLogin(t, th, "", nil)

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.user.guest_magic_link.missing_token.app_error", c.Err.Id)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
}

func TestMagicLinkRateLimited(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	rl, err := app.NewRateLimiter(&model.RateLimitSettings{
		Enable:           model.NewPointer(true),
		PerSec:           model.NewPointer(1),
		MaxBurst:         model.NewPointer(0),
		MemoryStoreSize:  model.NewPointer(1000),
		VaryByRemoteAddr: model.NewPointer(false),
		VaryByUser:       model.NewPointer(false),
		VaryByHeader:     "X-Test-Key",
	}, nil)
	require.NoError(t, err)
	originalRateLimiter := th.App.Srv().RateLimiter
	th.App.Srv().RateLimiter = rl
	t.Cleanup(func() { th.App.Srv().RateLimiter = originalRateLimiter })

	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	// The limiter admits one request per second per key. A stalled machine could let the allowance
	// refill between the two requests, so try a fresh key if the second request was not throttled
	// and only fail if every attempt was slow.
	var c *Context
	var rec2 *httptest.ResponseRecorder
	for attempt := range 3 {
		key := fmt.Sprintf("attempt-%d", attempt)

		// First request consumes the allowance (invalid token → login error redirect).
		_, rec1 := callMagicLinkLoginWithKey(t, th, "t="+model.NewId(), nil, key)
		require.Equal(t, http.StatusFound, rec1.Code)

		// Second request is throttled before the token is looked up.
		c, rec2 = callMagicLinkLoginWithKey(t, th, "t="+token.Token, nil, key)
		if rec2.Code == http.StatusTooManyRequests {
			break
		}
		// Not throttled, so the allowance refilled and the token was consumed. Use a new one.
		token = saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)
	}
	assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	assert.Empty(t, rec2.Header().Get("Location"))
	assert.Nil(t, c.Err)
	assert.Empty(t, rec2.Result().Cookies())
	_, err = th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err, "throttled request must not consume the token")
}

func TestMagicLinkInvalidToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)

	c, rec := callMagicLinkLogin(t, th, "t="+model.NewId(), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Nil(t, c.Err)
	loc := rec.Header().Get("Location")
	assert.Contains(t, loc, testSiteURL+"/login?extra=login_error&message=")
	assert.Empty(t, rec.Result().Cookies())
}

func TestMagicLinkSuccessCreatesSessionAndRedirectsToRoot(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL, rec.Header().Get("Location"))
	require.NotNil(t, c.AppContext.Session())
	assert.Equal(t, th.BasicUser.Id, c.AppContext.Session().UserId)
	assert.NotEmpty(t, c.AppContext.Session().Token)

	var found bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == model.SessionCookieToken {
			found = true
			assert.Equal(t, c.AppContext.Session().Token, ck.Value)
		}
	}
	assert.True(t, found, "session cookie must be set")

	// token is single use
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.Error(t, err)
	_, rec2 := callMagicLinkLogin(t, th, "t="+token.Token, nil)
	assert.Contains(t, rec2.Header().Get("Location"), "/login?extra=login_error")
}

func TestMagicLinkSuccessWithRedirectTo(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := callMagicLinkLogin(t, th, "t="+token.Token+"&redirect_to="+url.QueryEscape("/team/channels/town-square"), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL+"/team/channels/town-square", rec.Header().Get("Location"))
}

func TestMagicLinkRedirectToExternalIsRejected(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := callMagicLinkLogin(t, th, "t="+token.Token+"&redirect_to="+url.QueryEscape("https://evil.example.com/x"), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	loc, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	site, err := url.Parse(testSiteURL)
	require.NoError(t, err)
	assert.Equal(t, site.Host, loc.Host)
}

func TestMagicLinkDeactivatedUserRendersErrorWithoutSession(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	_, appErr := th.App.UpdateActive(request.EmptyContext(th.TestLogger), th.BasicUser, false)
	require.Nil(t, appErr)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, nil)

	assert.Nil(t, c.Err)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Contains(t, rec.Body.String(), "Login+failed+because+your+account+has+been+deactivated.")
	assert.Empty(t, rec.Result().Cookies(), "no session cookie may be set")
	assert.Empty(t, c.AppContext.Session().UserId)
}

// registerTestGitLabProvider registers the test OAuth provider for GitLab and
// restores whatever was registered before when the test ends.
func registerTestGitLabProvider(t *testing.T) {
	t.Helper()
	previous := einterfaces.GetOAuthProvider(model.ServiceGitlab)
	einterfaces.RegisterOAuthProvider(model.ServiceGitlab, &MattermostTestProvider{})
	t.Cleanup(func() { einterfaces.RegisterOAuthProvider(model.ServiceGitlab, previous) })
}

func callOAuthLogin(t *testing.T, th *TestHelper, service, query string) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = testSiteURL
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = "hc-client-id"
		*cfg.GitLabSettings.Scope = "hcscope"
		*cfg.GitLabSettings.AuthEndpoint = "http://idp.example.com/oauth/authorize"
	})
	registerTestGitLabProvider(t)
	c := &Context{App: th.App, Params: &Params{Service: service}, AppContext: request.EmptyContext(th.TestLogger)}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, testSiteURL+"/oauth/"+service+"/login?"+query, nil)
	require.NoError(t, err)
	loginWithOAuth(c, rec, req)
	return c, rec
}

func decodeOAuthState(t *testing.T, loc string) map[string]string {
	t.Helper()
	u, err := url.Parse(loc)
	require.NoError(t, err)
	raw, err := base64.StdEncoding.DecodeString(u.Query().Get("state"))
	require.NoError(t, err)
	return model.MapFromJSON(strings.NewReader(string(raw)))
}

func TestOAuthLoginMissingService(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthLogin(t, th, "", "")

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthLoginInvalidRedirectRejected(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthLogin(t, th, "gitlab", "redirect_to="+url.QueryEscape("https://evil.example.com/x"))

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.invalid_redirect_url", c.Err.Id)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthLoginUnknownServiceFails(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthLogin(t, th, "nosuchservice", "")

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.user.authorize_oauth_user.unsupported.app_error", c.Err.Id)
	assert.Equal(t, http.StatusNotImplemented, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthLoginRedirectsToProvider(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthLogin(t, th, "gitlab", "")

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.True(t, strings.HasPrefix(loc, "http://idp.example.com/oauth/authorize?response_type=code&client_id=hc-client-id"), loc)
	assert.Contains(t, loc, "redirect_uri="+url.QueryEscape(testSiteURL+"/signup/gitlab/complete"))
	assert.Contains(t, loc, "&scope=hcscope")
	assert.NotContains(t, loc, "login_hint")

	state := decodeOAuthState(t, loc)
	assert.Equal(t, model.OAuthActionLogin, state["action"])
	assert.Equal(t, "false", state[model.UserAuthServiceIsMobile])
	assert.NotEmpty(t, state["token"])
	assert.NotContains(t, state, "redirect_to")
	assert.NotContains(t, state, "desktop_token")
	assert.NotContains(t, state, "invite_token")
	assert.NotContains(t, state, "invite_id")

	var found bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == app.CookieOAuth {
			found = true
			assert.NotEmpty(t, ck.Value)
		}
	}
	assert.True(t, found, "oauth cookie must be set")
}

func TestOAuthLoginForwardsParameters(t *testing.T) {
	th := Setup(t).InitBasic(t)
	q := url.Values{}
	q.Set("login_hint", "bob@example.com")
	q.Set("redirect_to", "/team/channels/town-square")
	q.Set("desktop_token", "dtok123")
	q.Set("t", "invtok")
	q.Set("id", "invid")
	c, rec := callOAuthLogin(t, th, "gitlab", q.Encode())

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.Contains(t, loc, "&login_hint="+url.QueryEscape("bob@example.com"))

	state := decodeOAuthState(t, loc)
	assert.Equal(t, "/team/channels/town-square", state["redirect_to"])
	assert.Equal(t, "dtok123", state["desktop_token"])
	assert.Equal(t, "invtok", state["invite_token"])
	assert.NotContains(t, state, "invite_id", "invite token takes precedence over invite id")
}

func TestOAuthLoginInviteIdUsedWithoutToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthLogin(t, th, "gitlab", "id=invid&redirect_to="+url.QueryEscape(testSiteURL+"/x"))

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := decodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, "invid", state["invite_id"])
	assert.NotContains(t, state, "invite_token")
	assert.Equal(t, testSiteURL+"/x", state["redirect_to"])
}

func callOAuthSignup(t *testing.T, th *TestHelper, service, query string, userCreation bool) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = testSiteURL
		*cfg.TeamSettings.EnableUserCreation = userCreation
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = "hc-client-id"
		*cfg.GitLabSettings.Scope = "hcscope"
		*cfg.GitLabSettings.AuthEndpoint = "http://idp.example.com/oauth/authorize"
	})
	registerTestGitLabProvider(t)
	c := &Context{App: th.App, Params: &Params{Service: service}, AppContext: request.EmptyContext(th.TestLogger)}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, testSiteURL+"/oauth/"+service+"/signup?"+query, nil)
	require.NoError(t, err)
	signupWithOAuth(c, rec, req)
	return c, rec
}

func TestOAuthSignupMissingService(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "", "", true)

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthSignupUserCreationDisabled(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "gitlab", "", false)

	assert.Nil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthSignupUnknownServiceFails(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "nosuchservice", "", true)

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.user.authorize_oauth_user.unsupported.app_error", c.Err.Id)
	assert.Equal(t, http.StatusNotImplemented, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestOAuthSignupRedirectsToProvider(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "gitlab", "", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.True(t, strings.HasPrefix(loc, "http://idp.example.com/oauth/authorize?response_type=code&client_id=hc-client-id"), loc)
	assert.Contains(t, loc, "redirect_uri="+url.QueryEscape(testSiteURL+"/signup/gitlab/complete"))

	state := decodeOAuthState(t, loc)
	assert.Equal(t, model.OAuthActionSignup, state["action"])
	assert.NotEmpty(t, state["token"])
	assert.NotContains(t, state, "desktop_token")
	assert.NotContains(t, state, "invite_token")
	assert.NotContains(t, state, "invite_id")

	var found bool
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == app.CookieOAuth {
			found = true
			assert.NotEmpty(t, ck.Value)
		}
	}
	assert.True(t, found, "oauth cookie must be set")
}

func TestOAuthSignupForwardsInviteTokenAndDesktopToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "gitlab", "t=invtok&id=invid&desktop_token=dtok123", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := decodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, model.OAuthActionSignup, state["action"])
	assert.Equal(t, "invtok", state["invite_token"])
	assert.Equal(t, "dtok123", state["desktop_token"])
	assert.NotContains(t, state, "invite_id", "invite token takes precedence over invite id")
}

func TestOAuthSignupForwardsInviteId(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callOAuthSignup(t, th, "gitlab", "id=invid", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := decodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, "invid", state["invite_id"])
	assert.NotContains(t, state, "invite_token")
	assert.NotContains(t, state, "desktop_token")
}

type failingResponseWriter struct {
	header http.Header
	writes int
}

func (w *failingResponseWriter) Header() http.Header { return w.header }
func (w *failingResponseWriter) WriteHeader(int)     {}
func (w *failingResponseWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("write failed")
}

func callAuthorizationServerMetadata(t *testing.T, th *TestHelper, enabled, dcr bool, siteURL string) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableOAuthServiceProvider = enabled
		*cfg.ServiceSettings.EnableDynamicClientRegistration = dcr
		*cfg.ServiceSettings.SiteURL = siteURL
	})
	c := &Context{App: th.App, Params: &Params{}, AppContext: request.EmptyContext(th.TestLogger), Logger: th.TestLogger}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, testSiteURL+model.OAuthMetadataEndpoint, nil)
	require.NoError(t, err)
	getAuthorizationServerMetadata(c, rec, req)
	return c, rec
}

func TestAuthorizationServerMetadataDisabled(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callAuthorizationServerMetadata(t, th, false, true, testSiteURL)

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.oauth.authorization_server_metadata.disabled.app_error", c.Err.Id)
	assert.Equal(t, http.StatusNotImplemented, c.Err.StatusCode)
	assert.Equal(t, 0, rec.Body.Len())
}

func TestAuthorizationServerMetadataSiteURLRequired(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callAuthorizationServerMetadata(t, th, true, false, "")

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.oauth.authorization_server_metadata.site_url_required.app_error", c.Err.Id)
	assert.Equal(t, http.StatusInternalServerError, c.Err.StatusCode)
	assert.Equal(t, 0, rec.Body.Len())
}

func TestAuthorizationServerMetadataSuccessWithoutRegistration(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callAuthorizationServerMetadata(t, th, true, false, testSiteURL)

	require.Nil(t, c.Err)
	var md model.AuthorizationServerMetadata
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &md))
	assert.Equal(t, testSiteURL, md.Issuer)
	assert.Equal(t, testSiteURL+"/oauth/authorize", md.AuthorizationEndpoint)
	assert.Equal(t, testSiteURL+"/oauth/access_token", md.TokenEndpoint)
	assert.Equal(t, []string{"code"}, md.ResponseTypesSupported)
	assert.Equal(t, []string{"authorization_code", "refresh_token"}, md.GrantTypesSupported)
	assert.Equal(t, []string{"user"}, md.ScopesSupported)
	assert.Empty(t, md.RegistrationEndpoint)
	assert.NotContains(t, rec.Body.String(), "registration_endpoint")
}

func TestAuthorizationServerMetadataIncludesRegistrationEndpoint(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := callAuthorizationServerMetadata(t, th, true, true, testSiteURL)

	require.Nil(t, c.Err)
	var md model.AuthorizationServerMetadata
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &md))
	assert.Equal(t, testSiteURL+"/api/v4/oauth/apps/register", md.RegistrationEndpoint)
	assert.Equal(t, testSiteURL, md.Issuer)
}

func TestAuthorizationServerMetadataWriteFailureDoesNotSetError(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableOAuthServiceProvider = true
		*cfg.ServiceSettings.SiteURL = testSiteURL
	})
	logger, buf := newCapturingLogger(t)
	c := &Context{App: th.App, Params: &Params{}, AppContext: request.EmptyContext(th.TestLogger), Logger: logger}
	w := &failingResponseWriter{header: http.Header{}}
	req, err := http.NewRequest(http.MethodGet, testSiteURL+model.OAuthMetadataEndpoint, nil)
	require.NoError(t, err)

	getAuthorizationServerMetadata(c, w, req)
	require.NoError(t, logger.Flush())

	assert.Nil(t, c.Err)
	assert.Equal(t, 1, w.writes)
	assert.Contains(t, buf.String(), "Error writing authorization server metadata response")
}

func TestAuthorizationServerMetadataSuccessLogsNothing(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableOAuthServiceProvider = true
		*cfg.ServiceSettings.SiteURL = testSiteURL
	})
	logger, buf := newCapturingLogger(t)
	c := &Context{App: th.App, Params: &Params{}, AppContext: request.EmptyContext(th.TestLogger), Logger: logger}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, testSiteURL+model.OAuthMetadataEndpoint, nil)
	require.NoError(t, err)

	getAuthorizationServerMetadata(c, rec, req)
	require.NoError(t, logger.Flush())

	assert.Nil(t, c.Err)
	assert.NotEmpty(t, rec.Body.String())
	assert.Empty(t, buf.String())
}

func newCapturingLogger(t *testing.T) (*mlog.Logger, *mlog.Buffer) {
	t.Helper()
	logger, err := mlog.NewLogger()
	require.NoError(t, err)
	buf := &mlog.Buffer{}
	require.NoError(t, mlog.AddWriterTarget(logger, buf, false, mlog.LvlWarn))
	t.Cleanup(func() { _ = logger.Shutdown() })
	return logger, buf
}
