// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/require"
)

const (
	dmGmStartRecipientDeniedErrorID = "api.channel.dm_gm_start.recipient_denied.app_error"
	dmGmWriteRecipientDeniedErrorID = "api.channel.dm_gm_write_access.recipient_denied.app_error"
	dmGmStartRecipientDeniedText    = "You can't start a conversation with these people."
)

// installDMGMOtherUserRule governs every action and answers Start and Write the way a
// rule about context.other_user does: denied with no other users, denied as theirs when
// deniedUserID is among them, allowed otherwise. Every other evaluation allows.
func installDMGMOtherUserRule(t *testing.T, th *TestHelper, deniedUserID string) *mocks.AccessControlServiceInterface {
	t.Helper()

	mockACS := installMockACS(t, th)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(true, nil)
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(func(_ request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
			if !model.ActionAllowsContextOtherUser(req.Action) {
				return model.AccessDecision{Decision: true}, nil
			}
			if req.RequestContext == nil || len(req.RequestContext.OtherUserIDs) == 0 {
				return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUsersRequired), nil
			}
			if slices.Contains(req.RequestContext.OtherUserIDs, deniedUserID) {
				return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied), nil
			}
			return model.AccessDecision{Decision: true}, nil
		})
	return mockACS
}

func TestDMGMStartWithOtherUsers(t *testing.T) {
	t.Run("a DM with a denied user is refused as theirs", func(t *testing.T) {
		th := setupDMGMServer(t)
		denied := th.CreateUser(t)
		installDMGMOtherUserRule(t, th, denied.Id)

		_, resp, err := th.Client.CreateDirectChannel(context.Background(), th.BasicUser.Id, denied.Id)
		CheckForbiddenStatus(t, resp)
		requireAppErrorID(t, err, dmGmStartRecipientDeniedErrorID)
		requireNoConversation(t, th, model.GetDMNameFromIds(th.BasicUser.Id, denied.Id))
	})

	t.Run("a DM with anyone else is created", func(t *testing.T) {
		th := setupDMGMServer(t)
		denied, allowed := th.CreateUser(t), th.CreateUser(t)
		installDMGMOtherUserRule(t, th, denied.Id)

		_, resp, err := th.Client.CreateDirectChannel(context.Background(), th.BasicUser.Id, allowed.Id)
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
	})

	t.Run("a GM with one denied user is refused as theirs", func(t *testing.T) {
		th := setupDMGMServer(t)
		denied, allowed := th.CreateUser(t), th.CreateUser(t)
		installDMGMOtherUserRule(t, th, denied.Id)

		_, resp, err := th.Client.CreateGroupChannel(context.Background(), []string{th.BasicUser.Id, allowed.Id, denied.Id})
		CheckForbiddenStatus(t, resp)
		requireAppErrorID(t, err, dmGmStartRecipientDeniedErrorID)
	})

	t.Run("/msg to a denied user is refused as theirs", func(t *testing.T) {
		th := setupDMGMServer(t)
		denied := th.CreateUser(t)
		th.LinkUserToTeam(t, denied, th.BasicTeam)
		installDMGMOtherUserRule(t, th, denied.Id)

		resp, _, err := th.Client.ExecuteCommand(context.Background(), th.BasicChannel.Id, "/msg @"+denied.Username)
		require.NoError(t, err)
		require.Equal(t, dmGmStartRecipientDeniedText, resp.Text)
		requireNoConversation(t, th, model.GetDMNameFromIds(th.BasicUser.Id, denied.Id))
	})
}

func TestDMGMWriteWithOtherUsers(t *testing.T) {
	t.Run("posting to a conversation with a denied member is refused as theirs", func(t *testing.T) {
		th := setupDMGMServer(t)
		dm := th.CreateDmChannel(t, th.BasicUser2)
		installDMGMOtherUserRule(t, th, th.BasicUser2.Id)

		_, resp, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: dm.Id, Message: "hello"})
		CheckForbiddenStatus(t, resp)
		requireAppErrorID(t, err, dmGmWriteRecipientDeniedErrorID)
	})

	t.Run("posting to a conversation without one is allowed", func(t *testing.T) {
		th := setupDMGMServer(t)
		dm := th.CreateDmChannel(t, th.BasicUser2)
		installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: dm.Id, Message: "hello"})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
	})
}

