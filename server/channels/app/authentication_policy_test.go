// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
)

// fakePolicyChecker stands in for the enterprise package.
type fakePolicyChecker struct {
	mu      sync.Mutex
	err     error
	checked []*model.AuthenticationPolicy

	simErr      error
	simPolicies []*model.AuthenticationPolicy
	simUsers    []model.AuthenticationPolicySimulationUser
	simSignIn   *model.AuthenticationPolicySignIn
	simVerdict  *model.AuthenticationPolicyVerdict

	// verdict decides Evaluate; unset, Evaluate fails.
	verdict      func(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest) (*model.AuthenticationPolicyVerdict, error)
	evalPolicies []*model.AuthenticationPolicy
	evalRequests []model.AuthenticationPolicyRequest
}

func (f *fakePolicyChecker) Evaluate(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest, _ *model.License) (*model.AuthenticationPolicyVerdict, error) {
	f.mu.Lock()
	f.evalPolicies = policies
	f.evalRequests = append(f.evalRequests, request)
	decide := f.verdict
	f.mu.Unlock()
	if decide == nil {
		return nil, errors.New("no verdict set")
	}
	return decide(policies, request)
}

func (f *fakePolicyChecker) decide(verdict *model.AuthenticationPolicyVerdict, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verdict = func([]*model.AuthenticationPolicy, model.AuthenticationPolicyRequest) (*model.AuthenticationPolicyVerdict, error) {
		if verdict == nil {
			return nil, err
		}
		v := *verdict
		return &v, err
	}
}

func (f *fakePolicyChecker) evaluations() []model.AuthenticationPolicyRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.evalRequests)
}

func (f *fakePolicyChecker) Simulate(policies []*model.AuthenticationPolicy, users []model.AuthenticationPolicySimulationUser, signIn *model.AuthenticationPolicySignIn, _ *model.License) (*model.AuthenticationPolicySimulation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.simPolicies, f.simUsers, f.simSignIn = policies, users, signIn
	if f.simErr != nil {
		return nil, f.simErr
	}
	results := make([]model.AuthenticationPolicySimulationResult, 0, len(users))
	for _, u := range users {
		results = append(results, model.AuthenticationPolicySimulationResult{UserId: u.Subject.ID, Verdict: f.simVerdict})
	}
	return &model.AuthenticationPolicySimulation{Users: results}, nil
}

func (f *fakePolicyChecker) CheckPolicy(policy *model.AuthenticationPolicy, _ *model.License) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checked = append(f.checked, policy)
	return f.err
}

func (f *fakePolicyChecker) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.checked)
}

func setupAuthenticationPolicies(t *testing.T, th *TestHelper) *fakePolicyChecker {
	t.Helper()
	resetAuthSettings(t, th)
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(true)
	require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
	checker := &fakePolicyChecker{}
	th.App.Srv().AuthenticationPolicy = checker
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
	t.Cleanup(func() {
		th.App.Srv().AuthenticationPolicy = nil
		th.App.Srv().SetLicense(nil)
		deleteReevaluationJobs(t, th)
	})
	return checker
}

// deleteReevaluationJobs keeps the re-evaluations a test asked for from
// running against a later test's sessions.
func deleteReevaluationJobs(t *testing.T, th *TestHelper) {
	t.Helper()
	_, err := th.GetSqlStore().GetMaster().Exec("DELETE FROM Jobs WHERE Type = $1", model.JobTypeAuthSessionReevaluation)
	require.NoError(t, err)
}

func newAppTestPolicy(name string) *model.AuthenticationPolicy {
	return &model.AuthenticationPolicy{
		Name:               name,
		Mode:               model.AuthenticationPolicyModeEnforced,
		Who:                `"system_admin" in user.roles`,
		MfaRequired:        true,
		MfaMethods:         model.StringArray{model.SignInMfaTOTP},
		IfNoMethod:         model.AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: model.StringArray{model.SignInProviderEmail},
	}
}

