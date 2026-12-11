// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/channels/app/properties"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/config"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

const (
	testAgentsPluginID = "mattermost-ai"
	// Plugin-owned policy types are keyed "<pluginID>:<resourceType>".
	testAgentResourceType = testAgentsPluginID + ":agent"
	testAgentAction       = "use"
)

// enablePluginAccessControl licenses, configures, and primes the mock so
// pluginAccessControlAvailable() is true. When a mock AccessControl is set
// after this call, the caller must add PluginReady expectations.
func enablePluginAccessControl(t *testing.T, th *TestHelper) {
	t.Helper()
	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
}

// pluginReadyMock creates a mock AccessControlServiceInterface with
// PluginReady returning true and installs it.
func pluginReadyMock(t *testing.T, th *TestHelper) *mocks.AccessControlServiceInterface {
	t.Helper()
	mockACS := &mocks.AccessControlServiceInterface{}
	mockACS.On("PluginReady", mock.Anything).Return(true)
	th.App.Srv().ch.AccessControl = mockACS
	return mockACS
}

func validPluginPolicy(id string) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:      id,
		Type:    testAgentResourceType,
		Name:    "Agent policy",
		Version: model.AccessControlPolicyVersionV0_5,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{testAgentAction},
			Expression: `user.attributes.dept == "eng"`,
		}},
	}
}

// savePluginPolicyRow plants a row directly in the open-core store, which is
// what the app layer's raw ownership read consults.
func savePluginPolicyRow(t *testing.T, th *TestHelper, policy *model.AccessControlPolicy) {
	t.Helper()
	_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, policy.ID))
	})
}

// validForeignTypePolicy is a valid v0.3 channel policy used to plant a
// foreign-type row under a plugin resource ID.
func validForeignTypePolicy(id string) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:       id,
		Name:     "Channel policy " + id,
		Type:     model.AccessControlPolicyTypeChannel,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_3,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionMembership},
			Expression: "true",
		}},
	}
}

// breakSubjectBuild fails the CPA property-group lookup so
// BuildAccessControlSubject fails; the fallback existence read uses a different
// store and is unaffected.
func breakSubjectBuild(t *testing.T, th *TestHelper) {
	t.Helper()
	mockGroupStore := &storemocks.PropertyGroupStore{}
	mockGroupStore.
		On("Get", model.AccessControlPropertyGroupName).
		Return((*model.PropertyGroup)(nil), errors.New("simulated store failure"))
	ps, err := properties.New(properties.ServiceConfig{
		PropertyGroupStore: mockGroupStore,
		PropertyFieldStore: &storemocks.PropertyFieldStore{},
		PropertyValueStore: &storemocks.PropertyValueStore{},
		CallerIDExtractor:  func(rctx request.CTX) string { return "" },
	})
	require.NoError(t, err)
	originalPS := th.App.Srv().propertyService
	th.App.Srv().propertyService = ps
	t.Cleanup(func() { th.App.Srv().propertyService = originalPS })
}

// policyStoreSpy wraps the real store so a test can fail Get or GetTypesByIDs
// and detect any use of the replica-backed SearchPolicies.
type policyStoreSpy struct {
	store.AccessControlPolicyStore
	getErr         error
	typesErr       error
	searchCalls    int
	getTypesCalled int
}

func (p *policyStoreSpy) Get(rctx request.CTX, id string) (*model.AccessControlPolicy, error) {
	if p.getErr != nil {
		return nil, p.getErr
	}
	return p.AccessControlPolicyStore.Get(rctx, id)
}

func (p *policyStoreSpy) GetTypesByIDs(rctx request.CTX, ids []string) (map[string]string, error) {
	p.getTypesCalled++
	if p.typesErr != nil {
		return nil, p.typesErr
	}
	return p.AccessControlPolicyStore.GetTypesByIDs(rctx, ids)
}

func (p *policyStoreSpy) SearchPolicies(rctx request.CTX, opts model.AccessControlPolicySearch) ([]*model.AccessControlPolicy, int64, error) {
	p.searchCalls++
	return p.AccessControlPolicyStore.SearchPolicies(rctx, opts)
}

type policyStoreSpyStore struct {
	store.Store
	policies *policyStoreSpy
}

func (s policyStoreSpyStore) AccessControlPolicy() store.AccessControlPolicyStore {
	return s.policies
}

func spyOnPolicyStore(t *testing.T, th *TestHelper) *policyStoreSpy {
	t.Helper()
	original := th.App.Srv().Store()
	spy := &policyStoreSpy{AccessControlPolicyStore: original.AccessControlPolicy()}
	th.App.Srv().SetStore(policyStoreSpyStore{Store: original, policies: spy})
	t.Cleanup(func() { th.App.Srv().SetStore(original) })
	return spy
}

// TestEvaluatePluginAccessRequest pins the fail-closed contract: a request is
// reported as unregulated (no_policy) only when no policy of the requested type
// exists, and any condition that leaves a governing policy unevaluated is an
// AppError the caller must treat as a deny — never an allow.
func TestEvaluatePluginAccessRequest(t *testing.T) {
	th := Setup(t).InitBasic(t)

	userID := th.BasicUser.Id
	resourceType := testAgentResourceType
	action := testAgentAction

	savePolicyRow := func(t *testing.T, policy *model.AccessControlPolicy) {
		t.Helper()
		savePluginPolicyRow(t, th, policy)
	}

	t.Run("programming errors return AppErrors", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		resourceID := model.NewId()
		tests := []struct {
			name           string
			pluginID       string
			userID         string
			resourceType   string
			resourceID     string
			action         string
			expectedStatus int
			expectedID     string
		}{
			{"unprefixed resource type", testAgentsPluginID, userID, "bogus.type", resourceID, action, http.StatusBadRequest, "app.access_control.plugin.invalid_resource_type.app_error"},
			{"foreign plugin", "other-plugin", userID, resourceType, resourceID, action, http.StatusForbidden, "app.access_control.plugin.resource_type_forbidden.app_error"},
			{"malformed action", testAgentsPluginID, userID, resourceType, resourceID, "*", http.StatusBadRequest, "app.access_control.plugin.invalid_action.app_error"},
			{"invalid user id", testAgentsPluginID, "short", resourceType, resourceID, action, http.StatusBadRequest, "app.access_control.plugin.invalid_id.app_error"},
			{"invalid resource id", testAgentsPluginID, userID, resourceType, "short", action, http.StatusBadRequest, "app.access_control.plugin.invalid_id.app_error"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, tc.pluginID, tc.userID, tc.resourceType, tc.resourceID, tc.action)
				require.NotNil(t, appErr)
				assert.Equal(t, tc.expectedStatus, appErr.StatusCode)
				assert.Equal(t, tc.expectedID, appErr.Id)
				assert.Nil(t, decision)
			})
		}
		mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
	})

	// Each branch is split: no stored row → no_policy; matching-type row → AppError.
	t.Run("evaluation-impossible branches resolve policy existence", func(t *testing.T) {
		branches := []struct {
			name string
			// arrange returns the userID to evaluate with and the mock ACS
			// (nil when the service is nil).
			arrange func(t *testing.T) (string, *mocks.AccessControlServiceInterface)
		}{
			{"service nil", func(t *testing.T) (string, *mocks.AccessControlServiceInterface) {
				enablePluginAccessControl(t, th)
				th.App.Srv().ch.AccessControl = nil
				return userID, nil
			}},
			{"engine not ready", func(t *testing.T) (string, *mocks.AccessControlServiceInterface) {
				enablePluginAccessControl(t, th)
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(false).Maybe()
				return userID, mockACS
			}},
			{"unknown user", func(t *testing.T) (string, *mocks.AccessControlServiceInterface) {
				enablePluginAccessControl(t, th)
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
				return model.NewId(), mockACS
			}},
			{"subject build failure", func(t *testing.T) (string, *mocks.AccessControlServiceInterface) {
				enablePluginAccessControl(t, th)
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

				breakSubjectBuild(t, th)
				return userID, mockACS
			}},
			{"evaluator AppError", func(t *testing.T) (string, *mocks.AccessControlServiceInterface) {
				enablePluginAccessControl(t, th)
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
				mockACS.On("PluginAccessEvaluation", mock.Anything, mock.Anything).
					Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "boom", http.StatusInternalServerError)).Once()
				return userID, mockACS
			}},
		}

		// Branches that must never reach the evaluator.
		evaluatorNeverCalled := map[string]bool{
			"engine not ready":      true,
			"unknown user":          true,
			"subject build failure": true,
		}

		for _, br := range branches {
			t.Run(br.name+", no row → no_policy", func(t *testing.T) {
				evalUserID, mockACS := br.arrange(t)
				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, evalUserID, resourceType, model.NewId(), action)
				require.Nil(t, appErr)
				require.True(t, decision.Decision)
				require.True(t, decision.IsNoPolicy())
				if mockACS != nil {
					if evaluatorNeverCalled[br.name] {
						mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
					} else {
						mockACS.AssertExpectations(t)
					}
				}
			})

			t.Run(br.name+", matching-type row → AppError", func(t *testing.T) {
				evalUserID, mockACS := br.arrange(t)
				resourceID := model.NewId()
				savePolicyRow(t, validPluginPolicy(resourceID))
				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, evalUserID, resourceType, resourceID, action)
				require.Nil(t, decision)
				require.NotNil(t, appErr)
				assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)
				assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
				if mockACS != nil {
					if evaluatorNeverCalled[br.name] {
						mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
					} else {
						mockACS.AssertExpectations(t)
					}
				}
			})

			t.Run(br.name+", foreign-type row → no_policy", func(t *testing.T) {
				evalUserID, mockACS := br.arrange(t)
				resourceID := model.NewId()
				savePolicyRow(t, validForeignTypePolicy(resourceID))
				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, evalUserID, resourceType, resourceID, action)
				require.Nil(t, appErr)
				require.True(t, decision.Decision)
				require.True(t, decision.IsNoPolicy())
				if mockACS != nil {
					if evaluatorNeverCalled[br.name] {
						mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
					} else {
						mockACS.AssertExpectations(t)
					}
				}
			})
		}
	})

	t.Run("foreign-type row with engine not ready returns no_policy", func(t *testing.T) {
		// A colliding foreign row can never be this plugin's policy, so the
		// resource is unregulated and the caller may apply its own default.
		// Denying instead would let any plugin grief another's resource IDs.
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(false)

		resourceID := model.NewId()
		savePolicyRow(t, validForeignTypePolicy(resourceID))

		decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, resourceType, resourceID, action)
		require.Nil(t, appErr)
		require.True(t, decision.Decision)
		require.True(t, decision.IsNoPolicy())
		mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
	})

	t.Run("evaluator decisions pass through without a fallback read", func(t *testing.T) {
		enablePluginAccessControl(t, th)

		tests := []struct {
			name     string
			decision model.AccessDecision
			// saveRow plants a matching-type row to pin that the fallback
			// existence read never runs on the happy path.
			saveRow      bool
			wantAllow    bool
			wantNoPolicy bool
		}{
			{"no_policy (with a stored row — fallback must not run)", model.NewNoPolicyAccessDecision(), true, true, true},
			{"deny", model.AccessDecision{Decision: false}, false, false, false},
			{"allow", model.AccessDecision{Decision: true}, false, true, false},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resourceID := model.NewId()
				if tc.saveRow {
					savePolicyRow(t, validPluginPolicy(resourceID))
				}

				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
				mockACS.On("PluginAccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
					return req.Resource.ID == resourceID &&
						req.Resource.Type == resourceType &&
						req.Action == action &&
						req.Subject.ID == userID &&
						req.Subject.RoleForScope(model.AccessControlSubjectScopeChannel) == ""
				})).Return(tc.decision, nil).Once()

				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, userID, resourceType, resourceID, action)
				require.Nil(t, appErr)
				require.Equal(t, tc.wantAllow, decision.Decision)
				require.Equal(t, tc.wantNoPolicy, decision.IsNoPolicy())
				mockACS.AssertExpectations(t)
			})
		}
	})
}

