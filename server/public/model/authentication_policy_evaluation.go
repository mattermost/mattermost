// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"errors"
	"net/http"
	"slices"
)

// Why a policy refuses a sign-in. Each is given only after the credentials
// were verified.
const (
	AuthenticationPolicyRefusalProviderNotAllowed = "provider_not_allowed"
	AuthenticationPolicyRefusalConditionRefused   = "condition_refused"
	AuthenticationPolicyRefusalMfaMethodMissing   = "mfa_method_missing"
)

// Clients a sign-in comes from, as extra conditions read them in
// signin.client.
const (
	AuthenticationPolicyClientWeb     = "web"
	AuthenticationPolicyClientDesktop = "desktop"
	AuthenticationPolicyClientMobile  = "mobile"
)

// Warnings of a simulation.
const (
	AuthenticationPolicyWarningNeverApplies     = "never_applies"
	AuthenticationPolicyWarningHidden           = "hidden"
	AuthenticationPolicyWarningHidesStricter    = "hides_stricter"
	AuthenticationPolicyWarningAdminsLockedOut  = "admins_locked_out"
	AuthenticationPolicyWarningNoEmergencyReady = "no_emergency_account_ready"
)

const (
	AuthenticationPolicySimulationMaxUserIds = 200
	AuthenticationPolicySimulationMaxUsers   = 5000
)

// ErrAuthenticationPoliciesNotReady is returned when the policy list cannot
// decide a sign-in, such as when a built-in policy is missing. Sign-ins that
// need a decision are refused.
var ErrAuthenticationPoliciesNotReady = errors.New("authentication policies are not ready")

// AuthenticationPolicySignIn is what extra conditions and the provider check
// read about a sign-in. The server fills it from the request, never from what
// a client says about itself.
type AuthenticationPolicySignIn struct {
	ProviderId string `json:"provider_id"`
	IPAddress  string `json:"ip_address"`
	Client     string `json:"client"`
	Browser    string `json:"browser"`
}

// AuthenticationPolicyRequest asks which policy decides a sign-in. Subject is
// the verified user, with roles, groups and attributes filled.
type AuthenticationPolicyRequest struct {
	Subject Subject                    `json:"subject"`
	SignIn  AuthenticationPolicySignIn `json:"sign_in"`
}

// AuthenticationPolicyOutcome is what one policy asks of a sign-in.
type AuthenticationPolicyOutcome struct {
	PolicyId        string   `json:"policy_id"`
	PolicyName      string   `json:"policy_name"`
	BuiltIn         string   `json:"built_in"`
	Refusal         string   `json:"refusal"`
	MfaRequired     bool     `json:"mfa_required"`
	MfaMethods      []string `json:"mfa_methods"`
	IfNoMethod      string   `json:"if_no_method"`
	SessionPolicyId string   `json:"session_policy_id"`
	// Error is set on a report-only outcome that could not be worked out. It
	// never affects the sign-in.
	Error string `json:"error,omitempty"`
}

// AuthenticationPolicyVerdict is the deciding policy's outcome, with what each
// report-only policy above it would have asked.
type AuthenticationPolicyVerdict struct {
	AuthenticationPolicyOutcome
	ReportOnly []AuthenticationPolicyOutcome `json:"report_only"`
}

// AuthenticationPolicyMfaMethodSetUp tells whether a person has a method that
// counts. A provider's MFA counts only when the provider reports it.
type AuthenticationPolicyMfaMethodSetUp struct {
	Totp        bool `json:"totp"`
	ProviderMfa bool `json:"provider_mfa"`
}

// HasMethod reports whether one of methods is set up.
func (s AuthenticationPolicyMfaMethodSetUp) HasMethod(methods []string) bool {
	return (s.Totp && slices.Contains(methods, SignInMfaTOTP)) ||
		(s.ProviderMfa && slices.Contains(methods, SignInMfaProvider))
}

// AuthenticationPolicySimulationUser is one person to simulate. In Release 1A
// an account has one sign-in method, ProviderId.
type AuthenticationPolicySimulationUser struct {
	Subject     Subject                            `json:"subject"`
	ProviderId  string                             `json:"provider_id"`
	HasPassword bool                               `json:"has_password"`
	MfaSetUp    AuthenticationPolicyMfaMethodSetUp `json:"mfa_set_up"`
}

