// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSignInProviderOfAccount(t *testing.T) {
	for authService, provider := range map[string]string{
		"":                       SignInProviderEmail,
		UserAuthServiceEmail:     SignInProviderEmail,
		UserAuthServiceLdap:      SignInProviderLdap,
		UserAuthServiceSaml:      SignInProviderSaml,
		ServiceOpenid:            SignInProviderOpenId,
		ServiceGitlab:            SignInProviderGitLab,
		UserAuthServiceMagicLink: SignInProviderMagicLink,
	} {
		assert.Equal(t, provider, SignInProviderOfAccount(&User{AuthService: authService}), authService)
	}
}

func TestAuthenticationPolicyMfaMethodSetUpHasMethod(t *testing.T) {
	for name, tc := range map[string]struct {
		setUp   AuthenticationPolicyMfaMethodSetUp
		methods []string
		has     bool
	}{
		"nothing set up":                           {methods: AuthenticationPolicyMfaMethods},
		"an authenticator app that counts":         {setUp: AuthenticationPolicyMfaMethodSetUp{Totp: true}, methods: []string{SignInMfaTOTP}, has: true},
		"an authenticator app that does not count": {setUp: AuthenticationPolicyMfaMethodSetUp{Totp: true}, methods: []string{SignInMfaProvider}},
		"provider MFA that counts":                 {setUp: AuthenticationPolicyMfaMethodSetUp{ProviderMfa: true}, methods: AuthenticationPolicyMfaMethods, has: true},
		"provider MFA that does not count":         {setUp: AuthenticationPolicyMfaMethodSetUp{ProviderMfa: true}, methods: []string{SignInMfaTOTP}},
		"no methods count":                         {setUp: AuthenticationPolicyMfaMethodSetUp{Totp: true, ProviderMfa: true}},
	} {
		assert.Equal(t, tc.has, tc.setUp.HasMethod(tc.methods), name)
	}
}

func TestAuthenticationPolicySimulationRequestIsValid(t *testing.T) {
	many := make([]string, AuthenticationPolicySimulationMaxUserIds+1)
	for i := range many {
		many[i] = NewId()
	}
	for name, tc := range map[string]struct {
		ids   []string
		valid bool
	}{
		"everyone":      {valid: true},
		"named people":  {ids: []string{NewId(), NewId()}, valid: true},
		"the most":      {ids: many[:AuthenticationPolicySimulationMaxUserIds], valid: true},
		"too many":      {ids: many},
		"a bad user id": {ids: []string{NewId(), "nope"}},
	} {
		err := (&AuthenticationPolicySimulationRequest{UserIds: tc.ids}).IsValid()
		if tc.valid {
			assert.Nil(t, err, name)
		} else if assert.NotNil(t, err, name) {
			assert.Equal(t, "model.authentication_policy_simulation.is_valid.user_ids.app_error", err.Id, name)
		}
	}
}