// TestEvaluatePluginAccessRequestBatch pins the batch contract: one subject
// build, one engine call per distinct ID, and a missing key for anything that
// could not be evaluated. The ABAC-unavailable path resolves existence for the
// whole batch with a single type-filtered store search.
func TestEvaluatePluginAccessRequestBatch(t *testing.T) {
	th := Setup(t).InitBasic(t)

	userID := th.BasicUser.Id
	resourceType := testAgentResourceType
	action := testAgentAction

	t.Run("programming errors return AppErrors", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		ids := []string{model.NewId()}
		tests := []struct {
			name           string
			pluginID       string
			userID         string
			resourceType   string
			action         string
			ids            []string
			expectedStatus int
			expectedID     string
		}{
			{"unprefixed resource type", testAgentsPluginID, userID, "bogus.type", action, ids, http.StatusBadRequest, "app.access_control.plugin.invalid_resource_type.app_error"},
			{"foreign plugin", "other-plugin", userID, resourceType, action, ids, http.StatusForbidden, "app.access_control.plugin.resource_type_forbidden.app_error"},
			{"malformed action", testAgentsPluginID, userID, resourceType, "*", ids, http.StatusBadRequest, "app.access_control.plugin.invalid_action.app_error"},
			{"invalid user id", testAgentsPluginID, "short", resourceType, action, ids, http.StatusBadRequest, "app.access_control.plugin.invalid_id.app_error"},
			{"invalid resource id", testAgentsPluginID, userID, resourceType, action, []string{model.NewId(), "short"}, http.StatusBadRequest, "app.access_control.plugin.invalid_id.app_error"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, tc.pluginID, tc.userID, tc.resourceType, tc.action, tc.ids)
				appErr := model.AsAppError(err)
				require.NotNil(t, appErr)
				assert.Equal(t, tc.expectedStatus, appErr.StatusCode)
				assert.Equal(t, tc.expectedID, appErr.Id)
				assert.Nil(t, decisions)
			})
		}
		mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
	})

	t.Run("more than the cap of distinct IDs is rejected", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		ids := make([]string, 0, pluginAccessControlBatchMax+1)
		for range pluginAccessControlBatchMax + 1 {
			ids = append(ids, model.NewId())
		}
		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, ids)
		appErr := model.AsAppError(err)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.batch_too_large.app_error", appErr.Id)
		assert.Nil(t, decisions)

		// Duplicates do not count towards the cap.
		dupes := make([]string, 0, pluginAccessControlBatchMax+1)
		one := model.NewId()
		for range pluginAccessControlBatchMax + 1 {
			dupes = append(dupes, one)
		}
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, nil).Once()
		decisions, err = th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, dupes)
		appErr = model.AsAppError(err)
		require.Nil(t, appErr)
		require.Len(t, decisions, 1)
		mockACS.AssertExpectations(t)
	})

	t.Run("empty input returns an empty map without touching the engine", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, nil)
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		require.NotNil(t, decisions)
		require.Empty(t, decisions)
		mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
	})

	t.Run("engine decisions are keyed by ID", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		allowID, denyID, noPolicyID := model.NewId(), model.NewId(), model.NewId()
		matchID := func(id string) any {
			return mock.MatchedBy(func(req model.AccessRequest) bool {
				return req.Resource.ID == id &&
					req.Resource.Type == resourceType &&
					req.Action == action &&
					req.Subject.ID == userID
			})
		}
		mockACS.On("PluginAccessEvaluation", mock.Anything, matchID(allowID)).Return(model.AccessDecision{Decision: true}, nil).Once()
		mockACS.On("PluginAccessEvaluation", mock.Anything, matchID(denyID)).Return(model.AccessDecision{Decision: false}, nil).Once()
		mockACS.On("PluginAccessEvaluation", mock.Anything, matchID(noPolicyID)).Return(model.NewNoPolicyAccessDecision(), nil).Once()

		// allowID is passed twice; the duplicate must not cost a second call.
		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, []string{allowID, denyID, allowID, noPolicyID})
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		require.Len(t, decisions, 3)
		require.True(t, decisions[allowID].Decision)
		require.False(t, decisions[allowID].IsNoPolicy())
		require.False(t, decisions[denyID].Decision)
		require.True(t, decisions[noPolicyID].Decision)
		require.True(t, decisions[noPolicyID].IsNoPolicy())
		mockACS.AssertExpectations(t)
	})

	t.Run("exactly the cap of IDs is evaluated", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		ids := make([]string, 0, pluginAccessControlBatchMax)
		for range pluginAccessControlBatchMax {
			ids = append(ids, model.NewId())
		}
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.Anything).
			Return(model.AccessDecision{Decision: true}, nil).Times(pluginAccessControlBatchMax)

		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, ids)
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		require.Len(t, decisions, pluginAccessControlBatchMax)
		mockACS.AssertNumberOfCalls(t, "PluginAccessEvaluation", pluginAccessControlBatchMax)
	})

	// An evaluator error is handled like the single-ID call: existence decides,
	// so an ID with a policy of the caller's type is omitted (deny) while one
	// with no policy, or only a foreign-type row, is the no-policy allow.
	t.Run("evaluator errors resolve existence per ID", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		okID := model.NewId()
		gated := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, gated)
		foreign := validForeignTypePolicy(model.NewId())
		savePluginPolicyRow(t, th, foreign)
		absentID := model.NewId()

		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool { return req.Resource.ID == okID })).
			Return(model.AccessDecision{Decision: false}, nil).Once()
		evalErr := model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "boom", http.StatusInternalServerError)
		for _, id := range []string{gated.ID, foreign.ID, absentID} {
			mockACS.On("PluginAccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool { return req.Resource.ID == id })).
				Return(model.AccessDecision{}, evalErr).Once()
		}

		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, []string{okID, gated.ID, foreign.ID, absentID})
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		require.Len(t, decisions, 3)
		require.False(t, decisions[okID].Decision)
		_, present := decisions[gated.ID]
		require.False(t, present, "an ID with a policy the engine could not evaluate must be omitted")
		require.True(t, decisions[foreign.ID].IsNoPolicy())
		require.True(t, decisions[absentID].IsNoPolicy())
		mockACS.AssertExpectations(t)
	})

	t.Run("evaluator errors with an unreadable store omit the failed IDs", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		spy := spyOnPolicyStore(t, th)
		spy.typesErr = errors.New("simulated store failure")

		okID, failedID := model.NewId(), model.NewId()
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool { return req.Resource.ID == okID })).
			Return(model.AccessDecision{Decision: true}, nil).Once()
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool { return req.Resource.ID == failedID })).
			Return(model.AccessDecision{}, model.NewAppError("AccessEvaluation", "app.pdp.access_evaluation.app_error", nil, "boom", http.StatusInternalServerError)).Once()

		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, []string{okID, failedID})
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		require.Len(t, decisions, 1)
		require.True(t, decisions[okID].Decision)
		_, present := decisions[failedID]
		require.False(t, present, "existence is unknown, so the ID must fail closed")
	})

	t.Run("ABAC unavailable resolves existence with one primary-backed read", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(false).Maybe()

		spy := spyOnPolicyStore(t, th)
		gated := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, gated)
		foreign := validForeignTypePolicy(model.NewId())
		savePluginPolicyRow(t, th, foreign)
		absentID := model.NewId()

		decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, userID, resourceType, action, []string{gated.ID, foreign.ID, absentID})
		appErr := model.AsAppError(err)
		require.Nil(t, appErr)
		assert.Equal(t, 1, spy.getTypesCalled)
		assert.Zero(t, spy.searchCalls, "the replica-backed search could miss a just-saved policy and fail open")
		require.Len(t, decisions, 2)
		_, present := decisions[gated.ID]
		require.False(t, present, "a resource with a policy of the caller's type cannot be evaluated and must be omitted")
		require.True(t, decisions[foreign.ID].IsNoPolicy(), "a foreign-type row is never the caller's policy")
		require.True(t, decisions[absentID].IsNoPolicy())
		mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
	})

	fallbackBranches := []struct {
		name    string
		arrange func(t *testing.T) string
	}{
		{"unknown user", func(t *testing.T) string { return model.NewId() }},
		{"subject build failure", func(t *testing.T) string {
			breakSubjectBuild(t, th)
			return userID
		}},
	}
	for _, br := range fallbackBranches {
		t.Run(br.name+" falls back to the existence probe", func(t *testing.T) {
			enablePluginAccessControl(t, th)
			mockACS := &mocks.AccessControlServiceInterface{}
			th.App.Srv().ch.AccessControl = mockACS
			mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
			spy := spyOnPolicyStore(t, th)
			evalUserID := br.arrange(t)

			gated := validPluginPolicy(model.NewId())
			savePluginPolicyRow(t, th, gated)
			absentID := model.NewId()

			decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, evalUserID, resourceType, action, []string{gated.ID, absentID})
			appErr := model.AsAppError(err)
			require.Nil(t, appErr)
			require.Len(t, decisions, 1)
			require.True(t, decisions[absentID].IsNoPolicy())
			assert.Zero(t, spy.searchCalls)
			mockACS.AssertNotCalled(t, "PluginAccessEvaluation", mock.Anything, mock.Anything)
		})
	}
}

