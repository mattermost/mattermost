// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

var errWorkloadIdentityUnavailable = errors.New("workload identities are not available")

func workloadIdentityUnavailable(where string) *model.AppError {
	return model.NewAppError(where, "app.workload_identity.unavailable", nil, "", http.StatusNotImplemented)
}

// WorkloadIdentity returns the registered Workload Identities service, or a no-op
// implementation that refuses or ignores everything when the enterprise module is absent.
func (a *App) WorkloadIdentity() einterfaces.WorkloadIdentityInterface {
	if wi := a.Channels().WorkloadIdentity; wi != nil {
		return wi
	}
	return noopWorkloadIdentity{}
}

// WorkloadIdentityGenerateClientSecret creates a CSPRNG client_secret (256-bit), display prefix, and SHA-256 hash.
func WorkloadIdentityGenerateClientSecret() (secret, prefix, hash string, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", err
	}
	secret = "wis_" + base64.RawURLEncoding.EncodeToString(raw)
	prefix = secret[:12]
	sum := sha256.Sum256([]byte(secret))
	return secret, prefix, "sha256:" + hex.EncodeToString(sum[:]), nil
}

// noopWorkloadIdentity is used when the enterprise module is not linked. It never admits a workload
// credential and leaves legacy behavior untouched.
type noopWorkloadIdentity struct{}

func (noopWorkloadIdentity) Available() bool { return false }

func (noopWorkloadIdentity) CheckRateLimit(*http.Request) bool                  { return false }
func (noopWorkloadIdentity) CheckRateLimitForTarget(*http.Request, string) bool { return false }
func (noopWorkloadIdentity) CheckTargetRateLimit(*http.Request, string) bool    { return false }
func (noopWorkloadIdentity) InvalidateSessionPolicyCache(string)                {}
func (noopWorkloadIdentity) CheckSessionCIDR(request.CTX, *model.Session) *model.AppError {
	return nil
}

func (noopWorkloadIdentity) IsActiveGovernedStaticBotToken(request.CTX, *model.WorkloadIdentity, *model.UserAccessToken) (string, bool) {
	return "", false
}
func (noopWorkloadIdentity) InvalidateBotSessions(request.CTX, string) {}
func (noopWorkloadIdentity) InvalidateAllBotSessions(request.CTX)      {}
func (noopWorkloadIdentity) SetBotEnforcement(request.CTX, string, bool) (*model.Bot, *model.AppError) {
	return nil, workloadIdentityUnavailable("SetBotEnforcement")
}
func (noopWorkloadIdentity) EnforceBotTokenExpiryPolicy(request.CTX, string, *model.UserAccessToken) *model.AppError {
	return nil
}
func (noopWorkloadIdentity) HydrateBots(request.CTX, []*model.Bot)                 {}
func (noopWorkloadIdentity) HydrateWebhooks(request.CTX, []*model.IncomingWebhook) {}
func (noopWorkloadIdentity) CheckLegacyCreationPolicy(request.CTX, model.TargetKind, model.WorkloadAuthMethodType) *model.AppError {
	return nil
}

func (noopWorkloadIdentity) EnsureDefaultPolicy(request.CTX) error { return nil }
func (noopWorkloadIdentity) Exchange(request.CTX, einterfaces.WorkloadExchangeRequest) (*einterfaces.WorkloadExchangeResponse, error) {
	return nil, errWorkloadIdentityUnavailable
}

func (noopWorkloadIdentity) EvaluateStaticTokenCompliance(request.CTX, *model.WorkloadIdentity, *model.WorkloadAuthMethod, bool) (int64, bool, string, error) {
	return 0, false, "", nil
}
func (noopWorkloadIdentity) ReconcileIdentity(request.CTX, *model.WorkloadIdentity) error { return nil }
func (noopWorkloadIdentity) ReconcileForOwner(request.CTX, string)                        {}
func (noopWorkloadIdentity) RetainsBotOnOwnerDeactivation(request.CTX, *model.Bot) bool   { return false }
func (noopWorkloadIdentity) RunGovernance() error                                         { return nil }

