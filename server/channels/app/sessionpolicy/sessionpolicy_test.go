// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sessionpolicy

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
)

func testConfig() *model.Config {
	cfg := &model.Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.SessionLengthWebInHours = 100
	*cfg.ServiceSettings.SessionLengthMobileInHours = 200
	*cfg.ServiceSettings.SessionLengthSSOInHours = 300
	*cfg.ServiceSettings.SessionIdleTimeoutInMinutes = 15
	*cfg.ServiceSettings.ExtendSessionLengthWithActivity = false
	*cfg.ServiceSettings.TerminateSessionsOnPasswordChange = true
	return cfg
}

func builtInPolicies() (defaultPolicy, sso *model.SessionPolicy) {
	defaultPolicy = &model.SessionPolicy{
		Id: model.NewId(), Name: "Default", BuiltIn: model.SessionPolicyBuiltInDefault,
		MaxLengthWebHours: new(720), MaxLengthDesktopHours: new(720), MaxLengthMobileHours: new(4320),
		IdleTimeoutMinutes: new(0), ExtendWithActivity: new(true), TerminateOnPasswordChange: new(false),
		MaxAgeHours: new(2000), MaxConcurrentSessions: new(4),
	}
	sso = &model.SessionPolicy{
		Id: model.NewId(), Name: "Single sign-on", BuiltIn: model.SessionPolicyBuiltInSSO,
		MaxLengthWebHours: new(720), MaxLengthDesktopHours: new(720),
	}
	return defaultPolicy, sso
}

func TestWithConfigValues(t *testing.T) {
	cfg := testConfig()

	t.Run("Default takes config's copied values and keeps the others", func(t *testing.T) {
		defaultPolicy, _ := builtInPolicies()
		got := WithConfigValues(defaultPolicy, cfg, nil)
		assert.Equal(t, new(100), got.MaxLengthWebHours)
		assert.Equal(t, new(100), got.MaxLengthDesktopHours, "desktop follows web while they are equal")
		assert.Equal(t, new(200), got.MaxLengthMobileHours)
		assert.Equal(t, new(15), got.IdleTimeoutMinutes)
		assert.Equal(t, new(false), got.ExtendWithActivity)
		assert.Equal(t, new(true), got.TerminateOnPasswordChange)
		assert.Equal(t, new(2000), got.MaxAgeHours)
		assert.Equal(t, new(4), got.MaxConcurrentSessions)
		assert.Empty(t, got.EnvironmentOverrides)
		assert.Equal(t, new(720), defaultPolicy.MaxLengthWebHours, "the policy itself is not changed")
	})

	t.Run("Default's own desktop length stays", func(t *testing.T) {
		defaultPolicy, _ := builtInPolicies()
		defaultPolicy.MaxLengthDesktopHours = new(48)
		assert.Equal(t, new(48), WithConfigValues(defaultPolicy, cfg, nil).MaxLengthDesktopHours)
		defaultPolicy.MaxLengthDesktopHours = nil
		assert.Equal(t, new(100), WithConfigValues(defaultPolicy, cfg, nil).MaxLengthDesktopHours)
	})

	t.Run("Single sign-on takes its one length for web and desktop", func(t *testing.T) {
		_, sso := builtInPolicies()
		got := WithConfigValues(sso, cfg, nil)
		assert.Equal(t, new(300), got.MaxLengthWebHours)
		assert.Equal(t, new(300), got.MaxLengthDesktopHours)
		assert.Nil(t, got.MaxLengthMobileHours)
	})

	t.Run("the limits environment variables set are named", func(t *testing.T) {
		defaultPolicy, sso := builtInPolicies()
		env := map[string]any{"ServiceSettings": map[string]any{
			"SessionLengthWebInHours":     true,
			"SessionIdleTimeoutInMinutes": true,
			"SessionLengthSSOInHours":     true,
		}}
		assert.Equal(t, []string{"max_length_web_hours", "idle_timeout_minutes"}, WithConfigValues(defaultPolicy, cfg, env).EnvironmentOverrides)
		assert.Equal(t, []string{"max_length_web_hours", "max_length_desktop_hours"}, WithConfigValues(sso, cfg, env).EnvironmentOverrides)
	})

	t.Run("a policy admins created is not changed", func(t *testing.T) {
		custom := &model.SessionPolicy{Id: model.NewId(), Name: "Contractors", MaxLengthWebHours: new(8)}
		env := map[string]any{"ServiceSettings": map[string]any{"SessionLengthWebInHours": true}}
		got := WithConfigValues(custom, cfg, env)
		assert.Equal(t, custom, got)
		assert.NotSame(t, custom, got)
	})
}

