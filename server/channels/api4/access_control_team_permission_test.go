// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
)

// teamPermissionTestConfig turns on team permission policies with masking off, so the
// tests below exercise the save path rather than value masking.
func teamPermissionTestConfig(cfg *model.Config) {
	cfg.FeatureFlags.AttributeValueMasking = false
	cfg.FeatureFlags.TeamPermissionPolicies = true
}

// storeBackedPolicyService stands in for the enterprise policy service: it validates a
// saved policy as SavePolicy does (IsValid, the v0.3 → v0.4 bump of a channel policy
// that gains a permission rule) and keeps it in the real store, so a save round-trips.
// A requester satisfies an expression when satisfies(expression) is true.
func storeBackedPolicyService(t *testing.T, th *TestHelper, satisfies func(expression string) bool) *mocks.AccessControlServiceInterface {
	t.Helper()
	require.True(t, th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced)))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})
	th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)

	m := newMockAccessControlService()
	th.App.Srv().Channels().AccessControl = m
	t.Cleanup(func() {
		th.App.Srv().Channels().AccessControl = nil
		th.App.Srv().SetLicense(nil)
	})

	m.On("GetPolicy", mock.Anything, mock.Anything).Return(func(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError) {
		policy, err := th.App.Srv().Store().AccessControlPolicy().Get(rctx, id)
		if err != nil {
			if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
				return nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusNotFound)
			}
			return nil, model.NewAppError("GetPolicy", "app.pap.get_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		return policy, nil
	}).Maybe()
	m.On("SavePolicy", mock.Anything, mock.Anything).Return(func(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError) {
		if policy.Type == model.AccessControlPolicyTypeChannel && policy.Version == model.AccessControlPolicyVersionV0_3 && policy.HasPermissionRuleAction() {
			policy.Version = model.AccessControlPolicyVersionV0_4
		}
		if appErr := policy.IsValid(); appErr != nil {
			return nil, appErr
		}
		saved, err := th.App.Srv().Store().AccessControlPolicy().Save(rctx, policy)
		if err != nil {
			return nil, model.NewAppError("SavePolicy", "app.pap.save_policy.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		return saved, nil
	}).Maybe()
	m.On("QueryUsersForExpression", mock.Anything, mock.Anything, mock.Anything).Return(func(_ request.CTX, expression string, opts model.SubjectSearchOptions) ([]*model.User, int64, *model.AppError) {
		if satisfies(expression) {
			return []*model.User{{Id: opts.SubjectID}}, 1, nil
		}
		return []*model.User{}, 0, nil
	}).Maybe()
	m.On("ExpressionToVisualAST", mock.Anything, mock.Anything).Return(&model.VisualExpression{}, nil).Maybe()
	return m
}

func putPolicy(t *testing.T, client *model.Client4, policy *model.AccessControlPolicy) *model.AppError {
	t.Helper()
	r, err := client.DoAPIPutJSON(context.Background(), "/access_control_policies", policy)
	if r != nil {
		defer r.Body.Close()
	}
	if err == nil {
		return nil
	}
	var appErr *model.AppError
	require.True(t, errors.As(err, &appErr), "unexpected error %v", err)
	return appErr
}

func teamPermissionRule(name, role, expression string, actions ...string) model.AccessControlPolicyRule {
	return model.AccessControlPolicyRule{Name: name, Role: role, Expression: expression, Actions: actions}
}

func storedTeamPolicy(t *testing.T, th *TestHelper, teamID string) *model.AccessControlPolicy {
	t.Helper()
	policy, err := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, teamID)
	require.NoError(t, err)
	return policy
}

