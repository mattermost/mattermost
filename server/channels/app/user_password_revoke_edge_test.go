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

	user, _ := createPasswordRevokeTestUser(t, th)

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
	appErr := th.App.UpdatePassword(th.Context, user, newPassword)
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

func TestSwitchOAuthToEmailSendsEmailWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	user, _, _, _ := setupPasswordRevokeFailure(t, th)
	authData := model.NewId()
	_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.UserAuthServiceGitlab, &authData, user.Email, false)
	require.NoError(t, err)
	th.App.InvalidateCacheForUser(user.Id)

	sent := make(chan struct{}, 1)
	mockEmail := &emailmocks.ServiceInterface{}
	mockEmail.On("SendSignInChangeEmail", user.Email, mock.Anything, user.Locale, mock.Anything).
		Run(func(mock.Arguments) { sent <- struct{}{} }).
		Return(nil).Once()
	originalEmail := th.App.Srv().EmailService
	th.App.Srv().EmailService = mockEmail
	t.Cleanup(func() { th.App.Srv().EmailService = originalEmail })

	newPassword := model.NewTestPassword()
	_, appErr := th.App.SwitchOAuthToEmail(th.Context, user.Email, newPassword, user.Id)

	require.NotNil(t, appErr, "a failure to revoke sessions must still be reported")
	requirePasswordSaved(t, th, user.Id, newPassword)

	select {
	case <-sent:
	case <-time.After(10 * time.Second):
		require.Fail(t, "the sign-in change email must be sent once the account switched to email")
	}
	mockEmail.AssertExpectations(t)
}

func TestResetPasswordFromTokenDeletesTokenWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	user, _, _, _ := setupPasswordRevokeFailure(t, th)
	token, appErr := th.App.CreatePasswordRecoveryToken(th.Context, user.Id, user.Email)
	require.Nil(t, appErr)

	sent := make(chan struct{}, 1)
	mockEmail := &emailmocks.ServiceInterface{}
	mockEmail.On("SendPasswordChangeEmail", user.Email, mock.Anything, user.Locale, mock.Anything).
		Run(func(mock.Arguments) { sent <- struct{}{} }).
		Return(nil).Once()
	originalEmail := th.App.Srv().EmailService
	th.App.Srv().EmailService = mockEmail
	t.Cleanup(func() {
		select {
		case <-sent:
		case <-time.After(10 * time.Second):
		}
		th.App.Srv().EmailService = originalEmail
	})

	newPassword := model.NewTestPassword()
	appErr = th.App.ResetPasswordFromToken(th.Context, token.Token, newPassword)

	require.NotNil(t, appErr, "a failure to revoke sessions must be reported")
	assert.Equal(t, revokeSessionsErrorID, appErr.Id)
	requirePasswordSaved(t, th, user.Id, newPassword)

	_, err := th.App.Srv().Store().Token().GetByToken(token.Token)
	var nfErr *store.ErrNotFound
	require.True(t, errors.As(err, &nfErr), "the reset token must be deleted once the password is saved, got: %v", err)

	appErr = th.App.ResetPasswordFromToken(th.Context, token.Token, model.NewTestPassword())
	require.NotNil(t, appErr, "the reset token must not be usable a second time")
	assert.Equal(t, "api.user.reset_password.invalid_link.app_error", appErr.Id)
	requirePasswordSaved(t, th, user.Id, newPassword)
}

func TestConvertBotToUserWhenRevokingSessionsFails(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	})

	user, _, _, _ := setupPasswordRevokeFailure(t, th)
	bot, err := th.App.Srv().Store().Bot().Save(&model.Bot{
		UserId:   user.Id,
		Username: user.Username,
		OwnerId:  model.NewId(),
	})
	require.NoError(t, err)

	newPassword := model.NewTestPassword()
	converted, appErr := th.App.ConvertBotToUser(th.Context, bot, &model.UserPatch{Password: &newPassword}, false)

	require.NotNil(t, appErr, "a failure to revoke sessions must still be reported")
	assert.Equal(t, revokeSessionsErrorID, appErr.Id)
	require.NotNil(t, converted)
	assert.Equal(t, user.Id, converted.Id)
	requirePasswordSaved(t, th, user.Id, newPassword)

	_, err = th.App.Srv().Store().Bot().Get(user.Id, true)
	var nfErr *store.ErrNotFound
	require.True(t, errors.As(err, &nfErr), "the bot must be deleted once the account is converted, got: %v", err)
}
