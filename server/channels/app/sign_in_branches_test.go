// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

type faultDesktopTokenStore struct {
	store.DesktopTokensStore
	insertErr, consumeErr, deleteErr error
	deletedFor                       []string
}

func (s *faultDesktopTokenStore) Insert(token string, createAt int64, userID string, signIn *model.SignInRecord) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	return s.DesktopTokensStore.Insert(token, createAt, userID, signIn)
}

func (s *faultDesktopTokenStore) ConsumeToken(token string, minCreateAt int64) (*string, *model.SignInRecord, error) {
	if s.consumeErr != nil {
		return nil, nil, s.consumeErr
	}
	return s.DesktopTokensStore.ConsumeToken(token, minCreateAt)
}

func (s *faultDesktopTokenStore) DeleteByUserId(userID string) error {
	s.deletedFor = append(s.deletedFor, userID)
	if s.deleteErr != nil {
		return s.deleteErr
	}
	return s.DesktopTokensStore.DeleteByUserId(userID)
}

type faultTokenStore struct {
	store.TokenStore
	getErr, saveErr error
}

func (s *faultTokenStore) GetByToken(token string) (*model.Token, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.TokenStore.GetByToken(token)
}

func (s *faultTokenStore) Save(token *model.Token) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	return s.TokenStore.Save(token)
}

type faultSessionStore struct {
	store.SessionStore
	getSessionsErr, saveErr, lruErr, removeErr, removeAllErr, activeDevicesErr error
	updateDeviceIdErr, updatePropsErr, updateExpiresAtErr                      error
	// get, sessions and lru replace the store's answer when set.
	get      func(sessionIDOrToken string) (*model.Session, error)
	sessions []*model.Session
	lru      []*model.Session
}

func (s *faultSessionStore) Get(rctx request.CTX, sessionIDOrToken string) (*model.Session, error) {
	if s.get != nil {
		return s.get(sessionIDOrToken)
	}
	return s.SessionStore.Get(rctx, sessionIDOrToken)
}

func (s *faultSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	if s.getSessionsErr != nil {
		return nil, s.getSessionsErr
	}
	if s.sessions != nil {
		return s.sessions, nil
	}
	return s.SessionStore.GetSessions(rctx, userID)
}

func (s *faultSessionStore) GetLRUSessions(rctx request.CTX, userID string, limit, offset uint64) ([]*model.Session, error) {
	if s.lruErr != nil {
		return nil, s.lruErr
	}
	if s.lru != nil {
		return s.lru, nil
	}
	return s.SessionStore.GetLRUSessions(rctx, userID, limit, offset)
}

func (s *faultSessionStore) GetAllSessionsWithActiveDeviceIds() ([]*model.Session, error) {
	if s.activeDevicesErr != nil {
		return nil, s.activeDevicesErr
	}
	return s.SessionStore.GetAllSessionsWithActiveDeviceIds()
}

func (s *faultSessionStore) Save(rctx request.CTX, session *model.Session) (*model.Session, error) {
	if s.saveErr != nil {
		return nil, s.saveErr
	}
	return s.SessionStore.Save(rctx, session)
}

func (s *faultSessionStore) Remove(sessionIDOrToken string) error {
	if s.removeErr != nil {
		return s.removeErr
	}
	return s.SessionStore.Remove(sessionIDOrToken)
}

func (s *faultSessionStore) RemoveAllSessions() error {
	if s.removeAllErr != nil {
		return s.removeAllErr
	}
	return s.SessionStore.RemoveAllSessions()
}

func (s *faultSessionStore) UpdateDeviceId(id, deviceId, voIPDeviceId string, expiresAt int64) error {
	if s.updateDeviceIdErr != nil {
		return s.updateDeviceIdErr
	}
	return s.SessionStore.UpdateDeviceId(id, deviceId, voIPDeviceId, expiresAt)
}

