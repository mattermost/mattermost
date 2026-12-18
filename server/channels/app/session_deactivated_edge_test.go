// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func deactivateUserForTest(t *testing.T, th *TestHelper, userID string) {
	t.Helper()
	current, appErr := th.App.GetUser(th.Context, userID)
	require.Nil(t, appErr)
	_, appErr = th.App.UpdateActive(th.Context, current, false)
	require.Nil(t, appErr)
}

// overrideSessionStore routes session store calls through sessions until the test ends.
func overrideSessionStore(t *testing.T, th *TestHelper, sessions store.SessionStore) store.Store {
	t.Helper()
	original := th.App.Srv().Store()
	th.App.Srv().SetStore(sessionStoreOverride{Store: original, sessions: sessions})
	t.Cleanup(func() { th.App.Srv().SetStore(original) })
	return original
}

func TestOAuthTokenForAccountDeactivatedDuringIssue(t *testing.T) {
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableOAuthServiceProvider = true
	})

	oapp, appErr := th.App.CreateOAuthApp(&model.OAuthApp{
		Name:         "DeactivatedDuringIssue_" + model.NewRandomString(10),
		CreatorId:    th.BasicUser2.Id,
		Homepage:     "https://nowhere.com",
		Description:  "test",
		CallbackUrls: []string{"https://example.com/callback"},
		ClientSecret: model.NewId(),
	})
	require.Nil(t, appErr)

	authorize := func(t *testing.T, userID string) string {
		t.Helper()
		redirectURL, appErr := th.App.AllowOAuthAppAccessToUser(th.Context, userID, &model.AuthorizeRequest{
			ResponseType: model.AuthCodeResponseType,
			ClientId:     oapp.Id,
			RedirectURI:  oapp.CallbackUrls[0],
			Scope:        "user",
			State:        "test_state",
		})
		require.Nil(t, appErr)
		uri, err := url.Parse(redirectURL)
		require.NoError(t, err)
		code := uri.Query().Get("code")
		require.NotEmpty(t, code)
		return code
	}

	exchangeCode := func(code string) (string, *model.AppError) {
		resp, appErr := th.App.GetOAuthAccessTokenForCodeFlow(th.Context, oapp.Id, model.AccessTokenGrantType, oapp.CallbackUrls[0], code, oapp.ClientSecret, "", "", "")
		if appErr != nil {
			return "", appErr
		}
		return resp.AccessToken, nil
	}

	testCases := []struct {
		name string
		// prepare runs before the session store is wrapped and returns the token request to run.
		prepare func(t *testing.T, user *model.User) func() (string, *model.AppError)
	}{
		{
			name: "authorization code grant",
			prepare: func(t *testing.T, user *model.User) func() (string, *model.AppError) {
				code := authorize(t, user.Id)
				return func() (string, *model.AppError) { return exchangeCode(code) }
			},
		},
		{
			name: "implicit grant",
			prepare: func(t *testing.T, user *model.User) func() (string, *model.AppError) {
				return func() (string, *model.AppError) {
					session, appErr := th.App.GetOAuthAccessTokenForImplicitFlow(th.Context, user.Id, &model.AuthorizeRequest{
						ResponseType: model.ImplicitResponseType,
						ClientId:     oapp.Id,
						RedirectURI:  oapp.CallbackUrls[0],
						Scope:        "user",
						State:        "test_state",
					})
					if appErr != nil {
						return "", appErr
					}
					return session.Token, nil
				}
			},
		},
		{
			name: "refresh token grant",
			prepare: func(t *testing.T, user *model.User) func() (string, *model.AppError) {
				resp, appErr := th.App.GetOAuthAccessTokenForCodeFlow(th.Context, oapp.Id, model.AccessTokenGrantType, oapp.CallbackUrls[0], authorize(t, user.Id), oapp.ClientSecret, "", "", "")
				require.Nil(t, appErr)
				require.NotEmpty(t, resp.RefreshToken)
				return func() (string, *model.AppError) {
					refreshed, appErr := th.App.GetOAuthAccessTokenForCodeFlow(th.Context, oapp.Id, model.RefreshTokenGrantType, oapp.CallbackUrls[0], "", oapp.ClientSecret, resp.RefreshToken, "", "")
					if appErr != nil {
						return "", appErr
					}
					return refreshed.AccessToken, nil
				}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			issue := tc.prepare(t, user)

			sessions := &beforeSaveSessionStore{beforeSave: func() { deactivateUserForTest(t, th, user.Id) }}
			sessions.SessionStore = th.App.Srv().Store().Session()
			original := overrideSessionStore(t, th, sessions)

			accessToken, issueErr := issue()

			th.App.Srv().SetStore(original)
			require.True(t, sessions.ran.Load(), "deactivation hook must run before the session insert")

			if issueErr == nil {
				_, getErr := th.App.GetSession(accessToken)
				assert.NotNil(t, getErr, "OAuth token of a deactivated account must not be usable")
			}

			stored, appErr := th.App.GetSessions(th.Context, user.Id)
			require.Nil(t, appErr)
			assert.Empty(t, stored, "no session may remain for a deactivated account")

			accessData, err := original.OAuth().GetAccessDataByUserForApp(user.Id, oapp.Id)
			require.NoError(t, err)
			assert.Empty(t, accessData, "no OAuth grant may remain for a deactivated account")
		})
	}
}

