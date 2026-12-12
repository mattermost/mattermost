// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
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
		*cfg.GuestAccountsSettings.Enable = true
		cfg.GuestAccountsSettings.EnableGuestMagicLink = model.NewPointer(enabled)
	})
}

// newMagicLinkGuest creates a real guest, the only kind of user a magic link is issued to.
func newMagicLinkGuest(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	guest, appErr := th.App.CreateGuest(th.Context, &model.User{
		Email:         "guest-" + model.NewId() + "@example.com",
		Username:      "guest" + model.NewId(),
		Password:      model.NewTestPassword(),
		EmailVerified: true,
	})
	require.Nil(t, appErr)
	require.True(t, guest.IsGuest())
	return guest
}

func TestMagicLinkDisabledRedirectsWithError(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, false)
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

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
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

	_, rec := callMagicLinkLogin(t, th, "t="+token.Token, &model.Session{UserId: guest.Id})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL+"/error?type=magic_link_already_logged_in", rec.Header().Get("Location"))
	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	assert.NoError(t, err)
}

func TestMagicLinkEmptySessionUserIdIsNotLoggedIn(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, &model.Session{UserId: ""})

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL, rec.Header().Get("Location"))
	// A session with no user id is treated as anonymous, so a new session is created.
	assert.Equal(t, guest.Id, c.AppContext.Session().UserId)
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
	guest := newMagicLinkGuest(t, th)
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

	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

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
		token = saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)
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
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL, rec.Header().Get("Location"))
	require.NotNil(t, c.AppContext.Session())
	assert.Equal(t, guest.Id, c.AppContext.Session().UserId)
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
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

	_, rec := callMagicLinkLogin(t, th, "t="+token.Token+"&redirect_to="+url.QueryEscape("/team/channels/town-square"), nil)

	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, testSiteURL+"/team/channels/town-square", rec.Header().Get("Location"))
}

func TestMagicLinkRedirectToExternalIsRejected(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setMagicLinkEnabled(th, true)
	guest := newMagicLinkGuest(t, th)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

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
	guest := newMagicLinkGuest(t, th)
	_, appErr := th.App.UpdateActive(request.EmptyContext(th.TestLogger), guest, false)
	require.Nil(t, appErr)
	token := saveMagicLinkToken(t, th, model.TokenTypeGuestMagicLink, guest.Email)

	c, rec := callMagicLinkLogin(t, th, "t="+token.Token, nil)

	assert.Nil(t, c.Err)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Contains(t, rec.Body.String(), "Login+failed+because+your+account+has+been+deactivated.")
	assert.Empty(t, rec.Result().Cookies(), "no session cookie may be set")
	assert.Empty(t, c.AppContext.Session().UserId)
}
