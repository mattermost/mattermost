// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

type swappableACS struct {
	einterfaces.AccessControlServiceInterface
	current atomic.Pointer[mocks.AccessControlServiceInterface]
}

func installSwappableACS(th *TestHelper) *swappableACS {
	slot := &swappableACS{}
	th.App.Srv().Channels().AccessControl = slot
	return slot
}

func (s *swappableACS) swap(m *mocks.AccessControlServiceInterface) *mocks.AccessControlServiceInterface {
	s.current.Store(m)
	return m
}

func (s *swappableACS) DeletePolicy(rctx request.CTX, id string) *model.AppError {
	return s.current.Load().DeletePolicy(rctx, id)
}

func (s *swappableACS) EvaluateSystemSettingPolicies(rctx request.CTX, subject model.Subject) (map[string]string, *model.AppError) {
	return s.current.Load().EvaluateSystemSettingPolicies(rctx, subject)
}

func (s *swappableACS) GetPolicy(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError) {
	return s.current.Load().GetPolicy(rctx, id)
}

func (s *swappableACS) HasMaskedValuesForCaller(rctx request.CTX, expression string, resolver model.MaskingFieldResolver) (bool, *model.AppError) {
	return s.current.Load().HasMaskedValuesForCaller(rctx, expression, resolver)
}

func (s *swappableACS) InvalidateAllPolicyCaches(rctx request.CTX) {
	if m := s.current.Load(); m != nil {
		m.InvalidateAllPolicyCaches(rctx)
	}
}

func (s *swappableACS) MergeExpressionWithMaskedValuesCanonical(rctx request.CTX, submittedExpr string, storedExpr string, resolver model.MaskingFieldResolver) (string, *model.AppError) {
	return s.current.Load().MergeExpressionWithMaskedValuesCanonical(rctx, submittedExpr, storedExpr, resolver)
}

func (s *swappableACS) OnPropertyFieldOptionsChanged(rctx request.CTX, fieldID string) {
	if m := s.current.Load(); m != nil {
		m.OnPropertyFieldOptionsChanged(rctx, fieldID)
	}
}

func (s *swappableACS) RoleHasSystemSettingPolicies(rctx request.CTX, role string, isBot bool) (bool, *model.AppError) {
	return s.current.Load().RoleHasSystemSettingPolicies(rctx, role, isBot)
}

func (s *swappableACS) SavePolicy(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
	return s.current.Load().SavePolicy(rctx, policy)
}

func (s *swappableACS) ValidateExpressionValuesForCaller(rctx request.CTX, expression string, resolver model.MaskingFieldResolver) *model.AppError {
	return s.current.Load().ValidateExpressionValuesForCaller(rctx, expression, resolver)
}

