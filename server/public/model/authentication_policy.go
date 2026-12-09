// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// Built-in policy kinds. Each has exactly one row, seeded when the
// MultiAuthPolicy flag is first on.
const (
	AuthenticationPolicyBuiltInDefault         = "default"
	AuthenticationPolicyBuiltInEmergencyAccess = "emergency_access"

	SessionPolicyBuiltInDefault = "default"
	SessionPolicyBuiltInSSO     = "sso"
)

const (
	AuthenticationPolicyModeEnforced   = "enforced"
	AuthenticationPolicyModeReportOnly = "report_only"
	AuthenticationPolicyModeOff        = "off"
)

// What a policy that requires MFA does with a person who has no method that
// counts set up.
const (
	AuthenticationPolicyIfNoMethodSetUp  = "set_up"
	AuthenticationPolicyIfNoMethodRefuse = "refuse"
)

// What an extra condition does when it matches. A condition only tightens the
// policy: it never moves a person to another policy and never relaxes one.
const (
	AuthenticationPolicyOutcomeRequireMfa = "require_mfa"
	AuthenticationPolicyOutcomeRefuse     = "refuse"
)

const (
	AuthenticationPolicyNameMaxRunes       = 64
	AuthenticationPolicyExpressionMaxRunes = 4096
	AuthenticationPolicyMaxConditions      = 10
)

// ErrAuthenticationPolicyTier is returned for a policy that reads attributes,
// groups or email domains, or has extra conditions, under a license below
// Enterprise Advanced. Entry counts as Enterprise.
var ErrAuthenticationPolicyTier = errors.New("authentication policy needs an Enterprise Advanced license")

// AuthenticationPolicyProviderIds are the providers a policy can allow in
// Release 1A: the built-in ones.
var AuthenticationPolicyProviderIds = []string{
	SignInProviderEmail, SignInProviderLdap, SignInProviderSaml, SignInProviderOpenId,
	SignInProviderGitLab, SignInProviderGoogle, SignInProviderOffice365, SignInProviderMagicLink,
}

// AuthenticationPolicyMfaMethods are the MFA methods a policy can count in
// Release 1A. Passkeys arrive with Release 1B.
var AuthenticationPolicyMfaMethods = []string{SignInMfaTOTP, SignInMfaProvider}

// AuthenticationPolicyCondition is an extra condition of a policy: an
// expression on the sign-in, such as its network address or client, and what
// happens when it matches.
type AuthenticationPolicyCondition struct {
	Expression string `json:"expression"`
	Outcome    string `json:"outcome"`
}

// AuthenticationPolicy decides how the people it matches may sign in. Policies
// are checked in Position order; the Default policy matches everyone else.
type AuthenticationPolicy struct {
	Id                 string                          `json:"id"`
	Name               string                          `json:"name"`
	Position           int                             `json:"position"`
	Mode               string                          `json:"mode"`
	BuiltIn            string                          `json:"built_in"`
	Who                string                          `json:"who"`
	NamedAccountIds    StringArray                     `json:"named_account_ids"`
	ExtraConditions    []AuthenticationPolicyCondition `json:"extra_conditions"`
	MfaRequired        bool                            `json:"mfa_required"`
	MfaMethods         StringArray                     `json:"mfa_methods"`
	IfNoMethod         string                          `json:"if_no_method"`
	AllowedProviderIds StringArray                     `json:"allowed_provider_ids"`
	SessionPolicyId    string                          `json:"session_policy_id"`
	Settings           AuthenticationPolicySettings    `json:"settings"`
	CreateAt           int64                           `json:"create_at"`
	UpdateAt           int64                           `json:"update_at"`
}

// AuthenticationPolicySettings holds what a built-in policy keeps that has no
// column of its own. For the Default policy it is the MFA page.
type AuthenticationPolicySettings struct {
	EnableMultifactorAuthentication       *bool `json:"enable_multifactor_authentication,omitempty"`
	EnforceMultifactorAuthentication      *bool `json:"enforce_multifactor_authentication,omitempty"`
	GuestEnforceMultifactorAuthentication *bool `json:"guest_enforce_multifactor_authentication,omitempty"`
	// AskMfaAfterSingleSignOn has the Default policy also ask single sign-on
	// sign-ins for MFA. It is never stored: config holds it.
	AskMfaAfterSingleSignOn *bool `json:"ask_mfa_after_single_sign_on,omitempty"`
}

