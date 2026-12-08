// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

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

// AuthenticationPolicy decides how the people it matches may sign in. Policies
// are checked in Position order; the Default policy matches everyone else.
type AuthenticationPolicy struct {
	Id                 string                       `json:"id"`
	Name               string                       `json:"name"`
	Position           int                          `json:"position"`
	Mode               string                       `json:"mode"`
	BuiltIn            string                       `json:"built_in"`
	Who                string                       `json:"who"`
	NamedAccountIds    StringArray                  `json:"named_account_ids"`
	ExtraConditions    StringArray                  `json:"extra_conditions"`
	MfaRequired        bool                         `json:"mfa_required"`
	MfaMethods         StringArray                  `json:"mfa_methods"`
	IfNoMethod         string                       `json:"if_no_method"`
	AllowedProviderIds StringArray                  `json:"allowed_provider_ids"`
	SessionPolicyId    string                       `json:"session_policy_id"`
	Settings           AuthenticationPolicySettings `json:"settings"`
	CreateAt           int64                        `json:"create_at"`
	UpdateAt           int64                        `json:"update_at"`
}

// AuthenticationPolicySettings holds what a built-in policy keeps that has no
// column of its own. For the Default policy it is the MFA page.
type AuthenticationPolicySettings struct {
	EnableMultifactorAuthentication       *bool `json:"enable_multifactor_authentication,omitempty"`
	EnforceMultifactorAuthentication      *bool `json:"enforce_multifactor_authentication,omitempty"`
	GuestEnforceMultifactorAuthentication *bool `json:"guest_enforce_multifactor_authentication,omitempty"`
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