// TestEvaluatePluginAccessRequestBatchStoreError pins that a failing existence
// read is a whole-batch error, never a partial no-policy map.
func TestEvaluatePluginAccessRequestBatchStoreError(t *testing.T) {
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockACPStore := &storemocks.AccessControlPolicyStore{}
	mockACPStore.On("GetTypesByIDs", mock.Anything, mock.Anything).
		Return(nil, errors.New("simulated store failure"))
	mockStore.On("AccessControlPolicy").Return(mockACPStore)

	require.Nil(t, th.App.Srv().ch.AccessControl)

	decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, model.NewId(), testAgentResourceType, testAgentAction, []string{model.NewId()})
	appErr := model.AsAppError(err)
	require.Nil(t, decisions)
	require.NotNil(t, appErr)
	assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)
	assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
	mockACPStore.AssertExpectations(t)
	mockACPStore.AssertNotCalled(t, "SearchPolicies", mock.Anything, mock.Anything)
}

// TestEvaluatePluginAccessRequestStoreError pins that when the fallback store
// read itself fails, the caller gets an error rather than a no-policy allow.
// Uses the store-mock helper because a read error cannot be arranged on the
// real store.
func TestEvaluatePluginAccessRequestStoreError(t *testing.T) {
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockACPStore := &storemocks.AccessControlPolicyStore{}
	mockACPStore.On("Get", mock.Anything, mock.AnythingOfType("string")).
		Return(nil, errors.New("simulated store failure"))
	mockStore.On("AccessControlPolicy").Return(mockACPStore)

	// No license here, so pluginAccessControlAvailable() is false and the
	// fallback read runs.
	require.Nil(t, th.App.Srv().ch.AccessControl)

	// Programming errors return before the fallback read.
	_, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, model.NewId(), testAgentResourceType, "short", testAgentAction)
	require.NotNil(t, appErr)
	assert.Equal(t, "app.access_control.plugin.invalid_id.app_error", appErr.Id)
	mockACPStore.AssertNotCalled(t, "Get", mock.Anything, mock.Anything)

	decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, model.NewId(), testAgentResourceType, model.NewId(), testAgentAction)
	require.Nil(t, decision)
	require.NotNil(t, appErr)
	assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)
	mockACPStore.AssertExpectations(t)
}