func TestDMGMDecisionSearchContext(t *testing.T) {
	search := func(th *TestHelper, searchContext *model.ActionSearchContext, actions ...string) (*model.ActionSearchResponse, *model.Response, error) {
		return th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  actions,
			Context:  searchContext,
		})
	}

	t.Run("Start and Write without context depend on other users", func(t *testing.T) {
		th := setupDMGMServer(t)
		installDMGMOtherUserRule(t, th, model.NewId())

		out, _, err := search(th, nil, model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess)
		require.NoError(t, err)
		for _, action := range []string{model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess} {
			require.True(t, out.Decisions[action].Allowed, action)
			require.True(t, out.Decisions[action].DependsOnOtherUsers, action)
		}
	})

	t.Run("a conversation decides Write", func(t *testing.T) {
		th := setupDMGMServer(t)
		dm := th.CreateDmChannel(t, th.BasicUser2)
		installDMGMOtherUserRule(t, th, th.BasicUser2.Id)

		out, _, err := search(th, &model.ActionSearchContext{ChannelID: dm.Id}, model.AccessControlPolicyActionDMGMWriteAccess)
		require.NoError(t, err)
		decision := out.Decisions[model.AccessControlPolicyActionDMGMWriteAccess]
		require.False(t, decision.Allowed)
		require.False(t, decision.DependsOnOtherUsers)
	})

	t.Run("other users decide Start", func(t *testing.T) {
		th := setupDMGMServer(t)
		installDMGMOtherUserRule(t, th, th.BasicUser2.Id)

		out, _, err := search(th, &model.ActionSearchContext{OtherUserIDs: []string{th.BasicUser2.Id}}, model.AccessControlPolicyActionDMGMStart)
		require.NoError(t, err)
		require.False(t, out.Decisions[model.AccessControlPolicyActionDMGMStart].Allowed)
	})

	t.Run("an unknown user is refused like a hidden one", func(t *testing.T) {
		th := setupDMGMServer(t)
		mockACS := installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := search(th, &model.ActionSearchContext{OtherUserIDs: []string{model.NewId()}}, model.AccessControlPolicyActionDMGMStart)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Empty(t, evaluatedSubjects(mockACS, model.AccessControlPolicyActionDMGMStart))
	})

	t.Run("a user hidden from the session user is refused", func(t *testing.T) {
		th := setupDMGMServer(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = true })
		_, guestClient := th.CreateGuestAndClient(t)
		hidden := th.CreateUser(t)
		mockACS := installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := guestClient.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  []string{model.AccessControlPolicyActionDMGMStart},
			Context:  &model.ActionSearchContext{OtherUserIDs: []string{hidden.Id}},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Empty(t, evaluatedSubjects(mockACS, model.AccessControlPolicyActionDMGMStart))

		// Someone the guest shares a channel with is still evaluated.
		out, _, err := guestClient.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  []string{model.AccessControlPolicyActionDMGMStart},
			Context:  &model.ActionSearchContext{OtherUserIDs: []string{th.BasicUser2.Id}},
		})
		require.NoError(t, err)
		require.True(t, out.Decisions[model.AccessControlPolicyActionDMGMStart].Allowed)
	})

	t.Run("a conversation the user can't read is refused", func(t *testing.T) {
		th := setupDMGMServer(t)
		others, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser2.Id, th.SystemAdminUser.Id)
		require.Nil(t, appErr)
		installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := search(th, &model.ActionSearchContext{ChannelID: others.Id}, model.AccessControlPolicyActionDMGMWriteAccess)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("a channel that isn't a conversation is refused", func(t *testing.T) {
		th := setupDMGMServer(t)
		installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := search(th, &model.ActionSearchContext{ChannelID: th.BasicChannel.Id}, model.AccessControlPolicyActionDMGMWriteAccess)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("context is refused on a channel resource", func(t *testing.T) {
		th := setupDMGMServer(t)
		installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id},
			Context:  &model.ActionSearchContext{OtherUserIDs: []string{th.BasicUser2.Id}},
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})
}

func TestDMGMDecisionsForOtherUsersAreAudited(t *testing.T) {
	logFile, err := os.CreateTemp("", "dm_gm_decisions_audit.log")
	require.NoError(t, err)
	defer os.Remove(logFile.Name())

	th := SetupWithServerOptionsAndConfig(t, []app.Option{app.WithLicense(model.NewTestLicense("advanced_logging"))}, func(cfg *model.Config) {
		cfg.ExperimentalAuditSettings.FileEnabled = model.NewPointer(true)
		cfg.ExperimentalAuditSettings.FileName = model.NewPointer(logFile.Name())
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
		*cfg.EmailSettings.SendPushNotifications = false
	})
	denied := th.CreateUser(t)
	th.LinkUserToTeam(t, denied, th.BasicTeam)
	installDMGMOtherUserRule(t, th, denied.Id)

	actions := []string{model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess}
	search := func(otherUserIDs ...string) error {
		_, _, searchErr := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  actions,
			Context:  &model.ActionSearchContext{OtherUserIDs: otherUserIDs},
		})
		return searchErr
	}

	require.NoError(t, search(th.BasicUser2.Id, denied.Id))
	unknown := model.NewId()
	require.Error(t, search(unknown))
	// No other users named: nothing about anyone else is revealed, so no record.
	_, _, err = th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
		Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
		Actions:  actions,
	})
	require.NoError(t, err)

	require.NoError(t, th.Server.Audit.Flush())
	require.NoError(t, logFile.Sync())
	data, err := io.ReadAll(logFile)
	require.NoError(t, err)

	var entries []map[string]any
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.Contains(line, model.AuditEventSearchDMGMDecisionsForOtherUsers) {
			var entry map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &entry))
			entries = append(entries, entry)
		}
	}
	require.Len(t, entries, 2, "one record per request that names other users")

	parameters := func(entry map[string]any) map[string]any {
		return entry["event"].(map[string]any)["parameters"].(map[string]any)
	}

	t.Run("an answered request records whom it asked about and what was allowed", func(t *testing.T) {
		entry := entries[0]
		require.Equal(t, "success", entry["status"])
		require.Equal(t, th.BasicUser.Id, entry["actor"].(map[string]any)["user_id"])
		params := parameters(entry)
		require.Equal(t, []any{th.BasicUser2.Id, denied.Id}, params["other_user_ids"])
		require.Equal(t, []any{model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess}, params["actions"])
		require.Empty(t, params["allowed_actions"], "the rule denies both actions with this user among them")
	})

	t.Run("allowed actions are recorded as they were answered", func(t *testing.T) {
		require.NoError(t, search(th.BasicUser2.Id))
		require.NoError(t, th.Server.Audit.Flush())
		more, readErr := io.ReadAll(logFile)
		require.NoError(t, readErr)
		var entry map[string]any
		for line := range strings.SplitSeq(string(more), "\n") {
			if strings.Contains(line, model.AuditEventSearchDMGMDecisionsForOtherUsers) {
				require.NoError(t, json.Unmarshal([]byte(line), &entry))
			}
		}
		require.NotNil(t, entry)
		require.Equal(t, "success", entry["status"])
		require.ElementsMatch(t, []any{model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess}, parameters(entry)["allowed_actions"])
	})

	t.Run("a refused request is recorded too", func(t *testing.T) {
		entry := entries[1]
		require.Equal(t, "fail", entry["status"])
		require.Equal(t, []any{unknown}, parameters(entry)["other_user_ids"])
	})
}
