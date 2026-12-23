// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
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
