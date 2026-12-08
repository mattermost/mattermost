// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import "slices"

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
)

// Outcomes of the OpenID Connect ID token check at sign-in. Empty for a
// provider that issues no ID token.
const (
	IdTokenCheckVerified     = "verified"
	IdTokenCheckUnverifiable = "unverifiable"
	IdTokenCheckFailed       = "failed"
)

// SignInRecord is how a session signed in. Only the server writes it, from
// what it verified itself; nothing a client sends is copied into it.
type SignInRecord struct {
	IdentityId        string
	ProviderId        string
	CredentialType    string
	MfaMethod         string
	IdTokenCheck      string
	ProviderSessionId string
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
	}
}

// SetSignInRecord stamps the record, with signedInAt in milliseconds. A
// provider session reference too long to store is dropped: it only serves
// signing out at the provider, which must not cost the sign-in.
func (s *Session) SetSignInRecord(r SignInRecord, signedInAt int64) {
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
	s.SignedInAt = signedInAt
}

// ClearSignInRecord removes a record that did not come from the server, such
// as one on a session a plugin built.
func (s *Session) ClearSignInRecord() {
	s.SetSignInRecord(SignInRecord{}, 0)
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
