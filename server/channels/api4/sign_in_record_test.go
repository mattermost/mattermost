// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/platform/shared/mfa"
)

func TestLoginSignInRecord(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.Srv().SetLicense(model.NewTestLicense("guest_accounts", "mfa"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableMultifactorAuthentication = true
		*cfg.GuestAccountsSettings.Enable = true
		*cfg.GuestAccountsSettings.EnableGuestMagicLink = true
	})

	cwsToken := model.NewRandomString(64)
	cwsUser := th.CreateUser(t)
	th.App.Srv().SetCWSTokenOverride(cwsToken)
	th.App.Srv().SetCWSLoginIDOverride(cwsUser.Email)
	t.Cleanup(func() {
		th.App.Srv().SetCWSTokenOverride("")
		th.App.Srv().SetCWSLoginIDOverride("")
	})

	guest := th.CreateGuestUser(t)

	paths := []struct {
		name  string
		login func(t *testing.T, client *model.Client4) string
		want  model.SignInRecord
	}{
		{
			name: "password",
			login: func(t *testing.T, client *model.Client4) string {
				_, _, err := client.Login(context.Background(), th.BasicUser.Email, th.BasicUser.Password)
				require.NoError(t, err)
				return client.AuthToken
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone},
		},
		{
			name: "password and authenticator app",
			login: func(t *testing.T, client *model.Client4) string {
				// A code is accepted once, so each run signs in a new account.
				mfaUser := th.CreateUser(t)
				secret, appErr := th.App.GenerateMfaSecret(th.Context, mfaUser.Id)
				require.Nil(t, appErr)
				require.NoError(t, th.Server.Store().User().UpdateMfaSecret(mfaUser.Id, secret.Secret))
				require.NoError(t, th.Server.Store().User().UpdateMfaActive(mfaUser.Id, true))
				code := fmt.Sprintf("%06d", mfa.ComputeCode(secret.Secret, time.Now().UTC().Unix()/30))
				_, _, err := client.LoginWithMFA(context.Background(), mfaUser.Email, mfaUser.Password, code)
				require.NoError(t, err)
				return client.AuthToken
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP},
		},
		{
			name: "guest magic link",
			login: func(t *testing.T, client *model.Client4) string {
				token := model.NewToken(model.TokenTypeGuestMagicLink, model.MapToJSON(map[string]string{"email": guest.Email}))
				require.NoError(t, th.App.Srv().Store().Token().Save(token))
				r, err := client.DoAPIPost(context.Background(), "/users/login", model.MapToJSON(map[string]string{"magic_link_token": token.Token}))
				require.NoError(t, err)
				defer closeBody(r)
				return r.Header.Get(model.HeaderToken)
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderMagicLink, CredentialType: model.SignInCredentialMagicLink, MfaMethod: model.SignInMfaNone},
		},
		{
			name: "cloud token",
			login: func(t *testing.T, client *model.Client4) string {
				// The token logs in a user once, before their first sign-in.
				require.NoError(t, th.App.Srv().Store().User().UpdateLastLogin(cwsUser.Id, 0))
				require.NoError(t, th.App.Srv().Store().Token().RemoveAllTokensByType(model.TokenTypeCWSAccess))
				form := url.Values{"login_id": {cwsUser.Email}, "cws_token": {cwsToken}}
				client.HTTPClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
				// The redirect comes back as an error from the client.
				r, _ := client.DoAPIRequestWithHeaders(context.Background(), http.MethodPost, "/users/login/cws", form.Encode(),
					map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
				require.NotNil(t, r)
				defer closeBody(r)
				require.Equal(t, http.StatusFound, r.StatusCode)
				for _, c := range r.Cookies() {
					if c.Name == model.SessionCookieToken {
						return c.Value
					}
				}
				require.Fail(t, "no session cookie")
				return ""
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderCloud, CredentialType: model.SignInCredentialCloudToken, MfaMethod: model.SignInMfaNone},
		},
	}

	for _, enabled := range []bool{true, false} {
		for _, p := range paths {
			name := p.name + map[bool]string{true: " with the flag on", false: " with the flag off"}[enabled]
			t.Run(name, func(t *testing.T) {
				th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
				s, err := th.App.Srv().Store().Session().Get(th.Context, p.login(t, th.CreateClient()))
				require.NoError(t, err)
				if !enabled {
					assert.False(t, s.HasSignInRecord())
					assert.Zero(t, s.SignedInAt)
					return
				}
				got := s.SignInRecord()
				assert.NotZero(t, got.SignedInAt)
				got.SignedInAt = 0
				assert.Equal(t, p.want, got)
			})
		}
	}
}

func TestLoginSignInRecordNotFromClient(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)

	body := model.MapToJSON(map[string]string{
		"login_id":       th.BasicUser.Email,
		"password":       th.BasicUser.Password,
		"mfa_method":     model.SignInMfaProvider,
		"provider_id":    model.SignInProviderSaml,
		"MfaMethod":      model.SignInMfaProvider,
		"ProviderId":     model.SignInProviderSaml,
		"identity_id":    model.NewId(),
		"credential":     model.SignInCredentialSSO,
		"signed_in_at":   "1",
		"id_token_check": model.IdTokenCheckVerified,
	})
	r, err := th.CreateClient().DoAPIPost(context.Background(), "/users/login", body)
	require.NoError(t, err)
	defer closeBody(r)

	s, err := th.App.Srv().Store().Session().Get(th.Context, r.Header.Get(model.HeaderToken))
	require.NoError(t, err)
	got := s.SignInRecord()
	assert.Greater(t, got.SignedInAt, int64(1))
	got.SignedInAt = 0
	assert.Equal(t, model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone}, got)
}

