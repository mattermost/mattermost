// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	saml2 "github.com/mattermost/gosaml2"
	"github.com/mattermost/gosaml2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func samlAssertion(sessionIndex string, contexts ...string) *saml2.AssertionInfo {
	info := &saml2.AssertionInfo{SessionIndex: sessionIndex}
	for _, c := range contexts {
		info.Assertions = append(info.Assertions, types.Assertion{
			AuthnStatement: &types.AuthnStatement{
				AuthnContext: &types.AuthnContext{AuthnContextClassRef: &types.AuthnContextClassRef{Value: c}},
			},
		})
	}
	return info
}

func TestPasswordSignInRecord(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	tests := []struct {
		name       string
		user       *model.User
		mfaEnabled bool
		want       model.SignInRecord
	}{
		{
			name:       "email account without MFA",
			user:       &model.User{},
			mfaEnabled: true,
			want:       model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone},
		},
		{
			name:       "email account with MFA",
			user:       &model.User{MfaActive: true},
			mfaEnabled: true,
			want:       model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP},
		},
		{
			name:       "MFA set up but turned off on the server is not checked",
			user:       &model.User{MfaActive: true},
			mfaEnabled: false,
			want:       model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone},
		},
		{
			name:       "AD/LDAP account with MFA",
			user:       &model.User{AuthService: model.UserAuthServiceLdap, MfaActive: true},
			mfaEnabled: true,
			want:       model.SignInRecord{ProviderId: model.SignInProviderLdap, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaTOTP},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.EnableMultifactorAuthentication = tc.mfaEnabled
			})
			assert.Equal(t, tc.want, *th.App.PasswordSignInRecord(tc.user))
		})
	}
}

func TestFixedSignInRecords(t *testing.T) {
	tests := []struct {
		name string
		got  *model.SignInRecord
		want model.SignInRecord
	}{
		{"magic link", MagicLinkSignInRecord(), model.SignInRecord{ProviderId: model.SignInProviderMagicLink, CredentialType: model.SignInCredentialMagicLink, MfaMethod: model.SignInMfaNone}},
		{"cloud", CloudSignInRecord(), model.SignInRecord{ProviderId: model.SignInProviderCloud, CredentialType: model.SignInCredentialCloudToken, MfaMethod: model.SignInMfaNone}},
		{"intune", IntuneSignInRecord(), model.SignInRecord{ProviderId: model.SignInProviderIntune, CredentialType: model.SignInCredentialIntune, MfaMethod: model.SignInMfaNone}},
		{"openid", OAuthSignInRecord(model.ServiceOpenid), model.SignInRecord{ProviderId: model.SignInProviderOpenId, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}},
		{"gitlab", OAuthSignInRecord(model.ServiceGitlab), model.SignInRecord{ProviderId: model.SignInProviderGitLab, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, *tc.got)
		})
	}
}

func TestSamlSignInRecord(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)

	const mfaContext = "http://schemas.microsoft.com/claims/multipleauthn"
	const passwordContext = "urn:oasis:names:tc:SAML:2.0:ac:classes:PasswordProtectedTransport"
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderSaml, &model.ProviderMfaMapping{AuthnContext: []string{mfaContext}}))

	tests := []struct {
		name      string
		assertion *saml2.AssertionInfo
		wantMfa   string
		wantIndex string
	}{
		{"no assertion", nil, model.SignInMfaNone, ""},
		{"no authentication context", samlAssertion("idx-1"), model.SignInMfaNone, "idx-1"},
		{"context not mapped", samlAssertion("idx-2", passwordContext), model.SignInMfaNone, "idx-2"},
		{"mapped context", samlAssertion("idx-3", mfaContext), model.SignInMfaProvider, "idx-3"},
		{"mapped context in a later assertion", samlAssertion("", passwordContext, mfaContext), model.SignInMfaProvider, ""},
		{"statement without context", &saml2.AssertionInfo{Assertions: []types.Assertion{{AuthnStatement: &types.AuthnStatement{}}}}, model.SignInMfaNone, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := th.App.SamlSignInRecord(th.Context, tc.assertion)
			assert.Equal(t, model.SignInProviderSaml, rec.ProviderId)
			assert.Equal(t, model.SignInCredentialSSO, rec.CredentialType)
			assert.Equal(t, tc.wantMfa, rec.MfaMethod)
			assert.Equal(t, tc.wantIndex, rec.ProviderSessionId)
		})
	}

	t.Run("flag off builds no record", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		assert.Nil(t, th.App.SamlSignInRecord(th.Context, samlAssertion("", mfaContext)))
	})

	t.Run("unreadable mapping reports no MFA", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{Name: providerMfaMappingKeyPrefix + model.SignInProviderSaml, Value: "{"}))
		rec := th.App.SamlSignInRecord(th.Context, samlAssertion("", mfaContext))
		assert.Equal(t, model.SignInMfaNone, rec.MfaMethod)
	})
}

func TestProviderMfaMapping(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	mapping, err := th.App.GetProviderMfaMapping(model.SignInProviderOpenId)
	require.NoError(t, err)
	assert.Equal(t, &model.ProviderMfaMapping{}, mapping)

	want := &model.ProviderMfaMapping{Acr: []string{"mfa"}, Amr: []string{"otp", "hwk"}}
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderOpenId, want))
	mapping, err = th.App.GetProviderMfaMapping(model.SignInProviderOpenId)
	require.NoError(t, err)
	assert.Equal(t, want, mapping)

	for _, id := range []string{model.SignInProviderEmail, model.SignInProviderLdap, "unknown"} {
		err := th.App.SaveProviderMfaMapping(id, want)
		require.Error(t, err, id)
		assert.Equal(t, "app.sign_in.mfa_mapping.provider.app_error", model.AsAppError(err).Id)
	}
}

