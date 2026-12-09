// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newValidAuthenticationPolicy() *AuthenticationPolicy {
	return &AuthenticationPolicy{
		Id:                 NewId(),
		Name:               "System admins",
		Mode:               AuthenticationPolicyModeEnforced,
		Who:                `"system_admin" in user.roles`,
		MfaRequired:        true,
		MfaMethods:         StringArray{SignInMfaTOTP, SignInMfaProvider},
		IfNoMethod:         AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: StringArray{SignInProviderEmail, SignInProviderSaml},
	}
}

func TestAuthenticationPolicyIsValid(t *testing.T) {
	require.Nil(t, newValidAuthenticationPolicy().IsValid())

	enabled := true
	for _, tc := range []struct {
		name   string
		change func(p *AuthenticationPolicy)
		id     string // empty when the policy stays valid
	}{
		{"report only", func(p *AuthenticationPolicy) { p.Mode = AuthenticationPolicyModeReportOnly }, ""},
		{"off", func(p *AuthenticationPolicy) { p.Mode = AuthenticationPolicyModeOff }, ""},
		{"no MFA", func(p *AuthenticationPolicy) { p.MfaRequired, p.MfaMethods, p.IfNoMethod = false, nil, "" }, ""},
		{"refuse without a method", func(p *AuthenticationPolicy) { p.IfNoMethod = AuthenticationPolicyIfNoMethodRefuse }, ""},
		{"conditions", func(p *AuthenticationPolicy) {
			p.ExtraConditions = []AuthenticationPolicyCondition{
				{Expression: `signin.client == "mobile"`, Outcome: AuthenticationPolicyOutcomeRefuse},
				{Expression: `!signin.ip_address.inCIDR("10.0.0.0/8")`, Outcome: AuthenticationPolicyOutcomeRequireMfa},
			}
		}, ""},
		{"session policy", func(p *AuthenticationPolicy) { p.SessionPolicyId = NewId() }, ""},
		{"longest name", func(p *AuthenticationPolicy) { p.Name = strings.Repeat("é", AuthenticationPolicyNameMaxRunes) }, ""},

		{"bad id", func(p *AuthenticationPolicy) { p.Id = "x" }, "id"},
		{"built in", func(p *AuthenticationPolicy) { p.BuiltIn = AuthenticationPolicyBuiltInDefault }, "built_in"},
		{"no name", func(p *AuthenticationPolicy) { p.Name = "" }, "name"},
		{"padded name", func(p *AuthenticationPolicy) { p.Name = " Admins" }, "name"},
		{"long name", func(p *AuthenticationPolicy) { p.Name = strings.Repeat("a", AuthenticationPolicyNameMaxRunes+1) }, "name"},
		{"unknown mode", func(p *AuthenticationPolicy) { p.Mode = "sometimes" }, "mode"},
		{"no who", func(p *AuthenticationPolicy) { p.Who = "  " }, "who"},
		{"long who", func(p *AuthenticationPolicy) { p.Who = strings.Repeat("a", AuthenticationPolicyExpressionMaxRunes+1) }, "who"},
		{"named accounts", func(p *AuthenticationPolicy) { p.NamedAccountIds = StringArray{NewId()} }, "named_account_ids"},
		{"too many conditions", func(p *AuthenticationPolicy) {
			for range AuthenticationPolicyMaxConditions + 1 {
				p.ExtraConditions = append(p.ExtraConditions, AuthenticationPolicyCondition{Expression: "true", Outcome: AuthenticationPolicyOutcomeRefuse})
			}
		}, "extra_conditions"},
		{"empty condition", func(p *AuthenticationPolicy) {
			p.ExtraConditions = []AuthenticationPolicyCondition{{Outcome: AuthenticationPolicyOutcomeRefuse}}
		}, "extra_conditions"},
		{"unknown outcome", func(p *AuthenticationPolicy) {
			p.ExtraConditions = []AuthenticationPolicyCondition{{Expression: "true", Outcome: "allow"}}
		}, "extra_conditions"},
		{"MFA without methods", func(p *AuthenticationPolicy) { p.MfaMethods = nil }, "mfa_methods"},
		{"passkey is not in 1A", func(p *AuthenticationPolicy) { p.MfaMethods = StringArray{"passkey"} }, "mfa_methods"},
		{"repeated method", func(p *AuthenticationPolicy) { p.MfaMethods = StringArray{SignInMfaTOTP, SignInMfaTOTP} }, "mfa_methods"},
		{"MFA without a fallback", func(p *AuthenticationPolicy) { p.IfNoMethod = "" }, "if_no_method"},
		{"unknown fallback", func(p *AuthenticationPolicy) { p.IfNoMethod = "ignore" }, "if_no_method"},
		{"no providers", func(p *AuthenticationPolicy) { p.AllowedProviderIds = nil }, "allowed_provider_ids"},
		{"token is not a provider", func(p *AuthenticationPolicy) {
			p.AllowedProviderIds = StringArray{SignInProviderAccessToken}
		}, "allowed_provider_ids"},
		{"repeated provider", func(p *AuthenticationPolicy) {
			p.AllowedProviderIds = StringArray{SignInProviderEmail, SignInProviderEmail}
		}, "allowed_provider_ids"},
		{"bad session policy", func(p *AuthenticationPolicy) { p.SessionPolicyId = "x" }, "session_policy_id"},
		{"settings", func(p *AuthenticationPolicy) { p.Settings.EnableMultifactorAuthentication = &enabled }, "settings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newValidAuthenticationPolicy()
			tc.change(p)
			appErr := p.IsValid()
			if tc.id == "" {
				assert.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, "model.authentication_policy.is_valid."+tc.id+".app_error", appErr.Id)
		})
	}
}

