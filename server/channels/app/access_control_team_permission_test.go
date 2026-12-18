// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

func TestCreateOrUpdateTeamPolicyPermissionRuleVersion(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)

	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"}
	posting := model.AccessControlPolicyRule{
		Name:       "Channel posting",
		Role:       model.TeamUserRoleId,
		Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
		Expression: `user.attributes.Clearance == "Secret"`,
	}

	for name, tc := range map[string]struct {
		policyType string
		rules      []model.AccessControlPolicyRule
		want       string
	}{
		"team policy with a permission rule is stored as v0.4": {model.AccessControlPolicyTypeTeam, []model.AccessControlPolicyRule{membership, posting}, model.AccessControlPolicyVersionV0_4},
		"team policy with only a membership rule stays v0.3":   {model.AccessControlPolicyTypeTeam, []model.AccessControlPolicyRule{membership}, model.AccessControlPolicyVersionV0_3},
		"parent policy is left to the service":                 {model.AccessControlPolicyTypeParent, []model.AccessControlPolicyRule{membership}, model.AccessControlPolicyVersionV0_3},
	} {
		t.Run(name, func(t *testing.T) {
			mockACS := &mocks.AccessControlServiceInterface{}
			th.App.Srv().ch.AccessControl = mockACS
			t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

			policy := &model.AccessControlPolicy{
				ID:      th.BasicTeam.Id,
				Name:    "policy",
				Type:    tc.policyType,
				Version: model.AccessControlPolicyVersionV0_3,
				Rules:   tc.rules,
			}
			mockACS.On("SavePolicy", mock.Anything, mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
				return p.Version == tc.want
			})).Return(policy, nil).Once()

			_, appErr := th.App.CreateOrUpdateAccessControlPolicy(th.Context, policy)
			require.Nil(t, appErr)
			mockACS.AssertExpectations(t)
		})
	}
}

// lockoutTestService is a policy service mock for the lockout check: a requester
// satisfies every expression but those naming "Secret", and asking about a stored
// marker form (`_rank_`, `_graph_`) fails, as the author-facing lint does.
func lockoutTestService(t *testing.T, th *TestHelper) *mocks.AccessControlServiceInterface {
	t.Helper()
	m := &mocks.AccessControlServiceInterface{}
	th.App.Srv().ch.AccessControl = m
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = nil })

	m.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).Return(func(_ request.CTX, expression string, opts model.SubjectSearchOptions) ([]*model.User, int64, *model.AppError) {
		if strings.Contains(expression, "_rank_") || strings.Contains(expression, "_graph_") {
			return nil, 0, model.NewAppError("QueryUsersForExpression", "app.pap.check_expression.app_error", nil, "marker form", http.StatusBadRequest)
		}
		if strings.Contains(expression, "Secret") {
			return []*model.User{}, 0, nil
		}
		return []*model.User{{Id: opts.SubjectID}}, 1, nil
	}).Maybe()
	m.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(&model.VisualExpression{}, nil).Maybe()
	m.On("GetPolicy", mock.Anything, mock.Anything).Return(nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusNotFound)).Maybe()
	return m
}