// SessionPolicy sets the limits of the sessions it applies to. A nil limit is
// not set by this policy.
type SessionPolicy struct {
	Id                        string `json:"id"`
	Name                      string `json:"name"`
	BuiltIn                   string `json:"built_in"`
	MaxLengthWebHours         *int   `json:"max_length_web_hours"`
	MaxLengthDesktopHours     *int   `json:"max_length_desktop_hours"`
	MaxLengthMobileHours      *int   `json:"max_length_mobile_hours"`
	IdleTimeoutMinutes        *int   `json:"idle_timeout_minutes"`
	ExtendWithActivity        *bool  `json:"extend_with_activity"`
	TerminateOnPasswordChange *bool  `json:"terminate_on_password_change"`
	MaxAgeHours               *int   `json:"max_age_hours"`
	MaxConcurrentSessions     *int   `json:"max_concurrent_sessions"`
	WhenLimitReached          string `json:"when_limit_reached"`
	AccessTokens              string `json:"access_tokens"`
	CreateAt                  int64  `json:"create_at"`
	UpdateAt                  int64  `json:"update_at"`
	// EnvironmentOverrides names the settings an environment variable sets,
	// which win over what the policy stores. It is never stored.
	EnvironmentOverrides []string `json:"environment_overrides,omitempty" db:"-"`
}

// BuiltInAuthenticationPolicies are the rows seeded for the built-in
// authentication policies. Emergency access starts off and names nobody.
func BuiltInAuthenticationPolicies() []*AuthenticationPolicy {
	now := GetMillis()
	return []*AuthenticationPolicy{
		{
			Id:       NewId(),
			Name:     "Emergency access",
			Position: 0,
			Mode:     AuthenticationPolicyModeOff,
			BuiltIn:  AuthenticationPolicyBuiltInEmergencyAccess,
			CreateAt: now,
			UpdateAt: now,
		},
		{
			Id:       NewId(),
			Name:     "Default",
			Position: 1,
			Mode:     AuthenticationPolicyModeEnforced,
			BuiltIn:  AuthenticationPolicyBuiltInDefault,
			CreateAt: now,
			UpdateAt: now,
		},
	}
}

// BuiltInSessionPolicies are the rows seeded for the built-in session
// policies. Their limits are filled by the settings copy.
func BuiltInSessionPolicies() []*SessionPolicy {
	now := GetMillis()
	return []*SessionPolicy{
		{Id: NewId(), Name: "Default", BuiltIn: SessionPolicyBuiltInDefault, CreateAt: now, UpdateAt: now},
		{Id: NewId(), Name: "Single sign-on", BuiltIn: SessionPolicyBuiltInSSO, CreateAt: now, UpdateAt: now},
	}
}

// AuthenticationPolicyOrder is the new order of the policies an admin created.
// Emergency access stays first and Default last.
type AuthenticationPolicyOrder struct {
	Ids []string `json:"ids"`
}

