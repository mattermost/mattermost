// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

func TestAuthenticationPolicyStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("SeedBuiltIns", func(t *testing.T) { testAuthenticationPolicySeedBuiltIns(t, ss, s) })
	t.Run("ApplySettingsCopy", func(t *testing.T) { testAuthenticationPolicyApplySettingsCopy(t, ss, s) })
	t.Run("ApplySettingsCopyConcurrently", func(t *testing.T) { testAuthenticationPolicyApplySettingsCopyConcurrently(t, ss, s) })
	t.Run("ApplySettingsCopyWithoutPolicies", func(t *testing.T) { testAuthenticationPolicyApplySettingsCopyWithoutPolicies(t, ss, s) })
	t.Run("SaveCopiedSettings", func(t *testing.T) { testAuthenticationPolicySaveCopiedSettings(t, ss, s) })
	t.Run("Errors", func(t *testing.T) { testAuthenticationPolicyErrors(t, ss, s) })
	t.Run("CustomPolicies", func(t *testing.T) { testAuthenticationPolicyCustomPolicies(t, ss, s) })
	t.Run("CustomPoliciesConcurrently", func(t *testing.T) { testAuthenticationPolicyCustomPoliciesConcurrently(t, ss, s) })
	t.Run("CustomPolicyErrors", func(t *testing.T) { testAuthenticationPolicyCustomPolicyErrors(t, ss, s) })
	t.Run("UpdateEmergencyAccess", func(t *testing.T) { testAuthenticationPolicyUpdateEmergencyAccess(t, ss, s) })
	t.Run("SessionPolicies", func(t *testing.T) { testAuthenticationPolicySessionPolicies(t, ss, s) })
	t.Run("SessionPolicyErrors", func(t *testing.T) { testAuthenticationPolicySessionPolicyErrors(t, ss, s) })
}

func resetAuthenticationPolicies(t *testing.T, s SqlStore) {
	t.Helper()
	deleteRows := func() {
		for _, table := range []string{"SettingsCopyRecords", "AuthenticationPolicies", "SessionPolicies"} {
			_, err := s.GetMaster().Exec("DELETE FROM " + table)
			require.NoError(t, err)
		}
	}
	deleteRows()
	t.Cleanup(deleteRows)
}

func countRows(t *testing.T, s SqlStore, table string) int {
	t.Helper()
	var n int
	require.NoError(t, s.GetMaster().Get(&n, "SELECT COUNT(*) FROM "+table))
	return n
}

func testAuthenticationPolicySeedBuiltIns(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	_, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr)
	_, err = policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
	require.ErrorAs(t, err, &nfErr)

	first := model.BuiltInAuthenticationPolicies()
	require.NoError(t, policies.SeedBuiltIns(first, model.BuiltInSessionPolicies()))

	emergency, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
	require.NoError(t, err)
	assert.Equal(t, first[0].Id, emergency.Id)
	assert.Equal(t, model.AuthenticationPolicyModeOff, emergency.Mode, "Emergency access starts off")
	assert.Empty(t, emergency.NamedAccountIds)
	assert.NotNil(t, emergency.NamedAccountIds)

	defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	require.NoError(t, err)
	assert.Equal(t, "Default", defaultPolicy.Name)
	assert.Equal(t, model.AuthenticationPolicyModeEnforced, defaultPolicy.Mode)
	assert.Nil(t, defaultPolicy.Settings.EnforceMultifactorAuthentication, "the copy fills the MFA page")

	sso, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
	require.NoError(t, err)
	assert.Equal(t, "Single sign-on", sso.Name)
	assert.Nil(t, sso.MaxLengthWebHours)

	t.Run("seeding again keeps the first rows", func(t *testing.T) {
		require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))
		again, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, defaultPolicy.Id, again.Id)
		assert.Equal(t, 2, countRows(t, s, "AuthenticationPolicies"))
		assert.Equal(t, 2, countRows(t, s, "SessionPolicies"))
	})

	t.Run("a policy that is not built in is refused", func(t *testing.T) {
		require.Error(t, policies.SeedBuiltIns([]*model.AuthenticationPolicy{{Id: model.NewId(), Name: "Other"}}, nil))
		require.Error(t, policies.SeedBuiltIns(nil, []*model.SessionPolicy{{Id: model.NewId(), Name: "Other"}}))
		assert.Equal(t, 2, countRows(t, s, "AuthenticationPolicies"))
		assert.Equal(t, 2, countRows(t, s, "SessionPolicies"))
	})
}