func TestSavePluginAccessControlPolicy(t *testing.T) {
	// Write-guard self-inclusion and masking cases live in
	// plugin_access_control_save_test.go. Keep this suite on ownership/versioning
	// with masking off.
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)
	actingUserID := th.BasicUser.Id

	t.Run("service nil returns 501", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, validPluginPolicy(model.NewId()))
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
	})

	t.Run("nil policy and missing ID rejected", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, nil)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_id.app_error", appErr.Id)

		p := validPluginPolicy("")
		_, appErr = th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_id.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("scope check failures", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Type = model.AccessControlPolicyTypeChannel
		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_resource_type.app_error", appErr.Id)

		_, appErr = th.App.SavePluginAccessControlPolicy(th.Context, "other-plugin", actingUserID, validPluginPolicy(model.NewId()))
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.resource_type_forbidden.app_error", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("acting user validation", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, "short", validPluginPolicy(model.NewId()))
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)

		_, appErr = th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, model.NewId(), validPluginPolicy(model.NewId()))
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("create path forces v0.5 and Active, threads acting user session, passes rules verbatim", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Version = "v0.3" // caller-supplied version must be overridden
		p.Active = false
		expression := p.Rules[0].Expression

		mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{{Id: actingUserID}}, int64(1), nil).Once()
		mockACS.On("PluginSavePolicy", mock.MatchedBy(func(c request.CTX) bool {
			return c.Session() != nil && c.Session().UserId == actingUserID
		}), mock.MatchedBy(func(saved *model.AccessControlPolicy) bool {
			return saved.Version == model.AccessControlPolicyVersionV0_5 &&
				saved.Active &&
				len(saved.Rules) == 1 &&
				len(saved.Rules[0].Actions) == 1 &&
				saved.Rules[0].Actions[0] == testAgentAction &&
				saved.Rules[0].Expression == expression
		}), false).Return(p, nil).Once()

		saved, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.Nil(t, appErr)
		require.NotNil(t, saved)
		mockACS.AssertExpectations(t)
	})

	t.Run("update path saves when stored type matches", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		existing := validPluginPolicy(p.ID)
		existing.Active = true
		existing.Revision = 1
		savePluginPolicyRow(t, th, existing)
		mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{{Id: actingUserID}}, int64(1), nil).Once()
		mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything).Return(p, nil).Once()

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.Nil(t, appErr)
		mockACS.AssertExpectations(t)
	})

	t.Run("cross-type ID collision rejected", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, validForeignTypePolicy(p.ID))

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.type_conflict.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("validator failures surface and skip SavePolicy", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Imports = []string{model.NewId()}

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "model.access_policy.is_valid.imports.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("wildcard action rejected, never rewritten", func(t *testing.T) {
		// The legacy "*"→membership rewrite must not apply to the plugin path.
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Rules[0].Actions = []string{"*"}

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, "model.access_policy.is_valid.actions.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("existence probe infra error propagates", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		spyOnPolicyStore(t, th).getErr = errors.New("simulated store failure")

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestGetPluginAccessControlPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	enablePluginAccessControl(t, th)

	t.Run("invalid id returns 400", func(t *testing.T) {
		pluginReadyMock(t, th)
		_, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, "short")
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_id.app_error", appErr.Id)
	})

	// With the engine unavailable the raw stored row is returned so a plugin can
	// still show its restrictions after a license lapse; ownership and the
	// uniform 404 still apply.
	t.Run("ABAC unavailable falls back to the stored policy", func(t *testing.T) {
		unavailable := []struct {
			name    string
			arrange func(t *testing.T) *mocks.AccessControlServiceInterface
		}{
			{"service nil", func(t *testing.T) *mocks.AccessControlServiceInterface {
				th.App.Srv().ch.AccessControl = nil
				return nil
			}},
			{"engine not ready", func(t *testing.T) *mocks.AccessControlServiceInterface {
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(false)
				return mockACS
			}},
		}
		for _, u := range unavailable {
			t.Run(u.name, func(t *testing.T) {
				t.Cleanup(func() { enablePluginAccessControl(t, th) })
				mockACS := u.arrange(t)

				owned := validPluginPolicy(model.NewId())
				savePluginPolicyRow(t, th, owned)
				foreign := validPluginPolicy(model.NewId())
				foreign.Type = "other-plugin:agent"
				savePluginPolicyRow(t, th, foreign)

				policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, owned.ID)
				require.Nil(t, appErr)
				require.Equal(t, owned.ID, policy.ID)
				require.Equal(t, owned.Type, policy.Type)
				require.Equal(t, owned.Rules[0].Expression, policy.Rules[0].Expression)

				for _, id := range []string{foreign.ID, model.NewId()} {
					policy, appErr = th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, id)
					require.Nil(t, policy)
					require.NotNil(t, appErr)
					assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)
				}
				if mockACS != nil {
					mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
				}
			})
		}
	})

	// The fallback skips enterprise normalization, so CPA references come back
	// id-encoded exactly as stored. That form is not valid authoring input
	// (SavePolicy compiles against `user.attributes.<name>`), which is why the
	// API documents the fallback policy as read-only.
	t.Run("ABAC unavailable returns CPA references as stored, unnormalized", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		t.Cleanup(func() { enablePluginAccessControl(t, th) })

		stored := validPluginPolicy(model.NewId())
		stored.Rules[0].Expression = "user.id_" + model.NewId() + ".id_" + model.NewId() + ` == "eng"`
		savePluginPolicyRow(t, th, stored)

		policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, stored.ID)
		require.Nil(t, appErr)
		require.Equal(t, stored.Rules[0].Expression, policy.Rules[0].Expression)
	})

	t.Run("type owned by the caller returns the normalized policy", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)

		// Ownership comes from the raw row; the returned policy comes from the
		// enterprise read, which is the only one that normalizes.
		normalized := validPluginPolicy(p.ID)
		normalized.Rules[0].Expression = `user.attributes.dept == "eng" /* normalized */`
		mockACS.On("PluginGetPolicy", mock.Anything, p.ID).Return(normalized, nil).Once()

		policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, p.ID)
		require.Nil(t, appErr)
		require.Equal(t, normalized, policy)
		mockACS.AssertExpectations(t)
	})

	t.Run("a policy that turned foreign between the two reads is not disclosed", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		// The raw gate sees the caller's own type, so ownership passes.
		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)

		// The normalized read is independent: simulate the row having been
		// deleted and re-created under a foreign type in between.
		recreated := validPluginPolicy(p.ID)
		recreated.Type = "other-plugin:agent"
		mockACS.On("PluginGetPolicy", mock.Anything, p.ID).Return(recreated, nil).Once()

		policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, p.ID)
		require.Nil(t, policy, "a foreign policy must never be returned, even if the raw gate passed")
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
		assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)
		mockACS.AssertExpectations(t)
	})

	t.Run("absent and foreign-type policy return the same byte-identical 404", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		absentID := model.NewId()

		// A channel policy and another plugin's policy both sit outside the
		// caller's type namespace.
		channelPolicy := validForeignTypePolicy(model.NewId())
		savePluginPolicyRow(t, th, channelPolicy)

		foreignPlugin := validPluginPolicy(model.NewId())
		foreignPlugin.Type = "other-plugin:agent"
		savePluginPolicyRow(t, th, foreignPlugin)

		var errs []*model.AppError
		for _, id := range []string{absentID, channelPolicy.ID, foreignPlugin.ID} {
			policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, id)
			require.Nil(t, policy, "a policy outside the caller's namespace must never be returned")
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
			assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)
			errs = append(errs, appErr)
		}
		assert.Equal(t, errs[0].Error(), errs[1].Error())
		assert.Equal(t, errs[0].Error(), errs[2].Error())
		// The ownership gate runs on the raw row, so a foreign policy is never
		// handed to the normalizer — whose failures would otherwise be
		// distinguishable from this 404.
		mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
	})

	t.Run("foreign policy that would fail to normalize still returns the uniform 404", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		foreign := validPluginPolicy(model.NewId())
		foreign.Type = "other-plugin:agent"
		savePluginPolicyRow(t, th, foreign)

		// Any call into the normalizer would leak that the row exists.
		mockACS.On("PluginGetPolicy", mock.Anything, foreign.ID).
			Return(nil, model.NewAppError("GetPolicy", "app.pap.rehydrate_rank.app_error", nil, "cannot normalize", http.StatusInternalServerError)).Maybe()

		policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, foreign.ID)
		require.Nil(t, policy)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
		assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
	})

	t.Run("non-owner plugin cannot read an owned policy", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)

		policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, "other-plugin", p.ID)
		require.Nil(t, policy)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)
		mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
	})

	// A normalization failure is a real error for the owner but would leak the
	// collision if the row raced to a foreign type, so it is only surfaced when
	// the row is confirmed still owned. The mocked normalized read runs between
	// the gate read and the confirm read, so mutating the row inside it
	// reproduces the window exactly.
	t.Run("a normalization error is surfaced only to the still-owning caller", func(t *testing.T) {
		normalizeErr := model.NewAppError("GetPolicy", "app.pap.rehydrate_rank.app_error", nil, "cannot normalize", http.StatusInternalServerError)

		tests := []struct {
			name       string
			race       func(t *testing.T, id string)
			wantErrID  string
			wantStatus int
		}{
			{
				name: "row raced to a foreign type",
				race: func(t *testing.T, id string) {
					require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, id))
					foreign := validPluginPolicy(id)
					foreign.Type = "other-plugin:agent"
					_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, foreign)
					require.NoError(t, err)
				},
				wantErrID:  "app.access_control.plugin.policy_not_found.app_error",
				wantStatus: http.StatusNotFound,
			},
			{
				name: "row raced to absent",
				race: func(t *testing.T, id string) {
					require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, id))
				},
				wantErrID:  "app.access_control.plugin.policy_not_found.app_error",
				wantStatus: http.StatusNotFound,
			},
			{
				name:       "row still owned",
				race:       func(*testing.T, string) {},
				wantErrID:  normalizeErr.Id,
				wantStatus: http.StatusInternalServerError,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

				p := validPluginPolicy(model.NewId())
				_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, p)
				require.NoError(t, err)
				t.Cleanup(func() {
					// The race may already have swapped or removed the row.
					_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, p.ID)
				})

				mockACS.On("PluginGetPolicy", mock.Anything, p.ID).
					Run(func(mock.Arguments) { tc.race(t, p.ID) }).
					Return(nil, normalizeErr).Once()

				policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, p.ID)
				require.Nil(t, policy)
				require.NotNil(t, appErr)
				assert.Equal(t, tc.wantErrID, appErr.Id)
				assert.Equal(t, tc.wantStatus, appErr.StatusCode)
				mockACS.AssertExpectations(t)
			})
		}
	})
}

