// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	saml2 "github.com/mattermost/gosaml2"
	"github.com/mattermost/gosaml2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func flagName(enabled bool) string {
	if enabled {
		return " with the flag on"
	}
	return " with the flag off"
}

func sessionFromCookie(t *testing.T, th *TestHelper, res *httptest.ResponseRecorder) *model.Session {
	t.Helper()
	for _, c := range res.Result().Cookies() {
		if c.Name == model.SessionCookieToken {
			s, err := th.App.Srv().Store().Session().Get(th.Context, c.Value)
			require.NoError(t, err)
			return s
		}
	}
	require.Fail(t, "no session cookie", "status %d", res.Code)
	return nil
}

func assertSignInRecord(t *testing.T, enabled bool, s *model.Session, want model.SignInRecord) {
	t.Helper()
	if !enabled {
		assert.False(t, s.HasSignInRecord())
		assert.Zero(t, s.SignedInAt)
		return
	}
	got := s.SignInRecord()
	assert.NotZero(t, got.SignedInAt)
	got.SignedInAt = 0
	assert.Equal(t, want, got)
}

func TestCompleteSamlSignInRecord(t *testing.T) {
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)

	const mfaContext = "http://schemas.microsoft.com/claims/multipleauthn"
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderSaml, &model.ProviderMfaMapping{AuthnContext: []string{mfaContext}}))

	relayState := model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), map[string]string{
		"action": model.OAuthActionLogin,
	})
	assertion := func(context string) *saml2.AssertionInfo {
		return &saml2.AssertionInfo{
			SessionIndex: "_idx-" + context,
			Assertions: []types.Assertion{{AuthnStatement: &types.AuthnStatement{
				AuthnContext: &types.AuthnContext{AuthnContextClassRef: &types.AuthnContextClassRef{Value: context}},
			}}},
		}
	}

	tests := []struct {
		name    string
		context string
		wantMfa string
	}{
		{"MFA at the provider", mfaContext, model.SignInMfaProvider},
		{"password at the provider", "urn:oasis:names:tc:SAML:2.0:ac:classes:Password", model.SignInMfaNone},
	}
	for _, enabled := range []bool{true, false} {
		for _, tc := range tests {
			t.Run(tc.name+flagName(enabled), func(t *testing.T) {
				th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
				fakeSaml.On("DoLogin", mock.Anything, mock.Anything, mock.Anything).
					Return(th.BasicUser, assertion(tc.context), false, nil).Once()

				res := postCompleteSaml(t, th, "dummy-encoded-xml", relayState)
				assertSignInRecord(t, enabled, sessionFromCookie(t, th, res), model.SignInRecord{
					ProviderId:        model.SignInProviderSaml,
					CredentialType:    model.SignInCredentialSSO,
					MfaMethod:         tc.wantMfa,
					ProviderSessionId: "_idx-" + tc.context,
				})
			})
		}
	}
}

func TestMagicLinkSignInRecord(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicense("guest_accounts"))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GuestAccountsSettings.Enable = true
		*cfg.GuestAccountsSettings.EnableGuestMagicLink = true
	})

	guest, appErr := th.App.CreateGuest(th.Context, &model.User{
		Email:    "magic-" + model.NewId() + "@example.com",
		Username: "magic" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, appErr)

	for _, enabled := range []bool{true, false} {
		t.Run("guest magic link"+flagName(enabled), func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
			token := model.NewToken(model.TokenTypeGuestMagicLink, model.MapToJSON(map[string]string{"email": guest.Email}))
			require.NoError(t, th.App.Srv().Store().Token().Save(token))

			req := httptest.NewRequest(http.MethodGet, "/login/one_time_link?t="+token.Token, nil)
			res := httptest.NewRecorder()
			th.Web.MainRouter.ServeHTTP(res, req)
			require.Equal(t, http.StatusFound, res.Code)

			assertSignInRecord(t, enabled, sessionFromCookie(t, th, res), model.SignInRecord{
				ProviderId:     model.SignInProviderMagicLink,
				CredentialType: model.SignInCredentialMagicLink,
				MfaMethod:      model.SignInMfaNone,
			})
		})
	}
}

