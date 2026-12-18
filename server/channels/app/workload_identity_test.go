// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build enterprise

package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/mattermost/enterprise/workload_identity"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/testlib/testissuer"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

func TestWorkloadIdentityAppEnforcement(t *testing.T) {
	th := app.SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = true
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "127.0.0.1 localhost"
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		*cfg.ServiceSettings.EnableUserAccessTokens = true
	}).InitBasic(t)

	issSrv, err := testissuer.New()
	require.NoError(t, err)
	defer issSrv.Close()

	rctx := th.Context
	ws := th.App.Srv().Store().WorkloadIdentity()
	require.NoError(t, th.App.WorkloadIdentity().EnsureDefaultPolicy(rctx))

	now := model.GetMillis()
	issuer := &model.WorkloadIssuer{
		ID:              model.NewId(),
		Name:            "Local Test Issuer",
		Template:        model.WorkloadIssuerTemplateGitHubActions,
		IssuerURL:       issSrv.IssuerURL(),
		KeySourceType:   model.WorkloadKeySourceDiscovery,
		AllowedAlgs:     []string{"RS256", "ES256"},
		DefaultAudience: "https://mm.example.com",
		Enabled:         true,
		CreatedBy:       th.SystemAdminUser.Id,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	require.NoError(t, ws.CreateIssuer(rctx, issuer))

	// Create a bot inline with UseWorkloadIdentity = true (no static PAT created).
	require.True(t, th.App.Config().FeatureFlags.IsWorkloadIdentitiesEnabled(), "feature flag must be enabled")
	bot, appErr := th.App.WorkloadIdentity().InlineCreateBot(rctx, th.SystemAdminUser.Id, "wi-app-bot", "WI App Bot", "test")
	require.Nil(t, appErr)
	assert.True(t, bot.UseWorkloadIdentity)
	reloadedBot, bErr := th.App.Srv().Store().Bot().Get(bot.UserId, true)
	require.NoError(t, bErr)
	require.True(t, reloadedBot.UseWorkloadIdentity, "reloaded bot must have UseWorkloadIdentity=true")

	// Static PAT creation on a UseWorkloadIdentity bot must be refused with 403.
	_, appErr = th.App.CreateUserAccessToken(rctx, &model.UserAccessToken{
		UserId:      bot.UserId,
		Description: "forbidden static token",
	})
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

	// Even a pre-existing static PAT saved directly to DB must be rejected with 401 when authenticating.
	roguePAT, err := th.App.Srv().Store().UserAccessToken().Save(&model.UserAccessToken{
		Token:       model.NewId(),
		UserId:      bot.UserId,
		Description: "pre-existing static",
	})
	require.NoError(t, err)
	_, appErr = th.App.GetSessionWithContext(rctx, roguePAT.Token)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)

	// Bind bot to a workload identity with 2 active owners.
	ident := &model.WorkloadIdentity{
		ID:        model.NewId(),
		Name:      "Deployer",
		Status:    model.WorkloadIdentityStatusActive,
		BotUserID: bot.UserId,
		CreatedBy: th.SystemAdminUser.Id,
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))
	require.NoError(t, ws.AddOwner(rctx, &model.WorkloadOwner{IdentityID: ident.ID, UserID: th.SystemAdminUser.Id, AddedAt: now}))
	require.NoError(t, ws.AddOwner(rctx, &model.WorkloadOwner{IdentityID: ident.ID, UserID: th.BasicUser.Id, AddedAt: now}))
	require.NoError(t, ws.CreateBinding(rctx, &model.WorkloadTargetBinding{
		ID:         model.NewId(),
		IdentityID: ident.ID,
		Kind:       model.TargetKindBotLogin,
		TargetRef:  bot.UserId,
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}))
	require.NoError(t, ws.CreateMethod(rctx, &model.WorkloadAuthMethod{
		ID:         model.NewId(),
		IdentityID: ident.ID,
		Type:       model.WorkloadAuthMethodOIDCFederation,
		Name:       "GitHub Main",
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
		OIDCConfig: &model.WorkloadOIDCMethodConfig{
			IssuerID:     issuer.ID,
			SubjectMatch: model.WorkloadSubjectMatchExact,
			SubjectValue: "repo:org/app:ref:refs/heads/main",
			Audience:     "https://mm.example.com",
		},
	}))

	// Exchange federated JWT for a bot token and verify session creation succeeds.
	jwt1, err := issSrv.MintToken(jwt.MapClaims{
		"sub": "repo:org/app:ref:refs/heads/main",
		"aud": "https://mm.example.com",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(5 * time.Minute).Unix(),
		"jti": "app-test-1",
	})
	require.NoError(t, err)

	exchResp, err := th.App.WorkloadIdentity().Exchange(rctx, einterfaces.WorkloadExchangeRequest{
		ClientID:         ident.ID,
		SubjectToken:     jwt1,
		SubjectTokenType: "urn:ietf:params:oauth:token-type:jwt",
		GrantType:        "urn:ietf:params:oauth:grant-type:token-exchange",
		RemoteAddress:    "127.0.0.1",
	})
	require.NoError(t, err)
	require.NotEmpty(t, exchResp.AccessToken)

	sess, appErr := th.App.GetSessionWithContext(rctx, exchResp.AccessToken)
	require.Nil(t, appErr)
	assert.Equal(t, bot.UserId, sess.UserId)

	// Inline webhook creation sets UseWorkloadIdentity = true and enforces Bearer JWT on /hooks/{id}.
	hook, appErr := th.App.WorkloadIdentity().InlineCreateWebhook(rctx, th.SystemAdminUser.Id, einterfaces.WorkloadIdentityWebhookOptions{
		ChannelID:   th.BasicChannel.Id,
		DisplayName: "WI Hook",
	})
	require.Nil(t, appErr)
	assert.True(t, hook.UseWorkloadIdentity)

	hookBinding := &model.WorkloadTargetBinding{
		ID:          model.NewId(),
		IdentityID:  ident.ID,
		Kind:        model.TargetKindIncomingWebhook,
		TargetRef:   hook.Id,
		DisplayName: hook.DisplayName,
		Enabled:     true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	require.NoError(t, ws.CreateBinding(rctx, hookBinding))

	// Unauthenticated request to managed webhook is refused with opaque 401.
	reqNoAuth := httptest.NewRequest(http.MethodPost, "/hooks/"+hook.Id, nil)
	managed, authErr := th.App.WorkloadIdentity().CheckIncomingWebhookAuth(rctx, hook.Id, reqNoAuth)
	assert.True(t, managed)
	require.NotNil(t, authErr)
	assert.Equal(t, http.StatusUnauthorized, authErr.StatusCode)

	// Authenticated request with valid federated JWT succeeds.
	hookJWT, err := issSrv.MintToken(jwt.MapClaims{
		"sub": "repo:org/app:ref:refs/heads/main",
		"aud": "https://mm.example.com",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(5 * time.Minute).Unix(),
		"jti": "hook-test-1",
	})
	require.NoError(t, err)
	reqAuth := httptest.NewRequest(http.MethodPost, "/hooks/"+hook.Id, nil)
	reqAuth.Header.Set("Authorization", "Bearer "+hookJWT)
	managed, authErr = th.App.WorkloadIdentity().CheckIncomingWebhookAuth(rctx, hook.Id, reqAuth)
	assert.True(t, managed)
	assert.Nil(t, authErr)

	// Adopt static PAT and verify Suspend revokes exchange token, adopted static PAT, and direct webhook JWT.
	adoptedPAT, err := th.App.Srv().Store().UserAccessToken().Save(&model.UserAccessToken{
		Token:       model.NewId(),
		UserId:      bot.UserId,
		Description: "adopted static",
		CreateAt:    now - 45*model.DayInMilliseconds,
	})
	require.NoError(t, err)
	staticMethod := &model.WorkloadAuthMethod{
		ID:         model.NewId(),
		IdentityID: ident.ID,
		Type:       model.WorkloadAuthMethodStaticToken,
		Name:       "Legacy PAT",
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
		StaticConfig: &model.WorkloadStaticTokenConfig{
			SourceKind: "bot_token",
			Reference:  bot.UserId,
			TokenID:    adoptedPAT.Id,
		},
	}
	require.NoError(t, ws.CreateMethod(rctx, staticMethod))

	// Verify static token age uses UserAccessTokens.CreateAt (45 days old).
	createdAt, _, _, err := th.App.WorkloadIdentity().EvaluateStaticTokenCompliance(rctx, ident, staticMethod, true)
	require.NoError(t, err)
	assert.Equal(t, adoptedPAT.CreateAt, createdAt)

	_, appErr = th.App.WorkloadIdentity().Suspend(rctx, ident.ID, true)
	require.Nil(t, appErr)

	// Exchange-issued token now rejected.
	_, appErr = th.App.GetSessionWithContext(rctx, exchResp.AccessToken)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)

	// Adopted static PAT is revoked.
	_, patErr := th.App.GetUserAccessToken(adoptedPAT.Id, false)
	require.NotNil(t, patErr)
	assert.Equal(t, http.StatusNotFound, patErr.StatusCode)

	// Resume and verify previously minted hookJWT is still refused due to TokensRevokedBefore.
	_, appErr = th.App.WorkloadIdentity().Resume(rctx, ident.ID, true)
	require.Nil(t, appErr)
	managed, authErr = th.App.WorkloadIdentity().CheckIncomingWebhookAuth(rctx, hook.Id, reqAuth)
	assert.True(t, managed)
	require.NotNil(t, authErr)
	assert.Equal(t, http.StatusUnauthorized, authErr.StatusCode)

	// Under a min_owners=2 policy, deactivating one of two owners immediately degrades the identity.
	require.NoError(t, ws.CreatePolicy(rctx, &model.WorkloadPolicy{
		ID:                 model.NewId(),
		Name:               "Two Owners Required",
		Position:           1,
		Mode:               model.WorkloadPolicyModeEnforce,
		AppliesTo:          model.WorkloadPolicySelector{All: true},
		AllowedMethodTypes: []model.WorkloadAuthMethodType{model.WorkloadAuthMethodOIDCFederation, model.WorkloadAuthMethodStaticToken},
		AllowedTargetKinds: []model.TargetKind{model.TargetKindBotLogin, model.TargetKindIncomingWebhook},
		TokenRules:         model.WorkloadTokenRules{DefaultLifetimeSecs: 900, MaxLifetimeSecs: 3600},
		OwnerRules:         model.WorkloadOwnerRules{MinOwners: 2, GracePeriodDays: 14},
	}))
	_, appErr = th.App.UpdateActive(rctx, th.BasicUser, false)
	require.Nil(t, appErr)
	afterDeact, err := ws.GetIdentity(rctx, ident.ID)
	require.NoError(t, err)
	assert.Equal(t, model.WorkloadIdentityStatusDegraded, afterDeact.Status)
}