func TestDeletePluginAccessControlPolicy(t *testing.T) {
	th := Setup(t).InitBasic(t)
	enablePluginAccessControl(t, th)
	actingUserID := th.BasicUser.Id
	resourceType := testAgentResourceType

	// With the engine unavailable the row is deleted straight from the store so
	// a restriction can always be cleared; a registered engine drops its caches.
	t.Run("ABAC unavailable deletes from the store", func(t *testing.T) {
		unavailable := []struct {
			name    string
			arrange func(t *testing.T) *mocks.AccessControlServiceInterface
		}{
			{"service nil", func(t *testing.T) *mocks.AccessControlServiceInterface {
				th.App.Srv().ch.AccessControl = nil
				return nil
			}},
			{"engine not ready", func(t *testing.T) *mocks.AccessControlServiceInterface {
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("PluginReady", mock.Anything).Return(false)
				mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Once()
				return mockACS
			}},
		}
		for _, u := range unavailable {
			t.Run(u.name, func(t *testing.T) {
				t.Cleanup(func() { enablePluginAccessControl(t, th) })
				mockACS := u.arrange(t)

				p := validPluginPolicy(model.NewId())
				_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, p)
				require.NoError(t, err)
				t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, p.ID) })

				mismatch := validForeignTypePolicy(model.NewId())
				savePluginPolicyRow(t, th, mismatch)

				appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, mismatch.ID)
				require.NotNil(t, appErr)
				assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", appErr.Id)

				appErr = th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, p.ID)
				require.Nil(t, appErr)
				_, err = th.App.Srv().Store().AccessControlPolicy().Get(th.Context, p.ID)
				require.Error(t, err, "the row must be gone")

				if mockACS != nil {
					mockACS.AssertNotCalled(t, "PluginDeletePolicy", mock.Anything, mock.Anything)
					mockACS.AssertExpectations(t)
				}
			})
		}
	})

	t.Run("programming errors", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, "bogus.type", model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_resource_type.app_error", appErr.Id)

		appErr = th.App.DeletePluginAccessControlPolicy(th.Context, "other-plugin", actingUserID, resourceType, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.resource_type_forbidden.app_error", appErr.Id)

		appErr = th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, "short", resourceType, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)

		appErr = th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, "short")
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_id.app_error", appErr.Id)

		mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "PluginDeletePolicy", mock.Anything, mock.Anything)
	})

	t.Run("absent and stored-type mismatch return the same byte-identical 404", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		absentID := model.NewId()
		mismatch := validForeignTypePolicy(model.NewId())
		savePluginPolicyRow(t, th, mismatch)

		absentErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, absentID)
		mismatchErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, mismatch.ID)

		require.NotNil(t, absentErr)
		require.NotNil(t, mismatchErr)
		assert.Equal(t, "app.access_control.plugin.policy_not_found.app_error", absentErr.Id)
		assert.Equal(t, absentErr.Error(), mismatchErr.Error())
		// A foreign-type policy must never reach the delete.
		mockACS.AssertNotCalled(t, "PluginDeletePolicy", mock.Anything, mock.Anything)
	})

	t.Run("happy path deletes after the stored-type check", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)
		mockACS.On("PluginDeletePolicy", mock.Anything, p.ID).Return(nil).Once()

		appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, p.ID)
		require.Nil(t, appErr)
		mockACS.AssertExpectations(t)
	})

	t.Run("delete error propagates", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)
		mockACS.On("PluginDeletePolicy", mock.Anything, p.ID).
			Return(model.NewAppError("DeletePolicy", "app.pap.delete_policy.app_error", nil, "db down", http.StatusInternalServerError)).Once()

		appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, p.ID)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		mockACS.AssertExpectations(t)
	})
}

// TestPluginAccessControlPolicyReadStoreError pins that a failing ownership
// read propagates as a 500 and never reaches the normalizer. Uses the
// store-mock helper because a read error cannot be arranged on the real store.
// The delete path resolves ownership through the same readStoredPolicyType
// helper, so it inherits this behaviour.
func TestPluginAccessControlPolicyReadStoreError(t *testing.T) {
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockACPStore := &storemocks.AccessControlPolicyStore{}
	mockACPStore.On("Get", mock.Anything, mock.AnythingOfType("string")).
		Return(nil, errors.New("simulated store failure"))
	mockStore.On("AccessControlPolicy").Return(mockACPStore)

	mockACS := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

	_, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, model.NewId())
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)

	mockACS.AssertNotCalled(t, "PluginGetPolicy", mock.Anything, mock.Anything)
	mockACPStore.AssertExpectations(t)
}

func TestPluginAccessControlCELProxies(t *testing.T) {
	th := Setup(t).InitBasic(t)
	actingUserID := th.BasicUser.Id
	resourceType := testAgentResourceType
	expression := `user.attributes.dept == "eng"`

	t.Run("scope check enforced on check/test/visual_ast", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		_, appErr := th.App.CheckPluginAccessControlExpression(th.Context, "other-plugin", actingUserID, resourceType, expression)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.resource_type_forbidden.app_error", appErr.Id)

		_, appErr = th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, "bogus.type", expression, "", "", 10)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_resource_type.app_error", appErr.Id)

		_, appErr = th.App.GetPluginAccessControlVisualAST(th.Context, "other-plugin", actingUserID, resourceType, expression)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.resource_type_forbidden.app_error", appErr.Id)

		mockACS.AssertNotCalled(t, "CheckExpression", mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "ExpressionToVisualAST", mock.Anything, mock.Anything)
	})

	t.Run("check expression threads acting user session", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		mockACS.On("PluginCheckExpression", mock.MatchedBy(func(c request.CTX) bool {
			return c.Session() != nil && c.Session().UserId == actingUserID
		}), expression).Return([]model.CELExpressionError{}, nil).Once()

		errs, appErr := th.App.CheckPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, resourceType, expression)
		require.Nil(t, appErr)
		require.Empty(t, errs)
		mockACS.AssertExpectations(t)
	})

	t.Run("check expression for search threads acting user session and uses the membership check", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		_, err := th.App.CheckPluginAccessControlExpressionForSearch(th.Context, "other-plugin", actingUserID, resourceType, expression)
		appErr := model.AsAppError(err)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.resource_type_forbidden.app_error", appErr.Id)

		_, err = th.App.CheckPluginAccessControlExpressionForSearch(th.Context, testAgentsPluginID, model.NewId(), resourceType, expression)
		appErr = model.AsAppError(err)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)

		sessionExpr := `user.session.os_platform == "Windows"`
		want := []model.CELExpressionError{{Message: "session attributes are not supported for user search"}}
		mockACS.On("PluginCheckExpressionForSearch", mock.MatchedBy(func(c request.CTX) bool {
			return c.Session() != nil && c.Session().UserId == actingUserID
		}), sessionExpr).Return(want, nil).Once()

		errs, err := th.App.CheckPluginAccessControlExpressionForSearch(th.Context, testAgentsPluginID, actingUserID, resourceType, sessionExpr)
		require.NoError(t, err)
		require.Equal(t, want, errs)
		mockACS.AssertExpectations(t)
		mockACS.AssertNotCalled(t, "CheckExpression", mock.Anything, mock.Anything)
	})

	t.Run("check expression for search gates on missing service", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		_, err := th.App.CheckPluginAccessControlExpressionForSearch(th.Context, testAgentsPluginID, actingUserID, resourceType, expression)
		appErr := model.AsAppError(err)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
	})

	t.Run("query users wraps response and clamps limit", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		cursorID := model.NewId()
		users := []*model.User{th.BasicUser}
		mockACS.On("PluginQueryUsersForExpression", mock.MatchedBy(func(c request.CTX) bool {
			return c.Session() != nil && c.Session().UserId == actingUserID
		}), expression, mock.MatchedBy(func(opts model.SubjectSearchOptions) bool {
			return opts.Term == "ali" &&
				opts.Limit == pluginAccessControlQueryLimitMax &&
				opts.Cursor.TargetID == cursorID
		})).Return(users, int64(1), nil).Once()

		resp, appErr := th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, resourceType, expression, "ali", cursorID, 10000)
		require.Nil(t, appErr)
		require.Equal(t, users, resp.Users)
		require.Equal(t, int64(1), resp.Total)
		mockACS.AssertExpectations(t)

		mockACS.On("PluginQueryUsersForExpression", mock.Anything, expression, mock.MatchedBy(func(opts model.SubjectSearchOptions) bool {
			return opts.Limit == pluginAccessControlQueryLimitDefault
		})).Return(users, int64(1), nil).Once()
		_, appErr = th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, actingUserID, resourceType, expression, "", "", 0)
		require.Nil(t, appErr)
		mockACS.AssertExpectations(t)
	})

	t.Run("autocomplete requires only a valid acting user", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).
			Return(&model.PluginAccessControlCapabilities{PoliciesAvailable: true, ConditionsAvailable: true})

		_, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, model.NewId(), "", 10)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.access_control.plugin.invalid_acting_user.app_error", appErr.Id)

		fields, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, actingUserID, "", 10)
		require.Nil(t, appErr)
		require.NotEmpty(t, fields, "native attribute fields expected on the first page")
	})

	t.Run("autocomplete gates on missing service", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		_, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, actingUserID, "", 10)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
	})

	t.Run("visual AST proxies to the service", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		visual := &model.VisualExpression{}
		mockACS.On("PluginExpressionToVisualAST", mock.Anything, expression).Return(visual, nil).Once()

		ast, appErr := th.App.GetPluginAccessControlVisualAST(th.Context, testAgentsPluginID, actingUserID, resourceType, expression)
		require.Nil(t, appErr)
		require.Equal(t, visual, ast)
		mockACS.AssertExpectations(t)
	})
}

