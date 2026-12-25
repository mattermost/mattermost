// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	eMocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/require"
)

// setupTeamPolicyTest is setupChannelReadAccessTest with TeamPermissionPolicies set as
// given. Flags have to come from SetupConfig: UpdateConfig drops FeatureFlags writes.
func setupTeamPolicyTest(t *testing.T, teamPolicies bool) *channelReadAccessHarness {
	t.Helper()

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
		cfg.FeatureFlags.TeamPermissionPolicies = teamPolicies
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
	require.Equal(t, teamPolicies, th.App.Config().FeatureFlags.IsTeamPermissionPoliciesEnabled())

	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
	require.Nil(t, appErr)

	return &channelReadAccessHarness{
		th:   th,
		rctx: WithChannelAccessMemo(th.Context.WithSession(session)),
	}
}

// teamPolicyDeclares makes the team's own policy govern exactly the given actions.
func teamPolicyDeclares(mockACS *eMocks.AccessControlServiceInterface, teamID string, actions ...string) {
	mockACS.On("ResourcePolicyGovernsAction", mock.Anything, teamID, mock.Anything).
		Return(func(_ request.CTX, _ string, action string) bool {
			return slices.Contains(actions, action)
		}, nil)
}

// channelGateFor runs the enforcing gate for one channel-access action.
func channelGateFor(h *channelReadAccessHarness, action, userID string, channel *model.Channel) bool {
	switch action {
	case model.AccessControlPolicyActionChannelReadAccess:
		return h.th.App.EnforceChannelReadAccess(h.rctx, userID, channel)
	case model.AccessControlPolicyActionChannelWriteAccess:
		return h.th.App.EnforceChannelWriteAccess(h.rctx, userID, channel)
	case model.AccessControlPolicyActionChannelManagementAccess:
		return h.th.App.EnforceChannelManagementAccess(h.rctx, userID, channel)
	}
	panic("not a channel-access action: " + action)
}

// teamLaneEngine stands in for the enterprise engine's team lane: like the real one, it
// looks the subject's team role up through App.GetSubjectTeamRole, allows the roles
// given, and denies on a lookup error and on any other role (governed-deny).
func teamLaneEngine(h *channelReadAccessHarness, mockACS *eMocks.AccessControlServiceInterface, allowRoles ...string) {
	teamLaneEngineFunc(h, mockACS, func(_, role, _ string) bool { return slices.Contains(allowRoles, role) })
}

// teamLaneEngineFunc is teamLaneEngine with the rule outcome per user, role and action.
func teamLaneEngineFunc(h *channelReadAccessHarness, mockACS *eMocks.AccessControlServiceInterface, allow func(userID, role, action string) bool) {
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(func(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
			teamID, _, role, err := h.th.App.GetSubjectTeamRole(rctx, req.Subject.ID, req.Resource.ID)
			if err != nil {
				return model.AccessDecision{}, model.NewAppError("AccessEvaluation", "team_role", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			if teamID == "" {
				// DMs and GMs: the team lane abstains.
				return model.AccessDecision{Decision: true}, nil
			}
			return model.AccessDecision{Decision: allow(req.Subject.ID, role, req.Action)}, nil
		})
}

// countingTeamRolesStore counts GetTeamMemberRoles calls that reach it.
type countingTeamRolesStore struct {
	store.Store
	team *countingTeamStore
}

func (s *countingTeamRolesStore) Team() store.TeamStore { return s.team }

type countingTeamStore struct {
	store.TeamStore
	calls   atomic.Int32
	teamIDs [][]string
}

func (s *countingTeamStore) GetTeamMemberRoles(rctx request.CTX, userID string, teamIDs []string, allowFromCache bool) (map[string]store.TeamMemberRoles, error) {
	s.calls.Add(1)
	s.teamIDs = append(s.teamIDs, slices.Clone(teamIDs))
	return s.TeamStore.GetTeamMemberRoles(rctx, userID, teamIDs, allowFromCache)
}

func countTeamRoleQueries(t *testing.T, th *TestHelper) *countingTeamStore {
	t.Helper()
	original := th.App.Srv().Store()
	counter := &countingTeamStore{TeamStore: original.Team()}
	th.App.Srv().SetStore(&countingTeamRolesStore{Store: original, team: counter})
	t.Cleanup(func() { th.App.Srv().SetStore(original) })
	return counter
}

var channelAccessActions = []string{
	model.AccessControlPolicyActionChannelReadAccess,
	model.AccessControlPolicyActionChannelWriteAccess,
	model.AccessControlPolicyActionChannelManagementAccess,
}

func TestTeamPolicyGovernance(t *testing.T) {
	// Each gate asks the engine exactly when some scope governs its action. The engine
	// denies everything here, so "asked" shows as a refusal.
	for _, action := range channelAccessActions {
		for _, scope := range []string{"none", "system", "team", "channel"} {
			t.Run(action+" governed by "+scope, func(t *testing.T) {
				h := setupTeamPolicyTest(t, true)
				mockACS := h.mockACS(t)
				mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).
					Return(func(_ request.CTX, a string) bool { return scope == "system" && a == action }, nil)

				channel := h.th.BasicChannel.DeepCopy()
				channel.PolicyEnforced = true
				if scope == "channel" {
					channelPolicyDeclares(mockACS, channel.Id, action)
				} else {
					channelPolicyDeclares(mockACS, channel.Id)
				}
				if scope == "team" {
					teamPolicyDeclares(mockACS, channel.TeamId, action)
				} else {
					teamPolicyDeclares(mockACS, channel.TeamId)
				}
				decides(mockACS, false)

				governed := scope != "none"
				require.Equal(t, !governed, channelGateFor(h, action, h.th.BasicUser.Id, channel))
				if governed {
					mockACS.AssertCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
				} else {
					mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
				}
				mockACS.AssertCalled(t, "ResourcePolicyGovernsAction", mock.Anything, channel.TeamId, action)
			})
		}
	}

	t.Run("a team policy with only a membership rule governs no channel action", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		// The engine answers per action, and a membership rule declares none of them.
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionMembership)
		decides(mockACS, false)

		for _, action := range channelAccessActions {
			require.True(t, channelGateFor(h, action, h.th.BasicUser.Id, h.th.BasicChannel), action)
		}
		mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
	})

	t.Run("a failed team governance check evaluates the action", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		mockACS.On("ResourcePolicyGovernsAction", mock.Anything, h.th.BasicTeam.Id, mock.Anything).
			Return(false, model.NewAppError("ResourcePolicyGovernsAction", "boom", nil, "", http.StatusInternalServerError))
		decides(mockACS, false)

		require.False(t, h.th.App.EnforceChannelWriteAccess(h.rctx, h.th.BasicUser.Id, h.th.BasicChannel))
	})

	t.Run("DMs and GMs never ask the team lane", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)

		dm := h.th.CreateDmChannel(t, h.th.BasicUser2)
		for _, action := range channelAccessActions {
			require.True(t, channelGateFor(h, action, h.th.BasicUser.Id, dm), action)
		}
		mockACS.AssertNotCalled(t, "ResourcePolicyGovernsAction", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("with the flag off the team lane is never asked", func(t *testing.T) {
		h := setupTeamPolicyTest(t, false)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, channelAccessActions...)
		decides(mockACS, false)

		for _, action := range channelAccessActions {
			require.True(t, channelGateFor(h, action, h.th.BasicUser.Id, h.th.BasicChannel), action)
		}
		mockACS.AssertNumberOfCalls(t, "ResourcePolicyGovernsAction", 0)
		mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
	})
}

