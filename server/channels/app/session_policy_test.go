// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

func newAppTestSessionPolicy(name string) *model.SessionPolicy {
	return &model.SessionPolicy{Name: name, MaxLengthWebHours: new(8), MaxConcurrentSessions: new(3)}
}

func createAppTestSessionPolicy(t *testing.T, th *TestHelper, name string) *model.SessionPolicy {
	t.Helper()
	saved, err := th.App.CreateSessionPolicy(th.Context, newAppTestSessionPolicy(name))
	require.NoError(t, err)
	return saved
}

func builtInSessionPolicyOf(t *testing.T, th *TestHelper, builtIn string) *model.SessionPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltInSessionPolicy(builtIn)
	require.NoError(t, err)
	got, err := th.App.GetSessionPolicy(policy.Id)
	require.NoError(t, err)
	return got
}

func TestSessionPoliciesNeedTheFlag(t *testing.T) {
	th := Setup(t)
	resetAuthSettings(t, th)

	_, err := th.App.GetSessionPolicies()
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	_, err = th.App.GetSessionPolicy(model.NewId())
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	_, err = th.App.CreateSessionPolicy(th.Context, newAppTestSessionPolicy("Contractors"))
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	_, err = th.App.UpdateSessionPolicy(th.Context, &model.SessionPolicy{Id: model.NewId()})
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	err = th.App.DeleteSessionPolicy(th.Context, model.NewId())
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
	_, err = th.App.CheckSessionPolicy(th.Context, newAppTestSessionPolicy("Contractors"))
	requireAppErrorID(t, err, "app.authentication_policy.disabled.app_error", http.StatusNotFound)
}