// pluginAuditCapture routes the test server's audit logger to a temp file so
// tests can assert on emitted audit records.
type pluginAuditCapture struct {
	t    *testing.T
	th   *TestHelper
	path string
}

func startPluginAuditCapture(t *testing.T, th *TestHelper) *pluginAuditCapture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.log")
	cfg, err := config.MloggerConfigFromAuditConfig(model.ExperimentalAuditSettings{
		FileEnabled: model.NewPointer(true),
		FileName:    model.NewPointer(path),
	}, nil)
	require.NoError(t, err)
	require.NoError(t, th.App.Srv().Audit.Configure(cfg))
	return &pluginAuditCapture{t: t, th: th, path: path}
}

// recordsFor returns all audit records logged so far for the given event.
func (c *pluginAuditCapture) recordsFor(event string) []map[string]any {
	c.t.Helper()
	require.NoError(c.t, c.th.App.Srv().Audit.Flush())
	data, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		// The file target creates the log lazily on first write.
		return nil
	}
	require.NoError(c.t, err)

	var out []map[string]any
	for line := range bytesLines(data) {
		var rec map[string]any
		require.NoError(c.t, json.Unmarshal(line, &rec))
		if rec[model.AuditKeyEventName] == event {
			out = append(out, rec)
		}
	}
	return out
}

// bytesLines yields non-empty newline-separated chunks of data.
func bytesLines(data []byte) func(func([]byte) bool) {
	return func(yield func([]byte) bool) {
		start := 0
		for i := range data {
			if data[i] != '\n' {
				continue
			}
			if i > start && !yield(data[start:i]) {
				return
			}
			start = i + 1
		}
		if start < len(data) {
			yield(data[start:])
		}
	}
}

func auditParam(t *testing.T, rec map[string]any, key string) any {
	t.Helper()
	event, ok := rec[model.AuditKeyEvent].(map[string]any)
	require.True(t, ok, "audit record has no event data")
	params, ok := event["parameters"].(map[string]any)
	require.True(t, ok, "audit record has no event parameters")
	return params[key]
}

// TestPluginAccessControlAudit pins that Save/Delete audit every attempt,
// including precondition failures. Save stamps operation="create_or_update"
// from entry and refines it to "create"/"update" once the existence probe
// resolves; Delete stamps "delete".
func TestPluginAccessControlAudit(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)
	capture := startPluginAuditCapture(t, th)

	actingUserID := th.BasicUser.Id
	resourceType := testAgentResourceType

	// assertNextRecord runs fn and returns the single new audit record for event.
	assertNextRecord := func(t *testing.T, event, wantStatus string, fn func()) map[string]any {
		t.Helper()
		before := len(capture.recordsFor(event))
		fn()
		records := capture.recordsFor(event)
		require.Len(t, records, before+1, "expected exactly one new %s audit record", event)
		rec := records[len(records)-1]
		assert.Equal(t, wantStatus, rec[model.AuditKeyStatus])
		return rec
	}

	t.Run("save: service unavailable still audits as fail", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, validPluginPolicy(model.NewId()))
			require.NotNil(t, appErr)
		})
		assert.Equal(t, testAgentsPluginID, auditParam(t, rec, "plugin_id"))
		assert.Equal(t, actingUserID, auditParam(t, rec, "actor"))
		assert.Equal(t, resourceType, auditParam(t, rec, "resource_type"))
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
	})

	t.Run("save: invalid (nil) policy audits as fail", func(t *testing.T) {
		pluginReadyMock(t, th)
		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, nil)
			require.NotNil(t, appErr)
		})
		assert.Equal(t, testAgentsPluginID, auditParam(t, rec, "plugin_id"))
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
	})

	t.Run("save: ownership failure audits as fail", func(t *testing.T) {
		pluginReadyMock(t, th)
		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, "other-plugin", actingUserID, validPluginPolicy(model.NewId()))
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "other-plugin", auditParam(t, rec, "plugin_id"))
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
	})

	t.Run("save: invalid acting user audits as fail with operation", func(t *testing.T) {
		pluginReadyMock(t, th)
		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, "short", validPluginPolicy(model.NewId()))
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
	})

	t.Run("save: existence-probe error audits as fail with operation", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		spyOnPolicyStore(t, th).getErr = errors.New("db down")

		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
		mockACS.AssertExpectations(t)
	})

	t.Run("save: cross-type conflict audits as fail with operation", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, validForeignTypePolicy(p.ID))

		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "create_or_update", auditParam(t, rec, "operation"))
		mockACS.AssertExpectations(t)
	})

	t.Run("save: success audits as success with operation", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{{Id: actingUserID}}, int64(1), nil).Once()
		mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything).Return(p, nil).Once()

		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusSuccess, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
			require.Nil(t, appErr)
		})
		assert.Equal(t, "create", auditParam(t, rec, "operation"))
		mockACS.AssertExpectations(t)
	})

	t.Run("save: self-exclusion audits as fail", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{}, int64(0), nil).Once()

		rec := assertNextRecord(t, model.AuditEventSavePluginAccessControlPolicy, model.AuditStatusFail, func() {
			_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, p)
			require.NotNil(t, appErr)
			assert.Equal(t, "app.pap.save_policy.self_exclusion", appErr.Id)
		})
		assert.Equal(t, "create", auditParam(t, rec, "operation"))
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("delete: unknown policy with service unavailable audits as fail", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		rec := assertNextRecord(t, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusFail, func() {
			appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, model.NewId())
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "delete", auditParam(t, rec, "operation"))
		assert.Equal(t, actingUserID, auditParam(t, rec, "actor"))
	})

	t.Run("delete: success via the store fallback audits as success", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(false)
		t.Cleanup(func() { enablePluginAccessControl(t, th) })

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)
		mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Once()

		rec := assertNextRecord(t, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusSuccess, func() {
			appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, p.ID)
			require.Nil(t, appErr)
		})
		assert.Equal(t, p.ID, auditParam(t, rec, "policy_id"))
		assert.Equal(t, "delete", auditParam(t, rec, "operation"))
		mockACS.AssertNotCalled(t, "PluginDeletePolicy", mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("delete: malformed policy ID audits as fail", func(t *testing.T) {
		pluginReadyMock(t, th)
		rec := assertNextRecord(t, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusFail, func() {
			appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, "short")
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "short", auditParam(t, rec, "policy_id"))
		assert.Equal(t, "delete", auditParam(t, rec, "operation"))
	})

	t.Run("delete: ownership failure audits as fail", func(t *testing.T) {
		pluginReadyMock(t, th)
		rec := assertNextRecord(t, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusFail, func() {
			appErr := th.App.DeletePluginAccessControlPolicy(th.Context, "other-plugin", actingUserID, resourceType, model.NewId())
			require.NotNil(t, appErr)
		})
		assert.Equal(t, "other-plugin", auditParam(t, rec, "plugin_id"))
		assert.Equal(t, "delete", auditParam(t, rec, "operation"))
	})

	t.Run("delete: success audits as success", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		savePluginPolicyRow(t, th, p)
		mockACS.On("PluginDeletePolicy", mock.Anything, p.ID).Return(nil).Once()

		rec := assertNextRecord(t, model.AuditEventDeletePluginAccessControlPolicy, model.AuditStatusSuccess, func() {
			appErr := th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, actingUserID, resourceType, p.ID)
			require.Nil(t, appErr)
		})
		assert.Equal(t, p.ID, auditParam(t, rec, "policy_id"))
		assert.Equal(t, "delete", auditParam(t, rec, "operation"))
		mockACS.AssertExpectations(t)
	})
}