func TestIntuneSignInRecord(t *testing.T) {
	fakeIntune := &mocks.IntuneInterface{}
	app.RegisterIntuneInterface(func(*app.App) einterfaces.IntuneInterface { return fakeIntune })
	t.Cleanup(func() { app.RegisterIntuneInterface(nil) })
	th := Setup(t).InitBasic(t)

	fakeIntune.On("IsConfigured").Return(true)
	fakeIntune.On("Login", mock.Anything, "entra-token").Return(th.BasicUser, nil)

	for _, enabled := range []bool{true, false} {
		t.Run("intune"+flagName(enabled), func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
			req := httptest.NewRequest(http.MethodPost, "/oauth/intune", strings.NewReader(`{"access_token":"entra-token"}`))
			res := httptest.NewRecorder()
			th.Web.MainRouter.ServeHTTP(res, req)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())

			assertSignInRecord(t, enabled, sessionFromCookie(t, th, res), model.SignInRecord{
				ProviderId:     model.SignInProviderIntune,
				CredentialType: model.SignInCredentialIntune,
				MfaMethod:      model.SignInMfaNone,
			})
		})
	}
}

type gitLabTestProvider struct{}

func (gitLabTestProvider) GetUserFromJSON(_ request.CTX, _ string, data io.Reader, _ *model.User, _ *model.SSOSettings) (*model.User, error) {
	var user model.User
	if err := json.NewDecoder(data).Decode(&user); err != nil {
		return nil, err
	}
	user.AuthService = model.ServiceGitlab
	user.AuthData = model.NewPointer(user.Email)
	return &user, nil
}

func (gitLabTestProvider) GetSSOSettings(_ request.CTX, config *model.Config, _ string) (*model.SSOSettings, error) {
	return &config.GitLabSettings, nil
}

func (gitLabTestProvider) GetUserFromIdToken(request.CTX, string, string) (*model.User, error) {
	return nil, nil
}

func (gitLabTestProvider) IsSameUser(_ request.CTX, dbUser, oauthUser *model.User) bool {
	return dbUser.AuthData != nil && oauthUser.AuthData != nil && *dbUser.AuthData == *oauthUser.AuthData
}

