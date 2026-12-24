// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

type idTokenTestProvider struct {
	*mocks.OAuthProvider
	*mocks.OAuthIDTokenVerifier
}

func registerOpenIDProvider(t *testing.T, provider einterfaces.OAuthProvider) {
	previous := einterfaces.GetOAuthProvider(model.ServiceOpenid)
	einterfaces.RegisterOAuthProvider(model.ServiceOpenid, provider)
	t.Cleanup(func() { einterfaces.RegisterOAuthProvider(model.ServiceOpenid, previous) })
}

func TestOAuthSignInRecord(t *testing.T) {
	th := Setup(t)
	th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GitLabSettings.Enable = true
		*cfg.GitLabSettings.Scope = ""
		*cfg.GoogleSettings.Enable = true
		*cfg.GoogleSettings.Scope = "profile openid email"
		*cfg.OpenIdSettings.Enable = true
		*cfg.OpenIdSettings.Scope = "profile openid email"
	})
	require.NoError(t, th.App.SaveProviderMfaMapping(model.SignInProviderGoogle, &model.ProviderMfaMapping{Acr: []string{"phr"}}))

	verifier := &mocks.OAuthIDTokenVerifier{}
	registerOpenIDProvider(t, idTokenTestProvider{&mocks.OAuthProvider{}, verifier})
	auth := &OAuthAuthorization{IDToken: "id-token", Nonce: "nonce"}
	sso := func(service, check, mfa string) *model.SignInRecord {
		return &model.SignInRecord{ProviderId: service, CredentialType: model.SignInCredentialSSO, MfaMethod: mfa, IdTokenCheck: check}
	}

	t.Run("a plain OAuth 2.0 sign-in has no token to check", func(t *testing.T) {
		assert.Equal(t, sso(model.ServiceGitlab, "", model.SignInMfaNone), th.App.OAuthSignInRecord(th.Context, model.ServiceGitlab, &OAuthAuthorization{}))
	})

	t.Run("an OpenID Connect sign-in without a token is unverifiable", func(t *testing.T) {
		assert.Equal(t, sso(model.ServiceGoogle, model.IdTokenCheckUnverifiable, model.SignInMfaNone), th.App.OAuthSignInRecord(th.Context, model.ServiceGoogle, nil))
	})

	t.Run("an acr in the mapping counts as the provider's MFA", func(t *testing.T) {
		verifier.On("CheckIDToken", mock.Anything, einterfaces.OAuthIDTokenInput{
			Service: model.ServiceGoogle, IDToken: "id-token", Nonce: "nonce", Config: th.App.Config(),
		}).Return(einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckVerified, Acr: "phr"}).Once()
		assert.Equal(t, sso(model.ServiceGoogle, model.IdTokenCheckVerified, model.SignInMfaProvider), th.App.OAuthSignInRecord(th.Context, model.ServiceGoogle, auth))
	})

	t.Run("each provider has its own mapping", func(t *testing.T) {
		verifier.On("CheckIDToken", mock.Anything, mock.Anything).Return(einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckVerified, Acr: "phr"}).Once()
		assert.Equal(t, sso(model.ServiceOpenid, model.IdTokenCheckVerified, model.SignInMfaNone), th.App.OAuthSignInRecord(th.Context, model.ServiceOpenid, auth))
	})

	t.Run("a provider that cannot check tokens is unverifiable", func(t *testing.T) {
		registerOpenIDProvider(t, &mocks.OAuthProvider{})
		assert.Equal(t, sso(model.ServiceOpenid, model.IdTokenCheckUnverifiable, model.SignInMfaNone), th.App.OAuthSignInRecord(th.Context, model.ServiceOpenid, auth))
	})

	t.Run("with the flag off there is no record", func(t *testing.T) {
		th.App.Srv().Platform().SetMultiAuthPolicyEnabled(false)
		defer th.App.Srv().Platform().SetMultiAuthPolicyEnabled(true)
		assert.Nil(t, th.App.OAuthSignInRecord(th.Context, model.ServiceGoogle, auth))
	})

	verifier.AssertExpectations(t)
}

func TestIdTokenCheckStats(t *testing.T) {
	th := Setup(t)

	waitForStats := func(t *testing.T, provider string, want model.IdTokenCheckStats) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			stats, err := th.App.GetIdTokenCheckStats(provider)
			require.NoError(c, err)
			assert.Equal(c, want, *stats)
		}, 10*time.Second, 20*time.Millisecond)
	}

	t.Run("counts by provider", func(t *testing.T) {
		for i := range 20 {
			th.App.ch.idTokenChecks.count(th.App, "provider-a", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckFailed, Reason: "the token has expired"}, int64(100+i))
		}
		th.App.ch.idTokenChecks.count(th.App, "provider-a", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckUnverifiable, Reason: "no keys"}, 50)
		th.App.ch.idTokenChecks.count(th.App, "provider-b", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckUnverifiable, Reason: "no keys"}, 60)

		waitForStats(t, "provider-a", model.IdTokenCheckStats{
			Failed: 20, LastFailedAt: 119, LastFailedReason: "the token has expired",
			Unverifiable: 1, LastUnverifiableAt: 50, LastUnverifiableReason: "no keys",
		})
		waitForStats(t, "provider-b", model.IdTokenCheckStats{Unverifiable: 1, LastUnverifiableAt: 60, LastUnverifiableReason: "no keys"})
	})

	t.Run("an unreadable saved value starts over", func(t *testing.T) {
		require.NoError(t, th.App.Srv().Store().System().SaveOrUpdate(&model.System{Name: idTokenCheckStatsKeyPrefix + "provider-c", Value: "not json"}))
		_, err := th.App.GetIdTokenCheckStats("provider-c")
		require.Error(t, err)

		th.App.ch.idTokenChecks.count(th.App, "provider-c", einterfaces.OAuthIDTokenResult{Check: model.IdTokenCheckFailed, Reason: "r"}, 1)
		waitForStats(t, "provider-c", model.IdTokenCheckStats{Failed: 1, LastFailedAt: 1, LastFailedReason: "r"})
	})

	t.Run("a never-counted provider has no counts", func(t *testing.T) {
		stats, err := th.App.GetIdTokenCheckStats("provider-none")
		require.NoError(t, err)
		assert.Equal(t, model.IdTokenCheckStats{}, *stats)
	})
}

func TestIdTokenWarningThrottle(t *testing.T) {
	var checks idTokenChecks
	now := time.Now()
	assert.True(t, checks.allowWarning("openid:no keys", now))
	assert.False(t, checks.allowWarning("openid:no keys", now.Add(time.Minute)))
	assert.True(t, checks.allowWarning("gitlab:no keys", now.Add(time.Minute)))
	assert.True(t, checks.allowWarning("openid:no keys", now.Add(idTokenWarningInterval)))
}
