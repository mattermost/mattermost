// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

var systemSettingPolicyEventTypes = []model.WebsocketEventType{
	model.WebsocketEventConfigChanged,
	model.WebsocketEventPermissionPolicyUpdated,
}

func connectSystemSettingWebSocket(t *testing.T, th *TestHelper, userID string) (chan *model.WebSocketEvent, string) {
	t.Helper()
	return connectSystemSettingWebSocketWithConfig(t, th, userID, "", nil)
}

func connectSystemSettingWebSocketWithRoles(t *testing.T, th *TestHelper, userID, roles string) (chan *model.WebSocketEvent, string) {
	t.Helper()
	return connectSystemSettingWebSocketWithConfig(t, th, userID, roles, nil)
}

func connectSystemSettingWebSocketWithConfig(t *testing.T, th *TestHelper, userID, roles string, reqAttrs *platform.RequestSessionAttributes) (chan *model.WebSocketEvent, string) {
	t.Helper()
	before, appErr := th.App.GetSessions(th.Context, userID)
	require.Nil(t, appErr)
	known := make(map[string]bool, len(before))
	for _, s := range before {
		known[s.Id] = true
	}

	messages, closeWS := connectFakeWebSocketWithSessionConfig(t, th, userID, roles, reqAttrs, "", systemSettingPolicyEventTypes)
	t.Cleanup(closeWS)

	after, appErr := th.App.GetSessions(th.Context, userID)
	require.Nil(t, appErr)
	for _, s := range after {
		if !known[s.Id] {
			return messages, s.Id
		}
	}
	require.FailNow(t, "could not find the session created for the websocket")
	return nil, ""
}

// expectSystemSettingOverrides expects a config_changed carrying the base client
// config with overrides applied, and fails if permission_policy_updated arrives.
func expectSystemSettingOverrides(t *testing.T, th *TestHelper, messages chan *model.WebSocketEvent, overrides map[string]any) {
	t.Helper()
	select {
	case msg := <-messages:
		require.NotEqual(t, model.WebsocketEventPermissionPolicyUpdated, msg.EventType(), "system_setting changes must never emit permission_policy_updated")
		require.Equal(t, model.WebsocketEventConfigChanged, msg.EventType())
		expected := map[string]any{}
		for key, value := range th.App.Srv().Platform().ClientConfigWithComputed() {
			expected[key] = value
		}
		maps.Copy(expected, overrides)
		assert.Equal(t, expected, msg.GetData()["config"])
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timed out waiting for config_changed")
	}
}

func expectNoSystemSettingEvent(t *testing.T, messages chan *model.WebSocketEvent) {
	t.Helper()
	select {
	case msg := <-messages:
		assert.Fail(t, "unexpected websocket event", "%s: %v", msg.EventType(), msg.GetData())
	case <-time.After(300 * time.Millisecond):
	}
}