func TestEvaluateClientConfigOverrides(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		useCustomPushNotificationServer(cfg)
		cfg.FeatureFlags.ChannelPermissionActions = false
		cfg.FeatureFlags.SystemSettingPolicies = true
	}).InitBasic(t)
	thSlot := installSwappableACS(th)

	enableSystemSettingABAC := func(t *testing.T, target *TestHelper, slot *swappableACS) *mocks.AccessControlServiceInterface {
		t.Helper()
		mockACS := slot.swap(&mocks.AccessControlServiceInterface{})
		ok := target.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)

		target.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		return mockACS
	}

	sessionCtx := func(target *TestHelper, user *model.User) request.CTX {
		var props model.StringMap
		if user.IsBot {
			props = model.StringMap{model.SessionPropIsBot: model.SessionPropIsBotValue}
		}
		return request.EmptyContext(target.Server.Log()).WithSession(&model.Session{
			Id:     model.NewId(),
			UserId: user.Id,
			Roles:  user.GetRawRoles(),
			Props:  props,
		})
	}

	t.Run("returns empty map without calling PDP when unlicensed, ABAC disabled, flag disabled, or unauthenticated", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th, thSlot)
		rctx := sessionCtx(th, th.BasicUser)

		overrides, hasCandidate, err := th.App.evaluateClientConfigOverrides(request.EmptyContext(th.Server.Log()))
		require.NoError(t, err)
		assert.False(t, hasCandidate)
		assert.Empty(t, overrides)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(false)
		})
		overrides, err = th.App.EvaluateClientConfigOverrides(rctx)
		require.NoError(t, err)
		assert.Empty(t, overrides)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		overrides, err = th.App.EvaluateClientConfigOverrides(rctx)
		require.NoError(t, err)
		assert.Empty(t, overrides)

		mockACS.AssertNotCalled(t, "RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)

		flagDisabledTH := SetupConfig(t, func(cfg *model.Config) {
			useCustomPushNotificationServer(cfg)
			cfg.FeatureFlags.ChannelPermissionActions = false
			cfg.FeatureFlags.SystemSettingPolicies = false
		}).InitBasic(t)
		flagDisabledSlot := installSwappableACS(flagDisabledTH)
		flagDisabledMock := enableSystemSettingABAC(t, flagDisabledTH, flagDisabledSlot)
		overrides, err = flagDisabledTH.App.EvaluateClientConfigOverrides(sessionCtx(flagDisabledTH, flagDisabledTH.BasicUser))
		require.NoError(t, err)
		assert.Empty(t, overrides)
		flagDisabledMock.AssertNotCalled(t, "RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything)
		flagDisabledMock.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)
	})

	t.Run("short-circuits before building subject when role has no system_setting policies", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th, thSlot)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(false, nil).Once()

		bot, appErr := th.App.CreateBot(th.Context, &model.Bot{
			Username: "settingbot" + model.NewId()[:6],
			OwnerId:  th.BasicUser.Id,
		})
		require.Nil(t, appErr)
		t.Cleanup(func() { _ = th.App.PermanentDeleteBot(th.Context, bot.UserId) })
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)

		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, true).
			Return(false, nil).Once()

		// Use a nonexistent user ID on the member session so BuildAccessControlSubjectForSession
		// would error if it were reached.
		noSubjectCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
			Id:     model.NewId(),
			UserId: model.NewId(),
			Roles:  model.SystemUserRoleId,
		})
		overrides, hasCandidate, err := th.App.evaluateClientConfigOverrides(noSubjectCtx)
		require.NoError(t, err)
		assert.False(t, hasCandidate)
		assert.Empty(t, overrides)

		overrides, hasCandidate, err = th.App.evaluateClientConfigOverrides(sessionCtx(th, botUser))
		require.NoError(t, err)
		assert.False(t, hasCandidate)
		assert.Empty(t, overrides)

		mockACS.AssertNotCalled(t, "EvaluateSystemSettingPolicies", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("builds subject and returns PDP overrides when role has policies", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th, thSlot)
		expected := map[string]string{"MobileEnableBiometrics": "true"}

		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemAdminRoleId, false).
			Return(true, nil).Once()
		mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.MatchedBy(func(sub model.Subject) bool {
			return sub.ID == th.SystemAdminUser.Id &&
				sub.RoleForScope(model.AccessControlSubjectScopeSystem) == model.SystemAdminRoleId
		})).Return(expected, nil).Once()

		overrides, hasCandidate, err := th.App.evaluateClientConfigOverrides(sessionCtx(th, th.SystemAdminUser))
		require.NoError(t, err)
		assert.True(t, hasCandidate)
		assert.Equal(t, expected, overrides)
		mockACS.AssertExpectations(t)
	})

	t.Run("fails closed on RoleHasSystemSettingPolicies, subject build, or evaluation error", func(t *testing.T) {
		mockACS := enableSystemSettingABAC(t, th, thSlot)

		lookupFailure := model.NewAppError("RoleHasSystemSettingPolicies", "app.pdp.role_has_system_setting_policies.app_error", nil, "cache failure", http.StatusInternalServerError)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(false, lookupFailure).Once()

		overrides, hasCandidate, err := th.App.evaluateClientConfigOverrides(sessionCtx(th, th.BasicUser))
		require.Error(t, err)
		assert.False(t, hasCandidate)
		assert.Equal(t, lookupFailure, model.AsAppError(err))
		assert.Nil(t, overrides)

		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(true, nil).Once()
		missingUserCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
			Id:     model.NewId(),
			UserId: model.NewId(),
			Roles:  model.SystemUserRoleId,
		})
		overrides, hasCandidate, err = th.App.evaluateClientConfigOverrides(missingUserCtx)
		require.Error(t, err)
		assert.True(t, hasCandidate)
		assert.Nil(t, overrides)

		evalFailure := model.NewAppError("EvaluateSystemSettingPolicies", "app.pdp.access_evaluation.system_setting_policy.app_error", nil, "engine failure", http.StatusInternalServerError)
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, model.SystemUserRoleId, false).
			Return(true, nil).Once()
		mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.MatchedBy(func(sub model.Subject) bool {
			return sub.ID == th.BasicUser.Id
		})).Return(nil, evalFailure).Once()

		overrides, err = th.App.EvaluateClientConfigOverrides(sessionCtx(th, th.BasicUser))
		require.Error(t, err)
		assert.Equal(t, evalFailure, model.AsAppError(err))
		assert.Nil(t, overrides)

		mockACS.AssertExpectations(t)
	})
}

