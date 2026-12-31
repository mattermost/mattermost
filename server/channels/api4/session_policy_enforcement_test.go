// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

// setupSessionPolicySignIns gives every sign-in and access token the session
// policy saved for it.
func setupSessionPolicySignIns(t *testing.T, policy *model.SessionPolicy) (*TestHelper, *model.SessionPolicy) {
	t.Helper()
	th := setupCopiedSettingsAPI(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })
	saved, err := th.App.CreateSessionPolicy(th.Context, policy)
	require.NoError(t, err)

	defaultID := builtInPolicy(t, th, model.AuthenticationPolicyBuiltInDefault).Id
	verdict := &model.AuthenticationPolicyVerdict{AuthenticationPolicyOutcome: model.AuthenticationPolicyOutcome{PolicyId: defaultID, SessionPolicyId: saved.Id}}
	checker := &mocks.AuthenticationPolicyInterface{}
	checker.On("Evaluate", mock.Anything, mock.Anything, mock.Anything).Return(verdict, nil)
	checker.On("Simulate", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(&model.AuthenticationPolicySimulation{
		Users: []model.AuthenticationPolicySimulationResult{{Verdict: verdict}},
	}, nil)
	th.App.Srv().AuthenticationPolicy = checker
	t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = nil })
	return th, saved
}

func sessionCookieMaxAge(header http.Header) int {
	for _, c := range (&http.Response{Header: header}).Cookies() {
		if c.Name == model.SessionCookieToken {
			return c.MaxAge
		}
	}
	return 0
}

func TestSignInUnderSessionPolicy(t *testing.T) {
	th, policy := setupSessionPolicySignIns(t, &model.SessionPolicy{Name: "Web only", MaxLengthWebHours: new(6), MaxLengthMobileHours: new(0)})

	t.Run("the session and its cookie last the policy's length", func(t *testing.T) {
		client := th.CreateClient()
		client.HTTPHeader = map[string]string{model.HeaderRequestedWith: model.HeaderRequestedWithXML}
		_, resp, err := client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
		require.NoError(t, err)
		assert.InDelta(t, 6*60*60, sessionCookieMaxAge(resp.Header), 60)

		session, appErr := th.App.GetSession(client.AuthToken)
		require.Nil(t, appErr)
		assert.Equal(t, policy.Id, session.SessionPolicyId)
		assert.InDelta(t, model.GetMillis()+6*time.Hour.Milliseconds(), session.ExpiresAt, float64(time.Minute.Milliseconds()))
	})

	t.Run("a device the policy does not allow cannot be attached", func(t *testing.T) {
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
		require.NoError(t, err)

		resp, err := client.AttachDeviceProps(context.Background(), map[string]string{"device_id": model.PushNotifyAppleReactNative + ":1234567890"})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.client_not_allowed.app_error")
	})

	t.Run("a mobile sign-in the policy does not allow is refused", func(t *testing.T) {
		client := th.CreateClient()
		_, resp, err := client.LoginWithDevice(context.Background(), th.BasicUser.Email, th.BasicUser.Password, model.PushNotifyAppleReactNative+":1234567891")
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		CheckErrorID(t, err, "api.user.login.client_not_allowed.app_error")
	})
}

func TestAttachDeviceUnderSessionPolicy(t *testing.T) {
	th, _ := setupSessionPolicySignIns(t, &model.SessionPolicy{Name: "Mobile", MaxLengthWebHours: new(6), MaxLengthMobileHours: new(12)})
	client := th.CreateClient()
	_, _, err := client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
	require.NoError(t, err)

	resp, err := client.AttachDeviceProps(context.Background(), map[string]string{"device_id": model.PushNotifyAppleReactNative + ":1234567890"})
	require.NoError(t, err)
	assert.Equal(t, 12*60*60, sessionCookieMaxAge(resp.Header))
	th.App.ClearSessionCacheForUser(th.BasicUser.Id)
	session, appErr := th.App.GetSession(client.AuthToken)
	require.Nil(t, appErr)
	assert.InDelta(t, model.GetMillis()+12*time.Hour.Milliseconds(), session.ExpiresAt, float64(time.Minute.Milliseconds()))
}

func TestAccessTokensRefusedBySessionPolicy(t *testing.T) {
	th, _ := setupSessionPolicySignIns(t, &model.SessionPolicy{Name: "No tokens", AccessTokens: model.SessionPolicyAccessTokensNotAllowed})
	th.AddPermissionToRole(t, model.PermissionCreateUserAccessToken.Id, model.SystemUserRoleId)

	_, resp, err := th.Client.CreateUserAccessToken(context.Background(), th.BasicUser.Id, "test", 0)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	CheckErrorID(t, err, "app.user_access_token.session_policy.app_error")
}

func TestRequestsRecordSessionActivity(t *testing.T) {
	th := setupCopiedSettingsAPI(t)
	session, appErr := th.App.GetSession(th.Client.AuthToken)
	require.Nil(t, appErr)
	stale := model.GetMillis() - time.Hour.Milliseconds()
	require.NoError(t, th.App.Srv().Store().Session().UpdateLastActivityAt(session.Id, stale))
	th.App.ClearSessionCacheForUser(th.BasicUser.Id)

	_, _, err := th.Client.GetUsersStatusesByIds(context.Background(), []string{th.BasicUser.Id})
	require.NoError(t, err)
	_, _, err = th.Client.GetPing(context.Background())
	require.NoError(t, err)
	got, err := th.App.Srv().Store().Session().Get(th.Context, session.Id)
	require.NoError(t, err)
	assert.Equal(t, stale, got.LastActivityAt, "requests clients send by themselves are not activity")

	_, _, err = th.Client.GetMe(context.Background(), "")
	require.NoError(t, err)
	got, err = th.App.Srv().Store().Session().Get(th.Context, session.Id)
	require.NoError(t, err)
	assert.Greater(t, got.LastActivityAt, stale)
}