func TestTeamPolicyBatchPrefetch(t *testing.T) {
	t.Run("a channel page makes one team-role query for every governed team", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		otherTeam := h.th.CreateTeam(t)
		channels := []*model.Channel{
			h.th.BasicChannel,
			h.th.CreateChannel(t, h.th.BasicTeam),
			h.th.CreatePrivateChannel(t, h.th.BasicTeam),
			h.th.CreateChannel(t, otherTeam),
			h.th.CreateChannel(t, otherTeam),
		}

		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelReadAccess)
		teamPolicyDeclares(mockACS, otherTeam.Id, model.AccessControlPolicyActionChannelReadAccess)
		teamLaneEngine(h, mockACS, model.TeamUserRoleId, model.TeamAdminRoleId)
		counter := countTeamRoleQueries(t, h.th)

		allowed := h.th.App.FilterChannelsByReadAccess(h.rctx, h.th.BasicUser.Id, channels)

		require.Len(t, allowed, 3, "BasicUser is a member of BasicTeam only")
		for _, channel := range allowed {
			require.Equal(t, h.th.BasicTeam.Id, channel.TeamId)
		}
		require.EqualValues(t, 1, counter.calls.Load(), "one query for the page, not one per channel")
		require.ElementsMatch(t, []string{h.th.BasicTeam.Id, otherTeam.Id}, counter.teamIDs[0])

		memo := getChannelAccessMemo(h.rctx)
		role, ok := memo.getTeamRole(teamRoleKey{userID: h.th.BasicUser.Id, teamID: h.th.BasicTeam.Id})
		require.True(t, ok)
		require.Equal(t, model.TeamUserRoleId, role)
		role, ok = memo.getTeamRole(teamRoleKey{userID: h.th.BasicUser.Id, teamID: otherTeam.Id})
		require.True(t, ok, "a team the user is not in is a fetched answer, not a gap")
		require.Empty(t, role)
	})

	t.Run("teams that govern nothing are not queried", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelWriteAccess)
		counter := countTeamRoleQueries(t, h.th)

		h.th.App.PrepareChannelReadAccess(h.rctx, h.th.BasicUser.Id, []*model.Channel{h.th.BasicChannel, h.th.CreateChannel(t, h.th.BasicTeam)})

		require.Zero(t, counter.calls.Load())
	})

	t.Run("by IDs prefetches the same way", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelReadAccess)
		teamLaneEngine(h, mockACS, model.TeamUserRoleId)
		counter := countTeamRoleQueries(t, h.th)

		allowed := h.th.App.FilterChannelIDsByReadAccess(h.rctx, h.th.BasicUser.Id, []string{h.th.BasicChannel.Id, h.th.CreateChannel(t, h.th.BasicTeam).Id})

		require.Len(t, allowed, 2)
		require.EqualValues(t, 1, counter.calls.Load())
	})

	t.Run("a WebSocket fan-out to recipients with cached team roles reads no team member row", func(t *testing.T) {
		h := setupTeamPolicyTest(t, true)
		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelReadAccess)
		teamLaneEngine(h, mockACS, model.TeamUserRoleId)

		recipients := []string{h.th.BasicUser.Id, h.th.BasicUser2.Id}
		// Each recipient is evaluated in a context of its own, with no request memo, as
		// channelReadAccessBroadcastHook does.
		recipientCtx := func(userID string) request.CTX {
			return request.EmptyContext(h.th.App.Log()).WithSession(&model.Session{Id: model.NewId(), UserId: userID})
		}
		for _, userID := range recipients {
			require.True(t, h.th.App.HasChannelReadAccessByID(recipientCtx(userID), userID, h.th.BasicChannel.Id))
		}

		// Promote both recipients behind the cache's back. A fan-out that read the member
		// row would now see team_admin and be refused by the engine stand-in.
		res, err := h.th.SQLStore.GetMaster().Exec(
			"UPDATE TeamMembers SET SchemeAdmin = true WHERE TeamId = $1 AND UserId IN ($2, $3)",
			h.th.BasicTeam.Id, recipients[0], recipients[1])
		require.NoError(t, err)
		promoted, err := res.RowsAffected()
		require.NoError(t, err)
		require.EqualValues(t, 2, promoted)
		t.Cleanup(func() {
			_, _ = h.th.SQLStore.GetMaster().Exec(
				"UPDATE TeamMembers SET SchemeAdmin = false WHERE TeamId = $1 AND UserId IN ($2, $3)",
				h.th.BasicTeam.Id, recipients[0], recipients[1])
		})

		for _, userID := range recipients {
			require.True(t, h.th.App.HasChannelReadAccessByID(recipientCtx(userID), userID, h.th.BasicChannel.Id),
				"the team role must come from the store cache, not the database")
		}
	})
}