func (noopWorkloadIdentity) CheckIncomingWebhookAuth(request.CTX, string, *http.Request) (bool, *model.AppError) {
	return false, nil
}
func (noopWorkloadIdentity) HandleVerifiedWebhook(request.CTX, *model.WorkloadTargetBinding, *model.IncomingWebhookRequest) *model.AppError {
	return workloadIdentityUnavailable("HandleVerifiedWebhook")
}
func (noopWorkloadIdentity) PresentWebhook(request.CTX, string, string, string) (*model.WorkloadTargetBinding, error) {
	return nil, errWorkloadIdentityUnavailable
}
func (noopWorkloadIdentity) PresentWebhookClientCredentials(request.CTX, string, string, string, string) (*model.WorkloadTargetBinding, error) {
	return nil, errWorkloadIdentityUnavailable
}
func (noopWorkloadIdentity) WebhookHMACRef(string) (string, error) {
	return "", errWorkloadIdentityUnavailable
}
func (noopWorkloadIdentity) InlineCreateWebhook(request.CTX, string, einterfaces.WorkloadIdentityWebhookOptions) (*model.IncomingWebhook, *model.AppError) {
	return nil, workloadIdentityUnavailable("InlineCreateWebhook")
}
func (noopWorkloadIdentity) RotateWebhookBinding(request.CTX, string, string, string) (*model.WorkloadTargetBinding, *model.AppError) {
	return nil, workloadIdentityUnavailable("RotateWebhookBinding")
}
func (noopWorkloadIdentity) SetWebhookEnforcement(request.CTX, string, string, bool) (*model.WorkloadTargetBinding, *model.AppError) {
	return nil, workloadIdentityUnavailable("SetWebhookEnforcement")
}
func (noopWorkloadIdentity) PopulateBindingViews(bindings []*model.WorkloadTargetBinding) []*model.WorkloadTargetBinding {
	return bindings
}
func (noopWorkloadIdentity) PopulateBindingView(b *model.WorkloadTargetBinding) *model.WorkloadTargetBinding {
	return b
}

func (noopWorkloadIdentity) Suspend(request.CTX, string, bool) (*model.WorkloadIdentity, *model.AppError) {
	return nil, workloadIdentityUnavailable("Suspend")
}
func (noopWorkloadIdentity) Resume(request.CTX, string, bool) (*model.WorkloadIdentity, *model.AppError) {
	return nil, workloadIdentityUnavailable("Resume")
}
func (noopWorkloadIdentity) RevokeAllTokens(request.CTX, string) *model.AppError {
	return workloadIdentityUnavailable("RevokeAllTokens")
}
func (noopWorkloadIdentity) InlineCreateBot(request.CTX, string, string, string, string) (*model.Bot, *model.AppError) {
	return nil, workloadIdentityUnavailable("InlineCreateBot")
}
func (noopWorkloadIdentity) PrimaryTargetKind(request.CTX, *model.WorkloadIdentity) model.TargetKind {
	return ""
}
func (noopWorkloadIdentity) DecidingPolicy(request.CTX, []*model.WorkloadPolicy, *model.WorkloadIdentity, model.TargetKind) (*model.WorkloadPolicy, error) {
	return nil, nil
}
func (noopWorkloadIdentity) ProjectOwnerStatus(identity *model.WorkloadIdentity, _, _ int, _ model.WorkloadOwnerRules, _ int64) (model.WorkloadIdentityStatus, string) {
	return identity.Status, identity.StatusReason
}
func (noopWorkloadIdentity) Audit(request.CTX, string, string, map[string]any) {}

func (noopWorkloadIdentity) ValidateCIDRs([]string) error { return errWorkloadIdentityUnavailable }
func (noopWorkloadIdentity) InvalidateIssuerKeys(string)  {}
func (noopWorkloadIdentity) TestIssuerConnection(context.Context, *model.WorkloadIssuer) (int, error) {
	return 0, errWorkloadIdentityUnavailable
}
func (noopWorkloadIdentity) DiagnoseOIDCToken(context.Context, string, *model.WorkloadIssuer, trust.AudienceRule, *model.WorkloadOIDCMethodConfig) ([]model.WorkloadOIDCCheck, bool) {
	return nil, false
}
func (noopWorkloadIdentity) DiagnoseOIDCClaims(*model.WorkloadOIDCMethodConfig, trust.AudienceRule, map[string]any) ([]model.WorkloadOIDCCheck, bool) {
	return nil, false
}