func TestAuthenticationPolicyOnlyTurnsOff(t *testing.T) {
	enabled := true
	old := newValidAuthenticationPolicy()
	old.ExtraConditions = []AuthenticationPolicyCondition{{Expression: "true", Outcome: AuthenticationPolicyOutcomeRefuse}}
	old.Settings.EnableMultifactorAuthentication = &enabled

	off := old.Clone()
	off.Mode = AuthenticationPolicyModeOff
	assert.True(t, off.OnlyTurnsOff(old))

	assert.False(t, old.Clone().OnlyTurnsOff(old), "the mode must become off")

	for name, change := range map[string]func(p *AuthenticationPolicy){
		"name":       func(p *AuthenticationPolicy) { p.Name = "Other" },
		"who":        func(p *AuthenticationPolicy) { p.Who = "true" },
		"mfa":        func(p *AuthenticationPolicy) { p.MfaRequired = false },
		"fallback":   func(p *AuthenticationPolicy) { p.IfNoMethod = AuthenticationPolicyIfNoMethodRefuse },
		"session":    func(p *AuthenticationPolicy) { p.SessionPolicyId = NewId() },
		"accounts":   func(p *AuthenticationPolicy) { p.NamedAccountIds = StringArray{NewId()} },
		"conditions": func(p *AuthenticationPolicy) { p.ExtraConditions = nil },
		"methods":    func(p *AuthenticationPolicy) { p.MfaMethods = StringArray{SignInMfaTOTP} },
		"providers":  func(p *AuthenticationPolicy) { p.AllowedProviderIds = StringArray{SignInProviderLdap} },
		"settings":   func(p *AuthenticationPolicy) { p.Settings.EnableMultifactorAuthentication = nil },
	} {
		changed := off.Clone()
		change(changed)
		assert.False(t, changed.OnlyTurnsOff(old), name)
	}
}

func TestAuthenticationPolicyClone(t *testing.T) {
	enabled := true
	p := newValidAuthenticationPolicy()
	p.ExtraConditions = []AuthenticationPolicyCondition{{Expression: "true", Outcome: AuthenticationPolicyOutcomeRefuse}}
	p.Settings.EnforceMultifactorAuthentication = &enabled

	c := p.Clone()
	require.Equal(t, p, c)
	c.MfaMethods[0] = "changed"
	c.AllowedProviderIds[0] = "changed"
	c.ExtraConditions[0].Outcome = "changed"
	*c.Settings.EnforceMultifactorAuthentication = false
	assert.Equal(t, SignInMfaTOTP, p.MfaMethods[0])
	assert.Equal(t, SignInProviderEmail, p.AllowedProviderIds[0])
	assert.Equal(t, AuthenticationPolicyOutcomeRefuse, p.ExtraConditions[0].Outcome)
	assert.True(t, *p.Settings.EnforceMultifactorAuthentication)
}

func TestAuthenticationPolicyRequiresMfa(t *testing.T) {
	p := newValidAuthenticationPolicy()
	assert.True(t, p.RequiresMfa())

	p.MfaRequired = false
	assert.False(t, p.RequiresMfa())

	p.ExtraConditions = []AuthenticationPolicyCondition{{Expression: "true", Outcome: AuthenticationPolicyOutcomeRefuse}}
	assert.False(t, p.RequiresMfa())

	p.ExtraConditions = append(p.ExtraConditions, AuthenticationPolicyCondition{Expression: "true", Outcome: AuthenticationPolicyOutcomeRequireMfa})
	assert.True(t, p.RequiresMfa(), "a condition can ask for MFA")
}

func TestAuthenticationPolicyAuditable(t *testing.T) {
	p := newValidAuthenticationPolicy()
	a := p.Auditable()
	assert.Equal(t, p.Id, a["id"])
	assert.Equal(t, p.Who, a["who"])
	assert.Equal(t, p.AllowedProviderIds, a["allowed_provider_ids"])
}
