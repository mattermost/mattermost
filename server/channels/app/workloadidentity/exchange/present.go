// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"slices"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/policy"
)

// PresentRequest is a credential a workload sends on each call to a target binding, such as an incoming webhook.
// Callers authenticate with either a federated Bearer OIDC JWT (Token) or HTTP Basic client_credentials (ClientID + ClientSecret).
type PresentRequest struct {
	BindingID     string
	Token         string
	ClientID      string
	ClientSecret  string
	RemoteAddress string
}

// Present checks a credential presented on a call to a direct target. By default, the same JWT remains valid until
// expiry or identity revocation; when the governing policy sets RequireSingleUseWebhookTokens, replay protection
// enforces single use per jti. It returns the binding the call may be forwarded to.
func (s *Service) Present(ctx context.Context, req PresentRequest) (*model.WorkloadTargetBinding, error) {
	a := s.newAttempt(model.TargetKindIncomingWebhook, "", req.RemoteAddress, true)

	binding, err := s.bindings.GetBinding(ctx, req.BindingID)
	if err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Target binding not found"})
	}
	a.event.IdentityID = binding.IdentityID
	a.event.TargetKind = binding.Kind
	a.event.TargetRef = model.MaskTargetRef(binding.Kind, binding.TargetRef)

	if !binding.Enabled {
		return nil, a.refuse(ctx, refusal{reason: "Target binding is disabled"})
	}
	if binding.Kind != model.TargetKindIncomingWebhook {
		return nil, a.refuse(ctx, refusal{reason: "Direct presentation is not supported for this target"})
	}
	if req.ClientID != "" || req.ClientSecret != "" {
		return s.presentClientCredentials(ctx, a, binding, req)
	}
	if len(binding.Constraints.AllowedMethodTypes) > 0 && !slices.Contains(binding.Constraints.AllowedMethodTypes, model.WorkloadAuthMethodOIDCFederation) {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method type is not allowed for this target binding"})
	}
	if req.Token == "" {
		return nil, a.refuse(ctx, refusal{reason: "Missing bearer token"})
	}

	adm, ref := s.admit(ctx, a, binding.IdentityID, binding.Kind)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	pr, ref := s.checkToken(ctx, a, adm, req.Token, binding.Kind)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	if err := s.persistPins(ctx, pr); err != nil {
		return nil, a.refuse(ctx, refusal{reason: "Failed to persist pinned immutable IDs", methodID: pr.method.ID})
	}

	if adm.policy != nil && adm.policy.TokenRules.RequireSingleUseWebhookTokens {
		ttl := max(pr.verified.ExpiresAt.Sub(a.now)+oidc.DefaultClockSkew, time.Minute)
		claimed, claimErr := s.replay.Claim(ctx, pr.issuer.ID, pr.verified.TokenID, ttl)
		if claimErr != nil {
			return nil, a.refuse(ctx, refusal{reason: "Replay store unavailable", methodID: pr.method.ID})
		}
		if !claimed {
			return nil, a.refuse(ctx, refusal{reason: "Token already used", methodID: pr.method.ID})
		}
	}

	s.noteUse(ctx, adm.identity, pr, req.RemoteAddress)
	a.allow(ctx)
	return binding, nil
}

func (s *Service) presentClientCredentials(ctx context.Context, a *attempt, binding *model.WorkloadTargetBinding, req PresentRequest) (*model.WorkloadTargetBinding, error) {
	if req.ClientID == "" || req.ClientSecret == "" {
		return nil, a.refuse(ctx, refusal{reason: "Missing client_id or client_secret"})
	}
	if len(binding.Constraints.AllowedMethodTypes) > 0 && !slices.Contains(binding.Constraints.AllowedMethodTypes, model.WorkloadAuthMethodClientCredentials) {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method type is not allowed for this target binding"})
	}

	method, err := s.methods.GetMethodByClientID(ctx, req.ClientID)
	if err != nil || method == nil || method.ClientCredentialsConfig == nil || method.IdentityID != binding.IdentityID {
		return nil, a.refuse(ctx, refusal{reason: "Invalid client credentials"})
	}
	a.event.MethodID = method.ID
	a.event.MethodName = method.Name
	a.event.SubjectTruncated = model.TruncateWorkloadSubject("client:" + req.ClientID)

	if !method.Enabled {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method is disabled", methodID: method.ID})
	}
	if method.ExpiresAt > 0 && method.ExpiresAt <= a.nowMs() {
		return nil, a.refuse(ctx, refusal{reason: "Authentication method has expired", methodID: method.ID})
	}

	cfg := method.ClientCredentialsConfig
	secretMatch := verifyClientSecret(cfg.SecretHash, req.ClientSecret)
	if !secretMatch && cfg.PreviousSecretHash != "" && cfg.PreviousSecretExpiresAt > a.nowMs() {
		secretMatch = verifyClientSecret(cfg.PreviousSecretHash, req.ClientSecret)
	}
	if !secretMatch {
		return nil, a.refuse(ctx, refusal{reason: "Invalid client_secret", methodID: method.ID})
	}

	adm, ref := s.admit(ctx, a, binding.IdentityID, binding.Kind)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}

	credCreatedAt := method.CreatedAt
	if cfg.PreviousSecretHash != "" && method.UpdatedAt > credCreatedAt {
		credCreatedAt = method.UpdatedAt
	}
	subj := policy.Subject{
		Identity:                  adm.identity,
		Method:                    method,
		TargetKind:                binding.Kind,
		Address:                   req.RemoteAddress,
		NowMillis:                 a.nowMs(),
		StaticCredentialCreatedAt: credCreatedAt,
	}
	for _, rp := range adm.reportPolicies {
		rdec := policy.Evaluate(rp, subj)
		if rdec.ReportOnlyRefusal() {
			a.event.PolicyID = rdec.PolicyID
			a.event.PolicyName = rdec.PolicyName
			a.event.ReportOnlyResult = "would_refuse"
			a.event.ReportOnlyReason = rdec.Reason()
			break
		}
	}
	if adm.policy != nil {
		dec := policy.Evaluate(adm.policy, subj)
		if a.event.ReportOnlyResult == "" {
			a.event.PolicyID = dec.PolicyID
			a.event.PolicyName = dec.PolicyName
		}
		if dec.Enforced() {
			a.event.PolicyID = dec.PolicyID
			a.event.PolicyName = dec.PolicyName
			return nil, a.refuse(ctx, refusal{reason: dec.Reason(), methodID: method.ID})
		}
	}

	_ = s.methods.RecordMethodUse(ctx, method.ID, a.nowMs(), req.RemoteAddress)
	if pu, ok := s.identities.(identityPartialUpdater); ok {
		_ = pu.RecordIdentityAuthenticated(ctx, adm.identity.ID, a.nowMs())
	} else {
		adm.identity.LastAuthenticated = a.nowMs()
		adm.identity.UpdatedAt = a.nowMs()
		_ = s.identities.UpdateIdentity(ctx, adm.identity)
	}
	a.allow(ctx)
	return binding, nil
}