// teamPolicyRules are a team's membership rule and one permission rule, the shape the
// Team Settings tab saves.
func teamPolicyRules(permissionExpression string) []model.AccessControlPolicyRule {
	return []model.AccessControlPolicyRule{
		{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
		{
			Name:       "Channel posting",
			Role:       model.TeamUserRoleId,
			Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
			Expression: permissionExpression,
		},
	}
}

// publishedPermissionPolicyUpdates returns every permission_policy_updated event the
// server published since cluster was installed.
func publishedPermissionPolicyUpdates(t *testing.T, cluster *testlib.FakeClusterInterface) []*model.WebSocketEvent {
	t.Helper()
	var published []*model.WebSocketEvent
	for _, msg := range cluster.SelectMessages(func(msg *model.ClusterMessage) bool {
		return msg.Event == model.ClusterEventPublish
	}) {
		event, err := model.WebSocketEventFromJSON(bytes.NewReader(msg.Data))
		require.NoError(t, err)
		if event.EventType() == model.WebsocketEventPermissionPolicyUpdated {
			published = append(published, event)
		}
	}
	return published
}

func TestTeamPolicyWebSocketEvent(t *testing.T) {
	setup := func(t *testing.T) (*TestHelper, *eMocks.AccessControlServiceInterface, *testlib.FakeClusterInterface) {
		t.Helper()
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.TeamPermissionPolicies = true
			cfg.FeatureFlags.AttributeValueMasking = false
		}).InitBasic(t)

		mockACS := &eMocks.AccessControlServiceInterface{}
		th.App.Srv().ch.AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })
		// The service stands in for the store write, so the stored row is the previous
		// version for the next save.
		mockACS.On("SavePolicy", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
				saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, policy)
				if err != nil {
					return nil, model.NewAppError("SavePolicy", "save", nil, "", http.StatusInternalServerError).Wrap(err)
				}
				return saved, nil
			})
		mockACS.On("GetPolicy", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError) {
				policy, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
				if err != nil {
					return nil, model.NewAppError("GetPolicy", "get", nil, "", http.StatusNotFound).Wrap(err)
				}
				return policy, nil
			})
		mockACS.On("DeletePolicy", mock.Anything, mock.Anything).
			Return(func(rctx request.CTX, id string) *model.AppError {
				if err := th.App.Srv().Store().AccessControlPolicy().Delete(rctx, id); err != nil {
					return model.NewAppError("DeletePolicy", "delete", nil, "", http.StatusInternalServerError).Wrap(err)
				}
				return nil
			})
		mockACS.On("GetPolicyActions", mock.Anything, mock.Anything).Return([]string{}, nil).Maybe()

		cluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(cluster)
		return th, mockACS, cluster
	}

	savePolicy := func(t *testing.T, th *TestHelper, rules []model.AccessControlPolicyRule) {
		t.Helper()
		_, appErr := th.App.CreateOrUpdateAccessControlPolicy(th.Context, &model.AccessControlPolicy{
			ID:       th.BasicTeam.Id,
			Name:     th.BasicTeam.DisplayName,
			Type:     model.AccessControlPolicyTypeTeam,
			Revision: 1,
			Rules:    rules,
		})
		require.Nil(t, appErr)
	}

	t.Run("saving permission rules notifies that team only", func(t *testing.T) {
		th, _, cluster := setup(t)
		savePolicy(t, th, teamPolicyRules(`user.attributes.Clearance == "Secret"`))

		events := publishedPermissionPolicyUpdates(t, cluster)
		require.Len(t, events, 1)
		require.Equal(t, th.BasicTeam.Id, events[0].GetBroadcast().TeamId)
		require.Empty(t, events[0].GetBroadcast().ChannelId)
		require.Empty(t, events[0].GetBroadcast().UserId)
		require.Equal(t, th.BasicTeam.Id, events[0].GetData()["team_id"])
		require.Equal(t, []any{model.AccessControlPolicyActionChannelWriteAccess}, events[0].GetData()["actions"])
	})

	t.Run("changing a permission rule's expression notifies the team", func(t *testing.T) {
		th, _, _ := setup(t)
		savePolicy(t, th, teamPolicyRules(`user.attributes.Clearance == "Secret"`))
		cluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(cluster)

		savePolicy(t, th, teamPolicyRules(`user.attributes.Clearance == "Public"`))
		require.Len(t, publishedPermissionPolicyUpdates(t, cluster), 1)
	})

	t.Run("saving only the membership rule notifies no one", func(t *testing.T) {
		th, _, cluster := setup(t)
		savePolicy(t, th, []model.AccessControlPolicyRule{
			{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
		})
		require.Empty(t, publishedPermissionPolicyUpdates(t, cluster))

		rules := teamPolicyRules(`user.attributes.Clearance == "Secret"`)
		savePolicy(t, th, rules)
		cluster = &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(cluster)
		rules[0].Expression = "false"
		savePolicy(t, th, rules)
		require.Empty(t, publishedPermissionPolicyUpdates(t, cluster), "a membership edit beside unchanged permission rules is no permission change")
	})

	t.Run("deleting a team policy with permission rules notifies the team", func(t *testing.T) {
		th, _, _ := setup(t)
		savePolicy(t, th, teamPolicyRules(`user.attributes.Clearance == "Secret"`))
		cluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(cluster)

		require.Nil(t, th.App.DeleteAccessControlPolicy(th.Context, th.BasicTeam.Id))
		events := publishedPermissionPolicyUpdates(t, cluster)
		require.Len(t, events, 1)
		require.Equal(t, th.BasicTeam.Id, events[0].GetBroadcast().TeamId)
	})

	t.Run("a system policy save stays global", func(t *testing.T) {
		th, _, cluster := setup(t)
		_, appErr := th.App.CreateOrUpdateAccessControlPolicy(th.Context, &model.AccessControlPolicy{
			Name:     "System posting " + model.NewId(),
			Type:     model.AccessControlPolicyTypePermission,
			Revision: 1,
			Roles:    []string{model.SystemUserRoleId},
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
				Expression: "true",
			}},
		})
		require.Nil(t, appErr)

		events := publishedPermissionPolicyUpdates(t, cluster)
		require.Len(t, events, 1)
		require.Empty(t, events[0].GetBroadcast().TeamId)
		require.NotContains(t, events[0].GetData(), "team_id")
	})
}

