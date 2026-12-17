// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package policy

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func basePolicy(id string, pos int) *model.WorkloadPolicy {
	return &model.WorkloadPolicy{
		ID:                 id,
		Name:               id,
		Position:           pos,
		Mode:               model.WorkloadPolicyModeEnforce,
		AppliesTo:          model.WorkloadPolicySelector{All: true},
		AllowedMethodTypes: []model.WorkloadAuthMethodType{model.WorkloadAuthMethodOIDCFederation},
		TokenRules:         model.WorkloadTokenRules{DefaultLifetimeSecs: 900, MaxLifetimeSecs: 3600},
	}
}

func TestSelectFirstMatchInPositionOrder(t *testing.T) {
	ci := basePolicy("ci", 1)
	ci.AppliesTo = model.WorkloadPolicySelector{Labels: []string{"env: ci"}}
	def := basePolicy("default", 99)
	off := basePolicy("off", 0)
	off.Mode = model.WorkloadPolicyModeOff

	id := &model.WorkloadIdentity{Labels: []string{"env: ci"}}
	got := Select([]*model.WorkloadPolicy{def, ci, off}, Subject{Identity: id})
	require.NotNil(t, got)
	assert.Equal(t, "ci", got.ID)

	got = Select([]*model.WorkloadPolicy{def, ci, off}, Subject{Identity: &model.WorkloadIdentity{}})
	assert.Equal(t, "default", got.ID)
}

func TestSelectByOwnerGroupAndTargetKind(t *testing.T) {
	grp := basePolicy("grp", 1)
	grp.AppliesTo = model.WorkloadPolicySelector{OwnerGroups: []string{"release-eng"}}
	hook := basePolicy("hook", 2)
	hook.AppliesTo = model.WorkloadPolicySelector{TargetKinds: []model.TargetKind{model.TargetKindIncomingWebhook}}

	assert.Equal(t, "grp", Select([]*model.WorkloadPolicy{grp, hook}, Subject{OwnerGroups: []string{"release-eng"}}).ID)
	assert.Nil(t, Select([]*model.WorkloadPolicy{grp, hook}, Subject{OwnerGroups: []string{"other"}}))
	assert.Equal(t, "hook", Select([]*model.WorkloadPolicy{grp, hook}, Subject{TargetKind: model.TargetKindIncomingWebhook}).ID)
}

func TestEvaluateViolations(t *testing.T) {
	oidc := &model.WorkloadAuthMethod{Type: model.WorkloadAuthMethodOIDCFederation}
	static := &model.WorkloadAuthMethod{Type: model.WorkloadAuthMethodStaticToken, CreatedAt: 0}
	const day = int64(24 * 60 * 60 * 1000)

	t.Run("method type refused", func(t *testing.T) {
		p := basePolicy("p", 1)
		d := Evaluate(p, Subject{Method: static})
		assert.True(t, d.Refused())
	})
	t.Run("issuer allow-list", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.AllowedIssuerIDs = []string{"gh"}
		assert.True(t, Evaluate(p, Subject{Method: oidc, IssuerID: "other"}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, IssuerID: "gh"}).Refused())
	})
	t.Run("cidr only refuses", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.AllowedCIDRs = []string{"10.0.0.0/8"}
		assert.True(t, Evaluate(p, Subject{Method: oidc, Address: "192.168.1.1"}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, Address: "10.2.3.4"}).Refused())
	})
	t.Run("static expiry and max age uses StaticCredentialCreatedAt when set", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.AllowedMethodTypes = nil
		p.StaticRules = model.WorkloadStaticCredentialRules{ExpiryRequired: true, MaxAgeDays: 30}
		assert.True(t, Evaluate(p, Subject{Method: static, NowMillis: 1}).Refused())
		withExpiry := &model.WorkloadAuthMethod{Type: model.WorkloadAuthMethodStaticToken, ExpiresAt: 5, CreatedAt: 39 * day}
		// Method adopted recently, but underlying PAT created 40 days ago:
		assert.True(t, Evaluate(p, Subject{Method: withExpiry, StaticCredentialCreatedAt: 1, NowMillis: 40 * day}).Refused())
		// Both fresh:
		assert.False(t, Evaluate(p, Subject{Method: withExpiry, StaticCredentialCreatedAt: 35 * day, NowMillis: 40 * day}).Refused())
	})
	t.Run("concurrent token limit", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.TokenRules.MaxConcurrentTokens = 2
		assert.True(t, Evaluate(p, Subject{Method: oidc, ActiveTokens: 2}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, ActiveTokens: 1}).Refused())
	})
	t.Run("exchange required blocks direct webhook use", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.TokenRules.ExchangeRequired = true
		assert.True(t, Evaluate(p, Subject{Method: oidc, TargetKind: model.TargetKindIncomingWebhook}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, TargetKind: model.TargetKindBotLogin}).Refused())
	})
	t.Run("cidr check respects SkipCIDRCheck for admin-time checks", func(t *testing.T) {
		p := basePolicy("p", 1)
		p.AllowedCIDRs = []string{"10.0.0.0/8"}
		assert.True(t, Evaluate(p, Subject{Method: oidc, Address: "203.0.113.5"}).Refused())
		assert.True(t, Evaluate(p, Subject{Method: oidc, Address: ""}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, Address: "10.1.2.3"}).Refused())
		assert.False(t, Evaluate(p, Subject{Method: oidc, Address: "203.0.113.5", SkipCIDRCheck: true}).Refused())
	})
}