func newTestSettingsCopy(webHours int) *model.SettingsCopy {
	cfg := &model.Config{}
	cfg.SetDefaults()
	*cfg.ServiceSettings.SessionLengthWebInHours = webHours
	*cfg.ServiceSettings.EnforceMultifactorAuthentication = true
	*cfg.ServiceSettings.SessionLengthSSOInHours = 12
	return model.NewRelease1ASettingsCopy(cfg)
}

func testAuthenticationPolicyApplySettingsCopy(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()
	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))

	_, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	var nfErr *store.ErrNotFound
	require.ErrorAs(t, err, &nfErr)

	settingsCopy := newTestSettingsCopy(100)
	applied, err := policies.ApplySettingsCopy(settingsCopy)
	require.NoError(t, err)
	require.True(t, applied)

	record, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
	require.NoError(t, err)
	assert.Equal(t, model.Release1ACopiedSettings, record.CopiedKeys)
	assert.Equal(t, settingsCopy.Record.Fingerprints, record.Fingerprints)
	assert.Equal(t, settingsCopy.Record.CreateAt, record.CreateAt)

	defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	require.NoError(t, err)
	assert.Equal(t, new(true), defaultPolicy.Settings.EnforceMultifactorAuthentication)
	defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
	require.NoError(t, err)
	assert.Equal(t, new(100), defaultSession.MaxLengthWebHours)
	assert.Equal(t, new(100), defaultSession.MaxLengthDesktopHours)
	assert.Nil(t, defaultSession.MaxConcurrentSessions)
	sso, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
	require.NoError(t, err)
	assert.Equal(t, new(12), sso.MaxLengthWebHours)
	assert.Nil(t, sso.MaxLengthMobileHours, "the Single sign-on policy sets only its own length")
	assert.Nil(t, sso.IdleTimeoutMinutes)

	t.Run("a second copy changes nothing", func(t *testing.T) {
		applied, err := policies.ApplySettingsCopy(newTestSettingsCopy(5))
		require.NoError(t, err)
		assert.False(t, applied)
		defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, new(100), defaultSession.MaxLengthWebHours)
		again, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
		require.NoError(t, err)
		assert.Equal(t, record, again)
	})
}

func testAuthenticationPolicyApplySettingsCopyConcurrently(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	const nodes = 4
	var wg sync.WaitGroup
	results := make([]bool, nodes)
	errs := make([]error, nodes)
	for i := range nodes {
		wg.Go(func() {
			if errs[i] = policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()); errs[i] != nil {
				return
			}
			results[i], errs[i] = policies.ApplySettingsCopy(newTestSettingsCopy(100 + i))
		})
	}
	wg.Wait()

	copies := 0
	winner := -1
	for i := range nodes {
		require.NoError(t, errs[i])
		if results[i] {
			copies++
			winner = i
		}
	}
	assert.Equal(t, 1, copies, "exactly one node copies")
	assert.Equal(t, 1, countRows(t, s, "SettingsCopyRecords"))
	assert.Equal(t, 2, countRows(t, s, "AuthenticationPolicies"))
	assert.Equal(t, 2, countRows(t, s, "SessionPolicies"))

	defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
	require.NoError(t, err)
	assert.Equal(t, new(100+winner), defaultSession.MaxLengthWebHours, "the values are the winner's")
}

func testAuthenticationPolicyApplySettingsCopyWithoutPolicies(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)

	applied, err := ss.AuthenticationPolicy().ApplySettingsCopy(newTestSettingsCopy(100))
	require.Error(t, err)
	assert.False(t, applied)
	assert.Equal(t, 0, countRows(t, s, "SettingsCopyRecords"), "a copy with nowhere to go is not recorded")
}