const (
	testSettingKeyBiometrics    = "MobileEnableBiometrics"
	testSettingKeyScreenCapture = "MobilePreventScreenCapture"
)

func registerTestSystemSettingDefs(t *testing.T) {
	t.Helper()
	prevDefs := model.SystemSettingDefinitions
	t.Cleanup(func() {
		model.SystemSettingDefinitions = prevDefs
	})
	boolDef := model.SystemSettingDefinition{
		Validate: func(val any) error {
			if _, ok := val.(bool); !ok {
				return errors.New("must be bool")
			}
			return nil
		},
		Format: func(val any) string {
			if val.(bool) {
				return "true"
			}
			return "false"
		},
	}
	model.SystemSettingDefinitions = map[string]model.SystemSettingDefinition{
		testSettingKeyBiometrics:    boolDef,
		testSettingKeyScreenCapture: boolDef,
	}
}

func newSystemSettingRule(expr string, values map[string]any, actions ...string) model.AccessControlPolicyRule {
	r := model.AccessControlPolicyRule{
		Actions:    actions,
		Expression: expr,
	}
	r.SetValues(values)
	return r
}

func TestSystemSettingRoleChain(t *testing.T) {
	assert.Nil(t, systemSettingRoleChain("", false))
	assert.Nil(t, systemSettingRoleChain(model.SystemAdminRoleId, true))
	assert.Nil(t, systemSettingRoleChain("system_bot", false))
	assert.Nil(t, systemSettingRoleChain("custom_role", false))
	assert.Equal(t, []string{model.SystemAdminRoleId, model.SystemUserRoleId}, systemSettingRoleChain(model.SystemAdminRoleId, false))
	assert.Equal(t, []string{model.SystemUserRoleId}, systemSettingRoleChain(model.SystemUserRoleId, false))
	assert.Equal(t, []string{model.SystemGuestRoleId}, systemSettingRoleChain(model.SystemGuestRoleId, false))
}