func TestUserAccessTokenSessionForAccountDeactivatedDuringCreate(t *testing.T) {
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableUserAccessTokens = true
	})

	testCases := []struct {
		name                   string
		deactivateBeforeInsert bool
		expectSession          bool
	}{
		{
			name:          "active account gets a working token session",
			expectSession: true,
		},
		{
			name:                   "account deactivated right before the token session is stored",
			deactivateBeforeInsert: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			token, appErr := th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{UserId: user.Id, Description: "test"})
			require.Nil(t, appErr)

			sessions := &beforeSaveSessionStore{SessionStore: th.App.Srv().Store().Session()}
			if tc.deactivateBeforeInsert {
				sessions.beforeSave = func() { deactivateUserForTest(t, th, user.Id) }
			}
			original := overrideSessionStore(t, th, sessions)

			session, firstErr := th.App.GetSession(token.Token)

			th.App.Srv().SetStore(original)
			require.Equal(t, int32(1), sessions.saves.Load(), "the token session must be created by this request")

			if tc.expectSession {
				require.Nil(t, firstErr)
				assert.Equal(t, user.Id, session.UserId)
				_, getErr := th.App.GetSession(token.Token)
				require.Nil(t, getErr)
				return
			}

			require.True(t, sessions.ran.Load(), "deactivation hook must run before the session insert")

			_, getErr := th.App.GetSession(token.Token)
			assert.NotNil(t, getErr, "token of a deactivated account must not authenticate")

			stored, appErr := th.App.GetSessions(th.Context, user.Id)
			require.Nil(t, appErr)
			assert.Empty(t, stored, "no session may remain for a deactivated account")
		})
	}
}

// afterGetSessionStore runs afterGet once, right after the row for token was read.
type afterGetSessionStore struct {
	store.SessionStore
	token    string
	afterGet func()
	ran      atomic.Bool
}

func (s *afterGetSessionStore) Get(rctx request.CTX, sessionIDOrToken string) (*model.Session, error) {
	session, err := s.SessionStore.Get(rctx, sessionIDOrToken)
	if err == nil && sessionIDOrToken == s.token && s.ran.CompareAndSwap(false, true) {
		s.afterGet()
	}
	return session, err
}

