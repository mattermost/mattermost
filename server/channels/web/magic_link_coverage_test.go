// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

const hcMagicSite = "http://localhost:8065"

func hcMagicLinkCall(t *testing.T, th *TestHelper, query string, session *model.Session) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	var rctx request.CTX = request.EmptyContext(th.TestLogger)
	if session != nil {
		rctx = rctx.WithSession(session)
	}
	c := &Context{App: th.App, Params: &Params{}, AppContext: rctx}
	c.SetSiteURLHeader(hcMagicSite)
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, th.App.GetSiteURL()+"/login/one_time_link?"+query, nil)
	require.NoError(t, err)
	loginWithMagicLinkToken(c, rec, req)
	return c, rec
}

func hcSaveMagicToken(t *testing.T, th *TestHelper, tokenType, email string) *model.Token {
	t.Helper()
	token := model.NewToken(tokenType, model.MapToJSON(map[string]string{"email": email}))
	require.NoError(t, th.App.Srv().Store().Token().Save(token))
	return token
}

func hcEnableMagicLink(th *TestHelper, enabled bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.GuestAccountsSettings.EnableGuestMagicLink = model.NewPointer(enabled)	})
}

func TestHC_MagicLinkDisabledRedirectsWithError(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, false)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := hcMagicLinkCall(t, th, "t="+token.Token, nil)

	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.Equal(t, hcMagicSite+"/login?extra=login_error&message=Magic link is disabled", loc)
	assert.Empty(t, rec.Result().Cookies())
	assert.Nil(t, c.Err)
	// token must not have been consumed
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err)
}

func TestHC_MagicLinkAlreadyLoggedIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := hcMagicLinkCall(t, th, "t="+token.Token, &model.Session{UserId: th.BasicUser.Id})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, hcMagicSite+"/error?type=magic_link_already_logged_in", rec.Header().Get("Location"))
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err)
}

func TestHC_MagicLinkEmptySessionUserIdIsNotLoggedIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := hcMagicLinkCall(t, th, "t="+token.Token, &model.Session{UserId: ""})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, hcMagicSite, rec.Header().Get("Location"))
}

func TestHC_MagicLinkMissingToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)

	c, rec := hcMagicLinkCall(t, th, "", nil)

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.user.guest_magic_link.missing_token.app_error", c.Err.Id)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
}

func TestHC_MagicLinkRateLimited(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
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
	th.App.Srv().RateLimiter = rl
	t.Cleanup(func() { th.App.Srv().RateLimiter = nil })

	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	// First request consumes the allowance (invalid token → login error redirect).
	_, rec1 := hcMagicLinkCall(t, th, "t="+model.NewId(), nil)
	require.Equal(t, http.StatusFound, rec1.Code)

	// Second request is throttled before the token is looked up.
	c, rec2 := hcMagicLinkCall(t, th, "t="+token.Token, nil)
	assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	assert.Empty(t, rec2.Header().Get("Location"))
	assert.Nil(t, c.Err)
	assert.Empty(t, rec2.Result().Cookies())
	_, err = th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err, "throttled request must not consume the token")
}

func TestHC_MagicLinkInvalidToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)

	c, rec := hcMagicLinkCall(t, th, "t="+model.NewId(), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Nil(t, c.Err)
	loc := rec.Header().Get("Location")
	assert.Contains(t, loc, hcMagicSite+"/login?extra=login_error&message=")
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_MagicLinkSuccessCreatesSessionAndRedirectsToRoot(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := hcMagicLinkCall(t, th, "t="+token.Token, nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, hcMagicSite, rec.Header().Get("Location"))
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
	_, rec2 := hcMagicLinkCall(t, th, "t="+token.Token, nil)
	assert.Contains(t, rec2.Header().Get("Location"), "/login?extra=login_error")
}

func TestHC_MagicLinkSuccessWithRedirectTo(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := hcMagicLinkCall(t, th, "t="+token.Token+"&redirect_to="+url.QueryEscape("/team/channels/town-square"), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, hcMagicSite+"/team/channels/town-square", rec.Header().Get("Location"))
}

func TestHC_MagicLinkRedirectToExternalIsRejected(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	_, rec := hcMagicLinkCall(t, th, "t="+token.Token+"&redirect_to="+url.QueryEscape("https://evil.example.com/x"), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	loc, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	site, err := url.Parse(hcMagicSite)
	require.NoError(t, err)
	assert.Equal(t, site.Host, loc.Host)
}

func TestHC_MagicLinkDeactivatedUserRendersErrorWithoutSession(t *testing.T) {
	th := Setup(t).InitBasic(t)
	hcEnableMagicLink(th, true)
	_, appErr := th.App.UpdateActive(request.EmptyContext(th.TestLogger), th.BasicUser, false)
	require.Nil(t, appErr)
	token := hcSaveMagicToken(t, th, model.TokenTypeGuestMagicLink, th.BasicUser.Email)

	c, rec := hcMagicLinkCall(t, th, "t="+token.Token, nil)

	assert.NotEqual(t, http.StatusFound, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	for _, ck := range rec.Result().Cookies() {
		assert.NotEqual(t, model.SessionCookieToken, ck.Name)
	}
	assert.Empty(t, c.AppContext.Session().UserId)
}

func hcOAuthLoginCall(t *testing.T, th *TestHelper, service, query string) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = hcMagicSite
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = "hc-client-id"
		*cfg.GitLabSettings.Scope = "hcscope"
		*cfg.GitLabSettings.AuthEndpoint = "http://idp.example.com/oauth/authorize"
	})
	einterfaces.RegisterOAuthProvider(model.ServiceGitlab, &MattermostTestProvider{})
	c := &Context{App: th.App, Params: &Params{Service: service}, AppContext: request.EmptyContext(th.TestLogger)}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, hcMagicSite+"/oauth/"+service+"/login?"+query, nil)
	require.NoError(t, err)
	loginWithOAuth(c, rec, req)
	return c, rec
}

