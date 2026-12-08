// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	saml2 "github.com/mattermost/gosaml2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func serveWeb(th *TestHelper, req *http.Request) *httptest.ResponseRecorder {
	res := httptest.NewRecorder()
	th.Web.MainRouter.ServeHTTP(res, req)
	return res
}

func hasSessionCookie(res *httptest.ResponseRecorder) bool {
	for _, c := range res.Result().Cookies() {
		if c.Name == model.SessionCookieToken && c.Value != "" {
			return true
		}
	}
	return false
}

func newEmailUser(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         "person-" + model.NewId() + "@example.com",
		Username:      "person" + model.NewId(),
		Password:      model.NewTestPassword(),
		EmailVerified: true,
	})
	require.Nil(t, appErr)
	return user
}

func deactivatedUser(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	user := newEmailUser(t, th)
	user, appErr := th.App.UpdateActive(th.Context, user, false)
	require.Nil(t, appErr)
	return user
}

func TestMagicLinkHandlerBranches(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicense("guest_accounts"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GuestAccountsSettings.Enable = true
		*cfg.GuestAccountsSettings.EnableGuestMagicLink = true
	})

	newGuest := func(t *testing.T) *model.User {
		t.Helper()
		guest, appErr := th.App.CreateGuest(th.Context, &model.User{
			Email:    "magic-" + model.NewId() + "@example.com",
			Username: "magic" + model.NewId(),
			Password: model.NewTestPassword(),
		})
		require.Nil(t, appErr)
		return guest
	}
	tokenFor := func(t *testing.T, user *model.User) string {
		t.Helper()
		token := model.NewToken(model.TokenTypeGuestMagicLink, model.MapToJSON(map[string]string{"email": user.Email}))
		require.NoError(t, th.App.Srv().Store().Token().Save(token))
		return token.Token
	}
	get := func(query string) *httptest.ResponseRecorder {
		return serveWeb(th, httptest.NewRequest(http.MethodGet, "/login/one_time_link"+query, nil))
	}

	t.Run("magic link turned off", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.EnableGuestMagicLink = false })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.EnableGuestMagicLink = true })
		})
		res := get("?t=" + model.NewId())
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/login?extra=login_error")
	})

	t.Run("already signed in", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
		require.Nil(t, appErr)
		req := httptest.NewRequest(http.MethodGet, "/login/one_time_link?t="+model.NewId(), nil)
		req.Header.Set(model.HeaderAuth, model.HeaderBearer+" "+session.Token)
		res := serveWeb(th, req)
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/error?type=magic_link_already_logged_in")
	})

	t.Run("no token", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, get("").Code)
	})

	t.Run("a token that does not work", func(t *testing.T) {
		res := get("?t=" + model.NewId())
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/login?extra=login_error")
	})

	t.Run("a deactivated guest", func(t *testing.T) {
		guest := newGuest(t)
		_, appErr := th.App.UpdateActive(th.Context, guest, false)
		require.Nil(t, appErr)
		res := get("?t=" + tokenFor(t, guest))
		assert.False(t, hasSessionCookie(res))
	})

	t.Run("redirects where asked", func(t *testing.T) {
		res := get("?t=" + tokenFor(t, newGuest(t)) + "&redirect_to=" + url.QueryEscape("/team/channels/town-square"))
		require.Equal(t, http.StatusFound, res.Code)
		assert.True(t, strings.HasSuffix(res.Header().Get("Location"), "/team/channels/town-square"), res.Header().Get("Location"))
	})

	t.Run("rate limited", func(t *testing.T) {
		settings := &model.RateLimitSettings{}
		settings.SetDefaults()
		*settings.PerSec = 1
		*settings.MaxBurst = 0
		*settings.VaryByRemoteAddr = true
		limiter, err := app.NewRateLimiter(settings, nil)
		require.NoError(t, err)
		th.App.Srv().RateLimiter = limiter
		t.Cleanup(func() { th.App.Srv().RateLimiter = nil })

		first := get("?t=" + model.NewId())
		assert.Equal(t, http.StatusFound, first.Code)
		second := get("?t=" + model.NewId())
		assert.Equal(t, http.StatusTooManyRequests, second.Code)
	})
}

