// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestWorkloadIdentityStore(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("Issuers", func(t *testing.T) { testWIIssuers(t, rctx, ss) })
	t.Run("IdentitiesOwnersMethodsBindings", func(t *testing.T) { testWIIdentitiesAndBindings(t, rctx, ss) })
	t.Run("PoliciesAndDefault", func(t *testing.T) { testWIPolicies(t, rctx, ss) })
	t.Run("TokensActivityReplay", func(t *testing.T) { testWITokensActivityReplay(t, rctx, ss) })
	t.Run("TargetedUpdatesAndActivityRetention", func(t *testing.T) { testWITargetedUpdatesAndActivityRetention(t, rctx, ss) })
	t.Run("WorkloadTokenExcludedFromExpiringNotify", func(t *testing.T) { testWIExpiringTokenExclusion(t, rctx, ss) })
}

func testWIIssuers(t *testing.T, rctx request.CTX, ss store.Store) {
	ws := ss.WorkloadIdentity()
	now := model.GetMillis()

	iss := &model.WorkloadIssuer{
		ID:              model.NewId(),
		Name:            "GitHub Actions",
		Template:        model.WorkloadIssuerTemplateGitHubActions,
		IssuerURL:       "https://token.actions.githubusercontent.com",
		KeySourceType:   model.WorkloadKeySourceDiscovery,
		AllowedAlgs:     []string{"RS256", "ES256"},
		DefaultAudience: "https://mm.example.com",
		Enabled:         true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	require.NoError(t, ws.CreateIssuer(rctx, iss))

	got, err := ws.GetIssuerByURL(rctx, iss.IssuerURL)
	require.NoError(t, err)
	assert.Equal(t, iss.ID, got.ID)
	assert.Equal(t, []string{"RS256", "ES256"}, got.AllowedAlgs)

	iss.Name = "GitHub Actions Updated"
	require.NoError(t, ws.UpdateIssuer(rctx, iss))

	list, err := ws.ListIssuers(rctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "GitHub Actions Updated", list[0].Name)

	require.NoError(t, ws.DeleteIssuer(rctx, iss.ID))
	_, err = ws.GetIssuer(rctx, iss.ID)
	assert.Error(t, err)
}

func testWIIdentitiesAndBindings(t *testing.T, rctx request.CTX, ss store.Store) {
	ws := ss.WorkloadIdentity()
	now := model.GetMillis()

	iss := &model.WorkloadIssuer{
		ID:            model.NewId(),
		Name:          "Test Issuer",
		Template:      model.WorkloadIssuerTemplateGenericOIDC,
		IssuerURL:     "https://issuer.example.com/" + model.NewId(),
		KeySourceType: model.WorkloadKeySourceDiscovery,
		Enabled:       true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	require.NoError(t, ws.CreateIssuer(rctx, iss))

	ident := &model.WorkloadIdentity{
		ID:        model.NewId(),
		Name:      "Deployer",
		Status:    model.WorkloadIdentityStatusActive,
		BotUserID: model.NewId(),
		Labels:    []string{"env:prod"},
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))

	byBot, err := ws.GetIdentityByBotUserID(rctx, ident.BotUserID)
	require.NoError(t, err)
	assert.Equal(t, ident.ID, byBot.ID)

	ownerID := model.NewId()
	require.NoError(t, ws.AddOwner(rctx, &model.WorkloadOwner{IdentityID: ident.ID, UserID: ownerID, AddedAt: now}))
	owners, err := ws.ListOwners(rctx, ident.ID)
	require.NoError(t, err)
	require.Len(t, owners, 1)

	meth := &model.WorkloadAuthMethod{
		ID:         model.NewId(),
		IdentityID: ident.ID,
		Type:       model.WorkloadAuthMethodOIDCFederation,
		Name:       "OIDC",
		Enabled:    true,
		CreatedAt:  now,
		UpdatedAt:  now,
		OIDCConfig: &model.WorkloadOIDCMethodConfig{
			IssuerID:     iss.ID,
			SubjectMatch: model.WorkloadSubjectMatchExact,
			SubjectValue: "repo:org/app:ref:refs/heads/main",
			Audience:     "https://mm.example.com",
		},
	}
	require.NoError(t, ws.CreateMethod(rctx, meth))
	require.NoError(t, ws.RecordMethodUse(rctx, meth.ID, now+1000, "10.0.0.1"))
	gotMeth, err := ws.GetMethod(rctx, meth.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), gotMeth.UseCount)
	assert.Equal(t, "10.0.0.1", gotMeth.LastAddress)

	binding := &model.WorkloadTargetBinding{
		ID:          model.NewId(),
		IdentityID:  ident.ID,
		Kind:        model.TargetKindIncomingWebhook,
		TargetRef:   "hook1234567890abcdef",
		DisplayName: "Deploy alerts",
		Enabled:     true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	require.NoError(t, ws.CreateBinding(rctx, binding))
	byRef, err := ws.GetBindingByTargetRef(rctx, model.TargetKindIncomingWebhook, binding.TargetRef)
	require.NoError(t, err)
	assert.Equal(t, binding.ID, byRef.ID)

	binding.TargetRef = "hookrotated987654321"
	require.NoError(t, ws.UpdateBinding(rctx, binding))
	byNewRef, err := ws.GetBindingByTargetRef(rctx, model.TargetKindIncomingWebhook, "hookrotated987654321")
	require.NoError(t, err)
	assert.Equal(t, binding.ID, byNewRef.ID)

	require.NoError(t, ws.DeleteIdentity(rctx, ident.ID))
	require.NoError(t, ws.DeleteIssuer(rctx, iss.ID))
}

func testWIPolicies(t *testing.T, rctx request.CTX, ss store.Store) {
	ws := ss.WorkloadIdentity()
	require.NoError(t, ws.EnsureDefaultPolicy(rctx))

	pols, err := ws.ListPolicies(rctx)
	require.NoError(t, err)
	require.NotEmpty(t, pols)

	custom := &model.WorkloadPolicy{
		ID:         model.NewId(),
		Name:       "Strict CI",
		Position:   10,
		Mode:       model.WorkloadPolicyModeReportOnly,
		AppliesTo:  model.WorkloadPolicySelector{Labels: []string{"env:ci"}},
		TokenRules: model.WorkloadTokenRules{DefaultLifetimeSecs: 300, MaxLifetimeSecs: 600, RequireSingleUseWebhookTokens: true},
		OwnerRules: model.WorkloadOwnerRules{MinOwners: 2, GracePeriodDays: 7},
	}
	require.NoError(t, ws.CreatePolicy(rctx, custom))
	got, err := ws.GetPolicy(rctx, custom.ID)
	require.NoError(t, err)
	assert.True(t, got.TokenRules.RequireSingleUseWebhookTokens)

	require.NoError(t, ws.DeletePolicy(rctx, custom.ID))
}

func testWITokensActivityReplay(t *testing.T, rctx request.CTX, ss store.Store) {
	ws := ss.WorkloadIdentity()
	now := model.GetMillis()

	ident := &model.WorkloadIdentity{
		ID:        model.NewId(),
		Name:      "Worker",
		Status:    model.WorkloadIdentityStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))

	tok := &model.WorkloadIssuedToken{
		ID:              model.NewId(),
		IdentityID:      ident.ID,
		ExternalTokenID: model.NewId(),
		BotUserID:       model.NewId(),
		IssuedAt:        now,
		ExpiresAt:       now + 60_000,
	}
	require.NoError(t, ws.CreateIssuedToken(rctx, tok))
	active, err := ws.ListActiveTokensByIdentity(rctx, ident.ID, now)
	require.NoError(t, err)
	require.Len(t, active, 1)

	require.NoError(t, ws.MarkAllIdentityTokensRevoked(rctx, ident.ID, now+1000))
	active, err = ws.ListActiveTokensByIdentity(rctx, ident.ID, now+1000)
	require.NoError(t, err)
	assert.Empty(t, active)

	ev := &model.WorkloadActivityEvent{
		ID:               model.NewId(),
		Timestamp:        now,
		IdentityID:       ident.ID,
		TargetKind:       model.TargetKindIncomingWebhook,
		TargetRef:        "abcd…wxyz",
		Result:           model.WorkloadActivityResultAllowed,
		PolicyID:         "default-workload-policy",
		ReportOnlyResult: "would_refuse",
		ReportOnlyReason: "test",
		Count:            1,
	}
	require.NoError(t, ws.RecordActivityGrouped(rctx, ev, int64(10*time.Minute/time.Millisecond)))
	ev2 := *ev
	ev2.ID = model.NewId()
	ev2.Timestamp = now + 1000
	require.NoError(t, ws.RecordActivityGrouped(rctx, &ev2, int64(10*time.Minute/time.Millisecond)))

	events, err := ws.ListActivity(rctx, model.WorkloadActivityFilter{IdentityID: ident.ID, ReportOnly: true})
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, int64(2), events[0].Count)

	counts, err := ws.CountReportOnlyRefusalsByPolicy(rctx, now-1000)
	require.NoError(t, err)
	assert.Equal(t, int64(2), counts["default-workload-policy"])

	// Replay JTI atomic claim & expiry reclaim.
	issID := model.NewId()
	claimed, err := ws.ClaimReplayJTI(rctx, issID, "jti-1", now, now+60_000)
	require.NoError(t, err)
	assert.True(t, claimed)

	claimed, err = ws.ClaimReplayJTI(rctx, issID, "jti-1", now+1000, now+60_000)
	require.NoError(t, err)
	assert.False(t, claimed)

	// Once expired, same jti can be reclaimed or deleted.
	claimed, err = ws.ClaimReplayJTI(rctx, issID, "jti-1", now+120_000, now+180_000)
	require.NoError(t, err)
	assert.True(t, claimed)

	deleted, err := ws.DeleteExpiredReplayJTIs(rctx, now+200_000)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, deleted, int64(1))
}

