// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/request"
	eMocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/stretchr/testify/require"
)

// answersDMGM answers every evaluation with answer and records each request.
func answersDMGM(mockACS *eMocks.AccessControlServiceInterface, answer func(model.AccessRequest) model.AccessDecision) *[]model.AccessRequest {
	var requests []model.AccessRequest
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(func(_ request.CTX, req model.AccessRequest) (model.AccessDecision, *model.AppError) {
			requests = append(requests, req)
			return answer(req), nil
		})
	return &requests
}

// pairedWith returns the other users req carries, or nil when it carries none.
func pairedWith(req model.AccessRequest) []string {
	if req.RequestContext == nil {
		return nil
	}
	return req.RequestContext.OtherUserIDs
}

func allowAll(model.AccessRequest) model.AccessDecision { return model.AccessDecision{Decision: true} }

// needsOtherUsers answers like the PDP for a rule that reads context.other_user: with no
// other users it denies because it needs them, and with them it answers paired.
func needsOtherUsers(paired func(model.AccessRequest) model.AccessDecision) func(model.AccessRequest) model.AccessDecision {
	return func(req model.AccessRequest) model.AccessDecision {
		if len(pairedWith(req)) == 0 {
			return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUsersRequired)
		}
		return paired(req)
	}
}

func TestDMGMWriteWithOtherUsers(t *testing.T) {
	t.Run("a DM pairs with its other member", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, needsOtherUsers(allowAll))

		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.dm))
		require.Len(t, *requests, 2)
		require.Nil(t, pairedWith((*requests)[0]), "the user is evaluated alone first")
		require.Equal(t, []string{f.th.BasicUser2.Id}, pairedWith((*requests)[1]))
	})

	t.Run("a GM pairs with its members", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, needsOtherUsers(allowAll))

		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.gm))
		require.Len(t, *requests, 2)
		// The PDP drops the subject itself.
		require.ElementsMatch(t, []string{f.th.BasicUser.Id, f.th.BasicUser2.Id, f.th.SystemAdminUser.Id}, pairedWith((*requests)[1]))
	})

	t.Run("a self-DM pairs with the user", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		self, appErr := f.th.App.GetOrCreateDirectChannel(f.rctx, f.th.BasicUser.Id, f.th.BasicUser.Id)
		require.Nil(t, appErr)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, needsOtherUsers(allowAll))

		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, self))
		require.Len(t, *requests, 2)
		require.Equal(t, []string{f.th.BasicUser.Id}, pairedWith((*requests)[1]))
	})

	t.Run("each conversation is evaluated once per request", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, needsOtherUsers(allowAll))

		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.dm))
		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.dm))
		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.gm))
		// The user alone once, then each conversation once.
		require.Len(t, *requests, 3)
	})

	t.Run("a decision about the user alone settles every conversation without reading members", func(t *testing.T) {
		for name, answer := range map[string]model.AccessDecision{
			"allowed": {Decision: true},
			"denied":  {Decision: false},
		} {
			t.Run(name, func(t *testing.T) {
				f := setupDMGMAccessTest(t)
				mockACS := f.mockACS(t)
				allDMGMGoverned(mockACS)
				requests := answersDMGM(mockACS, func(model.AccessRequest) model.AccessDecision { return answer })

				require.Equal(t, answer.Decision, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.gm))
				require.Equal(t, answer.Decision, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.dm))
				require.Len(t, *requests, 1)
				require.Nil(t, pairedWith((*requests)[0]))
				_, read := getChannelAccessMemo(f.rctx).getConversationMembers(f.gm.Id)
				require.False(t, read)
			})
		}
	})

	t.Run("reading pairs with the members when a rule needs them", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, needsOtherUsers(allowAll))

		require.True(t, f.th.App.HasChannelReadAccess(f.rctx, f.th.BasicUser.Id, f.gm))
		require.Len(t, *requests, 2)
		require.Equal(t, model.AccessControlPolicyActionDMGMReadAccess, (*requests)[1].Action)
		require.ElementsMatch(t, []string{f.th.BasicUser.Id, f.th.BasicUser2.Id, f.th.SystemAdminUser.Id}, pairedWith((*requests)[1]))
	})

	t.Run("members are not read while writing is ungoverned", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)

		require.True(t, f.th.App.HasChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.gm))
		memo := getChannelAccessMemo(f.rctx)
		_, read := memo.getConversationMembers(f.gm.Id)
		require.False(t, read)
		mockACS.AssertNotCalled(t, "AccessEvaluation", mock.Anything, mock.Anything)
	})

	for name, tc := range map[string]struct {
		decision    model.AccessDecision
		byOtherUser bool
	}{
		"a denial by a rule about the members is recorded as theirs":  {model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied), true},
		"a denial by a rule about the user is recorded as the user's": {model.AccessDecision{Decision: false}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupDMGMAccessTest(t)
			mockACS := f.mockACS(t)
			allDMGMGoverned(mockACS)
			answersDMGM(mockACS, func(req model.AccessRequest) model.AccessDecision {
				if tc.byOtherUser && len(pairedWith(req)) == 0 {
					return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUsersRequired)
				}
				return tc.decision
			})

			require.False(t, f.th.App.EnforceChannelWriteAccess(f.rctx, f.th.BasicUser.Id, f.gm))
			channelID, action := ChannelAccessEnforcementDenial(f.rctx)
			require.Equal(t, f.gm.Id, channelID)
			require.Equal(t, model.AccessControlPolicyActionDMGMWriteAccess, action)
			require.Equal(t, tc.byOtherUser, ChannelAccessEnforcementDeniedByOtherUser(f.rctx))
		})
	}
}

