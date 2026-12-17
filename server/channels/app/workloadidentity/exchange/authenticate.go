// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/policy"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
)

// refusal is why a request was refused. Callers only ever see ErrInvalidGrant.
type refusal struct {
	reason   string
	methodID string
}

// attempt carries one request through the checks, so every outcome is recorded the same way.
type attempt struct {
	svc     *Service
	event   *model.WorkloadActivityEvent
	address string
	now     time.Time
	grouped bool
}

// newAttempt starts recording a request. Calls to a target are grouped in the activity log; token exchanges are one row each.
func (s *Service) newAttempt(target model.TargetKind, identityID, address string, grouped bool) *attempt {
	now := s.clock.Now()
	if len(identityID) > 26 {
		identityID = identityID[:26]
	}
	return &attempt{
		svc:     s,
		now:     now,
		address: address,
		grouped: grouped,
		event: &model.WorkloadActivityEvent{
			ID:         model.NewId(),
			Timestamp:  now.UnixMilli(),
			IdentityID: identityID,
			TargetKind: target,
			Address:    address,
			Count:      1,
		},
	}
}

func (a *attempt) nowMs() int64 {
	return a.now.UnixMilli()
}

func (a *attempt) refuse(ctx context.Context, ref refusal) error {
	a.event.Result = model.WorkloadActivityResultRefused
	a.event.Reason = ref.reason
	a.event.MethodID = ref.methodID
	a.record(ctx)
	if ref.methodID != "" {
		_ = a.svc.methods.RecordMethodError(ctx, ref.methodID, ref.reason)
	}
	if a.svc.audit != nil {
		a.svc.audit.LogExchange(ctx, a.event.IdentityID, ref.methodID, "refused", ref.reason, a.address)
	}
	return ErrInvalidGrant
}

func (a *attempt) allow(ctx context.Context) {
	a.event.Result = model.WorkloadActivityResultAllowed
	a.event.Reason = ""
	a.record(ctx)
	if !a.grouped && a.svc.audit != nil {
		a.svc.audit.LogExchange(ctx, a.event.IdentityID, a.event.MethodID, "allowed", "", a.address)
	}
}

func (a *attempt) record(ctx context.Context) {
	if a.grouped {
		_ = a.svc.activity.RecordActivityGrouped(ctx, a.event, ActivityGroupWindow)
		return
	}
	_ = a.svc.activity.RecordActivity(ctx, a.event)
}

// admitted is an identity that exists, is usable now, and the policies that govern it for a target.
type admitted struct {
	identity       *model.WorkloadIdentity
	policy         *model.WorkloadPolicy
	reportPolicies []*model.WorkloadPolicy
}

// admit loads the identity, recomputes its owner state, and refuses anything that is not usable now.
func (s *Service) admit(ctx context.Context, a *attempt, identityID string, target model.TargetKind) (*admitted, *refusal) {
	identity, err := s.identities.GetIdentity(ctx, identityID)
	if err != nil {
		return nil, &refusal{reason: "Workload identity not found"}
	}
	a.event.IdentityName = identity.Name
	enforcePolicy, reportPolicies, err := s.reconcileWithPolicy(ctx, identity, target)
	if err != nil {
		return nil, &refusal{reason: "Failed to evaluate owners"}
	}
	switch {
	case identity.Status == model.WorkloadIdentityStatusSuspended:
		return nil, &refusal{reason: "Workload identity is suspended: " + identity.StatusReason}
	case identity.Status == model.WorkloadIdentityStatusDisabled:
		return nil, &refusal{reason: "Workload identity is disabled"}
	case identity.ExpiresAt > 0 && a.nowMs() >= identity.ExpiresAt:
		return nil, &refusal{reason: "Workload identity has expired"}
	}
	return &admitted{identity: identity, policy: enforcePolicy, reportPolicies: reportPolicies}, nil
}

// proof is an external token that verified, matched one of the identity's methods, and passed policy.
type proof struct {
	issuer   *model.WorkloadIssuer
	method   *model.WorkloadAuthMethod
	verified *oidc.VerifiedToken
	newPins  map[string]string
	decision policy.Decision
	nowMs    int64
}