func (s *faultSessionStore) UpdateProps(session *model.Session) error {
	if s.updatePropsErr != nil {
		return s.updatePropsErr
	}
	return s.SessionStore.UpdateProps(session)
}

func (s *faultSessionStore) UpdateExpiresAt(sessionID string, timestamp int64) error {
	if s.updateExpiresAtErr != nil {
		return s.updateExpiresAtErr
	}
	return s.SessionStore.UpdateExpiresAt(sessionID, timestamp)
}

type faultOAuthStore struct {
	store.OAuthStore
	removeAllAccessDataErr error
}

func (s *faultOAuthStore) RemoveAllAccessData() error {
	if s.removeAllAccessDataErr != nil {
		return s.removeAllAccessDataErr
	}
	return s.OAuthStore.RemoveAllAccessData()
}

type faultUserStore struct {
	store.UserStore
	updateLastLoginErr error
}

func (s *faultUserStore) UpdateLastLogin(userID string, lastLogin int64) error {
	if s.updateLastLoginErr != nil {
		return s.updateLastLoginErr
	}
	return s.UserStore.UpdateLastLogin(userID, lastLogin)
}

// signInFaultStore replaces the sub-stores that are set and passes the rest through.
type signInFaultStore struct {
	store.Store
	desktopTokens *faultDesktopTokenStore
	tokens        *faultTokenStore
	sessions      *faultSessionStore
	users         *faultUserStore
	oauth         *faultOAuthStore
}

func (s *signInFaultStore) DesktopTokens() store.DesktopTokensStore {
	if s.desktopTokens != nil {
		return s.desktopTokens
	}
	return s.Store.DesktopTokens()
}

func (s *signInFaultStore) Token() store.TokenStore {
	if s.tokens != nil {
		return s.tokens
	}
	return s.Store.Token()
}

func (s *signInFaultStore) Session() store.SessionStore {
	if s.sessions != nil {
		return s.sessions
	}
	return s.Store.Session()
}

func (s *signInFaultStore) OAuth() store.OAuthStore {
	if s.oauth != nil {
		return s.oauth
	}
	return s.Store.OAuth()
}

func (s *signInFaultStore) User() store.UserStore {
	if s.users != nil {
		return s.users
	}
	return s.Store.User()
}

// useFaultStore wraps the server's store for the rest of the test. Sub-stores
// left nil in faults pass through; the ones set get the real store underneath.
func useFaultStore(t *testing.T, th *TestHelper, faults signInFaultStore) {
	t.Helper()
	original := th.App.Srv().Store()
	if faults.desktopTokens != nil {
		faults.desktopTokens.DesktopTokensStore = original.DesktopTokens()
	}
	if faults.tokens != nil {
		faults.tokens.TokenStore = original.Token()
	}
	if faults.sessions != nil {
		faults.sessions.SessionStore = original.Session()
	}
	if faults.users != nil {
		faults.users.UserStore = original.User()
	}
	if faults.oauth != nil {
		faults.oauth.OAuthStore = original.OAuth()
	}
	faults.Store = original
	th.App.Srv().SetStore(&faults)
	t.Cleanup(func() { th.App.Srv().SetStore(original) })
}