func TestSessionPolicies(t *testing.T) {
	th := Setup(t)
	setStoredSessionSettings(th, 100, 200, false)
	setupAuthenticationPolicies(t, th)

	t.Run("the built-in policies hold the copied Session Lengths", func(t *testing.T) {
		policies, err := th.App.GetSessionPolicies()
		require.NoError(t, err)
		require.Len(t, policies, 2)
		assert.Equal(t, model.SessionPolicyBuiltInDefault, policies[0].BuiltIn)
		assert.Equal(t, new(100), policies[0].MaxLengthWebHours)
		assert.Equal(t, new(100), policies[0].MaxLengthDesktopHours)
		assert.Equal(t, new(200), policies[0].MaxLengthMobileHours)
		assert.Equal(t, model.SessionPolicyBuiltInSSO, policies[1].BuiltIn)
		assert.Equal(t, new(33), policies[1].MaxLengthWebHours)
		assert.Equal(t, new(33), policies[1].MaxLengthDesktopHours)
	})

	t.Run("a policy is added and read, and the node's cache has it", func(t *testing.T) {
		saved := createAppTestSessionPolicy(t, th, "Contractors")
		assert.True(t, model.IsValidId(saved.Id))
		assert.NotZero(t, saved.CreateAt)
		got, err := th.App.GetSessionPolicy(saved.Id)
		require.NoError(t, err)
		assert.Equal(t, saved, got)

		cached, err := th.App.Srv().sessionPolicies()
		require.NoError(t, err)
		assert.Len(t, cached, 3)
		require.NoError(t, th.App.DeleteSessionPolicy(th.Context, saved.Id))
	})

	t.Run("a policy is changed", func(t *testing.T) {
		saved := createAppTestSessionPolicy(t, th, "Contractors")
		saved.Name = "Vendors"
		saved.MaxLengthMobileHours = new(0)
		saved.WhenLimitReached = model.SessionPolicyWhenLimitRefuseNew
		saved.BuiltIn = model.SessionPolicyBuiltInDefault
		updated, err := th.App.UpdateSessionPolicy(th.Context, saved)
		require.NoError(t, err)
		assert.Equal(t, "Vendors", updated.Name)
		assert.Equal(t, new(0), updated.MaxLengthMobileHours)
		assert.Empty(t, updated.BuiltIn, "a policy never becomes built in")
		require.NoError(t, th.App.DeleteSessionPolicy(th.Context, saved.Id))
	})

	t.Run("a change to Default is laid over config at once", func(t *testing.T) {
		defaultSession := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
		defaultSession.MaxLengthWebHours = new(50)
		defaultSession.MaxConcurrentSessions = new(4)
		_, err := th.App.UpdateSessionPolicy(th.Context, defaultSession)
		require.NoError(t, err)
		assert.Equal(t, 50, *th.App.Config().ServiceSettings.SessionLengthWebInHours, "plugins and old code paths see the new length")
		assert.Equal(t, 100, *th.App.Srv().platform.StoredConfig().ServiceSettings.SessionLengthWebInHours, "config keeps its value")

		sso := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInSSO)
		sso.MaxLengthWebHours = new(12)
		updated, err := th.App.UpdateSessionPolicy(th.Context, sso)
		require.NoError(t, err)
		assert.Equal(t, new(12), updated.MaxLengthDesktopHours)
		assert.Equal(t, 12, *th.App.Config().ServiceSettings.SessionLengthSSOInHours)
	})

	t.Run("a built-in policy is not added, made not allowed or deleted", func(t *testing.T) {
		builtIn := newAppTestSessionPolicy("Default")
		builtIn.BuiltIn = model.SessionPolicyBuiltInDefault
		_, err := th.App.CreateSessionPolicy(th.Context, builtIn)
		requireAppErrorID(t, err, "app.session_policy.built_in.app_error", http.StatusBadRequest)

		defaultSession := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
		defaultSession.MaxLengthMobileHours = new(0)
		_, err = th.App.UpdateSessionPolicy(th.Context, defaultSession)
		requireAppErrorID(t, err, "model.session_policy.is_valid.length.app_error", http.StatusBadRequest)

		err = th.App.DeleteSessionPolicy(th.Context, defaultSession.Id)
		requireAppErrorID(t, err, "app.session_policy.built_in.app_error", http.StatusBadRequest)
	})

	t.Run("a policy an authentication policy attaches is not deleted", func(t *testing.T) {
		saved := createAppTestSessionPolicy(t, th, "Contractors")
		attaching := newAppTestPolicy("Contractors")
		attaching.SessionPolicyId = saved.Id
		attaching, err := th.App.CreateAuthenticationPolicy(th.Context, attaching)
		require.NoError(t, err)

		err = th.App.DeleteSessionPolicy(th.Context, saved.Id)
		requireAppErrorID(t, err, "app.session_policy.attached.app_error", http.StatusConflict)
		require.NoError(t, th.App.DeleteAuthenticationPolicy(th.Context, attaching.Id))
		require.NoError(t, th.App.DeleteSessionPolicy(th.Context, saved.Id))
	})

	t.Run("missing and invalid policies", func(t *testing.T) {
		_, err := th.App.GetSessionPolicy(model.NewId())
		requireAppErrorID(t, err, "app.session_policy.not_found.app_error", http.StatusNotFound)
		_, err = th.App.UpdateSessionPolicy(th.Context, &model.SessionPolicy{Id: model.NewId(), Name: "Gone"})
		requireAppErrorID(t, err, "app.session_policy.not_found.app_error", http.StatusNotFound)
		err = th.App.DeleteSessionPolicy(th.Context, model.NewId())
		requireAppErrorID(t, err, "app.session_policy.not_found.app_error", http.StatusNotFound)

		invalid := newAppTestSessionPolicy("Contractors")
		invalid.MaxAgeHours = new(-1)
		_, err = th.App.CreateSessionPolicy(th.Context, invalid)
		requireAppErrorID(t, err, "model.session_policy.is_valid.max_age.app_error", http.StatusBadRequest)
	})
}

func TestSessionPoliciesLicense(t *testing.T) {
	th := Setup(t)
	setupAuthenticationPolicies(t, th)
	saved := createAppTestSessionPolicy(t, th, "Contractors")
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional))

	t.Run("without the license a policy is not added or changed", func(t *testing.T) {
		_, err := th.App.CreateSessionPolicy(th.Context, newAppTestSessionPolicy("Vendors"))
		requireAppErrorID(t, err, "app.session_policy.license.app_error", http.StatusForbidden)
		saved.MaxLengthWebHours = new(4)
		_, err = th.App.UpdateSessionPolicy(th.Context, saved)
		requireAppErrorID(t, err, "app.session_policy.license.app_error", http.StatusForbidden)
	})

	t.Run("the built-in policies are changed on every license", func(t *testing.T) {
		th.App.Srv().SetLicense(nil)
		defaultSession := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
		defaultSession.MaxLengthMobileHours = new(10)
		_, err := th.App.UpdateSessionPolicy(th.Context, defaultSession)
		require.NoError(t, err)
		assert.Equal(t, 10, *th.App.Config().ServiceSettings.SessionLengthMobileInHours)
	})

	t.Run("without the license a policy is still read and deleted", func(t *testing.T) {
		_, err := th.App.GetSessionPolicy(saved.Id)
		require.NoError(t, err)
		require.NoError(t, th.App.DeleteSessionPolicy(th.Context, saved.Id))
	})
}