func TestSessionNotRecachedAfterDeactivation(t *testing.T) {
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ExtendSessionLengthWithActivity = true
	})

	testCases := []struct {
		name string
		// inFlight deactivates the account while a request that already loaded session is running.
		inFlight func(t *testing.T, user *model.User, session *model.Session)
	}{
		{
			name: "session read from the database before the deactivation",
			inFlight: func(t *testing.T, user *model.User, session *model.Session) {
				th.App.ClearSessionCacheForUser(user.Id)
				sessions := &afterGetSessionStore{
					SessionStore: th.App.Srv().Store().Session(),
					token:        session.Token,
					afterGet:     func() { deactivateUserForTest(t, th, user.Id) },
				}
				original := overrideSessionStore(t, th, sessions)

				_, _ = th.App.GetSession(session.Token)

				th.App.Srv().SetStore(original)
				require.True(t, sessions.ran.Load(), "deactivation hook must run after the session row was read")
			},
		},
		{
			name: "session expiry extended after the deactivation",
			inFlight: func(t *testing.T, user *model.User, session *model.Session) {
				loaded := session.DeepCopy()
				loaded.ExpiresAt = model.GetMillis() + th.App.GetSessionLengthInMillis(loaded) - model.DayInMilliseconds

				deactivateUserForTest(t, th, user.Id)

				th.App.ExtendSessionExpiryIfNeeded(th.Context, loaded)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
			require.Nil(t, appErr)

			tc.inFlight(t, user, session)

			_, getErr := th.App.GetSession(session.Token)
			assert.NotNil(t, getErr, "session of a deactivated account must not be usable after the deactivation")
		})
	}
}

// laggingReplicaSessionStore hides sessions saved through it from GetSessions calls that
// do not ask for the master database, as a read replica that has not caught up would.
type laggingReplicaSessionStore struct {
	store.SessionStore
	mut   sync.Mutex
	saved map[string]bool
}

func (s *laggingReplicaSessionStore) Save(rctx request.CTX, session *model.Session) (*model.Session, error) {
	saved, err := s.SessionStore.Save(rctx, session)
	if err == nil {
		s.mut.Lock()
		s.saved[saved.Id] = true
		s.mut.Unlock()
	}
	return saved, err
}

func (s *laggingReplicaSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	sessions, err := s.SessionStore.GetSessions(rctx, userID)
	if err != nil || store.HasMaster(rctx.Context()) {
		return sessions, err
	}
	s.mut.Lock()
	defer s.mut.Unlock()
	visible := make([]*model.Session, 0, len(sessions))
	for _, session := range sessions {
		if !s.saved[session.Id] {
			visible = append(visible, session)
		}
	}
	return visible, nil
}

// afterMasterReadUserStore runs afterRead once, right after the user was read from the master database.
type afterMasterReadUserStore struct {
	store.UserStore
	userID    string
	afterRead func()
	ran       atomic.Bool
}

func (s *afterMasterReadUserStore) GetProfileByIds(rctx request.CTX, userIDs []string, options *store.UserGetByIdsOpts, allowFromCache bool) ([]*model.User, error) {
	users, err := s.UserStore.GetProfileByIds(rctx, userIDs, options, allowFromCache)
	if err == nil && store.HasMaster(rctx.Context()) && len(userIDs) == 1 && userIDs[0] == s.userID && s.ran.CompareAndSwap(false, true) {
		s.afterRead()
	}
	return users, err
}

type sessionAndUserStoreOverride struct {
	store.Store
	sessions store.SessionStore
	users    store.UserStore
}

func (s sessionAndUserStoreOverride) Session() store.SessionStore { return s.sessions }
func (s sessionAndUserStoreOverride) User() store.UserStore       { return s.users }

func TestDoLoginWithAccountDeactivatedAfterActiveCheckWithLaggingReplica(t *testing.T) {
	th := Setup(t)

	user := th.CreateUser(t)
	loadedUser := user.DeepCopy()

	original := th.App.Srv().Store()
	sessions := &laggingReplicaSessionStore{SessionStore: original.Session(), saved: map[string]bool{}}
	users := &afterMasterReadUserStore{UserStore: original.User(), userID: user.Id}
	users.afterRead = func() { deactivateUserForTest(t, th, user.Id) }
	th.App.Srv().SetStore(sessionAndUserStoreOverride{Store: original, sessions: sessions, users: users})
	t.Cleanup(func() { th.App.Srv().SetStore(original) })

	session, loginErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), loadedUser, model.LoginOptions{})

	th.App.Srv().SetStore(original)
	require.True(t, users.ran.Load(), "deactivation hook must run after the active check read the user")

	if loginErr == nil {
		_, getErr := th.App.GetSession(session.Token)
		assert.NotNil(t, getErr, "session for a deactivated account must not be usable")
	}

	stored, err := original.Session().GetSessions(th.Context, user.Id)
	require.NoError(t, err)
	assert.Empty(t, stored, "no session may remain for a deactivated account")
}
