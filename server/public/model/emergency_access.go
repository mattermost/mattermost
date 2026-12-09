// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"crypto/sha256"
	"net/http"
	"slices"
	"time"
)

const (
	// EmergencyAccessSessionHours is the fixed length of an emergency access
	// session. It is not a setting and is never extended.
	EmergencyAccessSessionHours = 1

	EmergencyAccessMaxAccounts = 20

	EmergencySetupLinkLifetime    = 15 * time.Minute
	EmergencySetupConfirmLifetime = 10 * time.Minute
	EmergencySetupTokenBytes      = 32

	EmergencySignInPagePath = "/login/emergency"
	EmergencySetupPagePath  = "/login/emergency/setup"
)

// EmergencySetupLink is a one-time link a system admin issues for an account
// named in the Emergency access policy. It only sets up the account's
// authenticator app: it never signs anyone in and never sets a password. Id
// and ConfirmDigest are digests; the tokens themselves are never stored.
// IssuedBy is empty for a link issued in local mode.
type EmergencySetupLink struct {
	Id               string
	UserId           string
	IssuedBy         string
	CreateAt         int64
	ExpiresAt        int64
	UsedAt           int64
	ConfirmDigest    string
	ConfirmExpiresAt int64
}

func (l *EmergencySetupLink) IsValid() *AppError {
	if len(l.Id) != sha256.Size*2 {
		return NewAppError("EmergencySetupLink.IsValid", "model.emergency_setup_link.is_valid.id.app_error", nil, "", http.StatusBadRequest)
	}
	if !IsValidId(l.UserId) || (l.IssuedBy != "" && !IsValidId(l.IssuedBy)) {
		return NewAppError("EmergencySetupLink.IsValid", "model.emergency_setup_link.is_valid.user_id.app_error", nil, "", http.StatusBadRequest)
	}
	if l.ExpiresAt <= l.CreateAt || l.ExpiresAt-l.CreateAt > EmergencySetupLinkLifetime.Milliseconds() {
		return NewAppError("EmergencySetupLink.IsValid", "model.emergency_setup_link.is_valid.expires_at.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

// EmergencyAccessPolicyPatch is what a system admin may change in the
// Emergency access policy. Username and password is always allowed, whether
// listed or not.
type EmergencyAccessPolicyPatch struct {
	Mode               string   `json:"mode"`
	NamedAccountIds    []string `json:"named_account_ids"`
	AllowedProviderIds []string `json:"allowed_provider_ids"`
}

func (p *EmergencyAccessPolicyPatch) IsValid() *AppError {
	if p.Mode != AuthenticationPolicyModeEnforced && p.Mode != AuthenticationPolicyModeOff {
		return NewAppError("EmergencyAccessPolicyPatch.IsValid", "model.emergency_access_policy.is_valid.mode.app_error", nil, "", http.StatusBadRequest)
	}
	if len(p.NamedAccountIds) > EmergencyAccessMaxAccounts {
		return NewAppError("EmergencyAccessPolicyPatch.IsValid", "model.emergency_access_policy.is_valid.named_account_ids.app_error", map[string]any{"Max": EmergencyAccessMaxAccounts}, "", http.StatusBadRequest)
	}
	for i, id := range p.NamedAccountIds {
		if !IsValidId(id) || slices.Contains(p.NamedAccountIds[:i], id) {
			return NewAppError("EmergencyAccessPolicyPatch.IsValid", "model.emergency_access_policy.is_valid.named_account_ids.app_error", map[string]any{"Max": EmergencyAccessMaxAccounts}, "", http.StatusBadRequest)
		}
	}
	if !validPolicyList(p.AllowedProviderIds, AuthenticationPolicyProviderIds) {
		return NewAppError("EmergencyAccessPolicyPatch.IsValid", "model.emergency_access_policy.is_valid.allowed_provider_ids.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

// ApplyTo returns policy with the patch applied. Username and password is put
// first in the allowed providers, and an authenticator app is the second step
// that counts.
func (p *EmergencyAccessPolicyPatch) ApplyTo(policy *AuthenticationPolicy) *AuthenticationPolicy {
	patched := policy.Clone()
	patched.Mode = p.Mode
	patched.NamedAccountIds = slices.Clone(p.NamedAccountIds)
	patched.AllowedProviderIds = StringArray{SignInProviderEmail}
	for _, id := range p.AllowedProviderIds {
		if id != SignInProviderEmail {
			patched.AllowedProviderIds = append(patched.AllowedProviderIds, id)
		}
	}
	patched.MfaRequired = true
	patched.MfaMethods = StringArray{SignInMfaTOTP}
	patched.IfNoMethod = AuthenticationPolicyIfNoMethodRefuse
	return patched
}

// EmergencyAccessAccount is an account named in the Emergency access policy
// and whether it can use it: it has a password of its own and an
// authenticator app, and is active.
type EmergencyAccessAccount struct {
	UserId           string `json:"user_id"`
	Username         string `json:"username"`
	Active           bool   `json:"active"`
	HasPassword      bool   `json:"has_password"`
	AuthenticatorApp bool   `json:"authenticator_app"`
	Ready            bool   `json:"ready"`
}

// EmergencySetupLinkIssue is returned once, to the system admin who issued the
// link, to hand over.
type EmergencySetupLinkIssue struct {
	Link      string `json:"link"`
	ExpiresAt int64  `json:"expires_at"`
}

type EmergencySetupRedeem struct {
	Token string `json:"token"`
}

// EmergencySetupStart is the authenticator app set-up a redeemed link opens.
// ConfirmToken turns the app on with a code from it.
type EmergencySetupStart struct {
	Secret           string `json:"secret"`
	QRCode           string `json:"qr_code"`
	ConfirmToken     string `json:"confirm_token"`
	ConfirmExpiresAt int64  `json:"confirm_expires_at"`
}

type EmergencySetupConfirm struct {
	ConfirmToken string `json:"confirm_token"`
	Code         string `json:"code"`
}

// EmergencySignIn is a sign-in at the emergency access link.
type EmergencySignIn struct {
	LoginId  string `json:"login_id"`
	Password string `json:"password"`
	Token    string `json:"token"`
	DeviceId string `json:"device_id"`
}
