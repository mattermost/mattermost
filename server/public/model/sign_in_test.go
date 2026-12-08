// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSessionSetSignInRecord(t *testing.T) {
	identity := NewId()
	tests := []struct {
		name   string
		record SignInRecord
		want   SignInRecord
	}{
		{
			name:   "full record",
			record: SignInRecord{IdentityId: identity, ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaProvider, ProviderSessionId: "idx-1"},
			want:   SignInRecord{IdentityId: identity, ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaProvider, ProviderSessionId: "idx-1"},
		},
		{
			name:   "missing MFA method records none",
			record: SignInRecord{ProviderId: SignInProviderEmail, CredentialType: SignInCredentialPassword},
			want:   SignInRecord{ProviderId: SignInProviderEmail, CredentialType: SignInCredentialPassword, MfaMethod: SignInMfaNone},
		},
		{
			name:   "provider session reference too long is dropped",
			record: SignInRecord{ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaNone, ProviderSessionId: strings.Repeat("x", 513)},
			want:   SignInRecord{ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaNone},
		},
		{
			name:   "OpenID Connect check outcome kept",
			record: SignInRecord{ProviderId: SignInProviderOpenId, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaNone, IdTokenCheck: IdTokenCheckVerified},
			want:   SignInRecord{ProviderId: SignInProviderOpenId, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaNone, IdTokenCheck: IdTokenCheckVerified},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &Session{Id: NewId(), Token: NewId(), UserId: NewId(), CreateAt: 1}
			tc.record.SignedInAt = 1234
			s.SetSignInRecord(tc.record)
			tc.want.SignedInAt = 1234
			assert.Equal(t, tc.want, s.SignInRecord())
			assert.True(t, s.HasSignInRecord())
			assert.Nil(t, s.IsValid())
		})
	}
}

func TestSessionClearSignInRecord(t *testing.T) {
	s := &Session{
		IdentityId:        NewId(),
		ProviderId:        SignInProviderSaml,
		CredentialType:    SignInCredentialSSO,
		MfaMethod:         SignInMfaProvider,
		IdTokenCheck:      IdTokenCheckVerified,
		ProviderSessionId: "idx",
		SignedInAt:        5,
		AuthPolicyId:      NewId(),
		SessionPolicyId:   NewId(),
		ConfirmedAt:       6,
	}
	s.ClearSignInRecord()
	assert.Equal(t, Session{}, *s)
	assert.False(t, s.HasSignInRecord())
}

func TestIsSsoProviderId(t *testing.T) {
	for _, id := range []string{SignInProviderSaml, SignInProviderOpenId, SignInProviderGitLab, SignInProviderGoogle, SignInProviderOffice365} {
		assert.True(t, IsSsoProviderId(id), id)
	}
	for _, id := range []string{"", SignInProviderEmail, SignInProviderLdap, SignInProviderMagicLink, SignInProviderPlugin, "SAML"} {
		assert.False(t, IsSsoProviderId(id), id)
	}
}

func TestIdTokenCheckStats(t *testing.T) {
	var stats IdTokenCheckStats
	stats.Add(IdTokenCheckVerified, "", 10)
	assert.Equal(t, IdTokenCheckStats{}, stats)

	stats.Add(IdTokenCheckFailed, "expired", 20)
	stats.Add(IdTokenCheckUnverifiable, "no keys", 30)
	stats.Merge(&IdTokenCheckStats{Failed: 2, LastFailedAt: 15, LastFailedReason: "older"})
	assert.Equal(t, IdTokenCheckStats{
		Failed: 3, LastFailedAt: 20, LastFailedReason: "expired",
		Unverifiable: 1, LastUnverifiableAt: 30, LastUnverifiableReason: "no keys",
	}, stats)

	stats.Merge(&IdTokenCheckStats{Unverifiable: 1, LastUnverifiableAt: 40, LastUnverifiableReason: "newer"})
	assert.Equal(t, int64(2), stats.Unverifiable)
	assert.Equal(t, "newer", stats.LastUnverifiableReason)
	assert.Equal(t, "expired", stats.LastFailedReason)
}

func TestSessionSignInAttributes(t *testing.T) {
	tests := []struct {
		name   string
		record *SignInRecord
		want   map[string]any
	}{
		{
			name: "no sign-in record",
			want: map[string]any{
				SessionSignInAttributeMfaUsed:   "false",
				SessionSignInAttributeMfaMethod: SignInMfaNone,
			},
		},
		{
			name:   "password without MFA",
			record: &SignInRecord{ProviderId: SignInProviderEmail, CredentialType: SignInCredentialPassword, SignedInAt: 7},
			want: map[string]any{
				SessionSignInAttributeProvider:       SignInProviderEmail,
				SessionSignInAttributeCredentialType: SignInCredentialPassword,
				SessionSignInAttributeMfaUsed:        "false",
				SessionSignInAttributeMfaMethod:      SignInMfaNone,
				SessionSignInAttributeSignedInAt:     int64(7),
			},
		},
		{
			name:   "SAML with MFA at the provider",
			record: &SignInRecord{ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO, MfaMethod: SignInMfaProvider, SignedInAt: 7},
			want: map[string]any{
				SessionSignInAttributeProvider:       SignInProviderSaml,
				SessionSignInAttributeCredentialType: SignInCredentialSSO,
				SessionSignInAttributeMfaUsed:        "true",
				SessionSignInAttributeMfaMethod:      SignInMfaProvider,
				SessionSignInAttributeSignedInAt:     int64(7),
			},
		},
		{
			name:   "OAuth app token",
			record: &SignInRecord{ProviderId: SignInProviderOAuthApp, CredentialType: SignInCredentialOAuthToken},
			want: map[string]any{
				SessionSignInAttributeProvider:       SignInProviderOAuthApp,
				SessionSignInAttributeCredentialType: SignInCredentialOAuthToken,
				SessionSignInAttributeMfaUsed:        "false",
				SessionSignInAttributeMfaMethod:      SignInMfaNone,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &Session{}
			if tc.record != nil {
				s.SetSignInRecord(*tc.record)
			}
			assert.Equal(t, tc.want, s.SignInAttributes())
		})
	}
}

func TestIsSessionSignInAttribute(t *testing.T) {
	for _, name := range []string{SessionSignInAttributeProvider, SessionSignInAttributeCredentialType, SessionSignInAttributeMfaUsed, SessionSignInAttributeMfaMethod, SessionSignInAttributeSignedInAt} {
		assert.True(t, IsSessionSignInAttribute(name), name)
	}
	assert.False(t, IsSessionSignInAttribute(SessionAttributesPropertyFieldOSPlatform))
}