func TestCheckTeamPermissionSelfAccess(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = false
	}).InitBasic(t)

	// The team admin holds no Clearance, so every expression naming "Secret" fails for them.
	teamAdmin := th.CreateUser(t)
	th.LinkUserToTeam(t, teamAdmin, th.BasicTeam)
	_, appErr := th.App.UpdateTeamMemberSchemeRoles(th.Context, th.BasicTeam.Id, teamAdmin.Id, false, true, true)
	require.Nil(t, appErr)

	const (
		secret = `user.attributes.Clearance == "Secret"`
		public = `user.attributes.Clearance == "Public"`
		read   = model.AccessControlPolicyActionChannelReadAccess
		manage = model.AccessControlPolicyActionChannelManagementAccess
	)
	rule := func(name, role, expression string, actions ...string) model.AccessControlPolicyRule {
		return model.AccessControlPolicyRule{Name: name, Role: role, Expression: expression, Actions: actions}
	}
	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"}
	adminsRead := rule("Admins read", model.TeamAdminRoleId, "true", read)

	save := func(t *testing.T, callerID string, rules ...model.AccessControlPolicyRule) *model.AppError {
		t.Helper()
		lockoutTestService(t, th)
		policy := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_4,
			Rules:   append([]model.AccessControlPolicyRule{membership}, rules...),
		}
		_, appErr := th.App.enforceAccessControlPolicyWriteGuards(th.Context, policy, callerID, true)
		return appErr
	}
	requireLockedOut := func(t *testing.T, appErr *model.AppError) {
		t.Helper()
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pap.save_policy.self_exclusion", appErr.Id)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	}

	t.Run("a guest users rule the admin fails on write access saves", func(t *testing.T) {
		require.Nil(t, save(t, teamAdmin.Id, rule("Guests post", model.TeamGuestRoleId, secret, model.AccessControlPolicyActionChannelWriteAccess)))
	})

	t.Run("a members read rule the admin fails with no team administrators rule is blocked", func(t *testing.T) {
		requireLockedOut(t, save(t, teamAdmin.Id, rule("Members read", model.TeamUserRoleId, secret, read)))
	})

	t.Run("a team administrators read rule in the same save covers the admin", func(t *testing.T) {
		require.Nil(t, save(t, teamAdmin.Id, rule("Members read", model.TeamUserRoleId, secret, read), adminsRead))
	})

	t.Run("two members read rules, one the admin passes, save (OR)", func(t *testing.T) {
		require.Nil(t, save(t, teamAdmin.Id,
			rule("Members read secret", model.TeamUserRoleId, secret, read),
			rule("Members read public", model.TeamUserRoleId, public, read),
		))
	})

	t.Run("a guest-users-only or bot-accounts-only read rule the admin satisfies is blocked", func(t *testing.T) {
		requireLockedOut(t, save(t, teamAdmin.Id, rule("Guests read", model.TeamGuestRoleId, "true", read)))
		requireLockedOut(t, save(t, teamAdmin.Id, rule("Bots read", model.AccessControlPolicyRoleSystemBot, public, read)))
	})

	t.Run("a members rule the admin fails with only write, file or burn-on-read actions saves", func(t *testing.T) {
		require.Nil(t, save(t, teamAdmin.Id, rule("Members other", model.TeamUserRoleId, secret,
			model.AccessControlPolicyActionChannelWriteAccess,
			model.AccessControlPolicyActionUploadFileAttachment,
			model.AccessControlPolicyActionDownloadFileAttachment,
			model.AccessControlPolicyActionCreateBurnOnReadPost,
		)))
	})

	t.Run("manage channel is checked like read", func(t *testing.T) {
		requireLockedOut(t, save(t, teamAdmin.Id, rule("Members manage", model.TeamUserRoleId, secret, manage)))
		require.Nil(t, save(t, teamAdmin.Id, rule("Members manage", model.TeamUserRoleId, secret, manage), rule("Admins manage", model.TeamAdminRoleId, "true", manage)))
	})

	t.Run("removing the team administrators read rule is checked on the rules that remain", func(t *testing.T) {
		requireLockedOut(t, save(t, teamAdmin.Id, rule("Members read", model.TeamUserRoleId, secret, read)))
		require.Nil(t, save(t, teamAdmin.Id, rule("Members read", model.TeamUserRoleId, public, read)))
	})

	t.Run("a rank or graph rule is checked in its authoring form", func(t *testing.T) {
		require.Nil(t, save(t, teamAdmin.Id,
			rule("Members read", model.TeamUserRoleId, `user.attributes.Rank >= "Captain"`, read),
			rule("Members unit", model.TeamUserRoleId, `user.attributes.Unit.isDescendantOf("North")`, manage),
		))
	})

	t.Run("the membership rule keeps self-inclusion", func(t *testing.T) {
		lockoutTestService(t, th)
		policy := &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_3,
			Rules:   []model.AccessControlPolicyRule{{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: secret}},
		}
		_, appErr := th.App.enforceAccessControlPolicyWriteGuards(th.Context, policy, teamAdmin.Id, true)
		requireLockedOut(t, appErr)
	})

	t.Run("system admins are exempt", func(t *testing.T) {
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		require.Nil(t, save(t, th.SystemAdminUser.Id, rule("Members read", model.TeamUserRoleId, secret, read)))
	})

	t.Run("an author with no role in the team is not checked", func(t *testing.T) {
		outsider := th.CreateUser(t)
		require.Nil(t, save(t, outsider.Id, rule("Members read", model.TeamUserRoleId, secret, read)))
	})

	t.Run("hidden values re-merged into a blocking rule give the generic error", func(t *testing.T) {
		lockoutTestService(t, th)
		err := th.App.checkTeamPermissionSelfAccess(th.Context, &model.AccessControlPolicy{
			ID:    th.BasicTeam.Id,
			Type:  model.AccessControlPolicyTypeTeam,
			Rules: []model.AccessControlPolicyRule{rule("Members read", model.TeamUserRoleId, secret, read)},
		}, teamAdmin.Id, true)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.pap.save_policy.forbidden", appErr.Id)
	})

	t.Run("an expression error fails closed", func(t *testing.T) {
		m := lockoutTestService(t, th)
		m.ExpectedCalls = nil
		m.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).Return(nil, int64(0), model.NewAppError("QueryUsersForExpression", "app.pap.check_expression.app_error", nil, "", http.StatusInternalServerError))
		err := th.App.checkTeamPermissionSelfAccess(th.Context, &model.AccessControlPolicy{
			ID:    th.BasicTeam.Id,
			Type:  model.AccessControlPolicyTypeTeam,
			Rules: []model.AccessControlPolicyRule{rule("Members read", model.TeamUserRoleId, public, read)},
		}, teamAdmin.Id, false)
		require.Error(t, err)
	})
}