func TestDesktopTokenStoreFailures(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("a token that can't be saved is refused and the user's tokens are cleared", func(t *testing.T) {
		tokens := &faultDesktopTokenStore{insertErr: assert.AnError, deleteErr: assert.AnError}
		useFaultStore(t, th, signInFaultStore{desktopTokens: tokens})

		token, appErr := th.App.GenerateAndSaveDesktopToken(time.Now().Unix(), th.BasicUser, nil)
		require.NotNil(t, appErr)
		assert.Nil(t, token)
		assert.Equal(t, "app.desktop_token.generateServerToken.invalid_or_expired", appErr.Id)
		assert.Equal(t, []string{th.BasicUser.Id}, tokens.deletedFor)
	})

	t.Run("a token that can't be consumed is refused", func(t *testing.T) {
		useFaultStore(t, th, signInFaultStore{desktopTokens: &faultDesktopTokenStore{consumeErr: assert.AnError}})

		user, signIn, appErr := th.App.ValidateDesktopToken(th.Context, model.NewRandomString(64), time.Now().Add(-TTL).Unix())
		require.NotNil(t, appErr)
		assert.Nil(t, user)
		assert.Nil(t, signIn)
		assert.Equal(t, "app.desktop_token.validate.invalid", appErr.Id)
		assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
	})

	t.Run("a failed cleanup of the user's other tokens still signs in", func(t *testing.T) {
		token, appErr := th.App.GenerateAndSaveDesktopToken(time.Now().Unix(), th.BasicUser, nil)
		require.Nil(t, appErr)
		tokens := &faultDesktopTokenStore{deleteErr: assert.AnError}
		useFaultStore(t, th, signInFaultStore{desktopTokens: tokens})

		user, _, appErr := th.App.ValidateDesktopToken(th.Context, *token, time.Now().Add(-TTL).Unix())
		require.Nil(t, appErr)
		assert.Equal(t, th.BasicUser.Id, user.Id)
		assert.Equal(t, []string{th.BasicUser.Id}, tokens.deletedFor)
	})
}

func TestAuthenticateUserForLoginBranches(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	password := model.NewTestPassword()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         "signin" + model.NewId() + "@example.com",
		Username:      "signin" + model.NewId(),
		Password:      password,
		EmailVerified: true,
	})
	require.Nil(t, appErr)

	t.Run("a blank password is refused", func(t *testing.T) {
		got, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, "", "", "", false)
		require.NotNil(t, appErr)
		assert.Nil(t, got)
		assert.Equal(t, "api.user.login.blank_pwd.app_error", appErr.Id)
	})

	t.Run("the right password signs in", func(t *testing.T) {
		got, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, password, "", "", false)
		require.Nil(t, appErr)
		assert.Equal(t, user.Id, got.Id)
	})

	useCWS := func(t *testing.T, token, loginID string) {
		th.App.Srv().SetCWSTokenOverride(token)
		th.App.Srv().SetCWSLoginIDOverride(loginID)
		t.Cleanup(func() {
			th.App.Srv().SetCWSTokenOverride("")
			th.App.Srv().SetCWSLoginIDOverride("")
		})
	}

	t.Run("CWS login refuses a bot", func(t *testing.T) {
		bot := th.CreateBot(t)
		token := model.NewId()
		useCWS(t, token, bot.Username)

		got, appErr := th.App.AuthenticateUserForLogin(th.Context, "", bot.Username, "", "", token, false)
		require.NotNil(t, appErr)
		assert.Nil(t, got)
	})

	t.Run("CWS login refuses a token that doesn't match", func(t *testing.T) {
		useCWS(t, model.NewId(), user.Username)

		got, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, "", "", model.NewId(), false)
		require.NotNil(t, appErr)
		assert.Nil(t, got)
		assert.Equal(t, "api.user.login_by_cws.invalid_token.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	for name, faults := range map[string]*faultTokenStore{
		"CWS login fails closed when used tokens can't be read": {getErr: assert.AnError},
		"CWS login fails closed when the token can't be stored": {saveErr: assert.AnError},
	} {
		t.Run(name, func(t *testing.T) {
			token := model.NewId()
			useCWS(t, token, user.Username)
			useFaultStore(t, th, signInFaultStore{tokens: faults})

			got, appErr := th.App.AuthenticateUserForLogin(th.Context, "", user.Username, "", "", token, false)
			require.NotNil(t, appErr)
			assert.Nil(t, got)
			assert.Equal(t, "api.user.login_by_cws.invalid_token.app_error", appErr.Id)
			assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		})
	}
}

