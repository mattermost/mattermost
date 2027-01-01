// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"slices"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/stretchr/testify/require"
)

const (
	dmGmStartRecipientDeniedErrorID = "api.channel.dm_gm_start.recipient_denied.app_error"
	dmGmWriteRecipientDeniedErrorID = "api.channel.dm_gm_write_access.recipient_denied.app_error"
	dmGmStartRecipientDeniedText    = "You can't start a conversation with these people."
)

// installDMGMOtherUserRule governs every action and answers Start and Write the way a
// rule about context.other_user does: denied with no other users, denied as theirs when
// deniedUserID is among them, allowed otherwise. Every other evaluation allows. It
// returns the evaluations made.
func installDMGMOtherUserRule(t *testing.T, th *TestHelper, deniedUserID string) *accessEvaluations {
	t.Helper()

	evaluations := &accessEvaluations{}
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
		}).Run(evaluations.record)
	return evaluations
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
		evaluations := installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := search(th, &model.ActionSearchContext{OtherUserIDs: []string{model.NewId()}}, model.AccessControlPolicyActionDMGMStart)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Empty(t, evaluations.subjects(model.AccessControlPolicyActionDMGMStart))
	})

	t.Run("a user hidden from the session user is refused", func(t *testing.T) {
		th := setupDMGMServer(t)
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = true })
		_, guestClient := th.CreateGuestAndClient(t)
		hidden := th.CreateUser(t)
		evaluations := installDMGMOtherUserRule(t, th, model.NewId())

		_, resp, err := guestClient.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  []string{model.AccessControlPolicyActionDMGMStart},
			Context:  &model.ActionSearchContext{OtherUserIDs: []string{hidden.Id}},
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
		require.Empty(t, evaluations.subjects(model.AccessControlPolicyActionDMGMStart))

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
