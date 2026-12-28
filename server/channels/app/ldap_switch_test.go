// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestSwitchEmailToLdapFailedAttempts(t *testing.T) {
	th := SetupEnterprise(t).InitBasic(t)

	const maxAttempts = 3
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.MaximumLoginAttempts = maxAttempts
		*cfg.LdapSettings.MaximumLoginAttempts = maxAttempts
	})

	const priorFailedAttempts = 1

	testCases := []struct {
		name                   string
		switchErr              *model.AppError
		expectedFailedAttempts int
	}{
		{
			name:                   "directory credential mismatch is counted against the caller",
			switchErr:              model.NewAppError("checkPassword", "ent.ldap.do_login.invalid_password.app_error", nil, "", http.StatusUnauthorized),
			expectedFailedAttempts: priorFailedAttempts + 1,
		},
		{
			name:                   "directory backend error neither consumes nor resets the caller's attempts",
			switchErr:              model.NewAppError("findUser", "ent.ldap.do_login.search_ldap_server.app_error", nil, "", http.StatusInternalServerError),
			expectedFailedAttempts: priorFailedAttempts,
		},
		{
			name:                   "successful switch resets the caller's attempts",
			switchErr:              nil,
			expectedFailedAttempts: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			password := model.NewTestPassword()
			caller, appErr := th.App.CreateUser(th.Context, &model.User{
				Email:         "success+" + model.NewId() + "@simulator.amazonses.com",
				Username:      "un_" + model.NewId(),
				Password:      password,
				EmailVerified: true,
			})
			require.Nil(t, appErr)
			t.Cleanup(func() {
				require.NoError(t, th.App.Srv().Store().User().PermanentDelete(th.Context, caller.Id))
			})
			require.NoError(t, th.App.Srv().Store().User().UpdateFailedPasswordAttempts(caller.Id, priorFailedAttempts))

			mockLdap := &mocks.LdapInterface{}
			call := mockLdap.On("SwitchToLdap", mock.Anything, caller.Id, "some.login", "directory-password").Return(tc.switchErr).Once()
			if tc.switchErr == nil {
				call.Run(func(mock.Arguments) {
					_, err := th.App.Srv().Store().User().UpdateAuthData(caller.Id, model.UserAuthServiceLdap, model.NewPointer("some.login"), "", false)
					require.NoError(t, err)
					th.App.InvalidateCacheForUser(caller.Id)
				})
			}
			originalLdap := th.App.Channels().Ldap
			th.App.Channels().Ldap = mockLdap
			t.Cleanup(func() { th.App.Channels().Ldap = originalLdap })

			_, err := th.App.SwitchEmailToLdap(th.Context, caller.Email, password, "", "some.login", "directory-password")
			if tc.switchErr == nil {
				require.Nil(t, err)
			} else {
				require.NotNil(t, err)
			}
			mockLdap.AssertExpectations(t)

			updated, nErr := th.App.Srv().Store().User().Get(th.Context, caller.Id)
			require.NoError(t, nErr)
			assert.Equal(t, tc.expectedFailedAttempts, updated.FailedAttempts)
		})
	}
}

func TestSwitchEmailToLdapFailedAttemptsWithLegacyPasswordHash(t *testing.T) {
	th := SetupEnterprise(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.MaximumLoginAttempts = 3
	})

	const priorFailedAttempts = 1

	password := model.NewTestPassword()
	caller, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:         "success+" + model.NewId() + "@simulator.amazonses.com",
		Username:      "un_" + model.NewId(),
		Password:      password,
		EmailVerified: true,
	})
	require.Nil(t, appErr)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().User().PermanentDelete(th.Context, caller.Id))
	})

	legacyHash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	require.NoError(t, err)
	require.NoError(t, th.App.Srv().Store().User().UpdatePassword(caller.Id, string(legacyHash)))
	require.NoError(t, th.App.Srv().Store().User().UpdateFailedPasswordAttempts(caller.Id, priorFailedAttempts))
	th.App.InvalidateCacheForUser(caller.Id)

	mockLdap := &mocks.LdapInterface{}
	mockLdap.On("SwitchToLdap", mock.Anything, caller.Id, "some.login", "directory-password").
		Return(model.NewAppError("checkPassword", "ent.ldap.do_login.invalid_password.app_error", nil, "", http.StatusUnauthorized)).Once()
	originalLdap := th.App.Channels().Ldap
	th.App.Channels().Ldap = mockLdap
	t.Cleanup(func() { th.App.Channels().Ldap = originalLdap })

	_, switchErr := th.App.SwitchEmailToLdap(th.Context, caller.Email, password, "", "some.login", "directory-password")
	require.NotNil(t, switchErr)
	mockLdap.AssertExpectations(t)

	updated, nErr := th.App.Srv().Store().User().Get(th.Context, caller.Id)
	require.NoError(t, nErr)
	assert.Equal(t, priorFailedAttempts+1, updated.FailedAttempts)
}
