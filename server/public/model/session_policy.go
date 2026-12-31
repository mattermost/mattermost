// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// What a session policy does when a person reaches its limit on concurrent
// sessions. Empty takes the Default policy's, and the Default's empty ends the
// least recently used session.
const (
	SessionPolicyWhenLimitEndLRU    = "end_lru"
	SessionPolicyWhenLimitRefuseNew = "refuse_new"
)

// Whether sessions under a session policy may create and use personal access
// tokens. Empty takes the Default policy's, and the Default's empty allows
// them as today.
const (
	SessionPolicyAccessTokensAllowed    = "allowed"
	SessionPolicyAccessTokensNotAllowed = "not_allowed"
)

const (
	SessionPolicyNameMaxRunes = 64
	// SessionPolicyMaxHours bounds every length and age, about 100 years.
	SessionPolicyMaxHours = 100 * 365 * 24
	// SessionPolicyMaxIdleTimeoutMinutes bounds the idle timeout, about 100 years.
	SessionPolicyMaxIdleTimeoutMinutes = SessionPolicyMaxHours * 60
	// SessionPolicyMaxConcurrentSessions is the largest limit a policy can set,
	// the cap every person already has.
	SessionPolicyMaxConcurrentSessions = 500
)

// Warnings the session policy editor shows before a change is saved.
const (
	SessionPolicyWarningEndsOwnSession      = "ends_own_session"
	SessionPolicyWarningAdminsWebNotAllowed = "admins_web_not_allowed"
	SessionPolicyWarningRefuseAtOneSession  = "refuse_at_one_session"
)

// SessionPolicyCheck is what saving a session policy would do.
type SessionPolicyCheck struct {
	Warnings []string `json:"warnings"`
}

func (p *SessionPolicy) Clone() *SessionPolicy {
	c := *p
	c.EnvironmentOverrides = slices.Clone(p.EnvironmentOverrides)
	return &c
}

func (p *SessionPolicy) Auditable() map[string]any {
	return map[string]any{
		"id":                           p.Id,
		"name":                         p.Name,
		"built_in":                     p.BuiltIn,
		"max_length_web_hours":         p.MaxLengthWebHours,
		"max_length_desktop_hours":     p.MaxLengthDesktopHours,
		"max_length_mobile_hours":      p.MaxLengthMobileHours,
		"idle_timeout_minutes":         p.IdleTimeoutMinutes,
		"extend_with_activity":         p.ExtendWithActivity,
		"terminate_on_password_change": p.TerminateOnPasswordChange,
		"max_age_hours":                p.MaxAgeHours,
		"max_concurrent_sessions":      p.MaxConcurrentSessions,
		"when_limit_reached":           p.WhenLimitReached,
		"access_tokens":                p.AccessTokens,
	}
}

func validLimit(v *int, maxValue int, zeroAllowed bool) bool {
	return v == nil || (*v >= 0 && *v <= maxValue && (zeroAllowed || *v > 0))
}

