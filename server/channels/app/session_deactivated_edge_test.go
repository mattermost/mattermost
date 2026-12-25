// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

			// The refresh grant can fail instead: deactivation removes the grant it updates.
			if issueErr != nil {
				return
			}

			_, getErr := th.App.GetSession(accessToken)
			require.NotNil(t, getErr, "OAuth token of a deactivated account must be refused")
			assert.Equal(t, http.StatusUnauthorized, getErr.StatusCode)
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

			require.NotNil(t, firstErr, "token of a deactivated account must not authenticate")
			assert.Equal(t, http.StatusUnauthorized, firstErr.StatusCode)

			_, getErr := th.App.GetSession(token.Token)
			assert.NotNil(t, getErr, "token of a deactivated account must not authenticate")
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

func TestSessionRefusedAfterDeactivationDuringRequest(t *testing.T) {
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
			assert.NotNil(t, getErr, "session of a deactivated account must be refused after the deactivation")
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

func TestDeactivationRevokesSessionHiddenByLaggingReplica(t *testing.T) {
	th := Setup(t)

	user := th.CreateUser(t)

	original := th.App.Srv().Store()
	sessions := &laggingReplicaSessionStore{SessionStore: original.Session(), saved: map[string]bool{}}
	overrideSessionStore(t, th, sessions)

	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
	require.Nil(t, appErr)

	deactivateUserForTest(t, th, user.Id)

	th.App.Srv().SetStore(original)

	_, err := original.Session().Get(th.Context, session.Token)
	var nfErr *store.ErrNotFound
	assert.ErrorAs(t, err, &nfErr, "deactivation must revoke a session the replica does not list yet")
}

// countingGetSessionStore counts lookups by token, not the background revocation's lookup by ID.
type countingGetSessionStore struct {
	store.SessionStore
	token string
	gets  atomic.Int32
}

func (s *countingGetSessionStore) Get(rctx request.CTX, sessionIDOrToken string) (*model.Session, error) {
	if sessionIDOrToken == s.token {
		s.gets.Add(1)
	}
	return s.SessionStore.Get(rctx, sessionIDOrToken)
}

func TestCachedSessionRefusedAfterDeactivation(t *testing.T) {
	th := Setup(t)

	user := th.CreateUser(t)
	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
	require.Nil(t, appErr)

	_, appErr = th.App.GetSession(session.Token)
	require.Nil(t, appErr)

	current, appErr := th.App.GetUser(th.Context, user.Id)
	require.Nil(t, appErr)
	current.DeleteAt = model.GetMillis()
	_, err := th.App.Srv().Store().User().Update(th.Context, current, true)
	require.NoError(t, err)
	th.App.InvalidateCacheForUser(user.Id)

	sessions := &countingGetSessionStore{SessionStore: th.App.Srv().Store().Session(), token: session.Token}
	original := overrideSessionStore(t, th, sessions)
	_, getErr := th.App.GetSession(session.Token)
	th.App.Srv().SetStore(original)
	require.Zero(t, sessions.gets.Load(), "the session must be served from the cache")
	require.NotNil(t, getErr, "a cached session of a deactivated account must be refused")
	assert.Equal(t, http.StatusUnauthorized, getErr.StatusCode)

	require.Eventually(t, func() bool {
		_, err := th.App.Srv().Store().Session().Get(th.Context, session.Token)
		var nfErr *store.ErrNotFound
		return errors.As(err, &nfErr)
	}, 5*time.Second, 50*time.Millisecond, "the refused session must be revoked")
}

func TestReactivationRevokesSessions(t *testing.T) {
	th := Setup(t)

	t.Run("sessions saved while deactivated are revoked", func(t *testing.T) {
		user := th.CreateUser(t)
		deactivateUserForTest(t, th, user.Id)

		session, err := th.App.Srv().Store().Session().Save(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
		require.NoError(t, err)

		current, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateActive(th.Context, current, true)
		require.Nil(t, appErr)

		_, getErr := th.App.GetSession(session.Token)
		assert.NotNil(t, getErr, "a session saved while deactivated must not work after reactivation")

		stored, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
		require.NoError(t, err)
		assert.Empty(t, stored)
	})

	t.Run("a failed revocation keeps the account deactivated and a retry revokes", func(t *testing.T) {
		user := th.CreateUser(t)
		deactivateUserForTest(t, th, user.Id)

		session, err := th.App.Srv().Store().Session().Save(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
		require.NoError(t, err)

		current, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)

		sessions := &failingRemoveSessionStore{SessionStore: th.App.Srv().Store().Session()}
		original := overrideSessionStore(t, th, sessions)
		_, appErr = th.App.UpdateActive(th.Context, current.DeepCopy(), true)
		th.App.Srv().SetStore(original)
		require.NotNil(t, appErr)

		stillDeactivated, err := th.App.Srv().Store().User().GetProfileByIds(RequestContextWithMaster(th.Context), []string{user.Id}, nil, false)
		require.NoError(t, err)
		require.Len(t, stillDeactivated, 1)
		assert.NotZero(t, stillDeactivated[0].DeleteAt, "the account must stay deactivated when revocation fails")

		_, appErr = th.App.UpdateActive(th.Context, current.DeepCopy(), true)
		require.Nil(t, appErr)

		_, getErr := th.App.GetSession(session.Token)
		assert.NotNil(t, getErr, "the retry must revoke the session saved while deactivated")
	})

	t.Run("activating an active account keeps its sessions", func(t *testing.T) {
		user := th.CreateUser(t)
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles})
		require.Nil(t, appErr)

		current, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateActive(th.Context, current, true)
		require.Nil(t, appErr)

		_, getErr := th.App.GetSession(session.Token)
		assert.Nil(t, getErr)
	})
}