func testAuthenticationPolicyErrors(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	_, err := policies.GetBuiltIn("bad\x00kind")
	require.Error(t, err)
	_, err = policies.GetBuiltInSessionPolicy("bad\x00kind")
	require.Error(t, err)
	_, err = policies.GetSettingsCopyRecord("bad\x00id")
	require.Error(t, err)

	bad := model.BuiltInAuthenticationPolicies()
	bad[0].Name = "bad\x00name"
	require.Error(t, policies.SeedBuiltIns(bad, nil))
	badSession := model.BuiltInSessionPolicies()
	badSession[0].Name = "bad\x00name"
	require.Error(t, policies.SeedBuiltIns(nil, badSession))
	assert.Equal(t, 0, countRows(t, s, "AuthenticationPolicies"), "a failed seed leaves nothing behind")

	badCopy := newTestSettingsCopy(100)
	badCopy.Record.Id = "bad\x00id"
	_, err = policies.ApplySettingsCopy(badCopy)
	require.Error(t, err)

	_, err = s.GetMaster().Exec(`INSERT INTO AuthenticationPolicies (Id, Name, Position, Mode, BuiltIn, Settings, CreateAt, UpdateAt)
		VALUES ($1, 'Default', 1, 'enforced', 'default', '[]', 1, 1)`, model.NewId())
	require.NoError(t, err)
	_, err = policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	require.Error(t, err, "settings that are not an object do not read")

	_, err = s.GetMaster().Exec(`INSERT INTO SettingsCopyRecords (Id, CopiedKeys, Fingerprints, CreateAt) VALUES ('bad_keys', '{}', '{}', 1), ('bad_prints', '[]', '[]', 1)`)
	require.NoError(t, err)
	_, err = policies.GetSettingsCopyRecord("bad_keys")
	require.Error(t, err)
	_, err = policies.GetSettingsCopyRecord("bad_prints")
	require.Error(t, err)
}

