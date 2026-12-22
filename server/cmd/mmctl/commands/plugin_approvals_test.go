// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

func (s *MmctlUnitTestSuite) TestPluginApprovalsListCmd() {
	approvals := []*model.PluginV2ApprovalStatus{
		{PluginID: "com.example.a", Version: "1.0.0", State: model.PluginV2ApprovalStateApproved, Allowed: true, RiskTier: "standard", PermissionsSHA256: "aa", ReviewDigest: "a1", Permissions: []*model.PluginV2Permission{{Key: "config:site", Tier: "standard"}}},
		{PluginID: "com.example.b", Version: "2.0.0", State: model.PluginV2ApprovalStatePending, RiskTier: "privileged", PermissionsSHA256: "bb", ReviewDigest: "b1", BlockedReason: model.PluginV2BlockedPrivilegedDisabled, Permissions: []*model.PluginV2Permission{{Key: "database_access", Tier: "privileged", Values: []string{"all_tables"}, Justification: "Builds reports."}}},
	}

	s.Run("plain", func() {
		printer.Clean()
		s.client.EXPECT().GetPluginV2Approvals(context.TODO()).Return(approvals, &model.Response{}, nil).Times(1)
		s.Require().NoError(pluginApprovalsListCmdF(s.client, newTestCmd(s.T(), PluginApprovalsListCmd), nil))
		s.Require().Equal([]any{
			"com.example.a: version=1.0.0 state=approved allowed=true tier=standard hash=aa review_digest=a1\n  config:site: tier=standard",
			"com.example.b: version=2.0.0 state=pending allowed=false tier=privileged hash=bb review_digest=b1 blocked_reason=privileged_disabled\n  database_access: tier=privileged values=[all_tables] reason=\"Builds reports.\"",
		}, printer.GetLines())
	})

	s.Run("API error", func() {
		printer.Clean()
		s.client.EXPECT().GetPluginV2Approvals(context.TODO()).Return(nil, &model.Response{}, errors.New("boom")).Times(1)
		err := pluginApprovalsListCmdF(s.client, newTestCmd(s.T(), PluginApprovalsListCmd), nil)
		s.Require().EqualError(err, "unable to list plugin approvals: boom")
	})
}

func (s *MmctlUnitTestSuite) TestPluginApprovalsApproveCmd() {
	s.Run("sends what was reviewed and the confirmation", func() {
		printer.Clean()
		s.client.EXPECT().ApprovePluginV2Permissions(context.TODO(), "com.example.a", &model.PluginV2ApproveRequest{
			PermissionsSHA256: "aa",
			ReviewDigest:      "a1",
			ConfirmPluginID:   "com.example.a",
		}).Return(&model.PluginV2ApprovalStatus{PluginID: "com.example.a", PermissionsSHA256: "aa"}, &model.Response{}, nil).Times(1)

		cmd := newTestCmd(s.T(), PluginApprovalsApproveCmd)
		s.Require().NoError(cmd.Flags().Set("hash", "aa"))
		s.Require().NoError(cmd.Flags().Set("review-digest", "a1"))
		s.Require().NoError(cmd.Flags().Set("confirm-plugin-id", "com.example.a"))
		s.Require().NoError(pluginApprovalsApproveCmdF(s.client, cmd, []string{"com.example.a"}))
		s.Require().Equal([]any{"Approved permissions aa for plugin: com.example.a"}, printer.GetLines())
	})

	s.Run("refuses an empty hash or digest", func() {
		cmd := newTestCmd(s.T(), PluginApprovalsApproveCmd)
		s.Require().Error(pluginApprovalsApproveCmdF(s.client, cmd, []string{"com.example.a"}))
		s.Require().NoError(cmd.Flags().Set("hash", "aa"))
		s.Require().Error(pluginApprovalsApproveCmdF(s.client, cmd, []string{"com.example.a"}))
	})
}

func (s *MmctlUnitTestSuite) TestPluginApprovalsRevokeCmd() {
	s.Run("all approvals", func() {
		printer.Clean()
		s.client.EXPECT().RevokePluginV2Permissions(context.TODO(), "com.example.a", "").Return(&model.Response{}, nil).Times(1)
		s.Require().NoError(pluginApprovalsRevokeCmdF(s.client, newTestCmd(s.T(), PluginApprovalsRevokeCmd), []string{"com.example.a"}))
		s.Require().Equal([]any{"Revoked approval for plugin: com.example.a"}, printer.GetLines())
	})

	s.Run("an empty hash does not revoke everything", func() {
		cmd := newTestCmd(s.T(), PluginApprovalsRevokeCmd)
		s.Require().NoError(cmd.Flags().Set("hash", " "))
		s.Require().Error(pluginApprovalsRevokeCmdF(s.client, cmd, []string{"com.example.a"}))
	})
}

func (s *MmctlUnitTestSuite) TestPluginManifestHashCmd() {
	dir := s.T().TempDir()
	path := filepath.Join(dir, "plugin.json")
	s.Require().NoError(os.WriteFile(path, []byte(`{"id":"com.example.a","version":"1.0.0","protocol_version":2,"permissions":{"api_scopes":["posts:read"]}}`), 0600))
	other := filepath.Join(dir, "other.json")
	s.Require().NoError(os.WriteFile(other, []byte(`{}`), 0600))

	want := app.ManifestPermissionsFromModel(&model.Manifest{
		Id:              "com.example.a",
		ProtocolVersion: 2,
		Permissions:     &model.ManifestPermissions{APIScopes: []string{"posts:read"}},
	}).PermissionsSHA256()

	for _, arg := range []string{path, dir} {
		printer.Clean()
		s.Require().NoError(pluginManifestHashCmdF(nil, []string{arg}))
		s.Require().Equal([]any{want}, printer.GetLines())
	}
	s.Require().Error(pluginManifestHashCmdF(nil, []string{other}))
}
