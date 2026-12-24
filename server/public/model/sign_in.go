// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"slices"
	"strconv"
)

// Built-in sign-in provider IDs. They never change, since sessions and, from
// Release 1B, identities and the account's sign-in service refer to them.
const (
	SignInProviderEmail     = "email"
	SignInProviderLdap      = "ldap"
	SignInProviderSaml      = "saml"
	SignInProviderOpenId    = "openid"
	SignInProviderGitLab    = "gitlab"
	SignInProviderGoogle    = "google"
	SignInProviderOffice365 = "office365"
	SignInProviderMagicLink = "magic_link"
	SignInProviderPasskey   = "passkey"

	// Paths that create a session without being a provider.
	SignInProviderIntune      = "intune"
	SignInProviderCloud       = "cws"
	SignInProviderPlugin      = "plugin"
	SignInProviderAccessToken = "access_token"
	SignInProviderOAuthApp    = "oauth_app"
)

const (
	SignInCredentialPassword     = "password"
	SignInCredentialSSO          = "sso"
	SignInCredentialMagicLink    = "magic_link"
	SignInCredentialPasskey      = "passkey"
	SignInCredentialDesktopToken = "desktop_token"
	SignInCredentialIntune       = "intune"
	SignInCredentialCloudToken   = "cloud_token"
	SignInCredentialPlugin       = "plugin"
	SignInCredentialAccessToken  = "access_token"
	SignInCredentialOAuthToken   = "oauth_token"
)

const (
	SignInMfaNone     = "none"
	SignInMfaTOTP     = "totp"
	SignInMfaProvider = "provider"
	SignInMfaPasskey  = "passkey"
)

// Outcomes of the OpenID Connect ID token check at sign-in. Empty for a
// provider that issues no ID token.
const (
	IdTokenCheckVerified     = "verified"
	IdTokenCheckUnverifiable = "unverifiable"
	IdTokenCheckFailed       = "failed"
)

// Session attributes the server derives from the sign-in record, read in rules
// as user.session.<name>. They are not session attribute fields: no client can
// send them, and they are on every session while the MultiAuthPolicy flag is on.
const (
	SessionSignInAttributeProvider       = "provider"
	SessionSignInAttributeCredentialType = "credential_type"
	SessionSignInAttributeMfaUsed        = "mfa_used"
	SessionSignInAttributeMfaMethod      = "mfa_method"
	SessionSignInAttributeSignedInAt     = "signed_in_at"
)

// SessionSignInRuleAttributes are the sign-in attributes a rule may read.
// signed_in_at is withheld until step-up lets a session that signed in too
// long ago prove itself again in place.
var SessionSignInRuleAttributes = []string{
	SessionSignInAttributeProvider,
	SessionSignInAttributeCredentialType,
	SessionSignInAttributeMfaUsed,
	SessionSignInAttributeMfaMethod,
}

// SessionSignInMfaMethods are the MFA methods a session can have proven, from
// the weakest a rule could ask for.
var SessionSignInMfaMethods = []string{SignInMfaTOTP, SignInMfaProvider, SignInMfaPasskey}

func IsSessionSignInAttribute(name string) bool {
	return name == SessionSignInAttributeSignedInAt || slices.Contains(SessionSignInRuleAttributes, name)
}

// SignInAttributes returns the session's sign-in attributes. A session without
// a sign-in record proved no MFA; provider, credential type and sign-in time
// are left out, so any rule comparing them refuses it.
func (s *Session) SignInAttributes() map[string]any {
	mfaMethod := s.MfaMethod
	if !s.HasSignInRecord() || mfaMethod == "" {
		mfaMethod = SignInMfaNone
	}
	attrs := map[string]any{
		SessionSignInAttributeMfaUsed:   strconv.FormatBool(mfaMethod != SignInMfaNone),
		SessionSignInAttributeMfaMethod: mfaMethod,
	}
	if !s.HasSignInRecord() {
		return attrs
	}
	attrs[SessionSignInAttributeProvider] = s.ProviderId
	if s.CredentialType != "" {
		attrs[SessionSignInAttributeCredentialType] = s.CredentialType
	}
	if s.SignedInAt != 0 {
		attrs[SessionSignInAttributeSignedInAt] = s.SignedInAt
	}
	return attrs
}

// SignInRecord is how a session signed in. Only the server writes it, from
// what it verified itself; nothing a client sends is copied into it.
type SignInRecord struct {
	IdentityId        string `json:"identity_id,omitempty"`
	ProviderId        string `json:"provider_id"`
	CredentialType    string `json:"credential_type"`
	MfaMethod         string `json:"mfa_method"`
	IdTokenCheck      string `json:"id_token_check,omitempty"`
	ProviderSessionId string `json:"provider_session_id,omitempty"`
	// SignedInAt is in milliseconds. Zero means now, when the record is
	// stamped; a handoff such as the desktop token keeps the original time.
	SignedInAt int64 `json:"signed_in_at,omitempty"`
}

