// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package sessionpolicy works out the limits that apply under a session
// policy. It reads nothing itself: callers pass the policies, config and the
// environment overrides.
package sessionpolicy

import (
	"slices"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/config"
)

type copiedSetting struct {
	field string
	key   string
}

// The built-in policy limits copied from Session Lengths, by the JSON field
// that holds them. Config, where an environment variable wins, has their
// effective values.
var (
	defaultCopiedSettings = []copiedSetting{
		{"max_length_web_hours", model.CopiedSettingSessionLengthWeb},
		{"max_length_mobile_hours", model.CopiedSettingSessionLengthMobile},
		{"idle_timeout_minutes", model.CopiedSettingSessionIdleTimeout},
		{"extend_with_activity", model.CopiedSettingExtendSessionWithActivity},
		{"terminate_on_password_change", model.CopiedSettingTerminateOnPasswordChange},
	}
	ssoCopiedSettings = []copiedSetting{
		{"max_length_web_hours", model.CopiedSettingSessionLengthSSO},
		{"max_length_desktop_hours", model.CopiedSettingSessionLengthSSO},
	}
)

// WithConfigValues returns the built-in policy p with each copied limit as
// config has it, so an environment variable wins over what p stores, and
// names the limits an environment variable sets. Default's desktop length,
// which is not copied, follows its web length while the two are equal. A
// policy admins created is returned as it is.
func WithConfigValues(p *model.SessionPolicy, cfg *model.Config, envOverrides map[string]any) *model.SessionPolicy {
	p = p.Clone()
	ss := cfg.ServiceSettings
	var copied []copiedSetting
	switch p.BuiltIn {
	case model.SessionPolicyBuiltInDefault:
		followsWeb := p.MaxLengthDesktopHours == nil ||
			(p.MaxLengthWebHours != nil && *p.MaxLengthDesktopHours == *p.MaxLengthWebHours)
		p.MaxLengthWebHours = new(model.SafeDereference(ss.SessionLengthWebInHours))
		if followsWeb {
			p.MaxLengthDesktopHours = new(*p.MaxLengthWebHours)
		}
		p.MaxLengthMobileHours = new(model.SafeDereference(ss.SessionLengthMobileInHours))
		p.IdleTimeoutMinutes = new(model.SafeDereference(ss.SessionIdleTimeoutInMinutes))
		p.ExtendWithActivity = new(model.SafeDereference(ss.ExtendSessionLengthWithActivity))
		p.TerminateOnPasswordChange = new(model.SafeDereference(ss.TerminateSessionsOnPasswordChange))
		copied = defaultCopiedSettings
	case model.SessionPolicyBuiltInSSO:
		p.MaxLengthWebHours = new(model.SafeDereference(ss.SessionLengthSSOInHours))
		p.MaxLengthDesktopHours = new(*p.MaxLengthWebHours)
		copied = ssoCopiedSettings
	default:
		return p
	}
	p.EnvironmentOverrides = nil
	for _, s := range copied {
		if config.IsEnvOverridden(envOverrides, s.key) {
			p.EnvironmentOverrides = append(p.EnvironmentOverrides, s.field)
		}
	}
	return p
}

// AllWithConfigValues is WithConfigValues for each policy.
func AllWithConfigValues(policies []*model.SessionPolicy, cfg *model.Config, envOverrides map[string]any) []*model.SessionPolicy {
	out := make([]*model.SessionPolicy, 0, len(policies))
	for _, p := range policies {
		out = append(out, WithConfigValues(p, cfg, envOverrides))
	}
	return out
}

// Effective gives, by ID, the limits that apply under each policy: the
// Default policy's for each limit a policy does not set. The built-in
// policies must already have config's values (AllWithConfigValues).
func Effective(policies []*model.SessionPolicy) map[string]*model.SessionPolicy {
	var defaultPolicy *model.SessionPolicy
	if i := slices.IndexFunc(policies, func(p *model.SessionPolicy) bool { return p.BuiltIn == model.SessionPolicyBuiltInDefault }); i >= 0 {
		defaultPolicy = policies[i]
	}
	effective := make(map[string]*model.SessionPolicy, len(policies))
	for _, p := range policies {
		effective[p.Id] = p.Over(defaultPolicy)
	}
	return effective
}

