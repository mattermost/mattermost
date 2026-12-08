// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

func TestPendingSignInAPI(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableMultifactorAuthentication = true })
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })

	signIn := &model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}
	resume := model.PendingSignInResume{Flow: model.PendingSignInFlowWeb, RedirectURL: th.Client.URL + "/team", IsSaml: true}

	start := func(t *testing.T, user *model.User, purpose string) string {
		t.Helper()
		token, appErr := th.App.StartPendingSignIn(th.Context, user, signIn, purpose, resume, "")
		require.NoError(t, appErr)
		return token
	}
	userWithApp := func(t *testing.T) (*model.User, string) {
		t.Helper()
		user := th.CreateUser(t)
		secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
		require.Nil(t, appErr)
		require.NoError(t, th.Server.Store().User().UpdateMfaActive(user.Id, true))
		th.App.InvalidateCacheForUser(user.Id)
		return user, secret.Secret
	}
	code := func(secret string) string {
		return fmt.Sprintf("%06d", mfa.ComputeCode(secret, time.Now().UTC().Unix()/30))
	}
	call := func(t *testing.T, method, path, token, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, th.Client.APIURL+"/users/login/pending"+path, strings.NewReader(body))
		require.NoError(t, err)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: model.PendingSignInCookie, Value: token})
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	cookie := func(res *http.Response, name string) *http.Cookie {
		for _, c := range res.Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}
	decode := func(t *testing.T, res *http.Response, v any) {
		t.Helper()
		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(b, v), string(b))
	}

	t.Run("status", func(t *testing.T) {
		user, _ := userWithApp(t)
		token := start(t, user, model.PendingSignInPurposeSecondStep)

		res := call(t, http.MethodGet, "", token, "")
		require.Equal(t, http.StatusOK, res.StatusCode)
		var status model.PendingSignInStatus
		decode(t, res, &status)
		assert.Equal(t, model.PendingSignInPurposeSecondStep, status.Purpose)
		assert.False(t, status.Desktop)
		assert.NotZero(t, status.ExpiresAt)

		assert.Equal(t, http.StatusUnauthorized, call(t, http.MethodGet, "", "", "").StatusCode)
		assert.Equal(t, http.StatusUnauthorized, call(t, http.MethodGet, "", "unknown", "").StatusCode)
	})

	t.Run("completing signs the browser in once", func(t *testing.T) {
		user, secret := userWithApp(t)
		token := start(t, user, model.PendingSignInPurposeSecondStep)

		res := call(t, http.MethodPost, "/complete", token, `{"code":"000000"}`)
		require.Equal(t, http.StatusUnauthorized, res.StatusCode)
		assert.Nil(t, cookie(res, model.SessionCookieToken))
		assert.Nil(t, cookie(res, model.PendingSignInCookie), "a wrong code keeps the pending sign-in")

		res = call(t, http.MethodPost, "/complete", token, `{"code":"`+code(secret)+`"}`)
		require.Equal(t, http.StatusOK, res.StatusCode)
		var result model.PendingSignInResult
		decode(t, res, &result)
		assert.Equal(t, th.Client.URL+"/team", result.RedirectURL)
		cleared := cookie(res, model.PendingSignInCookie)
		require.NotNil(t, cleared)
		assert.Negative(t, cleared.MaxAge)
		sessionCookie := cookie(res, model.SessionCookieToken)
		require.NotNil(t, sessionCookie)

		client := th.CreateClient()
		client.SetToken(sessionCookie.Value)
		me, _, err := client.GetMe(context.Background(), "")
		require.NoError(t, err)
		assert.Equal(t, user.Id, me.Id)

		session, appErr := th.App.GetSession(sessionCookie.Value)
		require.Nil(t, appErr)
		assert.Equal(t, model.SignInMfaTOTP, session.MfaMethod)
		assert.Equal(t, model.SignInProviderSaml, session.ProviderId)

		res = call(t, http.MethodPost, "/complete", token, `{"code":"`+code(secret)+`"}`)
		require.Equal(t, http.StatusUnauthorized, res.StatusCode, "a pending sign-in is used once")
		require.NotNil(t, cookie(res, model.PendingSignInCookie), "an unusable pending sign-in clears its cookie")
	})

	t.Run("setting up an authenticator app", func(t *testing.T) {
		user := th.CreateUser(t)
		token := start(t, user, model.PendingSignInPurposeSetup)

		res := call(t, http.MethodPost, "/mfa/generate", token, `{}`)
		require.Equal(t, http.StatusOK, res.StatusCode)
		var secret model.MfaSecret
		decode(t, res, &secret)
		require.NotEmpty(t, secret.Secret)

		res = call(t, http.MethodPost, "/complete", token, `{"code":"`+code(secret.Secret)+`"}`)
		require.Equal(t, http.StatusOK, res.StatusCode)
		stored, appErr := th.App.GetUser(th.Context, user.Id)
		require.Nil(t, appErr)
		assert.True(t, stored.MfaActive)
	})

	t.Run("a second step cannot add an authenticator app", func(t *testing.T) {
		user, _ := userWithApp(t)
		token := start(t, user, model.PendingSignInPurposeSecondStep)
		assert.Equal(t, http.StatusBadRequest, call(t, http.MethodPost, "/mfa/generate", token, `{}`).StatusCode)
	})

	t.Run("a body that does not read", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, call(t, http.MethodPost, "/complete", "token", `{`).StatusCode)
		assert.Equal(t, http.StatusBadRequest, call(t, http.MethodPost, "/mfa/generate", "token", `{`).StatusCode)
	})

	t.Run("not available with the flag off", func(t *testing.T) {
		user, secret := userWithApp(t)
		token := start(t, user, model.PendingSignInPurposeSecondStep)
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)

		assert.Equal(t, http.StatusNotImplemented, call(t, http.MethodGet, "", token, "").StatusCode)
		assert.Equal(t, http.StatusNotImplemented, call(t, http.MethodPost, "/mfa/generate", token, `{}`).StatusCode)
		res := call(t, http.MethodPost, "/complete", token, `{"code":"`+code(secret)+`"}`)
		assert.Equal(t, http.StatusNotImplemented, res.StatusCode)
		assert.Nil(t, cookie(res, model.SessionCookieToken))
	})
}