// TestPluginAPIAccessControlCallsNameThePlugin checks that the plugin API's
// policy read, policy save and access evaluation hand the access control
// service a context that names the plugin as the caller. A real plugin's API
// context names nobody, and the service's property field lookups -- the
// normalization behind a policy read, including the save's existence probe --
// would otherwise reach the property access control hook untagged.
func TestPluginAPIAccessControlCallsNameThePlugin(t *testing.T) {
	th := Setup(t).InitBasic(t)
	api := th.SetupPluginAPIWithPluginContext(t)
	resourceType := api.manifest.Id + ":agent"

	requireNamesPlugin := func(t *testing.T, rctx request.CTX) {
		t.Helper()
		require.NotNil(t, rctx)
		callerID, tagged := CallerIDFromRequestContext(rctx)
		require.True(t, tagged, "the access control service got a context naming no caller")
		require.Equal(t, api.manifest.Id, callerID)
	}

	t.Run("GetAccessControlPolicy", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Type = resourceType
		savePluginPolicyRow(t, th, p)

		var got request.CTX
		mockACS.On("PluginGetPolicy", mock.Anything, p.ID).Run(func(args mock.Arguments) {
			got = args.Get(0).(request.CTX)
		}).Return(p, nil).Once()

		policy, appErr := api.GetAccessControlPolicy(p.ID)
		require.Nil(t, appErr)
		require.Equal(t, p.ID, policy.ID)
		mockACS.AssertExpectations(t)
		requireNamesPlugin(t, got)
	})

	t.Run("SaveAccessControlPolicy", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		p := validPluginPolicy(model.NewId())
		p.Type = resourceType
		p.Rules[0].Expression = "true"

		var got request.CTX
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).
			Return(&model.PluginAccessControlCapabilities{PoliciesAvailable: true})
		mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			got = args.Get(0).(request.CTX)
		}).Return(p, nil).Once()

		_, appErr := api.SaveAccessControlPolicy(th.SystemAdminUser.Id, p)
		require.Nil(t, appErr)
		mockACS.AssertExpectations(t)
		requireNamesPlugin(t, got)
	})

	t.Run("EvaluateAccessControl", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		var got request.CTX
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			got = args.Get(0).(request.CTX)
		}).Return(model.AccessDecision{Decision: true}, nil).Once()

		decision, appErr := api.EvaluateAccessControl(th.BasicUser.Id, resourceType, model.NewId(), testAgentAction)
		require.Nil(t, appErr)
		require.True(t, decision.Decision)
		mockACS.AssertExpectations(t)
		requireNamesPlugin(t, got)
	})

	t.Run("EvaluateAccessControlBatch", func(t *testing.T) {
		enablePluginAccessControl(t, th)
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()

		var got request.CTX
		mockACS.On("PluginAccessEvaluation", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			got = args.Get(0).(request.CTX)
		}).Return(model.AccessDecision{Decision: true}, nil).Once()

		id := model.NewId()
		decisions, appErr := api.EvaluateAccessControlBatch(th.BasicUser.Id, resourceType, testAgentAction, []string{id})
		require.Nil(t, appErr)
		require.True(t, decisions[id].Decision)
		mockACS.AssertExpectations(t)
		requireNamesPlugin(t, got)
	})
}

func TestPluginAccessControlAvailable(t *testing.T) {
	th := Setup(t).InitBasic(t)
	originalACS := th.App.Srv().ch.AccessControl
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })

	t.Run("nil AccessControl returns false regardless of flag", func(t *testing.T) {
		th.App.Srv().ch.AccessControl = nil
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAccessControlAllTiers = true
		})
		assert.False(t, th.App.pluginAccessControlAvailable(th.Context))
	})

	t.Run("flag on + PluginReady true returns true", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAccessControlAllTiers = true
		})
		mockACS.On("PluginReady", mock.Anything).Return(true)
		assert.True(t, th.App.pluginAccessControlAvailable(th.Context))
	})

	t.Run("flag on + PluginReady false returns false", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAccessControlAllTiers = true
		})
		mockACS.On("PluginReady", mock.Anything).Return(false)
		assert.False(t, th.App.pluginAccessControlAvailable(th.Context))
	})

	thOff := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAccessControlAllTiers = false
	}).InitBasic(t)

	t.Run("flag off falls back to EA+ABAC check", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		thOff.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		thOff.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		ok := thOff.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		require.True(t, ok)
		assert.True(t, thOff.App.pluginAccessControlAvailable(thOff.Context))
	})

	t.Run("flag off + no EA license returns false", func(t *testing.T) {
		mockACS := &mocks.AccessControlServiceInterface{}
		thOff.App.Srv().ch.AccessControl = mockACS
		mockACS.On("PluginReady", mock.Anything).Return(true).Maybe()
		thOff.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		thOff.App.Srv().SetLicense(nil)
		assert.False(t, thOff.App.pluginAccessControlAvailable(thOff.Context))
	})

	t.Run("flag off + license below EA returns false", func(t *testing.T) {
		thOff.App.Srv().ch.AccessControl = &mocks.AccessControlServiceInterface{}
		thOff.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		})
		require.True(t, thOff.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional)))
		assert.False(t, thOff.App.pluginAccessControlAvailable(thOff.Context))
	})

	t.Run("flag off + EA license with ABAC disabled returns false", func(t *testing.T) {
		thOff.App.Srv().ch.AccessControl = &mocks.AccessControlServiceInterface{}
		require.True(t, thOff.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
		thOff.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
		})
		assert.False(t, thOff.App.pluginAccessControlAvailable(thOff.Context))
	})
}

// TestPluginAccessControlAllTiersOffUnavailable pins the pre-flag fallbacks
// with PluginAccessControlAllTiers off when the full ABAC service is
// unavailable: evaluation never reaches the service and resolves existence from
// the store, GET returns the stored row, and DELETE removes it from the store.
// The mocks register no evaluation or PAP methods, so any call to them fails.
func TestPluginAccessControlAllTiersOffUnavailable(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAccessControlAllTiers = false
	}).InitBasic(t)
	originalACS := th.App.Srv().ch.AccessControl
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })

	unavailable := []struct {
		name    string
		arrange func(t *testing.T)
	}{
		{"license below Enterprise Advanced", func(t *testing.T) {
			require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional)))
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
			})
		}},
		{"ABAC disabled", func(t *testing.T) {
			require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = false
			})
		}},
	}

	for _, u := range unavailable {
		t.Run(u.name, func(t *testing.T) {
			u.arrange(t)

			t.Run("evaluation of a gated resource is unavailable without calling the evaluator", func(t *testing.T) {
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				gated := validPluginPolicy(model.NewId())
				savePluginPolicyRow(t, th, gated)

				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, th.BasicUser.Id, testAgentResourceType, gated.ID, testAgentAction)
				require.Nil(t, decision)
				require.NotNil(t, appErr)
				assert.Equal(t, http.StatusServiceUnavailable, appErr.StatusCode)
				assert.Equal(t, "app.access_control.plugin.evaluation_unavailable.app_error", appErr.Id)
			})

			t.Run("evaluation of an ungated resource is no_policy", func(t *testing.T) {
				th.App.Srv().ch.AccessControl = &mocks.AccessControlServiceInterface{}

				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, th.BasicUser.Id, testAgentResourceType, model.NewId(), testAgentAction)
				require.Nil(t, appErr)
				assert.True(t, decision.IsNoPolicy())
			})

			t.Run("get returns the stored row", func(t *testing.T) {
				th.App.Srv().ch.AccessControl = &mocks.AccessControlServiceInterface{}
				owned := validPluginPolicy(model.NewId())
				savePluginPolicyRow(t, th, owned)

				policy, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, owned.ID)
				require.Nil(t, appErr)
				assert.Equal(t, owned.Rules[0].Expression, policy.Rules[0].Expression)
			})

			t.Run("delete removes the row from the store and drops caches", func(t *testing.T) {
				mockACS := &mocks.AccessControlServiceInterface{}
				th.App.Srv().ch.AccessControl = mockACS
				mockACS.On("InvalidateAllPolicyCaches", mock.Anything).Return().Once()
				p := validPluginPolicy(model.NewId())
				_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, p)
				require.NoError(t, err)

				require.Nil(t, th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, p.ID))
				_, err = th.App.Srv().Store().AccessControlPolicy().Get(th.Context, p.ID)
				var nfErr *store.ErrNotFound
				require.ErrorAs(t, err, &nfErr)
				mockACS.AssertExpectations(t)
			})

			t.Run("capabilities report nothing available", func(t *testing.T) {
				th.App.Srv().ch.AccessControl = &mocks.AccessControlServiceInterface{}
				caps := th.App.GetPluginAccessControlCapabilities(th.Context)
				assert.False(t, caps.PoliciesAvailable)
				assert.False(t, caps.ConditionsAvailable)
			})
		})
	}
}