func mockStoredSystemSettingPolicies(th *TestHelper, mockACS *mocks.AccessControlServiceInterface) {
	mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).
		Return(func(rctx request.CTX, p *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
			saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, p)
			if err != nil {
				if appErr, ok := errors.AsType[*model.AppError](err); ok {
					return nil, appErr
				}
				return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			return saved, nil
		}).Maybe()

	mockACS.On("GetPolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError) {
			p, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
			if err != nil {
				return nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusNotFound).Wrap(err)
			}
			return p, nil
		}).Maybe()

	mockACS.On("DeletePolicy", mock.Anything, mock.AnythingOfType("string")).
		Return(func(rctx request.CTX, id string) *model.AppError {
			if err := th.App.Srv().Store().AccessControlPolicy().Delete(rctx, id); err != nil {
				return model.NewAppError("DeletePolicy", "app.pap.delete_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			return nil
		}).Maybe()
}

func TestClientConfigOverridesPush(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, useCustomPushNotificationServer).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	acsSlot := installSwappableACS(th)

	groupID := model.NewId()
	deptFieldID := model.NewId()
	unreadFieldID := model.NewId()
	readsDeptAndVPN := "user.id_" + groupID + ".id_" + deptFieldID + ` == "finance" || user.session.` + model.SessionAttributesPropertyFieldVPNActive + ` == "true"`
	readsVPNOnly := `user.session.` + model.SessionAttributesPropertyFieldVPNActive + ` == "true"`

	enableWithEvaluator := func(t *testing.T, policyRole, expression string, evalFn func(request.CTX, model.Subject) map[string]string) *mocks.AccessControlServiceInterface {
		t.Helper()
		mockACS := &mocks.AccessControlServiceInterface{}
		mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).
			Return(func(_ request.CTX, role string, isBot bool) (bool, *model.AppError) {
				return slices.Contains(systemSettingRoleChain(role, isBot), policyRole), nil
			}).Maybe()
		mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, sub model.Subject) (map[string]string, *model.AppError) {
				if !slices.Contains(systemSettingRoleChain(sub.RoleForScope(model.AccessControlSubjectScopeSystem), sub.IsBot), policyRole) {
					return map[string]string{}, nil
				}
				return evalFn(rctx, sub), nil
			}).Maybe()
		mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything).Return().Maybe()
		mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Maybe()
		acsSlot.swap(mockACS)

		require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.SystemSettingPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})

		saved, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      model.NewId(),
			Name:    "Biometrics",
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_6,
			Roles:   []string{policyRole},
			Rules: []model.AccessControlPolicyRule{
				newSystemSettingRule(expression, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
			},
		})
		require.NoError(t, err)
		th.App.invalidateSystemSettingPolicyCache()

		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, saved.ID)
			th.App.invalidateSystemSettingPolicyCache()
			acsSlot.swap(nil)
		})
		return mockACS
	}

	enable := func(t *testing.T, policyRole, expression string) *mocks.AccessControlServiceInterface {
		t.Helper()
		return enableWithEvaluator(t, policyRole, expression, func(_ request.CTX, sub model.Subject) map[string]string {
			if sub.ID == th.BasicUser.Id {
				return map[string]string{testSettingKeyBiometrics: "true"}
			}
			return map[string]string{}
		})
	}

	connect := func(t *testing.T, userID string) (chan *model.WebSocketEvent, string) {
		t.Helper()
		return connectSystemSettingWebSocket(t, th, userID)
	}
	expectOverrides := func(t *testing.T, messages chan *model.WebSocketEvent, overrides map[string]any) {
		t.Helper()
		expectSystemSettingOverrides(t, th, messages, overrides)
	}
	expectNothing := expectNoSystemSettingEvent
	userValue := func(userID, fieldID string) *model.PropertyValue {
		return &model.PropertyValue{TargetType: model.PropertyFieldObjectTypeUser, TargetID: userID, FieldID: fieldID}
	}

	biometricsOn := map[string]any{testSettingKeyBiometrics: "true"}

	t.Run("user attribute change pushes to every session of that user only", func(t *testing.T) {
		enable(t, model.SystemUserRoleId, readsDeptAndVPN)
		first, _ := connect(t, th.BasicUser.Id)
		second, _ := connect(t, th.BasicUser.Id)
		other, _ := connect(t, th.BasicUser2.Id)

		th.App.invalidateUserPropertyValuesEpochs([]*model.PropertyValue{
			userValue(th.BasicUser.Id, unreadFieldID),
			userValue(th.BasicUser.Id, deptFieldID),
		})

		expectOverrides(t, first, biometricsOn)
		expectOverrides(t, second, biometricsOn)
		expectNothing(t, other)
	})

	t.Run("user attribute change on a field no policy reads pushes nothing", func(t *testing.T) {
		enable(t, model.SystemUserRoleId, readsDeptAndVPN)
		messages, _ := connect(t, th.BasicUser.Id)

		th.App.invalidateUserPropertyValuesEpochs([]*model.PropertyValue{userValue(th.BasicUser.Id, unreadFieldID)})
		th.App.invalidateUserPropertyValuesEpoch(model.PropertyFieldObjectTypeUser, th.BasicUser.Id, []string{unreadFieldID})
		expectNothing(t, messages)

		th.App.invalidateUserPropertyValuesEpoch(model.PropertyFieldObjectTypeUser, th.BasicUser.Id, nil)
		expectOverrides(t, messages, biometricsOn)
	})

	t.Run("session attribute change pushes only to the changed session and preserves request-scoped attributes", func(t *testing.T) {
		enableWithEvaluator(t, model.SystemUserRoleId, readsDeptAndVPN, func(_ request.CTX, sub model.Subject) map[string]string {
			if sub.Session[model.SessionAttributesPropertyFieldVPNActive] == "true" &&
				sub.Session[model.SessionAttributesPropertyFieldIPAddress] == "192.0.2.10" {
				return map[string]string{testSettingKeyBiometrics: "true"}
			}
			return map[string]string{}
		})
		enableSessionAttributesCollection(t, th)
		enableSessionAttributeFields(t, th,
			model.SessionAttributesPropertyFieldVPNActive,
			model.SessionAttributesPropertyFieldHardwareID,
		)
		th.ConfigStore.SetReadOnlyFF(false)

		changed, changedSessionID := connect(t, th.BasicUser.Id)
		untouched, _ := connect(t, th.BasicUser.Id)

		session, appErr := th.App.GetSessionById(th.Context, changedSessionID)
		require.Nil(t, appErr)
		rctx := th.Context.WithSession(session)

		reqWithVPN := func(vpn, addr string) *http.Request {
			r := newSessionAttributesRequest(t, testUserAgentDesktop, addr)
			r.Header.Set(model.SessionAttributeHeaderClientAttributes, encodeClientSessionAttributesHeader(t, map[string]any{
				model.SessionAttributesPropertyFieldVPNActive: vpn,
			}))
			return r
		}

		th.App.ProcessSessionAttributesRequest(rctx, reqWithVPN("true", "192.0.2.10:1234"))
		expectOverrides(t, changed, biometricsOn)
		expectNothing(t, untouched)

		th.App.ProcessSessionAttributesRequest(rctx, reqWithVPN("true", "192.0.2.10:1234"))
		expectNothing(t, changed)

		th.App.ProcessSessionAttributesRequest(rctx, reqWithVPN("false", "192.0.2.10:1234"))
		expectOverrides(t, changed, map[string]any{})
	})

	t.Run("session attribute change no policy reads pushes nothing", func(t *testing.T) {
		enable(t, model.SystemUserRoleId, readsVPNOnly)
		enableSessionAttributesCollection(t, th)
		enableSessionAttributeFields(t, th,
			model.SessionAttributesPropertyFieldVPNActive,
			model.SessionAttributesPropertyFieldHardwareID,
		)
		th.ConfigStore.SetReadOnlyFF(false)

		messages, sessionID := connect(t, th.BasicUser.Id)
		session, appErr := th.App.GetSessionById(th.Context, sessionID)
		require.Nil(t, appErr)

		r := newSessionAttributesRequest(t, testUserAgentDesktop, "192.0.2.10:1234")
		r.Header.Set(model.SessionAttributeHeaderClientAttributes, encodeClientSessionAttributesHeader(t, map[string]any{
			model.SessionAttributesPropertyFieldHardwareID: "hw-unreferenced",
		}))
		th.App.ProcessSessionAttributesRequest(th.Context.WithSession(session), r)
		expectNothing(t, messages)
	})

	t.Run("skips users no policy targets unless their role changed, including guest promote and demote", func(t *testing.T) {
		enableWithEvaluator(t, model.SystemGuestRoleId, "true", func(_ request.CTX, _ model.Subject) map[string]string {
			return map[string]string{testSettingKeyBiometrics: "true"}
		})
		guest := th.CreateGuest(t)
		guestMessages, _ := connectSystemSettingWebSocketWithRoles(t, th, guest.Id, model.SystemGuestRoleId)
		memberMessages, _ := connectSystemSettingWebSocketWithRoles(t, th, th.BasicUser.Id, model.SystemUserRoleId)

		th.App.invalidateUserPropertyValuesEpoch(model.PropertyFieldObjectTypeUser, th.BasicUser.Id, nil)
		expectNothing(t, memberMessages)

		_, appErr := th.App.UpdateUserRoles(th.Context, th.BasicUser.Id, model.SystemUserRoleId, false)
		require.Nil(t, appErr)
		expectOverrides(t, memberMessages, map[string]any{})

		require.Nil(t, th.App.PromoteGuestToUser(th.Context, guest, th.SystemAdminUser.Id))
		expectOverrides(t, guestMessages, map[string]any{})

		promoted, appErr := th.App.GetUser(th.Context, guest.Id)
		require.Nil(t, appErr)
		require.Nil(t, th.App.DemoteUserToGuest(th.Context, promoted))
		expectOverrides(t, guestMessages, biometricsOn)
	})

	t.Run("attribute field changes re-evaluate every connection a reading policy targets", func(t *testing.T) {
		enable(t, model.SystemUserRoleId, readsDeptAndVPN)
		matched, _ := connect(t, th.BasicUser.Id)
		unmatched, _ := connect(t, th.BasicUser2.Id)

		th.App.invalidateAllUserAttributeCaches([]string{unreadFieldID})
		expectNothing(t, matched)
		expectNothing(t, unmatched)

		th.App.invalidateAllUserAttributeCaches([]string{unreadFieldID, deptFieldID})
		expectOverrides(t, matched, biometricsOn)
		expectOverrides(t, unmatched, map[string]any{})

		th.App.invalidateAllUserAttributeCaches(nil)
		expectOverrides(t, matched, biometricsOn)
		expectOverrides(t, unmatched, map[string]any{})
	})

	t.Run("attribute field changes skip connections no reading policy targets", func(t *testing.T) {
		enable(t, model.SystemAdminRoleId, readsDeptAndVPN)
		messages, _ := connectSystemSettingWebSocketWithRoles(t, th, th.BasicUser.Id, model.SystemUserRoleId)

		th.App.invalidateAllUserAttributeCaches([]string{deptFieldID})
		expectNothing(t, messages)
	})

	t.Run("a config save keeps each session's overrides", func(t *testing.T) {
		enable(t, model.SystemUserRoleId, readsDeptAndVPN)
		matched, _ := connect(t, th.BasicUser.Id)
		unmatched, _ := connect(t, th.BasicUser2.Id)

		th.App.UpdateConfig(func(cfg *model.Config) { cfg.TeamSettings.SiteName = new("Site " + model.NewId()[:8]) })

		expectOverrides(t, matched, biometricsOn)
		expectOverrides(t, unmatched, map[string]any{})
	})

	attachedHooks := func(message *model.WebSocketEvent) []string {
		th.App.attachSystemSettingPolicyHook(message)
		return message.GetBroadcast().BroadcastHooks
	}
	configChanged := func() *model.WebSocketEvent {
		return model.NewWebSocketEvent(model.WebsocketEventConfigChanged, "", "", "", nil, "")
	}

	t.Run("config_changed gets the hook only while the feature is on and a policy exists", func(t *testing.T) {
		assert.Empty(t, attachedHooks(configChanged()))

		enable(t, model.SystemUserRoleId, readsDeptAndVPN)
		assert.Equal(t, []string{broadcastSystemSetting}, attachedHooks(configChanged()))
		assert.Empty(t, attachedHooks(model.NewWebSocketEvent(model.WebsocketEventLicenseChanged, "", "", "", nil, "")))

		bySession := configChanged()
		useSystemSettingOverridesBySessionHook(bySession, map[string]map[string]string{})
		assert.Equal(t, []string{broadcastSystemSettingByID}, attachedHooks(bySession))

		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SystemSettingPolicies = false })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SystemSettingPolicies = true })
		})
		assert.Empty(t, attachedHooks(configChanged()))
	})

	t.Run("pushes nothing when no system_setting policy exists", func(t *testing.T) {
		acsSlot.swap(&mocks.AccessControlServiceInterface{})
		t.Cleanup(func() { acsSlot.swap(nil) })
		require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.SystemSettingPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
		})
		th.App.invalidateSystemSettingPolicyCache()
		assert.Empty(t, attachedHooks(configChanged()))

		messages, _ := connect(t, th.BasicUser.Id)
		_, appErr := th.App.UpdateUserRoles(th.Context, th.BasicUser.Id, model.SystemUserRoleId, false)
		require.Nil(t, appErr)
		expectNothing(t, messages)
	})
}

