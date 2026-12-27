// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func saveParentPermissionTestPolicy(t *testing.T, th *TestHelper, policy *model.AccessControlPolicy) {
	t.Helper()
	_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, policy.ID))
	})
}

func systemPermissionTestPolicy(active bool) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:       model.NewId(),
		Type:     model.AccessControlPolicyTypePermission,
		Name:     "System upload rule",
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Active:   active,
		Roles:    []string{model.SystemUserRoleId},
		Rules: []model.AccessControlPolicyRule{{
			Expression: `user.attributes.Clearance == "Secret"`,
			Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
		}},
	}
}

func teamMembershipTestRule() model.AccessControlPolicyRule {
	return model.AccessControlPolicyRule{
		Actions:    []string{model.AccessControlPolicyActionMembership},
		Expression: "true",
	}
}

func teamPermissionTestPolicy(teamID string, active bool) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:       teamID,
		Type:     model.AccessControlPolicyTypeTeam,
		Version:  model.AccessControlPolicyVersionV0_4,
		Revision: 1,
		Active:   active,
		Rules: []model.AccessControlPolicyRule{
			teamMembershipTestRule(),
			{
				Name:       "Channel posting",
				Role:       model.TeamUserRoleId,
				Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
				Expression: `user.attributes.Clearance == "Secret"`,
			},
		},
	}
}

func teamMembershipOnlyTestPolicy(teamID string) *model.AccessControlPolicy {
	return &model.AccessControlPolicy{
		ID:       teamID,
		Type:     model.AccessControlPolicyTypeTeam,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Active:   true,
		Rules:    []model.AccessControlPolicyRule{teamMembershipTestRule()},
	}
}

func TestChannelHasParentPermissionPolicies(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("team permission policies on", func(t *testing.T) {
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.TeamPermissionPolicies = true
		}).InitBasic(t)
		require.True(t, th.App.Config().FeatureFlags.IsTeamPermissionPoliciesEnabled())

		channel := th.CreatePrivateChannel(t, th.BasicTeam)
		dm := th.CreateDmChannel(t, th.BasicUser2)
		gm := th.CreateGroupChannel(t, th.BasicUser2, th.CreateUser(t))

		check := func(t *testing.T, channelID string) bool {
			t.Helper()
			applies, err := th.App.ChannelHasParentPermissionPolicies(th.Context, channelID)
			require.NoError(t, err)
			return applies
		}

		t.Run("no policy", func(t *testing.T) {
			require.False(t, check(t, channel.Id))
		})

		t.Run("system permission policy only", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, systemPermissionTestPolicy(true))
			require.True(t, check(t, channel.Id))
		})

		t.Run("inactive system permission policy", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, systemPermissionTestPolicy(false))
			require.True(t, check(t, channel.Id))
		})

		t.Run("team permission rule", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, teamPermissionTestPolicy(th.BasicTeam.Id, true))
			require.True(t, check(t, channel.Id))
		})

		t.Run("inactive team policy with a permission rule", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, teamPermissionTestPolicy(th.BasicTeam.Id, false))
			require.True(t, check(t, channel.Id))
		})

		t.Run("team policy with only a membership rule", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, teamMembershipOnlyTestPolicy(th.BasicTeam.Id))
			require.False(t, check(t, channel.Id))
		})

		t.Run("only another team has permission rules", func(t *testing.T) {
			otherTeam := th.CreateTeam(t)
			saveParentPermissionTestPolicy(t, th, teamPermissionTestPolicy(otherTeam.Id, true))
			require.False(t, check(t, channel.Id))
		})

		t.Run("DM and GM are always false", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, systemPermissionTestPolicy(true))
			require.False(t, check(t, dm.Id))
			require.False(t, check(t, gm.Id))
		})

		t.Run("unknown channel returns an error", func(t *testing.T) {
			applies, err := th.App.ChannelHasParentPermissionPolicies(th.Context, model.NewId())
			require.Error(t, err)
			require.False(t, applies)
		})
	})

	t.Run("team permission policies off", func(t *testing.T) {
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.TeamPermissionPolicies = false
		}).InitBasic(t)
		require.False(t, th.App.Config().FeatureFlags.IsTeamPermissionPoliciesEnabled())

		channel := th.CreatePrivateChannel(t, th.BasicTeam)

		t.Run("team permission rules are ignored", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, teamPermissionTestPolicy(th.BasicTeam.Id, true))
			applies, err := th.App.ChannelHasParentPermissionPolicies(th.Context, channel.Id)
			require.NoError(t, err)
			require.False(t, applies)
		})

		t.Run("a system permission policy still counts", func(t *testing.T) {
			saveParentPermissionTestPolicy(t, th, systemPermissionTestPolicy(true))
			applies, err := th.App.ChannelHasParentPermissionPolicies(th.Context, channel.Id)
			require.NoError(t, err)
			require.True(t, applies)
		})
	})
}