// saveTeamPolicy stores a team policy row directly, as the enterprise SavePolicy would.
func saveTeamPolicy(t *testing.T, th *TestHelper, teamID string, rules []model.AccessControlPolicyRule) {
	t.Helper()
	version := model.AccessControlPolicyVersionV0_3
	if (&model.AccessControlPolicy{Rules: rules}).HasPermissionRuleAction() {
		version = model.AccessControlPolicyVersionV0_4
	}
	_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
		ID:       teamID,
		Name:     "team " + teamID,
		Type:     model.AccessControlPolicyTypeTeam,
		Revision: 1,
		Version:  version,
		Active:   true,
		Rules:    rules,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, teamID) })
}

func publishedChannelAccessUpdates(t *testing.T, cluster *testlib.FakeClusterInterface, channelID string) int {
	t.Helper()
	count := 0
	for _, msg := range cluster.SelectMessages(func(msg *model.ClusterMessage) bool {
		return msg.Event == model.ClusterEventPublish
	}) {
		event, err := model.WebSocketEventFromJSON(bytes.NewReader(msg.Data))
		require.NoError(t, err)
		if event.EventType() == model.WebsocketEventChannelAccessControlUpdated && event.GetBroadcast().ChannelId == channelID {
			count++
		}
	}
	return count
}

func TestTeamPolicyChannelMove(t *testing.T) {
	setup := func(t *testing.T) (*channelReadAccessHarness, *eMocks.AccessControlServiceInterface, *model.Team, *model.Channel) {
		t.Helper()
		h := setupTeamPolicyTest(t, true)
		ungoverned := h.th.CreateTeam(t)
		h.th.LinkUserToTeam(t, h.th.BasicUser, ungoverned)

		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelWriteAccess)
		teamPolicyDeclares(mockACS, ungoverned.Id)
		mockACS.On("GetPolicyActions", mock.Anything, mock.Anything).Return([]string{}, nil).Maybe()
		decides(mockACS, false)

		channel, appErr := h.th.App.CreateChannel(h.th.Context, &model.Channel{
			DisplayName: "moving",
			Name:        "moving-" + model.NewId(),
			Type:        model.ChannelTypePrivate,
			TeamId:      h.th.BasicTeam.Id,
			CreatorId:   h.th.BasicUser.Id,
		}, true)
		require.Nil(t, appErr)
		return h, mockACS, ungoverned, channel
	}

	t.Run("moving to an ungoverned team lifts the old team's rule on the next request", func(t *testing.T) {
		h, _, ungoverned, channel := setup(t)
		saveTeamPolicy(t, h.th, h.th.BasicTeam.Id, teamPolicyRules("false"))
		require.False(t, h.th.App.EnforceChannelWriteAccessByID(h.rctx, h.th.BasicUser.Id, channel.Id))

		cluster := &testlib.FakeClusterInterface{}
		h.th.Server.Platform().SetCluster(cluster)
		require.Nil(t, h.th.App.MoveChannel(h.th.Context, ungoverned, channel, h.th.BasicUser))

		next := WithChannelAccessMemo(h.th.Context.WithSession(h.rctx.Session()))
		require.True(t, h.th.App.EnforceChannelWriteAccessByID(next, h.th.BasicUser.Id, channel.Id))
		require.Equal(t, 1, publishedChannelAccessUpdates(t, cluster, channel.Id))
	})

	t.Run("moving between teams without permission rules publishes nothing", func(t *testing.T) {
		h, _, ungoverned, channel := setup(t)
		saveTeamPolicy(t, h.th, h.th.BasicTeam.Id, []model.AccessControlPolicyRule{
			{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
		})

		cluster := &testlib.FakeClusterInterface{}
		h.th.Server.Platform().SetCluster(cluster)
		require.Nil(t, h.th.App.MoveChannel(h.th.Context, ungoverned, channel, h.th.BasicUser))
		require.Zero(t, publishedChannelAccessUpdates(t, cluster, channel.Id))
	})

	t.Run("moving into a team with permission rules publishes the update", func(t *testing.T) {
		h, _, ungoverned, channel := setup(t)
		saveTeamPolicy(t, h.th, ungoverned.Id, teamPolicyRules("false"))

		cluster := &testlib.FakeClusterInterface{}
		h.th.Server.Platform().SetCluster(cluster)
		require.Nil(t, h.th.App.MoveChannel(h.th.Context, ungoverned, channel, h.th.BasicUser))
		require.Equal(t, 1, publishedChannelAccessUpdates(t, cluster, channel.Id))
	})
}