func testWIExpiringTokenExclusion(t *testing.T, rctx request.CTX, ss store.Store) {
	now := model.GetMillis()

	owner := &model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}
	owner, err := ss.User().Save(rctx, owner)
	require.NoError(t, err)

	botUser := &model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}
	botUser, err = ss.User().Save(rctx, botUser)
	require.NoError(t, err)

	_, err = ss.Bot().Save(&model.Bot{
		UserId:              botUser.Id,
		Username:            botUser.Username,
		OwnerId:             owner.Id,
		UseWorkloadIdentity: true,
	})
	require.NoError(t, err)

	gotBot, err := ss.Bot().Get(botUser.Id, false)
	require.NoError(t, err)
	assert.True(t, gotBot.UseWorkloadIdentity)

	// Save one regular bot PAT and one workload-issued bot PAT expiring within 1 day.
	staticTok, err := ss.UserAccessToken().Save(&model.UserAccessToken{
		Token:       model.NewId(),
		UserId:      botUser.Id,
		Description: "static",
		ExpiresAt:   now + 12*int64(time.Hour/time.Millisecond),
	})
	require.NoError(t, err)
	assert.NotZero(t, staticTok.CreateAt)

	wiTok, err := ss.UserAccessToken().Save(&model.UserAccessToken{
		Token:              model.NewId(),
		UserId:             botUser.Id,
		Description:        "workload",
		ExpiresAt:          now + 12*int64(time.Hour/time.Millisecond),
		WorkloadIdentityId: model.NewId(),
	})
	require.NoError(t, err)
	assert.NotEmpty(t, wiTok.WorkloadIdentityId)

	expiring, err := ss.UserAccessToken().GetExpiringTokens(now, []int{1, 3, 7}, 50, true)
	require.NoError(t, err)

	ids := make([]string, 0, len(expiring))
	for _, tok := range expiring {
		ids = append(ids, tok.Id)
	}
	assert.Contains(t, ids, staticTok.Id)
	assert.NotContains(t, ids, wiTok.Id)
}