func TestCheckTeamPermissionSelfAccessMasking(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.AttributeValueMasking = true
	}).InitBasic(t)

	teamAdmin := th.CreateUser(t)
	th.LinkUserToTeam(t, teamAdmin, th.BasicTeam)
	_, appErr := th.App.UpdateTeamMemberSchemeRoles(th.Context, th.BasicTeam.Id, teamAdmin.Id, false, true, true)
	require.Nil(t, appErr)

	const secret = `user.attributes.Clearance == "Secret"`
	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"}
	membersRead := model.AccessControlPolicyRule{Name: "Members read", Role: model.TeamUserRoleId, Actions: []string{model.AccessControlPolicyActionChannelReadAccess}}
	stored := &model.AccessControlPolicy{
		ID:      th.BasicTeam.Id,
		Type:    model.AccessControlPolicyTypeTeam,
		Version: model.AccessControlPolicyVersionV0_4,
		Rules:   []model.AccessControlPolicyRule{membership, {Name: membersRead.Name, Role: membersRead.Role, Actions: membersRead.Actions, Expression: secret}},
	}

	setup := func(t *testing.T) *mocks.AccessControlServiceInterface {
		m := lockoutTestService(t, th)
		kept := m.ExpectedCalls[:0]
		for _, call := range m.ExpectedCalls {
			if call.Method != "GetPolicy" {
				kept = append(kept, call)
			}
		}
		m.ExpectedCalls = kept
		m.On("GetPolicy", mock.Anything, th.BasicTeam.Id).Return(stored, nil).Maybe()
		m.On("HasMaskedValuesForCaller", mock.Anything, mock.Anything, mock.Anything).Return(false, nil).Maybe()
		return m
	}

	t.Run("a rule saved back with its hidden value re-merged is checked as stored", func(t *testing.T) {
		m := setup(t)
		m.On("ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything).Return(nil)
		// The caller sent the masked view; the merge puts the stored literal back.
		m.On("MergeExpressionWithMaskedValuesCanonical", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(
			func(_ request.CTX, submitted, storedExpr string, _ model.MaskingFieldResolver) (string, *model.AppError) {
				return storedExpr, nil
			})

		masked := membersRead
		masked.Expression = `user.attributes.Clearance == "********"`
		policy := &model.AccessControlPolicy{ID: th.BasicTeam.Id, Type: model.AccessControlPolicyTypeTeam, Version: model.AccessControlPolicyVersionV0_4, Rules: []model.AccessControlPolicyRule{membership, masked}}
		_, appErr := th.App.enforceAccessControlPolicyWriteGuards(th.Context, policy, teamAdmin.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pap.save_policy.forbidden", appErr.Id, "hidden values were merged, so the error says nothing about them")
	})

	t.Run("masking still rejects a value the author doesn't hold", func(t *testing.T) {
		m := setup(t)
		m.On("ValidateExpressionValuesForCaller", mock.Anything, mock.Anything, mock.Anything).Return(
			model.NewAppError("ValidateExpressionValuesForCaller", "app.pap.save_policy.masked_value_not_held", nil, "", http.StatusForbidden))

		guestsWrite := model.AccessControlPolicyRule{Name: "Guests post", Role: model.TeamGuestRoleId, Actions: []string{model.AccessControlPolicyActionChannelWriteAccess}, Expression: secret}
		policy := &model.AccessControlPolicy{ID: th.BasicTeam.Id, Type: model.AccessControlPolicyTypeTeam, Version: model.AccessControlPolicyVersionV0_4, Rules: []model.AccessControlPolicyRule{membership, guestsWrite}}
		_, appErr := th.App.enforceAccessControlPolicyWriteGuards(th.Context, policy, teamAdmin.Id, true)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.pap.save_policy.masked_value_not_held", appErr.Id)
	})
}

func TestCleanupTeamAccessControlPolicyKeepsPermissionRules(t *testing.T) {
	th := Setup(t).InitBasic(t)

	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: `user.attributes.Program == "ALPHA"`}
	posting := model.AccessControlPolicyRule{
		Name:       "Channel posting",
		Role:       model.TeamUserRoleId,
		Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
		Expression: `user.attributes.Clearance == "Secret"`,
	}

	parent, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
		ID:      model.NewId(),
		Name:    "Parent",
		Type:    model.AccessControlPolicyTypeParent,
		Version: model.AccessControlPolicyVersionV0_3,
		Rules:   []model.AccessControlPolicyRule{membership},
	})
	require.NoError(t, err)

	// teamWithPolicy creates a team whose stored policy has the given rules and imports the parent.
	teamWithPolicy := func(t *testing.T, rules ...model.AccessControlPolicyRule) *model.Team {
		t.Helper()
		team := th.CreateTeam(t)
		version := model.AccessControlPolicyVersionV0_3
		for _, r := range rules {
			if slices.ContainsFunc(r.Actions, model.IsPermissionAction) {
				version = model.AccessControlPolicyVersionV0_4
			}
		}
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      team.Id,
			Name:    team.DisplayName,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: version,
			Imports: []string{parent.ID},
			Rules:   rules,
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, team.Id) })
		return team
	}
	storedPolicy := func(t *testing.T, teamID string) (*model.AccessControlPolicy, error) {
		t.Helper()
		return th.App.Srv().Store().AccessControlPolicy().Get(th.Context, teamID)
	}
	withoutService := func(t *testing.T) {
		th.App.Srv().Channels().AccessControl = nil
	}

	t.Run("archive keeps only the permission rules and restore brings them back", func(t *testing.T) {
		withoutService(t)
		team := teamWithPolicy(t, membership, posting)

		require.Nil(t, th.App.SoftDeleteTeam(team.Id))
		policy, err := storedPolicy(t, team.Id)
		require.NoError(t, err)
		require.Len(t, policy.Rules, 1)
		assert.Equal(t, posting.Name, policy.Rules[0].Name)
		assert.Empty(t, policy.Imports, "the membership imports are dropped")
		assert.Nil(t, policy.MembershipRule())

		require.Nil(t, th.App.RestoreTeam(team.Id))
		policy, err = storedPolicy(t, team.Id)
		require.NoError(t, err)
		require.Len(t, policy.Rules, 1)
		assert.Equal(t, posting.Name, policy.Rules[0].Name)
	})

	t.Run("archive saves the trimmed policy through the service", func(t *testing.T) {
		team := teamWithPolicy(t, membership, posting)
		stored, err := storedPolicy(t, team.Id)
		require.NoError(t, err)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })
		mockACS.On("GetPolicy", mock.Anything, team.Id).Return(stored, nil).Once()
		mockACS.On("SavePolicy", mock.Anything, mock.MatchedBy(func(p *model.AccessControlPolicy) bool {
			return p.ID == team.Id && len(p.Imports) == 0 && len(p.Rules) == 1 && p.Rules[0].Name == posting.Name
		})).Return(stored, nil).Once()

		require.Nil(t, th.App.SoftDeleteTeam(team.Id))
		mockACS.AssertExpectations(t)
		mockACS.AssertNotCalled(t, "DeletePolicy", mock.Anything, mock.Anything)
	})

	t.Run("archive falls back to the store when the service reports the operation unsupported", func(t *testing.T) {
		team := teamWithPolicy(t, membership, posting)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })
		mockACS.On("GetPolicy", mock.Anything, team.Id).Return(nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusNotImplemented)).Once()

		require.Nil(t, th.App.SoftDeleteTeam(team.Id))
		policy, err := storedPolicy(t, team.Id)
		require.NoError(t, err)
		require.Len(t, policy.Rules, 1)
		assert.Equal(t, posting.Name, policy.Rules[0].Name)
	})

	t.Run("a failed rewrite is handled but not reported as saved, and the row is kept", func(t *testing.T) {
		team := teamWithPolicy(t, membership, posting)
		stored, err := storedPolicy(t, team.Id)
		require.NoError(t, err)

		mockACS := &mocks.AccessControlServiceInterface{}
		th.App.Srv().Channels().AccessControl = mockACS
		t.Cleanup(func() { th.App.Srv().Channels().AccessControl = nil })
		mockACS.On("GetPolicy", mock.Anything, team.Id).Return(stored, nil).Once()
		mockACS.On("SavePolicy", mock.Anything, mock.Anything).Return(nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, "", http.StatusInternalServerError)).Once()

		handled, saved := th.App.keepTeamPermissionRulesOnArchive(th.Context, team.Id)
		assert.True(t, handled, "the caller must not delete the row instead")
		assert.False(t, saved, "the audit record must not be marked successful")
		mockACS.AssertExpectations(t)
		mockACS.AssertNotCalled(t, "DeletePolicy", mock.Anything, mock.Anything)

		policy, err := storedPolicy(t, team.Id)
		require.NoError(t, err)
		assert.Len(t, policy.Rules, 2)
	})

	t.Run("archive of a team with only a membership rule deletes the row", func(t *testing.T) {
		withoutService(t)
		team := teamWithPolicy(t, membership)

		require.Nil(t, th.App.SoftDeleteTeam(team.Id))
		_, err := storedPolicy(t, team.Id)
		require.Error(t, err)
	})

	t.Run("permanent delete removes the row, also without the service", func(t *testing.T) {
		withoutService(t)
		team := teamWithPolicy(t, membership, posting)

		require.Nil(t, th.App.PermanentDeleteTeam(th.Context, team))
		_, err := storedPolicy(t, team.Id)
		require.Error(t, err)
	})
}