// storedSession reads the session back from the database, so the test sees
// what was persisted rather than the struct the caller holds.
func storedSession(t *testing.T, th *TestHelper, id string) *model.Session {
	t.Helper()
	s, err := th.App.Srv().Store().Session().Get(th.Context, id)
	require.NoError(t, err)
	return s
}

func TestSignInRecordOnSessionCreation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableUserAccessTokens = true })

	planted := model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaProvider}

	paths := []struct {
		name   string
		create func(t *testing.T) *model.Session
		want   model.SignInRecord
	}{
		{
			name: "sign-in through DoLogin",
			create: func(t *testing.T) *model.Session {
				s, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), th.BasicUser, model.LoginOptions{
					SignIn: th.App.PasswordSignInRecord(th.BasicUser),
				})
				require.Nil(t, appErr)
				return s
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderEmail, CredentialType: model.SignInCredentialPassword, MfaMethod: model.SignInMfaNone},
		},
		{
			name: "personal access token first use",
			create: func(t *testing.T) *model.Session {
				token, appErr := th.App.CreateUserAccessToken(th.Context, &model.UserAccessToken{UserId: th.BasicUser.Id, Description: "test"})
				require.Nil(t, appErr)
				s, appErr := th.App.createSessionForUserAccessToken(th.Context, token.Token)
				require.Nil(t, appErr)
				return s
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderAccessToken, CredentialType: model.SignInCredentialAccessToken, MfaMethod: model.SignInMfaNone},
		},
		{
			name: "OAuth app token",
			create: func(t *testing.T) *model.Session {
				s, appErr := th.App.newSession(th.Context, &model.OAuthApp{Id: model.NewId(), Name: "app"}, th.BasicUser)
				require.Nil(t, appErr)
				return s
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderOAuthApp, CredentialType: model.SignInCredentialOAuthToken, MfaMethod: model.SignInMfaNone},
		},
		{
			name: "plugin session cannot plant its own record",
			create: func(t *testing.T) *model.Session {
				s := &model.Session{UserId: th.BasicUser.Id}
				planted.SignedInAt = 1
				s.SetSignInRecord(planted)
				s.AuthPolicyId = model.NewId()
				s, appErr := th.SetupPluginAPI().CreateSession(s)
				require.Nil(t, appErr)
				return s
			},
			want: model.SignInRecord{ProviderId: model.SignInProviderPlugin, CredentialType: model.SignInCredentialPlugin, MfaMethod: model.SignInMfaNone},
		},
	}

	for _, enabled := range []bool{true, false} {
		for _, p := range paths {
			t.Run(p.name+map[bool]string{true: " with the flag on", false: " with the flag off"}[enabled], func(t *testing.T) {
				th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
				before := model.GetMillis()
				s := storedSession(t, th, p.create(t).Id)
				assert.Empty(t, s.AuthPolicyId)
				if !enabled {
					assert.Equal(t, model.SignInRecord{}, s.SignInRecord())
					assert.Zero(t, s.SignedInAt)
					return
				}
				got := s.SignInRecord()
				assert.GreaterOrEqual(t, got.SignedInAt, before)
				got.SignedInAt = 0
				assert.Equal(t, p.want, got)
			})
		}
	}

	t.Run("DoLogin without a record with the flag on", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		s, appErr := th.App.DoLogin(th.Context, httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), th.BasicUser, model.LoginOptions{})
		require.Nil(t, appErr)
		assert.False(t, storedSession(t, th, s.Id).HasSignInRecord())
	})
}

func TestDesktopTokenSignInRecord(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	saml := &model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaProvider, ProviderSessionId: "_idx"}
	timed := *saml
	timed.SignedInAt = 1700000000000

	tests := []struct {
		name    string
		enabled bool
		record  *model.SignInRecord
		want    *model.SignInRecord
	}{
		{"flag on, timed at issue", true, saml, saml},
		{"flag on, original time kept", true, &timed, &timed},
		{"flag on, no record", true, nil, nil},
		{"flag off", false, saml, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(tc.enabled)
			before := model.GetMillis()
			token, appErr := th.App.GenerateAndSaveDesktopToken(time.Now().Unix(), th.BasicUser, tc.record)
			require.Nil(t, appErr)

			user, got, appErr := th.App.ValidateDesktopToken(th.Context, *token, time.Now().Add(-model.DesktopTokenTTL).Unix())
			require.Nil(t, appErr)
			assert.Equal(t, th.BasicUser.Id, user.Id)
			if tc.want == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			if tc.want.SignedInAt == 0 {
				assert.GreaterOrEqual(t, got.SignedInAt, before)
				r := *got
				r.SignedInAt = 0
				got = &r
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestHandoffSignInRecordEncoding(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	rec := &model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaProvider, SignedInAt: 42}

	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
	assert.Empty(t, th.App.EncodeHandoffSignInRecord(rec))

	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	assert.Empty(t, th.App.EncodeHandoffSignInRecord(nil))
	encoded := th.App.EncodeHandoffSignInRecord(rec)
	assert.Equal(t, rec, DecodeHandoffSignInRecord(th.Context, encoded))

	for _, bad := range []string{"", "{", `{"mfa_method":"provider"}`} {
		assert.Nil(t, DecodeHandoffSignInRecord(th.Context, bad), bad)
	}
}