func TestHandoffSignInRecord(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.MobileSSOCodeExchange = true
	}).InitBasic(t)

	samlUser := th.CreateUserWithAuth(t, model.UserAuthServiceSaml)
	signedInAt := model.GetMillis() - 60*1000
	rec := &model.SignInRecord{
		ProviderId:        model.SignInProviderSaml,
		CredentialType:    model.SignInCredentialSSO,
		MfaMethod:         model.SignInMfaProvider,
		ProviderSessionId: "_idx",
		SignedInAt:        signedInAt,
	}

	desktop := func(t *testing.T) string {
		token, appErr := th.App.GenerateAndSaveDesktopToken(time.Now().Unix(), samlUser, rec)
		require.Nil(t, appErr)
		client := th.CreateClient()
		_, _, err := client.LoginWithDesktopToken(context.Background(), *token, "")
		require.NoError(t, err)
		return client.AuthToken
	}

	codeExchange := func(t *testing.T) string {
		const verifier = "test_code_verifier_123456789"
		sum := sha256.Sum256([]byte(verifier))
		extra := map[string]string{
			"user_id":               samlUser.Id,
			"code_challenge":        base64.RawURLEncoding.EncodeToString(sum[:]),
			"code_challenge_method": "S256",
			"state":                 "s",
		}
		if v := th.App.EncodeHandoffSignInRecord(rec); v != "" {
			extra[app.HandoffSignInRecordKey] = v
		}
		token := model.NewToken(model.TokenTypeSSOCodeExchange, model.MapToJSON(extra))
		require.NoError(t, th.App.Srv().Store().Token().Save(token))

		resp, err := th.CreateClient().DoAPIPost(context.Background(), "/users/login/sso/code-exchange",
			model.MapToJSON(map[string]string{"login_code": token.Token, "code_verifier": verifier, "state": "s"}))
		require.NoError(t, err)
		defer closeBody(resp)
		var result map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
		return result["token"]
	}

	for _, enabled := range []bool{true, false} {
		for name, login := range map[string]func(*testing.T) string{"desktop token": desktop, "mobile code exchange": codeExchange} {
			t.Run(name+map[bool]string{true: " with the flag on", false: " with the flag off"}[enabled], func(t *testing.T) {
				th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
				s, err := th.App.Srv().Store().Session().Get(th.Context, login(t))
				require.NoError(t, err)
				if !enabled {
					assert.False(t, s.HasSignInRecord())
					return
				}
				assert.Equal(t, *rec, s.SignInRecord(), "the session keeps the provider's record and the time of the sign-in there")
			})
		}
	}
}
