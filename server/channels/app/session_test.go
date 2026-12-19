// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/enterprise/metrics"
)

func TestGetSessionIdleTimeoutInMinutes(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	session := &model.Session{
		UserId: model.NewId(),
	}

	session, _ = th.App.CreateSession(th.Context, session)

	th.App.Srv().SetLicense(model.NewTestLicense("compliance"))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 5 })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = false })

	rsession, err := th.App.GetSession(session.Token)
	require.Nil(t, err)
	assert.Equal(t, rsession.Id, session.Id)

	// Test regular session, should timeout
	time := session.LastActivityAt - (1000 * 60 * 6)
	nErr := th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, time)
	require.NoError(t, nErr)
	th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

	rsession, err = th.App.GetSession(session.Token)
	require.NotNil(t, err)
	assert.Equal(t, "api.context.invalid_session.error", err.Id)
	assert.Equal(t, "idle timeout, session_id="+session.Id, err.DetailedError)
	assert.Nil(t, rsession)
	assertErrorTextOmitsSubmittedValue(t, err, session.Token)

	// Test oauth session, should not timeout
	session = &model.Session{
		UserId:  model.NewId(),
		IsOAuth: true,
	}

	session, _ = th.App.CreateSession(th.Context, session)
	time = session.LastActivityAt - (1000 * 60 * 6)
	nErr = th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, time)
	require.NoError(t, nErr)
	th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

	_, err = th.App.GetSession(session.Token)
	assert.Nil(t, err)

	// Test personal access token session, should not timeout
	session = &model.Session{
		UserId: model.NewId(),
	}
	session.AddProp(model.SessionPropType, model.SessionTypeUserAccessToken)

	session, _ = th.App.CreateSession(th.Context, session)
	time = session.LastActivityAt - (1000 * 60 * 6)
	nErr = th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, time)
	require.NoError(t, nErr)
	th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

	_, err = th.App.GetSession(session.Token)
	assert.Nil(t, err)

	th.App.Srv().SetLicense(model.NewTestLicense("compliance"))

	// Test regular session with timeout set to 0, should not timeout
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 0 })

	session = &model.Session{
		UserId: model.NewId(),
	}

	session, _ = th.App.CreateSession(th.Context, session)
	time = session.LastActivityAt - (1000 * 60 * 6)
	nErr = th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, time)
	require.NoError(t, nErr)
	th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

	_, err = th.App.GetSession(session.Token)
	assert.Nil(t, err)
}

// assertErrorTextOmitsSubmittedValue checks that the returned error text does not include the submitted value.
func assertErrorTextOmitsSubmittedValue(t *testing.T, appErr *model.AppError, submitted string) {
	t.Helper()
	require.NotNil(t, appErr)
	require.NotEmpty(t, submitted)
	assert.NotContains(t, appErr.Error(), submitted)
	assert.NotContains(t, appErr.SystemMessage(i18n.TDefault), submitted)
}

// userLookupStore returns an error from Get for one user id. Other calls pass through.
type userLookupStore struct {
	store.UserStore
	userID string
	err    error
}

func (s *userLookupStore) Get(rctx request.CTX, id string) (*model.User, error) {
	if id == s.userID {
		return nil, s.err
	}
	return s.UserStore.Get(rctx, id)
}

// userLookupOuterStore swaps User() for userLookupStore. Other stores pass through.
type userLookupOuterStore struct {
	store.Store
	users *userLookupStore
}

func (s *userLookupOuterStore) User() store.UserStore {
	return s.users
}

func createPersonalAccessToken(t *testing.T, th *TestHelper, userID string) *model.UserAccessToken {
	t.Helper()
	token, appErr := th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{
		UserId:      userID,
		Description: "personal access token",
	})
	require.Nil(t, appErr)
	require.NotEmpty(t, token.Token)
	return token
}

func TestGetSessionErrorText(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })

	t.Run("unknown token", func(t *testing.T) {
		submitted := model.NewId()
		session, appErr := th.App.GetSession(submitted)
		require.Nil(t, session)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
		assertErrorTextOmitsSubmittedValue(t, appErr, submitted)
	})

	t.Run("stored value differs from submitted value", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
		require.Nil(t, appErr)

		got, appErr := th.App.GetSession(session.Id)
		require.Nil(t, got)
		require.NotNil(t, appErr)
		require.Equal(t, "session token is different from the one in DB, session_id="+session.Id, appErr.DetailedError)
	})

	t.Run("inactive access token", func(t *testing.T) {
		token := createPersonalAccessToken(t, th, th.BasicUser.Id)
		require.Nil(t, th.App.DisableUserAccessToken(th.Context, token))

		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, session)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
		assertErrorTextOmitsSubmittedValue(t, appErr, token.Token)
		assert.Contains(t, appErr.Error(), "token_id="+token.Id)
		assert.Contains(t, appErr.Error(), "user_id="+th.BasicUser.Id)
	})

	t.Run("expired session", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateExpiresAt(session.Id, 1))
		th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

		got, appErr := th.App.GetSession(session.Token)
		require.Nil(t, got)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
		assertErrorTextOmitsSubmittedValue(t, appErr, session.Token)
		assert.Contains(t, appErr.Error(), "session_id="+session.Id)
	})

	t.Run("user lookup failure", func(t *testing.T) {
		user := th.CreateUser(t)
		token := createPersonalAccessToken(t, th, user.Id)

		original := th.App.Srv().Store()
		th.App.Srv().SetStore(&userLookupOuterStore{
			Store: original,
			users: &userLookupStore{
				UserStore: original.User(),
				userID:    user.Id,
				err:       errors.New("lookup failed"),
			},
		})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		session, appErr := th.App.GetSession(token.Token)
		require.Nil(t, session)
		require.NotNil(t, appErr)
		require.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		assertErrorTextOmitsSubmittedValue(t, appErr, token.Token)
		assert.Contains(t, appErr.Error(), "token_id="+token.Id)
		assert.Contains(t, appErr.Error(), "user_id="+user.Id)
	})
}

