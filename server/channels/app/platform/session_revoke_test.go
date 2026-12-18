// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

var errRevokeTestStore = errors.New("store failure injected by test")

type revokeTestStore struct {
	store.Store
	session *revokeTestSessionStore
	oauth   *revokeTestOAuthStore
}

func (s *revokeTestStore) Session() store.SessionStore { return s.session }
func (s *revokeTestStore) OAuth() store.OAuthStore     { return s.oauth }

type revokeTestSessionStore struct {
	store.SessionStore
	failRemove map[string]bool
}

func (s *revokeTestSessionStore) Remove(sessionIDOrToken string) error {
	if s.failRemove[sessionIDOrToken] {
		return errRevokeTestStore
	}
	return s.SessionStore.Remove(sessionIDOrToken)
}

type revokeTestOAuthStore struct {
	store.OAuthStore
	failRemoveAccessData        map[string]bool
	failPermanentDeleteAuthData bool
	failRemoveAuthDataByUser    bool
	// beforeGrantDelete runs before the user-wide grant and auth code deletes, to
	// create state those steps race with.
	beforeGrantDelete func()

	mu    sync.Mutex
	calls []string
}

func (s *revokeTestOAuthStore) record(call string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
}

func (s *revokeTestOAuthStore) called(call string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.calls {
		if c == call {
			return true
		}
	}
	return false
}

func (s *revokeTestOAuthStore) RemoveAccessData(token string) error {
	if s.failRemoveAccessData[token] {
		return errRevokeTestStore
	}
	return s.OAuthStore.RemoveAccessData(token)
}

func (s *revokeTestOAuthStore) PermanentDeleteAuthDataByUser(userID string) error {
	s.record("PermanentDeleteAuthDataByUser")
	if s.beforeGrantDelete != nil {
		s.beforeGrantDelete()
	}
	if s.failPermanentDeleteAuthData {
		return errRevokeTestStore
	}
	return s.OAuthStore.PermanentDeleteAuthDataByUser(userID)
}

func (s *revokeTestOAuthStore) RemoveAuthDataByUserId(userID string) error {
	s.record("RemoveAuthDataByUserId")
	if s.failRemoveAuthDataByUser {
		return errRevokeTestStore
	}
	return s.OAuthStore.RemoveAuthDataByUserId(userID)
}