func TestCachedSystemSettingPolicyReferences(t *testing.T) {
	registerTestSystemSettingDefs(t)

	groupID := model.NewId()
	deptID := model.NewId()
	levelID := model.NewId()
	otherID := model.NewId()

	policyFor := func(exprs ...string) *cachedSystemSettingPolicy {
		p := &cachedSystemSettingPolicy{FieldIDs: map[string]struct{}{}, SessionAttributes: map[string]struct{}{}}
		for _, expr := range exprs {
			p.addExpressionReferences(expr)
		}
		return p
	}

	t.Run("fields named by ID across rules", func(t *testing.T) {
		p := policyFor(
			"user.id_"+groupID+".id_"+deptID+` == "finance"`,
			"_rank_gte(user.id_"+groupID+".id_"+levelID+`, 2)`,
		)
		assert.True(t, p.referencesField([]string{otherID, deptID}))
		assert.True(t, p.referencesField([]string{levelID}))
		assert.False(t, p.referencesField([]string{otherID}))
		assert.False(t, p.referencesField(nil))
		assert.False(t, p.referencesSessionAttribute([]string{model.SessionAttributesPropertyFieldIPAddress}))
	})

	t.Run("fields named by name count as every field", func(t *testing.T) {
		p := policyFor(`user.attributes.dept == "finance"`)
		assert.True(t, p.referencesField([]string{otherID}))
		assert.False(t, p.referencesField(nil))
	})

	t.Run("session attribute selectors", func(t *testing.T) {
		p := policyFor(`user.session.vpn_active == true || user . session . ip_address == "192.0.2.10"`)
		assert.True(t, p.referencesSessionAttribute([]string{"os_platform", "ip_address"}))
		assert.True(t, p.referencesSessionAttribute([]string{"vpn_active"}))
		assert.False(t, p.referencesSessionAttribute([]string{"os_platform"}))
		assert.False(t, p.referencesField([]string{otherID}))
	})

	t.Run("session root without a selector counts as every session attribute", func(t *testing.T) {
		p := policyFor(`user.session.vpn_active == true && "ip_address" in user.session`)
		assert.True(t, p.referencesSessionAttribute([]string{"os_platform"}))
		assert.False(t, p.referencesSessionAttribute(nil))
	})

	t.Run("newCachedSystemSettingPolicy indexes only contributing rules", func(t *testing.T) {
		ignoredFieldID := model.NewId()
		cached, ok := newCachedSystemSettingPolicy(&model.AccessControlPolicy{
			ID:    model.NewId(),
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					"user.id_"+groupID+".id_"+deptID+` == "finance"`,
					map[string]any{testSettingKeyBiometrics: true, "UnregisteredKey": true},
					testSettingKeyBiometrics,
					"UnregisteredKey",
				),
				newSystemSettingRule("", map[string]any{testSettingKeyScreenCapture: true}, testSettingKeyScreenCapture),
				newSystemSettingRule(
					"user.id_"+groupID+".id_"+ignoredFieldID+` == "ignored"`,
					map[string]any{testSettingKeyBiometrics: false, "UnregisteredKey": true, testSettingKeyScreenCapture: "not-a-bool"},
					testSettingKeyBiometrics,
					"UnregisteredKey",
					testSettingKeyScreenCapture,
				),
			},
		})
		require.True(t, ok)
		assert.True(t, cached.referencesField([]string{deptID}))
		assert.False(t, cached.referencesField([]string{ignoredFieldID}))

		_, ok = newCachedSystemSettingPolicy(&model.AccessControlPolicy{
			ID:    model.NewId(),
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{"UnregisteredKey": true}, "UnregisteredKey"),
			},
		})
		assert.False(t, ok)
	})
}

func policiesOfType(policies []*model.AccessControlPolicy, policyType string) []*model.AccessControlPolicy {
	var result []*model.AccessControlPolicy
	for _, p := range policies {
		if p.Type == policyType {
			result = append(result, p)
		}
	}
	return result
}

type staticPolicyStore struct {
	store.AccessControlPolicyStore

	mu       sync.Mutex
	onSearch func()
	policies []*model.AccessControlPolicy
}

func (s *staticPolicyStore) set(policies ...*model.AccessControlPolicy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policies = policies
}

func (s *staticPolicyStore) SearchPolicies(_ request.CTX, opts model.AccessControlPolicySearch) ([]*model.AccessControlPolicy, int64, error) {
	s.mu.Lock()
	onSearch := s.onSearch
	matched := policiesOfType(s.policies, opts.Type)
	s.mu.Unlock()

	if onSearch != nil {
		onSearch()
	}

	start := 0
	if !opts.Cursor.IsEmpty() {
		start = len(matched)
		for i, p := range matched {
			if p.ID > opts.Cursor.ID {
				start = i
				break
			}
		}
	}
	page := matched[start:]
	if opts.Limit > 0 && len(page) > opts.Limit {
		page = page[:opts.Limit]
	}
	return page, int64(len(matched)), nil
}

