// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validDefaultSessionPolicy() *SessionPolicy {
	return &SessionPolicy{
		Id:                        NewId(),
		Name:                      "Default",
		BuiltIn:                   SessionPolicyBuiltInDefault,
		MaxLengthWebHours:         new(720),
		MaxLengthDesktopHours:     new(720),
		MaxLengthMobileHours:      new(4320),
		IdleTimeoutMinutes:        new(0),
		ExtendWithActivity:        new(true),
		TerminateOnPasswordChange: new(true),
	}
}

func TestSessionPolicyIsValid(t *testing.T) {
	custom := func(change func(p *SessionPolicy)) *SessionPolicy {
		p := &SessionPolicy{Id: NewId(), Name: "Contractors"}
		change(p)
		return p
	}
	builtIn := func(change func(p *SessionPolicy)) *SessionPolicy {
		p := validDefaultSessionPolicy()
		change(p)
		return p
	}
	sso := func(change func(p *SessionPolicy)) *SessionPolicy {
		p := &SessionPolicy{Id: NewId(), Name: "Single sign-on", BuiltIn: SessionPolicyBuiltInSSO, MaxLengthWebHours: new(720)}
		change(p)
		return p
	}

	for name, tc := range map[string]struct {
		policy *SessionPolicy
		field  string
	}{
		"a custom policy that sets nothing": {policy: custom(func(*SessionPolicy) {})},
		"a custom policy that sets every limit": {policy: custom(func(p *SessionPolicy) {
			p.MaxLengthWebHours, p.MaxLengthDesktopHours, p.MaxLengthMobileHours = new(8), new(0), new(SessionPolicyMaxHours)
			p.IdleTimeoutMinutes, p.ExtendWithActivity, p.MaxAgeHours = new(30), new(false), new(72)
			p.MaxConcurrentSessions, p.WhenLimitReached = new(SessionPolicyMaxConcurrentSessions), SessionPolicyWhenLimitRefuseNew
			p.AccessTokens = SessionPolicyAccessTokensNotAllowed
		})},
		"the Default policy":              {policy: validDefaultSessionPolicy()},
		"the Single sign-on policy":       {policy: sso(func(*SessionPolicy) {})},
		"Single sign-on with its desktop": {policy: sso(func(p *SessionPolicy) { p.MaxLengthDesktopHours = new(720) })},

		"a bad ID":                            {policy: custom(func(p *SessionPolicy) { p.Id = "x" }), field: "id"},
		"no name":                             {policy: custom(func(p *SessionPolicy) { p.Name = " " }), field: "name"},
		"a name with spaces around":           {policy: custom(func(p *SessionPolicy) { p.Name = " A" }), field: "name"},
		"a long name":                         {policy: custom(func(p *SessionPolicy) { p.Name = strings.Repeat("a", SessionPolicyNameMaxRunes+1) }), field: "name"},
		"a negative length":                   {policy: custom(func(p *SessionPolicy) { p.MaxLengthMobileHours = new(-1) }), field: "length"},
		"a length past the maximum":           {policy: custom(func(p *SessionPolicy) { p.MaxLengthWebHours = new(SessionPolicyMaxHours + 1) }), field: "length"},
		"a built-in not allowed":              {policy: builtIn(func(p *SessionPolicy) { p.MaxLengthDesktopHours = new(0) }), field: "length"},
		"a negative idle timeout":             {policy: custom(func(p *SessionPolicy) { p.IdleTimeoutMinutes = new(-1) }), field: "idle_timeout"},
		"a negative maximum age":              {policy: custom(func(p *SessionPolicy) { p.MaxAgeHours = new(-1) }), field: "max_age"},
		"too many sessions":                   {policy: custom(func(p *SessionPolicy) { p.MaxConcurrentSessions = new(SessionPolicyMaxConcurrentSessions + 1) }), field: "max_concurrent_sessions"},
		"an unknown limit action":             {policy: custom(func(p *SessionPolicy) { p.WhenLimitReached = "end_all" }), field: "when_limit_reached"},
		"an unknown token setting":            {policy: custom(func(p *SessionPolicy) { p.AccessTokens = "some" }), field: "access_tokens"},
		"a custom password setting":           {policy: custom(func(p *SessionPolicy) { p.TerminateOnPasswordChange = new(true) }), field: "terminate_on_password_change"},
		"Default without a length":            {policy: builtIn(func(p *SessionPolicy) { p.MaxLengthMobileHours = nil }), field: "default"},
		"Default without extend":              {policy: builtIn(func(p *SessionPolicy) { p.ExtendWithActivity = nil }), field: "default"},
		"Single sign-on without its length":   {policy: sso(func(p *SessionPolicy) { p.MaxLengthWebHours = nil }), field: "sso"},
		"Single sign-on with another desktop": {policy: sso(func(p *SessionPolicy) { p.MaxLengthDesktopHours = new(1) }), field: "sso"},
		"Single sign-on with a mobile length": {policy: sso(func(p *SessionPolicy) { p.MaxLengthMobileHours = new(1) }), field: "sso"},
		"Single sign-on with a limit":         {policy: sso(func(p *SessionPolicy) { p.WhenLimitReached = SessionPolicyWhenLimitEndLRU }), field: "sso"},
		"an unknown built-in":                 {policy: custom(func(p *SessionPolicy) { p.BuiltIn = "emergency" }), field: "built_in"},
	} {
		t.Run(name, func(t *testing.T) {
			appErr := tc.policy.IsValid()
			if tc.field == "" {
				require.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, "model.session_policy.is_valid."+tc.field+".app_error", appErr.Id)
		})
	}
}