var teamPermissionActions = []string{
	model.AccessControlPolicyActionChannelReadAccess,
	model.AccessControlPolicyActionChannelWriteAccess,
	model.AccessControlPolicyActionChannelManagementAccess,
	model.AccessControlPolicyActionUploadFileAttachment,
	model.AccessControlPolicyActionDownloadFileAttachment,
	model.AccessControlPolicyActionCreateBurnOnReadPost,
}

// enforces runs the call that enforces action for userID in channel: the channel gates for
// the channel actions, HasPermissionToChannelAction for the rest.
func enforces(h *channelReadAccessHarness, rctx request.CTX, action string, user *model.User, channel *model.Channel) bool {
	if slices.Contains(channelAccessActions, action) {
		switch action {
		case model.AccessControlPolicyActionChannelReadAccess:
			return h.th.App.EnforceChannelReadAccess(rctx, user.Id, channel)
		case model.AccessControlPolicyActionChannelWriteAccess:
			return h.th.App.EnforceChannelWriteAccess(rctx, user.Id, channel)
		default:
			return h.th.App.EnforceChannelManagementAccess(rctx, user.Id, channel)
		}
	}
	return h.th.App.HasPermissionToChannelAction(rctx, user.Id, user.Roles, channel.Id, action)
}

func sessionCtx(t *testing.T, th *TestHelper, user *model.User) request.CTX {
	t.Helper()
	session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: user.Id, Roles: user.Roles, Props: model.StringMap{}})
	require.Nil(t, appErr)
	return WithChannelAccessMemo(th.Context.WithSession(session))
}

func TestTeamPolicyEnforcement(t *testing.T) {
	// "Members: Clearance is Secret" and "Team administrators: true", Channel Write Access,
	// with secret as the only member holding Secret. extraActions adds governed actions;
	// testify answers with the first matching expectation, so they can't be declared later.
	setup := func(t *testing.T, extraActions ...string) (*channelReadAccessHarness, *eMocks.AccessControlServiceInterface, *model.User) {
		t.Helper()
		h := setupTeamPolicyTest(t, true)
		secret := h.th.CreateUser(t)
		h.th.LinkUserToTeam(t, secret, h.th.BasicTeam)
		h.th.AddUserToChannel(t, secret, h.th.BasicChannel)

		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, append([]string{
			model.AccessControlPolicyActionChannelWriteAccess, model.AccessControlPolicyActionDownloadFileAttachment,
		}, extraActions...)...)
		teamLaneEngineFunc(h, mockACS, func(userID, role, _ string) bool {
			return role == model.TeamAdminRoleId || (role == model.TeamUserRoleId && userID == secret.Id)
		})
		return h, mockACS, secret
	}

	t.Run("a team-only write rule refuses a non-matching member's post", func(t *testing.T) {
		h, _, secret := setup(t)
		post := model.PermissionCreatePost

		allowed, _ := h.th.App.SessionHasPermissionToChannel(h.rctx, *h.rctx.Session(), h.th.BasicChannel.Id, post)
		require.False(t, allowed)
		channelID, action := ChannelAccessEnforcementDenial(h.rctx)
		require.Equal(t, h.th.BasicChannel.Id, channelID, "the denial is recorded, which the API answers with 403")
		require.Equal(t, model.AccessControlPolicyActionChannelWriteAccess, action)

		secretCtx := sessionCtx(t, h.th, secret)
		allowed, _ = h.th.App.SessionHasPermissionToChannel(secretCtx, *secretCtx.Session(), h.th.BasicChannel.Id, post)
		require.True(t, allowed, "a matching member may post")

		teamAdmin := h.th.CreateUser(t)
		h.th.LinkUserToTeam(t, teamAdmin, h.th.BasicTeam)
		h.th.AddUserToChannel(t, teamAdmin, h.th.BasicChannel)
		_, appErr := h.th.App.UpdateTeamMemberSchemeRoles(h.th.Context, h.th.BasicTeam.Id, teamAdmin.Id, false, true, true)
		require.Nil(t, appErr)
		adminCtx := sessionCtx(t, h.th, teamAdmin)
		allowed, _ = h.th.App.SessionHasPermissionToChannel(adminCtx, *adminCtx.Session(), h.th.BasicChannel.Id, post)
		require.True(t, allowed, "the team admin's true rule allows posting")
	})

	t.Run("every channel type in the team is covered, DMs and GMs are not", func(t *testing.T) {
		h, mockACS, _ := setup(t)
		townSquare, appErr := h.th.App.GetChannelByName(h.th.Context, model.DefaultChannelName, h.th.BasicTeam.Id, false)
		require.Nil(t, appErr)
		groupConstrained := h.th.CreatePrivateChannel(t, h.th.BasicTeam)
		groupConstrained.GroupConstrained = model.NewPointer(true)
		shared := h.th.CreateChannel(t, h.th.BasicTeam)
		shared.Shared = model.NewPointer(true)

		for name, channel := range map[string]*model.Channel{
			"town square":       townSquare,
			"private":           h.th.CreatePrivateChannel(t, h.th.BasicTeam),
			"group-constrained": groupConstrained,
			"shared":            shared,
		} {
			require.False(t, h.th.App.EnforceChannelWriteAccess(h.rctx, h.th.BasicUser.Id, channel), name)
		}

		dm := h.th.CreateDmChannel(t, h.th.BasicUser2)
		gm := h.th.CreateGroupChannel(t, h.th.BasicUser2, h.th.CreateUser(t))
		require.True(t, h.th.App.EnforceChannelWriteAccess(h.rctx, h.th.BasicUser.Id, dm))
		require.True(t, h.th.App.EnforceChannelWriteAccess(h.rctx, h.th.BasicUser.Id, gm))
		mockACS.AssertNotCalled(t, "ResourcePolicyGovernsAction", mock.Anything, "", mock.Anything)
	})

	t.Run("system admins are exempt from Manage Channel only", func(t *testing.T) {
		h, _, _ := setup(t, model.AccessControlPolicyActionChannelManagementAccess)
		require.False(t, h.th.App.EnforceChannelManagementAccess(h.rctx, h.th.BasicUser.Id, h.th.BasicChannel),
			"the team rule governs Manage Channel")
		admin := h.th.CreateUser(t)
		_, appErr := h.th.App.UpdateUserRoles(h.th.Context, admin.Id, model.SystemUserRoleId+" "+model.SystemAdminRoleId, false)
		require.Nil(t, appErr)
		admin, appErr = h.th.App.GetUser(h.th.Context, admin.Id)
		require.Nil(t, appErr)
		adminCtx := sessionCtx(t, h.th, admin)

		require.False(t, h.th.App.EnforceChannelWriteAccess(adminCtx, admin.Id, h.th.BasicChannel),
			"a system admin who isn't on the team has no team role and is denied a governed write")
		require.True(t, h.th.App.EnforceChannelManagementAccess(adminCtx, admin.Id, h.th.BasicChannel))
	})

	t.Run("a team rule denies a download through HasPermissionToChannelAction", func(t *testing.T) {
		h, _, secret := setup(t)
		require.False(t, h.th.App.HasPermissionToChannelAction(h.rctx, h.th.BasicUser.Id, h.th.BasicUser.Roles, h.th.BasicChannel.Id, model.AccessControlPolicyActionDownloadFileAttachment))
		secretCtx := sessionCtx(t, h.th, secret)
		require.True(t, h.th.App.HasPermissionToChannelAction(secretCtx, secret.Id, secret.Roles, h.th.BasicChannel.Id, model.AccessControlPolicyActionDownloadFileAttachment))
	})
}