// Non-master SearchPolicies reads of system_setting policies come from replica.
type replicaLagPolicyStore struct {
	store.AccessControlPolicyStore
	replica []*model.AccessControlPolicy
}

func (s *replicaLagPolicyStore) SearchPolicies(rctx request.CTX, opts model.AccessControlPolicySearch) ([]*model.AccessControlPolicy, int64, error) {
	if store.HasMaster(rctx.Context()) || opts.Type != model.AccessControlPolicyTypeSystemSetting {
		return s.AccessControlPolicyStore.SearchPolicies(rctx, opts)
	}
	policies := policiesOfType(s.replica, opts.Type)
	return policies, int64(len(policies)), nil
}

func TestSystemSettingPolicyCache(t *testing.T) {
	registerTestSystemSettingDefs(t)

	rctx := request.TestContext(t)
	policy := func(id, role string) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:    id,
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{role},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}
	}
	summary := func(policies []cachedSystemSettingPolicy) []string {
		result := make([]string, 0, len(policies))
		for _, p := range policies {
			result = append(result, p.ID+":"+p.Roles[0])
		}
		return result
	}

	t.Run("reloads from the master after an invalidation and detaches caller cancellation", func(t *testing.T) {
		id := model.NewId()
		saved := policy(id, model.SystemUserRoleId)
		primary := &staticPolicyStore{policies: []*model.AccessControlPolicy{saved}}
		policyStore := &replicaLagPolicyStore{AccessControlPolicyStore: primary, replica: []*model.AccessControlPolicy{saved}}
		c := newSystemSettingPolicyCache()

		canceledStdCtx, cancel := context.WithCancel(rctx.Context())
		cancel()
		policies, err := c.Get(rctx.WithContext(canceledStdCtx), policyStore)
		require.NoError(t, err)
		require.Equal(t, []string{id + ":" + model.SystemUserRoleId}, summary(policies))

		primary.set(policy(id, model.SystemAdminRoleId))
		c.Invalidate()

		policies, err = c.Get(rctx, policyStore)
		require.NoError(t, err)
		assert.Equal(t, []string{id + ":" + model.SystemAdminRoleId}, summary(policies))
	})

	t.Run("paginates past systemSettingPolicySearchPageSize", func(t *testing.T) {
		const totalPolicies = systemSettingPolicySearchPageSize + 5
		seeded := make([]*model.AccessControlPolicy, 0, totalPolicies)
		for i := range totalPolicies {
			id := model.NewId()
			// Lexicographic ordering by ID matches SearchPolicies.
			id = "p" + string(rune('a'+i/100)) + string(rune('a'+(i/10)%10)) + string(rune('a'+i%10)) + id[4:]
			seeded = append(seeded, policy(id, model.SystemUserRoleId))
		}
		primary := &staticPolicyStore{policies: seeded}
		c := newSystemSettingPolicyCache()

		policies, err := c.Get(rctx, primary)
		require.NoError(t, err)
		assert.Len(t, policies, totalPolicies)
	})

	t.Run("skips stale singleflight publication when invalidated mid-fetch and serializes concurrent invalidations", func(t *testing.T) {
		id := model.NewId()
		inFetch := make(chan struct{})
		releaseFetch := make(chan struct{})
		var firstFetch atomic.Bool
		firstFetch.Store(true)

		primary := &staticPolicyStore{
			policies: []*model.AccessControlPolicy{policy(id, model.SystemUserRoleId)},
			onSearch: func() {
				if firstFetch.CompareAndSwap(true, false) {
					close(inFetch)
					<-releaseFetch
				}
			},
		}
		c := newSystemSettingPolicyCache()

		done := make(chan []cachedSystemSettingPolicy, 1)
		go func() {
			got, fetchErr := c.Get(rctx, primary)
			assert.NoError(t, fetchErr)
			done <- got
		}()

		<-inFetch
		primary.set(policy(id, model.SystemAdminRoleId))
		c.Invalidate()
		close(releaseFetch)

		first := <-done
		assert.Equal(t, []string{id + ":" + model.SystemUserRoleId}, summary(first))
		assert.Nil(t, c.entries.Load(), "in-flight fetch from older generation must not populate cache")

		second, err := c.Get(rctx, primary)
		require.NoError(t, err)
		assert.Equal(t, []string{id + ":" + model.SystemAdminRoleId}, summary(second))
	})
}

