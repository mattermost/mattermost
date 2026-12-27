// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func saveParentPermissionPolicy(t *testing.T, th *TestHelper, policy *model.AccessControlPolicy) {
	t.Helper()
	_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, policy)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, policy.ID))
	})
}

func systemPermissionPolicyForNotice(active bool) *model.AccessControlPolicy {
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

func teamPolicyForNotice(teamID string, permissionAction string) *model.AccessControlPolicy {
	policy := &model.AccessControlPolicy{
		ID:       teamID,
		Type:     model.AccessControlPolicyTypeTeam,
		Version:  model.AccessControlPolicyVersionV0_3,
		Revision: 1,
		Active:   true,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionMembership},
			Expression: "true",
		}},
	}
	if permissionAction != "" {
		policy.Version = model.AccessControlPolicyVersionV0_4
		policy.Rules = append(policy.Rules, model.AccessControlPolicyRule{
			Name:       "Members rule",
			Role:       model.TeamUserRoleId,
			Actions:    []string{permissionAction},
			Expression: `user.attributes.Clearance == "Secret"`,
		})
	}
	return policy
}

func getParentPermissionPolicies(t *testing.T, client *model.Client4, channelID string) bool {
	t.Helper()
	result, resp, err := client.GetChannelParentPermissionPolicies(context.Background(), channelID)
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	require.NotNil(t, result)
	return result.Applies
}

func TestGetChannelParentPermissionPolicies(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("team permission policies on", func(t *testing.T) {
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.TeamPermissionPolicies = true
		}).InitBasic(t)

		channel := th.CreatePrivateChannel(t)
		th.MakeUserChannelAdmin(t, th.BasicUser, channel)
		th.AddUserToChannel(t, th.BasicUser2, channel)

		t.Run("no policy", func(t *testing.T) {
			require.False(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("system permission policy only", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, systemPermissionPolicyForNotice(true))
			require.True(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("inactive policy still counts", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, systemPermissionPolicyForNotice(false))
			require.True(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("team permission rules only", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, teamPolicyForNotice(th.BasicTeam.Id, model.AccessControlPolicyActionChannelWriteAccess))
			require.True(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("team policy with only a membership rule", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, teamPolicyForNotice(th.BasicTeam.Id, ""))
			require.False(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("only another team has permission rules", func(t *testing.T) {
			otherTeam := th.CreateTeam(t)
			saveParentPermissionPolicy(t, th, teamPolicyForNotice(otherTeam.Id, model.AccessControlPolicyActionChannelWriteAccess))
			require.False(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("DM and GM are always false", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, systemPermissionPolicyForNotice(true))

			dm := th.CreateDmChannel(t, th.BasicUser2)
			gm, resp, err := th.Client.CreateGroupChannel(context.Background(), []string{th.BasicUser.Id, th.BasicUser2.Id, th.SystemAdminUser.Id})
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)

			require.False(t, getParentPermissionPolicies(t, th.SystemAdminClient, dm.Id))
			require.False(t, getParentPermissionPolicies(t, th.SystemAdminClient, gm.Id))
		})

		t.Run("response carries only applies", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, teamPolicyForNotice(th.BasicTeam.Id, model.AccessControlPolicyActionChannelWriteAccess))

			resp, err := th.Client.DoAPIGet(context.Background(), "/channels/"+channel.Id+"/access_control/parent_permission_policies", "")
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, http.StatusOK, resp.StatusCode)

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, json.Unmarshal(body, &fields))
			require.Equal(t, map[string]any{"applies": true}, fields)
		})

		t.Run("channel member without manage_channel_access_rules gets 403", func(t *testing.T) {
			client := th.CreateClient()
			th.LoginBasic2WithClient(t, client)

			_, resp, err := client.GetChannelParentPermissionPolicies(context.Background(), channel.Id)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("invalid channel id gets 400", func(t *testing.T) {
			_, resp, err := th.Client.GetChannelParentPermissionPolicies(context.Background(), "junk")
			require.Error(t, err)
			CheckBadRequestStatus(t, resp)
		})

		t.Run("channel admin denied Manage Channel by a team rule still gets 200", func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
			})
			require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
			t.Cleanup(func() { th.App.Srv().SetLicense(nil) })

			saveParentPermissionPolicy(t, th, teamPolicyForNotice(th.BasicTeam.Id, model.AccessControlPolicyActionChannelManagementAccess))

			// The engine stands in for the team lane: it governs Manage Channel
			// and denies it to this channel admin.
			mockACS := &mocks.AccessControlServiceInterface{}
			originalACS := th.App.Srv().Channels().AccessControl
			th.App.Srv().Channels().AccessControl = mockACS
			t.Cleanup(func() { th.App.Srv().Channels().AccessControl = originalACS })
			mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelManagementAccess).Return(true, nil).Maybe()
			mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil).Maybe()
			mockACS.On("ResourcePolicyGovernsAction", mock.Anything, mock.Anything, mock.Anything).Return(false, nil).Maybe()
			mockACS.On("AccessEvaluation", mock.Anything, mock.MatchedBy(func(req model.AccessRequest) bool {
				return req.Action == model.AccessControlPolicyActionChannelManagementAccess
			})).Return(model.AccessDecision{Decision: false}, nil).Maybe()

			newName := "renamed-" + model.NewId()
			_, resp, err := th.Client.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{DisplayName: &newName})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			require.True(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})
	})

	t.Run("team permission policies off", func(t *testing.T) {
		th := SetupConfig(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.FeatureFlags.TeamPermissionPolicies = false
		}).InitBasic(t)

		channel := th.CreatePrivateChannel(t)
		th.MakeUserChannelAdmin(t, th.BasicUser, channel)

		t.Run("team permission rules only", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, teamPolicyForNotice(th.BasicTeam.Id, model.AccessControlPolicyActionChannelWriteAccess))
			require.False(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})

		t.Run("system permission policy", func(t *testing.T) {
			saveParentPermissionPolicy(t, th, systemPermissionPolicyForNotice(true))
			require.True(t, getParentPermissionPolicies(t, th.Client, channel.Id))
		})
	})
}
