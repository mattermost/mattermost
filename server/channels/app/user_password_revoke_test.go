// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	emailmocks "github.com/mattermost/mattermost/server/v8/channels/app/email/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/app/password/hashers"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const revokeSessionsErrorID = "api.user.update_password.revoke_sessions.app_error"

type passwordRevokeTestStore struct {
	store.Store
	session *passwordRevokeTestSessionStore
}

func (s *passwordRevokeTestStore) Session() store.SessionStore { return s.session }

type passwordRevokeTestSessionStore struct {
	store.SessionStore
	failRemove map[string]bool
}

func (s *passwordRevokeTestSessionStore) Remove(sessionIDOrToken string) error {
	if s.failRemove[sessionIDOrToken] {
		return errors.New("store failure injected by test")
	}
	return s.SessionStore.Remove(sessionIDOrToken)
}

// createPasswordRevokeTestUser saves the user through the store: App.CreateUser starts a
// goroutine that reads the store, which races with a test swapping the store afterwards.
func createPasswordRevokeTestUser(t *testing.T, th *TestHelper) (*model.User, string) {
	t.Helper()

	password := model.NewTestPassword()
	user, err := th.App.Srv().Store().User().Save(th.Context, &model.User{
		Email:         model.NewTestEmail(),
		Username:      "un_" + model.NewId(),
		Password:      password,
		EmailVerified: true,
	})
	require.NoError(t, err)
	return user, password
}

// setupPasswordRevokeFailure creates a user with two sessions and swaps in a store
// that fails to remove the first session RevokeSessionsExcept visits.
func setupPasswordRevokeFailure(t *testing.T, th *TestHelper) (user *model.User, password string, failing, other *model.Session) {
	t.Helper()

	user, password = createPasswordRevokeTestUser(t, th)

	realStore := th.App.Srv().Store()
	now := model.GetMillis()
	newSession := func(lastActivityAt int64) *model.Session {
		session, err := realStore.Session().Save(th.Context, &model.Session{
			UserId:    user.Id,
			Roles:     model.SystemUserRoleId,
			ExpiresAt: now + 24*60*60*1000,
		})
		require.NoError(t, err)
		require.NoError(t, realStore.Session().UpdateLastActivityAt(session.Id, lastActivityAt))
		return session
	}
	// GetSessions orders by LastActivityAt DESC.
	failing = newSession(now + 2000)
	other = newSession(now + 1000)

	th.App.Srv().SetStore(&passwordRevokeTestStore{
		Store: realStore,
		session: &passwordRevokeTestSessionStore{
			SessionStore: realStore.Session(),
			failRemove:   map[string]bool{failing.Id: true},
		},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(realStore) })

	return user, password, failing, other
}

func requirePasswordSaved(t *testing.T, th *TestHelper, userID, newPassword string) {
	t.Helper()
	th.App.InvalidateCacheForUser(userID)
	saved, err := th.App.Srv().Store().User().Get(th.Context, userID)
	require.NoError(t, err)
	require.NoError(t, th.App.DoubleCheckPassword(th.Context, saved, newPassword), "the new password must be saved")
}

func sessionGone(t *testing.T, th *TestHelper, sessionID string) bool {
	t.Helper()
	_, err := th.App.Srv().Store().Session().Get(th.Context, sessionID)
	if err == nil {
		return false
	}
	var nfErr *store.ErrNotFound
	require.True(t, errors.As(err, &nfErr), "unexpected error looking up session: %v", err)
	return true
}

func TestUpdatePasswordWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	testCases := []struct {
		name   string
		update func(t *testing.T, user *model.User, newPassword string) *model.AppError
	}{
		{
			name: "UpdatePassword",
			update: func(t *testing.T, user *model.User, newPassword string) *model.AppError {
				return th.App.UpdatePassword(th.Context, user, newPassword)
			},
		},
		{
			name: "UpdateHashedPassword",
			update: func(t *testing.T, user *model.User, newPassword string) *model.AppError {
				hashed, err := hashers.Hash(newPassword)
				require.NoError(t, err)
				return th.App.UpdateHashedPassword(th.Context, user, hashed)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user, _, failing, other := setupPasswordRevokeFailure(t, th)
			newPassword := model.NewTestPassword()

			appErr := tc.update(t, user, newPassword)

			require.NotNil(t, appErr, "a failure to revoke sessions must be reported")
			assert.NotEqual(t, "api.user.update_password.failed.app_error", appErr.Id,
				"the password was saved, so the error must not say the update failed")
			assert.Equal(t, revokeSessionsErrorID, appErr.Id)
			assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)

			requirePasswordSaved(t, th, user.Id, newPassword)

			assert.False(t, sessionGone(t, th, failing.Id), "the session whose removal failed is still there")
			assert.True(t, sessionGone(t, th, other.Id), "the other sessions must still be revoked")
		})
	}
}

func TestPasswordChangeEmailWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	testCases := []struct {
		name   string
		update func(t *testing.T, user *model.User, currentPassword, newPassword string) *model.AppError
	}{
		{
			name: "UpdatePasswordSendEmail",
			update: func(t *testing.T, user *model.User, _, newPassword string) *model.AppError {
				return th.App.UpdatePasswordSendEmail(th.Context, user, newPassword, "test")
			},
		},
		{
			name: "UpdatePasswordByUserIdSendEmail",
			update: func(t *testing.T, user *model.User, _, newPassword string) *model.AppError {
				return th.App.UpdatePasswordByUserIdSendEmail(th.Context, user.Id, newPassword, "test")
			},
		},
		{
			name: "UpdatePasswordAsUser",
			update: func(t *testing.T, user *model.User, currentPassword, newPassword string) *model.AppError {
				return th.App.UpdatePasswordAsUser(th.Context, user.Id, currentPassword, newPassword)
			},
		},
		{
			name: "UpdateHashedPasswordByUserId",
			update: func(t *testing.T, user *model.User, _, newPassword string) *model.AppError {
				hashed, err := hashers.Hash(newPassword)
				require.NoError(t, err)
				return th.App.UpdateHashedPasswordByUserId(th.Context, user.Id, hashed)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user, currentPassword, _, _ := setupPasswordRevokeFailure(t, th)
			newPassword := model.NewTestPassword()

			sent := make(chan struct{}, 1)
			mockEmail := &emailmocks.ServiceInterface{}
			mockEmail.On("SendPasswordChangeEmail", user.Email, mock.Anything, user.Locale, mock.Anything).
				Run(func(mock.Arguments) { sent <- struct{}{} }).
				Return(nil).Once()
			originalEmail := th.App.Srv().EmailService
			th.App.Srv().EmailService = mockEmail
			t.Cleanup(func() { th.App.Srv().EmailService = originalEmail })

			appErr := tc.update(t, user, currentPassword, newPassword)

			require.NotNil(t, appErr, "a failure to revoke sessions must still be reported")
			assert.Equal(t, revokeSessionsErrorID, appErr.Id)
			requirePasswordSaved(t, th, user.Id, newPassword)

			select {
			case <-sent:
			case <-time.After(10 * time.Second):
				require.Fail(t, "the password change email must be sent once the new password is saved")
			}
			mockEmail.AssertExpectations(t)
		})
	}
}