// Sessions read without pinning the master report the user's previous roles.
type replicaLagSessionStore struct {
	store.SessionStore

	mu         sync.Mutex
	staleRoles map[string]string
}

func (s *replicaLagSessionStore) setStaleRoles(userID, roles string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staleRoles = map[string]string{userID: roles}
}

func (s *replicaLagSessionStore) applyLag(rctx request.CTX, sessions ...*model.Session) {
	if store.HasMaster(rctx.Context()) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range sessions {
		if roles, ok := s.staleRoles[session.UserId]; ok {
			session.Roles = roles
		}
	}
}

func (s *replicaLagSessionStore) Get(rctx request.CTX, sessionIDOrToken string) (*model.Session, error) {
	session, err := s.SessionStore.Get(rctx, sessionIDOrToken)
	if err == nil {
		s.applyLag(rctx, session)
	}
	return session, err
}

func (s *replicaLagSessionStore) GetSessions(rctx request.CTX, userID string) ([]*model.Session, error) {
	sessions, err := s.SessionStore.GetSessions(rctx, userID)
	if err == nil {
		s.applyLag(rctx, sessions...)
	}
	return sessions, err
}

type replicaLagSessionsStore struct {
	store.Store
	sessions *replicaLagSessionStore
}

func (s *replicaLagSessionsStore) Session() store.SessionStore {
	return s.sessions
}

func TestClientConfigOverridesPushReadsSessionsFromMaster(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, useCustomPushNotificationServer).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	acsSlot := installSwappableACS(th)

	originalStore := th.App.Srv().Store()
	lagging := &replicaLagSessionStore{SessionStore: originalStore.Session()}
	th.App.Srv().SetStore(&replicaLagSessionsStore{Store: originalStore, sessions: lagging})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	mockACS := &mocks.AccessControlServiceInterface{}
	mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).
		Return(func(_ request.CTX, role string, isBot bool) (bool, *model.AppError) {
			return slices.Contains(systemSettingRoleChain(role, isBot), model.SystemAdminRoleId), nil
		}).Maybe()
	mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).
		Return(map[string]string{testSettingKeyBiometrics: "true"}, nil).Maybe()
	acsSlot.swap(mockACS)

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	saved, err := originalStore.AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
		ID:      model.NewId(),
		Name:    "Biometrics",
		Type:    model.AccessControlPolicyTypeSystemSetting,
		Version: model.AccessControlPolicyVersionV0_6,
		Roles:   []string{model.SystemAdminRoleId},
		Rules: []model.AccessControlPolicyRule{
			newSystemSettingRule("true", map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
		},
	})
	require.NoError(t, err)
	th.App.invalidateSystemSettingPolicyCache()
	t.Cleanup(func() {
		_ = originalStore.AccessControlPolicy().Delete(th.Context, saved.ID)
		th.App.invalidateSystemSettingPolicyCache()
		acsSlot.swap(nil)
	})

	messages, _ := connectSystemSettingWebSocket(t, th, th.BasicUser.Id)
	lagging.setStaleRoles(th.BasicUser.Id, th.BasicUser.Roles)

	_, appErr := th.App.UpdateUserRoles(th.Context, th.BasicUser.Id, model.SystemUserRoleId+" "+model.SystemAdminRoleId, false)
	require.Nil(t, appErr)

	expectSystemSettingOverrides(t, th, messages, map[string]any{testSettingKeyBiometrics: "true"})
}

