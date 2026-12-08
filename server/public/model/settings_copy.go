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

// CopiedSettingsChange is a change to copied settings, written into the
// built-in policies. A nil field is left as it is. Fingerprints, when set,
// replaces the fingerprints of those keys in the copy record.
type CopiedSettingsChange struct {
	DefaultSettings AuthenticationPolicySettings
	DefaultSession  SessionPolicy
	SSOSession      SessionPolicy
	Fingerprints    map[string]string
}

// NewRelease1ASettingsChange builds a change from copied keys and their new
// values, typed as in Config.
func NewRelease1ASettingsChange(values map[string]any) (*CopiedSettingsChange, error) {
	change := &CopiedSettingsChange{}
	for key, value := range values {
		var ok bool
		switch key {
		case CopiedSettingEnableMfa:
			change.DefaultSettings.EnableMultifactorAuthentication, ok = settingValue[bool](value)
		case CopiedSettingEnforceMfa:
			change.DefaultSettings.EnforceMultifactorAuthentication, ok = settingValue[bool](value)
		case CopiedSettingGuestEnforceMfa:
			change.DefaultSettings.GuestEnforceMultifactorAuthentication, ok = settingValue[bool](value)
		case CopiedSettingSessionLengthWeb:
			change.DefaultSession.MaxLengthWebHours, ok = settingValue[int](value)
		case CopiedSettingSessionLengthMobile:
			change.DefaultSession.MaxLengthMobileHours, ok = settingValue[int](value)
		case CopiedSettingSessionLengthSSO:
			change.SSOSession.MaxLengthWebHours, ok = settingValue[int](value)
		case CopiedSettingExtendSessionWithActivity:
			change.DefaultSession.ExtendWithActivity, ok = settingValue[bool](value)
		case CopiedSettingSessionIdleTimeout:
			change.DefaultSession.IdleTimeoutMinutes, ok = settingValue[int](value)
		case CopiedSettingTerminateOnPasswordChange:
			change.DefaultSession.TerminateOnPasswordChange, ok = settingValue[bool](value)
		default:
			return nil, fmt.Errorf("%q is not a copied setting", key)
		}
		if !ok {
			return nil, fmt.Errorf("setting %q cannot take a %T", key, value)
		}
	}
	return change, nil
}

func settingValue[T any](value any) (*T, bool) {
	v, ok := value.(T)
	if !ok {
		return nil, false
	}
	return &v, true
}

// CopiedSettingsStatus says which settings were copied into the database and
// which of them config now holds a different value for. Such a difference has
// no effect; it is reported so an admin can import the key or write the
// database values back.
type CopiedSettingsStatus struct {
	CopiedKeys  []string `json:"copied_keys"`
	DriftedKeys []string `json:"drifted_keys"`
	CopiedAt    int64    `json:"copied_at"`
}

// CopiedSettingsImport names the copied keys to take from config into the
// database.
type CopiedSettingsImport struct {
	Keys []string `json:"keys"`
}

// DriftedSettings names, in the record's order, the copied keys whose value in
// storedCfg differs from the fingerprint the record keeps.
func (r *SettingsCopyRecord) DriftedSettings(storedCfg *Config) []string {
	values := Release1ASettingsValues(storedCfg)
	drifted := []string{}
	for _, key := range r.CopiedKeys {
		value, ok := values[key]
		if ok && SettingsFingerprint(value) != r.Fingerprints[key] {
			drifted = append(drifted, key)
		}
	}
	return drifted
}