// checkToken verifies a token against the identity's enabled methods for its issuer, then evaluates the
// identity's policy for the target. It writes nothing except the activity event it is filling in.
func (s *Service) checkToken(ctx context.Context, a *attempt, adm *admitted, token string, target model.TargetKind) (*proof, *refusal) {
	nowMs := a.nowMs()
	identity := adm.identity

	issURL, err := oidc.ParseUnverifiedIssuer(token)
	if err != nil {
		return nil, &refusal{reason: verifyReason(err)}
	}
	issuer, err := s.issuers.GetIssuerByURL(ctx, issURL)
	if err != nil {
		return nil, &refusal{reason: "Issuer is not trusted"}
	}
	a.event.IssuerID = issuer.ID
	a.event.IssuerName = issuer.Name
	if !issuer.Enabled {
		return nil, &refusal{reason: "Issuer is disabled"}
	}

	candidates, err := s.federatedMethods(ctx, identity.ID, issuer.ID, nowMs)
	if err != nil {
		return nil, &refusal{reason: "Failed to load authentication methods"}
	}
	if len(candidates) == 0 {
		return nil, &refusal{reason: "No enabled federated method for this issuer"}
	}

	var matched *model.WorkloadAuthMethod
	var verified *oidc.VerifiedToken
	var newPins map[string]string
	lastReason := "Token verification failed"
	lastMethodID := candidates[0].ID

	for _, m := range candidates {
		lastMethodID = m.ID
		a.event.MethodID = m.ID
		a.event.MethodName = m.Name

		vt, verr := s.verifier.VerifyWithAudienceRule(ctx, token, issuer, trust.AudienceRuleOf(m.OIDCConfig))
		if verr != nil {
			lastReason = verifyReason(verr)
			continue
		}
		a.event.SubjectTruncated = model.TruncateWorkloadSubject(vt.Subject)

		if identity.TokensRevokedBefore > 0 && (vt.IssuedAt.IsZero() || vt.IssuedAt.UnixMilli() <= identity.TokensRevokedBefore) {
			lastReason = "Token was issued before the identity's tokens were revoked"
			continue
		}

		mr := trust.MatchOIDCMethod(m.OIDCConfig, vt.Subject, vt.Claims)
		if !mr.Matched {
			lastReason = mr.Reason
			continue
		}
		matched, verified, newPins = m, vt, mr.NewPinnedIDs
		break
	}
	if matched == nil || verified == nil {
		return nil, &refusal{reason: lastReason, methodID: lastMethodID}
	}

	active, err := s.tokens.ListActiveTokensByIdentity(ctx, identity.ID, nowMs)
	if err != nil {
		return nil, &refusal{reason: "Failed to count live tokens", methodID: matched.ID}
	}
	subj := policy.Subject{
		Identity:     identity,
		Method:       matched,
		IssuerID:     issuer.ID,
		TargetKind:   target,
		Address:      a.address,
		NowMillis:    nowMs,
		ActiveTokens: len(active),
	}
	// Evaluate matching report-only policies for telemetry without shadowing enforce policies.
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
	var decision policy.Decision
	if adm.policy != nil {
		decision = policy.Evaluate(adm.policy, subj)
		if a.event.ReportOnlyResult == "" {
			a.event.PolicyID = decision.PolicyID
			a.event.PolicyName = decision.PolicyName
		}
	}
	if decision.Enforced() {
		a.event.PolicyID = decision.PolicyID
		a.event.PolicyName = decision.PolicyName
		return nil, &refusal{reason: decision.Reason(), methodID: matched.ID}
	}

	return &proof{issuer: issuer, method: matched, verified: verified, newPins: newPins, decision: decision, nowMs: nowMs}, nil
}

func (s *Service) federatedMethods(ctx context.Context, identityID, issuerID string, nowMs int64) ([]*model.WorkloadAuthMethod, error) {
	methods, err := s.methods.ListMethodsByIdentity(ctx, identityID)
	if err != nil {
		return nil, err
	}
	var out []*model.WorkloadAuthMethod
	for _, m := range methods {
		if !m.Enabled || m.Type != model.WorkloadAuthMethodOIDCFederation || m.OIDCConfig == nil || m.OIDCConfig.IssuerID != issuerID {
			continue
		}
		if m.ExpiresAt > 0 && nowMs >= m.ExpiresAt {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// persistPins stores immutable IDs learned on first use, so later tokens must match them.
func (s *Service) persistPins(ctx context.Context, pr *proof) error {
	if len(pr.newPins) == 0 {
		return nil
	}
	m := pr.method
	if m.OIDCConfig.PinnedIDs == nil {
		m.OIDCConfig.PinnedIDs = make(map[string]string)
	}
	maps.Copy(m.OIDCConfig.PinnedIDs, pr.newPins)
	m.UpdatedAt = pr.nowMs
	return s.methods.UpdateMethod(ctx, m)
}

func verifyReason(err error) string {
	if ve, ok := errors.AsType[*oidc.VerifyError](err); ok {
		return ve.Reason
	}
	return err.Error()
}