func testAuthenticationPolicySaveCopiedSettings(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()
	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))
	settingsCopy := newTestSettingsCopy(100)
	_, err := policies.ApplySettingsCopy(settingsCopy)
	require.NoError(t, err)

	read := func(t *testing.T) (*model.AuthenticationPolicy, *model.SessionPolicy, *model.SessionPolicy, *model.SettingsCopyRecord) {
		t.Helper()
		defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		sso, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
		require.NoError(t, err)
		record, err := policies.GetSettingsCopyRecord(model.SettingsCopyRelease1A)
		require.NoError(t, err)
		return defaultPolicy, defaultSession, sso, record
	}

	t.Run("only the changed values are written", func(t *testing.T) {
		change, err := model.NewRelease1ASettingsChange(map[string]any{
			model.CopiedSettingEnableMfa:           false,
			model.CopiedSettingSessionLengthMobile: 7,
			model.CopiedSettingSessionLengthSSO:    3,
		})
		require.NoError(t, err)
		require.NoError(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))

		defaultPolicy, defaultSession, sso, record := read(t)
		assert.Equal(t, new(false), defaultPolicy.Settings.EnableMultifactorAuthentication)
		assert.Equal(t, new(true), defaultPolicy.Settings.EnforceMultifactorAuthentication, "the other MFA values stay")
		assert.Equal(t, new(7), defaultSession.MaxLengthMobileHours)
		assert.Equal(t, new(100), defaultSession.MaxLengthWebHours)
		assert.Equal(t, new(3), sso.MaxLengthWebHours)
		assert.Equal(t, new(3), sso.MaxLengthDesktopHours, "the desktop length followed the web length it equalled")
		assert.Equal(t, settingsCopy.Record.Fingerprints, record.Fingerprints, "no fingerprints given, none changed")
	})

	t.Run("a web length moves the desktop length only while they are equal", func(t *testing.T) {
		change, err := model.NewRelease1ASettingsChange(map[string]any{model.CopiedSettingSessionLengthWeb: 50})
		require.NoError(t, err)
		require.NoError(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))
		_, defaultSession, _, _ := read(t)
		assert.Equal(t, new(50), defaultSession.MaxLengthWebHours)
		assert.Equal(t, new(50), defaultSession.MaxLengthDesktopHours)

		_, err = s.GetMaster().Exec(`UPDATE SessionPolicies SET MaxLengthDesktopHours = 9 WHERE BuiltIn = 'default'`)
		require.NoError(t, err)
		change, err = model.NewRelease1ASettingsChange(map[string]any{model.CopiedSettingSessionLengthWeb: 60})
		require.NoError(t, err)
		require.NoError(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))
		_, defaultSession, _, _ = read(t)
		assert.Equal(t, new(60), defaultSession.MaxLengthWebHours)
		assert.Equal(t, new(9), defaultSession.MaxLengthDesktopHours, "a desktop length of its own stays")
	})

	t.Run("fingerprints are merged into the record", func(t *testing.T) {
		change, err := model.NewRelease1ASettingsChange(map[string]any{
			model.CopiedSettingSessionIdleTimeout:        11,
			model.CopiedSettingExtendSessionWithActivity: false,
			model.CopiedSettingTerminateOnPasswordChange: false,
			model.CopiedSettingGuestEnforceMfa:           true,
		})
		require.NoError(t, err)
		change.Fingerprints = map[string]string{model.CopiedSettingSessionIdleTimeout: model.SettingsFingerprint(11)}
		require.NoError(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))

		defaultPolicy, defaultSession, _, record := read(t)
		assert.Equal(t, new(true), defaultPolicy.Settings.GuestEnforceMultifactorAuthentication)
		assert.Equal(t, new(11), defaultSession.IdleTimeoutMinutes)
		assert.Equal(t, new(false), defaultSession.ExtendWithActivity)
		assert.Equal(t, new(false), defaultSession.TerminateOnPasswordChange)
		assert.Equal(t, model.SettingsFingerprint(11), record.Fingerprints[model.CopiedSettingSessionIdleTimeout])
		assert.Equal(t, settingsCopy.Record.Fingerprints[model.CopiedSettingSessionLengthWeb], record.Fingerprints[model.CopiedSettingSessionLengthWeb])
		assert.Len(t, record.Fingerprints, len(model.Release1ACopiedSettings))

		require.NoError(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, &model.CopiedSettingsChange{
			Fingerprints: map[string]string{model.CopiedSettingSessionLengthWeb: "x"},
		}))
		_, _, _, record = read(t)
		assert.Equal(t, "x", record.Fingerprints[model.CopiedSettingSessionLengthWeb], "fingerprints alone can be written")
	})

	t.Run("an empty change writes nothing", func(t *testing.T) {
		require.NoError(t, policies.SaveCopiedSettings("no_such_record", &model.CopiedSettingsChange{}))
	})

	t.Run("a missing row fails the whole change", func(t *testing.T) {
		before, beforeSession, _, _ := read(t)
		change, err := model.NewRelease1ASettingsChange(map[string]any{
			model.CopiedSettingEnforceMfa:          false,
			model.CopiedSettingSessionLengthMobile: 99,
		})
		require.NoError(t, err)
		change.Fingerprints = map[string]string{model.CopiedSettingEnforceMfa: "y"}
		require.Error(t, policies.SaveCopiedSettings("no_such_record", change))

		after, afterSession, _, _ := read(t)
		assert.Equal(t, before.Settings, after.Settings)
		assert.Equal(t, beforeSession.MaxLengthMobileHours, afterSession.MaxLengthMobileHours, "rolled back")

		_, err = s.GetMaster().Exec(`DELETE FROM SessionPolicies WHERE BuiltIn = 'sso'`)
		require.NoError(t, err)
		change, err = model.NewRelease1ASettingsChange(map[string]any{model.CopiedSettingSessionLengthSSO: 1})
		require.NoError(t, err)
		require.Error(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))
		_, err = s.GetMaster().Exec(`DELETE FROM AuthenticationPolicies`)
		require.NoError(t, err)
		change, err = model.NewRelease1ASettingsChange(map[string]any{model.CopiedSettingEnforceMfa: true})
		require.NoError(t, err)
		require.Error(t, policies.SaveCopiedSettings(model.SettingsCopyRelease1A, change))
	})
}

