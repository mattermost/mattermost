// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// SettingsCopyRelease1A names the Release 1A copy of the MFA and Session
// Lengths settings into the database.
const SettingsCopyRelease1A = "release_1a"

// The settings Release 1A copies from config into the built-in policies. Every
// other authentication setting stays in config. Config keeps the copied
// values untouched, so a binary rollback or turning the MultiAuthPolicy flag
// off runs on them again.
const (
	CopiedSettingEnableMfa                 = "ServiceSettings.EnableMultifactorAuthentication"
	CopiedSettingEnforceMfa                = "ServiceSettings.EnforceMultifactorAuthentication"
	CopiedSettingGuestEnforceMfa           = "GuestAccountsSettings.EnforceMultifactorAuthentication"
	CopiedSettingSessionLengthWeb          = "ServiceSettings.SessionLengthWebInHours"
	CopiedSettingSessionLengthMobile       = "ServiceSettings.SessionLengthMobileInHours"
	CopiedSettingSessionLengthSSO          = "ServiceSettings.SessionLengthSSOInHours"
	CopiedSettingExtendSessionWithActivity = "ServiceSettings.ExtendSessionLengthWithActivity"
	CopiedSettingSessionIdleTimeout        = "ServiceSettings.SessionIdleTimeoutInMinutes"
	CopiedSettingTerminateOnPasswordChange = "ServiceSettings.TerminateSessionsOnPasswordChange"
)

// Release1ACopiedSettings lists, in a fixed order, the keys Release 1A copies.
var Release1ACopiedSettings = []string{
	CopiedSettingEnableMfa,
	CopiedSettingEnforceMfa,
	CopiedSettingGuestEnforceMfa,
	CopiedSettingSessionLengthWeb,
	CopiedSettingSessionLengthMobile,
	CopiedSettingSessionLengthSSO,
	CopiedSettingExtendSessionWithActivity,
	CopiedSettingSessionIdleTimeout,
	CopiedSettingTerminateOnPasswordChange,
}

// SettingsCopyRecord says that a copy ran, which keys it took and a digest of
// each value it took.
type SettingsCopyRecord struct {
	Id           string            `json:"id"`
	CopiedKeys   []string          `json:"copied_keys"`
	Fingerprints map[string]string `json:"fingerprints"`
	CreateAt     int64             `json:"create_at"`
}

// SettingsCopy is what one copy writes: its record and the copied values in
// the built-in policies they move into.
type SettingsCopy struct {
	Record          *SettingsCopyRecord
	DefaultSettings AuthenticationPolicySettings
	DefaultSession  SessionPolicy
	SSOSession      SessionPolicy
}

// Release1ASettingsValues reads the copied keys from cfg.
func Release1ASettingsValues(cfg *Config) map[string]any {
	return map[string]any{
		CopiedSettingEnableMfa:                 SafeDereference(cfg.ServiceSettings.EnableMultifactorAuthentication),
		CopiedSettingEnforceMfa:                SafeDereference(cfg.ServiceSettings.EnforceMultifactorAuthentication),
		CopiedSettingGuestEnforceMfa:           SafeDereference(cfg.GuestAccountsSettings.EnforceMultifactorAuthentication),
		CopiedSettingSessionLengthWeb:          SafeDereference(cfg.ServiceSettings.SessionLengthWebInHours),
		CopiedSettingSessionLengthMobile:       SafeDereference(cfg.ServiceSettings.SessionLengthMobileInHours),
		CopiedSettingSessionLengthSSO:          SafeDereference(cfg.ServiceSettings.SessionLengthSSOInHours),
		CopiedSettingExtendSessionWithActivity: SafeDereference(cfg.ServiceSettings.ExtendSessionLengthWithActivity),
		CopiedSettingSessionIdleTimeout:        SafeDereference(cfg.ServiceSettings.SessionIdleTimeoutInMinutes),
		CopiedSettingTerminateOnPasswordChange: SafeDereference(cfg.ServiceSettings.TerminateSessionsOnPasswordChange),
	}
}