func TestSessionPolicyOver(t *testing.T) {
	defaultPolicy := validDefaultSessionPolicy()
	defaultPolicy.MaxAgeHours = new(1000)
	defaultPolicy.MaxConcurrentSessions = new(5)
	defaultPolicy.WhenLimitReached = SessionPolicyWhenLimitRefuseNew
	defaultPolicy.AccessTokens = SessionPolicyAccessTokensNotAllowed

	t.Run("a custom policy takes each limit it does not set from Default", func(t *testing.T) {
		custom := &SessionPolicy{Id: NewId(), Name: "Contractors", MaxLengthWebHours: new(8), MaxLengthMobileHours: new(0)}
		e := custom.Over(defaultPolicy)
		assert.Equal(t, new(8), e.MaxLengthWebHours)
		assert.Equal(t, new(720), e.MaxLengthDesktopHours)
		assert.Equal(t, new(0), e.MaxLengthMobileHours)
		assert.Equal(t, new(0), e.IdleTimeoutMinutes)
		assert.Equal(t, new(true), e.ExtendWithActivity)
		assert.Equal(t, new(true), e.TerminateOnPasswordChange)
		assert.Equal(t, new(1000), e.MaxAgeHours)
		assert.Equal(t, 5, e.ConcurrentSessionLimit())
		assert.True(t, e.RefusesNewSignInAtLimit())
		assert.False(t, e.AllowsAccessTokens())
		assert.Nil(t, custom.MaxLengthDesktopHours, "the policy itself is not changed")
	})

	t.Run("what a custom policy sets wins", func(t *testing.T) {
		custom := &SessionPolicy{
			Id: NewId(), Name: "Admins", ExtendWithActivity: new(false), TerminateOnPasswordChange: new(false),
			WhenLimitReached: SessionPolicyWhenLimitEndLRU, AccessTokens: SessionPolicyAccessTokensAllowed,
		}
		e := custom.Over(defaultPolicy)
		assert.Equal(t, new(false), e.ExtendWithActivity)
		assert.Equal(t, new(false), e.TerminateOnPasswordChange)
		assert.False(t, e.RefusesNewSignInAtLimit())
		assert.True(t, e.AllowsAccessTokens())
	})

	t.Run("Single sign-on's one length is also its desktop length", func(t *testing.T) {
		sso := &SessionPolicy{Id: NewId(), BuiltIn: SessionPolicyBuiltInSSO, MaxLengthWebHours: new(24)}
		e := sso.Over(defaultPolicy)
		assert.Equal(t, 24, e.LengthHours(SignInClientDesktop))
		assert.Equal(t, 4320, e.LengthHours(SignInClientMobile))
	})

	t.Run("Default and a policy without Default stay as they are", func(t *testing.T) {
		assert.Equal(t, defaultPolicy, defaultPolicy.Over(defaultPolicy))
		custom := &SessionPolicy{Id: NewId()}
		e := custom.Over(nil)
		assert.Equal(t, 0, e.LengthHours(SignInClientWeb))
		assert.Equal(t, 0, e.ConcurrentSessionLimit())
		assert.False(t, e.RefusesNewSignInAtLimit())
		assert.True(t, e.AllowsAccessTokens())
	})
}

func TestSessionPolicyLengthHours(t *testing.T) {
	p := &SessionPolicy{MaxLengthWebHours: new(8), MaxLengthMobileHours: new(0)}
	assert.Equal(t, 8, p.LengthHours(SignInClientWeb))
	assert.Equal(t, 8, p.LengthHours(SignInClientDesktop), "desktop follows web when not set")
	assert.Equal(t, 0, p.LengthHours(SignInClientMobile))
	p.MaxLengthDesktopHours = new(2)
	assert.Equal(t, 2, p.LengthHours(SignInClientDesktop))
}

func TestSessionPolicyCloneAndAuditable(t *testing.T) {
	p := validDefaultSessionPolicy()
	p.EnvironmentOverrides = []string{"max_length_web_hours"}
	c := p.Clone()
	c.EnvironmentOverrides[0] = "changed"
	assert.Equal(t, "max_length_web_hours", p.EnvironmentOverrides[0])

	audit := p.Auditable()
	assert.Equal(t, p.Id, audit["id"])
	assert.Equal(t, SessionPolicyBuiltInDefault, audit["built_in"])
	assert.Equal(t, p.MaxLengthWebHours, audit["max_length_web_hours"])
	assert.NotContains(t, audit, "environment_overrides")
}