// TestPluginAccessControlAllTiersRouting checks that every plugin policy
// operation uses the all-tiers engine only while PluginAccessControlAllTiers is
// on, and the full ABAC service, exactly as before the flag existed, while it
// is off. Each mock registers only the methods its path may call, so a call to
// the other backend panics.
func TestPluginAccessControlAllTiersRouting(t *testing.T) {
	// Feature flags are read-only once the test server starts, so each flag
	// value gets its own server.
	helpers := map[bool]*TestHelper{
		true: SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAccessControlAllTiers = true
		}).InitBasic(t),
		false: SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PluginAccessControlAllTiers = false
		}).InitBasic(t),
	}
	for _, th := range helpers {
		originalACS := th.App.Srv().ch.AccessControl
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })
		enablePluginAccessControl(t, th)
	}

	notFound := model.NewAppError("test", "test.not_found", nil, "", http.StatusNotFound)

	operations := []struct {
		name    string
		allOn   func(m *mocks.AccessControlServiceInterface)
		allOff  func(m *mocks.AccessControlServiceInterface)
		planted bool
		run     func(t *testing.T, th *TestHelper, id string)
	}{
		{
			name: "evaluate",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginAccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, id string) {
				decision, appErr := th.App.EvaluatePluginAccessRequest(th.Context, testAgentsPluginID, th.BasicUser.Id, testAgentResourceType, id, testAgentAction)
				require.Nil(t, appErr)
				assert.True(t, decision.Decision)
			},
		},
		{
			name: "evaluate batch",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginAccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("AccessEvaluation", mock.Anything, mock.Anything).Return(model.AccessDecision{Decision: true}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, id string) {
				decisions, err := th.App.EvaluatePluginAccessRequestBatch(th.Context, testAgentsPluginID, th.BasicUser.Id, testAgentResourceType, testAgentAction, []string{id})
				require.NoError(t, err)
				assert.True(t, decisions[id].Decision)
			},
		},
		{
			name: "save",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("GetPluginAccessControlCapabilities", mock.Anything).Return(&model.PluginAccessControlCapabilities{PoliciesAvailable: true})
				m.On("PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything).Return(&model.AccessControlPolicy{}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("GetPolicy", mock.Anything, mock.Anything).Return(nil, notFound).Once()
				m.On("SavePolicy", mock.Anything, mock.Anything).Return(&model.AccessControlPolicy{}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, id string) {
				policy := validPluginPolicy(id)
				policy.Rules[0].Expression = "true"
				_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, policy)
				require.Nil(t, appErr)
			},
		},
		{
			name:    "get",
			planted: true,
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginGetPolicy", mock.Anything, mock.Anything).Return(&model.AccessControlPolicy{Type: testAgentResourceType}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("GetPolicy", mock.Anything, mock.Anything).Return(&model.AccessControlPolicy{Type: testAgentResourceType}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, id string) {
				_, appErr := th.App.GetPluginAccessControlPolicy(th.Context, testAgentsPluginID, id)
				require.Nil(t, appErr)
			},
		},
		{
			name:    "delete",
			planted: true,
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginDeletePolicy", mock.Anything, mock.Anything).Return(nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("DeletePolicy", mock.Anything, mock.Anything).Return(nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, id string) {
				require.Nil(t, th.App.DeletePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, id))
			},
		},
		{
			name: "check expression",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginCheckExpression", mock.Anything, "true").Return([]model.CELExpressionError{}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("CheckExpression", mock.Anything, "true").Return([]model.CELExpressionError{}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, _ string) {
				_, appErr := th.App.CheckPluginAccessControlExpression(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, "true")
				require.Nil(t, appErr)
			},
		},
		{
			name: "check expression for search",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginCheckExpressionForSearch", mock.Anything, "true").Return([]model.CELExpressionError{}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("CheckMembershipExpression", mock.Anything, "true").Return([]model.CELExpressionError{}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, _ string) {
				_, err := th.App.CheckPluginAccessControlExpressionForSearch(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, "true")
				require.NoError(t, err)
			},
		},
		{
			name: "query users",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginQueryUsersForExpression", mock.Anything, "true", mock.Anything).Return([]*model.User{}, int64(0), nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("QueryUsersForExpression", mock.Anything, "true", mock.Anything).Return([]*model.User{}, int64(0), nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, _ string) {
				_, appErr := th.App.QueryUsersForPluginAccessControlExpression(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, "true", "", "", 10)
				require.Nil(t, appErr)
			},
		},
		{
			name: "visual AST",
			allOn: func(m *mocks.AccessControlServiceInterface) {
				m.On("PluginExpressionToVisualAST", mock.Anything, "true").Return(&model.VisualExpression{}, nil).Once()
			},
			allOff: func(m *mocks.AccessControlServiceInterface) {
				m.On("ExpressionToVisualAST", mock.Anything, "true").Return(&model.VisualExpression{}, nil).Once()
			},
			run: func(t *testing.T, th *TestHelper, _ string) {
				_, appErr := th.App.GetPluginAccessControlVisualAST(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, testAgentResourceType, "true")
				require.Nil(t, appErr)
			},
		},
	}

	for _, allTiers := range []bool{true, false} {
		th := helpers[allTiers]
		for _, op := range operations {
			t.Run(op.name+map[bool]string{true: " with all tiers on", false: " with all tiers off"}[allTiers], func(t *testing.T) {
				mockACS := &mocks.AccessControlServiceInterface{}
				if allTiers {
					mockACS.On("PluginReady", mock.Anything).Return(true)
					op.allOn(mockACS)
				} else {
					op.allOff(mockACS)
				}
				th.App.Srv().ch.AccessControl = mockACS

				id := model.NewId()
				if op.planted {
					policy := validPluginPolicy(id)
					policy.Active = true
					policy.Revision = 1
					savePluginPolicyRow(t, th, policy)
				}

				op.run(t, th, id)
				mockACS.AssertExpectations(t)
			})
		}
	}
}

func TestPluginAccessControlAllTiersConditionsGate(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAccessControlAllTiers = true
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)
	originalACS := th.App.Srv().ch.AccessControl
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })

	noConditions := &model.PluginAccessControlCapabilities{PoliciesAvailable: true}
	withConditions := &model.PluginAccessControlCapabilities{PoliciesAvailable: true, ConditionsAvailable: true}

	t.Run("fields autocomplete is refused without conditions", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(noConditions)

		fields, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, "", 10)
		require.Nil(t, fields)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Equal(t, "app.access_control.plugin.conditions_unavailable.app_error", appErr.Id)
	})

	t.Run("fields autocomplete is served with conditions", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(withConditions)

		_, appErr := th.App.GetPluginAccessControlFieldsAutocomplete(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, "", 10)
		require.Nil(t, appErr)
	})

	t.Run("save skips value masking without conditions", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(noConditions)
		mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, true).Return(&model.AccessControlPolicy{}, nil).Once()

		policy := validPluginPolicy(model.NewId())
		policy.Rules[0].Expression = `user.id == "` + th.BasicUser.Id + `"`
		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, policy)
		require.Nil(t, appErr)
		mockACS.AssertNotCalled(t, "ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("save without conditions still rejects a non-admin who excludes themselves", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(noConditions)
		mockACS.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).
			Return([]*model.User{}, int64(0), nil).Once()

		policy := validPluginPolicy(model.NewId())
		policy.Rules[0].Expression = `user.id == "` + th.BasicUser2.Id + `"`
		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.BasicUser.Id, policy)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.self_exclusion", appErr.Id)
		mockACS.AssertNotCalled(t, "ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertNotCalled(t, "PluginSavePolicy", mock.Anything, mock.Anything, mock.Anything)
		mockACS.AssertExpectations(t)
	})

	t.Run("save with conditions validates values and does not restrict the engine", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(withConditions)
		mockACS.On("ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
		mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, false).Return(&model.AccessControlPolicy{}, nil).Once()

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, validPluginPolicy(model.NewId()))
		require.Nil(t, appErr)
		mockACS.AssertExpectations(t)
	})

	t.Run("save validates values with conditions", func(t *testing.T) {
		mockACS := pluginReadyMock(t, th)
		mockACS.On("GetPluginAccessControlCapabilities", mock.Anything).Return(withConditions)
		valueErr := model.NewAppError("ValidateExpressionValuesForCaller", "app.pap.save_policy.forbidden", nil, "", http.StatusForbidden)
		mockACS.On("ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything).Return(valueErr).Once()

		_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, validPluginPolicy(model.NewId()))
		require.Equal(t, valueErr, appErr)
		mockACS.AssertExpectations(t)
	})
}

// With value masking off the caller skips masking for a reason unrelated to
// the tier, so it must neither read the capabilities nor force the engine's
// user-ID-only restriction.
func TestPluginAccessControlAllTiersMaskingOffSave(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PluginAccessControlAllTiers = true
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)
	originalACS := th.App.Srv().ch.AccessControl
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })

	mockACS := pluginReadyMock(t, th)
	mockACS.On("PluginSavePolicy", mock.Anything, mock.Anything, false).Return(&model.AccessControlPolicy{}, nil).Once()

	_, appErr := th.App.SavePluginAccessControlPolicy(th.Context, testAgentsPluginID, th.SystemAdminUser.Id, validPluginPolicy(model.NewId()))
	require.Nil(t, appErr)
	mockACS.AssertNotCalled(t, "GetPluginAccessControlCapabilities", mock.Anything)
	mockACS.AssertNotCalled(t, "ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything)
	mockACS.AssertExpectations(t)
}