func TestUpdateSessionOnPromoteDemote(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.Srv().SetLicense(model.NewTestLicense())

	t.Run("Promote Guest to User updates the session", func(t *testing.T) {
		guest := th.CreateGuest(t)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: guest.Id, Props: model.StringMap{model.SessionPropIsGuest: "true"}})
		require.Nil(t, err)

		rsession, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "true", rsession.Props[model.SessionPropIsGuest])

		err = th.App.PromoteGuestToUser(th.Context, guest, th.BasicUser.Id)
		require.Nil(t, err)

		rsession, err = th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "false", rsession.Props[model.SessionPropIsGuest])

		th.App.ClearSessionCacheForUser(session.UserId)

		rsession, err = th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "false", rsession.Props[model.SessionPropIsGuest])
	})

	t.Run("Demote User to Guest updates the session", func(t *testing.T) {
		user := th.CreateUser(t)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Props: model.StringMap{model.SessionPropIsGuest: "false"}})
		require.Nil(t, err)

		rsession, err := th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "false", rsession.Props[model.SessionPropIsGuest])

		err = th.App.DemoteUserToGuest(th.Context, user)
		require.Nil(t, err)

		rsession, err = th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "true", rsession.Props[model.SessionPropIsGuest])

		th.App.ClearSessionCacheForUser(session.UserId)
		rsession, err = th.App.GetSession(session.Token)
		require.Nil(t, err)
		assert.Equal(t, "true", rsession.Props[model.SessionPropIsGuest])
	})
}

const (
	hourMillis int64 = 60 * 60 * 1000
	dayMillis  int64 = 24 * hourMillis
)

func TestApp_GetSessionLengthInMillis(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthMobileInHours = 3 * 24 })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthSSOInHours = 2 * 24 })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthWebInHours = 24 })

	t.Run("get session length mobile", func(t *testing.T) {
		session := &model.Session{
			UserId:   model.NewId(),
			DeviceId: model.NewId(),
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*3, sessionLength)
	})

	t.Run("get session length mobile when isMobile in props is set", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
			Props: map[string]string{
				model.UserAuthServiceIsMobile: "true",
			},
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*3, sessionLength)
	})

	t.Run("get session length mobile when isMobile in props is set and takes priority over saml", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
			Props: map[string]string{
				model.UserAuthServiceIsMobile: "true",
				model.UserAuthServiceIsSaml:   "true",
			},
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*3, sessionLength)
	})

	t.Run("get session length SSO", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
			Props: map[string]string{
				model.UserAuthServiceIsOAuth: "true",
			},
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*2, sessionLength)
	})

	t.Run("get session length SSO using props", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
			Props: map[string]string{
				model.UserAuthServiceIsSaml: "true",
			},
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*2, sessionLength)
	})

	t.Run("get session length web/LDAP", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		sessionLength := th.App.GetSessionLengthInMillis(session)
		require.Equal(t, dayMillis*1, sessionLength)
	})
}