// ChangedEnvironmentOverrides names the limits of current that an environment
// variable sets and policy changes.
func ChangedEnvironmentOverrides(current, policy *model.SessionPolicy) []string {
	values := func(p *model.SessionPolicy) map[string]any {
		return map[string]any{
			"max_length_web_hours":         model.SafeDereference(p.MaxLengthWebHours),
			"max_length_desktop_hours":     model.SafeDereference(p.MaxLengthDesktopHours),
			"max_length_mobile_hours":      model.SafeDereference(p.MaxLengthMobileHours),
			"idle_timeout_minutes":         model.SafeDereference(p.IdleTimeoutMinutes),
			"extend_with_activity":         model.SafeDereference(p.ExtendWithActivity),
			"terminate_on_password_change": model.SafeDereference(p.TerminateOnPasswordChange),
		}
	}
	was, now := values(current), values(policy)
	changed := []string{}
	for _, field := range current.EnvironmentOverrides {
		if was[field] != now[field] {
			changed = append(changed, field)
		}
	}
	return changed
}

// KeepStoredValues puts the values stored has back into policy for the limits
// environment variables override, so that saving does not store the variables'
// values. A desktop length equal to an overridden web length keeps following
// it.
func KeepStoredValues(policy, stored *model.SessionPolicy, overridden []string) {
	for _, field := range overridden {
		switch field {
		case "max_length_web_hours":
			if model.SafeDereference(policy.MaxLengthDesktopHours) == model.SafeDereference(policy.MaxLengthWebHours) {
				policy.MaxLengthDesktopHours = stored.MaxLengthWebHours
			}
			policy.MaxLengthWebHours = stored.MaxLengthWebHours
		case "max_length_mobile_hours":
			policy.MaxLengthMobileHours = stored.MaxLengthMobileHours
		case "idle_timeout_minutes":
			policy.IdleTimeoutMinutes = stored.IdleTimeoutMinutes
		case "extend_with_activity":
			policy.ExtendWithActivity = stored.ExtendWithActivity
		case "terminate_on_password_change":
			policy.TerminateOnPasswordChange = stored.TerminateOnPasswordChange
		}
	}
}

// HideBuiltInLimits clears the limits of a built-in policy, for an admin Cloud
// keeps Session Lengths from.
func HideBuiltInLimits(p *model.SessionPolicy) *model.SessionPolicy {
	if p.BuiltIn == "" {
		return p
	}
	return &model.SessionPolicy{Id: p.Id, Name: p.Name, BuiltIn: p.BuiltIn, CreateAt: p.CreateAt, UpdateAt: p.UpdateAt}
}

// Client is the client a session was signed in with. A session a mobile
// device is attached to is a mobile one; a session without the sign-in
// record is a mobile or web one, as before session policies.
func Client(session *model.Session) string {
	if session.DeviceId != "" {
		return model.SignInClientMobile
	}
	if client := session.Props[model.SessionPropSignInClient]; client != "" {
		return client
	}
	if session.IsMobileApp() {
		return model.SignInClientMobile
	}
	return model.SignInClientWeb
}

// SignedInAt is when the sign-in that made session was, which its maximum age
// counts from.
func SignedInAt(session *model.Session) int64 {
	if session.SignedInAt > 0 {
		return session.SignedInAt
	}
	return session.CreateAt
}

// CapExpiresAt gives expiresAt, or the end of policy's maximum age for a
// sign-in at signedInAt when that is sooner.
func CapExpiresAt(policy *model.SessionPolicy, signedInAt, expiresAt int64) int64 {
	maxAge := model.SafeDereference(policy.MaxAgeHours)
	if maxAge <= 0 {
		return expiresAt
	}
	return min(expiresAt, signedInAt+int64(maxAge)*time.Hour.Milliseconds())
}

// IdleTimedOut reports whether session has had no activity for policy's idle
// timeout at now. The timeout is off while sessions extend with activity.
func IdleTimedOut(session *model.Session, policy *model.SessionPolicy, now int64) bool {
	idle := model.SafeDereference(policy.IdleTimeoutMinutes)
	if idle <= 0 || model.SafeDereference(policy.ExtendWithActivity) {
		return false
	}
	return now-session.LastActivityAt > int64(idle)*time.Minute.Milliseconds()
}

// EndsUnder reports whether session would end under the limits of policy at
// now: its client is not allowed, or it is past its length or its maximum
// age.
func EndsUnder(session *model.Session, policy *model.SessionPolicy, now int64) bool {
	length := policy.LengthHours(Client(session))
	if length == 0 {
		return true
	}
	lengthFrom := session.CreateAt
	if model.SafeDereference(policy.ExtendWithActivity) {
		lengthFrom = max(session.LastActivityAt, session.CreateAt)
	}
	if lengthFrom+int64(length)*time.Hour.Milliseconds() <= now {
		return true
	}
	maxAge := model.SafeDereference(policy.MaxAgeHours)
	return maxAge > 0 && SignedInAt(session)+int64(maxAge)*time.Hour.Milliseconds() <= now
}
