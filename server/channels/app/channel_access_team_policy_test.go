// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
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
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(func(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
			_, _, role, err := h.th.App.GetSubjectTeamRole(rctx, req.Subject.ID, req.Resource.ID)
			if err != nil {
				return model.AccessDecision{}, model.NewAppError("AccessEvaluation", "team_role", nil, "", http.StatusInternalServerError).Wrap(err)
			}
			return model.AccessDecision{Decision: slices.Contains(allowRoles, role)}, nil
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