func TestApp_ExtendExpiryIfNeeded(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = true })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthMobileInHours = 3 * 24 })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthSSOInHours = 2 * 24 })
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.SessionLengthWebInHours = 24 })

	t.Run("expired session should not be extended", func(t *testing.T) {
		expires := model.GetMillis() - hourMillis
		session := &model.Session{
			UserId:    model.NewId(),
			ExpiresAt: expires,
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		ok := th.App.ExtendSessionExpiryIfNeeded(th.Context, session)

		require.False(t, ok)
		require.Equal(t, expires, session.ExpiresAt)
		require.True(t, session.IsExpired())
	})

	t.Run("session within threshold should not be extended", func(t *testing.T) {
		session := &model.Session{
			UserId: model.NewId(),
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		expires := model.GetMillis() + th.App.GetSessionLengthInMillis(session)
		session.ExpiresAt = expires

		ok := th.App.ExtendSessionExpiryIfNeeded(th.Context, session)

		require.False(t, ok)
		require.Equal(t, expires, session.ExpiresAt)
		require.False(t, session.IsExpired())
	})

	tests := []struct {
		enabled bool
		name    string
		session *model.Session
	}{
		{enabled: true, name: "mobile", session: &model.Session{UserId: model.NewId(), DeviceId: model.NewId(), Token: model.NewId()}},
		{enabled: true, name: "SSO", session: &model.Session{UserId: model.NewId(), IsOAuth: true, Token: model.NewId()}},
		{enabled: true, name: "web/LDAP", session: &model.Session{UserId: model.NewId(), Token: model.NewId()}},
		{enabled: false, name: "mobile", session: &model.Session{UserId: model.NewId(), DeviceId: model.NewId(), Token: model.NewId()}},
		{enabled: false, name: "SSO", session: &model.Session{UserId: model.NewId(), IsOAuth: true, Token: model.NewId()}},
		{enabled: false, name: "web/LDAP", session: &model.Session{UserId: model.NewId(), Token: model.NewId()}},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("%s session beyond threshold should update ExpiresAt based on feature enabled", test.name), func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = test.enabled })

			session, err := th.App.CreateSession(th.Context, test.session)
			require.Nil(t, err)

			expires := model.GetMillis() + th.App.GetSessionLengthInMillis(session) - hourMillis
			session.ExpiresAt = expires

			ok := th.App.ExtendSessionExpiryIfNeeded(th.Context, session)

			if !test.enabled {
				require.False(t, ok)
				require.Equal(t, expires, session.ExpiresAt)
				return
			}

			require.True(t, ok)
			require.Greater(t, session.ExpiresAt, expires)
			require.False(t, session.IsExpired())

			// check cache was updated
			cachedSession, errGet := th.App.ch.srv.platform.GetSession(th.Context, session.Token)
			require.NoError(t, errGet)
			require.Equal(t, session.ExpiresAt, cachedSession.ExpiresAt)

			// check database was updated.
			storedSession, nErr := th.App.Srv().Store().Session().Get(th.Context, session.Token)
			require.NoError(t, nErr)
			require.Equal(t, session.ExpiresAt, storedSession.ExpiresAt)
		})
	}

	t.Run("revoked session is not cached when extending expiry", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.ExtendSessionLengthWithActivity = true })

		t.Run("ExtendSessionExpiryIfNeeded", func(t *testing.T) {
			session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: model.NewId()})
			require.Nil(t, appErr)

			session.ExpiresAt = model.GetMillis() + th.App.GetSessionLengthInMillis(session) - hourMillis
			require.Nil(t, th.App.RevokeSession(th.Context, session))

			th.App.ExtendSessionExpiryIfNeeded(th.Context, session)

			got, getErr := th.App.GetSession(session.Token)
			require.Nil(t, got)
			require.NotNil(t, getErr)
			require.Equal(t, http.StatusUnauthorized, getErr.StatusCode)
		})

		t.Run("PluginAPI.ExtendSessionExpiry", func(t *testing.T) {
			api := th.SetupPluginAPI()

			active, appErr := th.App.CreateSession(th.Context, &model.Session{
				UserId:    model.NewId(),
				ExpiresAt: model.GetMillis() + dayMillis,
			})
			require.Nil(t, appErr)

			extendedExpiry := model.GetMillis() + 2*dayMillis
			require.Nil(t, api.ExtendSessionExpiry(active.Id, extendedExpiry))
			gotActive, getErr := th.App.GetSession(active.Token)
			require.Nil(t, getErr)
			require.Equal(t, extendedExpiry, gotActive.ExpiresAt)

			revoked, appErr := th.App.CreateSession(th.Context, &model.Session{
				UserId:    model.NewId(),
				ExpiresAt: model.GetMillis() + dayMillis,
			})
			require.Nil(t, appErr)

			original := th.App.Srv().Store()
			var once sync.Once
			th.App.Srv().SetStore(sessionStoreOverride{
				Store: original,
				sessions: &updateExpiresAtHookSessionStore{
					SessionStore: original.Session(),
					onAfterUpdate: func(sessionID string) {
						if sessionID == revoked.Id {
							once.Do(func() {
								require.Nil(t, th.App.RevokeSession(th.Context, revoked))
							})
						}
					},
				},
			})
			t.Cleanup(func() { th.App.Srv().SetStore(original) })

			_ = api.ExtendSessionExpiry(revoked.Id, model.GetMillis()+2*dayMillis)

			got, getErr := th.App.GetSession(revoked.Token)
			require.Nil(t, got)
			require.NotNil(t, getErr)
			require.Equal(t, http.StatusUnauthorized, getErr.StatusCode)
		})
	})
}

func TestGetCloudSession(t *testing.T) {
	th := Setup(t)

	t.Run("Matching environment variable and token should return non-nil session", func(t *testing.T) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_CLOUD_API_KEY", "mytoken")
		session, err := th.App.GetCloudSession("mytoken")
		require.NoError(t, err)
		require.NotNil(t, session)
		require.Equal(t, "mytoken", session.Token)
	})

	t.Run("Empty environment variable should return error", func(t *testing.T) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_CLOUD_API_KEY", "")
		submitted := model.NewId()
		session, err := th.App.GetCloudSession(submitted)
		require.Nil(t, session)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "api.context.invalid_session.error", appErr.Id)
		assertErrorTextOmitsSubmittedValue(t, appErr, submitted)
	})

	t.Run("Mismatched env variable and token should return error", func(t *testing.T) {
		// t.Setenv prevents t.Parallel — env var has no config equivalent
		t.Setenv("MM_CLOUD_API_KEY", "mytoken")
		submitted := model.NewId()
		session, err := th.App.GetCloudSession(submitted)
		require.Nil(t, session)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "api.context.invalid_session.error", appErr.Id)
		assertErrorTextOmitsSubmittedValue(t, appErr, submitted)
	})
}

