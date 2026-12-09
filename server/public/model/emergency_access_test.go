// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmergencySetupLinkIsValid(t *testing.T) {
	now := GetMillis()
	valid := func() *EmergencySetupLink {
		return &EmergencySetupLink{
			Id:        strings.Repeat("a", 64),
			UserId:    NewId(),
			IssuedBy:  NewId(),
			CreateAt:  now,
			ExpiresAt: now + EmergencySetupLinkLifetime.Milliseconds(),
		}
	}

	for name, tc := range map[string]struct {
		change func(*EmergencySetupLink)
		wantID string
	}{
		"valid":                   {change: func(*EmergencySetupLink) {}},
		"issued in local mode":    {change: func(l *EmergencySetupLink) { l.IssuedBy = "" }},
		"token instead of digest": {change: func(l *EmergencySetupLink) { l.Id = NewId() }, wantID: "model.emergency_setup_link.is_valid.id.app_error"},
		"no account":              {change: func(l *EmergencySetupLink) { l.UserId = "" }, wantID: "model.emergency_setup_link.is_valid.user_id.app_error"},
		"bad issuer":              {change: func(l *EmergencySetupLink) { l.IssuedBy = "admin" }, wantID: "model.emergency_setup_link.is_valid.user_id.app_error"},
		"already expired":         {change: func(l *EmergencySetupLink) { l.ExpiresAt = l.CreateAt }, wantID: "model.emergency_setup_link.is_valid.expires_at.app_error"},
		"lasts too long": {
			change: func(l *EmergencySetupLink) {
				l.ExpiresAt = l.CreateAt + (EmergencySetupLinkLifetime + time.Second).Milliseconds()
			},
			wantID: "model.emergency_setup_link.is_valid.expires_at.app_error",
		},
	} {
		t.Run(name, func(t *testing.T) {
			link := valid()
			tc.change(link)
			appErr := link.IsValid()
			if tc.wantID == "" {
				assert.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, tc.wantID, appErr.Id)
		})
	}
}

func TestEmergencyAccessPolicyPatchIsValid(t *testing.T) {
	tooMany := make([]string, EmergencyAccessMaxAccounts+1)
	for i := range tooMany {
		tooMany[i] = NewId()
	}
	id := NewId()

	for name, tc := range map[string]struct {
		patch  EmergencyAccessPolicyPatch
		wantID string
	}{
		"enforced":       {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeEnforced, NamedAccountIds: []string{id}, AllowedProviderIds: []string{SignInProviderSaml}}},
		"off":            {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeOff}},
		"report only":    {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeReportOnly}, wantID: "model.emergency_access_policy.is_valid.mode.app_error"},
		"too many":       {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeEnforced, NamedAccountIds: tooMany}, wantID: "model.emergency_access_policy.is_valid.named_account_ids.app_error"},
		"bad account":    {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeEnforced, NamedAccountIds: []string{"admin"}}, wantID: "model.emergency_access_policy.is_valid.named_account_ids.app_error"},
		"named twice":    {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeEnforced, NamedAccountIds: []string{id, id}}, wantID: "model.emergency_access_policy.is_valid.named_account_ids.app_error"},
		"unknown method": {patch: EmergencyAccessPolicyPatch{Mode: AuthenticationPolicyModeEnforced, AllowedProviderIds: []string{"carrier-pigeon"}}, wantID: "model.emergency_access_policy.is_valid.allowed_provider_ids.app_error"},
	} {
		t.Run(name, func(t *testing.T) {
			appErr := tc.patch.IsValid()
			if tc.wantID == "" {
				assert.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, tc.wantID, appErr.Id)
		})
	}
}

func TestEmergencyAccessPolicyPatchApplyTo(t *testing.T) {
	policy := &AuthenticationPolicy{
		Id:                 NewId(),
		BuiltIn:            AuthenticationPolicyBuiltInEmergencyAccess,
		Mode:               AuthenticationPolicyModeOff,
		MfaMethods:         StringArray{SignInMfaTOTP},
		IfNoMethod:         AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: StringArray{SignInProviderEmail},
	}
	ids := []string{NewId(), NewId()}
	patched := (&EmergencyAccessPolicyPatch{
		Mode:               AuthenticationPolicyModeEnforced,
		NamedAccountIds:    ids,
		AllowedProviderIds: []string{SignInProviderSaml, SignInProviderEmail},
	}).ApplyTo(policy)

	assert.Equal(t, policy.Id, patched.Id)
	assert.Equal(t, AuthenticationPolicyModeEnforced, patched.Mode)
	assert.Equal(t, ids, []string(patched.NamedAccountIds))
	assert.Equal(t, StringArray{SignInProviderEmail, SignInProviderSaml}, patched.AllowedProviderIds, "username and password comes first and once")
	assert.True(t, patched.MfaRequired, "the second step is always required")
	assert.Equal(t, StringArray{SignInMfaTOTP}, patched.MfaMethods)
	assert.Equal(t, AuthenticationPolicyIfNoMethodRefuse, patched.IfNoMethod)

	assert.Equal(t, AuthenticationPolicyModeOff, policy.Mode, "the policy itself is left alone")
	ids[0] = "changed"
	assert.NotEqual(t, "changed", patched.NamedAccountIds[0])
}
