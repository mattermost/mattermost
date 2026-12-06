// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	emailmocks "github.com/mattermost/mattermost/server/v8/channels/app/email/mocks"
)

func TestRedeemMobileQRLoginTokenSendsEmail(t *testing.T) {
	mainHelper.Parallel(t)

	const androidUserAgent = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"

	setup := func(t *testing.T) (*TestHelper, *model.Session, string) {
		t.Helper()

		th := Setup(t).InitBasic(t)
		th.UpdateConfig(t, func(cfg *model.Config) {
			*cfg.ServiceSettings.EnableMobileQRLogin = true
			*cfg.ServiceSettings.SiteURL = "https://chat.example.com"
		})

		source, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Roles: th.BasicUser.GetRawRoles()})
		require.Nil(t, appErr)

		created, err := th.App.CreateMobileQRLoginToken(th.Context, source)
		require.NoError(t, err)
		parsed, err := url.Parse(created.Link)
		require.NoError(t, err)
		return th, source, parsed.Query().Get("t")
	}

	redeem := func(th *TestHelper, token string) (*model.Session, error) {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Header.Set("User-Agent", androidUserAgent)
		return th.App.RedeemMobileQRLoginToken(th.Context, httptest.NewRecorder(), r, token, "", "")
	}

	t.Run("sends the email with a description of the device", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _, token := setup(t)

		sent := make(chan struct{})
		emailMock := &emailmocks.ServiceInterface{}
		emailMock.On("Stop").Return()
		emailMock.On("SendMobileQRLoginEmail",
			th.BasicUser.Email,
			th.BasicUser.Locale,
			"https://chat.example.com",
			mock.MatchedBy(func(device string) bool { return assert.Contains(t, device, "Android") }),
			mock.MatchedBy(func(loginTime time.Time) bool { return time.Since(loginTime) < time.Minute }),
		).Once().Return(nil).Run(func(mock.Arguments) { close(sent) })
		th.App.Srv().EmailService = emailMock

		session, err := redeem(th, token)
		require.NoError(t, err)
		require.NotNil(t, session)
		select {
		case <-sent:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "the mobile QR login email was not sent")
		}
	})

	t.Run("a failure to send the email does not fail the login", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _, token := setup(t)

		sent := make(chan struct{})
		emailMock := &emailmocks.ServiceInterface{}
		emailMock.On("Stop").Return()
		emailMock.On("SendMobileQRLoginEmail", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Once().Return(errors.New("smtp down")).Run(func(mock.Arguments) { close(sent) })
		th.App.Srv().EmailService = emailMock

		session, err := redeem(th, token)
		require.NoError(t, err)
		require.NotNil(t, session)
		select {
		case <-sent:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "the mobile QR login email was not sent")
		}
	})

	t.Run("no email is sent when the code is rejected", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, source, token := setup(t)

		emailMock := &emailmocks.ServiceInterface{}
		emailMock.On("Stop").Return()
		th.App.Srv().EmailService = emailMock

		require.Nil(t, th.App.RevokeSession(th.Context, source))

		_, err := redeem(th, token)
		require.Error(t, err)
		emailMock.AssertNotCalled(t, "SendMobileQRLoginEmail", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestDescribeMobileQRLoginDevice(t *testing.T) {
	mainHelper.Parallel(t)

	tests := []struct {
		name     string
		props    model.StringMap
		expected string
	}{
		{name: "platform and os", props: model.StringMap{model.SessionPropPlatform: "Android", model.SessionPropOs: "Android 14"}, expected: "Android, Android 14"},
		{name: "same platform and os", props: model.StringMap{model.SessionPropPlatform: "Android", model.SessionPropOs: "Android"}, expected: "Android"},
		{name: "platform only", props: model.StringMap{model.SessionPropPlatform: "iPhone"}, expected: "iPhone"},
		{name: "os only", props: model.StringMap{model.SessionPropOs: "iOS 17"}, expected: "iOS 17"},
		{name: "neither", props: model.StringMap{}, expected: "unknown device"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, describeMobileQRLoginDevice(&model.Session{Props: tc.props}, "en"))
		})
	}
}