func cachedPolicyNames(t *testing.T, th *TestHelper) []string {
	t.Helper()
	policies, err := th.App.Srv().authenticationPolicies()
	require.NoError(t, err)
	names := make([]string, 0, len(policies))
	for _, p := range policies {
		names = append(names, p.Name)
	}
	return names
}

func authSettingsMessages(cluster *captureClusterMock) int {
	n := 0
	for _, msg := range cluster.snapshot() {
		if msg.Event == model.ClusterEventAuthSettingsChanged {
			n++
		}
	}
	return n
}

func TestAuthenticationPolicyCRUD(t *testing.T) {
	cluster := &captureClusterMock{}
	th := SetupWithClusterMock(t, cluster)
	checker := setupAuthenticationPolicies(t, th)
	cluster.reset()

	admins, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Admins"))
	require.NoError(t, err)
	assert.True(t, model.IsValidId(admins.Id))
	assert.Equal(t, 1, admins.Position)
	assert.NotZero(t, admins.CreateAt)
	assert.Equal(t, 1, checker.calls())
	assert.Equal(t, []string{"Emergency access", "Admins", "Default"}, cachedPolicyNames(t, th), "this node reads the change at once")
	assert.Equal(t, 1, authSettingsMessages(cluster), "the other nodes are told")

	guests := newAppTestPolicy("Guests")
	guests.Id = model.NewId()
	guests.BuiltIn = model.AuthenticationPolicyBuiltInDefault
	_, err = th.App.CreateAuthenticationPolicy(th.Context, guests)
	assert.Equal(t, "model.authentication_policy.is_valid.built_in.app_error", appErrorId(t, err))
	guests.BuiltIn = ""
	guests, err = th.App.CreateAuthenticationPolicy(th.Context, guests)
	require.NoError(t, err)

	all, err := th.App.GetAuthenticationPolicies()
	require.NoError(t, err)
	require.Len(t, all, 4)
	assert.Equal(t, model.AuthenticationPolicyBuiltInEmergencyAccess, all[0].BuiltIn)
	assert.Equal(t, model.AuthenticationPolicyBuiltInDefault, all[3].BuiltIn)

	got, err := th.App.GetAuthenticationPolicy(guests.Id)
	require.NoError(t, err)
	assert.Equal(t, "Guests", got.Name)
	_, err = th.App.GetAuthenticationPolicy(model.NewId())
	assert.Equal(t, "app.authentication_policy.not_found.app_error", appErrorId(t, err))

	t.Run("update", func(t *testing.T) {
		cluster.reset()
		changed := admins.Clone()
		changed.Name = "System admins"
		changed.Position = 7
		changed.CreateAt = 1
		updated, err := th.App.UpdateAuthenticationPolicy(th.Context, changed)
		require.NoError(t, err)
		assert.Equal(t, "System admins", updated.Name)
		assert.Equal(t, 1, updated.Position, "position changes only by reordering")
		assert.Equal(t, admins.CreateAt, updated.CreateAt)
		assert.Contains(t, cachedPolicyNames(t, th), "System admins")
		assert.Equal(t, 1, authSettingsMessages(cluster))

		missing := changed.Clone()
		missing.Id = model.NewId()
		_, err = th.App.UpdateAuthenticationPolicy(th.Context, missing)
		assert.Equal(t, "app.authentication_policy.not_found.app_error", appErrorId(t, err))

		invalid := updated.Clone()
		invalid.AllowedProviderIds = nil
		_, err = th.App.UpdateAuthenticationPolicy(th.Context, invalid)
		assert.Equal(t, "model.authentication_policy.is_valid.allowed_provider_ids.app_error", appErrorId(t, err))
	})

	t.Run("built-in policies are not changed here", func(t *testing.T) {
		for _, builtIn := range []string{model.AuthenticationPolicyBuiltInDefault, model.AuthenticationPolicyBuiltInEmergencyAccess} {
			p, err := th.App.Srv().Store().AuthenticationPolicy().GetBuiltIn(builtIn)
			require.NoError(t, err)
			changed := newAppTestPolicy("Renamed")
			changed.Id = p.Id
			_, err = th.App.UpdateAuthenticationPolicy(th.Context, changed)
			assert.Equal(t, "app.authentication_policy.built_in.app_error", appErrorId(t, err), builtIn)
			assert.Equal(t, "app.authentication_policy.built_in.app_error", appErrorId(t, th.App.DeleteAuthenticationPolicy(th.Context, p.Id)), builtIn)
		}
	})

	t.Run("reorder", func(t *testing.T) {
		cluster.reset()
		ordered, err := th.App.ReorderAuthenticationPolicies(th.Context, []string{guests.Id, admins.Id})
		require.NoError(t, err)
		require.Len(t, ordered, 4)
		assert.Equal(t, guests.Id, ordered[1].Id)
		assert.Equal(t, []string{"Emergency access", "Guests", "System admins", "Default"}, cachedPolicyNames(t, th))
		assert.Equal(t, 1, authSettingsMessages(cluster))

		_, err = th.App.ReorderAuthenticationPolicies(th.Context, []string{guests.Id})
		assert.Equal(t, "app.authentication_policy.order.app_error", appErrorId(t, err))
	})

	t.Run("delete", func(t *testing.T) {
		cluster.reset()
		require.NoError(t, th.App.DeleteAuthenticationPolicy(th.Context, guests.Id))
		assert.Equal(t, []string{"Emergency access", "System admins", "Default"}, cachedPolicyNames(t, th))
		assert.Equal(t, 1, authSettingsMessages(cluster))
		assert.Equal(t, "app.authentication_policy.not_found.app_error", appErrorId(t, th.App.DeleteAuthenticationPolicy(th.Context, guests.Id)))
	})
}

