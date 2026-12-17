// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/testissuer"
)

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

type memStore struct {
	issuers    map[string]*model.WorkloadIssuer
	identities map[string]*model.WorkloadIdentity
	methods    map[string]*model.WorkloadAuthMethod
	bindings   map[string]*model.WorkloadTargetBinding
	policies   []*model.WorkloadPolicy
	tokens     []*model.WorkloadIssuedToken
	events     []*model.WorkloadActivityEvent
	claimed    map[string]bool
	owners     int
	revoked    []string
	revokedBot []string
}

func newMemStore() *memStore {
	return &memStore{
		issuers:    make(map[string]*model.WorkloadIssuer),
		identities: make(map[string]*model.WorkloadIdentity),
		methods:    make(map[string]*model.WorkloadAuthMethod),
		bindings:   make(map[string]*model.WorkloadTargetBinding),
		claimed:    make(map[string]bool),
		owners:     2,
	}
}

func (m *memStore) GetIssuerByURL(_ context.Context, issuerURL string) (*model.WorkloadIssuer, error) {
	for _, iss := range m.issuers {
		if iss.IssuerURL == issuerURL {
			return iss, nil
		}
	}
	return nil, errors.New("not found")
}

func (m *memStore) GetIdentity(_ context.Context, id string) (*model.WorkloadIdentity, error) {
	ident, ok := m.identities[id]
	if !ok {
		return nil, errors.New("not found")
	}
	cp := *ident
	return &cp, nil
}

func (m *memStore) ListIdentities(_ context.Context) ([]*model.WorkloadIdentity, error) {
	out := make([]*model.WorkloadIdentity, 0, len(m.identities))
	for _, ident := range m.identities {
		cp := *ident
		out = append(out, &cp)
	}
	return out, nil
}

func (m *memStore) UpdateIdentity(_ context.Context, identity *model.WorkloadIdentity) error {
	cp := *identity
	m.identities[identity.ID] = &cp
	return nil
}

func (m *memStore) GetMethodByClientID(_ context.Context, clientID string) (*model.WorkloadAuthMethod, error) {
	for _, method := range m.methods {
		if method.ClientCredentialsConfig != nil && method.ClientCredentialsConfig.ClientID == clientID {
			return method, nil
		}
	}
	return nil, errors.New("not found")
}

func (m *memStore) ListMethodsByIdentity(_ context.Context, identityID string) ([]*model.WorkloadAuthMethod, error) {
	var out []*model.WorkloadAuthMethod
	for _, meth := range m.methods {
		if meth.IdentityID == identityID {
			out = append(out, meth)
		}
	}
	return out, nil
}

func (m *memStore) UpdateMethod(_ context.Context, method *model.WorkloadAuthMethod) error {
	m.methods[method.ID] = method
	return nil
}

func (m *memStore) RecordMethodUse(_ context.Context, id string, usedAt int64, address string) error {
	if meth, ok := m.methods[id]; ok {
		meth.LastUsedAt = usedAt
		meth.LastAddress = address
		meth.UseCount++
	}
	return nil
}

func (m *memStore) RecordMethodError(_ context.Context, id string, errMsg string) error {
	if meth, ok := m.methods[id]; ok {
		meth.LastError = errMsg
	}
	return nil
}