func TestValidateSystemSettingPolicyOnSave(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, func(cfg *model.Config) {
		useCustomPushNotificationServer(cfg)
		cfg.FeatureFlags.ChannelPermissionActions = false
		cfg.FeatureFlags.AttributeValueMasking = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)
	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().Channels().AccessControl = mockACS
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

	mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
		Return(func(rctx request.CTX, p *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
			saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, p)
			if err != nil {
				if appErr, ok := errors.AsType[*model.AppError](err); ok {
					return nil, appErr
				}
				return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
			}
			return saved, nil
		}).
		Maybe()

	mockACS.On("GetPolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) *model.AccessControlPolicy {
			p, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
			if err != nil {
				return nil
			}
			return p
		}, func(rctx request.CTX, id string) *model.AppError {
			_, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
			if err != nil {
				return model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, err.Error(), http.StatusNotFound)
			}
			return nil
		}).
		Maybe()

	mockACS.On("DeletePolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) *model.AppError {
			if err := th.App.Srv().Store().AccessControlPolicy().Delete(rctx, id); err != nil {
				return model.NewAppError("DeletePolicy", "app.pap.delete_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
			}
			return nil
		}).
		Maybe()

	adminCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})

	t.Run("stamps v0.6 on saved system_setting policy", func(t *testing.T) {
		saved, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, &model.AccessControlPolicy{
			Name:  "Biometrics Setting Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		})
		require.Nil(t, appErr)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, saved.ID)
		})
		assert.Equal(t, model.AccessControlPolicyVersionV0_6, saved.Version)
	})

	t.Run("rejects wildcard action", func(t *testing.T) {
		wildcard := &model.AccessControlPolicy{
			Name:  "Wildcard Setting Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule("true", map[string]any{"*": true}, "*"),
			},
		}
		_, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, wildcard)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "model.access_policy.is_valid.system_setting_key.app_error", appErr.Id)
	})
}