// setupGitLabSignIn points GitLab at a fake provider that signs in a new
// GitLab account, and returns that account and a function that completes a
// GitLab sign-in, for the desktop app when desktopToken is set.
func setupGitLabSignIn(t *testing.T, th *TestHelper) (*model.User, func(t *testing.T, desktopToken string) *httptest.ResponseRecorder) {
	t.Helper()
	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:    "gitlab-" + model.NewId() + "@example.com",
		Username: "gitlab" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, appErr)
	_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.ServiceGitlab, &user.Email, user.Email, true)
	require.NoError(t, err)

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"gitlab-token","token_type":"bearer"}`))
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"email": user.Email, "username": user.Username})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(provider.Close)

	previous := einterfaces.GetOAuthProvider(model.ServiceGitlab)
	einterfaces.RegisterOAuthProvider(model.ServiceGitlab, gitLabTestProvider{})
	t.Cleanup(func() { einterfaces.RegisterOAuthProvider(model.ServiceGitlab, previous) })

	providerURL, err := url.Parse(provider.URL)
	require.NoError(t, err)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Id = model.NewId()
		*cfg.GitLabSettings.Secret = model.NewId()
		*cfg.GitLabSettings.AuthEndpoint = provider.URL + "/authorize"
		*cfg.GitLabSettings.TokenEndpoint = provider.URL + "/token"
		*cfg.GitLabSettings.UserAPIEndpoint = provider.URL + "/user"
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = providerURL.Hostname()
	})

	return user, func(t *testing.T, desktopToken string) *httptest.ResponseRecorder {
		start := httptest.NewRecorder()
		loginURL, appErr := th.App.GetOAuthLoginEndpoint(th.Context, start, httptest.NewRequest(http.MethodGet, "/oauth/gitlab/login", nil),
			model.ServiceGitlab, model.OAuthActionLogin, "", "", false, desktopToken, "", "")
		require.Nil(t, appErr)
		parsed, err := url.Parse(loginURL)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/login/gitlab/complete?code=abc&state="+url.QueryEscape(parsed.Query().Get("state")), nil)
		for _, c := range start.Result().Cookies() {
			req.AddCookie(c)
		}
		res := httptest.NewRecorder()
		th.Web.MainRouter.ServeHTTP(res, req)
		return res
	}
}

func TestOAuthCompleteSignInRecord(t *testing.T) {
	th := Setup(t).InitBasic(t)
	_, complete := setupGitLabSignIn(t, th)
	want := model.SignInRecord{
		ProviderId:     model.SignInProviderGitLab,
		CredentialType: model.SignInCredentialSSO,
		MfaMethod:      model.SignInMfaNone,
	}

	for _, enabled := range []bool{true, false} {
		t.Run("gitlab"+flagName(enabled), func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
			assertSignInRecord(t, enabled, sessionFromCookie(t, th, complete(t, "")), want)
		})

		t.Run("gitlab to the desktop app"+flagName(enabled), func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
			rec := consumeDesktopTokenRecord(t, th, complete(t, "client-token"))
			if !enabled {
				assert.Nil(t, rec)
				return
			}
			require.NotNil(t, rec)
			assert.NotZero(t, rec.SignedInAt)
			got := *rec
			got.SignedInAt = 0
			assert.Equal(t, want, got)
		})
	}
}

func consumeDesktopTokenRecord(t *testing.T, th *TestHelper, res *httptest.ResponseRecorder) *model.SignInRecord {
	t.Helper()
	location, err := url.Parse(res.Header().Get("Location"))
	require.NoError(t, err)
	serverToken := location.Query().Get("server_token")
	require.NotEmpty(t, serverToken, "expected a desktop token redirect, got %d %s", res.Code, location)
	_, rec, err := th.App.Srv().Store().DesktopTokens().ConsumeToken(serverToken, 0)
	require.NoError(t, err)
	return rec
}

func TestCompleteSamlHandoffSignInRecord(t *testing.T) {
	// Feature flags come only from the environment.
	t.Setenv("MM_FEATUREFLAGS_MOBILESSOCODEEXCHANGE", "true")
	fakeSaml := registerFakeSamlInterface(t)
	th := Setup(t).InitBasic(t)

	const mfaContext = "http://schemas.microsoft.com/claims/multipleauthn"
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderSaml, &model.ProviderMfaMapping{AuthnContext: []string{mfaContext}}))
	assertion := &saml2.AssertionInfo{
		SessionIndex: "_idx",
		Assertions: []types.Assertion{{AuthnStatement: &types.AuthnStatement{
			AuthnContext: &types.AuthnContext{AuthnContextClassRef: &types.AuthnContextClassRef{Value: mfaContext}},
		}}},
	}
	want := model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaProvider, ProviderSessionId: "_idx"}

	desktop := func(t *testing.T) *model.SignInRecord {
		relayState := model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), map[string]string{
			"action":        model.OAuthActionLogin,
			"desktop_token": "client-token",
		})
		return consumeDesktopTokenRecord(t, th, postCompleteSaml(t, th, "dummy-encoded-xml", relayState))
	}
	codeExchange := func(t *testing.T) *model.SignInRecord {
		relayState := model.SignSamlRelayState(th.App.SamlRelayStateSigningKey(), map[string]string{
			"action":                model.OAuthActionMobile,
			"redirect_to":           "mmauth://callback",
			"state":                 "s",
			"code_challenge":        "challenge",
			"code_challenge_method": "S256",
		})
		res := postCompleteSaml(t, th, "dummy-encoded-xml", relayState)
		m := regexp.MustCompile(`login_code=([a-z0-9]+)`).FindStringSubmatch(res.Body.String())
		require.Len(t, m, 2, "expected a login code, got %d", res.Code)
		token, err := th.App.Srv().Store().Token().GetByToken(m[1])
		require.NoError(t, err)
		return app.DecodeHandoffSignInRecord(th.Context, model.MapFromJSON(strings.NewReader(token.Extra))[app.HandoffSignInRecordKey])
	}

	for _, enabled := range []bool{true, false} {
		for name, issue := range map[string]func(*testing.T) *model.SignInRecord{"desktop token": desktop, "mobile code exchange": codeExchange} {
			t.Run(name+flagName(enabled), func(t *testing.T) {
				th.App.Srv().Platform().SetMultiAuthPolicyEnabled(enabled)
				fakeSaml.On("DoLogin", mock.Anything, mock.Anything, mock.Anything).Return(th.BasicUser, assertion, false, nil).Once()
				before := model.GetMillis()

				rec := issue(t)
				if !enabled {
					assert.Nil(t, rec)
					return
				}
				require.NotNil(t, rec)
				assert.GreaterOrEqual(t, rec.SignedInAt, before)
				got := *rec
				got.SignedInAt = 0
				assert.Equal(t, want, got)
			})
		}
	}
}

type openIDTestProvider struct {
	gitLabTestProvider
	mu     sync.Mutex
	inputs []einterfaces.OAuthIDTokenInput
	result einterfaces.OAuthIDTokenResult
}

func (p *openIDTestProvider) GetUserFromJSON(rctx request.CTX, service string, data io.Reader, tokenUser *model.User, settings *model.SSOSettings) (*model.User, error) {
	user, err := p.gitLabTestProvider.GetUserFromJSON(rctx, service, data, tokenUser, settings)
	if user != nil {
		user.AuthService = model.ServiceOpenid
	}
	return user, err
}

func (p *openIDTestProvider) GetSSOSettings(_ request.CTX, config *model.Config, _ string) (*model.SSOSettings, error) {
	return &config.OpenIdSettings, nil
}

func (p *openIDTestProvider) CheckIDToken(_ request.CTX, in einterfaces.OAuthIDTokenInput) einterfaces.OAuthIDTokenResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.inputs = append(p.inputs, in)
	return p.result
}

func (p *openIDTestProvider) take(result einterfaces.OAuthIDTokenResult) []einterfaces.OAuthIDTokenInput {
	p.mu.Lock()
	defer p.mu.Unlock()
	inputs := p.inputs
	p.inputs = nil
	p.result = result
	return inputs
}

func TestOpenIDCompleteSignInRecord(t *testing.T) {
	th := Setup(t).InitBasic(t)

	user, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:    "openid-" + model.NewId() + "@example.com",
		Username: "openid" + model.NewId(),
		Password: model.NewTestPassword(),
	})
	require.Nil(t, appErr)
	_, err := th.App.Srv().Store().User().UpdateAuthData(user.Id, model.ServiceOpenid, &user.Email, user.Email, true)
	require.NoError(t, err)

	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"openid-token","token_type":"bearer","id_token":"the-id-token"}`))
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]string{"email": user.Email, "username": user.Username})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer idp.Close()

	provider := &openIDTestProvider{}
	previous := einterfaces.GetOAuthProvider(model.ServiceOpenid)
	einterfaces.RegisterOAuthProvider(model.ServiceOpenid, provider)
	t.Cleanup(func() { einterfaces.RegisterOAuthProvider(model.ServiceOpenid, previous) })

	idpURL, err := url.Parse(idp.URL)
	require.NoError(t, err)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.OpenIdSettings.Enable = true
		*cfg.OpenIdSettings.Id = model.NewId()
		*cfg.OpenIdSettings.Secret = model.NewId()
		*cfg.OpenIdSettings.Scope = "profile openid email"
		*cfg.OpenIdSettings.AuthEndpoint = idp.URL + "/authorize"
		*cfg.OpenIdSettings.TokenEndpoint = idp.URL + "/token"
		*cfg.OpenIdSettings.UserAPIEndpoint = idp.URL + "/user"
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = idpURL.Hostname()
	})
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderOpenId, &model.ProviderMfaMapping{Amr: []string{"mfa"}}))

	// signIn returns the nonce the authorization request carried.
	signIn := func(t *testing.T) (string, *httptest.ResponseRecorder) {
		start := httptest.NewRecorder()
		loginURL, appErr := th.App.GetOAuthLoginEndpoint(th.Context, start, httptest.NewRequest(http.MethodGet, "/oauth/openid/login", nil),
			model.ServiceOpenid, model.OAuthActionLogin, "", "", false, "", "", "")
		require.Nil(t, appErr)
		parsed, err := url.Parse(loginURL)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/login/openid/complete?code=abc&state="+url.QueryEscape(parsed.Query().Get("state")), nil)
		for _, c := range start.Result().Cookies() {
			req.AddCookie(c)
		}
		res := httptest.NewRecorder()
		th.Web.MainRouter.ServeHTTP(res, req)
		return parsed.Query().Get("nonce"), res
	}
	record := func(check, mfa string) model.SignInRecord {
		return model.SignInRecord{ProviderId: model.SignInProviderOpenId, CredentialType: model.SignInCredentialSSO, MfaMethod: mfa, IdTokenCheck: check}
	}

	testCases := []struct {
		name   string
		result einterfaces.OAuthIDTokenResult
		want   model.SignInRecord
	}{
		{"a verified token with mapped MFA", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckVerified, Amr: []string{"pwd", "mfa"}}, record(model.IdTokenCheckVerified, model.SignInMfaProvider)},
		{"a verified token without mapped MFA", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckVerified, Amr: []string{"pwd"}}, record(model.IdTokenCheckVerified, model.SignInMfaNone)},
		{"a failed token still signs in", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckFailed, Reason: "the token has expired", Amr: []string{"mfa"}}, record(model.IdTokenCheckFailed, model.SignInMfaNone)},
		{"an unverifiable token still signs in", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckUnverifiable, Reason: "no discovery endpoint is configured"}, record(model.IdTokenCheckUnverifiable, model.SignInMfaNone)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
			provider.take(tc.result)

			nonce, res := signIn(t)
			assertSignInRecord(t, true, sessionFromCookie(t, th, res), tc.want)

			require.NotEmpty(t, nonce)
			inputs := provider.take(einterfaces.OAuthIDTokenResult{})
			require.Len(t, inputs, 1)
			assert.Equal(t, model.ServiceOpenid, inputs[0].Service)
			assert.Equal(t, "the-id-token", inputs[0].IDToken)
			assert.Equal(t, nonce, inputs[0].Nonce)
		})
	}

	t.Run("failed and unverifiable tokens are counted", func(t *testing.T) {
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			stats, err := th.App.GetIdTokenCheckStats(model.SignInProviderOpenId)
			require.NoError(c, err)
			assert.Equal(c, int64(1), stats.Failed)
			assert.Equal(c, "the token has expired", stats.LastFailedReason)
			assert.Equal(c, int64(1), stats.Unverifiable)
			assert.Equal(c, "no discovery endpoint is configured", stats.LastUnverifiableReason)
		}, 10*time.Second, 50*time.Millisecond)
	})

	t.Run("the flag off sends no nonce and checks no token", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		provider.take(einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckVerified})

		nonce, res := signIn(t)
		assertSignInRecord(t, false, sessionFromCookie(t, th, res), model.SignInRecord{})
		assert.Empty(t, nonce, "no nonce is sent")
		assert.Empty(t, provider.take(einterfaces.OAuthIDTokenResult{}), "the ID token is not checked")
	})
}
