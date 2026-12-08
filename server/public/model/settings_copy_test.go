// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSettingsCopyTestConfig() *Config {
	cfg := &Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.EnableMultifactorAuthentication = true
	*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
	*cfg.GuestAccountsSettings.EnforceMultifactorAuthentication = true
	*cfg.ServiceSettings.SessionLengthWebInHours = 101
	*cfg.ServiceSettings.SessionLengthMobileInHours = 202
	*cfg.ServiceSettings.SessionLengthSSOInHours = 303
	*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
	*cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 44
	*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = false
	return cfg
}

func TestRelease1ASettingsCopy(t *testing.T) {
	cfg := newSettingsCopyTestConfig()
	settingsCopy := NewRelease1ASettingsCopy(cfg)

	t.Run("records every copied key with a fingerprint", func(t *testing.T) {
		assert.Equal(t, SettingsCopyRelease1A, settingsCopy.Record.Id)
		assert.Equal(t, Release1ACopiedSettings, settingsCopy.Record.CopiedKeys)
		assert.Len(t, settingsCopy.Record.Fingerprints, len(Release1ACopiedSettings))
		for _, key := range Release1ACopiedSettings {
			assert.Len(t, settingsCopy.Record.Fingerprints[key], 64, key)
		}
		assert.Equal(t, SettingsFingerprint(101), settingsCopy.Record.Fingerprints[CopiedSettingSessionLengthWeb])
		assert.NotZero(t, settingsCopy.Record.CreateAt)
	})

	t.Run("the copy reads back as the same values", func(t *testing.T) {
		defaultPolicy := &AuthenticationPolicy{Settings: settingsCopy.DefaultSettings}
		overlay := Release1ASettingsOverlay(defaultPolicy, &settingsCopy.DefaultSession, &settingsCopy.SSOSession)
		assert.Equal(t, Release1ASettingsValues(cfg), overlay)
	})

	t.Run("desktop starts at the web length and the Single sign-on policy sets only its length", func(t *testing.T) {
		assert.Equal(t, new(101), settingsCopy.DefaultSession.MaxLengthDesktopHours)
		assert.Equal(t, new(303), settingsCopy.SSOSession.MaxLengthWebHours)
		assert.Equal(t, new(303), settingsCopy.SSOSession.MaxLengthDesktopHours)
		assert.Nil(t, settingsCopy.SSOSession.MaxLengthMobileHours)
		assert.Nil(t, settingsCopy.SSOSession.IdleTimeoutMinutes)
		assert.Nil(t, settingsCopy.DefaultSession.MaxConcurrentSessions)
		assert.Nil(t, settingsCopy.DefaultSession.MaxAgeHours)
	})

	t.Run("a later change in config changes its fingerprint", func(t *testing.T) {
		changed := newSettingsCopyTestConfig()
		*changed.ServiceSettings.SessionLengthMobileInHours = 1
		later := NewRelease1ASettingsCopy(changed)
		for _, key := range Release1ACopiedSettings {
			if key == CopiedSettingSessionLengthMobile {
				assert.NotEqual(t, settingsCopy.Record.Fingerprints[key], later.Record.Fingerprints[key])
			} else {
				assert.Equal(t, settingsCopy.Record.Fingerprints[key], later.Record.Fingerprints[key], key)
			}
		}
	})
}

func TestRelease1ASettingsOverlay(t *testing.T) {
	t.Run("no policies hold nothing", func(t *testing.T) {
		assert.Empty(t, Release1ASettingsOverlay(nil, nil, nil))
	})

	t.Run("seeded policies hold nothing until the copy", func(t *testing.T) {
		auth := BuiltInAuthenticationPolicies()
		sessions := BuiltInSessionPolicies()
		assert.Empty(t, Release1ASettingsOverlay(auth[1], sessions[0], sessions[1]))
	})

	t.Run("only the values a policy holds are laid over", func(t *testing.T) {
		overlay := Release1ASettingsOverlay(
			&AuthenticationPolicy{Settings: AuthenticationPolicySettings{EnforceMultifactorAuthentication: new(true)}},
			&SessionPolicy{MaxLengthMobileHours: new(5)},
			&SessionPolicy{MaxLengthWebHours: new(6)},
		)
		assert.Equal(t, map[string]any{
			CopiedSettingEnforceMfa:          true,
			CopiedSettingSessionLengthMobile: 5,
			CopiedSettingSessionLengthSSO:    6,
		}, overlay)
	})
}