func TestTeamPolicyReadSurfaces(t *testing.T) {
	// BasicTeam has a read rule BasicUser (a team_user) fails; otherTeam has none.
	setup := func(t *testing.T) (*channelReadAccessHarness, *model.Channel, *model.Channel) {
		t.Helper()
		h := setupTeamPolicyTest(t, true)
		h.th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})
		otherTeam := h.th.CreateTeam(t)
		h.th.LinkUserToTeam(t, h.th.BasicUser, otherTeam)
		allowedChannel := h.th.CreateChannel(t, otherTeam)

		mockACS := h.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
		teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, model.AccessControlPolicyActionChannelReadAccess)
		teamPolicyDeclares(mockACS, otherTeam.Id)
		teamLaneEngine(h, mockACS, model.TeamAdminRoleId)
		return h, h.th.BasicChannel, allowedChannel
	}

	t.Run("search", func(t *testing.T) {
		h, denied, allowed := setup(t)
		const term = "needleteam"
		deniedPost := h.th.CreatePost(t, denied, func(p *model.Post) { p.Message = term })
		allowedPost := h.th.CreatePost(t, allowed, func(p *model.Post) { p.Message = term })

		for _, teamID := range []string{denied.TeamId, allowed.TeamId} {
			results, _, appErr := h.th.App.SearchPostsForUser(h.rctx, term, h.th.BasicUser.Id, teamID, false, false, 0, 0, 20)
			require.Nil(t, appErr)
			require.NotContains(t, results.Order, deniedPost.Id)
			if teamID == allowed.TeamId {
				require.Contains(t, results.Order, allowedPost.Id)
			}
		}
	})

	t.Run("saved posts", func(t *testing.T) {
		h, denied, allowed := setup(t)
		deniedPost := h.th.CreatePost(t, denied)
		allowedPost := h.th.CreatePost(t, allowed)
		for _, post := range []*model.Post{deniedPost, allowedPost} {
			require.Nil(t, h.th.App.UpdatePreferences(h.rctx, h.th.BasicUser.Id, model.Preferences{{
				UserId: h.th.BasicUser.Id, Category: model.PreferenceCategoryFlaggedPost, Name: post.Id, Value: "true",
			}}))
		}

		saved, appErr := h.th.App.GetFlaggedPosts(h.rctx, h.th.BasicUser.Id, 0, 20)
		require.Nil(t, appErr)
		require.Contains(t, saved.Order, allowedPost.Id)
		require.NotContains(t, saved.Order, deniedPost.Id)
	})

	t.Run("permalinks", func(t *testing.T) {
		// The permalink handler checks read_channel_content on the post's channel, which
		// folds in channel_read_access.
		h, denied, allowed := setup(t)
		read := model.PermissionReadChannelContent
		allowedRead, _ := h.th.App.SessionHasPermissionToChannel(h.rctx, *h.rctx.Session(), denied.Id, read)
		require.False(t, allowedRead)
		allowedRead, _ = h.th.App.SessionHasPermissionToChannel(h.rctx, *h.rctx.Session(), allowed.Id, read)
		require.True(t, allowedRead)
	})

	t.Run("thread list", func(t *testing.T) {
		h, denied, _ := setup(t)
		root := h.th.CreatePost(t, denied)
		_, _, appErr := h.th.App.CreatePostAsUser(h.th.Context, &model.Post{
			UserId: h.th.BasicUser.Id, ChannelId: denied.Id, RootId: root.Id, Message: "reply",
		}, "", false)
		require.Nil(t, appErr)

		threads, appErr := h.th.App.GetThreadsForUser(h.rctx, h.th.BasicUser.Id, denied.TeamId, model.GetUserThreadsOpts{})
		require.Nil(t, appErr)
		for _, thread := range threads.Threads {
			require.NotEqual(t, root.Id, thread.PostId, "a thread in a read-denied channel must not be listed")
		}
	})

	t.Run("unread counts", func(t *testing.T) {
		h, denied, _ := setup(t)
		h.th.CreatePost(t, denied)
		unreads, appErr := h.th.App.GetTeamsUnreadForUser(h.rctx, "", h.th.BasicUser.Id, false)
		require.Nil(t, appErr)
		for _, unread := range unreads {
			if unread.TeamId == denied.TeamId {
				// Every channel of the team is read-denied, so none adds to the counts.
				require.Zero(t, unread.MsgCount, "denied channels must not count as unread")
				require.Zero(t, unread.MentionCount)
			}
		}
	})

	t.Run("WebSocket per-recipient delivery", func(t *testing.T) {
		h, denied, allowed := setup(t)
		for channel, want := range map[*model.Channel]bool{denied: true, allowed: false} {
			message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", channel.Id, "", nil, "")
			h.th.App.SetupBroadcastHookForChannelReadAccess(channel.Id, message)
			require.Equal(t, want, slices.Contains(message.GetBroadcast().BroadcastHooks, broadcastChannelReadAccess),
				"the per-recipient hook is attached only where a team read rule governs")
		}
		recipient := request.EmptyContext(h.th.App.Log()).WithSession(&model.Session{Id: model.NewId(), UserId: h.th.BasicUser.Id})
		require.False(t, h.th.App.HasChannelReadAccessByID(recipient, h.th.BasicUser.Id, denied.Id))
		require.True(t, h.th.App.HasChannelReadAccessByID(recipient, h.th.BasicUser.Id, allowed.Id))
	})

	t.Run("push notifications are id-loaded", func(t *testing.T) {
		h, denied, _ := setup(t)
		h.th.AddUserToChannel(t, h.th.BasicUser2, denied)
		post := h.th.CreatePost(t, denied, func(p *model.Post) { p.Message = "classified body" })
		msg, appErr := h.th.App.BuildPushNotificationMessage(h.th.Context, model.FullNotification, post, h.th.BasicUser2,
			denied, denied.Name, h.th.BasicUser.Username, true, false, "")
		require.Nil(t, appErr)
		require.NotEmpty(t, msg.PostId)
		require.NotContains(t, msg.Message, post.Message)
	})
}