// IsValid checks a policy an admin created. Expressions are checked by the
// server, which knows the license.
func (p *AuthenticationPolicy) IsValid() *AppError {
	if !IsValidId(p.Id) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.id.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if p.BuiltIn != "" {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.built_in.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if name := strings.TrimSpace(p.Name); name == "" || name != p.Name || utf8.RuneCountInString(name) > AuthenticationPolicyNameMaxRunes {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.name.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !slices.Contains([]string{AuthenticationPolicyModeEnforced, AuthenticationPolicyModeReportOnly, AuthenticationPolicyModeOff}, p.Mode) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.mode.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !validPolicyExpression(p.Who) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.who.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if len(p.NamedAccountIds) > 0 {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.named_account_ids.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if len(p.ExtraConditions) > AuthenticationPolicyMaxConditions {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.extra_conditions.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	for _, c := range p.ExtraConditions {
		if !validPolicyExpression(c.Expression) ||
			(c.Outcome != AuthenticationPolicyOutcomeRequireMfa && c.Outcome != AuthenticationPolicyOutcomeRefuse) {
			return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.extra_conditions.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	}
	if !validPolicyList(p.MfaMethods, AuthenticationPolicyMfaMethods) || (p.MfaRequired && len(p.MfaMethods) == 0) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.mfa_methods.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	switch p.IfNoMethod {
	case AuthenticationPolicyIfNoMethodSetUp, AuthenticationPolicyIfNoMethodRefuse:
	case "":
		if p.MfaRequired {
			return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.if_no_method.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	default:
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.if_no_method.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if len(p.AllowedProviderIds) == 0 || !validPolicyList(p.AllowedProviderIds, AuthenticationPolicyProviderIds) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.allowed_provider_ids.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if p.SessionPolicyId != "" && !IsValidId(p.SessionPolicyId) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.session_policy_id.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if p.Settings != (AuthenticationPolicySettings{}) {
		return NewAppError("AuthenticationPolicy.IsValid", "model.authentication_policy.is_valid.settings.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	return nil
}

func (p *AuthenticationPolicy) Auditable() map[string]any {
	return map[string]any{
		"id":                   p.Id,
		"name":                 p.Name,
		"position":             p.Position,
		"mode":                 p.Mode,
		"built_in":             p.BuiltIn,
		"who":                  p.Who,
		"named_account_ids":    p.NamedAccountIds,
		"extra_conditions":     p.ExtraConditions,
		"mfa_required":         p.MfaRequired,
		"mfa_methods":          p.MfaMethods,
		"if_no_method":         p.IfNoMethod,
		"allowed_provider_ids": p.AllowedProviderIds,
		"session_policy_id":    p.SessionPolicyId,
	}
}

// RequiresMfa reports whether the policy, or any of its extra conditions, can
// ask for MFA.
func (p *AuthenticationPolicy) RequiresMfa() bool {
	return p.MfaRequired || slices.ContainsFunc(p.ExtraConditions, func(c AuthenticationPolicyCondition) bool {
		return c.Outcome == AuthenticationPolicyOutcomeRequireMfa
	})
}

// OnlyTurnsOff reports whether p is old with its mode changed to off and
// nothing else, which an expired or lower license still allows.
func (p *AuthenticationPolicy) OnlyTurnsOff(old *AuthenticationPolicy) bool {
	if p.Mode != AuthenticationPolicyModeOff {
		return false
	}
	off := old.Clone()
	off.Mode = AuthenticationPolicyModeOff
	return p.equalSettings(off)
}

func (p *AuthenticationPolicy) equalSettings(o *AuthenticationPolicy) bool {
	return p.Name == o.Name && p.Mode == o.Mode && p.Who == o.Who && p.MfaRequired == o.MfaRequired &&
		p.IfNoMethod == o.IfNoMethod && p.SessionPolicyId == o.SessionPolicyId && p.Settings.equal(o.Settings) &&
		slices.Equal(p.NamedAccountIds, o.NamedAccountIds) && slices.Equal(p.ExtraConditions, o.ExtraConditions) &&
		slices.Equal(p.MfaMethods, o.MfaMethods) && slices.Equal(p.AllowedProviderIds, o.AllowedProviderIds)
}

func (p *AuthenticationPolicy) Clone() *AuthenticationPolicy {
	c := *p
	c.NamedAccountIds = slices.Clone(p.NamedAccountIds)
	c.ExtraConditions = slices.Clone(p.ExtraConditions)
	c.MfaMethods = slices.Clone(p.MfaMethods)
	c.AllowedProviderIds = slices.Clone(p.AllowedProviderIds)
	c.Settings = p.Settings.Clone()
	return &c
}

func (s AuthenticationPolicySettings) Clone() AuthenticationPolicySettings {
	clonePtr := func(b *bool) *bool {
		if b == nil {
			return nil
		}
		v := *b
		return &v
	}
	return AuthenticationPolicySettings{
		EnableMultifactorAuthentication:       clonePtr(s.EnableMultifactorAuthentication),
		EnforceMultifactorAuthentication:      clonePtr(s.EnforceMultifactorAuthentication),
		GuestEnforceMultifactorAuthentication: clonePtr(s.GuestEnforceMultifactorAuthentication),
	}
}

func (s AuthenticationPolicySettings) equal(o AuthenticationPolicySettings) bool {
	eq := func(a, b *bool) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return eq(s.EnableMultifactorAuthentication, o.EnableMultifactorAuthentication) &&
		eq(s.EnforceMultifactorAuthentication, o.EnforceMultifactorAuthentication) &&
		eq(s.GuestEnforceMultifactorAuthentication, o.GuestEnforceMultifactorAuthentication)
}

func validPolicyExpression(expr string) bool {
	return strings.TrimSpace(expr) != "" && utf8.RuneCountInString(expr) <= AuthenticationPolicyExpressionMaxRunes
}

// validPolicyList reports whether list holds only values from allowed, each
// once.
func validPolicyList(list, allowed []string) bool {
	for i, v := range list {
		if !slices.Contains(allowed, v) || slices.Contains(list[:i], v) {
			return false
		}
	}
	return true
}