func TestNewSystemSettingPolicyChange(t *testing.T) {
	registerTestSystemSettingDefs(t)

	const (
		biometrics      = testSettingKeyBiometrics
		screenCapture   = testSettingKeyScreenCapture
		unregisteredKey = "UnregisteredSetting"
		exprA           = `user.attributes.dept == "a"`
		exprB           = `user.attributes.dept == "b"`
	)

	policy := func(role string, rules ...model.AccessControlPolicyRule) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			Name:  "Policy " + model.NewId(),
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Roles: []string{role},
			Rules: rules,
		}
	}
	rule := func(key, expression string, value any) model.AccessControlPolicyRule {
		return newSystemSettingRule(expression, map[string]any{key: value}, key)
	}
	roles := func(roles ...string) *systemSettingPolicyChange {
		return &systemSettingPolicyChange{targetRoles: roles}
	}

	cases := []struct {
		name   string
		before *model.AccessControlPolicy
		after  *model.AccessControlPolicy
		want   *systemSettingPolicyChange
	}{
		{
			name:   "a rename changes nothing",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after:  policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
		},
		{
			name:   "an expression change targets the role",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after:  policy(model.SystemUserRoleId, rule(biometrics, exprB, true)),
			want:   roles(model.SystemUserRoleId),
		},
		{
			name:   "a value change targets the role",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after:  policy(model.SystemUserRoleId, rule(biometrics, exprA, false)),
			want:   roles(model.SystemUserRoleId),
		},
		{
			name: "a multi-action rule value or action change targets the role",
			before: policy(model.SystemUserRoleId, newSystemSettingRule(
				exprA,
				map[string]any{biometrics: true, screenCapture: true},
				biometrics,
				screenCapture,
			)),
			after: policy(model.SystemUserRoleId, newSystemSettingRule(
				exprA,
				map[string]any{biometrics: true, screenCapture: false},
				biometrics,
				screenCapture,
			)),
			want: roles(model.SystemUserRoleId),
		},
		{
			name:   "a role change targets both roles",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after:  policy(model.SystemAdminRoleId, rule(biometrics, exprA, true)),
			want:   roles(model.SystemAdminRoleId, model.SystemUserRoleId),
		},
		{
			name:   "an added rule targets the role",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after:  policy(model.SystemUserRoleId, rule(biometrics, exprA, true), rule(screenCapture, exprA, true)),
			want:   roles(model.SystemUserRoleId),
		},
		{
			name:  "a create targets the new role",
			after: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			want:  roles(model.SystemUserRoleId),
		},
		{
			name:   "a delete targets the old role",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			want:   roles(model.SystemUserRoleId),
		},
		{
			name:   "a version without rules targets nobody",
			before: policy(model.SystemAdminRoleId),
			after:  policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			want:   roles(model.SystemUserRoleId),
		},
		{
			name:   "rules and keys the evaluator skips change nothing",
			before: policy(model.SystemUserRoleId, rule(biometrics, exprA, true)),
			after: policy(model.SystemUserRoleId,
				rule(biometrics, exprA, true),
				rule(screenCapture, "", true),
				rule(unregisteredKey, exprB, true),
				rule(screenCapture, exprB, "not-a-bool"),
				newSystemSettingRule(exprB, map[string]any{biometrics: false, unregisteredKey: true}, biometrics, unregisteredKey),
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, newSystemSettingPolicyChange(tc.before, true, tc.after))
		})
	}

	t.Run("an unknown stored version targets every connection", func(t *testing.T) {
		assert.Equal(t, &systemSettingPolicyChange{}, newSystemSettingPolicyChange(nil, false, policy(model.SystemUserRoleId, rule(biometrics, exprA, true))))
	})
}

// systemSettingPolicyEngine evaluates the stored system_setting policies for a
// subject's role chain, matching each rule expression against the user IDs,
// session IDs, or IP addresses registered for it.
type systemSettingPolicyEngine struct {
	th *TestHelper

	mu                 sync.Mutex
	normalizeExpr      func(string) string
	matches            map[string]map[string]bool
	failing            map[string]map[string]bool
	evaluations        map[string]int
	versionEvaluations map[systemSettingEvaluation]int
}

type systemSettingEvaluation struct {
	sessionID, expression, value string
}

func (e *systemSettingPolicyEngine) setNormalizeExpr(fn func(string) string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.normalizeExpr = fn
}