func TestSamlHandlersWithoutSaml(t *testing.T) {
	th := Setup(t)
	assert.Equal(t, http.StatusFound, serveWeb(th, httptest.NewRequest(http.MethodGet, "/login/sso/saml", nil)).Code)
	assert.Equal(t, http.StatusFound, postCompleteSaml(t, th, "xml", "").Code)
}

func TestLoginWithSamlBranches(t *testing.T) {
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)

	var relayProps map[string]string
	fakeSaml.On("BuildRequest", mock.Anything, mock.AnythingOfType("string")).
		Run(func(args mock.Arguments) {
			props, err := model.VerifySamlRelayState(th.App.SamlRelayStateSigningKey(), args.String(1))
			require.NoError(t, err)
			relayProps = props
		}).
		Return(&model.SamlAuthRequest{URL: "https://idp.example.com/sso"}, nil)

	get := func(query url.Values) *httptest.ResponseRecorder {
		relayProps = nil
		return serveWeb(th, httptest.NewRequest(http.MethodGet, "/login/sso/saml?"+query.Encode(), nil))
	}

	t.Run("signup with an invite token", func(t *testing.T) {
		res := get(url.Values{"action": {model.OAuthActionSignup}, "t": {"invite-token"}})
		require.Equal(t, http.StatusFound, res.Code)
		assert.Equal(t, "invite-token", relayProps["invite_token"])
	})

	t.Run("switching from email", func(t *testing.T) {
		res := get(url.Values{"action": {model.OAuthActionEmailToSSO}, "email_token": {"email-token"}})
		require.Equal(t, http.StatusFound, res.Code)
		assert.Equal(t, "email-token", relayProps["email_token"])
	})

	t.Run("mobile with an invalid redirect", func(t *testing.T) {
		res := get(url.Values{"action": {model.OAuthActionMobile}, "redirect_to": {"randomScheme://"}})
		assert.Nil(t, relayProps)
		assert.Contains(t, res.Body.String(), "<!-- mobile app message -->")
	})

	t.Run("mobile code exchange values", func(t *testing.T) {
		res := get(url.Values{
			"action":                {model.OAuthActionMobile},
			"redirect_to":           {"mmauth://callback"},
			"state":                 {"s"},
			"code_challenge":        {"c"},
			"code_challenge_method": {"S256"},
		})
		require.Equal(t, http.StatusFound, res.Code)
		assert.Equal(t, "mmauth://callback", relayProps["redirect_to"])
		assert.Equal(t, "s", relayProps["state"])
		assert.Equal(t, "c", relayProps["code_challenge"])
		assert.Equal(t, "S256", relayProps["code_challenge_method"])
	})

	t.Run("desktop", func(t *testing.T) {
		res := get(url.Values{"desktop_token": {"client-token"}})
		require.Equal(t, http.StatusFound, res.Code)
		assert.Equal(t, "client-token", relayProps["desktop_token"])
	})

	t.Run("relay state too long", func(t *testing.T) {
		res := get(url.Values{"desktop_token": {strings.Repeat("d", maxRelayStatePropsSize)}})
		assert.Equal(t, http.StatusBadRequest, res.Code)
		assert.Nil(t, relayProps)
	})

	t.Run("the request cannot be built", func(t *testing.T) {
		fakeSaml.ExpectedCalls = nil
		fakeSaml.On("BuildRequest", mock.Anything, mock.Anything).
			Return(nil, model.NewAppError("BuildRequest", "ent.saml.build_request.app_error", nil, "", http.StatusInternalServerError))
		res := get(url.Values{})
		assert.Equal(t, http.StatusInternalServerError, res.Code)
	})
}

