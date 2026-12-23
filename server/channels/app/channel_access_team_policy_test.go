// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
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