func TestTeamPolicyRenderMatchesEnforcement(t *testing.T) {
	for _, member := range []bool{true, false} {
		t.Run(fmt.Sprintf("team member %t", member), func(t *testing.T) {
			h := setupTeamPolicyTest(t, true)
			user := h.th.BasicUser
			if !member {
				user = h.th.CreateUser(t)
			}
			rctx := sessionCtx(t, h.th, user)

			mockACS := h.mockACS(t)
			mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
			teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, teamPermissionActions...)
			// Upload, download and read pass for members; the rest are denied to everyone.
			teamLaneEngineFunc(h, mockACS, func(_, role, action string) bool {
				return role == model.TeamUserRoleId && (action == model.AccessControlPolicyActionUploadFileAttachment ||
					action == model.AccessControlPolicyActionDownloadFileAttachment ||
					action == model.AccessControlPolicyActionChannelReadAccess)
			})

			resp, appErr := h.th.App.SearchAllowedActionsForCurrentUser(rctx, model.ActionSearchRequest{
				Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: h.th.BasicChannel.Id},
				Actions:  teamPermissionActions,
			})
			require.Nil(t, appErr)
			for _, action := range teamPermissionActions {
				decision, ok := resp.Decisions[action]
				require.True(t, ok, action)
				require.Equal(t, enforces(h, sessionCtx(t, h.th, user), action, user, h.th.BasicChannel), decision.Allowed, action)
			}
		})
	}
}

func TestTeamPolicyIsolation(t *testing.T) {
	h := setupTeamPolicyTest(t, true)
	otherTeam := h.th.CreateTeam(t)
	h.th.LinkUserToTeam(t, h.th.BasicUser, otherTeam)
	otherChannel := h.th.CreateChannel(t, otherTeam)

	mockACS := h.mockACS(t)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
	teamPolicyDeclares(mockACS, h.th.BasicTeam.Id, channelAccessActions...)
	teamPolicyDeclares(mockACS, otherTeam.Id)
	decides(mockACS, false)

	for _, action := range channelAccessActions {
		require.False(t, channelGateFor(h, action, h.th.BasicUser.Id, h.th.BasicChannel), "team A: %s", action)
		require.True(t, channelGateFor(h, action, h.th.BasicUser.Id, otherChannel), "team B: %s", action)
	}
	mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
		return req.Resource.ID == otherChannel.Id
	}))
}