// Not parallel: it sets the CWS token in the environment.
func TestCWSLoginTokenFromEnvironment(t *testing.T) {
	th := Setup(t).InitBasic(t)
	token := model.NewToken(model.TokenTypeCWSAccess, "").Token
	t.Setenv(cwsTokenEnv, token)
	th.App.Srv().SetCWSLoginIDOverride(th.BasicUser.Username)
	t.Cleanup(func() { th.App.Srv().SetCWSLoginIDOverride("") })

	user, appErr := th.App.AuthenticateUserForLogin(th.Context, "", th.BasicUser.Username, "", "", token, false)
	require.Nil(t, appErr)
	assert.Equal(t, th.BasicUser.Id, user.Id)
}

func TestDoLoginStoreFailures(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v4/users/login", nil)

	for name, tc := range map[string]struct {
		faults signInFaultStore
		opts   model.LoginOptions
		wantId string
	}{
		"other sessions on the device can't be read": {
			faults: signInFaultStore{sessions: &faultSessionStore{getSessionsErr: assert.AnError}},
			opts:   model.LoginOptions{DeviceId: "apple_rn:" + model.NewId()},
			wantId: "app.session.get_sessions.app_error",
		},
		"other sessions on the VoIP device can't be read": {
			faults: signInFaultStore{sessions: &faultSessionStore{getSessionsErr: assert.AnError}},
			opts:   model.LoginOptions{VoIPDeviceId: "apple_rn:" + model.NewId()},
			wantId: "app.session.get_sessions.app_error",
		},
		"the session can't be saved": {
			faults: signInFaultStore{sessions: &faultSessionStore{saveErr: assert.AnError}},
			wantId: "app.session.save.app_error",
		},
		"the last sign-in time can't be saved": {
			faults: signInFaultStore{users: &faultUserStore{updateLastLoginErr: assert.AnError}},
			wantId: "app.login.doLogin.updateLastLogin.error",
		},
	} {
		t.Run(name, func(t *testing.T) {
			useFaultStore(t, th, tc.faults)

			session, appErr := th.App.DoLogin(th.Context, w, r, th.BasicUser, tc.opts)
			require.NotNil(t, appErr)
			assert.Nil(t, session)
			assert.Equal(t, tc.wantId, appErr.Id)
			assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		})
	}

	t.Run("a failed clear of the imported-inactive mark still signs in", func(t *testing.T) {
		user := th.CreateUser(t)
		user.Props = model.StringMap{model.UserPropsKeyImportedInactive: "true"}
		user.Email = "not-an-email"

		session, appErr := th.App.DoLogin(th.Context, w, r, user, model.LoginOptions{SignIn: PasswordSignInRecord(user, false)})
		require.Nil(t, appErr)
		assert.Equal(t, user.Id, session.UserId)
	})
}