func newTestCustomPolicy(name string) *model.AuthenticationPolicy {
	now := model.GetMillis()
	return &model.AuthenticationPolicy{
		Id:                 model.NewId(),
		Name:               name,
		Mode:               model.AuthenticationPolicyModeEnforced,
		Who:                `"system_admin" in user.roles`,
		MfaRequired:        true,
		MfaMethods:         model.StringArray{model.SignInMfaTOTP},
		IfNoMethod:         model.AuthenticationPolicyIfNoMethodSetUp,
		AllowedProviderIds: model.StringArray{model.SignInProviderEmail},
		CreateAt:           now,
		UpdateAt:           now,
	}
}

// policyNames returns the names of every policy in order.
func policyNames(t *testing.T, policies store.AuthenticationPolicyStore) []string {
	t.Helper()
	all, err := policies.GetAll()
	require.NoError(t, err)
	names := make([]string, 0, len(all))
	for i, p := range all {
		assert.Equal(t, i, p.Position, "positions have no gaps")
		names = append(names, p.Name)
	}
	return names
}

func testAuthenticationPolicyCustomPolicies(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()
	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))
	assert.Equal(t, []string{"Emergency access", "Default"}, policyNames(t, policies))

	admins := newTestCustomPolicy("Admins")
	admins.ExtraConditions = []model.AuthenticationPolicyCondition{
		{Expression: `!signin.ip_address.inCIDR("10.0.0.0/8")`, Outcome: model.AuthenticationPolicyOutcomeRefuse},
	}
	saved, err := policies.Save(admins)
	require.NoError(t, err)
	assert.Equal(t, 1, saved.Position)

	guests := newTestCustomPolicy("Guests")
	guests.Who = "user.guest"
	_, err = policies.Save(guests)
	require.NoError(t, err)
	assert.Equal(t, []string{"Emergency access", "Admins", "Guests", "Default"}, policyNames(t, policies),
		"a new policy goes just above Default")

	got, err := policies.Get(admins.Id)
	require.NoError(t, err)
	assert.Equal(t, admins.ExtraConditions, got.ExtraConditions)
	assert.Equal(t, admins.MfaMethods, got.MfaMethods)
	assert.Empty(t, got.BuiltIn)

	t.Run("update keeps the position", func(t *testing.T) {
		changed := got.Clone()
		changed.Name = "System admins"
		changed.Mode = model.AuthenticationPolicyModeReportOnly
		changed.ExtraConditions = nil
		changed.AllowedProviderIds = model.StringArray{model.SignInProviderEmail, model.SignInProviderSaml}
		changed.UpdateAt = got.UpdateAt + 1
		updated, err := policies.Update(changed)
		require.NoError(t, err)
		assert.Equal(t, 1, updated.Position)
		assert.Equal(t, "System admins", updated.Name)
		assert.Equal(t, model.AuthenticationPolicyModeReportOnly, updated.Mode)
		assert.Empty(t, updated.ExtraConditions)
		assert.NotNil(t, updated.ExtraConditions)
		assert.Equal(t, changed.AllowedProviderIds, updated.AllowedProviderIds)
		assert.Equal(t, got.CreateAt, updated.CreateAt)
	})

	t.Run("update never changes a built-in policy", func(t *testing.T) {
		defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		defaultPolicy.Name = "Renamed"
		_, err = policies.Update(defaultPolicy)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
		again, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
		require.NoError(t, err)
		assert.Equal(t, "Default", again.Name)
	})

	t.Run("reorder moves only the policies admins created", func(t *testing.T) {
		require.NoError(t, policies.Reorder([]string{guests.Id, admins.Id}))
		assert.Equal(t, []string{"Emergency access", "Guests", "System admins", "Default"}, policyNames(t, policies))

		var invalid *store.ErrInvalidInput
		emergency, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
		require.NoError(t, err)
		for name, ids := range map[string][]string{
			"one missing":   {guests.Id},
			"repeated":      {guests.Id, guests.Id},
			"unknown":       {guests.Id, model.NewId()},
			"built-in":      {guests.Id, admins.Id, emergency.Id},
			"built-in swap": {guests.Id, emergency.Id},
		} {
			require.ErrorAs(t, policies.Reorder(ids), &invalid, name)
		}
		assert.Equal(t, []string{"Emergency access", "Guests", "System admins", "Default"}, policyNames(t, policies))
	})

	t.Run("delete closes the gap", func(t *testing.T) {
		require.NoError(t, policies.Delete(guests.Id))
		assert.Equal(t, []string{"Emergency access", "System admins", "Default"}, policyNames(t, policies))
		_, err := policies.Get(guests.Id)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
		require.ErrorAs(t, policies.Delete(guests.Id), &nfErr)
	})

	t.Run("built-in policies cannot be deleted", func(t *testing.T) {
		var nfErr *store.ErrNotFound
		for _, builtIn := range []string{model.AuthenticationPolicyBuiltInEmergencyAccess, model.AuthenticationPolicyBuiltInDefault} {
			p, err := policies.GetBuiltIn(builtIn)
			require.NoError(t, err)
			require.ErrorAs(t, policies.Delete(p.Id), &nfErr)
		}
		assert.Equal(t, []string{"Emergency access", "System admins", "Default"}, policyNames(t, policies))
	})

	t.Run("session policies are read by ID", func(t *testing.T) {
		sso, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInSSO)
		require.NoError(t, err)
		got, err := policies.GetSessionPolicy(sso.Id)
		require.NoError(t, err)
		assert.Equal(t, sso, got)
		_, err = policies.GetSessionPolicy(model.NewId())
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
	})
}