func TestWorkloadIdentitySessionCIDRAndInvalidation(t *testing.T) {
	th := app.SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = true
		*cfg.ServiceSettings.EnableUserAccessTokens = true
	}).InitBasic(t)

	rctx := th.Context
	ws := th.App.Srv().Store().WorkloadIdentity()
	require.NoError(t, th.App.WorkloadIdentity().EnsureDefaultPolicy(rctx))

	bot, appErr := th.App.WorkloadIdentity().InlineCreateBot(rctx, th.SystemAdminUser.Id, "cidrbot", "CIDR Bot", "")
	require.Nil(t, appErr)

	now := model.GetMillis()
	ident := &model.WorkloadIdentity{
		ID:        model.NewId(),
		Name:      "CIDR Guarded Bot",
		Status:    model.WorkloadIdentityStatusActive,
		BotUserID: bot.UserId,
		CreatedBy: th.SystemAdminUser.Id,
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))
	require.NoError(t, ws.AddOwner(rctx, &model.WorkloadOwner{
		IdentityID: ident.ID,
		UserID:     th.SystemAdminUser.Id,
		AddedBy:    th.SystemAdminUser.Id,
		AddedAt:    now,
	}))

	pat, err := th.App.Srv().Store().UserAccessToken().Save(&model.UserAccessToken{
		Token:       model.NewId(),
		UserId:      bot.UserId,
		Description: "governed pat",
		CreateAt:    now,
	})
	require.NoError(t, err)
	method := &model.WorkloadAuthMethod{
		ID:         model.NewId(),
		IdentityID: ident.ID,
		Type:       model.WorkloadAuthMethodStaticToken,
		Name:       "Governed PAT",
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
		StaticConfig: &model.WorkloadStaticTokenConfig{
			SourceKind: "bot_token",
			Reference:  bot.UserId,
			TokenID:    pat.Id,
		},
	}
	require.NoError(t, ws.CreateMethod(rctx, method))

	// Policy restricts calls to 10.0.0.0/8.
	require.NoError(t, ws.CreatePolicy(rctx, &model.WorkloadPolicy{
		ID:                 model.NewId(),
		Name:               "CIDR Policy",
		Position:           1,
		Mode:               model.WorkloadPolicyModeEnforce,
		AppliesTo:          model.WorkloadPolicySelector{All: true},
		AllowedMethodTypes: []model.WorkloadAuthMethodType{model.WorkloadAuthMethodOIDCFederation, model.WorkloadAuthMethodStaticToken},
		AllowedTargetKinds: []model.TargetKind{model.TargetKindBotLogin, model.TargetKindIncomingWebhook},
		AllowedCIDRs:       []string{"10.0.0.0/8"},
		TokenRules:         model.WorkloadTokenRules{DefaultLifetimeSecs: 900, MaxLifetimeSecs: 3600},
		OwnerRules:         model.WorkloadOwnerRules{MinOwners: 1},
	}))

	// Allowed IP creates & caches a session carrying workload_identity_id and workload_method_id.
	allowedCtx := rctx.WithIPAddress("10.1.2.3")
	sess, appErr := th.App.GetSessionWithContext(allowedCtx, pat.Token)
	require.Nil(t, appErr)
	assert.Equal(t, ident.ID, sess.Props["workload_identity_id"])
	assert.Equal(t, method.ID, sess.Props["workload_method_id"])

	// Cached session is still rejected live when a subsequent request arrives from outside AllowedCIDRs.
	blockedCtx := rctx.WithIPAddress("203.0.113.5")
	_, appErr = th.App.GetSessionWithContext(blockedCtx, pat.Token)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)

	// Disabling the static_token method and invalidating bot sessions immediately blocks even the allowed IP.
	method.Enabled = false
	require.NoError(t, ws.UpdateMethod(rctx, method))
	th.App.WorkloadIdentity().InvalidateBotSessions(rctx, ident.ID)
	_, appErr = th.App.GetSessionWithContext(allowedCtx, pat.Token)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
}

