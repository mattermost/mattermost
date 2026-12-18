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
	"github.com/mattermost/mattermost/server/public/shared/request"
	emailmocks "github.com/mattermost/mattermost/server/v8/channels/app/email/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

type passwordRevokeListFailStore struct {
	store.Store
	session *passwordRevokeListFailSessionStore
}

func (s *passwordRevokeListFailStore) Session() store.SessionStore { return s.session }

type passwordRevokeListFailSessionStore struct {
	store.SessionStore
	failUserID string
}

func (s *passwordRevokeListFailSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	if userID == s.failUserID {
		return nil, errors.New("store failure injected by test")
	}
	return s.SessionStore.GetSessions(rctx, userID)
}

func TestUpdatePasswordDeletesOAuthGrantsWhenListingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         model.NewTestEmail(),
		Username:      "un_" + model.NewId(),
		Password:      model.NewTestPassword(),
		EmailVerified: true,
	})
	require.Nil(t, appErr)

	realStore := th.App.Srv().Store()
	grant, err := realStore.OAuth().SaveAccessData(&model.AccessData{
		ClientId:     model.NewId(),
		UserId:       user.Id,
		Token:        model.NewId(),
		RefreshToken: model.NewId(),
		RedirectUri:  "http://example.com",
		ExpiresAt:    model.GetMillis() + 24*60*60*1000,
	})
	require.NoError(t, err)

	authData, err := realStore.OAuth().SaveAuthData(&model.AuthData{
		ClientId:    model.NewId(),
		UserId:      user.Id,
		Code:        model.NewId(),
		ExpiresIn:   model.AuthCodeExpireTime,
		RedirectUri: "http://example.com",
		State:       "state",
		Scope:       "user",
	})
	require.NoError(t, err)

	th.App.Srv().SetStore(&passwordRevokeListFailStore{
		Store: realStore,
		session: &passwordRevokeListFailSessionStore{
			SessionStore: realStore.Session(),
			failUserID:   user.Id,
		},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(realStore) })

	newPassword := model.NewTestPassword()
	appErr = th.App.UpdatePassword(th.Context, user, newPassword)
	th.App.Srv().SetStore(realStore)

	require.NotNil(t, appErr, "a failure to list the user's sessions must be reported")
	assert.Equal(t, revokeSessionsErrorID, appErr.Id)
	assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	requirePasswordSaved(t, th, user.Id, newPassword)

	_, err = realStore.OAuth().GetAccessData(grant.Token)
	assert.Error(t, err, "the user's OAuth grants must be deleted even though their sessions could not be listed")

	_, err = realStore.OAuth().GetAuthData(authData.Code)
	assert.Error(t, err, "the user's OAuth auth codes must be deleted even though their sessions could not be listed")
}

func TestSwitchLdapToEmailSendsEmailWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	user, _, _, _ := setupPasswordRevokeFailure(t, th)
	authData := model.NewId()
	_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.UserAuthServiceLdap, &authData, "", false)
	require.NoError(t, err)
	th.App.InvalidateCacheForUser(user.Id)

	ldapPassword := model.NewTestPassword()
	mockLdap := &mocks.LdapInterface{}
	mockLdap.On("DoLogin", mock.Anything, authData, ldapPassword).Return(user, nil)
	th.App.Channels().Ldap = mockLdap

	sent := make(chan struct{}, 1)
	mockEmail := &emailmocks.ServiceInterface{}
	mockEmail.On("SendSignInChangeEmail", user.Email, mock.Anything, user.Locale, mock.Anything).
		Run(func(mock.Arguments) { sent <- struct{}{} }).
		Return(nil).Once()
	originalEmail := th.App.Srv().EmailService
	th.App.Srv().EmailService = mockEmail
	t.Cleanup(func() { th.App.Srv().EmailService = originalEmail })

	newPassword := model.NewTestPassword()
	_, appErr := th.App.SwitchLdapToEmail(th.Context, ldapPassword, "", user.Email, newPassword)

	require.NotNil(t, appErr, "a failure to revoke sessions must still be reported")
	requirePasswordSaved(t, th, user.Id, newPassword)

	select {
	case <-sent:
	case <-time.After(10 * time.Second):
		require.Fail(t, "the sign-in change email must be sent once the account switched to email")
	}
	mockEmail.AssertExpectations(t)
}