// License drop, option A: what is saved keeps working and can be viewed,
// turned off and deleted, but not added to or edited.
func TestAuthenticationPolicyLicenseDrop(t *testing.T) {
	th := Setup(t)
	checker := setupAuthenticationPolicies(t, th)

	first, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("First"))
	require.NoError(t, err)
	second, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Second"))
	require.NoError(t, err)

	for name, license := range map[string]*model.License{
		"expired":      nil,
		"professional": model.NewTestLicenseSKU(model.LicenseShortSkuProfessional),
	} {
		t.Run(name, func(t *testing.T) {
			th.App.Srv().SetLicense(license)
			t.Cleanup(func() { th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)) })
			calls := checker.calls()

			_, err := th.App.GetAuthenticationPolicies()
			require.NoError(t, err, "policies can be viewed")

			_, err = th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Third"))
			assert.Equal(t, "app.authentication_policy.license.app_error", appErrorId(t, err))

			renamed := first.Clone()
			renamed.Name = "Renamed"
			_, err = th.App.UpdateAuthenticationPolicy(th.Context, renamed)
			assert.Equal(t, "app.authentication_policy.license.app_error", appErrorId(t, err))

			_, err = th.App.ReorderAuthenticationPolicies(th.Context, []string{second.Id, first.Id})
			assert.Equal(t, "app.authentication_policy.license.app_error", appErrorId(t, err))

			off := first.Clone()
			off.Mode = model.AuthenticationPolicyModeOff
			updated, err := th.App.UpdateAuthenticationPolicy(th.Context, off)
			require.NoError(t, err, "a policy can be turned off")
			assert.Equal(t, model.AuthenticationPolicyModeOff, updated.Mode)
			assert.Equal(t, calls, checker.calls(), "turning off checks nothing the license limits")

			on := updated.Clone()
			on.Mode = model.AuthenticationPolicyModeEnforced
			_, err = th.App.UpdateAuthenticationPolicy(th.Context, on)
			assert.Equal(t, "app.authentication_policy.license.app_error", appErrorId(t, err), "turning it on again is an edit")
		})
	}

	t.Run("a policy above the tier can be turned off and deleted, not edited", func(t *testing.T) {
		checker.err = errors.Join(model.ErrAuthenticationPolicyTier, errors.New("who reads user.groups"))
		t.Cleanup(func() { checker.err = nil })

		renamed := second.Clone()
		renamed.Name = "Renamed"
		_, err := th.App.UpdateAuthenticationPolicy(th.Context, renamed)
		assert.Equal(t, "app.authentication_policy.tier.app_error", appErrorId(t, err))
		assert.Equal(t, http.StatusForbidden, model.AsAppError(err).StatusCode)

		off := second.Clone()
		off.Mode = model.AuthenticationPolicyModeOff
		_, err = th.App.UpdateAuthenticationPolicy(th.Context, off)
		require.NoError(t, err)
		require.NoError(t, th.App.DeleteAuthenticationPolicy(th.Context, second.Id))
	})

	t.Run("Entry counts as Enterprise", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry))
		t.Cleanup(func() { th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise)) })
		_, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Entry"))
		require.NoError(t, err)
	})
}

