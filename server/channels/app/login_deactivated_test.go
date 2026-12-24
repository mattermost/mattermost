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

// beforeSaveSessionStore runs beforeSave once, right before the first session insert.
type beforeSaveSessionStore struct {
	store.SessionStore
	beforeSave func()
	ran        atomic.Bool
	saves      atomic.Int32
}

func (s *beforeSaveSessionStore) Save(rctx request.CTX, session *model.Session) (*model.Session, error) {
	s.saves.Add(1)
	if s.beforeSave != nil && s.ran.CompareAndSwap(false, true) {
		s.beforeSave()
	}
	return s.SessionStore.Save(rctx, session)
}

func TestDoLoginWithAccountDeactivatedDuringLogin(t *testing.T) {
	th := Setup(t)

	deactivate := func(t *testing.T, userID string) {
		t.Helper()
		current, appErr := th.App.GetUser(th.Context, userID)
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateActive(th.Context, current, false)
		require.Nil(t, appErr)
	}

	testCases := []struct {
		name string
		// deactivateBeforeLogin deactivates the account after the user object passed to DoLogin was loaded.
		deactivateBeforeLogin bool
		// deactivateBeforeInsert deactivates the account right before the session row is inserted.
		deactivateBeforeInsert bool
		expectSession          bool
	}{
		{
			name:          "active account gets a working session",
			expectSession: true,
		},
		{
			name:                  "account deactivated after the user was loaded",
			deactivateBeforeLogin: true,
		},
		{
			name:                   "account deactivated right before the session is stored",
			deactivateBeforeInsert: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			loadedUser := user.DeepCopy()
			require.Zero(t, loadedUser.DeleteAt)

			if tc.deactivateBeforeLogin {
				deactivate(t, user.Id)
			}

			original := th.App.Srv().Store()
			sessions := &beforeSaveSessionStore{SessionStore: original.Session()}
			if tc.deactivateBeforeInsert {
				sessions.beforeSave = func() { deactivate(t, user.Id) }
			}
			th.App.Srv().SetStore(sessionStoreOverride{Store: original, sessions: sessions})
			t.Cleanup(func() { th.App.Srv().SetStore(original) })

			session, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), loadedUser, model.LoginOptions{})

			th.App.Srv().SetStore(original)

			if tc.deactivateBeforeInsert {
				require.True(t, sessions.ran.Load(), "deactivation hook must run before the session insert")
			}

			if tc.expectSession {
				require.Nil(t, appErr)
				require.NotNil(t, session)
				assert.Equal(t, int32(1), sessions.saves.Load())

				got, getErr := th.App.GetSession(session.Token)
				require.Nil(t, getErr)
				assert.Equal(t, user.Id, got.UserId)
				return
			}

			require.Nil(t, appErr)
			require.NotNil(t, session)

			_, getErr := th.App.GetSession(session.Token)
			require.NotNil(t, getErr, "session for a deactivated account must be refused")
			assert.Equal(t, http.StatusUnauthorized, getErr.StatusCode)

			require.Eventually(t, func() bool {
				stored, err := th.App.Srv().Store().Session().GetSessions(th.Context, user.Id)
				return err == nil && len(stored) == 0
			}, 5*time.Second, 50*time.Millisecond, "the refused session must be revoked")
		})
	}
}