func TestAttachSessionCookiesSignInBranches(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	session := &model.Session{Token: model.NewId(), UserId: model.NewId()}
	session.GenerateCSRF()
	rctx := th.Context.WithSession(session)

	cookiesOf := func(w *httptest.ResponseRecorder) map[string]*http.Cookie {
		cookies := map[string]*http.Cookie{}
		for _, c := range w.Result().Cookies() {
			cookies[c.Name] = c
		}
		return cookies
	}

	t.Run("plain http without subdomain cookies", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
			*cfg.ServiceSettings.AllowCookiesForSubdomains = false
		})
		w := httptest.NewRecorder()
		th.App.AttachSessionCookies(rctx, w, httptest.NewRequest(http.MethodGet, "/", nil))

		cookies := cookiesOf(w)
		require.Len(t, cookies, 3)
		assert.Equal(t, session.Token, cookies[model.SessionCookieToken].Value)
		assert.True(t, cookies[model.SessionCookieToken].HttpOnly)
		assert.Equal(t, session.UserId, cookies[model.SessionCookieUser].Value)
		assert.Equal(t, session.GetCSRF(), cookies[model.SessionCookieCsrf].Value)
		for _, c := range cookies {
			assert.False(t, c.Secure)
			assert.Empty(t, c.Domain)
			assert.NotEqual(t, http.SameSiteNoneMode, c.SameSite)
		}
	})

	t.Run("embedded https on a Cloud workspace", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "https://acme.cloud.mattermost.com"
			*cfg.ServiceSettings.AllowCookiesForSubdomains = true
		})
		license := model.NewTestLicense()
		license.Features.Cloud = model.NewPointer(true)
		th.App.Srv().SetLicense(license)
		t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set(model.HeaderForwardedProto, "https")
		r.AddCookie(&http.Cookie{Name: "MMEMBED", Value: "1"})
		w := httptest.NewRecorder()
		th.App.AttachSessionCookies(rctx, w, r)

		cookies := cookiesOf(w)
		require.Len(t, cookies, 4)
		for _, name := range []string{model.SessionCookieToken, model.SessionCookieUser, model.SessionCookieCsrf} {
			assert.True(t, cookies[name].Secure, name)
			assert.Equal(t, "acme.cloud.mattermost.com", cookies[name].Domain, name)
			assert.Equal(t, http.SameSiteNoneMode, cookies[name].SameSite, name)
		}
		cloud := cookies[model.SessionCookieCloudUrl]
		assert.Equal(t, "acme", cloud.Value)
		assert.Equal(t, "mattermost.com", cloud.Domain)
		assert.True(t, cloud.Secure)
	})
}

func TestAttachCloudSessionCookie(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	for name, tc := range map[string]struct {
		siteURL    string
		wantValue  string
		wantDomain string
	}{
		"localhost":                 {siteURL: "http://localhost:8065", wantValue: "localhost", wantDomain: "localhost"},
		"a Cloud workspace":         {siteURL: "https://acme.cloud.mattermost.com", wantValue: "acme", wantDomain: "mattermost.com"},
		"not a Cloud workspace URL": {siteURL: "https://chat.example.com"},
		"no site URL":               {siteURL: ""},
	} {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SiteURL = tc.siteURL })
			w := httptest.NewRecorder()
			th.App.AttachCloudSessionCookie(th.Context, w, httptest.NewRequest(http.MethodGet, "/", nil))

			cookies := w.Result().Cookies()
			if tc.wantValue == "" {
				assert.Empty(t, cookies)
				return
			}
			require.Len(t, cookies, 1)
			assert.Equal(t, model.SessionCookieCloudUrl, cookies[0].Name)
			assert.Equal(t, tc.wantValue, cookies[0].Value)
			assert.Equal(t, tc.wantDomain, cookies[0].Domain)
		})
	}
}

