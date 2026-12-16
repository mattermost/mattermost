// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"

	"github.com/mattermost/mattermost/server/public/model"
)

// VerifyRequest asks whether a token is valid for one identity and target.
type VerifyRequest struct {
	IdentityID    string
	Token         string
	Target        model.TargetKind
	RemoteAddress string
}

// VerifyResult is the verified identity, method, and selected claims.
type VerifyResult struct {
	IdentityID   string `json:"identity_id"`
	IdentityName string `json:"identity_name"`
	MethodID     string `json:"method_id"`
	MethodName   string `json:"method_name"`
	IssuerID     string `json:"issuer_id"`
	Subject      string `json:"subject"`
	ExpiresAt    int64  `json:"expires_at"`
}

// Verify runs the same checks as an exchange without consuming anything: no replay record, no bot credential,
// no pinned IDs, and no method use.
func (s *Service) Verify(ctx context.Context, req VerifyRequest) (*VerifyResult, error) {
	a := s.newAttempt(req.Target, req.IdentityID, req.RemoteAddress, true)

	if req.IdentityID == "" || req.Token == "" {
		return nil, a.refuse(ctx, refusal{reason: "Missing identity or token"})
	}
	if !req.Target.Valid() {
		return nil, a.refuse(ctx, refusal{reason: "Unsupported target"})
	}

	adm, ref := s.admit(ctx, a, req.IdentityID, req.Target)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}
	pr, ref := s.checkToken(ctx, a, adm, req.Token, req.Target)
	if ref != nil {
		return nil, a.refuse(ctx, *ref)
	}

	a.allow(ctx)
	return &VerifyResult{
		IdentityID:   adm.identity.ID,
		IdentityName: adm.identity.Name,
		MethodID:     pr.method.ID,
		MethodName:   pr.method.Name,
		IssuerID:     pr.issuer.ID,
		Subject:      pr.verified.Subject,
		ExpiresAt:    pr.verified.ExpiresAt.UnixMilli(),
	}, nil
}