func TestAuthenticationPolicyChecks(t *testing.T) {
	th := Setup(t)
	checker := setupAuthenticationPolicies(t, th)

	t.Run("an expression that does not compile", func(t *testing.T) {
		checker.err = errors.New(`who: Syntax error: mismatched input '<EOF>'`)
		t.Cleanup(func() { checker.err = nil })
		_, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Broken"))
		appErr := model.AsAppError(err)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.authentication_policy.expression.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Error(), "mismatched input")
	})

	t.Run("a server that cannot check expressions refuses", func(t *testing.T) {
		th.App.Srv().AuthenticationPolicy = nil
		t.Cleanup(func() { th.App.Srv().AuthenticationPolicy = checker })
		_, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Unchecked"))
		assert.Equal(t, "app.authentication_policy.unavailable.app_error", appErrorId(t, err))
	})

	t.Run("an attached session policy must exist", func(t *testing.T) {
		p := newAppTestPolicy("Sessions")
		p.SessionPolicyId = model.NewId()
		_, err := th.App.CreateAuthenticationPolicy(th.Context, p)
		assert.Equal(t, "app.authentication_policy.session_policy_not_found.app_error", appErrorId(t, err))

		p.SessionPolicyId = builtInSessionPolicy(t, th, model.SessionPolicyBuiltInSSO).Id
		saved, err := th.App.CreateAuthenticationPolicy(th.Context, p)
		require.NoError(t, err)
		assert.Equal(t, p.SessionPolicyId, saved.SessionPolicyId)
	})

	t.Run("nothing is saved when a check fails", func(t *testing.T) {
		before, err := th.App.GetAuthenticationPolicies()
		require.NoError(t, err)
		p := newAppTestPolicy("")
		_, err = th.App.CreateAuthenticationPolicy(th.Context, p)
		assert.Equal(t, "model.authentication_policy.is_valid.name.app_error", appErrorId(t, err))
		after, err := th.App.GetAuthenticationPolicies()
		require.NoError(t, err)
		assert.Len(t, after, len(before))
	})
}

func TestAuthenticationPolicyFlagOff(t *testing.T) {
	th := Setup(t)
	checker := setupAuthenticationPolicies(t, th)
	saved, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Saved"))
	require.NoError(t, err)
	th.App.Srv().platform.SetMultiAuthPolicyEnabled(false)

	_, err = th.App.GetAuthenticationPolicies()
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
	assert.Equal(t, http.StatusNotImplemented, model.AsAppError(err).StatusCode)
	_, err = th.App.GetAuthenticationPolicy(saved.Id)
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
	_, err = th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("New"))
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
	_, err = th.App.UpdateAuthenticationPolicy(th.Context, saved)
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
	_, err = th.App.ReorderAuthenticationPolicies(th.Context, []string{saved.Id})
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, err))
	assert.Equal(t, "app.authentication_policy.disabled.app_error", appErrorId(t, th.App.DeleteAuthenticationPolicy(th.Context, saved.Id)))
	assert.Equal(t, 1, checker.calls())

	stored, err := th.App.Srv().Store().AuthenticationPolicy().Get(saved.Id)
	require.NoError(t, err, "turning the flag off keeps the policies")
	assert.Equal(t, "Saved", stored.Name)
}