func testAuthenticationPolicyCustomPoliciesConcurrently(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()
	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))

	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = policies.Save(newTestCustomPolicy("Policy"))
		})
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	names := policyNames(t, policies)
	require.Len(t, names, n+2)
	assert.Equal(t, "Emergency access", names[0])
	assert.Equal(t, "Default", names[n+1])
}

func testAuthenticationPolicyCustomPolicyErrors(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	var invalid *store.ErrInvalidInput
	builtIn := newTestCustomPolicy("Built in")
	builtIn.BuiltIn = model.AuthenticationPolicyBuiltInDefault
	_, err := policies.Save(builtIn)
	require.ErrorAs(t, err, &invalid)

	_, err = policies.Save(newTestCustomPolicy("Before seeding"))
	require.Error(t, err, "nothing is added before the built-in policies exist")
	require.Error(t, policies.Delete(model.NewId()))
	require.Error(t, policies.Reorder(nil))

	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))
	bad := newTestCustomPolicy("bad\x00name")
	_, err = policies.Save(bad)
	require.Error(t, err)
	assert.Equal(t, 2, countRows(t, s, "AuthenticationPolicies"), "a failed save leaves nothing behind")

	good, err := policies.Save(newTestCustomPolicy("Good"))
	require.NoError(t, err)
	good.Name = "bad\x00name"
	_, err = policies.Update(good)
	require.Error(t, err)
	_, err = policies.Get("bad\x00id")
	require.Error(t, err)
	_, err = policies.GetSessionPolicy("bad\x00id")
	require.Error(t, err)

	_, err = s.GetMaster().Exec(`UPDATE AuthenticationPolicies SET ExtraConditions = '{}' WHERE Id = $1`, good.Id)
	require.NoError(t, err)
	_, err = policies.GetAll()
	require.Error(t, err, "conditions that are not a list do not read")
}

