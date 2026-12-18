// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"context"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
)

// WorkloadExchangeRequest is an RFC 8693 token exchange request.
type WorkloadExchangeRequest struct {
	ClientID         string
	ClientSecret     string
	SubjectToken     string
	SubjectTokenType string
	GrantType        string
	RemoteAddress    string
}

// WorkloadExchangeResponse is the token issued for a successful exchange.
type WorkloadExchangeResponse struct {
	AccessToken     string `json:"access_token"`
	IssuedTokenType string `json:"issued_token_type"`
	TokenType       string `json:"token_type"`
	ExpiresIn       int64  `json:"expires_in"`
}

// WorkloadIdentityWebhookOptions describes an incoming webhook created together with a workload identity.
type WorkloadIdentityWebhookOptions struct {
	ChannelID     string
	DisplayName   string
	Description   string
	Username      string
	IconURL       string
	ChannelLocked bool
	// LegacySecretURL leaves UseWorkloadIdentity=false so the /hooks/{id} secret URL works as a webhook_secret credential.
	LegacySecretURL bool
}

// WorkloadIdentityInterface is the Workload Identities service implemented by the enterprise module.
// Callers reach it through App.WorkloadIdentity, which returns a no-op implementation when the module is absent.
type WorkloadIdentityInterface interface {
	// Available reports whether the Workload Identities service is linked and licensed.
	Available() bool

	// Unauthenticated route rate limits.
	CheckRateLimit(r *http.Request) bool
	CheckRateLimitForTarget(r *http.Request, targetKey string) bool
	CheckTargetRateLimit(r *http.Request, targetKey string) bool

	// Session and bot enforcement.
	InvalidateSessionPolicyCache(identityID string)
	CheckSessionCIDR(rctx request.CTX, session *model.Session) *model.AppError
	IsActiveGovernedStaticBotToken(rctx request.CTX, ident *model.WorkloadIdentity, token *model.UserAccessToken) (string, bool)
	InvalidateBotSessions(rctx request.CTX, identityID string)
	InvalidateAllBotSessions(rctx request.CTX)
	SetBotEnforcement(rctx request.CTX, identityID string, enforce bool) (*model.Bot, *model.AppError)
	EnforceBotTokenExpiryPolicy(rctx request.CTX, botUserID string, candidate *model.UserAccessToken) *model.AppError
	HydrateBots(rctx request.CTX, bots []*model.Bot)
	HydrateWebhooks(rctx request.CTX, hooks []*model.IncomingWebhook)
	CheckLegacyCreationPolicy(rctx request.CTX, targetKind model.TargetKind, methodType model.WorkloadAuthMethodType) *model.AppError

	// Token exchange and credential presentation.
	EnsureDefaultPolicy(rctx request.CTX) error
	Exchange(rctx request.CTX, req WorkloadExchangeRequest) (*WorkloadExchangeResponse, error)
	EvaluateStaticTokenCompliance(rctx request.CTX, ident *model.WorkloadIdentity, m *model.WorkloadAuthMethod, skipCIDRCheck bool) (createdAt int64, enforced bool, reason string, err error)
	ReconcileIdentity(rctx request.CTX, identity *model.WorkloadIdentity) error
	ReconcileForOwner(rctx request.CTX, userID string)
	RetainsBotOnOwnerDeactivation(rctx request.CTX, bot *model.Bot) bool
	RunGovernance() error

	// Incoming webhooks.
	CheckIncomingWebhookAuth(rctx request.CTX, hookID string, r *http.Request) (bool, *model.AppError)
	HandleVerifiedWebhook(rctx request.CTX, binding *model.WorkloadTargetBinding, req *model.IncomingWebhookRequest) *model.AppError
	PresentWebhook(rctx request.CTX, bindingID, token, remoteAddr string) (*model.WorkloadTargetBinding, error)
	PresentWebhookClientCredentials(rctx request.CTX, bindingID, clientID, clientSecret, remoteAddr string) (*model.WorkloadTargetBinding, error)
	WebhookHMACRef(webhookID string) (string, error)
	InlineCreateWebhook(rctx request.CTX, creatorID string, opts WorkloadIdentityWebhookOptions) (*model.IncomingWebhook, *model.AppError)
	RotateWebhookBinding(rctx request.CTX, actorID, identityID, bindingID string) (*model.WorkloadTargetBinding, *model.AppError)
	SetWebhookEnforcement(rctx request.CTX, identityID, bindingID string, enforce bool) (*model.WorkloadTargetBinding, *model.AppError)
	PopulateBindingViews(bindings []*model.WorkloadTargetBinding) []*model.WorkloadTargetBinding
	PopulateBindingView(b *model.WorkloadTargetBinding) *model.WorkloadTargetBinding

	// Identity administration.
	Suspend(rctx request.CTX, identityID string, byAdmin bool) (*model.WorkloadIdentity, *model.AppError)
	Resume(rctx request.CTX, identityID string, byAdmin bool) (*model.WorkloadIdentity, *model.AppError)
	RevokeAllTokens(rctx request.CTX, identityID string) *model.AppError
	InlineCreateBot(rctx request.CTX, creatorID, username, displayName, description string) (*model.Bot, *model.AppError)
	PrimaryTargetKind(rctx request.CTX, identity *model.WorkloadIdentity) model.TargetKind
	DecidingPolicy(rctx request.CTX, policies []*model.WorkloadPolicy, identity *model.WorkloadIdentity, target model.TargetKind) (*model.WorkloadPolicy, error)
	ProjectOwnerStatus(identity *model.WorkloadIdentity, activeOwners, totalOwners int, rules model.WorkloadOwnerRules, nowMillis int64) (model.WorkloadIdentityStatus, string)
	Audit(rctx request.CTX, eventName, actorID string, meta map[string]any)

	// Configuration validation and issuer diagnostics.
	ValidateCIDRs(cidrs []string) error
	InvalidateIssuerKeys(issuerID string)
	TestIssuerConnection(ctx context.Context, issuer *model.WorkloadIssuer) (int, error)
	DiagnoseOIDCToken(ctx context.Context, rawToken string, issuer *model.WorkloadIssuer, audRule trust.AudienceRule, cfg *model.WorkloadOIDCMethodConfig) ([]model.WorkloadOIDCCheck, bool)
	DiagnoseOIDCClaims(cfg *model.WorkloadOIDCMethodConfig, audRule trust.AudienceRule, claims map[string]any) ([]model.WorkloadOIDCCheck, bool)
}