type failingRemoveSessionStore struct {
	store.SessionStore
}

func (s *failingRemoveSessionStore) Remove(sessionIDOrToken string) error {
	return errors.New("remove failed")
}

// recordingInvalidationUserStore records when the profile cache of userID is invalidated.
type recordingInvalidationUserStore struct {
	store.UserStore
	userID string
	mut    sync.Mutex
	times  []time.Time
}

func (s *recordingInvalidationUserStore) InvalidateProfileCacheForUser(userID string) {
	if userID == s.userID {
		s.mut.Lock()
		s.times = append(s.times, time.Now())
		s.mut.Unlock()
	}
	s.UserStore.InvalidateProfileCacheForUser(userID)
}

func (s *recordingInvalidationUserStore) spanSinceFirst() time.Duration {
	s.mut.Lock()
	defer s.mut.Unlock()
	if len(s.times) == 0 {
		return 0
	}
	return s.times[len(s.times)-1].Sub(s.times[0])
}

type userStoreOverride struct {
	store.Store
	users store.UserStore
}

func (s userStoreOverride) User() store.UserStore { return s.users }

func TestDeactivationClearsUserCacheAgainAfterDelay(t *testing.T) {
	th := Setup(t)

	previousDelay := userCacheReclearDelay
	userCacheReclearDelay = 200 * time.Millisecond
	t.Cleanup(func() { userCacheReclearDelay = previousDelay })

	user := th.CreateUser(t)
	original := th.App.Srv().Store()
	users := &recordingInvalidationUserStore{UserStore: original.User(), userID: user.Id}
	th.App.Srv().SetStore(userStoreOverride{Store: original, users: users})
	t.Cleanup(func() { th.App.Srv().SetStore(original) })

	deactivateUserForTest(t, th, user.Id)

	require.Eventually(t, func() bool {
		return users.spanSinceFirst() >= userCacheReclearDelay
	}, 5*time.Second, 20*time.Millisecond, "the user cache must be cleared again after the delay")
}