func TestTeamPolicyEnforcedMembershipOnly(t *testing.T) {
	th := Setup(t)

	posting := model.AccessControlPolicyRule{
		Name:       "Channel posting",
		Role:       model.TeamUserRoleId,
		Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
		Expression: `user.attributes.Clearance == "Secret"`,
	}
	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: `user.attributes.Program == "ALPHA"`}

	newTeamWithPolicy := func(t *testing.T, imports []string, rules ...model.AccessControlPolicyRule) *model.Team {
		t.Helper()
		team := th.CreateTeam(t)
		version := model.AccessControlPolicyVersionV0_3
		for _, r := range rules {
			if slices.ContainsFunc(r.Actions, model.IsPermissionAction) {
				version = model.AccessControlPolicyVersionV0_4
			}
		}
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      team.Id,
			Name:    team.DisplayName,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: version,
			Imports: imports,
			Rules:   rules,
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, team.Id) })
		return team
	}

	listedAsGoverned := func(t *testing.T, teamID string) bool {
		t.Helper()
		// The test teams are invite-only, so an open-invite listing surfaces them
		// only through the governed-team widening.
		teams, _, appErr := th.App.SearchAllTeams(&model.TeamSearch{
			AllowOpenInvite:       model.NewPointer(true),
			IncludePolicyEnforced: model.NewPointer(true),
		})
		require.Nil(t, appErr)
		return slices.ContainsFunc(teams, func(tm *model.Team) bool { return tm.Id == teamID })
	}

	t.Run("permission-only row does not govern membership", func(t *testing.T) {
		team := newTeamWithPolicy(t, nil, posting)

		got, appErr := th.App.GetTeam(team.Id)
		require.Nil(t, appErr)
		assert.False(t, got.PolicyEnforced)
		assert.False(t, listedAsGoverned(t, team.Id))

		_, appErr = th.App.PatchTeam(team.Id, &model.TeamPatch{GroupConstrained: model.NewPointer(true)})
		require.Nil(t, appErr, "group sync must stay available on a team without a membership rule")
	})

	t.Run("membership rule governs membership", func(t *testing.T) {
		team := newTeamWithPolicy(t, nil, membership, posting)

		got, appErr := th.App.GetTeam(team.Id)
		require.Nil(t, appErr)
		assert.True(t, got.PolicyEnforced)
		assert.True(t, listedAsGoverned(t, team.Id))

		_, appErr = th.App.PatchTeam(team.Id, &model.TeamPatch{GroupConstrained: model.NewPointer(true)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.team.update.group_constrained.policy_exists", appErr.Id)
	})

	t.Run("imported parent governs membership", func(t *testing.T) {
		team := newTeamWithPolicy(t, []string{model.NewId()}, posting)

		got, appErr := th.App.GetTeam(team.Id)
		require.Nil(t, appErr)
		assert.True(t, got.PolicyEnforced)
		assert.True(t, listedAsGoverned(t, team.Id))
	})
}

func TestEnrichBlameTeamGovernedDeny(t *testing.T) {
	draft := &model.AccessControlPolicy{
		ID:   model.NewId(),
		Type: model.AccessControlPolicyTypeTeam,
		Rules: []model.AccessControlPolicyRule{
			{Name: "Channel posting", Role: model.TeamUserRoleId, Actions: []string{model.AccessControlPolicyActionChannelWriteAccess}, Expression: `user.attributes.Clearance == "Secret"`},
		},
	}
	resp := &model.PolicySimulationResponse{Results: []model.PolicySimulationUserResult{{
		User: &model.User{Id: model.NewId()},
		Decisions: map[string]model.PolicySimulationActionDecision{
			model.AccessControlPolicyActionChannelWriteAccess: {Blame: []model.PolicySimulationBlame{
				{Source: model.PolicySimulationBlameSourceTeamGovernedDeny, PolicyID: draft.ID, RuleName: "Channel posting"},
				{Source: model.PolicySimulationBlameSourceTeamGovernedDeny, PolicyID: model.NewId(), RuleName: "x", Expression: "secret", MergedRules: []model.PolicySimulationMergedRule{{Name: "x"}}},
				{Source: model.PolicySimulationBlameSourceTeamGovernedDeny, RuleName: "y", Expression: "secret"},
			}},
		},
	}}}

	mockACS := &mocks.AccessControlServiceInterface{}
	enrichBlameForDraftScope(request.EmptyContext(nil), mockACS, draft, resp)

	blame := resp.Results[0].Decisions[model.AccessControlPolicyActionChannelWriteAccess].Blame
	assert.Equal(t, `user.attributes.Clearance == "Secret"`, blame[0].Expression)
	assert.Empty(t, blame[1].Expression)
	assert.Nil(t, blame[1].MergedRules)
	assert.Empty(t, blame[2].Expression)
	mockACS.AssertNotCalled(t, "GetPolicy", mock.Anything, mock.Anything)
}