func TestSystemSettingPolicyAttributeMasking(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, func(cfg *model.Config) {
		useCustomPushNotificationServer(cfg)
		cfg.FeatureFlags.ChannelPermissionActions = false
		cfg.FeatureFlags.AttributeValueMasking = true
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	}).InitBasic(t)
	acsSlot := installSwappableACS(th)
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))

	rctx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})

	storedExpr := `user.attributes.Clearance == "TopSecret"`
	maskedExpr := `user.attributes.Clearance == "` + maskedTokenValue + `"`

	t.Run("locks Actions, Metadata values, and Roles when hidden literals are re-injected on multi-setting rule", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Stored TopSecret Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					storedExpr,
					map[string]any{
						testSettingKeyBiometrics:    true,
						testSettingKeyScreenCapture: true,
					},
					testSettingKeyBiometrics,
					testSettingKeyScreenCapture,
				),
			},
		}

		// Masked caller tries to flip biometrics to false, drop screen capture, and retarget Roles to system_admin.
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Renamed TopSecret Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemAdminRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(
					maskedExpr,
					map[string]any{testSettingKeyBiometrics: false},
					testSettingKeyBiometrics,
				),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := acsSlot.swap(&mocks.AccessControlServiceInterface{})
		t.Cleanup(func() { acsSlot.swap(nil) })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()

		mergedHidden, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.Nil(t, mergeErr)
		assert.True(t, mergedHidden)
		assert.Equal(t, []string{model.SystemUserRoleId}, submittedPolicy.Roles)
		require.Len(t, submittedPolicy.Rules, 1)
		assert.Equal(t, storedExpr, submittedPolicy.Rules[0].Expression)
		assert.Equal(t, []string{testSettingKeyBiometrics, testSettingKeyScreenCapture}, submittedPolicy.Rules[0].Actions)
		assert.Equal(t, map[string]any{
			testSettingKeyBiometrics:    true,
			testSettingKeyScreenCapture: true,
		}, submittedPolicy.Rules[0].Values())
		mockACS.AssertExpectations(t)
	})

	t.Run("allows editing Values and Roles when caller holds all attribute values", func(t *testing.T) {
		policyID := model.NewId()
		visibleExpr := `user.attributes.Department == "Finance"`
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Finance Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(visibleExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Finance Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemGuestRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(visibleExpr, map[string]any{testSettingKeyBiometrics: false}, testSettingKeyBiometrics),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := acsSlot.swap(&mocks.AccessControlServiceInterface{})
		t.Cleanup(func() { acsSlot.swap(nil) })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, visibleExpr, visibleExpr, mock.Anything).
			Return(visibleExpr, nil).Once()

		mergedHidden, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.Nil(t, mergeErr)
		assert.False(t, mergedHidden)
		assert.Equal(t, []string{model.SystemGuestRoleId}, submittedPolicy.Roles)
		assert.Equal(t, map[string]any{testSettingKeyBiometrics: false}, submittedPolicy.Rules[0].Values())
		mockACS.AssertExpectations(t)
	})

	t.Run("blocks dropping a stored system_setting rule that holds masked values", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Two-Rule Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyScreenCapture: true}, testSettingKeyScreenCapture),
			},
		}
		submittedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Two-Rule Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}

		resolver, resolverErr := newMaskingResolver(th.App, rctx, th.SystemAdminUser.Id)
		require.Nil(t, resolverErr)

		mockACS := acsSlot.swap(&mocks.AccessControlServiceInterface{})
		t.Cleanup(func() { acsSlot.swap(nil) })

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()
		mockACS.On("HasMaskedValuesForCaller", mock.Anything, storedExpr, mock.Anything).
			Return(true, nil).Once()

		_, mergeErr := th.App.mergeStoredPolicyExpressions(rctx, submittedPolicy, resolver)
		require.NotNil(t, mergeErr)
		assert.Equal(t, http.StatusForbidden, mergeErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.forbidden", mergeErr.Id)
		mockACS.AssertExpectations(t)
	})

	t.Run("blocks adding a new unpaired rule carrying a masked token and blocks deleting a masked policy", func(t *testing.T) {
		policyID := model.NewId()
		storedPolicy := &model.AccessControlPolicy{
			ID:      policyID,
			Name:    "Protected Setting Policy",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(storedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		}

		mockACS := acsSlot.swap(&mocks.AccessControlServiceInterface{})
		t.Cleanup(func() { acsSlot.swap(nil) })

		submittedWithNewMaskedRule := &model.AccessControlPolicy{
			ID:    policyID,
			Name:  "Protected Setting Policy",
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
				newSystemSettingRule(maskedExpr, map[string]any{testSettingKeyScreenCapture: true}, testSettingKeyScreenCapture),
			},
		}

		mockACS.On("ValidateExpressionValuesForCaller", mock.Anything, maskedExpr, mock.Anything).Return(nil).Twice()
		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, maskedExpr, storedExpr, mock.Anything).
			Return(storedExpr, nil).Once()

		_, saveErr := th.App.CreateOrUpdateAccessControlPolicy(rctx, submittedWithNewMaskedRule)
		require.NotNil(t, saveErr)
		assert.Equal(t, http.StatusBadRequest, saveErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.masked_token_in_expression", saveErr.Id)

		mockACS.On("GetPolicy", mock.Anything, policyID).Return(storedPolicy, nil).Once()
		mockACS.On("HasMaskedValuesForCaller", mock.Anything, storedExpr, mock.Anything).Return(true, nil).Once()

		delErr := th.App.DeleteAccessControlPolicy(rctx, policyID)
		require.NotNil(t, delErr)
		assert.Equal(t, http.StatusForbidden, delErr.StatusCode)
		assert.Equal(t, "app.pap.delete_policy.masked_values", delErr.Id)
		mockACS.AssertExpectations(t)
	})
}