func TestSessionStoreFailures(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	remoteUser, err := th.App.Srv().Store().User().Save(th.Context, &model.User{
		Email:    "remote" + model.NewId() + "@example.com",
		Username: "remote" + model.NewId(),
		RemoteId: model.NewPointer(model.NewId()),
	})
	require.NoError(t, err)

	oauthSession := func() *model.Session {
		return &model.Session{Id: model.NewId(), Token: model.NewId(), UserId: th.BasicUser.Id, IsOAuth: true}
	}

	for name, tc := range map[string]struct {
		faults *faultSessionStore
		oauth  *faultOAuthStore
		config func(cfg *model.Config)
		call   func() *model.AppError
		wantId string
	}{
		"listing a person's sessions": {
			faults: &faultSessionStore{getSessionsErr: assert.AnError},
			call: func() *model.AppError {
				_, appErr := th.App.GetSessions(th.Context, th.BasicUser.Id)
				return appErr
			},
			wantId: "app.session.get_sessions.app_error",
		},
		"listing least recently used sessions": {
			faults: &faultSessionStore{lruErr: assert.AnError},
			call: func() *model.AppError {
				_, appErr := th.App.GetLRUSessions(th.Context, th.BasicUser.Id, 10, 0)
				return appErr
			},
			wantId: "app.session.get_lru_sessions.app_error",
		},
		"creating a session when the session count can't be read": {
			faults: &faultSessionStore{lruErr: assert.AnError},
			call: func() *model.AppError {
				_, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				return appErr
			},
			wantId: "app.session.save.app_error",
		},
		"creating a session when a session over the limit can't be ended": {
			faults: &faultSessionStore{lru: []*model.Session{{Id: model.NewId(), UserId: th.BasicUser.Id}}, removeErr: assert.AnError},
			call: func() *model.AppError {
				_, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				return appErr
			},
			wantId: "app.session.save.app_error",
		},
		"creating a session for a remote user": {
			call: func() *model.AppError {
				_, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: remoteUser.Id})
				return appErr
			},
			wantId: "api.user.login.remote_users.login.error",
		},
		"a session token that doesn't match the stored session": {
			faults: &faultSessionStore{get: func(string) (*model.Session, error) {
				return &model.Session{Id: model.NewId(), Token: model.NewId(), UserId: th.BasicUser.Id}, nil
			}},
			call: func() *model.AppError {
				_, appErr := th.App.GetSession(model.NewId())
				return appErr
			},
			wantId: "api.context.invalid_session.error",
		},
		"ending a session that can't be found": {
			faults: &faultSessionStore{get: func(string) (*model.Session, error) { return nil, assert.AnError }},
			call:   func() *model.AppError { return th.App.RevokeSessionById(th.Context, model.NewId()) },
			wantId: "app.session.get.app_error",
		},
		"ending a session that can't be removed": {
			faults: &faultSessionStore{removeErr: assert.AnError},
			call: func() *model.AppError {
				return th.App.RevokeSession(th.Context, &model.Session{Id: model.NewId(), UserId: th.BasicUser.Id})
			},
			wantId: "app.session.remove.app_error",
		},
		"ending an OAuth session whose access data is gone": {
			call:   func() *model.AppError { return th.App.RevokeSession(th.Context, oauthSession()) },
			wantId: "app.session.remove.app_error",
		},
		"ending all sessions when they can't be listed": {
			faults: &faultSessionStore{getSessionsErr: assert.AnError},
			call:   func() *model.AppError { return th.App.RevokeAllSessions(th.Context, th.BasicUser.Id) },
			wantId: "app.session.get_sessions.app_error",
		},
		"ending all sessions when one can't be removed": {
			faults: &faultSessionStore{sessions: []*model.Session{{Id: model.NewId(), UserId: th.BasicUser.Id}}, removeErr: assert.AnError},
			call:   func() *model.AppError { return th.App.RevokeAllSessions(th.Context, th.BasicUser.Id) },
			wantId: "app.session.remove.app_error",
		},
		"ending all sessions when an OAuth one's access data is gone": {
			faults: &faultSessionStore{sessions: []*model.Session{oauthSession()}},
			call:   func() *model.AppError { return th.App.RevokeAllSessions(th.Context, th.BasicUser.Id) },
			wantId: "app.session.remove.app_error",
		},
		"ending every session when devices to wipe can't be listed": {
			faults: &faultSessionStore{activeDevicesErr: assert.AnError},
			config: func(cfg *model.Config) { cfg.MobileEphemeralModeSettings.Enable = model.NewPointer(true) },
			call:   func() *model.AppError { return th.App.RevokeSessionsFromAllUsers(th.Context) },
			wantId: "app.session.remove_all_sessions_for_team.app_error",
		},
		"ending every session when OAuth access data can't be removed": {
			oauth:  &faultOAuthStore{removeAllAccessDataErr: assert.AnError},
			call:   func() *model.AppError { return th.App.RevokeSessionsFromAllUsers(th.Context) },
			wantId: "app.oauth.remove_access_data.app_error",
		},
		"ending every session when sessions can't be removed": {
			faults: &faultSessionStore{removeAllErr: assert.AnError},
			call:   func() *model.AppError { return th.App.RevokeSessionsFromAllUsers(th.Context) },
			wantId: "app.session.remove_all_sessions_for_team.app_error",
		},
		"ending other sessions on an empty device": {
			call: func() *model.AppError {
				return th.App.RevokeOtherSessionsForDeviceId(th.Context, th.BasicUser.Id, "", "")
			},
			wantId: "app.session.revoke_other_sessions.empty_device_id.app_error",
		},
		"ending other sessions on an empty VoIP device": {
			call: func() *model.AppError {
				return th.App.RevokeOtherSessionsForVoIPDeviceId(th.Context, th.BasicUser.Id, "", "")
			},
			wantId: "app.session.revoke_other_sessions.empty_voip_device_id.app_error",
		},
		"attaching a device": {
			faults: &faultSessionStore{updateDeviceIdErr: assert.AnError},
			call: func() *model.AppError {
				return th.App.AttachDeviceId(model.NewId(), "apple_rn:"+model.NewId(), "", model.GetMillis())
			},
			wantId: "app.session.update_device_id.app_error",
		},
		"saving extra session props": {
			faults: &faultSessionStore{updatePropsErr: assert.AnError},
			call: func() *model.AppError {
				return th.App.SetExtraSessionProps(&model.Session{Id: model.NewId()}, map[string]string{"k": "v"})
			},
			wantId: "app.session.set_extra_session_prop.app_error",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.config != nil {
				th.App.UpdateConfig(tc.config)
				t.Cleanup(func() {
					th.App.UpdateConfig(func(cfg *model.Config) { cfg.MobileEphemeralModeSettings.Enable = model.NewPointer(false) })
				})
			}
			faults := signInFaultStore{oauth: tc.oauth}
			if tc.faults != nil {
				faults.sessions = tc.faults
			}
			useFaultStore(t, th, faults)

			appErr := tc.call()
			require.NotNil(t, appErr)
			assert.Equal(t, tc.wantId, appErr.Id)
		})
	}

	t.Run("an expiry that can't be saved leaves the session unextended", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = true })
		useFaultStore(t, th, signInFaultStore{sessions: &faultSessionStore{updateExpiresAtErr: assert.AnError}})
		session := &model.Session{Id: model.NewId(), UserId: th.BasicUser.Id}
		length := th.App.GetSessionLengthInMillis(session)
		session.ExpiresAt = model.GetMillis() + length - model.DayInMilliseconds
		expiresAt := session.ExpiresAt

		assert.False(t, th.App.ExtendSessionExpiryIfNeeded(th.Context, session))
		assert.Equal(t, expiresAt, session.ExpiresAt)
	})

	t.Run("an idle session is refused even when ending it fails", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
			*cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 5
		})
		idle := &model.Session{
			Id:             model.NewId(),
			Token:          model.NewId(),
			UserId:         th.BasicUser.Id,
			ExpiresAt:      model.GetMillis() + model.DayInMilliseconds,
			LastActivityAt: model.GetMillis() - model.DayInMilliseconds,
		}
		var revokeLookups atomic.Int32
		useFaultStore(t, th, signInFaultStore{sessions: &faultSessionStore{get: func(key string) (*model.Session, error) {
			if key == idle.Token {
				return idle, nil
			}
			revokeLookups.Add(1)
			return nil, assert.AnError
		}}})

		_, appErr := th.App.GetSession(idle.Token)
		require.NotNil(t, appErr)
		assert.Equal(t, "api.context.invalid_session.error", appErr.Id)
		require.Eventually(t, func() bool { return revokeLookups.Load() > 0 }, 5*time.Second, 10*time.Millisecond)
	})

	t.Run("no session", func(t *testing.T) {
		assert.True(t, th.App.isSessionIdleTimedOut(nil))
		assert.Zero(t, th.App.GetSessionLengthInMillis(nil))
	})
}