func testWITargetedUpdatesAndActivityRetention(t *testing.T, rctx request.CTX, ss store.Store) {
	ws := ss.WorkloadIdentity()
	now := model.GetMillis()

	ident := &model.WorkloadIdentity{
		ID:               model.NewId(),
		Name:             "Targeted Update Identity",
		Status:           model.WorkloadIdentityStatusSuspended,
		StatusReason:     "Admin suspended",
		SuspendedByAdmin: true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	require.NoError(t, ws.CreateIdentity(rctx, ident))

	// RecordIdentityAuthenticated must not overwrite status or suspended_by_admin.
	require.NoError(t, ws.RecordIdentityAuthenticated(rctx, ident.ID, now+5000))
	got, err := ws.GetIdentity(rctx, ident.ID)
	require.NoError(t, err)
	assert.Equal(t, now+5000, got.LastAuthenticated)
	assert.Equal(t, model.WorkloadIdentityStatusSuspended, got.Status)
	assert.True(t, got.SuspendedByAdmin)

	// UpdateIdentityStatus and UpdateIdentityRevokedBefore update only their targeted columns.
	require.NoError(t, ws.UpdateIdentityStatus(rctx, ident.ID, model.WorkloadIdentityStatusDegraded, "Owner lost", now+6000, now+6000))
	require.NoError(t, ws.UpdateIdentityRevokedBefore(rctx, ident.ID, now+7000, now+7000))
	got, err = ws.GetIdentity(rctx, ident.ID)
	require.NoError(t, err)
	assert.Equal(t, model.WorkloadIdentityStatusDegraded, got.Status)
	assert.Equal(t, now+7000, got.TokensRevokedBefore)

	// RecordActivityGrouped increments count atomically; negative offset does not error; DeleteExpiredActivity prunes old rows.
	ev := &model.WorkloadActivityEvent{
		ID:         model.NewId(),
		Timestamp:  now - 10_000,
		IdentityID: ident.ID,
		TargetKind: model.TargetKindIncomingWebhook,
		TargetRef:  "hook-1",
		Result:     model.WorkloadActivityResultAllowed,
		Count:      1,
	}
	require.NoError(t, ws.RecordActivityGrouped(rctx, ev, 60_000))
	ev2 := *ev
	ev2.ID = model.NewId()
	ev2.Timestamp = now - 5_000
	require.NoError(t, ws.RecordActivityGrouped(rctx, &ev2, 60_000))

	listed, err := ws.ListActivity(rctx, model.WorkloadActivityFilter{IdentityID: ident.ID, Offset: -5, Limit: 10})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, int64(2), listed[0].Count)

	deleted, err := ws.DeleteExpiredActivity(rctx, now-1_000)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, deleted, int64(1))
}