func TestAuthenticationPolicyCache(t *testing.T) {
	breakPolicies := func(t *testing.T, th *TestHelper) {
		t.Helper()
		_, err := th.GetSqlStore().GetMaster().Exec(`UPDATE AuthenticationPolicies SET ExtraConditions = '{}' WHERE BuiltIn = 'default'`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := th.GetSqlStore().GetMaster().Exec(`UPDATE AuthenticationPolicies SET ExtraConditions = '[]' WHERE BuiltIn = 'default'`)
			require.NoError(t, err)
		})
	}

	t.Run("start reads the policies", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		assert.Equal(t, []string{"Emergency access", "Default"}, cachedPolicyNames(t, th))
	})

	t.Run("a change on another node is read", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		p := newAppTestPolicy("Elsewhere")
		p.Id = model.NewId()
		_, err := th.App.Srv().Store().AuthenticationPolicy().Save(p)
		require.NoError(t, err)
		assert.NotContains(t, cachedPolicyNames(t, th), "Elsewhere")

		th.App.Srv().clusterAuthSettingsChangedHandler(&model.ClusterMessage{Event: model.ClusterEventAuthSettingsChanged})
		assert.Contains(t, cachedPolicyNames(t, th), "Elsewhere")
	})

	t.Run("a failed read keeps the last policies read", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		_, err := th.App.CreateAuthenticationPolicy(th.Context, newAppTestPolicy("Kept"))
		require.NoError(t, err)
		breakPolicies(t, th)

		th.App.Srv().refreshAuthenticationPolicies()
		assert.Equal(t, []string{"Emergency access", "Kept", "Default"}, cachedPolicyNames(t, th))
		require.NoError(t, th.TestLogger.Flush())
		testlib.AssertLog(t, th.LogBuffer, mlog.LvlError.Name, "Failed to refresh the authentication policies; keeping the last ones read")
	})

	t.Run("a node that never read them refuses", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		breakPolicies(t, th)
		th.App.Srv().authPolicies.set(nil)

		_, err := th.App.Srv().authenticationPolicies()
		require.ErrorIs(t, err, ErrAuthenticationPoliciesUnavailable)
		assert.Error(t, th.App.Srv().setupMultiAuthPolicySettings(), "a start that cannot read them fails")
	})

	t.Run("a node that never read them reads them when asked", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		th.App.Srv().authPolicies.set(nil)
		assert.Equal(t, []string{"Emergency access", "Default"}, cachedPolicyNames(t, th))
	})

	t.Run("saving a copied setting updates the Default policy read", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnforceMultifactorAuthentication = true })
		policies, err := th.App.Srv().authenticationPolicies()
		require.NoError(t, err)
		defaultPolicy := policies[len(policies)-1]
		require.NotNil(t, defaultPolicy.Settings.EnforceMultifactorAuthentication)
		assert.True(t, *defaultPolicy.Settings.EnforceMultifactorAuthentication)
	})

	t.Run("the refresh timer is replaced, not added to, and stops", func(t *testing.T) {
		th := Setup(t)
		setupAuthenticationPolicies(t, th)
		first := th.App.Srv().authPolicies.refreshTask
		require.NotNil(t, first)
		require.NoError(t, th.App.Srv().setupMultiAuthPolicySettings())
		assert.NotSame(t, first, th.App.Srv().authPolicies.refreshTask)
		th.App.Srv().authPolicies.stopRefresh()
		assert.Nil(t, th.App.Srv().authPolicies.refreshTask)
		th.App.Srv().authPolicies.stopRefresh()
	})
}