func TestCreateAccessControlPolicyTeamPermissionRules(t *testing.T) {
	clearFeatureFlagEnv(t)
	th := SetupConfig(t, teamPermissionTestConfig).InitBasic(t)

	// The team admin satisfies every expression but ones naming "Restricted".
	storeBackedPolicyService(t, th, func(expression string) bool { return !strings.Contains(expression, "Restricted") })
	makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)

	parent := &model.AccessControlPolicy{
		ID:      model.NewId(),
		Name:    "Parent",
		Type:    model.AccessControlPolicyTypeParent,
		Version: model.AccessControlPolicyVersionV0_3,
		Rules:   []model.AccessControlPolicyRule{{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: `user.attributes.Program == "ALPHA"`}},
	}
	_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, parent)
	require.NoError(t, err)

	membership := model.AccessControlPolicyRule{
		Actions:    []string{model.AccessControlPolicyActionMembership},
		Expression: `user.attributes.Program == "ALPHA"`,
		Metadata:   map[string]any{model.AccessControlRuleMetadataAutoAdd: model.AccessControlAutoAddAlways},
	}
	posting := teamPermissionRule("Channel posting", model.TeamUserRoleId, `user.attributes.Clearance == "Secret"`, model.AccessControlPolicyActionChannelWriteAccess)

	// resetTeamPolicy stores the team's policy as an earlier membership save left it.
	resetTeamPolicy := func(t *testing.T, rules ...model.AccessControlPolicyRule) {
		t.Helper()
		_ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, th.BasicTeam.Id)
		version := model.AccessControlPolicyVersionV0_3
		for _, r := range rules {
			if model.IsPermissionAction(r.Actions[0]) {
				version = model.AccessControlPolicyVersionV0_4
			}
		}
		_, err := th.App.Srv().Store().AccessControlPolicy().Save(th.Context, &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Name:    th.BasicTeam.DisplayName,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: version,
			Imports: []string{parent.ID},
			Rules:   rules,
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, th.BasicTeam.Id) })
	}

	teamPolicy := func(rules ...model.AccessControlPolicyRule) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Name:    th.BasicTeam.DisplayName,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_4,
			Rules:   rules,
		}
	}

	t.Run("a team admin saves a team permission rule", func(t *testing.T) {
		resetTeamPolicy(t, membership)

		require.Nil(t, putPolicy(t, th.Client, teamPolicy(membership, posting)))

		stored := storedTeamPolicy(t, th, th.BasicTeam.Id)
		assert.Equal(t, model.AccessControlPolicyVersionV0_4, stored.Version)
		assert.Equal(t, []string{parent.ID}, stored.Imports, "the imports are kept")
		require.Len(t, stored.Rules, 2)
		assert.Equal(t, membership.Expression, stored.MembershipRule().Expression)
		assert.Equal(t, model.AccessControlAutoAddAlways, stored.AutoAddMode(), "the membership rule's metadata is kept")

		// Team admins read their team's policy through the team route.
		r, err := th.Client.DoAPIGet(context.Background(), "/teams/"+th.BasicTeam.Id+"/access_control/policy", "")
		require.NoError(t, err)
		defer r.Body.Close()
		var got struct {
			Policy *model.AccessControlPolicy `json:"policy"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		require.NotNil(t, got.Policy)
		var names []string
		for _, rule := range got.Policy.Rules {
			names = append(names, rule.Name)
		}
		assert.Contains(t, names, posting.Name, "GET returns the permission rule")
	})

	t.Run("a v0.3 team policy gaining a permission rule is stored as v0.4", func(t *testing.T) {
		resetTeamPolicy(t, membership)
		req := teamPolicy(membership, posting)
		req.Version = model.AccessControlPolicyVersionV0_3

		require.Nil(t, putPolicy(t, th.Client, req))
		assert.Equal(t, model.AccessControlPolicyVersionV0_4, storedTeamPolicy(t, th, th.BasicTeam.Id).Version)
	})

	t.Run("the membership tab's save keeps the permission rules", func(t *testing.T) {
		resetTeamPolicy(t, membership, posting)

		// buildRulesWithMembership: the new membership rule first, every other rule unchanged.
		newMembership := membership
		newMembership.Expression = `user.attributes.Program == "BRAVO"`
		require.Nil(t, putPolicy(t, th.Client, teamPolicy(newMembership, posting)))

		stored := storedTeamPolicy(t, th, th.BasicTeam.Id)
		assert.Equal(t, newMembership.Expression, stored.MembershipRule().Expression)
		require.Len(t, stored.Rules, 2)
		assert.Equal(t, posting.Name, stored.Rules[1].Name)
	})

	t.Run("bad team rules are rejected with 400", func(t *testing.T) {
		resetTeamPolicy(t, membership)
		for name, rules := range map[string][]model.AccessControlPolicyRule{
			"channel role": {teamPermissionRule("Rule", model.ChannelUserRoleId, "true", model.AccessControlPolicyActionChannelWriteAccess)},
			"no name":      {teamPermissionRule("", model.TeamUserRoleId, "true", model.AccessControlPolicyActionChannelWriteAccess)},
			"duplicate names": {
				teamPermissionRule("Rule", model.TeamUserRoleId, "true", model.AccessControlPolicyActionChannelWriteAccess),
				teamPermissionRule("Rule", model.TeamGuestRoleId, "true", model.AccessControlPolicyActionUploadFileAttachment),
			},
			"membership and permission in one rule": {teamPermissionRule("Rule", model.TeamUserRoleId, "true", model.AccessControlPolicyActionMembership, model.AccessControlPolicyActionChannelWriteAccess)},
			"action outside the six":                {teamPermissionRule("Rule", model.TeamUserRoleId, "true", "create_post")},
		} {
			t.Run(name, func(t *testing.T) {
				appErr := putPolicy(t, th.Client, teamPolicy(append([]model.AccessControlPolicyRule{membership}, rules...)...))
				require.NotNil(t, appErr)
				assert.Equal(t, http.StatusBadRequest, appErr.StatusCode, appErr.Id)
				assert.Len(t, storedTeamPolicy(t, th, th.BasicTeam.Id).Rules, 1, "nothing is stored")
			})
		}
	})

	t.Run("a team role on a channel policy is rejected with 400", func(t *testing.T) {
		appErr := putPolicy(t, th.SystemAdminClient, &model.AccessControlPolicy{
			ID:      th.BasicPrivateChannel.Id,
			Type:    model.AccessControlPolicyTypeChannel,
			Version: model.AccessControlPolicyVersionV0_4,
			Rules:   []model.AccessControlPolicyRule{teamPermissionRule("Rule", model.TeamUserRoleId, "true", model.AccessControlPolicyActionUploadFileAttachment)},
		})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Equal(t, "model.access_policy.is_valid.rule_role.app_error", appErr.Id)
	})

	t.Run("scoped or team-role permission rows are rejected with 400", func(t *testing.T) {
		permissionRow := func() *model.AccessControlPolicy {
			return &model.AccessControlPolicy{
				ID:      model.NewId(),
				Name:    "Uploads",
				Type:    model.AccessControlPolicyTypePermission,
				Version: model.AccessControlPolicyVersionV0_3,
				Roles:   []string{model.SystemUserRoleId},
				Rules:   []model.AccessControlPolicyRule{{Actions: []string{model.AccessControlPolicyActionUploadFileAttachment}, Expression: "true"}},
			}
		}

		scoped := permissionRow()
		scoped.Scope = model.AccessControlPolicyScopeTeam
		scoped.ScopeID = th.BasicTeam.Id
		appErr := putPolicy(t, th.SystemAdminClient, scoped)
		require.NotNil(t, appErr)
		assert.Equal(t, "model.access_policy.is_valid.permission_scope.app_error", appErr.Id)

		teamRole := permissionRow()
		teamRole.Roles = []string{model.TeamUserRoleId}
		appErr = putPolicy(t, th.SystemAdminClient, teamRole)
		require.NotNil(t, appErr)
		assert.Equal(t, "model.access_policy.is_valid.permission_team_role.app_error", appErr.Id)
	})

	t.Run("another team's policy is untouchable", func(t *testing.T) {
		other := th.CreateTeamWithClient(t, th.SystemAdminClient)
		appErr := putPolicy(t, th.Client, &model.AccessControlPolicy{
			ID:      other.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_4,
			Rules:   []model.AccessControlPolicyRule{posting},
		})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		_, err := th.App.Srv().Store().AccessControlPolicy().Get(th.Context, other.Id)
		require.Error(t, err, "nothing was stored for the other team")
	})

	t.Run("a team admin can't save a permission row", func(t *testing.T) {
		appErr := putPolicy(t, th.Client, &model.AccessControlPolicy{
			ID:      model.NewId(),
			Name:    "Uploads",
			Type:    model.AccessControlPolicyTypePermission,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules:   []model.AccessControlPolicyRule{{Actions: []string{model.AccessControlPolicyActionUploadFileAttachment}, Expression: "true"}},
		})
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("a team admin still can't save a membership rule they fail", func(t *testing.T) {
		resetTeamPolicy(t, membership)
		failing := membership
		failing.Expression = `user.attributes.Clearance == "Restricted"`

		appErr := putPolicy(t, th.Client, teamPolicy(failing))
		require.NotNil(t, appErr)
		assert.Equal(t, "app.team.access_policies.self_exclusion.app_error", appErr.Id)
		assert.Equal(t, membership.Expression, storedTeamPolicy(t, th, th.BasicTeam.Id).MembershipRule().Expression)
	})

	t.Run("with the flag off", func(t *testing.T) {
		updateTestFeatureFlags(t, th, func(cfg *model.Config) { cfg.FeatureFlags.TeamPermissionPolicies = false })
		t.Cleanup(func() {
			updateTestFeatureFlags(t, th, func(cfg *model.Config) { cfg.FeatureFlags.TeamPermissionPolicies = true })
		})
		const disabled = "api.access_control_policy.team_permission_policies.feature_disabled"

		t.Run("adding a permission rule returns 501", func(t *testing.T) {
			resetTeamPolicy(t, membership)
			appErr := putPolicy(t, th.Client, teamPolicy(membership, posting))
			require.NotNil(t, appErr)
			assert.Equal(t, http.StatusNotImplemented, appErr.StatusCode)
			assert.Equal(t, disabled, appErr.Id)
		})

		t.Run("adding a permission rule returns 501 for a system admin", func(t *testing.T) {
			resetTeamPolicy(t, membership)
			appErr := putPolicy(t, th.SystemAdminClient, teamPolicy(membership, posting))
			require.NotNil(t, appErr)
			assert.Equal(t, disabled, appErr.Id)
		})

		t.Run("changing a permission rule returns 501", func(t *testing.T) {
			resetTeamPolicy(t, membership, posting)
			changed := posting
			changed.Role = model.TeamGuestRoleId
			appErr := putPolicy(t, th.Client, teamPolicy(membership, changed))
			require.NotNil(t, appErr)
			assert.Equal(t, disabled, appErr.Id)
		})

		t.Run("removing a permission rule returns 200", func(t *testing.T) {
			resetTeamPolicy(t, membership, posting)
			require.Nil(t, putPolicy(t, th.Client, teamPolicy(membership)))
			assert.Len(t, storedTeamPolicy(t, th, th.BasicTeam.Id).Rules, 1)
		})

		t.Run("saving only the membership rule returns 200", func(t *testing.T) {
			resetTeamPolicy(t, membership, posting)
			newMembership := membership
			newMembership.Expression = `user.attributes.Program == "BRAVO"`
			require.Nil(t, putPolicy(t, th.Client, teamPolicy(newMembership, posting)))
			assert.Equal(t, newMembership.Expression, storedTeamPolicy(t, th, th.BasicTeam.Id).MembershipRule().Expression)
		})
	})
}

func TestTeamPermissionRulesLockout(t *testing.T) {
	clearFeatureFlagEnv(t)
	th := SetupConfig(t, teamPermissionTestConfig).InitBasic(t)

	// The team admin holds no Clearance: every expression naming "Secret" fails for them.
	storeBackedPolicyService(t, th, func(expression string) bool { return !strings.Contains(expression, "Secret") })
	makeTeamAdminAndLogin(t, th, th.TeamAdminUser, th.BasicTeam)

	const (
		secret = `user.attributes.Clearance == "Secret"`
		public = `user.attributes.Clearance == "Public"`
		read   = model.AccessControlPolicyActionChannelReadAccess
		write  = model.AccessControlPolicyActionChannelWriteAccess
	)
	membership := model.AccessControlPolicyRule{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"}
	adminsRead := teamPermissionRule("Team administrators read", model.TeamAdminRoleId, "true", read)
	membersReadSecret := teamPermissionRule("Members read", model.TeamUserRoleId, secret, read)

	save := func(t *testing.T, client *model.Client4, rules ...model.AccessControlPolicyRule) *model.AppError {
		t.Helper()
		t.Cleanup(func() { _ = th.App.Srv().Store().AccessControlPolicy().Delete(th.Context, th.BasicTeam.Id) })
		return putPolicy(t, client, &model.AccessControlPolicy{
			ID:      th.BasicTeam.Id,
			Type:    model.AccessControlPolicyTypeTeam,
			Version: model.AccessControlPolicyVersionV0_4,
			Rules:   append([]model.AccessControlPolicyRule{membership}, rules...),
		})
	}
	requireLockedOut := func(t *testing.T, appErr *model.AppError) {
		t.Helper()
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Equal(t, "app.pap.save_policy.self_exclusion", appErr.Id)
	}

	t.Run("a guest users rule the admin fails on write access saves", func(t *testing.T) {
		require.Nil(t, save(t, th.Client, teamPermissionRule("Guests post", model.TeamGuestRoleId, secret, write)))
	})

	t.Run("a members read rule the admin fails is blocked until a team administrators rule covers them", func(t *testing.T) {
		requireLockedOut(t, save(t, th.Client, membersReadSecret))
		require.Nil(t, save(t, th.Client, membersReadSecret, adminsRead))
	})

	t.Run("two members read rules, one the admin passes, save", func(t *testing.T) {
		require.Nil(t, save(t, th.Client, membersReadSecret, teamPermissionRule("Members read public", model.TeamUserRoleId, public, read)))
	})

	t.Run("a guest-users-only or bot-accounts-only read rule the admin satisfies is blocked", func(t *testing.T) {
		requireLockedOut(t, save(t, th.Client, teamPermissionRule("Guests read", model.TeamGuestRoleId, "true", read)))
		requireLockedOut(t, save(t, th.Client, teamPermissionRule("Bots read", model.AccessControlPolicyRoleSystemBot, public, read)))
	})

	t.Run("a members rule the admin fails with only write, file or burn-on-read actions saves", func(t *testing.T) {
		require.Nil(t, save(t, th.Client, teamPermissionRule("Members other", model.TeamUserRoleId, secret,
			write,
			model.AccessControlPolicyActionUploadFileAttachment,
			model.AccessControlPolicyActionDownloadFileAttachment,
			model.AccessControlPolicyActionCreateBurnOnReadPost,
		)))
	})

	t.Run("removing the team administrators read rule is checked", func(t *testing.T) {
		require.Nil(t, save(t, th.Client, membersReadSecret, adminsRead))
		requireLockedOut(t, save(t, th.Client, membersReadSecret))
		assert.Len(t, storedTeamPolicy(t, th, th.BasicTeam.Id).Rules, 3, "the blocked save changed nothing")

		require.Nil(t, save(t, th.Client, teamPermissionRule("Members read", model.TeamUserRoleId, public, read), adminsRead))
		require.Nil(t, save(t, th.Client, teamPermissionRule("Members read", model.TeamUserRoleId, public, read)))
	})

	t.Run("a team with a rank or graph rule still saves", func(t *testing.T) {
		require.Nil(t, save(t, th.Client,
			teamPermissionRule("Members read", model.TeamUserRoleId, `user.attributes.Rank >= "Captain"`, read),
			teamPermissionRule("Members unit", model.TeamUserRoleId, `user.attributes.Unit.isDescendantOf("North")`, write),
		))
	})

	t.Run("system admins are exempt", func(t *testing.T) {
		require.Nil(t, save(t, th.SystemAdminClient, membersReadSecret))
	})
}

func TestSimulateTeamPolicyDraftScope(t *testing.T) {
	th := setupMaskingOff(t).InitBasic(t)

	ok := th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	require.True(t, ok)
	updateTestFeatureFlags(t, th, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.PolicySimulation = true
		cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
	})
	defer updateTestFeatureFlags(t, th, restoreABACFeatureFlagDefaults)

	otherTeam := th.CreateTeamWithClient(t, th.SystemAdminClient)
	const otherTeamExpr = `user.attributes.Program == "OTHER"`
	const ownExpr = `user.attributes.Clearance == "Secret"`

	mockACS := newMockAccessControlService()
	mockACS.On("SimulatePolicyForUsers", mock.Anything, mock.Anything).Return(
		&model.PolicySimulationResponse{Results: []model.PolicySimulationUserResult{{
			User: &model.User{Id: th.BasicUser.Id},
			Decisions: map[string]model.PolicySimulationActionDecision{
				model.AccessControlPolicyActionChannelWriteAccess: {Blame: []model.PolicySimulationBlame{
					{Source: model.PolicySimulationBlameSourceTeamGovernedDeny, PolicyID: th.BasicTeam.Id, RuleName: "Channel posting"},
					{Source: model.PolicySimulationBlameSourceTeamGovernedDeny, PolicyID: otherTeam.Id, RuleName: "Other", Expression: otherTeamExpr},
				}},
			},
		}}},
		(*model.AppError)(nil),
	)
	th.App.Srv().Channels().AccessControl = mockACS

	th.AddPermissionToRole(t, model.PermissionManageTeamAccessRules.Id, model.TeamAdminRoleId)
	teamAdmin := th.CreateUser(t)
	makeTeamAdminAndLogin(t, th, teamAdmin, th.BasicTeam)
	defer th.LoginBasic(t)

	simulate := func(t *testing.T, client *model.Client4, policyID, teamID string) *http.Response {
		t.Helper()
		body, err := json.Marshal(model.PolicySimulationByUsersParams{
			Policy: &model.AccessControlPolicy{
				ID:      policyID,
				Type:    model.AccessControlPolicyTypeTeam,
				Version: model.AccessControlPolicyVersionV0_4,
				Rules: []model.AccessControlPolicyRule{{
					Name:       "Channel posting",
					Role:       model.TeamUserRoleId,
					Actions:    []string{model.AccessControlPolicyActionChannelWriteAccess},
					Expression: ownExpr,
				}},
			},
			Actions:         []string{model.AccessControlPolicyActionChannelWriteAccess},
			Users:           []model.PolicySimulationUserOverride{{UserID: th.BasicUser.Id}},
			TeamID:          teamID,
			EvaluationScope: model.PolicyEvaluationScopeAll,
		})
		require.NoError(t, err)
		resp, _ := client.DoAPIPost(context.Background(), "/access_control_policies/cel/simulate_users", string(body))
		require.NotNil(t, resp)
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	t.Run("team admin cannot simulate another team's draft under their own team id", func(t *testing.T) {
		resp := simulate(t, th.Client, otherTeam.Id, th.BasicTeam.Id)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("team admin cannot simulate under another team's id", func(t *testing.T) {
		resp := simulate(t, th.Client, otherTeam.Id, otherTeam.Id)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("team admin cannot simulate a team draft without a team id", func(t *testing.T) {
		resp := simulate(t, th.Client, th.BasicTeam.Id, "")
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		mockACS.AssertNotCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("own team draft simulates and governed-deny blame hides other teams' rules", func(t *testing.T) {
		resp := simulate(t, th.Client, th.BasicTeam.Id, th.BasicTeam.Id)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var out model.PolicySimulationResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
		require.Len(t, out.Results, 1)
		blame := out.Results[0].Decisions[model.AccessControlPolicyActionChannelWriteAccess].Blame
		require.Len(t, blame, 2)
		assert.Equal(t, ownExpr, blame[0].Expression, "the draft team's own rule is shown")
		assert.Empty(t, blame[1].Expression, "another team's rule must not leak")
		mockACS.AssertCalled(t, "SimulatePolicyForUsers", mock.Anything, mock.Anything)
	})

	t.Run("system admin is not limited to one team", func(t *testing.T) {
		resp := simulate(t, th.SystemAdminClient, otherTeam.Id, th.BasicTeam.Id)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})
}