func TestGetRemoteClusterSession(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	token := model.NewId()
	remoteID := model.NewId()

	rc := model.RemoteCluster{
		RemoteId:  remoteID,
		Name:      "test",
		SiteURL:   "https://test.example.com",
		Token:     token,
		CreatorId: model.NewId(),
	}

	_, err := th.GetSqlStore().RemoteCluster().Save(&rc)
	require.NoError(t, err)

	t.Run("Valid remote token should return session", func(t *testing.T) {
		session, err := th.App.GetRemoteClusterSession(token, remoteID)
		require.NoError(t, err)
		require.NotNil(t, session)
		require.Equal(t, token, session.Token)
	})

	t.Run("Invalid remote token should return error", func(t *testing.T) {
		submitted := model.NewId()
		session, err := th.App.GetRemoteClusterSession(submitted, remoteID)
		require.Error(t, err)
		require.Nil(t, session)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assertErrorTextOmitsSubmittedValue(t, appErr, submitted)
		assert.ErrorContains(t, err, "remote_id="+remoteID)
	})

	t.Run("Invalid remote id should return error", func(t *testing.T) {
		unknownRemoteID := model.NewId()
		session, err := th.App.GetRemoteClusterSession(token, unknownRemoteID)
		require.Error(t, err)
		require.Nil(t, session)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assertErrorTextOmitsSubmittedValue(t, appErr, token)
		assert.NotContains(t, err.Error(), unknownRemoteID)
	})
}

func TestSessionsLimit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	user := th.BasicUser
	var sessions []*model.Session

	r := &http.Request{}
	w := httptest.NewRecorder()
	for range maxSessionsLimit {
		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{})
		require.Nil(t, err)
		sessions = append(sessions, session)
		time.Sleep(1 * time.Millisecond)
	}

	gotSessions, _ := th.App.GetSessions(th.Context, user.Id)
	require.Equal(t, maxSessionsLimit, len(gotSessions), "should have maxSessionsLimit number of sessions")

	// Ensure we are retrieving the same sessions.
	slices.Reverse(gotSessions)
	for i, sess := range gotSessions {
		require.Equal(t, sessions[i].Id, sess.Id)
	}

	// Now add 10 more.
	for range 10 {
		session, err := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{})
		require.Nil(t, err, "should not have an error creating user sessions")

		// Remove oldest, append newest.
		sessions = sessions[1:]
		sessions = append(sessions, session)
		time.Sleep(1 * time.Millisecond)
	}

	// Ensure that we still only have the max allowed.
	gotSessions, _ = th.App.GetSessions(th.Context, user.Id)
	require.Equal(t, maxSessionsLimit, len(gotSessions), "should have maxSessionsLimit number of sessions")

	// Ensure the oldest sessions were removed first.
	slices.Reverse(gotSessions)
	for i, sess := range gotSessions {
		require.Equal(t, sessions[i].Id, sess.Id)
	}
}

func TestSetExtraSessionProps(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	r := &http.Request{}
	w := httptest.NewRecorder()
	session, _ := th.App.DoLogin(th.Context, w, r, th.BasicUser, model.LoginOptions{})

	resetSession := func(session *model.Session) {
		session.AddProp("testProp", "")
		err := th.Server.Store().Session().UpdateProps(session)
		require.NoError(t, err)
		th.App.ClearSessionCacheForUser(session.UserId)
	}
	t.Run("do not update the session if there are no props", func(t *testing.T) {
		defer resetSession(session)
		appErr := th.App.SetExtraSessionProps(session, map[string]string{})
		require.Nil(t, appErr)
		updatedSession, _ := th.App.GetSession(session.Token)
		storeSession, _ := th.Server.Store().Session().Get(th.Context, session.Id)
		assert.Equal(t, session, updatedSession)
		assert.Equal(t, session, storeSession)
	})
	t.Run("update the session with the selected prop", func(t *testing.T) {
		defer resetSession(session)
		appErr := th.App.SetExtraSessionProps(session, map[string]string{"testProp": "true"})
		require.Nil(t, appErr)
		updatedSession, _ := th.App.GetSession(session.Token)
		storeSession, _ := th.Server.Store().Session().Get(th.Context, session.Id)
		assert.Equal(t, "true", updatedSession.Props["testProp"])
		assert.Equal(t, "true", storeSession.Props["testProp"])
	})
	t.Run("do not update the session if the prop is the same", func(t *testing.T) {
		defer resetSession(session)
		session.AddProp("testProp", "true")
		err := th.Server.Store().Session().UpdateProps(session)
		require.NoError(t, err)
		th.App.ClearSessionCacheForUser(session.UserId)

		appErr := th.App.SetExtraSessionProps(session, map[string]string{"testProp": "true"})
		require.Nil(t, appErr)
		updatedSession, _ := th.App.GetSession(session.Token)
		storeSession, _ := th.Server.Store().Session().Get(th.Context, session.Id)
		assert.Equal(t, session, updatedSession)
		assert.Equal(t, session, storeSession)
		assert.Equal(t, "true", updatedSession.Props["testProp"])
		assert.Equal(t, "true", storeSession.Props["testProp"])
	})
}

func setupPushServer(t *testing.T, th *TestHelper) *testPushNotificationHandler {
	t.Helper()
	handler := &testPushNotificationHandler{t: t, behavior: "simple"}
	pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
	t.Cleanup(pushServer.Close)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.EmailSettings.SendPushNotifications = true
		*cfg.EmailSettings.PushNotificationServer = pushServer.URL
		*cfg.MobileEphemeralModeSettings.Enable = true
	})
	return handler
}

