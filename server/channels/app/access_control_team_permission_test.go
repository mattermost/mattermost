// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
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