func TestEnforcedVersusReportOnly(t *testing.T) {
	p := basePolicy("p", 1)
	p.AllowedMethodTypes = nil
	p.AllowedCIDRs = []string{"10.0.0.0/8"}
	s := Subject{Method: &model.WorkloadAuthMethod{Type: model.WorkloadAuthMethodOIDCFederation}, Address: "203.0.113.5"}

	enforce := Evaluate(p, s)
	assert.True(t, enforce.Enforced())
	assert.False(t, enforce.ReportOnlyRefusal())

	p.Mode = model.WorkloadPolicyModeReportOnly
	report := Evaluate(p, s)
	assert.False(t, report.Enforced())
	assert.True(t, report.ReportOnlyRefusal())
	assert.NotEmpty(t, report.Reason())
}

func TestLifetimeCappedByPolicyAndRequest(t *testing.T) {
	p := basePolicy("p", 1)
	assert.Equal(t, 900, Lifetime(p, 0))
	assert.Equal(t, 120, Lifetime(p, 120))
	assert.Equal(t, 3600, Lifetime(&model.WorkloadPolicy{TokenRules: model.WorkloadTokenRules{DefaultLifetimeSecs: 7200, MaxLifetimeSecs: 3600}}, 0))
}

func TestValidateCIDRs(t *testing.T) {
	assert.NoError(t, ValidateCIDRs([]string{"10.0.0.0/8", " 192.168.0.0/16 "}))
	assert.Error(t, ValidateCIDRs([]string{"not-a-range"}))
}

func TestReportOnlyDoesNotShadowEnforceAndSelectorUsesAND(t *testing.T) {
	report := basePolicy("report", 1)
	report.Mode = model.WorkloadPolicyModeReportOnly
	enforce := basePolicy("enforce", 2)
	enforce.Mode = model.WorkloadPolicyModeEnforce

	ident := &model.WorkloadIdentity{ID: "i1", Labels: []string{"prod"}}
	subj := Subject{Identity: ident, TargetKind: model.TargetKindIncomingWebhook}

	// Report-only at position 1 must not shadow enforce at position 2.
	selectedEnforce, reportPolicies := SelectEffective([]*model.WorkloadPolicy{report, enforce}, subj)
	assert.Equal(t, "enforce", selectedEnforce.ID)
	assert.Len(t, reportPolicies, 1)
	assert.Equal(t, "report", reportPolicies[0].ID)
	assert.Equal(t, "enforce", Select([]*model.WorkloadPolicy{report, enforce}, subj).ID)

	// Selector with both Labels and TargetKinds requires BOTH (AND semantics).
	scoped := basePolicy("scoped", 1)
	scoped.AppliesTo = model.WorkloadPolicySelector{
		Labels:      []string{"prod"},
		TargetKinds: []model.TargetKind{model.TargetKindIncomingWebhook},
	}
	assert.NotNil(t, Select([]*model.WorkloadPolicy{scoped}, subj))
	assert.Nil(t, Select([]*model.WorkloadPolicy{scoped}, Subject{Identity: ident, TargetKind: model.TargetKindBotLogin}))
	assert.Nil(t, Select([]*model.WorkloadPolicy{scoped}, Subject{Identity: &model.WorkloadIdentity{ID: "i2", Labels: []string{"dev"}}, TargetKind: model.TargetKindIncomingWebhook}))

	// MaxConcurrentTokens must not block direct incoming webhook presentations.
	limitPol := basePolicy("limit", 1)
	limitPol.TokenRules.MaxConcurrentTokens = 1
	assert.False(t, Evaluate(limitPol, Subject{TargetKind: model.TargetKindIncomingWebhook, ActiveTokens: 5}).Refused())
	assert.True(t, Evaluate(limitPol, Subject{TargetKind: model.TargetKindBotLogin, ActiveTokens: 1}).Refused())
}