func TestSendMobileWipeSignal(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("do not send push when MobileEphemeralMode is disabled", func(t *testing.T) {
		handler := &testPushNotificationHandler{t: t, behavior: "simple"}
		pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
		defer pushServer.Close()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SendPushNotifications = true
			*cfg.EmailSettings.PushNotificationServer = pushServer.URL
			*cfg.MobileEphemeralModeSettings.Enable = false
		})

		session := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session)
		require.Equal(t, 0, handler.numReqs())
	})

	t.Run("do not send push when push notifications are disabled", func(t *testing.T) {
		handler := &testPushNotificationHandler{t: t, behavior: "simple"}
		pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
		defer pushServer.Close()
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SendPushNotifications = false
			*cfg.EmailSettings.PushNotificationServer = pushServer.URL
			*cfg.MobileEphemeralModeSettings.Enable = true
		})

		session := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session)
		require.Equal(t, 0, handler.numReqs())
	})

	t.Run("do not send push for sessions without a device ID", func(t *testing.T) {
		handler := setupPushServer(t, th)

		// plain desktop session
		session := &model.Session{UserId: th.BasicUser.Id, ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session)

		// mobile-web session: isMobile prop set but no push token
		mobileWebSession := &model.Session{UserId: th.BasicUser.Id, ExpiresAt: model.GetMillis() + 100000}
		mobileWebSession.AddProp(model.UserAuthServiceIsMobile, "true")
		th.App.sendMobileWipeSignal(th.Context, mobileWebSession)

		require.Equal(t, 0, handler.numReqs())
	})

	t.Run("do not send push when device was already removed by the push proxy", func(t *testing.T) {
		handler := setupPushServer(t, th)

		session := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() + 100000}
		session.AddProp(model.SessionPropLastRemovedDeviceId, "android:testdevice")
		th.App.sendMobileWipeSignal(th.Context, session)

		require.Equal(t, 0, handler.numReqs())
	})

	t.Run("send silent wipe push for mobile sessions", func(t *testing.T) {
		handler := setupPushServer(t, th)

		activeSession := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, activeSession)

		expiredSession := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() - 100000}
		th.App.sendMobileWipeSignal(th.Context, expiredSession)

		require.Equal(t, 2, handler.numReqs())
		n := handler.notifications()[0]
		require.Equal(t, model.PushTypeSession, n.Type)
		require.Equal(t, 1, n.ContentAvailable)
		require.Equal(t, model.PushSoundNone, n.Sound)
		require.Empty(t, n.Message)
	})

	// The client echoes this signature back to the session wipe audit endpoint, which has no
	// session to authenticate against by then.
	t.Run("wipe push is signed for the revoked session's user and device", func(t *testing.T) {
		handler := setupPushServer(t, th)

		session := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:testdevice", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session)

		require.Equal(t, 1, handler.numReqs())
		claims, err := th.App.VerifyWipeSignature(handler.notifications()[0].Signature)
		require.NoError(t, err)
		require.Equal(t, th.BasicUser.Id, claims.UserId)
		require.Equal(t, "testdevice", claims.DeviceId)
	})

	t.Run("continues to remaining sessions when proxy returns PushStatusRemove", func(t *testing.T) {
		handler := &testPushNotificationHandler{t: t} // alternates: req 1 → REMOVE, req 2 → OK
		pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
		t.Cleanup(pushServer.Close)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SendPushNotifications = true
			*cfg.EmailSettings.PushNotificationServer = pushServer.URL
			*cfg.MobileEphemeralModeSettings.Enable = true
		})

		session1 := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:device1", ExpiresAt: model.GetMillis() + 100000}
		session2 := &model.Session{UserId: th.BasicUser.Id, DeviceId: "apple:device2", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session1, session2)

		require.Equal(t, 2, handler.numReqs())
	})

	t.Run("continues to remaining sessions when proxy returns PushStatusFail", func(t *testing.T) {
		handler := &testPushNotificationHandler{t: t, behavior: "fail"}
		pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
		t.Cleanup(pushServer.Close)
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.EmailSettings.SendPushNotifications = true
			*cfg.EmailSettings.PushNotificationServer = pushServer.URL
			*cfg.MobileEphemeralModeSettings.Enable = true
		})

		session1 := &model.Session{UserId: th.BasicUser.Id, DeviceId: "android:device1", ExpiresAt: model.GetMillis() + 100000}
		session2 := &model.Session{UserId: th.BasicUser.Id, DeviceId: "apple:device2", ExpiresAt: model.GetMillis() + 100000}
		th.App.sendMobileWipeSignal(th.Context, session1, session2)

		require.Equal(t, 2, handler.numReqs())
	})
}

func TestRevokePasskeySessions(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = true })

	create := func(userId, method string) *model.Session {
		props := model.StringMap{}
		if method != "" {
			props[model.SessionPropLoginMethod] = method
		}
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: userId, Props: props})
		require.Nil(t, appErr)
		// Warm the session cache so the test proves revocation clears it, not only the row.
		_, appErr = th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		return session
	}

	t.Run("revokes only passkey sessions and clears the cache", func(t *testing.T) {
		passkeyA := create(th.BasicUser.Id, model.SessionLoginMethodPasskey)
		standardA := create(th.BasicUser.Id, model.SessionLoginMethodStandard)
		noProps := create(th.BasicUser.Id, "")
		passkeyB := create(th.BasicUser2.Id, model.SessionLoginMethodPasskey)

		require.NoError(t, th.App.RevokePasskeySessions(th.Context))

		_, appErr := th.App.GetSession(passkeyA.Token)
		require.NotNil(t, appErr)
		_, appErr = th.App.GetSession(passkeyB.Token)
		require.NotNil(t, appErr)
		_, appErr = th.App.GetSession(standardA.Token)
		require.Nil(t, appErr)
		_, appErr = th.App.GetSession(noProps.Token)
		require.Nil(t, appErr)
	})

	t.Run("no passkey sessions", func(t *testing.T) {
		require.NoError(t, th.App.RevokePasskeySessions(th.Context))
	})

	t.Run("a failed revoke does not stop the others", func(t *testing.T) {
		passkeys := []*model.Session{
			create(th.BasicUser.Id, model.SessionLoginMethodPasskey),
			create(th.BasicUser.Id, model.SessionLoginMethodPasskey),
			create(th.BasicUser2.Id, model.SessionLoginMethodPasskey),
		}

		original := th.App.Srv().Store()
		th.App.Srv().SetStore(sessionStoreOverride{Store: original, sessions: &firstRemoveFailsSessionStore{SessionStore: original.Session()}})
		t.Cleanup(func() { th.App.Srv().SetStore(original) })

		err := th.App.RevokePasskeySessions(th.Context)
		require.Error(t, err)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.session.revoke_passkey_sessions.app_error", appErr.Id)

		var survivors int
		for _, session := range passkeys {
			if _, getErr := original.Session().Get(th.Context, session.Id); getErr == nil {
				survivors++
			}
		}
		assert.Equal(t, 1, survivors, "only the session whose revoke failed may remain")
	})
}