// IsValid checks a session policy before it is saved. A length of 0 is "not
// allowed" for that client, which the built-in policies cannot set. The
// Single sign-on policy holds only its one length, for the web browser and
// the desktop app; the Default policy holds every setting.
func (p *SessionPolicy) IsValid() *AppError {
	if !IsValidId(p.Id) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.id.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if name := strings.TrimSpace(p.Name); name == "" || name != p.Name || utf8.RuneCountInString(name) > SessionPolicyNameMaxRunes {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.name.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	builtIn := p.BuiltIn != ""
	for _, length := range []*int{p.MaxLengthWebHours, p.MaxLengthDesktopHours, p.MaxLengthMobileHours} {
		if !validLimit(length, SessionPolicyMaxHours, !builtIn) {
			return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.length.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	}
	if !validLimit(p.IdleTimeoutMinutes, SessionPolicyMaxIdleTimeoutMinutes, true) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.idle_timeout.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !validLimit(p.MaxAgeHours, SessionPolicyMaxHours, true) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.max_age.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !validLimit(p.MaxConcurrentSessions, SessionPolicyMaxConcurrentSessions, true) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.max_concurrent_sessions.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !slices.Contains([]string{"", SessionPolicyWhenLimitEndLRU, SessionPolicyWhenLimitRefuseNew}, p.WhenLimitReached) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.when_limit_reached.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	if !slices.Contains([]string{"", SessionPolicyAccessTokensAllowed, SessionPolicyAccessTokensNotAllowed}, p.AccessTokens) {
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.access_tokens.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}

	switch p.BuiltIn {
	case "":
		if p.TerminateOnPasswordChange != nil {
			return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.terminate_on_password_change.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	case SessionPolicyBuiltInDefault:
		required := []bool{
			p.MaxLengthWebHours != nil, p.MaxLengthDesktopHours != nil, p.MaxLengthMobileHours != nil,
			p.IdleTimeoutMinutes != nil, p.ExtendWithActivity != nil, p.TerminateOnPasswordChange != nil,
		}
		if slices.Contains(required, false) {
			return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.default.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	case SessionPolicyBuiltInSSO:
		ownLengthOnly := p.MaxLengthWebHours != nil &&
			(p.MaxLengthDesktopHours == nil || *p.MaxLengthDesktopHours == *p.MaxLengthWebHours) &&
			p.MaxLengthMobileHours == nil && p.IdleTimeoutMinutes == nil && p.ExtendWithActivity == nil &&
			p.TerminateOnPasswordChange == nil && p.MaxAgeHours == nil && p.MaxConcurrentSessions == nil &&
			p.WhenLimitReached == "" && p.AccessTokens == ""
		if !ownLengthOnly {
			return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.sso.app_error", nil, "id="+p.Id, http.StatusBadRequest)
		}
	default:
		return NewAppError("SessionPolicy.IsValid", "model.session_policy.is_valid.built_in.app_error", nil, "id="+p.Id, http.StatusBadRequest)
	}
	return nil
}

// Over gives the limits that apply under p: each one p does not set is the
// Default policy's. The Single sign-on policy's one length is its web browser
// and desktop app length.
func (p *SessionPolicy) Over(defaultPolicy *SessionPolicy) *SessionPolicy {
	e := p.Clone()
	if e.BuiltIn == SessionPolicyBuiltInSSO {
		e.MaxLengthDesktopHours = e.MaxLengthWebHours
	}
	if defaultPolicy == nil || p.BuiltIn == SessionPolicyBuiltInDefault {
		return e
	}
	inheritInt := func(v **int, d *int) {
		if *v == nil {
			*v = d
		}
	}
	inheritInt(&e.MaxLengthWebHours, defaultPolicy.MaxLengthWebHours)
	inheritInt(&e.MaxLengthDesktopHours, defaultPolicy.MaxLengthDesktopHours)
	inheritInt(&e.MaxLengthMobileHours, defaultPolicy.MaxLengthMobileHours)
	inheritInt(&e.IdleTimeoutMinutes, defaultPolicy.IdleTimeoutMinutes)
	inheritInt(&e.MaxAgeHours, defaultPolicy.MaxAgeHours)
	inheritInt(&e.MaxConcurrentSessions, defaultPolicy.MaxConcurrentSessions)
	if e.ExtendWithActivity == nil {
		e.ExtendWithActivity = defaultPolicy.ExtendWithActivity
	}
	if e.TerminateOnPasswordChange == nil {
		e.TerminateOnPasswordChange = defaultPolicy.TerminateOnPasswordChange
	}
	if e.WhenLimitReached == "" {
		e.WhenLimitReached = defaultPolicy.WhenLimitReached
	}
	if e.AccessTokens == "" {
		e.AccessTokens = defaultPolicy.AccessTokens
	}
	return e
}

// LengthHours is the session length of a client under p, 0 when the client
// is not allowed. A desktop length that is not set is the web length.
func (p *SessionPolicy) LengthHours(client string) int {
	switch client {
	case SignInClientMobile:
		return SafeDereference(p.MaxLengthMobileHours)
	case SignInClientDesktop:
		if p.MaxLengthDesktopHours != nil {
			return *p.MaxLengthDesktopHours
		}
	}
	return SafeDereference(p.MaxLengthWebHours)
}

// ConcurrentSessionLimit is the number of sessions a person may have at once
// under p, or 0 for no limit.
func (p *SessionPolicy) ConcurrentSessionLimit() int {
	return SafeDereference(p.MaxConcurrentSessions)
}

// RefusesNewSignInAtLimit reports whether a sign-in past the limit is refused,
// rather than ending the least recently used session.
func (p *SessionPolicy) RefusesNewSignInAtLimit() bool {
	return p.WhenLimitReached == SessionPolicyWhenLimitRefuseNew
}

// AllowsAccessTokens reports whether personal access tokens may be created
// and used under p.
func (p *SessionPolicy) AllowsAccessTokens() bool {
	return p.AccessTokens != SessionPolicyAccessTokensNotAllowed
}