func TestWorkloadIdentityReviewRegressions(t *testing.T) {
	th := app.SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.WorkloadIdentities = true
		*cfg.ServiceSettings.EnableUserAccessTokens = true
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
	}).InitBasic(t)

	rctx := th.Context
	ws := th.App.Srv().Store().WorkloadIdentity()
	now := model.GetMillis()

	// 1. SetIncomingWebhookWorkloadIdentity persists UseWorkloadIdentity (not overwritten by UpdateIncomingWebhook).
	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.SystemAdminUser.Id, th.BasicChannel, &model.IncomingWebhook{
		ChannelId:   th.BasicChannel.Id,
		DisplayName: "Toggle Hook",
	})
	require.Nil(t, appErr)
	assert.False(t, hook.UseWorkloadIdentity)

	updatedHook, appErr := th.App.SetIncomingWebhookWorkloadIdentity(hook, true)
	require.Nil(t, appErr)
	assert.True(t, updatedHook.UseWorkloadIdentity)
	reloadedHook, appErr := th.App.GetIncomingWebhook(hook.Id)
	require.Nil(t, appErr)
	assert.True(t, reloadedHook.UseWorkloadIdentity)

	// 2. Admin suspension cannot be resumed by a non-admin owner.
	bot, appErr := th.App.CreateBot(rctx, &model.Bot{
		Username:            "dualmodebot" + model.NewId()[:6],
		DisplayName:         "Dual Mode Bot",
		OwnerId:             th.SystemAdminUser.Id,
		UseWorkloadIdentity: false,
	})
	require.Nil(t, appErr)
	ident := &model.WorkloadIdentity{
		ID:        model.NewId(),
		Name:      "Dual Mode Identity",
		Status:    model.WorkloadIdentityStatusActive,
		BotUserID: bot.UserId,
		CreatedBy: th.SystemAdminUser.Id,
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))
	require.NoError(t, ws.AddOwner(rctx, &model.WorkloadOwner{
		IdentityID: ident.ID,
		UserID:     th.SystemAdminUser.Id,
		AddedBy:    th.SystemAdminUser.Id,
		AddedAt:    now,
	}))

	_, appErr = th.App.WorkloadIdentity().Suspend(rctx, ident.ID, true)
	require.Nil(t, appErr)

	_, appErr = th.App.WorkloadIdentity().Resume(rctx, ident.ID, false)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

	// 3. Dual-mode bot static PAT is refused while its linked identity is suspended.
	pat, err := th.App.Srv().Store().UserAccessToken().Save(&model.UserAccessToken{
		Token:       model.NewId(),
		UserId:      bot.UserId,
		Description: "dual mode pat",
		CreateAt:    now,
	})
	require.NoError(t, err)
	_, appErr = th.App.GetSessionWithContext(rctx.WithIPAddress("127.0.0.1"), pat.Token)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)

	// Admin can resume, and then setting ExpiresAt in the past blocks cached sessions.
	_, appErr = th.App.WorkloadIdentity().Resume(rctx, ident.ID, true)
	require.Nil(t, appErr)
	sess, appErr := th.App.GetSessionWithContext(rctx.WithIPAddress("127.0.0.1"), pat.Token)
	require.Nil(t, appErr)
	assert.Equal(t, ident.ID, sess.Props[model.SessionPropWorkloadIdentityId])

	ident.ExpiresAt = now - 1000
	require.NoError(t, ws.UpdateIdentity(rctx, ident))
	th.App.WorkloadIdentity().InvalidateSessionPolicyCache(ident.ID)
	_, appErr = th.App.GetSessionWithContext(rctx.WithIPAddress("127.0.0.1"), pat.Token)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusUnauthorized, appErr.StatusCode)
}
