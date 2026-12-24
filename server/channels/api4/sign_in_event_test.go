// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

func TestLoginSignInLog(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.Srv().SetLicense(model.NewTestLicense("guest_accounts", "mfa"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.GuestAccountsSettings.Enable = true
		*cfg.GuestAccountsSettings.EnableGuestMagicLink = true
		cfg.ServiceSettings.TrustedProxyIPHeader = []string{model.HeaderForwarded}
	})
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false) })

	// Refusals from one address for one reason share a row, so each case
	// signs in from its own address.
	var lastOctet int
	clientFrom := func() (*model.Client4, string) {
		lastOctet++
		ip := fmt.Sprintf("198.18.0.%d", lastOctet)
		client := th.CreateClient()
		client.HTTPHeader = map[string]string{model.HeaderForwarded: ip}
		return client, ip
	}
	rowsFrom := func(t *testing.T, ip string) []*model.SignInEvent {
		t.Helper()
		events, err := th.App.Srv().Store().SignInEvent().Search(&model.SignInEventFilter{})
		require.NoError(t, err)
		var out []*model.SignInEvent
		for _, event := range events {
			if event.IpAddress == ip {
				out = append(out, event)
			}
		}
		return out
	}
	mfaUser := func(t *testing.T) (*model.User, string) {
		t.Helper()
		user := th.CreateUser(t)
		secret, appErr := th.App.GenerateMfaSecret(th.Context, user.Id)
		require.Nil(t, appErr)
		require.NoError(t, th.Server.Store().User().UpdateMfaSecret(user.Id, secret.Secret))
		require.NoError(t, th.Server.Store().User().UpdateMfaActive(user.Id, true))
		return user, secret.Secret
	}

	t.Run("a sign-in", func(t *testing.T) {
		client, ip := clientFrom()
		user, _, err := client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
		require.NoError(t, err)
		session, err := th.App.Srv().Store().Session().Get(th.Context, client.AuthToken)
		require.NoError(t, err)

		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, model.SignInResultSuccess, rows[0].Result)
		assert.Equal(t, user.Id, rows[0].UserId)
		assert.Equal(t, session.Id, rows[0].SessionId)
		assert.Equal(t, model.SignInProviderEmail, rows[0].ProviderId)
		assert.Equal(t, model.SignInCredentialPassword, rows[0].CredentialType)
	})

	t.Run("a wrong password keeps the account and the real reason", func(t *testing.T) {
		client, ip := clientFrom()
		_, _, err := client.Login(context.Background(), th.BasicUser.Email, "wrong-password")
		CheckErrorID(t, err, "api.user.login.invalid_credentials_email_username")

		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, model.SignInResultRefused, rows[0].Result)
		assert.Equal(t, "api.user.check_user_password.invalid.app_error", rows[0].Reason)
		assert.Equal(t, th.BasicUser.Id, rows[0].UserId)
		assert.Equal(t, model.SignInProviderEmail, rows[0].ProviderId)
		assert.Empty(t, rows[0].MfaMethod, "MFA was never checked")
	})

	t.Run("an unknown account stores no name", func(t *testing.T) {
		client, ip := clientFrom()
		typed := "correct-horse-battery-staple"
		_, _, err := client.Login(context.Background(), typed, "password")
		CheckErrorID(t, err, "api.user.login.invalid_credentials_email_username")

		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, model.SignInEventUnknownAccount, rows[0].UserId)
		data, jsonErr := json.Marshal(rows[0])
		require.NoError(t, jsonErr)
		assert.NotContains(t, string(data), typed)
	})

	t.Run("repeated refusals share a row", func(t *testing.T) {
		client, ip := clientFrom()
		for range 3 {
			_, _, err := client.Login(context.Background(), th.BasicUser2.Email, "wrong-password")
			require.Error(t, err)
		}
		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, 3, rows[0].Count)
	})

	t.Run("the prompt for an authenticator app code is not a refusal", func(t *testing.T) {
		user, secret := mfaUser(t)
		client, ip := clientFrom()
		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		CheckErrorID(t, err, "mfa.validate_token.authenticate.app_error")
		assert.Empty(t, rowsFrom(t, ip))

		_, _, err = client.LoginWithMFA(context.Background(), user.Email, user.Password, "000000")
		require.Error(t, err)
		code := fmt.Sprintf("%06d", mfa.ComputeCode(secret, time.Now().UTC().Unix()/30))
		_, _, err = client.LoginWithMFA(context.Background(), user.Email, user.Password, code)
		require.NoError(t, err)

		results := map[string]string{}
		for _, row := range rowsFrom(t, ip) {
			results[row.Result] = row.Reason
			if row.Result == model.SignInResultSuccess {
				assert.Equal(t, model.SignInMfaTOTP, row.MfaMethod)
			}
		}
		assert.Equal(t, map[string]string{
			model.SignInResultRefused: "api.user.check_user_mfa.bad_code.app_error",
			model.SignInResultSuccess: "",
		}, results)
	})

	t.Run("a refusal after the credentials were verified", func(t *testing.T) {
		guest := th.CreateGuestUser(t)
		th.App.Srv().SetLicense(nil)
		t.Cleanup(func() { th.App.Srv().SetLicense(model.NewTestLicense("guest_accounts", "mfa")) })

		client, ip := clientFrom()
		_, _, err := client.Login(context.Background(), guest.Email, guest.Password)
		require.Error(t, err)

		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, "api.user.login.guest_accounts.license.error", rows[0].Reason)
		assert.Equal(t, guest.Id, rows[0].UserId)
		assert.Equal(t, model.SignInMfaNone, rows[0].MfaMethod)
	})

	t.Run("a magic link that does not work", func(t *testing.T) {
		client, ip := clientFrom()
		r, err := client.DoAPIPost(context.Background(), "/users/login", model.MapToJSON(map[string]string{"magic_link_token": model.NewId()}))
		require.Error(t, err)
		closeBody(r)

		rows := rowsFrom(t, ip)
		require.Len(t, rows, 1)
		assert.Equal(t, model.SignInProviderMagicLink, rows[0].ProviderId)
		assert.Equal(t, model.SignInCredentialMagicLink, rows[0].CredentialType)
		assert.Equal(t, model.SignInEventUnknownAccount, rows[0].UserId)
	})

	t.Run("flag off writes nothing", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		t.Cleanup(func() { th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true) })

		client, ip := clientFrom()
		_, _, err := client.Login(context.Background(), th.BasicUser.Email, "wrong-password")
		require.Error(t, err)
		_, _, err = client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
		require.NoError(t, err)
		assert.Empty(t, rowsFrom(t, ip))
	})
}