// firstRemoveFailsSessionStore fails the first Remove call and passes every other call through.
type firstRemoveFailsSessionStore struct {
	store.SessionStore
	failed atomic.Bool
}

func (s *firstRemoveFailsSessionStore) Remove(sessionIDOrToken string) error {
	if s.failed.CompareAndSwap(false, true) {
		return errors.New("remove failed")
	}
	return s.SessionStore.Remove(sessionIDOrToken)
}

func TestTurningPasskeyLoginOffKeepsPasskeySessions(t *testing.T) {
	th := Setup(t).InitBasic(t)

	create := func(t *testing.T, method string) *model.Session {
		t.Helper()
		session, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId: th.BasicUser.Id,
			Props:  model.StringMap{model.SessionPropLoginMethod: method},
		})
		require.Nil(t, appErr)
		return session
	}

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = true })
	passkey := create(t, model.SessionLoginMethodPasskey)
	standard := create(t, model.SessionLoginMethodStandard)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnablePasskeyLogin = false })

	assert.Never(t, func() bool {
		_, err := th.App.Srv().Store().Session().Get(th.Context, passkey.Id)
		return err != nil
	}, 500*time.Millisecond, 50*time.Millisecond)

	got, appErr := th.App.GetSession(passkey.Token)
	require.Nil(t, appErr)
	assert.Equal(t, passkey.Id, got.Id)

	_, appErr = th.App.GetSession(standard.Token)
	require.Nil(t, appErr)
}

func TestRevokeAllSessionsSendsWipeSignal(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	handler := setupPushServer(t, th)

	// active mobile session — should receive a wipe push
	_, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "android:testdevice",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	// expired mobile session — must also receive a wipe push to clear stale local data
	_, appErr = th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "apple:expireddevice",
		ExpiresAt: model.GetMillis() - 100000,
	})
	require.Nil(t, appErr)

	// desktop session — no push expected
	_, appErr = th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	appErr = th.App.RevokeAllSessions(th.Context, th.BasicUser.Id)
	require.Nil(t, appErr)

	require.Eventually(t, func() bool { return handler.numReqs() == 2 }, 5*time.Second, 100*time.Millisecond)
}

func TestRevokeSessionsFromAllUsersSendsWipeSignal(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	handler := setupPushServer(t, th)

	_, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "apple:device1",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	_, appErr = th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser2.Id,
		DeviceId:  "android:device2",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	// expired mobile session — must also receive a wipe push to clear stale local data
	_, appErr = th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "android:expireddevice",
		ExpiresAt: model.GetMillis() - 100000,
	})
	require.Nil(t, appErr)

	appErr = th.App.RevokeSessionsFromAllUsers(th.Context)
	require.Nil(t, appErr)

	require.Eventually(t, func() bool { return handler.numReqs() == 3 }, 5*time.Second, 100*time.Millisecond)
}

func TestRevokeSessionsFromAllUsersNoWipeWhenMobileEphemeralModeDisabled(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	handler := &testPushNotificationHandler{t: t, behavior: "simple"}
	pushServer := httptest.NewServer(http.HandlerFunc(handler.handleReq))
	t.Cleanup(pushServer.Close)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.EmailSettings.SendPushNotifications = true
		*cfg.EmailSettings.PushNotificationServer = pushServer.URL
		*cfg.MobileEphemeralModeSettings.Enable = false
	})

	_, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "apple:device1",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	appErr = th.App.RevokeSessionsFromAllUsers(th.Context)
	require.Nil(t, appErr)

	require.Never(t, func() bool { return handler.numReqs() > 0 }, time.Second, 100*time.Millisecond)
}

func TestRevokeSessionSendsWipeSignal(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	handler := setupPushServer(t, th)

	session, appErr := th.App.CreateSession(th.Context, &model.Session{
		UserId:    th.BasicUser.Id,
		DeviceId:  "apple:device1",
		ExpiresAt: model.GetMillis() + 100000,
	})
	require.Nil(t, appErr)

	appErr = th.App.RevokeSession(th.Context, session)
	require.Nil(t, appErr)

	require.Eventually(t, func() bool { return handler.numReqs() == 1 }, 5*time.Second, 100*time.Millisecond)
}