func testAuthenticationPolicyUpdateEmergencyAccess(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	var nfErr *store.ErrNotFound
	_, err := policies.UpdateEmergencyAccess(model.BuiltInAuthenticationPolicies()[0])
	require.ErrorAs(t, err, &nfErr, "nothing to update before seeding")

	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))
	emergency, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInEmergencyAccess)
	require.NoError(t, err)

	accountID := model.NewId()
	changed := (&model.EmergencyAccessPolicyPatch{
		Mode:               model.AuthenticationPolicyModeEnforced,
		NamedAccountIds:    []string{accountID},
		AllowedProviderIds: []string{model.SignInProviderLdap},
	}).ApplyTo(emergency)
	changed.Name = "Renamed"
	changed.UpdateAt = emergency.UpdateAt + 1
	updated, err := policies.UpdateEmergencyAccess(changed)
	require.NoError(t, err)
	assert.Equal(t, model.AuthenticationPolicyModeEnforced, updated.Mode)
	assert.Equal(t, model.StringArray{accountID}, updated.NamedAccountIds)
	assert.Equal(t, model.StringArray{model.SignInProviderEmail, model.SignInProviderLdap}, updated.AllowedProviderIds)
	assert.Equal(t, model.StringArray{model.SignInMfaTOTP}, updated.MfaMethods)
	assert.True(t, updated.MfaRequired)
	assert.Equal(t, "Emergency access", updated.Name, "the name is not changed")
	assert.Equal(t, 0, updated.Position)
	assert.Equal(t, changed.UpdateAt, updated.UpdateAt)

	defaultPolicy, err := policies.GetBuiltIn(model.AuthenticationPolicyBuiltInDefault)
	require.NoError(t, err)
	assert.Empty(t, defaultPolicy.NamedAccountIds, "only the Emergency access policy changes")

	changed.Mode = "bad\x00mode"
	_, err = policies.UpdateEmergencyAccess(changed)
	require.Error(t, err)
}

func newTestSessionPolicy(name string) *model.SessionPolicy {
	now := model.GetMillis()
	return &model.SessionPolicy{
		Id:                    model.NewId(),
		Name:                  name,
		MaxLengthWebHours:     model.NewPointer(8),
		MaxLengthMobileHours:  model.NewPointer(0),
		MaxConcurrentSessions: model.NewPointer(3),
		WhenLimitReached:      model.SessionPolicyWhenLimitRefuseNew,
		AccessTokens:          model.SessionPolicyAccessTokensNotAllowed,
		CreateAt:              now,
		UpdateAt:              now,
	}
}

func sessionPolicyNames(t *testing.T, policies store.AuthenticationPolicyStore) []string {
	t.Helper()
	all, err := policies.GetAllSessionPolicies()
	require.NoError(t, err)
	names := make([]string, 0, len(all))
	for _, p := range all {
		names = append(names, p.Name)
	}
	return names
}

