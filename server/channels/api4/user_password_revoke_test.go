// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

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

func TestUpdatePasswordWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	testCases := []struct {
		name   string
		update func(t *testing.T, user *model.User, userClient *model.Client4, newPassword string) (*model.Response, error)
	}{
		{
			name: "user changes own password",
			update: func(t *testing.T, user *model.User, userClient *model.Client4, newPassword string) (*model.Response, error) {
				return userClient.UpdatePassword(context.Background(), user.Id, user.Password, newPassword)
			},
		},
		{
			name: "system admin changes the user's password",
			update: func(t *testing.T, user *model.User, _ *model.Client4, newPassword string) (*model.Response, error) {
				return th.SystemAdminClient.UpdatePassword(context.Background(), user.Id, "", newPassword)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			user := th.CreateUser(t)
			userClient := th.CreateClient()
			_, _, err := userClient.Login(context.Background(), user.Email, user.Password)
			require.NoError(t, err)

			realStore := th.App.Srv().Store()
			failing, err := realStore.Session().Save(th.Context, &model.Session{
				UserId:    user.Id,
				Roles:     model.SystemUserRoleId,
				ExpiresAt: model.GetMillis() + 24*60*60*1000,
			})
			require.NoError(t, err)
			// Visited first: GetSessions orders by LastActivityAt DESC.
			require.NoError(t, realStore.Session().UpdateLastActivityAt(failing.Id, model.GetMillis()+60*1000))

			th.App.Srv().SetStore(&passwordRevokeTestStore{
				Store: realStore,
				session: &passwordRevokeTestSessionStore{
					SessionStore: realStore.Session(),
					failRemove:   map[string]bool{failing.Id: true},
				},
			})
			t.Cleanup(func() { th.App.Srv().SetStore(realStore) })

			newPassword := model.NewTestPassword()
			resp, err := tc.update(t, user, userClient, newPassword)
			th.App.Srv().SetStore(realStore)

			require.Error(t, err)
			assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)

			_, _, loginErr := th.CreateClient().Login(context.Background(), user.Email, newPassword)
			require.NoError(t, loginErr, "the new password must be saved")

			CheckErrorID(t, err, "api.user.update_password.revoke_sessions.app_error")
		})
	}
}