func TestBuiltInPolicies(t *testing.T) {
	auth := BuiltInAuthenticationPolicies()
	require.Len(t, auth, 2)
	assert.Equal(t, AuthenticationPolicyBuiltInEmergencyAccess, auth[0].BuiltIn)
	assert.Equal(t, AuthenticationPolicyModeOff, auth[0].Mode)
	assert.Equal(t, AuthenticationPolicyBuiltInDefault, auth[1].BuiltIn)
	assert.Equal(t, AuthenticationPolicyModeEnforced, auth[1].Mode)

	sessions := BuiltInSessionPolicies()
	require.Len(t, sessions, 2)
	assert.Equal(t, SessionPolicyBuiltInDefault, sessions[0].BuiltIn)
	assert.Equal(t, SessionPolicyBuiltInSSO, sessions[1].BuiltIn)
	for _, p := range sessions {
		assert.True(t, IsValidId(p.Id))
	}
}

func TestSettingsFingerprint(t *testing.T) {
	assert.Equal(t, SettingsFingerprint(true), SettingsFingerprint(true))
	assert.NotEqual(t, SettingsFingerprint(true), SettingsFingerprint(false))
	assert.NotEqual(t, SettingsFingerprint(1), SettingsFingerprint("1"))
	assert.Len(t, SettingsFingerprint(math.Inf(1)), 64, "a value JSON cannot hold still has a fingerprint")
}

func TestNewRelease1ASettingsChange(t *testing.T) {
	change, err := NewRelease1ASettingsChange(map[string]any{
		CopiedSettingEnableMfa:                 true,
		CopiedSettingEnforceMfa:                false,
		CopiedSettingGuestEnforceMfa:           true,
		CopiedSettingSessionLengthWeb:          1,
		CopiedSettingSessionLengthMobile:       2,
		CopiedSettingSessionLengthSSO:          3,
		CopiedSettingExtendSessionWithActivity: true,
		CopiedSettingSessionIdleTimeout:        4,
		CopiedSettingTerminateOnPasswordChange: false,
	})
	require.NoError(t, err)
	assert.Equal(t, &CopiedSettingsChange{
		DefaultSettings: AuthenticationPolicySettings{
			EnableMultifactorAuthentication:       new(true),
			EnforceMultifactorAuthentication:      new(false),
			GuestEnforceMultifactorAuthentication: new(true),
		},
		DefaultSession: SessionPolicy{
			MaxLengthWebHours:         new(1),
			MaxLengthMobileHours:      new(2),
			ExtendWithActivity:        new(true),
			IdleTimeoutMinutes:        new(4),
			TerminateOnPasswordChange: new(false),
		},
		SSOSession: SessionPolicy{MaxLengthWebHours: new(3)},
	}, change)

	empty, err := NewRelease1ASettingsChange(nil)
	require.NoError(t, err)
	assert.Equal(t, &CopiedSettingsChange{}, empty)

	for name, values := range map[string]map[string]any{
		"not a copied setting": {"ServiceSettings.SiteURL": "x"},
		"a wrong type":         {CopiedSettingSessionLengthWeb: "1"},
		"a converted number":   {CopiedSettingSessionLengthWeb: int64(1)},
		"no value":             {CopiedSettingEnableMfa: nil},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewRelease1ASettingsChange(values)
			require.Error(t, err)
		})
	}
}

func TestSettingsCopyRecordDriftedSettings(t *testing.T) {
	cfg := &Config{}
	cfg.SetDefaults()
	record := NewRelease1ASettingsCopy(cfg).Record
	assert.Empty(t, record.DriftedSettings(cfg))
	assert.NotNil(t, record.DriftedSettings(cfg), "an empty list, not null, for clients")

	edited := cfg.Clone()
	*edited.ServiceSettings.SessionLengthMobileInHours++
	*edited.ServiceSettings.EnableMultifactorAuthentication = !*cfg.ServiceSettings.EnableMultifactorAuthentication
	assert.Equal(t, []string{CopiedSettingEnableMfa, CopiedSettingSessionLengthMobile}, record.DriftedSettings(edited), "in the record's order")

	record.CopiedKeys = append(record.CopiedKeys, "ServiceSettings.NotCopied")
	assert.Equal(t, []string{CopiedSettingEnableMfa, CopiedSettingSessionLengthMobile}, record.DriftedSettings(edited), "a key this version does not read is left out")
}