func TestEffective(t *testing.T) {
	cfg := testConfig()
	defaultPolicy, sso := builtInPolicies()
	custom := &model.SessionPolicy{Id: model.NewId(), Name: "Contractors", MaxLengthWebHours: new(8)}

	effective := Effective(AllWithConfigValues([]*model.SessionPolicy{custom, sso, defaultPolicy}, cfg, nil))
	assert.Len(t, effective, 3)
	assert.Equal(t, 8, effective[custom.Id].LengthHours(model.SignInClientWeb))
	assert.Equal(t, 100, effective[custom.Id].LengthHours(model.SignInClientDesktop), "taken from Default with config's value")
	assert.Equal(t, 200, effective[custom.Id].LengthHours(model.SignInClientMobile))
	assert.Equal(t, 4, effective[custom.Id].ConcurrentSessionLimit())
	assert.Equal(t, 300, effective[sso.Id].LengthHours(model.SignInClientDesktop))
	assert.Equal(t, 200, effective[sso.Id].LengthHours(model.SignInClientMobile))
	assert.Equal(t, 100, effective[defaultPolicy.Id].LengthHours(model.SignInClientWeb))

	withoutDefault := Effective(AllWithConfigValues([]*model.SessionPolicy{custom}, cfg, nil))
	assert.Equal(t, 0, withoutDefault[custom.Id].LengthHours(model.SignInClientMobile))
}

func TestChangedEnvironmentOverrides(t *testing.T) {
	defaultPolicy, _ := builtInPolicies()
	defaultPolicy.EnvironmentOverrides = []string{"max_length_web_hours", "extend_with_activity"}

	same := defaultPolicy.Clone()
	same.MaxLengthMobileHours = new(1)
	same.MaxConcurrentSessions = new(9)
	assert.Empty(t, ChangedEnvironmentOverrides(defaultPolicy, same), "only the overridden limits count")

	changed := defaultPolicy.Clone()
	changed.MaxLengthWebHours = new(1)
	changed.ExtendWithActivity = new(false)
	assert.Equal(t, []string{"max_length_web_hours", "extend_with_activity"}, ChangedEnvironmentOverrides(defaultPolicy, changed))
}

func TestHideBuiltInLimits(t *testing.T) {
	defaultPolicy, _ := builtInPolicies()
	hidden := HideBuiltInLimits(defaultPolicy)
	assert.Equal(t, defaultPolicy.Id, hidden.Id)
	assert.Equal(t, defaultPolicy.BuiltIn, hidden.BuiltIn)
	assert.Nil(t, hidden.MaxLengthWebHours)
	assert.Nil(t, hidden.MaxConcurrentSessions)

	custom := &model.SessionPolicy{Id: model.NewId(), MaxLengthWebHours: new(8)}
	assert.Same(t, custom, HideBuiltInLimits(custom))
}

func TestClient(t *testing.T) {
	assert.Equal(t, model.SignInClientDesktop, Client(&model.Session{Props: model.StringMap{model.SessionPropSignInClient: model.SignInClientDesktop}}))
	assert.Equal(t, model.SignInClientMobile, Client(&model.Session{DeviceId: "device"}))
	assert.Equal(t, model.SignInClientWeb, Client(&model.Session{}))
}

func TestEndsUnder(t *testing.T) {
	now := model.GetMillis()
	hours := func(n int) int64 { return int64(n) * time.Hour.Milliseconds() }
	web := func(createdHoursAgo, activeHoursAgo int) *model.Session {
		return &model.Session{
			CreateAt:       now - hours(createdHoursAgo),
			LastActivityAt: now - hours(activeHoursAgo),
			Props:          model.StringMap{model.SessionPropSignInClient: model.SignInClientWeb},
		}
	}
	policy := func(webHours int, extend bool, maxAge int) *model.SessionPolicy {
		return &model.SessionPolicy{MaxLengthWebHours: new(webHours), ExtendWithActivity: new(extend), MaxAgeHours: new(maxAge)}
	}

	for name, tc := range map[string]struct {
		session *model.Session
		policy  *model.SessionPolicy
		ends    bool
	}{
		"within its length":                    {web(5, 0), policy(8, false, 0), false},
		"past its length":                      {web(9, 0), policy(8, false, 0), true},
		"its client not allowed":               {web(0, 0), policy(0, false, 0), true},
		"extended by recent activity":          {web(9, 1), policy(8, true, 0), false},
		"idle past its length while extending": {web(20, 9), policy(8, true, 0), true},
		"past its maximum age":                 {web(30, 0), policy(8, true, 24), true},
		"within its maximum age":               {web(20, 0), policy(8, true, 24), false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.ends, EndsUnder(tc.session, tc.policy, now))
		})
	}
}