func TestRevokeSessionsExceptContinuesAfterStepFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	realStore := th.Service.Store

	type fixture struct {
		userID string
		// Sessions in the order RevokeSessionsExcept visits them.
		first, second, third *model.Session
		oauthSession         *model.Session
		orphanToken          string
		authCode             string
	}

	saveSession := func(t *testing.T, userID string, isOAuth bool, lastActivityAt int64) *model.Session {
		t.Helper()
		session, err := realStore.Session().Save(th.Context, &model.Session{
			UserId:    userID,
			Roles:     model.SystemUserRoleId,
			IsOAuth:   isOAuth,
			ExpiresAt: model.GetMillis() + dayInMillis,
		})
		require.NoError(t, err)
		require.NoError(t, realStore.Session().UpdateLastActivityAt(session.Id, lastActivityAt))
		return session
	}

	saveAccessData := func(t *testing.T, userID, token string) {
		t.Helper()
		_, err := realStore.OAuth().SaveAccessData(&model.AccessData{
			ClientId:     model.NewId(),
			UserId:       userID,
			Token:        token,
			RefreshToken: model.NewId(),
			RedirectUri:  "http://example.com",
			ExpiresAt:    model.GetMillis() + dayInMillis,
		})
		require.NoError(t, err)
	}

	newFixture := func(t *testing.T) *fixture {
		t.Helper()
		userID := model.NewId()
		now := model.GetMillis()

		f := &fixture{userID: userID}
		// GetSessions orders by LastActivityAt DESC.
		f.oauthSession = saveSession(t, userID, true, now+4000)
		f.first = saveSession(t, userID, false, now+3000)
		f.second = saveSession(t, userID, false, now+2000)
		f.third = saveSession(t, userID, false, now+1000)

		saveAccessData(t, userID, f.oauthSession.Token)

		// A grant whose session row no longer exists; only the user-wide delete reaches it.
		f.orphanToken = model.NewId()
		saveAccessData(t, userID, f.orphanToken)

		authData, err := realStore.OAuth().SaveAuthData(&model.AuthData{
			ClientId:    model.NewId(),
			UserId:      userID,
			Code:        model.NewId(),
			ExpiresIn:   model.AuthCodeExpireTime,
			RedirectUri: "http://example.com",
			State:       "state",
			Scope:       "user",
		})
		require.NoError(t, err)
		f.authCode = authData.Code

		return f
	}

	sessionExists := func(t *testing.T, sessionID string) bool {
		t.Helper()
		_, err := realStore.Session().Get(th.Context, sessionID)
		if err == nil {
			return true
		}
		var nfErr *store.ErrNotFound
		require.True(t, errors.As(err, &nfErr), "unexpected error looking up session: %v", err)
		return false
	}

	accessDataExists := func(t *testing.T, token string) bool {
		t.Helper()
		_, err := realStore.OAuth().GetAccessData(token)
		return err == nil
	}

	authCodeExists := func(t *testing.T, code string) bool {
		t.Helper()
		_, err := realStore.OAuth().GetAuthData(code)
		if err == nil {
			return true
		}
		var nfErr *store.ErrNotFound
		require.True(t, errors.As(err, &nfErr), "unexpected error looking up auth code: %v", err)
		return false
	}

	removedIDs := func(removed []*model.Session) []string {
		ids := make([]string, 0, len(removed))
		for _, s := range removed {
			ids = append(ids, s.Id)
		}
		return ids
	}

	testCases := []struct {
		name      string
		configure func(t *testing.T, f *fixture, ws *revokeTestStore)
		check     func(t *testing.T, f *fixture, ws *revokeTestStore, removed []*model.Session, err error)
	}{
		{
			name: "a failed session removal does not stop the remaining sessions or the grant deletes",
			configure: func(t *testing.T, f *fixture, ws *revokeTestStore) {
				ws.session.failRemove[f.first.Id] = true
			},
			check: func(t *testing.T, f *fixture, ws *revokeTestStore, removed []*model.Session, err error) {
				require.Error(t, err)
				assert.ErrorIs(t, err, DeleteSessionError)

				assert.True(t, sessionExists(t, f.first.Id), "the session whose removal failed is still there")
				assert.False(t, sessionExists(t, f.second.Id), "sessions after the failed one must still be removed")
				assert.False(t, sessionExists(t, f.third.Id), "sessions after the failed one must still be removed")
				assert.False(t, sessionExists(t, f.oauthSession.Id))

				assert.True(t, ws.oauth.called("PermanentDeleteAuthDataByUser"), "grant delete must still run")
				assert.True(t, ws.oauth.called("RemoveAuthDataByUserId"), "auth code delete must still run")
				assert.False(t, accessDataExists(t, f.orphanToken), "user grants must be deleted")
				assert.False(t, authCodeExists(t, f.authCode), "user auth codes must be deleted")

				assert.ElementsMatch(t, []string{f.oauthSession.Id, f.second.Id, f.third.Id}, removedIDs(removed))
			},
		},
		{
			name: "a failed OAuth token revoke does not stop the remaining sessions or the grant deletes",
			configure: func(t *testing.T, f *fixture, ws *revokeTestStore) {
				ws.oauth.failRemoveAccessData[f.oauthSession.Token] = true
			},
			check: func(t *testing.T, f *fixture, ws *revokeTestStore, removed []*model.Session, err error) {
				require.Error(t, err)
				assert.ErrorIs(t, err, DeleteTokenError)

				assert.False(t, sessionExists(t, f.first.Id), "sessions after the failed one must still be removed")
				assert.False(t, sessionExists(t, f.second.Id), "sessions after the failed one must still be removed")
				assert.False(t, sessionExists(t, f.third.Id), "sessions after the failed one must still be removed")

				assert.True(t, ws.oauth.called("PermanentDeleteAuthDataByUser"), "grant delete must still run")
				assert.True(t, ws.oauth.called("RemoveAuthDataByUserId"), "auth code delete must still run")
				assert.False(t, accessDataExists(t, f.oauthSession.Token), "the grant left by the failed revoke must be deleted")
				assert.False(t, accessDataExists(t, f.orphanToken), "user grants must be deleted")
				assert.False(t, authCodeExists(t, f.authCode), "user auth codes must be deleted")

				assert.Subset(t, removedIDs(removed), []string{f.first.Id, f.second.Id, f.third.Id})
			},
		},
		{
			name: "a failed grant delete does not stop the auth code delete or the OAuth session sweep",
			configure: func(t *testing.T, f *fixture, ws *revokeTestStore) {
				ws.oauth.failPermanentDeleteAuthData = true
			},
			check: func(t *testing.T, f *fixture, ws *revokeTestStore, removed []*model.Session, err error) {
				require.Error(t, err)
				assert.ErrorIs(t, err, DeleteTokenError)

				assert.False(t, sessionExists(t, f.first.Id))
				assert.False(t, sessionExists(t, f.second.Id))
				assert.False(t, sessionExists(t, f.third.Id))
				assert.False(t, sessionExists(t, f.oauthSession.Id))

				assert.True(t, ws.oauth.called("RemoveAuthDataByUserId"), "auth code delete must still run")
				assert.False(t, authCodeExists(t, f.authCode), "user auth codes must be deleted")
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)

			ws := &revokeTestStore{
				Store: realStore,
				session: &revokeTestSessionStore{
					SessionStore: realStore.Session(),
					failRemove:   map[string]bool{},
				},
				oauth: &revokeTestOAuthStore{
					OAuthStore:           realStore.OAuth(),
					failRemoveAccessData: map[string]bool{},
				},
			}
			tc.configure(t, f, ws)

			th.Service.Store = ws
			t.Cleanup(func() { th.Service.Store = realStore })

			removed, err := th.Service.RevokeSessionsExcept(th.Context, f.userID, "")
			th.Service.Store = realStore

			tc.check(t, f, ws, removed, err)
		})
	}

	// An OAuth session created while the grant delete runs (a concurrent refresh)
	// must still be swept when a grant or auth code delete fails.
	sweepCases := []struct {
		name      string
		configure func(ws *revokeTestStore)
	}{
		{
			name:      "grant delete fails",
			configure: func(ws *revokeTestStore) { ws.oauth.failPermanentDeleteAuthData = true },
		},
		{
			name:      "auth code delete fails",
			configure: func(ws *revokeTestStore) { ws.oauth.failRemoveAuthDataByUser = true },
		},
	}

	for _, tc := range sweepCases {
		t.Run("OAuth session sweep still runs when "+tc.name, func(t *testing.T) {
			userID := model.NewId()
			existing := saveSession(t, userID, false, model.GetMillis())

			var refreshed *model.Session
			ws := &revokeTestStore{
				Store: realStore,
				session: &revokeTestSessionStore{
					SessionStore: realStore.Session(),
					failRemove:   map[string]bool{},
				},
				oauth: &revokeTestOAuthStore{
					OAuthStore:           realStore.OAuth(),
					failRemoveAccessData: map[string]bool{},
				},
			}
			ws.oauth.beforeGrantDelete = func() {
				refreshed = saveSession(t, userID, true, model.GetMillis())
			}
			tc.configure(ws)

			th.Service.Store = ws
			t.Cleanup(func() { th.Service.Store = realStore })

			removed, err := th.Service.RevokeSessionsExcept(th.Context, userID, "")
			th.Service.Store = realStore

			require.Error(t, err)
			assert.ErrorIs(t, err, DeleteTokenError)
			require.NotNil(t, refreshed)
			assert.False(t, sessionExists(t, existing.Id))
			assert.False(t, sessionExists(t, refreshed.Id), "OAuth session created during the grant delete must be swept")
			assert.ElementsMatch(t, []string{existing.Id, refreshed.Id}, removedIDs(removed))
		})
	}
}