func TestCompleteSamlBranches(t *testing.T) {
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)

	relay := func(props map[string]string) string {
		return model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), props)
	}
	signInAs := func(user *model.User) {
		fakeSaml.On("DoLogin", mock.Anything, mock.Anything, mock.Anything).
			Return(user, (*saml2.AssertionInfo)(nil), false, nil).Once()
	}
	mobileRelay := relay(map[string]string{"action": model.OAuthActionMobile, "redirect_to": "mmauth://callback"})

	t.Run("a response too long, to the mobile app", func(t *testing.T) {
		// Called directly: the router caps the request body below this size.
		form := url.Values{"SAMLResponse": {strings.Repeat("x", maxSAMLResponseSize+1)}, "RelayState": {mobileRelay}}
		req := httptest.NewRequest(http.MethodPost, "/login/sso/saml", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		completeSaml(&Context{App: th.App, AppContext: th.Context, Logger: th.TestLogger}, res, req)
		assert.Contains(t, res.Body.String(), "<!-- mobile app message -->")
		fakeSaml.AssertNotCalled(t, "DoLogin", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("a deactivated account", func(t *testing.T) {
		signInAs(deactivatedUser(t, th))
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"action": model.OAuthActionLogin}))
		assert.Equal(t, http.StatusFound, res.Code)
		assert.False(t, hasSessionCookie(res))
	})

	t.Run("signup with an invite that does not work still signs in", func(t *testing.T) {
		signInAs(th.BasicUser)
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"action": model.OAuthActionSignup, "invite_id": model.NewId()}))
		require.Equal(t, http.StatusFound, res.Code)
		sessionFromCookie(t, th, res)
	})

	t.Run("switching from email", func(t *testing.T) {
		signInAs(newEmailUser(t, th))
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"action": model.OAuthActionEmailToSSO}))
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/login?extra=signin_change")
	})

	t.Run("desktop development build with a redirect", func(t *testing.T) {
		signInAs(th.BasicUser)
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"desktop_token": "dev-client", "redirect_to": "/team"}))
		require.Equal(t, http.StatusFound, res.Code)
		location, err := url.Parse(res.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "true", location.Query().Get("isDesktopDev"))
		assert.Equal(t, "/team", location.Query().Get("redirect_to"))
	})

	t.Run("mobile with a redirect gets the tokens", func(t *testing.T) {
		signInAs(th.BasicUser)
		res := postCompleteSaml(t, th, "xml", mobileRelay)
		assert.Contains(t, res.Body.String(), model.SessionCookieToken+"=")
	})

	t.Run("web with a redirect", func(t *testing.T) {
		signInAs(th.BasicUser)
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"action": model.OAuthActionLogin, "redirect_to": "/team"}))
		require.Equal(t, http.StatusFound, res.Code)
		assert.True(t, strings.HasSuffix(res.Header().Get("Location"), "/team"))
	})

	t.Run("mobile web view", func(t *testing.T) {
		signInAs(th.BasicUser)
		res := postCompleteSaml(t, th, "xml", relay(map[string]string{"action": model.OAuthActionMobile}))
		assert.Equal(t, http.StatusOK, res.Code)
	})
}

// gitLabSignIn completes a GitLab sign-in against a fake provider that reports
// the account whose email is set.
type gitLabSignIn struct {
	th       *TestHelper
	mu       sync.Mutex
	email    string
	username string
}