func hcDecodeOAuthState(t *testing.T, loc string) map[string]string {
	t.Helper()
	u, err := url.Parse(loc)
	require.NoError(t, err)
	raw, err := base64.StdEncoding.DecodeString(u.Query().Get("state"))
	require.NoError(t, err)
	return model.MapFromJSON(strings.NewReader(string(raw)))
}

func TestHC_OAuthLoginMissingService(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthLoginCall(t, th, "", "")

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_OAuthLoginInvalidRedirectRejected(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthLoginCall(t, th, "gitlab", "redirect_to="+url.QueryEscape("https://evil.example.com/x"))

	require.NotNil(t, c.Err)
	assert.Equal(t, "api.invalid_redirect_url", c.Err.Id)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_OAuthLoginUnknownServiceFails(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthLoginCall(t, th, "nosuchservice", "")

	require.NotNil(t, c.Err)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHC_OAuthLoginRedirectsToProvider(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthLoginCall(t, th, "gitlab", "")

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.True(t, strings.HasPrefix(loc, "http://idp.example.com/oauth/authorize?response_type=code&client_id=hc-client-id"), loc)
	assert.Contains(t, loc, "redirect_uri="+url.QueryEscape(hcMagicSite+"/signup/gitlab/complete"))
	assert.Contains(t, loc, "&scope=hcscope")
	assert.NotContains(t, loc, "login_hint")

	state := hcDecodeOAuthState(t, loc)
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

func TestHC_OAuthLoginForwardsParameters(t *testing.T) {
	th := Setup(t).InitBasic(t)
	q := url.Values{}
	q.Set("login_hint", "bob@example.com")
	q.Set("redirect_to", "/team/channels/town-square")
	q.Set("desktop_token", "dtok123")
	q.Set("t", "invtok")
	q.Set("id", "invid")
	c, rec := hcOAuthLoginCall(t, th, "gitlab", q.Encode())

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.Contains(t, loc, "&login_hint="+url.QueryEscape("bob@example.com"))

	state := hcDecodeOAuthState(t, loc)
	assert.Equal(t, "/team/channels/town-square", state["redirect_to"])
	assert.Equal(t, "dtok123", state["desktop_token"])
	assert.Equal(t, "invtok", state["invite_token"])
	assert.NotContains(t, state, "invite_id", "invite token takes precedence over invite id")
}

func TestHC_OAuthLoginInviteIdUsedWithoutToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthLoginCall(t, th, "gitlab", "id=invid&redirect_to="+url.QueryEscape(hcMagicSite+"/x"))

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := hcDecodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, "invid", state["invite_id"])
	assert.NotContains(t, state, "invite_token")
	assert.Equal(t, hcMagicSite+"/x", state["redirect_to"])
}

func hcOAuthSignupCall(t *testing.T, th *TestHelper, service, query string, userCreation bool) (*Context, *httptest.ResponseRecorder) {
	t.Helper()
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = hcMagicSite
		*cfg.TeamSettings.EnableUserCreation = userCreation
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = "hc-client-id"
		*cfg.GitLabSettings.Scope = "hcscope"
		*cfg.GitLabSettings.AuthEndpoint = "http://idp.example.com/oauth/authorize"
	})
	einterfaces.RegisterOAuthProvider(model.ServiceGitlab, &MattermostTestProvider{})
	c := &Context{App: th.App, Params: &Params{Service: service}, AppContext: request.EmptyContext(th.TestLogger)}
	rec := httptest.NewRecorder()
	req, err := http.NewRequest(http.MethodGet, hcMagicSite+"/oauth/"+service+"/signup?"+query, nil)
	require.NoError(t, err)
	signupWithOAuth(c, rec, req)
	return c, rec
}

func TestHC_OAuthSignupMissingService(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "", "", true)

	require.NotNil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, c.Err.StatusCode)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_OAuthSignupUserCreationDisabled(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "gitlab", "", false)

	assert.Nil(t, c.Err)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_OAuthSignupUnknownServiceFails(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "nosuchservice", "", true)

	require.NotNil(t, c.Err)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Result().Cookies())
}

func TestHC_OAuthSignupRedirectsToProvider(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "gitlab", "", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	loc := rec.Header().Get("Location")
	assert.True(t, strings.HasPrefix(loc, "http://idp.example.com/oauth/authorize?response_type=code&client_id=hc-client-id"), loc)
	assert.Contains(t, loc, "redirect_uri="+url.QueryEscape(hcMagicSite+"/signup/gitlab/complete"))

	state := hcDecodeOAuthState(t, loc)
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

func TestHC_OAuthSignupForwardsInviteTokenAndDesktopToken(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "gitlab", "t=invtok&id=invid&desktop_token=dtok123", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := hcDecodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, model.OAuthActionSignup, state["action"])
	assert.Equal(t, "invtok", state["invite_token"])
	assert.Equal(t, "dtok123", state["desktop_token"])
	assert.NotContains(t, state, "invite_id", "invite token takes precedence over invite id")
}

func TestHC_OAuthSignupForwardsInviteId(t *testing.T) {
	th := Setup(t).InitBasic(t)
	c, rec := hcOAuthSignupCall(t, th, "gitlab", "id=invid", true)

	require.Nil(t, c.Err)
	require.Equal(t, http.StatusFound, rec.Code)
	state := hcDecodeOAuthState(t, rec.Header().Get("Location"))
	assert.Equal(t, "invid", state["invite_id"])
	assert.NotContains(t, state, "invite_token")
	assert.NotContains(t, state, "desktop_token")
}