func TestDMGMStartWithOtherUsers(t *testing.T) {
	t.Run("starting pairs with the other users", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, allowAll)

		others := []string{f.th.BasicUser2.Id, f.th.SystemAdminUser.Id}
		allowed, _ := f.th.App.DMGMStartAllowedForSession(f.rctx, f.th.BasicUser.Id, others)
		require.True(t, allowed)
		require.Len(t, *requests, 1)
		require.Equal(t, others, pairedWith((*requests)[0]))
	})

	t.Run("the same users in another order reuse the decision", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, allowAll)

		f.th.App.DMGMStartAllowedForSession(f.rctx, f.th.BasicUser.Id, []string{f.th.BasicUser2.Id, f.th.SystemAdminUser.Id})
		f.th.App.DMGMStartAllowedForSession(f.rctx, f.th.BasicUser.Id, []string{f.th.SystemAdminUser.Id, f.th.BasicUser2.Id})
		f.th.App.DMGMStartAllowedForSession(f.rctx, f.th.BasicUser.Id, []string{f.th.BasicUser2.Id})
		require.Len(t, *requests, 2)
	})

	t.Run("a recipient denial is recorded as theirs", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		answersDMGM(mockACS, func(model.AccessRequest) model.AccessDecision {
			return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied)
		})

		others := []string{f.th.BasicUser2.Id}
		allowed, byOtherUser := f.th.App.DMGMStartAllowedForSession(f.rctx, f.th.BasicUser.Id, others)
		require.False(t, allowed)
		require.True(t, byOtherUser)

		require.False(t, f.th.App.EnforceDMGMStart(f.rctx, f.th.BasicUser.Id, others))
		_, action := ChannelAccessEnforcementDenial(f.rctx)
		require.Equal(t, model.AccessControlPolicyActionDMGMStart, action)
		require.True(t, ChannelAccessEnforcementDeniedByOtherUser(f.rctx))
	})

	t.Run("a denial for the user alone is the user's", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		decidesDMGM(mockACS, map[string]bool{model.AccessControlPolicyActionDMGMStart: false})

		require.False(t, f.th.App.EnforceDMGMStart(f.rctx, f.th.BasicUser.Id, []string{f.th.BasicUser2.Id}))
		require.False(t, ChannelAccessEnforcementDeniedByOtherUser(f.rctx))
	})
}