// AuthenticationPolicySimulationResult is the verdict for one person. Refusal
// includes mfa_method_missing for a person a policy would refuse for want of a
// method.
type AuthenticationPolicySimulationResult struct {
	UserId  string                       `json:"user_id"`
	Verdict *AuthenticationPolicyVerdict `json:"verdict,omitempty"`
	Refusal string                       `json:"refusal"`
	SetUp   bool                         `json:"set_up"`
	Error   string                       `json:"error,omitempty"`
}

// AuthenticationPolicySimulationCounts counts the people of one policy.
// Matches counts whom "who" matches, Decides whom the policy decides for, and
// ReportOnly whom a report-only policy would decide for. The refusal counts
// are of the people it decides for, or would decide for when report only.
type AuthenticationPolicySimulationCounts struct {
	PolicyId           string         `json:"policy_id"`
	Matches            int            `json:"matches"`
	Decides            int            `json:"decides"`
	ReportOnly         int            `json:"report_only"`
	ProviderRefusals   int            `json:"provider_refusals"`
	ConditionRefusals  int            `json:"condition_refusals"`
	MfaMissingRefusals int            `json:"mfa_missing_refusals"`
	MfaSetUps          int            `json:"mfa_set_ups"`
	TakenBy            map[string]int `json:"taken_by"`
}

// AuthenticationPolicySimulationWarning is a problem the simulation found.
// OtherPolicyId is the policy above that takes this one's people.
type AuthenticationPolicySimulationWarning struct {
	Kind          string `json:"kind"`
	PolicyId      string `json:"policy_id,omitempty"`
	OtherPolicyId string `json:"other_policy_id,omitempty"`
	Count         int    `json:"count"`
}

// AuthenticationPolicySimulation is the result of "Test with users". Without
// a sign-in to test, extra conditions are not checked.
type AuthenticationPolicySimulation struct {
	Users                  []AuthenticationPolicySimulationResult  `json:"users"`
	Policies               []AuthenticationPolicySimulationCounts  `json:"policies"`
	Warnings               []AuthenticationPolicySimulationWarning `json:"warnings"`
	ConditionsChecked      bool                                    `json:"conditions_checked"`
	SystemAdmins           int                                     `json:"system_admins"`
	SystemAdminsRefused    int                                     `json:"system_admins_refused"`
	EmergencyAccountsReady int                                     `json:"emergency_accounts_ready"`
	Truncated              bool                                    `json:"truncated"`
}

// AuthenticationPolicySimulationRequest asks for a simulation. Policy, when
// set, is a draft tested in place of the saved policy with its id, or above
// Default when it has none. Without UserIds, every active person is tested, up
// to AuthenticationPolicySimulationMaxUsers.
type AuthenticationPolicySimulationRequest struct {
	Policy  *AuthenticationPolicy       `json:"policy,omitempty"`
	UserIds []string                    `json:"user_ids"`
	SignIn  *AuthenticationPolicySignIn `json:"sign_in,omitempty"`
}

func (r *AuthenticationPolicySimulationRequest) IsValid() *AppError {
	if len(r.UserIds) > AuthenticationPolicySimulationMaxUserIds {
		return NewAppError("AuthenticationPolicySimulationRequest.IsValid", "model.authentication_policy_simulation.is_valid.user_ids.app_error", map[string]any{"Max": AuthenticationPolicySimulationMaxUserIds}, "", http.StatusBadRequest)
	}
	for _, id := range r.UserIds {
		if !IsValidId(id) {
			return NewAppError("AuthenticationPolicySimulationRequest.IsValid", "model.authentication_policy_simulation.is_valid.user_ids.app_error", map[string]any{"Max": AuthenticationPolicySimulationMaxUserIds}, "", http.StatusBadRequest)
		}
	}
	return nil
}

// SignInProviderOfAccount is the provider of an account's one sign-in method
// in Release 1A.
func SignInProviderOfAccount(user *User) string {
	if user.AuthService == "" {
		return SignInProviderEmail
	}
	return user.AuthService
}