func newGitLabSignIn(t *testing.T, th *TestHelper) *gitLabSignIn {
	g := &gitLabSignIn{th: th}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"gitlab-token","token_type":"bearer"}`))
		case "/user":
			g.mu.Lock()
			defer g.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"email": g.email, "username": g.username})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(provider.Close)

	previous := einterfaces.GetOAuthProvider(model.ServiceGitlab)
	einterfaces.RegisterOAuthProvider(model.ServiceGitlab, gitLabTestProvider{})
	t.Cleanup(func() { einterfaces.RegisterOAuthProvider(model.ServiceGitlab, previous) })

	providerURL, err := url.Parse(provider.URL)
	require.NoError(t, err)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = model.NewId()
		*cfg.GitLabSettings.Secret = model.NewId()
		*cfg.GitLabSettings.AuthEndpoint = provider.URL + "/authorize"
		*cfg.GitLabSettings.TokenEndpoint = provider.URL + "/token"
		*cfg.GitLabSettings.UserAPIEndpoint = provider.URL + "/user"
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = providerURL.Hostname()
	})
	return g
}

func (g *gitLabSignIn) as(user *model.User) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.email = user.Email
	g.username = user.Username
}

func (g *gitLabSignIn) complete(t *testing.T, props map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	start := httptest.NewRecorder()
	loginURL, appErr := g.th.App.GetAuthorizationCode(g.th.Context, start, httptest.NewRequest(http.MethodGet, "/oauth/gitlab/login", nil),
		model.ServiceGitlab, props, "")
	require.Nil(t, appErr)
	parsed, err := url.Parse(loginURL)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/login/gitlab/complete?code=abc&state="+url.QueryEscape(parsed.Query().Get("state")), nil)
	for _, c := range start.Result().Cookies() {
		req.AddCookie(c)
	}
	return serveWeb(g.th, req)
}

func (g *gitLabSignIn) newUser(t *testing.T) *model.User {
	t.Helper()
	user, appErr := g.th.App.CreateUser(g.th.Context, &model.User{
		Email:    "gitlab-" + model.NewId() + "@example.com",
		Username: "gitlab" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, appErr)
	_, err := g.th.App.Srv().Store().User().UpdateAuthData(user.Id, model.ServiceGitlab, &user.Email, user.Email, true)
	require.NoError(t, err)
	return user
}

func TestCompleteOAuthBranches(t *testing.T) {
	th := Setup(t).InitBasic(t)
	gitlab := newGitLabSignIn(t, th)
	gitlab.as(gitlab.newUser(t))

	t.Run("no service", func(t *testing.T) {
		c := &Context{App: th.App, AppContext: th.Context, Logger: th.TestLogger, Params: &Params{}}
		completeOAuth(c, httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/oauth//complete", nil))
		require.NotNil(t, c.Err)
	})

	t.Run("no code", func(t *testing.T) {
		res := serveWeb(th, httptest.NewRequest(http.MethodGet, "/login/gitlab/complete", nil))
		assert.Equal(t, http.StatusTemporaryRedirect, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "oauth_missing_code")
	})

	t.Run("the account cannot be completed", func(t *testing.T) {
		email := newEmailUser(t, th)
		gitlab.as(email)
		t.Cleanup(func() { gitlab.as(gitlab.newUser(t)) })
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionLogin})
		assert.False(t, hasSessionCookie(res), "an email account cannot sign in through GitLab")
	})

	t.Run("switching from email", func(t *testing.T) {
		email := newEmailUser(t, th)
		gitlab.as(email)
		t.Cleanup(func() { gitlab.as(gitlab.newUser(t)) })
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionEmailToSSO, "email": email.Email})
		require.Equal(t, http.StatusTemporaryRedirect, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/login?extra=signin_change")
	})

	t.Run("switching to email", func(t *testing.T) {
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionSSOToEmail, "email": "person@example.com"})
		require.Equal(t, http.StatusTemporaryRedirect, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/claim?email="+url.QueryEscape("person@example.com"))
	})

	t.Run("desktop development build with a redirect", func(t *testing.T) {
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionLogin, "desktop_token": "dev-client", "redirect_to": "/team"})
		require.Equal(t, http.StatusTemporaryRedirect, res.Code)
		location, err := url.Parse(res.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "true", location.Query().Get("isDesktopDev"))
		assert.Equal(t, "/team", location.Query().Get("redirect_to"))
	})

	t.Run("old mobile app", func(t *testing.T) {
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionMobile})
		sessionFromCookie(t, th, res)
	})

	t.Run("mobile app with a redirect", func(t *testing.T) {
		res := gitlab.complete(t, map[string]string{"action": model.OAuthActionMobile, "redirect_to": "mmauth://callback"})
		assert.Contains(t, res.Body.String(), model.SessionCookieToken+"=")
	})
}

func TestLoginAndSignupWithOAuthBranches(t *testing.T) {
	th := Setup(t).InitBasic(t)
	newGitLabSignIn(t, th)

	noService := func(t *testing.T, handler func(*Context, http.ResponseWriter, *http.Request)) {
		c := &Context{App: th.App, AppContext: th.Context, Logger: th.TestLogger, Params: &Params{}}
		handler(c, httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/oauth//login", nil))
		require.NotNil(t, c.Err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		return serveWeb(th, httptest.NewRequest(http.MethodGet, path, nil))
	}

	t.Run("login", func(t *testing.T) {
		noService(t, loginWithOAuth)
		assert.Equal(t, http.StatusBadRequest, get("/oauth/gitlab/login?redirect_to="+url.QueryEscape("https://evil.example.com")).Code)

		res := get("/oauth/gitlab/login?redirect_to=" + url.QueryEscape("/team") + "&t=invite-token")
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/authorize")

		assert.NotEqual(t, http.StatusFound, get("/oauth/unknownservice/login").Code)
	})

	t.Run("mobile login", func(t *testing.T) {
		noService(t, mobileLoginWithOAuth)
		assert.NotEqual(t, http.StatusFound, get("/oauth/unknownservice/mobile_login").Code)
	})

	t.Run("signup", func(t *testing.T) {
		noService(t, signupWithOAuth)

		res := get("/oauth/gitlab/signup?id=" + model.NewId() + "&desktop_token=client")
		require.Equal(t, http.StatusFound, res.Code)
		assert.Contains(t, res.Header().Get("Location"), "/authorize")

		assert.NotEqual(t, http.StatusFound, get("/oauth/unknownservice/signup").Code)

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.EnableUserCreation = false })
		t.Cleanup(func() { th.App.UpdateConfig(func(cfg *model.Config) { *cfg.TeamSettings.EnableUserCreation = true }) })
		res = get("/oauth/gitlab/signup")
		assert.NotContains(t, res.Header().Get("Location"), "/authorize")
	})
}

func TestLoginByIntuneBranches(t *testing.T) {
	fakeIntune := &mocks.IntuneInterface{}
	app.RegisterIntuneInterface(func(*app.App) einterfaces.IntuneInterface { return fakeIntune })
	t.Cleanup(func() { app.RegisterIntuneInterface(nil) })
	th := Setup(t).InitBasic(t)
	fakeIntune.On("IsConfigured").Return(true)
	fakeIntune.On("Login", mock.Anything, "rejected-token").Return(nil, model.NewAppError("Login", "ent.intune.login.app_error", nil, "", http.StatusUnauthorized))

	post := func(body string) int {
		return serveWeb(th, httptest.NewRequest(http.MethodPost, "/oauth/intune", strings.NewReader(body))).Code
	}
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"not JSON":              {"{", http.StatusBadRequest},
		"no access token":       {`{}`, http.StatusBadRequest},
		"invalid VoIP device":   {`{"access_token":"t","voip_device_id":"bad"}`, http.StatusBadRequest},
		"the provider rejected": {`{"access_token":"rejected-token"}`, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, post(tc.body))
		})
	}
}

func TestOAuthServiceProviderBranches(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("authorization server metadata", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = false })
		assert.Equal(t, http.StatusNotImplemented, serveWeb(th, httptest.NewRequest(http.MethodGet, model.OAuthMetadataEndpoint, nil)).Code)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableOAuthServiceProvider = true
			*cfg.ServiceSettings.SiteURL = ""
		})
		assert.Equal(t, http.StatusInternalServerError, serveWeb(th, httptest.NewRequest(http.MethodGet, model.OAuthMetadataEndpoint, nil)).Code)

		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = "http://localhost:8065" })
		res := serveWeb(th, httptest.NewRequest(http.MethodGet, model.OAuthMetadataEndpoint, nil))
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		var metadata map[string]any
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &metadata))
		assert.NotEmpty(t, metadata["authorization_endpoint"])
	})

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = true })
	oauthApp, appErr := th.App.CreateOAuthApp(&model.OAuthApp{
		Name:         "Untrusted " + model.NewId(),
		CreatorId:    th.BasicUser.Id,
		Homepage:     "https://example.com",
		Description:  "test",
		CallbackUrls: []string{"https://example.com/callback"},
		ClientSecret: model.NewId(),
	})
	require.Nil(t, appErr)

	contextFor := func(userID string) *Context {
		c := &Context{App: th.App, AppContext: th.Context, Logger: th.TestLogger}
		c.AppContext = c.AppContext.WithSession(&model.Session{UserId: userID, Token: model.NewId()})
		return c
	}
	authorize := func(c *Context, query url.Values) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		authorizeOAuthPage(c, res, httptest.NewRequest(http.MethodGet, model.OAuthAuthorizeEndpoint+"?"+query.Encode(), nil))
		return res
	}
	request := func(clientID, redirect string) url.Values {
		return url.Values{"response_type": {model.AuthCodeResponseType}, "client_id": {clientID}, "redirect_uri": {redirect}, "state": {"s"}}
	}

	t.Run("authorization page", func(t *testing.T) {
		t.Run("service provider off", func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = false })
			t.Cleanup(func() {
				th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = true })
			})
			res := authorize(contextFor(th.BasicUser.Id), request(oauthApp.Id, oauthApp.CallbackUrls[0]))
			assert.NotEqual(t, http.StatusFound, res.Code)
		})

		t.Run("invalid request", func(t *testing.T) {
			res := authorize(contextFor(th.BasicUser.Id), url.Values{"client_id": {oauthApp.Id}})
			assert.Contains(t, res.Header().Get("Location")+res.Body.String(), "oauth_invalid_param")
		})

		t.Run("unknown app", func(t *testing.T) {
			res := authorize(contextFor(th.BasicUser.Id), request(model.NewId(), "https://example.com/callback"))
			assert.NotEqual(t, http.StatusFound, res.Code)
		})

		t.Run("not signed in", func(t *testing.T) {
			res := authorize(contextFor(""), request(oauthApp.Id, oauthApp.CallbackUrls[0]))
			require.Equal(t, http.StatusFound, res.Code)
			assert.Contains(t, res.Header().Get("Location"), "/login?redirect_to=")

			query := request(oauthApp.Id, oauthApp.CallbackUrls[0])
			query.Set("login_hint", model.UserAuthServiceSaml)
			res = authorize(contextFor(""), query)
			require.Equal(t, http.StatusFound, res.Code)
			assert.Contains(t, res.Header().Get("Location"), "/login/sso/saml?redirect_to=")
		})

		t.Run("a redirect the app did not register", func(t *testing.T) {
			res := authorize(contextFor(th.BasicUser.Id), request(oauthApp.Id, "https://evil.example.com/callback"))
			assert.Contains(t, res.Header().Get("Location")+res.Body.String(), "oauth_invalid_redirect_url")
		})

		t.Run("an app the person has not allowed shows the page", func(t *testing.T) {
			res := authorize(contextFor(th.BasicUser.Id), request(oauthApp.Id, oauthApp.CallbackUrls[0]))
			assert.Equal(t, "SAMEORIGIN", res.Header().Get("X-Frame-Options"))
		})

		t.Run("an app the person allowed before", func(t *testing.T) {
			person := newEmailUser(t, th)
			require.Nil(t, th.App.UpdatePreferences(th.Context, person.Id, model.Preferences{{
				UserId:   person.Id,
				Category: model.PreferenceCategoryAuthorizedOAuthApp,
				Name:     oauthApp.Id,
				Value:    "all",
			}}))
			res := authorize(contextFor(person.Id), request(oauthApp.Id, oauthApp.CallbackUrls[0]))
			require.Equal(t, http.StatusFound, res.Code)
			assert.Contains(t, res.Header().Get("Location"), "https://example.com/callback?code=")
		})
	})

	t.Run("authorize and deauthorize", func(t *testing.T) {
		c := contextFor(th.BasicUser.Id)
		authorizeOAuthApp(c, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, model.OAuthAuthorizeEndpoint, strings.NewReader("{")))
		require.NotNil(t, c.Err)

		c = contextFor(th.BasicUser.Id)
		deauthorizeOAuthApp(c, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, model.OAuthDeauthorizeEndpoint, strings.NewReader(`{"client_id":"bad"}`)))
		require.NotNil(t, c.Err)

		c = contextFor(th.BasicUser.Id)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = false })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableOAuthServiceProvider = true })
		})
		deauthorizeOAuthApp(c, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, model.OAuthDeauthorizeEndpoint, strings.NewReader(`{"client_id":"`+oauthApp.Id+`"}`)))
		require.NotNil(t, c.Err)
	})

	t.Run("access token with a body that does not parse", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, model.OAuthAccessTokenEndpoint, strings.NewReader("%zz"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		assert.Equal(t, http.StatusBadRequest, serveWeb(th, req).Code)
	})
}