// A token presented for authentication must not survive into the error GetSession
// returns: every caller that reports a session failure renders that error into the
// server log. MM-70121.
func TestGetSessionErrorDoesNotContainToken(t *testing.T) {
	// t.Setenv below prevents mainHelper.Parallel — env var has no config equivalent
	th := Setup(t)

	// Renders the translation params rather than the en.json template, so the token
	// is caught even when the current template has nowhere to interpolate it.
	echoParams := func(id string, args ...any) string {
		return fmt.Sprintf("%s %v", id, args)
	}

	// wantDetail pins each case to the failure path it is named after.
	assertRedacted := func(t *testing.T, token string, err *model.AppError, wantDetail string) {
		t.Helper()
		require.NotNil(t, err)
		require.Contains(t, err.Error(), wantDetail)
		assert.NotContains(t, err.Error(), token)
		assert.NotContains(t, err.SystemMessage(i18n.T), token)
		assert.NotContains(t, err.SystemMessage(echoParams), token)
	}

	t.Run("unrecognized token", func(t *testing.T) {
		token := model.NewId()

		_, err := th.App.GetSession(token)
		assertRedacted(t, token, err, `resource "UserAccessToken" not found, id: token`)
	})

	t.Run("expired session", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{
			UserId:    model.NewId(),
			ExpiresAt: model.GetMillis() - 1000,
		})
		require.Nil(t, appErr)

		_, err := th.App.GetSession(session.Token)
		assertRedacted(t, session.Token, err, "session is either nil or expired")
	})

	t.Run("idle timeout", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicense("compliance"))
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 5
			*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
		})

		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: model.NewId()})
		require.Nil(t, appErr)
		require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, session.LastActivityAt-(1000*60*6)))
		th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)

		_, err := th.App.GetSession(session.Token)
		assertRedacted(t, session.Token, err, "idle timeout")
	})

	t.Run("cloud API key mismatch", func(t *testing.T) {
		t.Setenv("MM_CLOUD_API_KEY", model.NewId())
		token := model.NewId()

		_, err := th.App.GetCloudSession(token)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assertRedacted(t, token, appErr, "The provided token is invalid")
	})

	t.Run("remote cluster secret mismatch", func(t *testing.T) {
		rc, appErr := th.App.AddRemoteCluster(&model.RemoteCluster{
			RemoteId:  model.NewId(),
			Name:      "test_redaction",
			SiteURL:   "https://test.example.com",
			Token:     model.NewId(),
			CreatorId: model.NewId(),
		})
		require.Nil(t, appErr)
		token := model.NewId()

		_, err := th.App.GetRemoteClusterSession(token, rc.RemoteId)
		var sessionErr *model.AppError
		require.ErrorAs(t, err, &sessionErr)
		assertRedacted(t, token, sessionErr, "The provided token is invalid")
	})
}

type updateExpiresAtHookSessionStore struct {
	store.SessionStore
	onAfterUpdate func(sessionID string)
}

func (s *updateExpiresAtHookSessionStore) UpdateExpiresAt(sessionID string, expiry int64) error {
	err := s.SessionStore.UpdateExpiresAt(sessionID, expiry)
	if err == nil && s.onAfterUpdate != nil {
		s.onAfterUpdate(sessionID)
	}
	return err
}

type sessionCacheMetricsHook struct {
	einterfaces.MetricsInterface
	mu     sync.Mutex
	onHit  func()
	hits   atomic.Int64
	misses atomic.Int64
}

func (m *sessionCacheMetricsHook) setOnHit(fn func()) {
	m.mu.Lock()
	m.onHit = fn
	m.mu.Unlock()
}

func (m *sessionCacheMetricsHook) resetCounters() {
	m.hits.Store(0)
	m.misses.Store(0)
}

func (m *sessionCacheMetricsHook) IncrementMemCacheHitCounterSession() {
	m.hits.Add(1)
	if m.MetricsInterface != nil {
		m.MetricsInterface.IncrementMemCacheHitCounterSession()
	}
	m.mu.Lock()
	fn := m.onHit
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *sessionCacheMetricsHook) IncrementMemCacheMissCounterSession() {
	m.misses.Add(1)
	if m.MetricsInterface != nil {
		m.MetricsInterface.IncrementMemCacheMissCounterSession()
	}
}