func TestSessionPoliciesUnderEnvironmentVariables(t *testing.T) {
	th := Setup(t)
	setStoredSessionSettings(th, 100, 200, false)
	setupAuthenticationPolicies(t, th)
	t.Setenv("MM_SERVICESETTINGS_SESSIONLENGTHWEBINHOURS", "7")
	require.NoError(t, th.App.ReloadConfig())

	defaultSession := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
	assert.Equal(t, new(7), defaultSession.MaxLengthWebHours, "the variable wins")
	assert.Equal(t, new(7), defaultSession.MaxLengthDesktopHours)
	assert.Equal(t, []string{"max_length_web_hours"}, defaultSession.EnvironmentOverrides)

	changed := defaultSession.Clone()
	changed.MaxLengthWebHours = new(8)
	_, err := th.App.UpdateSessionPolicy(th.Context, changed)
	requireAppErrorID(t, err, "app.session_policy.environment_override.app_error", http.StatusBadRequest)

	changed = defaultSession.Clone()
	changed.MaxLengthMobileHours = new(9)
	updated, err := th.App.UpdateSessionPolicy(th.Context, changed)
	require.NoError(t, err, "a limit no variable sets is changed")
	assert.Equal(t, new(9), updated.MaxLengthMobileHours)
	assert.Equal(t, new(7), updated.MaxLengthWebHours)
	stored, err := th.App.Srv().Store().AuthenticationPolicy().GetSessionPolicy(defaultSession.Id)
	require.NoError(t, err)
	assert.Equal(t, new(100), stored.MaxLengthWebHours, "the variable's value is not stored")
	assert.Equal(t, new(100), stored.MaxLengthDesktopHours)
	assert.Equal(t, new(9), stored.MaxLengthMobileHours)
}

func TestSessionPoliciesHideAndKeepBuiltInLimits(t *testing.T) {
	th := Setup(t)
	setupAuthenticationPolicies(t, th)
	admin := model.Session{UserId: model.NewId()}
	local := model.Session{Local: true}

	assert.False(t, th.App.SessionPoliciesHideBuiltInLimits(admin))
	assert.False(t, th.App.SessionPoliciesKeepBuiltInLimits(admin))

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = true })
	assert.False(t, th.App.SessionPoliciesHideBuiltInLimits(admin))
	assert.True(t, th.App.SessionPoliciesKeepBuiltInLimits(admin))
	assert.False(t, th.App.SessionPoliciesKeepBuiltInLimits(local))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ExperimentalSettings.RestrictSystemAdmin = false })

	cloud := model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)
	cloud.Features.Cloud = new(true)
	th.App.Srv().SetLicense(cloud)
	assert.True(t, th.App.SessionPoliciesHideBuiltInLimits(admin))
	assert.True(t, th.App.SessionPoliciesKeepBuiltInLimits(admin))
	assert.False(t, th.App.SessionPoliciesHideBuiltInLimits(local))
	assert.False(t, th.App.SessionPoliciesKeepBuiltInLimits(local))
}

func TestCheckSessionPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	setupAuthenticationPolicies(t, th)
	checker := th.App.Srv().AuthenticationPolicy.(*fakePolicyChecker)
	saved := createAppTestSessionPolicy(t, th, "Contractors")

	warnings := func(t *testing.T, rctxSession *model.Session, policy *model.SessionPolicy) []string {
		t.Helper()
		var rctx request.CTX = th.Context
		if rctxSession != nil {
			rctx = rctx.WithSession(rctxSession)
		}
		check, err := th.App.CheckSessionPolicy(rctx, policy)
		require.NoError(t, err)
		return check.Warnings
	}

	t.Run("nothing to warn about", func(t *testing.T) {
		assert.Empty(t, warnings(t, nil, newAppTestSessionPolicy("New")))
		assert.Empty(t, warnings(t, nil, saved))
	})

	t.Run("a change that ends the editor's own session", func(t *testing.T) {
		own := &model.Session{
			Id: model.NewId(), UserId: th.SystemAdminUser.Id, SessionPolicyId: saved.Id,
			CreateAt:       model.GetMillis() - 10*time.Hour.Milliseconds(),
			LastActivityAt: model.GetMillis(),
			Props:          model.StringMap{model.SessionPropSignInClient: model.SignInClientDesktop},
		}
		shorter := saved.Clone()
		shorter.MaxLengthDesktopHours = new(9)
		shorter.ExtendWithActivity = new(false)
		assert.Equal(t, []string{model.SessionPolicyWarningEndsOwnSession}, warnings(t, own, shorter))
		shorter.MaxLengthDesktopHours = new(11)
		assert.Empty(t, warnings(t, own, shorter))

		own.SessionPolicyId = ""
		shorter.MaxLengthDesktopHours = new(0)
		assert.Empty(t, warnings(t, own, shorter), "a session from before session policies is not checked")
	})

	t.Run("a change to Default reaches a policy that inherits from it", func(t *testing.T) {
		own := &model.Session{
			Id: model.NewId(), SessionPolicyId: saved.Id,
			CreateAt: model.GetMillis() - 10*time.Hour.Milliseconds(),
			Props:    model.StringMap{model.SessionPropSignInClient: model.SignInClientMobile},
		}
		defaultSession := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInDefault)
		defaultSession.MaxLengthMobileHours = new(2)
		defaultSession.ExtendWithActivity = new(false)
		assert.Equal(t, []string{model.SessionPolicyWarningEndsOwnSession}, warnings(t, own, defaultSession))
	})

	t.Run("web not allowed on a policy system admins get", func(t *testing.T) {
		attaching := newAppTestPolicy("Admins")
		attaching.SessionPolicyId = saved.Id
		attaching, err := th.App.CreateAuthenticationPolicy(th.Context, attaching)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, th.App.DeleteAuthenticationPolicy(th.Context, attaching.Id)) })

		noWeb := saved.Clone()
		noWeb.MaxLengthWebHours = new(0)
		checker.simVerdict = decidedBy(attaching.Id, func(o *model.AuthenticationPolicyOutcome) { o.SessionPolicyId = saved.Id })
		t.Cleanup(func() { checker.simVerdict = nil })
		assert.Equal(t, []string{model.SessionPolicyWarningAdminsWebNotAllowed}, warnings(t, nil, noWeb))

		checker.simVerdict = decidedBy(defaultPolicyID(t, th), nil)
		assert.Empty(t, warnings(t, nil, noWeb), "the admins get another session policy")

		checker.simErr = errors.New("evaluator broke")
		t.Cleanup(func() { checker.simErr = nil })
		_, err = th.App.CheckSessionPolicy(th.Context, noWeb)
		requireAppErrorID(t, err, "app.session_policy.check.app_error", http.StatusInternalServerError)
	})

	t.Run("web not allowed on a policy nothing attaches", func(t *testing.T) {
		noWeb := saved.Clone()
		noWeb.MaxLengthWebHours = new(0)
		assert.Empty(t, warnings(t, nil, noWeb))

		th.App.Srv().AuthenticationPolicy = nil
		t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = checker })
		assert.Empty(t, warnings(t, nil, noWeb), "without the evaluator only Default decides")
	})

	t.Run("one session and refuse new", func(t *testing.T) {
		one := saved.Clone()
		one.MaxConcurrentSessions = new(1)
		one.WhenLimitReached = model.SessionPolicyWhenLimitRefuseNew
		assert.Equal(t, []string{model.SessionPolicyWarningRefuseAtOneSession}, warnings(t, nil, one))
		one.WhenLimitReached = model.SessionPolicyWhenLimitEndLRU
		assert.Empty(t, warnings(t, nil, one))
	})

	t.Run("the draft is checked as a save would check it", func(t *testing.T) {
		_, err := th.App.CheckSessionPolicy(th.Context, &model.SessionPolicy{Id: model.NewId(), Name: "Gone"})
		requireAppErrorID(t, err, "app.session_policy.not_found.app_error", http.StatusNotFound)
		_, err = th.App.CheckSessionPolicy(th.Context, &model.SessionPolicy{Name: ""})
		requireAppErrorID(t, err, "model.session_policy.is_valid.name.app_error", http.StatusBadRequest)

		sso := builtInSessionPolicyOf(t, th, model.SessionPolicyBuiltInSSO)
		sso.MaxLengthWebHours = new(5)
		assert.Empty(t, warnings(t, nil, sso), "its desktop length follows the one it holds")
	})
}

func TestSessionPolicyCache(t *testing.T) {
	th := Setup(t)
	setupAuthenticationPolicies(t, th)

	th.App.Srv().authPolicies.setSessionPolicies(nil)
	policies, err := th.App.Srv().sessionPolicies()
	require.NoError(t, err, "an empty cache is read again")
	assert.Len(t, policies, 2)

	th.App.Srv().authPolicies.setSessionPolicies(nil)
	_, err = th.GetSqlStore().GetMaster().Exec(`ALTER TABLE SessionPolicies RENAME TO SessionPoliciesHidden`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, renameErr := th.GetSqlStore().GetMaster().Exec(`ALTER TABLE SessionPoliciesHidden RENAME TO SessionPolicies`)
		require.NoError(t, renameErr)
	})
	_, err = th.App.Srv().sessionPolicies()
	require.ErrorIs(t, err, ErrSessionPolicyUnavailable)
}