func (e *systemSettingPolicyEngine) savePolicy(rctx request.CTX, p *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
	e.mu.Lock()
	norm := e.normalizeExpr
	e.mu.Unlock()
	if norm != nil {
		cloned := *p
		cloned.Rules = slices.Clone(p.Rules)
		for i := range cloned.Rules {
			cloned.Rules[i].Expression = norm(cloned.Rules[i].Expression)
		}
		p = &cloned
	}
	saved, err := e.th.App.Srv().Store().AccessControlPolicy().Save(rctx, p)
	if err != nil {
		if appErr, ok := errors.AsType[*model.AppError](err); ok {
			return nil, appErr
		}
		return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return saved, nil
}

func (e *systemSettingPolicyEngine) match(expression string, ids ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	e.matches[expression] = set
}

func (e *systemSettingPolicyEngine) fail(expression, sessionID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.failing[expression] = map[string]bool{sessionID: true}
}

func (e *systemSettingPolicyEngine) evaluationsOf(policyID string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.evaluations[policyID]
}

func (e *systemSettingPolicyEngine) evaluationsOfVersion(sessionID, expression, value string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.versionEvaluations[systemSettingEvaluation{sessionID, expression, value}]
}

func (e *systemSettingPolicyEngine) storedPolicies(rctx request.CTX) ([]*model.AccessControlPolicy, *model.AppError) {
	policies, _, err := e.th.App.Srv().Store().AccessControlPolicy().SearchPolicies(
		store.RequestContextWithMaster(rctx),
		model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Limit: 200,
		},
	)
	if err != nil {
		return nil, model.NewAppError("EvaluateSystemSettingPolicies", "app.pdp.access_evaluation.system_setting_policy.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	return policies, nil
}

func (e *systemSettingPolicyEngine) roleHasPolicies(rctx request.CTX, role string, isBot bool) (bool, *model.AppError) {
	roleChain := systemSettingRoleChain(role, isBot)
	if len(roleChain) == 0 {
		return false, nil
	}
	policies, appErr := e.storedPolicies(rctx)
	if appErr != nil {
		return true, appErr
	}
	for _, p := range policies {
		if len(p.Roles) > 0 && slices.Contains(roleChain, p.Roles[0]) {
			if _, ok := newCachedSystemSettingPolicy(p); ok {
				return true, nil
			}
		}
	}
	return false, nil
}

func (e *systemSettingPolicyEngine) evaluatePolicies(rctx request.CTX, subject model.Subject) (map[string]string, *model.AppError) {
	roleChain := systemSettingRoleChain(subject.RoleForScope(model.AccessControlSubjectScopeSystem), subject.IsBot)
	if len(roleChain) == 0 {
		return map[string]string{}, nil
	}
	policies, appErr := e.storedPolicies(rctx)
	if appErr != nil {
		return nil, appErr
	}

	sessionID := ""
	if rctx.Session() != nil {
		sessionID = rctx.Session().Id
	}
	ipAddr, _ := subject.Session[model.SessionAttributesPropertyFieldIPAddress].(string)

	e.mu.Lock()
	defer e.mu.Unlock()

	overrides := make(map[string]string)
	governedKeys := make(map[string]struct{})

	for _, r := range roleChain {
		roleKeys := make(map[string]struct{})
		for _, p := range policies {
			if len(p.Roles) == 0 || p.Roles[0] != r {
				continue
			}
			e.evaluations[p.ID]++
			seenInPolicy := make(map[string]struct{})
			for _, rule := range p.Rules {
				if rule.Expression == "" {
					continue
				}
				vals := rule.Values()
				for _, key := range rule.Actions {
					if _, seen := seenInPolicy[key]; seen {
						continue
					}
					def, ok := model.LookupSystemSettingDefinition(key)
					if !ok {
						continue
					}
					formatted, err := def.FormatClientValue(vals[key])
					if err != nil {
						continue
					}
					seenInPolicy[key] = struct{}{}
					if _, governed := governedKeys[key]; governed {
						continue
					}
					roleKeys[key] = struct{}{}
					if _, exists := overrides[key]; exists {
						continue
					}

					e.versionEvaluations[systemSettingEvaluation{sessionID, rule.Expression, formatted}]++
					if e.failing[rule.Expression][sessionID] {
						return nil, model.NewAppError("EvaluateSystemSettingPolicies", "app.pdp.access_evaluation.system_setting_policy.app_error", nil, "", http.StatusInternalServerError)
					}
					matched := e.matches[rule.Expression]
					if matched[subject.ID] || (sessionID != "" && matched[sessionID]) || (ipAddr != "" && matched[ipAddr]) {
						overrides[key] = formatted
					}
				}
			}
		}
		maps.Copy(governedKeys, roleKeys)
	}

	return overrides, nil
}

func enableSystemSettingPolicyEngine(t *testing.T, th *TestHelper) (*systemSettingPolicyEngine, request.CTX) {
	t.Helper()
	acsSlot := installSwappableACS(th)

	engine := &systemSettingPolicyEngine{
		th:                 th,
		matches:            map[string]map[string]bool{},
		failing:            map[string]map[string]bool{},
		evaluations:        map[string]int{},
		versionEvaluations: map[systemSettingEvaluation]int{},
	}
	mockACS := &mocks.AccessControlServiceInterface{}
	mockACS.On("SavePolicy", mock.Anything, mock.AnythingOfType("*model.AccessControlPolicy")).Return(engine.savePolicy).Maybe()
	mockStoredSystemSettingPolicies(th, mockACS)
	mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).Return(engine.roleHasPolicies).Maybe()
	mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).Return(engine.evaluatePolicies).Maybe()
	mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything).Return().Maybe()
	mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Maybe()
	acsSlot.swap(mockACS)
	t.Cleanup(func() {
		acsSlot.swap(nil)
		th.App.invalidateSystemSettingPolicyCache()
	})

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	adminCtx := request.EmptyContext(th.Server.Log()).WithSession(&model.Session{
		Id:     model.NewId(),
		UserId: th.SystemAdminUser.Id,
		Roles:  th.SystemAdminUser.GetRawRoles(),
	})
	return engine, adminCtx
}

func biometricsPolicy(expression string) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		Name:  "Biometrics " + model.NewId(),
		Type:  model.AccessControlPolicyTypeSystemSetting,
		Roles: []string{model.SystemUserRoleId},
		Rules: []model.AccessControlPolicyRule{
			newSystemSettingRule(expression, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
		},
	}
}

func publishedSystemSettingPolicyArgs(cluster *testlib.FakeClusterInterface) []map[string]any {
	var published []map[string]any
	for _, msg := range cluster.SelectMessages(func(msg *model.ClusterMessage) bool { return msg.Event == model.ClusterEventPublish }) {
		event, err := model.WebSocketEventFromJSON(bytes.NewReader(msg.Data))
		if err != nil || event.EventType() != model.WebsocketEventConfigChanged {
			continue
		}
		if i := slices.Index(event.GetBroadcast().BroadcastHooks, broadcastSystemSetting); i >= 0 {
			published = append(published, event.GetBroadcast().BroadcastHookArgs[i])
		}
	}
	return published
}