// SsoProviderIds are the built-in providers a person signs in to through a
// redirect, as an OAuth service name or "saml".
var SsoProviderIds = []string{SignInProviderSaml, SignInProviderOpenId, SignInProviderGitLab, SignInProviderGoogle, SignInProviderOffice365}

func IsSsoProviderId(id string) bool {
	return slices.Contains(SsoProviderIds, id)
}

// HasSignInRecord reports whether the session was created with the
// MultiAuthPolicy flag on. A session without one is checked as before.
func (s *Session) HasSignInRecord() bool {
	return s.ProviderId != ""
}

func (s *Session) SignInRecord() SignInRecord {
	return SignInRecord{
		IdentityId:        s.IdentityId,
		ProviderId:        s.ProviderId,
		CredentialType:    s.CredentialType,
		MfaMethod:         s.MfaMethod,
		IdTokenCheck:      s.IdTokenCheck,
		ProviderSessionId: s.ProviderSessionId,
		SignedInAt:        s.SignedInAt,
	}
}

// SetSignInRecord stamps the record. A provider session reference too long to
// store is dropped: it only serves signing out at the provider, which must not
// cost the sign-in.
func (s *Session) SetSignInRecord(r SignInRecord) {
	s.IdentityId = r.IdentityId
	s.ProviderId = r.ProviderId
	s.CredentialType = r.CredentialType
	s.MfaMethod = r.MfaMethod
	if s.MfaMethod == "" {
		s.MfaMethod = SignInMfaNone
	}
	s.IdTokenCheck = r.IdTokenCheck
	s.ProviderSessionId = r.ProviderSessionId
	if len(s.ProviderSessionId) > sessionProviderSessionMaxLength {
		s.ProviderSessionId = ""
	}
	s.SignedInAt = r.SignedInAt
}

// ClearSignInRecord removes a record that did not come from the server, such
// as one on a session a plugin built.
func (s *Session) ClearSignInRecord() {
	s.SetSignInRecord(SignInRecord{})
	s.MfaMethod = ""
	s.AuthPolicyId = ""
	s.SessionPolicyId = ""
	s.ConfirmedAt = 0
}

// ProviderMfaMapping lists the values a provider reports when the person did
// MFA there: SAML authentication contexts, OpenID Connect acr and amr.
type ProviderMfaMapping struct {
	Acr          []string `json:"acr"`
	Amr          []string `json:"amr"`
	AuthnContext []string `json:"authn_context"`
}

// IdTokenCheckStats counts a provider's sign-ins whose ID token did not
// verify, with when and why it last happened.
type IdTokenCheckStats struct {
	Failed                 int64  `json:"failed"`
	LastFailedAt           int64  `json:"last_failed_at,omitempty"`
	LastFailedReason       string `json:"last_failed_reason,omitempty"`
	Unverifiable           int64  `json:"unverifiable"`
	LastUnverifiableAt     int64  `json:"last_unverifiable_at,omitempty"`
	LastUnverifiableReason string `json:"last_unverifiable_reason,omitempty"`
}

// Add counts one sign-in whose ID token check had the result, at the time in
// milliseconds. Verified tokens are not counted.
func (s *IdTokenCheckStats) Add(check, reason string, at int64) {
	switch check {
	case IdTokenCheckFailed:
		s.Merge(&IdTokenCheckStats{Failed: 1, LastFailedAt: at, LastFailedReason: reason})
	case IdTokenCheckUnverifiable:
		s.Merge(&IdTokenCheckStats{Unverifiable: 1, LastUnverifiableAt: at, LastUnverifiableReason: reason})
	}
}

// Merge adds the counts of o, keeping whichever last occurrence is later.
func (s *IdTokenCheckStats) Merge(o *IdTokenCheckStats) {
	s.Failed += o.Failed
	if o.LastFailedAt >= s.LastFailedAt && o.Failed > 0 {
		s.LastFailedAt, s.LastFailedReason = o.LastFailedAt, o.LastFailedReason
	}
	s.Unverifiable += o.Unverifiable
	if o.LastUnverifiableAt >= s.LastUnverifiableAt && o.Unverifiable > 0 {
		s.LastUnverifiableAt, s.LastUnverifiableReason = o.LastUnverifiableAt, o.LastUnverifiableReason
	}
}