func TestDMGMDecisionSearchWithOtherUsers(t *testing.T) {
	search := func(t *testing.T, f *dmGmFixture, searchContext *model.ActionSearchContext, actions ...string) map[string]model.RenderPermissionDecision {
		t.Helper()
		resp, appErr := f.th.App.SearchAllowedActionsForCurrentUser(f.rctx, model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypePermission},
			Actions:  actions,
			Context:  searchContext,
		})
		require.Nil(t, appErr)
		return resp.Decisions
	}
	// The PDP's answer when a rule reads context.other_user: it needs other users and
	// denies a named user other than BasicUser2.
	pdp := func(f *dmGmFixture) func(model.AccessRequest) model.AccessDecision {
		return func(req model.AccessRequest) model.AccessDecision {
			others := pairedWith(req)
			switch {
			case len(others) == 0:
				return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUsersRequired)
			case len(others) == 1 && others[0] == f.th.BasicUser2.Id:
				return model.AccessDecision{Decision: true}
			default:
				return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUserDenied)
			}
		}
	}

	t.Run("without context, a decision that needs other users renders allowed and says so", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		answersDMGM(mockACS, pdp(f))

		decisions := search(t, f, nil, model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess)
		for _, action := range []string{model.AccessControlPolicyActionDMGMStart, model.AccessControlPolicyActionDMGMWriteAccess} {
			require.Equal(t, model.RenderPermissionDecision{Allowed: true, Evaluated: true, DependsOnOtherUsers: true}, decisions[action], action)
		}
	})

	t.Run("other users decide Start", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		answersDMGM(mockACS, pdp(f))

		decisions := search(t, f, &model.ActionSearchContext{OtherUserIDs: []string{f.th.BasicUser2.Id}}, model.AccessControlPolicyActionDMGMStart)
		require.Equal(t, model.RenderPermissionDecision{Allowed: true, Evaluated: true}, decisions[model.AccessControlPolicyActionDMGMStart])

		decisions = search(t, f, &model.ActionSearchContext{OtherUserIDs: []string{f.th.SystemAdminUser.Id}}, model.AccessControlPolicyActionDMGMStart)
		require.Equal(t, model.RenderPermissionDecision{Allowed: false, Evaluated: true}, decisions[model.AccessControlPolicyActionDMGMStart])
	})

	t.Run("a conversation's members decide Write", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		requests := answersDMGM(mockACS, pdp(f))

		decisions := search(t, f, &model.ActionSearchContext{ChannelID: f.dm.Id}, model.AccessControlPolicyActionDMGMWriteAccess)
		require.True(t, decisions[model.AccessControlPolicyActionDMGMWriteAccess].Allowed)

		decisions = search(t, f, &model.ActionSearchContext{ChannelID: f.gm.Id}, model.AccessControlPolicyActionDMGMWriteAccess)
		require.False(t, decisions[model.AccessControlPolicyActionDMGMWriteAccess].Allowed)
		require.ElementsMatch(t, []string{f.th.BasicUser.Id, f.th.BasicUser2.Id, f.th.SystemAdminUser.Id}, pairedWith((*requests)[len(*requests)-1]))
	})

	t.Run("a conversation's members decide Read", func(t *testing.T) {
		f := setupDMGMAccessTest(t)
		mockACS := f.mockACS(t)
		allDMGMGoverned(mockACS)
		answersDMGM(mockACS, pdp(f))

		decisions := search(t, f, nil, model.AccessControlPolicyActionDMGMReadAccess)
		require.Equal(t, model.RenderPermissionDecision{Allowed: true, Evaluated: true, DependsOnOtherUsers: true}, decisions[model.AccessControlPolicyActionDMGMReadAccess])

		decisions = search(t, f, &model.ActionSearchContext{ChannelID: f.dm.Id}, model.AccessControlPolicyActionDMGMReadAccess)
		require.True(t, decisions[model.AccessControlPolicyActionDMGMReadAccess].Allowed)

		decisions = search(t, f, &model.ActionSearchContext{ChannelID: f.gm.Id}, model.AccessControlPolicyActionDMGMReadAccess)
		require.False(t, decisions[model.AccessControlPolicyActionDMGMReadAccess].Allowed)
	})
}

func TestDMGMDecisionsChangedWhenTheyDependOnOtherUsers(t *testing.T) {
	f := setupDMGMAccessTest(t)
	mockACS := f.mockACS(t)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionDMGMWriteAccess).Return(true, nil)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
	answersDMGM(mockACS, func(model.AccessRequest) model.AccessDecision {
		return model.NewDenyAccessDecision(model.AccessDecisionReasonOtherUsersRequired)
	})

	require.True(t, f.th.App.dmGmDecisionsChanged(f.rctx, map[string]any{"a": "1"}, map[string]any{"a": "2"}),
		"the session can't tell which conversations changed, so it is told to fetch them all again")
}