func TestSystemSettingPolicyChangePush(t *testing.T) {
	registerTestSystemSettingDefs(t)

	cluster := &testlib.FakeClusterInterface{}
	th := SetupConfig(t, useCustomPushNotificationServer, SetCluster(cluster)).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)

	userA := th.BasicUser
	userB := th.BasicUser2
	userC := th.CreateUser(t)
	adminRoles := model.SystemUserRoleId + " " + model.SystemAdminRoleId
	engine, adminCtx := enableSystemSettingPolicyEngine(t, th)

	biometrics := func(value string) map[string]any {
		return map[string]any{testSettingKeyBiometrics: value}
	}
	storedExpression := func() string {
		return `user.attributes.dept == "` + model.NewId() + `"`
	}

	type connections struct {
		a, b, c chan *model.WebSocketEvent
	}
	connectAll := func(t *testing.T) connections {
		var conns connections
		conns.a, _ = connectSystemSettingWebSocket(t, th, userA.Id)
		conns.b, _ = connectSystemSettingWebSocket(t, th, userB.Id)
		conns.c, _ = connectSystemSettingWebSocket(t, th, userC.Id)
		return conns
	}
	expectNothing := func(t *testing.T, channels ...chan *model.WebSocketEvent) {
		t.Helper()
		for _, messages := range channels {
			expectNoSystemSettingEvent(t, messages)
		}
	}

	expectBroadcast := func(t *testing.T, roles ...string) {
		t.Helper()
		require.Eventually(t, func() bool { return len(publishedSystemSettingPolicyArgs(cluster)) > 0 }, 5*time.Second, 10*time.Millisecond)
		published := publishedSystemSettingPolicyArgs(cluster)
		require.Len(t, published, 1)
		targetRoles := make([]any, 0, len(roles))
		for _, role := range roles {
			targetRoles = append(targetRoles, role)
		}
		assert.Equal(t, targetRoles, published[0]["target_roles"])
	}
	expectNothingPublished := func(t *testing.T) {
		t.Helper()
		time.Sleep(300 * time.Millisecond)
		assert.Empty(t, publishedSystemSettingPolicyArgs(cluster))
	}

	save := func(t *testing.T, policy *model.AccessControlPolicy) *model.AccessControlPolicy {
		t.Helper()
		cluster.ClearMessages()
		policy.Rules = slices.Clone(policy.Rules)
		saved, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, policy)
		require.Nil(t, appErr)
		return saved
	}
	remove := func(t *testing.T, policyID string) {
		t.Helper()
		cluster.ClearMessages()
		require.Nil(t, th.App.DeleteAccessControlPolicy(adminCtx, policyID))
	}
	createWithRole := func(t *testing.T, role, expression string, value bool) *model.AccessControlPolicy {
		t.Helper()
		policy := biometricsPolicy(expression)
		policy.Roles = []string{role}
		policy.Rules[0].SetValues(map[string]any{testSettingKeyBiometrics: value})
		saved := save(t, policy)
		t.Cleanup(func() {
			_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, saved.ID)
			th.App.invalidateSystemSettingPolicyCache()
		})
		return saved
	}
	create := func(t *testing.T, expression string, value bool) *model.AccessControlPolicy {
		t.Helper()
		return createWithRole(t, model.SystemUserRoleId, expression, value)
	}
	withRule := func(policy *model.AccessControlPolicy, expression string, value bool) *model.AccessControlPolicy {
		updated := *policy
		updated.Rules = []model.AccessControlPolicyRule{
			newSystemSettingRule(expression, map[string]any{testSettingKeyBiometrics: value}, testSettingKeyBiometrics),
		}
		return &updated
	}

	t.Run("create broadcasts to the targeted role and evaluates each connection", func(t *testing.T) {
		conns := connectAll(t)
		expression := storedExpression()
		engine.match(expression, userA.Id)

		create(t, expression, true)

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
	})

	t.Run("rename-only save publishes nothing and evaluates nothing, even when SavePolicy normalizes expressions", func(t *testing.T) {
		conns := connectAll(t)
		canonicalExpr := `user.attributes.dept == "a" || user.attributes.dept == "b"`
		authoredExpr := `user.attributes.dept in ["a", "b"]`
		engine.match(canonicalExpr, userA.Id)

		policy := create(t, canonicalExpr, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
		evaluations := engine.evaluationsOf(policy.ID)

		// Simulate PAP SavePolicy normalizing in-list syntax to canonical OR form matching GetPolicy.
		engine.setNormalizeExpr(func(expr string) string {
			if expr == authoredExpr {
				return canonicalExpr
			}
			return expr
		})
		t.Cleanup(func() { engine.setNormalizeExpr(nil) })

		renamed := *policy
		renamed.Name = "Renamed " + model.NewId()
		renamed.Rules = []model.AccessControlPolicyRule{
			newSystemSettingRule(authoredExpr, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
		}
		save(t, &renamed)

		expectNothingPublished(t)
		expectNothing(t, conns.a, conns.b, conns.c)
		assert.Equal(t, evaluations, engine.evaluationsOf(policy.ID))
	})

	t.Run("expression change re-evaluates the targeted role", func(t *testing.T) {
		conns := connectAll(t)
		before, after := storedExpression(), storedExpression()
		engine.match(before, userA.Id, userB.Id)
		engine.match(after, userB.Id, userC.Id)
		policy := create(t, before, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		save(t, withRule(policy, after, true))

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.b, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.c, biometrics("true"))
		expectNothing(t, conns.a, conns.b, conns.c)
	})

	t.Run("each of a user's sessions is evaluated with its own session and WebSocket RequestSessionAttributes", func(t *testing.T) {
		enableSessionAttributesCollection(t, th)
		th.ConfigStore.SetReadOnlyFF(false)

		first, firstID := connectSystemSettingWebSocketWithConfig(t, th, userA.Id, "", &platform.RequestSessionAttributes{
			Platform:      model.SessionAttributePlatformDesktop,
			ServerDerived: map[string]any{model.SessionAttributesPropertyFieldIPAddress: "203.0.113.10"},
		})
		second, secondID := connectSystemSettingWebSocketWithConfig(t, th, userA.Id, "", &platform.RequestSessionAttributes{
			Platform:      model.SessionAttributePlatformDesktop,
			ServerDerived: map[string]any{model.SessionAttributesPropertyFieldIPAddress: "203.0.113.11"},
		})
		expression := storedExpression()
		engine.match(expression, "203.0.113.10")

		create(t, expression, true)

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, first, biometrics("true"))
		expectSystemSettingOverrides(t, th, second, map[string]any{})
		assert.Equal(t, 1, engine.evaluationsOfVersion(firstID, expression, "true"))
		assert.Equal(t, 1, engine.evaluationsOfVersion(secondID, expression, "true"))
	})

	t.Run("value and multi-setting rule changes re-evaluate the targeted role", func(t *testing.T) {
		conns := connectAll(t)
		expression := storedExpression()
		engine.match(expression, userA.Id, userB.Id)
		policy := create(t, expression, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		save(t, withRule(policy, expression, false))

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("false"))
		expectSystemSettingOverrides(t, th, conns.b, biometrics("false"))
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		multiUpdated := *policy
		multiUpdated.Rules = []model.AccessControlPolicyRule{
			newSystemSettingRule(
				expression,
				map[string]any{testSettingKeyBiometrics: false, testSettingKeyScreenCapture: true},
				testSettingKeyBiometrics,
				testSettingKeyScreenCapture,
			),
		}
		save(t, &multiUpdated)

		expectBroadcast(t, model.SystemUserRoleId)
		bothOverrides := map[string]any{
			testSettingKeyBiometrics:    "false",
			testSettingKeyScreenCapture: "true",
		}
		expectSystemSettingOverrides(t, th, conns.a, bothOverrides)
		expectSystemSettingOverrides(t, th, conns.b, bothOverrides)
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
	})

	t.Run("role change broadcasts to both roles", func(t *testing.T) {
		admin, _ := connectSystemSettingWebSocketWithRoles(t, th, th.SystemAdminUser.Id, adminRoles)
		conns := connectAll(t)
		expression := storedExpression()
		engine.match(expression, userA.Id, th.SystemAdminUser.Id)
		policy := create(t, expression, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, admin, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		moved := *policy
		moved.Roles = []string{model.SystemAdminRoleId}
		save(t, &moved)

		expectBroadcast(t, model.SystemAdminRoleId, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, admin, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.a, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
		expectNothing(t, admin, conns.a, conns.b, conns.c)
	})

	t.Run("targets sessions by their own roles rather than the stored user roles", func(t *testing.T) {
		promoted := th.CreateUser(t)
		demoted := th.SystemAdminUser
		promotedFirst, _ := connectSystemSettingWebSocket(t, th, promoted.Id)
		promotedSecond, _ := connectSystemSettingWebSocket(t, th, promoted.Id)
		demotedSession, _ := connectSystemSettingWebSocket(t, th, demoted.Id)
		_, err := th.App.Srv().Store().Session().UpdateRoles(promoted.Id, model.SystemUserRoleId+" "+model.SystemAdminRoleId)
		require.NoError(t, err)
		_, err = th.App.Srv().Store().Session().UpdateRoles(demoted.Id, model.SystemUserRoleId)
		require.NoError(t, err)
		th.App.ClearSessionCacheForUser(promoted.Id)
		th.App.ClearSessionCacheForUser(demoted.Id)
		t.Cleanup(func() {
			_, _ = th.App.Srv().Store().Session().UpdateRoles(demoted.Id, demoted.Roles)
			th.App.ClearSessionCacheForUser(demoted.Id)
		})

		expression := storedExpression()
		engine.match(expression, promoted.Id, demoted.Id)
		createWithRole(t, model.SystemAdminRoleId, expression, true)

		expectBroadcast(t, model.SystemAdminRoleId)
		expectSystemSettingOverrides(t, th, promotedFirst, biometrics("true"))
		expectSystemSettingOverrides(t, th, promotedSecond, biometrics("true"))
		expectNothing(t, demotedSession)
	})

	t.Run("connections outside the targeted roles are not evaluated", func(t *testing.T) {
		admin, adminSessionID := connectSystemSettingWebSocketWithRoles(t, th, th.SystemAdminUser.Id, adminRoles)
		user, userSessionID := connectSystemSettingWebSocket(t, th, userA.Id)
		expression := storedExpression()
		engine.match(expression, adminSessionID, userA.Id)

		createWithRole(t, model.SystemAdminRoleId, expression, true)

		expectBroadcast(t, model.SystemAdminRoleId)
		expectSystemSettingOverrides(t, th, admin, biometrics("true"))
		expectNothing(t, user)
		assert.Zero(t, engine.evaluationsOfVersion(userSessionID, expression, "true"))
	})

	t.Run("delete broadcasts to the role the policy targeted", func(t *testing.T) {
		conns := connectAll(t)
		expression := storedExpression()
		engine.match(expression, userA.Id)
		policy := create(t, expression, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		remove(t, policy.ID)

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
		expectNothing(t, conns.a, conns.b, conns.c)
	})

	t.Run("a failed evaluation skips that session", func(t *testing.T) {
		failing, failingSessionID := connectSystemSettingWebSocket(t, th, userA.Id)
		b, _ := connectSystemSettingWebSocket(t, th, userB.Id)
		before, after := storedExpression(), storedExpression()
		engine.match(before, userA.Id, userB.Id)
		engine.match(after, userA.Id, userB.Id)
		engine.fail(after, failingSessionID)
		policy := create(t, before, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, failing, biometrics("true"))
		expectSystemSettingOverrides(t, th, b, biometrics("true"))

		save(t, withRule(policy, after, false))

		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, b, biometrics("false"))
		expectNothing(t, failing)
	})

	t.Run("publishes nothing when the feature is off", func(t *testing.T) {
		conns := connectAll(t)
		before, after := storedExpression(), storedExpression()
		engine.match(before, userA.Id)
		engine.match(after, userB.Id)
		policy := create(t, before, true)
		expectBroadcast(t, model.SystemUserRoleId)
		expectSystemSettingOverrides(t, th, conns.a, biometrics("true"))
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})
		evaluations := engine.evaluationsOf(policy.ID)

		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SystemSettingPolicies = false })
		t.Cleanup(func() {
			th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.SystemSettingPolicies = true })
		})
		// The config save itself sends everyone the base config.
		expectSystemSettingOverrides(t, th, conns.a, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.b, map[string]any{})
		expectSystemSettingOverrides(t, th, conns.c, map[string]any{})

		save(t, withRule(policy, after, true))
		remove(t, policy.ID)

		expectNothingPublished(t)
		expectNothing(t, conns.a, conns.b, conns.c)
		assert.Equal(t, evaluations, engine.evaluationsOf(policy.ID))
	})
}