func TestTeamPolicyClusterInvalidation(t *testing.T) {
	// A save clears the render-ETag epoch cache through doClearCacheCluster, which every peer
	// applies too; the policy service drops its compiled copy of the team row itself
	// (inv_policy_cache, enterprise).
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.TeamPermissionPolicies = true
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
	mockACS := &eMocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })
	mockACS.On("SavePolicy", mock.Anything, mock.Anything).
		Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
			saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, policy)
			if err != nil {
				return nil, model.NewAppError("SavePolicy", "save", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			return saved, nil
		})
	mockACS.On("GetPolicyActions", mock.Anything, mock.Anything).Return([]string{}, nil).Maybe()
	t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, th.BasicTeam.Id) })

	// A peer's cached epoch for a channel of the team, from before the save.
	before, err := th.App.Srv().Store().AccessControlPolicy().GetEtagEpoch(th.Context, th.BasicChannel.Id, th.BasicTeam.Id)
	require.NoError(t, err)

	_, appErr := th.App.CreateOrUpdateAccessControlPolicy(th.Context, &model.AccessControlPolicy{
		ID: th.BasicTeam.Id, Name: "team", Type: model.AccessControlPolicyTypeTeam, Revision: 1,
		Rules: teamPolicyRules("true"),
	})
	require.Nil(t, appErr)

	after, err := th.App.Srv().Store().AccessControlPolicy().GetEtagEpoch(th.Context, th.BasicChannel.Id, th.BasicTeam.Id)
	require.NoError(t, err)
	require.NotEqual(t, before, after, "the cached epoch from before the save must be gone")
}

// benchACS is a minimal policy service for benchmarks: testify mocks would dominate the
// timings. The team lane is run as the engine runs it, through GetSubjectTeamRole.
type benchACS struct {
	einterfaces.AccessControlServiceInterface
	app         *App
	teamID      string
	teamGoverns bool
}

func (s *benchACS) ActionHasPermissionPolicy(request.CTX, string) (bool, *model.AppError) {
	return false, nil
}

func (s *benchACS) ResourcePolicyGovernsAction(_ request.CTX, resourceID, _ string) (bool, *model.AppError) {
	return s.teamGoverns && resourceID == s.teamID, nil
}

func (s *benchACS) AccessEvaluation(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
	_, _, role, err := s.app.GetSubjectTeamRole(rctx, req.Subject.ID, req.Resource.ID)
	if err != nil {
		return model.AccessDecision{}, model.NewAppError("AccessEvaluation", "team_role", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return model.AccessDecision{Decision: role == model.TeamUserRoleId || role == model.TeamAdminRoleId}, nil
}

func setupTeamPolicyBench(b *testing.B, teamReadRule bool) *TestHelper {
	b.Helper()
	th := SetupConfig(b, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
		cfg.FeatureFlags.TeamPermissionPolicies = true
	}).InitBasic(b)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})
	original := th.App.Srv().ch.AccessControl
	th.App.Srv().ch.AccessControl = &benchACS{app: th.App, teamID: th.BasicTeam.Id, teamGoverns: teamReadRule}
	b.Cleanup(func() { th.App.Srv().ch.AccessControl = original })
	return th
}

func teamReadRuleVariants() []struct {
	name string
	rule bool
} {
	return []struct {
		name string
		rule bool
	}{{"without team read rule", false}, {"with team read rule", true}}
}

func BenchmarkEvaluateChannelAccessGovernedTeamPolicy(b *testing.B) {
	for _, v := range teamReadRuleVariants() {
		b.Run(v.name, func(b *testing.B) {
			th := setupTeamPolicyBench(b, v.rule)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				th.App.evaluateChannelAccessGoverned(th.Context, th.BasicChannel, model.AccessControlPolicyActionChannelReadAccess)
			}
		})
	}
}

// BenchmarkWebSocketFanOutTeamReadRule evaluates one channel event for every recipient of a
// busy channel, each in a context of its own as channelReadAccessBroadcastHook does.
func BenchmarkWebSocketFanOutTeamReadRule(b *testing.B) {
	const recipients = 30 // under the default MaxUsersPerTeam with InitBasic's users
	for _, v := range teamReadRuleVariants() {
		b.Run(v.name, func(b *testing.B) {
			th := setupTeamPolicyBench(b, v.rule)
			var sessions []*model.Session
			for range recipients {
				user := th.CreateUser(b)
				th.LinkUserToTeam(b, user, th.BasicTeam)
				th.AddUserToChannel(b, user, th.BasicChannel)
				sessions = append(sessions, &model.Session{Id: model.NewId(), UserId: user.Id})
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				message := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicChannel.Id, "", nil, "")
				th.App.SetupBroadcastHookForChannelReadAccess(th.BasicChannel.Id, message)
				for _, session := range sessions {
					rctx := request.EmptyContext(th.App.Log()).WithSession(session)
					if !th.App.HasChannelReadAccessByID(rctx, session.UserId, th.BasicChannel.Id) {
						b.Fatal("a team member must be allowed")
					}
				}
			}
		})
	}
}

// BenchmarkSearchPageFillTeamReadRule searches a team whose matches sit in many channels.
func BenchmarkSearchPageFillTeamReadRule(b *testing.B) {
	const channels = 20
	const term = "benchneedle"
	for _, v := range teamReadRuleVariants() {
		b.Run(v.name, func(b *testing.B) {
			th := setupTeamPolicyBench(b, v.rule)
			for range channels {
				th.CreatePost(b, th.CreateChannel(b, th.BasicTeam), func(p *model.Post) { p.Message = term })
			}
			session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
			if appErr != nil {
				b.Fatal(appErr)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				rctx := WithChannelAccessMemo(th.Context.WithSession(session))
				results, _, appErr := th.App.SearchPostsForUser(rctx, term, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, 0, 60)
				if appErr != nil || len(results.Order) != channels {
					b.Fatalf("search: %v, %d results", appErr, len(results.Order))
				}
			}
		})
	}
}
