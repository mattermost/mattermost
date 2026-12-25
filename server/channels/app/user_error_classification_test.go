// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/imports"
	"github.com/mattermost/mattermost/server/v8/channels/app/users"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
)

func TestUserLookupStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)

	userMock := &storemocks.UserStore{}
	var err error
	th.App.ch.srv.userService, err = users.New(users.ServiceConfig{
		UserStore:    userMock,
		SessionStore: &storemocks.SessionStore{},
		OAuthStore:   &storemocks.OAuthStore{},
		ConfigFn:     th.App.ch.srv.platform.Config,
		LicenseFn:    th.App.ch.srv.License,
	})
	require.NoError(t, err)

	notFound := fmt.Errorf("wrap: %w", store.NewErrNotFound("User", model.NewId()))
	plain := errors.New("db down")

	type tc struct {
		err    error
		id     string
		status int
	}
	check := func(t *testing.T, c tc, got *model.AppError) {
		t.Helper()
		require.NotNil(t, got)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.status, got.StatusCode)
		assert.ErrorIs(t, got, c.err)
	}
	byIDCases := []tc{
		{notFound, MissingAccountError, http.StatusNotFound},
		{plain, "app.user.get.app_error", http.StatusInternalServerError},
	}

	t.Run("GetUser", func(t *testing.T) {
		for _, c := range byIDCases {
			userMock.On("Get", mock.Anything, "user").Return(nil, c.err).Once()
			_, appErr := th.App.GetUser(th.Context, "user")
			check(t, c, appErr)
		}
	})

	t.Run("GetUserByUsername", func(t *testing.T) {
		for _, c := range []tc{
			{notFound, "app.user.get_by_username.app_error", http.StatusNotFound},
			{plain, "app.user.get.app_error", http.StatusInternalServerError},
		} {
			userMock.On("GetByUsername", "alice").Return(nil, c.err).Once()
			_, appErr := th.App.GetUserByUsername("alice")
			check(t, c, appErr)
		}
	})

	t.Run("RequestTrialLicenseWithExtraFields", func(t *testing.T) {
		for _, c := range byIDCases {
			userMock.On("Get", mock.Anything, "user").Return(nil, c.err).Once()
			appErr := th.App.Channels().RequestTrialLicenseWithExtraFields(th.Context, "user", &model.TrialLicenseRequest{})
			check(t, c, appErr)
		}
	})

	t.Run("RequestTrialLicense", func(t *testing.T) {
		for _, c := range byIDCases {
			userMock.On("Get", mock.Anything, "user").Return(nil, c.err).Once()
			appErr := th.App.Channels().RequestTrialLicense(th.Context, "user", 10, true, false)
			check(t, c, appErr)
		}
	})
}

func TestImportUserLookupStoreErrorClassification(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	userMock := &storemocks.UserStore{}
	mockStore.On("User").Return(userMock)

	notFound := fmt.Errorf("wrap: %w", store.NewErrNotFound("User", model.NewId()))
	plain := errors.New("db down")

	check := func(t *testing.T, err error) {
		t.Helper()
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.user.get.app_error", appErr.Id)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		assert.ErrorIs(t, appErr, plain)
	}

	t.Run("importUser by username", func(t *testing.T) {
		userMock.On("GetByUsername", "importuser").Return(nil, plain).Once()
		data := &imports.UserImportData{
			Username: model.NewPointer("importuser"),
			Email:    model.NewPointer("importuser@example.com"),
		}
		check(t, th.App.importUser(th.Context, data, false, false, model.ImportedUsersActive, &imports.ImportReport{}))
	})

	t.Run("importUser SSO fallback to username", func(t *testing.T) {
		userMock.On("GetByAuth", mock.Anything, model.UserAuthServiceSaml).Return(nil, notFound).Once()
		userMock.On("GetByUsername", "ssouser").Return(nil, plain).Once()
		data := &imports.UserImportData{
			Username:    model.NewPointer("ssouser"),
			Email:       model.NewPointer("ssouser@example.com"),
			AuthService: model.NewPointer(model.UserAuthServiceSaml),
			AuthData:    model.NewPointer("ssouser-auth"),
		}
		check(t, th.App.importUser(th.Context, data, false, false, model.ImportedUsersActive, &imports.ImportReport{}))
	})

	t.Run("preCreateSSOUser", func(t *testing.T) {
		userMock.On("GetByAuth", mock.Anything, model.UserAuthServiceSaml).Return(nil, notFound).Once()
		userMock.On("GetByUsername", "ssouser").Return(nil, plain).Once()
		data := &imports.UserImportData{
			Username:    model.NewPointer("ssouser"),
			Email:       model.NewPointer("ssouser@example.com"),
			AuthService: model.NewPointer(model.UserAuthServiceSaml),
			AuthData:    model.NewPointer("ssouser-auth"),
		}
		check(t, th.App.preCreateSSOUser(th.Context, data, false, model.ImportedUsersActive))
	})

	reaction := &imports.ReactionImportData{
		User:      model.NewPointer("reactor"),
		EmojiName: model.NewPointer("smile"),
		CreateAt:  model.NewPointer(model.GetMillis()),
	}
	post := &model.Post{Id: model.NewId(), CreateAt: 1}

	t.Run("importReaction", func(t *testing.T) {
		userMock.On("GetByUsername", "reactor").Return(nil, plain).Once()
		check(t, th.App.importReaction(th.Context, reaction, post, false, &imports.ImportReport{}))
	})

	t.Run("importReaction remapped username", func(t *testing.T) {
		report := &imports.ImportReport{}
		report.Remap.Add("reactor", "reactor-dest")
		userMock.On("GetByUsername", "reactor").Return(nil, notFound).Once()
		userMock.On("GetByUsername", "reactor-dest").Return(nil, plain).Once()
		check(t, th.App.importReaction(th.Context, reaction, post, false, report))
	})

	t.Run("extractThreadMembers", func(t *testing.T) {
		userMock.On("GetByUsername", "follower").Return(nil, plain).Once()
		line := &imports.LineImportWorkerData{
			LineImportData: imports.LineImportData{
				Post: &imports.PostImportData{
					ThreadFollowers: &[]imports.ThreadFollowerImportData{{User: model.NewPointer("follower")}},
				},
			},
		}
		_, _, err := th.App.extractThreadMembers(th.Context, line, map[string]*model.User{}, post, false, &imports.ImportReport{})
		check(t, err)
	})
}
