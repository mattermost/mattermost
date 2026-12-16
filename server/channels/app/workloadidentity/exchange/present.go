// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"slices"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
)

// PresentRequest is a token a workload sends on each call to a target binding, such as an incoming webhook.
type PresentRequest struct {
	BindingID     string
	Token         string
	RemoteAddress string
}

// Present checks a token presented on a call to a direct target. By default, the same JWT remains valid until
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
