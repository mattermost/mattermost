// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
)

func TestChannelAccessStrongerSignInRefusal(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
		cfg.FeatureFlags.ChannelPermissionActions = true
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})

	mockACS := installMockACS(t, th)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, model.AccessControlPolicyActionChannelReadAccess).Return(true, nil)
	mockACS.On("ActionHasPermissionPolicy", mock.Anything, mock.Anything).Return(false, nil)
	mockACS.On("AccessEvaluation", mock.Anything, channelReadAccessEvaluation).
		Return(model.NewStrongerSignInAccessDecision(), nil)
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: true}, nil)

	t.Run("refuses with the read access error, its reason and message", func(t *testing.T) {
		_, resp, err := th.Client.GetChannel(context.Background(), th.BasicChannel.Id)
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok, "expected an AppError, got %T", err)
		require.Equal(t, abacDeniedErrorID, appErr.Id, "clients already handle the per-action id")
		require.Equal(t, string(model.AccessDecisionReasonStrongerSignIn), appErr.Props[model.AccessDecisionContextKeyReason])
		require.Contains(t, appErr.Message, "stronger sign-in")
	})

	t.Run("tells the client in the render decision", func(t *testing.T) {
		result, _, err := th.Client.SearchAccessControlDecisionActions(context.Background(), model.ActionSearchRequest{
			Resource: model.Resource{Type: model.AccessControlPolicyTypeChannel, ID: th.BasicChannel.Id},
			Actions:  []string{model.AccessControlPolicyActionChannelReadAccess},
		})
		require.NoError(t, err)
		decision := result.Decisions[model.AccessControlPolicyActionChannelReadAccess]
		require.False(t, decision.Allowed)
		require.Equal(t, model.RenderDecisionReasonStrongerSignIn, decision.Reason)
	})
}