func TestGetSessionCacheBehavior(t *testing.T) {
	// platform.RegisterMetricsInterface updates a package-level factory during Setup,
	// so this test runs sequentially.
	hook := &sessionCacheMetricsHook{}
	restoreMetrics := func() {
		platform.RegisterMetricsInterface(func(ps *platform.PlatformService, driver, dataSource string) einterfaces.MetricsInterface {
			return metrics.New(ps, driver, dataSource)
		})
	}
	platform.RegisterMetricsInterface(func(ps *platform.PlatformService, driver, dataSource string) einterfaces.MetricsInterface {
		hook.MetricsInterface = metrics.New(ps, driver, dataSource)
		return hook
	})
	defer restoreMetrics()

	th := Setup(t).InitBasic(t)
	restoreMetrics()

	t.Run("returns active session on cache hit and cache miss", func(t *testing.T) {
		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
		require.Nil(t, appErr)

		// Cache hit path.
		hook.resetCounters()
		got, appErr := th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		require.Equal(t, session.Id, got.Id)
		require.Equal(t, int64(1), hook.hits.Load())
		require.Equal(t, int64(0), hook.misses.Load())

		// Cache miss path loads from the store and populates the cache.
		th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)
		hook.resetCounters()
		got, appErr = th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		require.Equal(t, session.Id, got.Id)
		require.Equal(t, int64(0), hook.hits.Load())
		require.Equal(t, int64(1), hook.misses.Load())

		// Subsequent lookup is served from the populated cache.
		hook.resetCounters()
		got, appErr = th.App.GetSession(session.Token)
		require.Nil(t, appErr)
		require.Equal(t, session.Id, got.Id)
		require.Equal(t, int64(1), hook.hits.Load())
		require.Equal(t, int64(0), hook.misses.Load())
	})

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })

	cases := []struct {
		name             string
		createSession    func(t *testing.T) (*model.Session, func(t *testing.T))
		expectNextToFail bool
	}{
		{
			name: "cache cleared during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				require.Nil(t, appErr)
				return session, func(_ *testing.T) {
					th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)
				}
			},
			expectNextToFail: false,
		},
		{
			name: "session revoked during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				require.Nil(t, appErr)
				return session, func(t *testing.T) {
					require.Nil(t, th.App.RevokeSession(th.Context, session))
				}
			},
			expectNextToFail: true,
		},
		{
			name: "all user sessions revoked during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				require.Nil(t, appErr)
				return session, func(t *testing.T) {
					require.Nil(t, th.App.RevokeAllSessions(th.Context, session.UserId))
				}
			},
			expectNextToFail: true,
		},
		{
			name: "all users sessions revoked during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
				require.Nil(t, appErr)
				return session, func(t *testing.T) {
					require.Nil(t, th.App.RevokeSessionsFromAllUsers(th.Context))
				}
			},
			expectNextToFail: true,
		},
		{
			name: "oauth session revoked during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				session, appErr := th.App.CreateSession(th.Context, &model.Session{
					UserId:    th.BasicUser.Id,
					IsOAuth:   true,
					ExpiresAt: model.GetMillis() + dayMillis,
				})
				require.Nil(t, appErr)
				_, err := th.App.Srv().Store().OAuth().SaveAccessData(&model.AccessData{
					Token:       session.Token,
					UserId:      session.UserId,
					RedirectUri: "http://example.com",
					ClientId:    model.NewId(),
					ExpiresAt:   session.ExpiresAt,
				})
				require.NoError(t, err)
				return session, func(t *testing.T) {
					require.Nil(t, th.App.RevokeSession(th.Context, session))
				}
			},
			expectNextToFail: true,
		},
		{
			name: "personal access token revoked during lookup",
			createSession: func(t *testing.T) (*model.Session, func(t *testing.T)) {
				pat := createPersonalAccessToken(t, th, th.BasicUser.Id)
				session, appErr := th.App.GetSession(pat.Token)
				require.Nil(t, appErr)
				return session, func(t *testing.T) {
					require.Nil(t, th.App.RevokeUserAccessToken(th.Context, pat))
				}
			},
			expectNextToFail: true,
		},
	}

	for _, tc := range cases {
		t.Run("cache hit does not write back to cache/"+tc.name, func(t *testing.T) {
			session, duringCacheHit := tc.createSession(t)

			var triggered atomic.Bool
			hook.resetCounters()
			hook.setOnHit(func() {
				if triggered.CompareAndSwap(false, true) {
					duringCacheHit(t)
				}
			})
			t.Cleanup(func() { hook.setOnHit(nil) })

			_, _ = th.App.GetSession(session.Token)
			require.GreaterOrEqual(t, hook.hits.Load(), int64(1), "expected initial GetSession to read from cache")

			hook.setOnHit(nil)
			hook.resetCounters()

			next, nextErr := th.App.GetSession(session.Token)
			if tc.expectNextToFail {
				require.Nil(t, next)
				require.NotNil(t, nextErr)
				require.Equal(t, http.StatusUnauthorized, nextErr.StatusCode)
			} else {
				require.Nil(t, nextErr)
				require.NotNil(t, next)
				require.Equal(t, session.Id, next.Id)
			}

			require.Equal(t, int64(0), hook.hits.Load(), "cache hit should not write entry back to cache")
			require.Equal(t, int64(1), hook.misses.Load(), "expected cache miss on subsequent lookup")
		})
	}

	t.Run("does not populate cache for non-cacheable lookups", func(t *testing.T) {
		nonCacheable := []struct {
			name  string
			setup func(t *testing.T) string
		}{
			{
				name: "session id instead of token",
				setup: func(t *testing.T) string {
					session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
					require.Nil(t, appErr)
					th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)
					return session.Id
				},
			},
			{
				name: "empty token",
				setup: func(_ *testing.T) string {
					return ""
				},
			},
			{
				name: "expired session on cache miss",
				setup: func(t *testing.T) string {
					session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id})
					require.Nil(t, appErr)
					require.NoError(t, th.App.Srv().Store().Session().UpdateExpiresAt(session.Id, 1))
					th.App.ClearSessionCacheForUserSkipClusterSend(session.UserId)
					return session.Token
				},
			},
		}

		for _, tc := range nonCacheable {
			t.Run(tc.name, func(t *testing.T) {
				lookupKey := tc.setup(t)

				hook.resetCounters()
				got, appErr := th.App.GetSession(lookupKey)
				require.Nil(t, got)
				require.NotNil(t, appErr)
				require.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
				require.Equal(t, int64(0), hook.hits.Load())
				require.Equal(t, int64(1), hook.misses.Load())

				// A repeat lookup must still miss the cache.
				hook.resetCounters()
				got, appErr = th.App.GetSession(lookupKey)
				require.Nil(t, got)
				require.NotNil(t, appErr)
				require.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
				require.Equal(t, int64(0), hook.hits.Load())
				require.Equal(t, int64(1), hook.misses.Load())
			})
		}
	})
}