// SettingsFingerprint is the digest of one setting's value kept in a copy
// record.
func SettingsFingerprint(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		b = fmt.Appendf(nil, "%v", value)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// NewRelease1ASettingsCopy builds the Release 1A copy from the stored config,
// which must not carry environment variable values: those keep overriding and
// are never stored.
func NewRelease1ASettingsCopy(storedCfg *Config) *SettingsCopy {
	values := Release1ASettingsValues(storedCfg)
	fingerprints := make(map[string]string, len(values))
	for key, value := range values {
		fingerprints[key] = SettingsFingerprint(value)
	}

	webLength := SafeDereference(storedCfg.ServiceSettings.SessionLengthWebInHours)
	ssoLength := SafeDereference(storedCfg.ServiceSettings.SessionLengthSSOInHours)
	return &SettingsCopy{
		Record: &SettingsCopyRecord{
			Id:           SettingsCopyRelease1A,
			CopiedKeys:   append([]string(nil), Release1ACopiedSettings...),
			Fingerprints: fingerprints,
			CreateAt:     GetMillis(),
		},
		DefaultSettings: AuthenticationPolicySettings{
			EnableMultifactorAuthentication:       new(SafeDereference(storedCfg.ServiceSettings.EnableMultifactorAuthentication)),
			EnforceMultifactorAuthentication:      new(SafeDereference(storedCfg.ServiceSettings.EnforceMultifactorAuthentication)),
			GuestEnforceMultifactorAuthentication: new(SafeDereference(storedCfg.GuestAccountsSettings.EnforceMultifactorAuthentication)),
		},
		DefaultSession: SessionPolicy{
			MaxLengthWebHours:         new(webLength),
			MaxLengthDesktopHours:     new(webLength),
			MaxLengthMobileHours:      new(SafeDereference(storedCfg.ServiceSettings.SessionLengthMobileInHours)),
			IdleTimeoutMinutes:        new(SafeDereference(storedCfg.ServiceSettings.SessionIdleTimeoutInMinutes)),
			ExtendWithActivity:        new(SafeDereference(storedCfg.ServiceSettings.ExtendSessionLengthWithActivity)),
			TerminateOnPasswordChange: new(SafeDereference(storedCfg.ServiceSettings.TerminateSessionsOnPasswordChange)),
		},
		SSOSession: SessionPolicy{
			MaxLengthWebHours:     new(ssoLength),
			MaxLengthDesktopHours: new(ssoLength),
		},
	}
}

// Release1ASettingsOverlay gives the effective value of each copied key held
// in the built-in policies. A key whose value the policies do not hold is left
// out, so config keeps deciding it.
func Release1ASettingsOverlay(defaultPolicy *AuthenticationPolicy, defaultSession, ssoSession *SessionPolicy) map[string]any {
	overlay := map[string]any{}
	set := func(key string, value any, ok bool) {
		if ok {
			overlay[key] = value
		}
	}
	if defaultPolicy != nil {
		s := defaultPolicy.Settings
		set(CopiedSettingEnableMfa, SafeDereference(s.EnableMultifactorAuthentication), s.EnableMultifactorAuthentication != nil)
		set(CopiedSettingEnforceMfa, SafeDereference(s.EnforceMultifactorAuthentication), s.EnforceMultifactorAuthentication != nil)
		set(CopiedSettingGuestEnforceMfa, SafeDereference(s.GuestEnforceMultifactorAuthentication), s.GuestEnforceMultifactorAuthentication != nil)
	}
	if defaultSession != nil {
		set(CopiedSettingSessionLengthWeb, SafeDereference(defaultSession.MaxLengthWebHours), defaultSession.MaxLengthWebHours != nil)
		set(CopiedSettingSessionLengthMobile, SafeDereference(defaultSession.MaxLengthMobileHours), defaultSession.MaxLengthMobileHours != nil)
		set(CopiedSettingExtendSessionWithActivity, SafeDereference(defaultSession.ExtendWithActivity), defaultSession.ExtendWithActivity != nil)
		set(CopiedSettingSessionIdleTimeout, SafeDereference(defaultSession.IdleTimeoutMinutes), defaultSession.IdleTimeoutMinutes != nil)
		set(CopiedSettingTerminateOnPasswordChange, SafeDereference(defaultSession.TerminateOnPasswordChange), defaultSession.TerminateOnPasswordChange != nil)
	}
	if ssoSession != nil {
		set(CopiedSettingSessionLengthSSO, SafeDereference(ssoSession.MaxLengthWebHours), ssoSession.MaxLengthWebHours != nil)
	}
	return overlay
}