func (m *memStore) GetBinding(_ context.Context, id string) (*model.WorkloadTargetBinding, error) {
	b, ok := m.bindings[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return b, nil
}

func (m *memStore) ListBindingsByIdentity(_ context.Context, identityID string) ([]*model.WorkloadTargetBinding, error) {
	var out []*model.WorkloadTargetBinding
	for _, b := range m.bindings {
		if b.IdentityID == identityID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (m *memStore) ListPolicies(_ context.Context) ([]*model.WorkloadPolicy, error) {
	return m.policies, nil
}

func (m *memStore) CreateIssuedToken(_ context.Context, tok *model.WorkloadIssuedToken) error {
	m.tokens = append(m.tokens, tok)
	return nil
}

func (m *memStore) ListActiveTokensByIdentity(_ context.Context, identityID string, nowMillis int64) ([]*model.WorkloadIssuedToken, error) {
	var out []*model.WorkloadIssuedToken
	for _, t := range m.tokens {
		if t.IdentityID == identityID && t.RevokedAt == 0 && t.ExpiresAt > nowMillis {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memStore) MarkAllIdentityTokensRevoked(_ context.Context, identityID string, revokedAt int64) error {
	for _, t := range m.tokens {
		if t.IdentityID == identityID && t.RevokedAt == 0 {
			t.RevokedAt = revokedAt
		}
	}
	return nil
}

func (m *memStore) RecordActivity(_ context.Context, event *model.WorkloadActivityEvent) error {
	m.events = append(m.events, event)
	return nil
}

func (m *memStore) RecordActivityGrouped(_ context.Context, event *model.WorkloadActivityEvent, _ time.Duration) error {
	m.events = append(m.events, event)
	return nil
}

func (m *memStore) Claim(_ context.Context, issuerID, tokenID string, _ time.Duration) (bool, error) {
	key := issuerID + ":" + tokenID
	if m.claimed[key] {
		return false, nil
	}
	m.claimed[key] = true
	return true, nil
}

func (m *memStore) ActiveOwners(_ context.Context, _ string) (int, []string, error) {
	return m.owners, nil, nil
}

func (m *memStore) IssueBotToken(_ context.Context, _, _, _ string, _ int64) (*IssuedBotCredential, error) {
	id := model.NewId()
	return &IssuedBotCredential{TokenID: id, Token: "pat-" + id}, nil
}

func (m *memStore) RevokeBotToken(_ context.Context, tokenID string) error {
	m.revoked = append(m.revoked, tokenID)
	return nil
}

func (m *memStore) RevokeBotSessions(_ context.Context, botUserID string) error {
	m.revokedBot = append(m.revokedBot, botUserID)
	return nil
}

func TestExchangePresentAndRevoke(t *testing.T) {
	srv, err := testissuer.New()
	require.NoError(t, err)
	defer srv.Close()

	clk := &fakeClock{now: time.Now().Truncate(time.Second)}
	st := newMemStore()

	st.issuers["iss1"] = &model.WorkloadIssuer{
		ID:              "iss1",
		Name:            "Test",
		Template:        model.WorkloadIssuerTemplateGitHubActions,
		IssuerURL:       srv.IssuerURL(),
		KeySourceType:   model.WorkloadKeySourceDiscovery,
		DefaultAudience: "https://mm.example.com",
		Enabled:         true,
	}
	st.identities["id1"] = &model.WorkloadIdentity{
		ID:        "id1",
		Name:      "Deployer",
		Status:    model.WorkloadIdentityStatusActive,
		BotUserID: "bot1",
	}
	st.methods["m1"] = &model.WorkloadAuthMethod{
		ID:         "m1",
		IdentityID: "id1",
		Type:       model.WorkloadAuthMethodOIDCFederation,
		Name:       "GitHub Prod",
		Enabled:    true,
		OIDCConfig: &model.WorkloadOIDCMethodConfig{
			IssuerID:     "iss1",
			SubjectMatch: model.WorkloadSubjectMatchExact,
			SubjectValue: "repo:org/app:environment:prod",
			Audience:     "https://mm.example.com",
			PinClaims:    []string{"repository_id"},
		},
	}
	st.methods["mstatic"] = &model.WorkloadAuthMethod{
		ID:         "mstatic",
		IdentityID: "id1",
		Type:       model.WorkloadAuthMethodStaticToken,
		Name:       "Adopted PAT",
		Enabled:    true,
		StaticConfig: &model.WorkloadStaticTokenConfig{
			SourceKind: "bot_token",
			Reference:  "bot1",
			TokenID:    "static-pat-1",
		},
	}
	st.bindings["b-bot"] = &model.WorkloadTargetBinding{
		ID:         "b-bot",
		IdentityID: "id1",
		Kind:       model.TargetKindBotLogin,
		TargetRef:  "bot1",
		Enabled:    true,
	}
	st.bindings["b-hook"] = &model.WorkloadTargetBinding{
		ID:         "b-hook",
		IdentityID: "id1",
		Kind:       model.TargetKindIncomingWebhook,
		TargetRef:  "hook1234567890abcdef",
		Enabled:    true,
	}
	st.policies = []*model.WorkloadPolicy{
		{
			ID:        "default",
			Name:      "Default",
			Position:  1000,
			Mode:      model.WorkloadPolicyModeEnforce,
			BuiltIn:   true,
			AppliesTo: model.WorkloadPolicySelector{All: true},
			TokenRules: model.WorkloadTokenRules{
				DefaultLifetimeSecs: 900,
				MaxLifetimeSecs:     3600,
			},
			OwnerRules: model.WorkloadOwnerRules{
				MinOwners:       2,
				GracePeriodDays: 14,
			},
		},
	}

	svc := NewService(Config{
		Issuers:     st,
		Identities:  st,
		Methods:     st,
		Bindings:    st,
		Tokens:      st,
		Activity:    st,
		Replay:      st,
		Policies:    st,
		Owners:      st,
		Verifier:    oidc.NewVerifier(oidc.NewHTTPKeySource(nil), clk.Now),
		TokenIssuer: st,
		Clock:       clk,
	})

	mint := func(jti, repoID string) string {
		tok, mErr := srv.MintToken(jwt.MapClaims{
			"sub":           "repo:org/app:environment:prod",
			"aud":           "https://mm.example.com",
			"iat":           clk.Now().Unix(),
			"exp":           clk.Now().Add(5 * time.Minute).Unix(),
			"jti":           jti,
			"repository_id": repoID,
		})
		require.NoError(t, mErr)
		return tok
	}

	// 1. Exchange succeeds, pins repository_id, and rejects replay.
	tok1 := mint("jti-1", "111")
	resp, err := svc.Exchange(context.Background(), Request{
		ClientID:         "id1",
		SubjectToken:     tok1,
		SubjectTokenType: TokenTypeJWT,
		GrantType:        GrantTypeTokenExchange,
		RemoteAddress:    "10.0.0.1",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp.AccessToken)
	assert.Equal(t, "111", st.methods["m1"].OIDCConfig.PinnedIDs["repository_id"])

	_, err = svc.Exchange(context.Background(), Request{
		ClientID:         "id1",
		SubjectToken:     tok1,
		SubjectTokenType: TokenTypeJWT,
		GrantType:        GrantTypeTokenExchange,
		RemoteAddress:    "10.0.0.1",
	})
	assert.ErrorIs(t, err, ErrInvalidGrant)

	// 2. Changed pinned claim is refused.
	tokBadPin := mint("jti-badpin", "999")
	_, err = svc.Exchange(context.Background(), Request{
		ClientID:         "id1",
		SubjectToken:     tokBadPin,
		SubjectTokenType: TokenTypeJWT,
		GrantType:        GrantTypeTokenExchange,
		RemoteAddress:    "10.0.0.1",
	})
	assert.ErrorIs(t, err, ErrInvalidGrant)

	// 3. Direct webhook presentation allows reuse by default.
	hookTok := mint("jti-hook-1", "111")
	b, err := svc.Present(context.Background(), PresentRequest{BindingID: "b-hook", Token: hookTok, RemoteAddress: "10.0.0.1"})
	require.NoError(t, err)
	assert.Equal(t, "b-hook", b.ID)

	b, err = svc.Present(context.Background(), PresentRequest{BindingID: "b-hook", Token: hookTok, RemoteAddress: "10.0.0.1"})
	require.NoError(t, err)
	assert.Equal(t, "b-hook", b.ID)

	// 4. RevokeIdentityTokens revokes exchange tokens, adopted static PAT, bot sessions, AND invalidates hookTok.
	require.NoError(t, svc.RevokeIdentityTokens(context.Background(), "id1"))
	assert.Contains(t, st.revoked, "static-pat-1")
	assert.Contains(t, st.revokedBot, "bot1")
	assert.GreaterOrEqual(t, len(st.revoked), 2)

	_, err = svc.Present(context.Background(), PresentRequest{BindingID: "b-hook", Token: hookTok, RemoteAddress: "10.0.0.1"})
	assert.ErrorIs(t, err, ErrInvalidGrant)

	// 5. After advancing clock, a freshly minted webhook token works again; enabling RequireSingleUseWebhookTokens enforces jti replay.
	clk.now = clk.now.Add(2 * time.Second)
	st.policies[0].TokenRules.RequireSingleUseWebhookTokens = true
	hookTok2 := mint("jti-hook-2", "111")
	_, err = svc.Present(context.Background(), PresentRequest{BindingID: "b-hook", Token: hookTok2, RemoteAddress: "10.0.0.1"})
	require.NoError(t, err)
	_, err = svc.Present(context.Background(), PresentRequest{BindingID: "b-hook", Token: hookTok2, RemoteAddress: "10.0.0.1"})
	assert.ErrorIs(t, err, ErrInvalidGrant)
}

func TestVerifyClientSecretAndUnknownClientID(t *testing.T) {
	// SHA-256 constant-time verification.
	sum := sha256.Sum256([]byte("wis_test_secret_value"))
	stored := "sha256:" + hex.EncodeToString(sum[:])
	assert.True(t, verifyClientSecret(stored, "wis_test_secret_value"))
	assert.False(t, verifyClientSecret(stored, "wis_wrong_secret"))
	assert.False(t, verifyClientSecret("", "wis_test_secret_value"))

	// Unknown client_id returns ErrInvalidGrant without persisting an activity row.
	st := newMemStore()
	svc := NewService(Config{
		Issuers:     st,
		Identities:  st,
		Methods:     st,
		Bindings:    st,
		Tokens:      st,
		Activity:    st,
		Replay:      st,
		Policies:    st,
		Owners:      st,
		TokenIssuer: st,
		Clock:       &fakeClock{now: time.Now()},
	})
	_, err := svc.Exchange(context.Background(), Request{
		GrantType:     GrantTypeClientCredentials,
		ClientID:      "unknown_client_id_that_is_longer_than_26_chars",
		ClientSecret:  "wis_anything",
		RemoteAddress: "10.0.0.1",
	})
	assert.ErrorIs(t, err, ErrInvalidGrant)
	assert.Empty(t, st.events)
}