func testAuthenticationPolicySessionPolicies(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()
	require.NoError(t, policies.SeedBuiltIns(model.BuiltInAuthenticationPolicies(), model.BuiltInSessionPolicies()))

	contractors := newTestSessionPolicy("Contractors")
	saved, err := policies.SaveSessionPolicy(contractors)
	require.NoError(t, err)
	assert.Equal(t, contractors, saved)
	later := newTestSessionPolicy("Admins")
	later.CreateAt = contractors.CreateAt + 1
	_, err = policies.SaveSessionPolicy(later)
	require.NoError(t, err)
	assert.Equal(t, []string{"Default", "Single sign-on", "Contractors", "Admins"}, sessionPolicyNames(t, policies),
		"built-in policies come first, then the oldest")

	t.Run("save never makes a built-in policy", func(t *testing.T) {
		builtIn := newTestSessionPolicy("Another default")
		builtIn.BuiltIn = model.SessionPolicyBuiltInDefault
		saved, err := policies.SaveSessionPolicy(builtIn)
		require.NoError(t, err)
		assert.Empty(t, saved.BuiltIn)
		require.NoError(t, policies.DeleteSessionPolicy(saved.Id))
	})

	t.Run("update changes every limit", func(t *testing.T) {
		changed := contractors.Clone()
		changed.Name = "Contractors and vendors"
		changed.MaxLengthWebHours = nil
		changed.MaxLengthDesktopHours = model.NewPointer(4)
		changed.IdleTimeoutMinutes = model.NewPointer(30)
		changed.ExtendWithActivity = model.NewPointer(false)
		changed.MaxAgeHours = model.NewPointer(72)
		changed.MaxConcurrentSessions = model.NewPointer(1)
		changed.WhenLimitReached = model.SessionPolicyWhenLimitEndLRU
		changed.AccessTokens = ""
		changed.UpdateAt++
		updated, err := policies.UpdateSessionPolicy(changed)
		require.NoError(t, err)
		assert.Equal(t, changed, updated)
	})

	t.Run("update changes a built-in policy but not which one it is", func(t *testing.T) {
		defaultSession, err := policies.GetBuiltInSessionPolicy(model.SessionPolicyBuiltInDefault)
		require.NoError(t, err)
		changed := defaultSession.Clone()
		changed.MaxConcurrentSessions = model.NewPointer(5)
		updated, err := policies.UpdateSessionPolicy(changed)
		require.NoError(t, err)
		assert.Equal(t, 5, *updated.MaxConcurrentSessions)

		changed.BuiltIn = model.SessionPolicyBuiltInSSO
		_, err = policies.UpdateSessionPolicy(changed)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
		changed.BuiltIn = ""
		_, err = policies.UpdateSessionPolicy(changed)
		require.ErrorAs(t, err, &nfErr)
	})

	t.Run("a policy an authentication policy attaches is not deleted", func(t *testing.T) {
		attaching := newTestCustomPolicy("Contractors")
		attaching.SessionPolicyId = contractors.Id
		attaching, err := policies.Save(attaching)
		require.NoError(t, err)

		var conflict *store.ErrConflict
		require.ErrorAs(t, policies.DeleteSessionPolicy(contractors.Id), &conflict)

		require.NoError(t, policies.Delete(attaching.Id))
		require.NoError(t, policies.DeleteSessionPolicy(contractors.Id))
		assert.Equal(t, []string{"Default", "Single sign-on", "Admins"}, sessionPolicyNames(t, policies))
	})

	t.Run("a policy cannot attach a session policy that does not exist", func(t *testing.T) {
		var invalid *store.ErrInvalidInput
		attaching := newTestCustomPolicy("Attaching nothing")
		attaching.SessionPolicyId = model.NewId()
		_, err := policies.Save(attaching)
		require.ErrorAs(t, err, &invalid)

		attaching.SessionPolicyId = ""
		saved, err := policies.Save(attaching)
		require.NoError(t, err)
		saved.SessionPolicyId = model.NewId()
		_, err = policies.Update(saved)
		require.ErrorAs(t, err, &invalid)
		require.NoError(t, policies.Delete(saved.Id))
	})

	t.Run("built-in and missing policies are not deleted", func(t *testing.T) {
		var invalid *store.ErrInvalidInput
		for _, builtIn := range []string{model.SessionPolicyBuiltInDefault, model.SessionPolicyBuiltInSSO} {
			p, err := policies.GetBuiltInSessionPolicy(builtIn)
			require.NoError(t, err)
			require.ErrorAs(t, policies.DeleteSessionPolicy(p.Id), &invalid)
		}
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, policies.DeleteSessionPolicy(model.NewId()), &nfErr)
		assert.Len(t, sessionPolicyNames(t, policies), 3)
	})
}

func testAuthenticationPolicySessionPolicyErrors(t *testing.T, ss store.Store, s SqlStore) {
	resetAuthenticationPolicies(t, s)
	policies := ss.AuthenticationPolicy()

	all, err := policies.GetAllSessionPolicies()
	require.NoError(t, err)
	assert.Empty(t, all)

	bad := newTestSessionPolicy("bad\x00name")
	_, err = policies.SaveSessionPolicy(bad)
	require.Error(t, err)
	_, err = policies.UpdateSessionPolicy(bad)
	require.Error(t, err)
	require.Error(t, policies.DeleteSessionPolicy("bad\x00id"))

	good, err := policies.SaveSessionPolicy(newTestSessionPolicy("Good"))
	require.NoError(t, err)
	good.Name = "bad\x00name"
	_, err = policies.UpdateSessionPolicy(good)
	require.Error(t, err)
}