type replicaLagPoliciesStore struct {
	store.Store
	policies *replicaLagPolicyStore
}

func (s *replicaLagPoliciesStore) AccessControlPolicy() store.AccessControlPolicyStore {
	return s.policies
}

func TestSystemSettingPolicyChangePushReadsPoliciesFromMaster(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, useCustomPushNotificationServer).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)

	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(&replicaLagPoliciesStore{
		Store:    originalStore,
		policies: &replicaLagPolicyStore{AccessControlPolicyStore: originalStore.AccessControlPolicy()},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	engine, adminCtx := enableSystemSettingPolicyEngine(t, th)
	th.App.invalidateSystemSettingPolicyCache()
	a, sessionA := connectSystemSettingWebSocket(t, th, th.BasicUser.Id)
	b, _ := connectSystemSettingWebSocket(t, th, th.BasicUser2.Id)

	before, after := `user.attributes.dept == "a"`, `user.attributes.dept == "b"`
	engine.match(before, th.BasicUser.Id)
	engine.match(after, th.BasicUser2.Id)
	biometrics := map[string]any{testSettingKeyBiometrics: "true"}

	saved, appErr := th.App.CreateOrUpdateAccessControlPolicy(adminCtx, biometricsPolicy(before))
	require.Nil(t, appErr)
	t.Cleanup(func() {
		_ = originalStore.AccessControlPolicy().Delete(th.Context, saved.ID)
		th.App.invalidateSystemSettingPolicyCache()
	})
	expectSystemSettingOverrides(t, th, a, biometrics)
	expectSystemSettingOverrides(t, th, b, map[string]any{})

	cached, err := th.App.Srv().Channels().systemSettingPoliciesCache.Get(th.Context, th.App.Srv().Store().AccessControlPolicy())
	require.NoError(t, err)
	require.Len(t, cached, 1)
	assert.Equal(t, saved.ID, cached[0].ID)

	session, err := originalStore.Session().Get(th.Context, sessionA)
	require.NoError(t, err)
	overrides, err := th.App.EvaluateClientConfigOverrides(th.Context.WithSession(session))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{testSettingKeyBiometrics: "true"}, overrides)

	updated := *saved
	updated.Rules = []model.AccessControlPolicyRule{
		newSystemSettingRule(after, map[string]any{testSettingKeyBiometrics: true}, testSettingKeyBiometrics),
	}
	_, appErr = th.App.CreateOrUpdateAccessControlPolicy(adminCtx, &updated)
	require.Nil(t, appErr)
	expectSystemSettingOverrides(t, th, a, map[string]any{})
	expectSystemSettingOverrides(t, th, b, biometrics)
}

// The push reads the subject right after the write, so reading the view before
// it is refreshed would cache the pre-write attributes for later access checks.
func TestClientConfigOverridesPushCachesTheWrittenAttributes(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, useCustomPushNotificationServer).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	acsSlot := installSwappableACS(th)

	var fieldName atomic.Value
	pushedAttributes := make(chan map[string]any, 10)
	mockACS := &mocks.AccessControlServiceInterface{}
	mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).Return(
		func(_ request.CTX, sub model.Subject) (map[string]string, *model.AppError) {
			pushedAttributes <- maps.Clone(sub.Attributes)
			name, _ := fieldName.Load().(string)
			if name != "" && sub.Attributes[name] == "b" {
				return map[string]string{testSettingKeyBiometrics: "true"}, nil
			}
			return map[string]string{}, nil
		},
	).Maybe()
	mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything).Return().Maybe()
	acsSlot.swap(mockACS)
	t.Cleanup(func() { acsSlot.swap(nil) })

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       celSafeName(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)
	fieldName.Store(field.Name)

	policy := biometricsPolicy("user.attributes." + field.Name + ` == "b"`)
	policy.ID = model.NewId()
	policy.Version = model.AccessControlPolicyVersionV0_6
	saved, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
	require.NoError(t, err)
	th.App.invalidateSystemSettingPolicyCache()
	t.Cleanup(func() {
		_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, saved.ID)
		th.App.invalidateSystemSettingPolicyCache()
	})

	messages, _ := connectSystemSettingWebSocket(t, th, th.BasicUser.Id)
	expectPushedValue := func(t *testing.T, value string) {
		t.Helper()
		select {
		case attributes := <-pushedAttributes:
			assert.Equal(t, value, attributes[field.Name])
		case <-time.After(5 * time.Second):
			require.FailNow(t, "timed out waiting for the push to evaluate")
		}
	}
	expectAccessCheckValue := func(t *testing.T, value string) {
		t.Helper()
		subject, buildErr := th.App.BuildAccessControlSubject(th.Context, th.BasicUser.Id, th.BasicUser.Roles, "")
		require.Nil(t, buildErr)
		assert.Equal(t, value, subject.Attributes[field.Name])
	}
	jsonString := func(s string) json.RawMessage {
		b, err := json.Marshal(s)
		require.NoError(t, err)
		return b
	}

	value, appErr := th.App.CreatePropertyValue(th.Context, &model.PropertyValue{
		GroupID:    group.ID,
		FieldID:    field.ID,
		TargetType: model.PropertyFieldObjectTypeUser,
		TargetID:   th.BasicUser.Id,
		Value:      jsonString("a"),
	})
	require.Nil(t, appErr)
	expectPushedValue(t, "a")
	expectSystemSettingOverrides(t, th, messages, map[string]any{})
	expectAccessCheckValue(t, "a")

	value.Value = jsonString("b")
	_, appErr = th.App.UpdatePropertyValue(th.Context, group.ID, value)
	require.Nil(t, appErr)
	expectPushedValue(t, "b")
	expectSystemSettingOverrides(t, th, messages, map[string]any{testSettingKeyBiometrics: "true"})
	expectAccessCheckValue(t, "b")
}

type replicaLagAttributesStoreWrapper struct {
	store.Store
	attributes store.AttributesStore
}

func (s *replicaLagAttributesStoreWrapper) Attributes() store.AttributesStore {
	return s.attributes
}

type replicaLagAttributesStore struct {
	store.AttributesStore
	staleAttrName string
}

func (s *replicaLagAttributesStore) GetSubject(rctx request.CTX, id, groupID, objectType string) (*model.Subject, error) {
	if !store.HasMaster(rctx.Context()) {
		return &model.Subject{
			ID:         id,
			Type:       objectType,
			Attributes: map[string]any{s.staleAttrName: "stale"},
		}, nil
	}
	return s.AttributesStore.GetSubject(rctx, id, groupID, objectType)
}

func TestClientConfigOverridesPushReadsAttributesFromMaster(t *testing.T) {
	registerTestSystemSettingDefs(t)

	th := SetupConfig(t, useCustomPushNotificationServer).InitBasic(t)
	th.ConfigStore.SetReadOnlyFF(false)
	acsSlot := installSwappableACS(th)

	var fieldName atomic.Value
	mockACS := &mocks.AccessControlServiceInterface{}
	mockACS.On("RoleHasSystemSettingPolicies", mock.Anything, mock.Anything, mock.Anything).Return(true, nil).Maybe()
	mockACS.On("EvaluateSystemSettingPolicies", mock.Anything, mock.Anything).Return(
		func(_ request.CTX, sub model.Subject) (map[string]string, *model.AppError) {
			name, _ := fieldName.Load().(string)
			if name != "" && sub.Attributes[name] == "fresh" {
				return map[string]string{testSettingKeyBiometrics: "true"}, nil
			}
			return map[string]string{}, nil
		},
	).Maybe()
	mockACS.On("OnPropertyFieldOptionsChanged", mock.Anything, mock.Anything).Return().Maybe()
	acsSlot.swap(mockACS)
	t.Cleanup(func() { acsSlot.swap(nil) })

	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = false
		cfg.FeatureFlags.SystemSettingPolicies = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = new(true)
	})

	group, appErr := th.App.GetPropertyGroup(th.Context, model.AccessControlPropertyGroupName)
	require.Nil(t, appErr)
	field, appErr := th.App.CreatePropertyField(th.Context, &model.PropertyField{
		GroupID:    group.ID,
		Name:       celSafeName(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	}, false, "")
	require.Nil(t, appErr)
	fieldName.Store(field.Name)

	rawVal, err := json.Marshal("fresh")
	require.NoError(t, err)
	_, appErr = th.App.CreatePropertyValue(th.Context, &model.PropertyValue{
		GroupID:    group.ID,
		FieldID:    field.ID,
		TargetType: model.PropertyFieldObjectTypeUser,
		TargetID:   th.BasicUser.Id,
		Value:      rawVal,
	})
	require.Nil(t, appErr)

	originalStore := th.App.Srv().Store()
	th.App.Srv().SetStore(&replicaLagAttributesStoreWrapper{
		Store: originalStore,
		attributes: &replicaLagAttributesStore{
			AttributesStore: originalStore.Attributes(),
			staleAttrName:   field.Name,
		},
	})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })
	originalStore.Attributes().InvalidateUserAttributes(th.BasicUser.Id)

	policy := biometricsPolicy("user.attributes." + field.Name + ` == "fresh"`)
	policy.ID = model.NewId()
	policy.Version = model.AccessControlPolicyVersionV0_6
	saved, saveErr := originalStore.AccessControlPolicy().Save(th.Context, policy)
	require.NoError(t, saveErr)
	th.App.invalidateSystemSettingPolicyCache()
	t.Cleanup(func() {
		_ = originalStore.AccessControlPolicy().Delete(th.Context, saved.ID)
		th.App.invalidateSystemSettingPolicyCache()
	})

	messages, _ := connectSystemSettingWebSocket(t, th, th.BasicUser.Id)
	th.App.pushClientConfigOverridesForUser(th.Context, th.BasicUser.Id, "", false)
	expectSystemSettingOverrides(t, th, messages, map[string]any{testSettingKeyBiometrics: "true"})
}
