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
		{PluginID: "com.example.a", ApprovalState: "auto_allowed", Allowed: true, RiskTier: "standard", PermissionsSHA256: "aa", Scopes: []string{"config:site"}},
		{PluginID: "com.example.b", ApprovalState: "pending", RiskTier: "privileged", DatabaseAccess: "all_tables", PermissionsSHA256: "bb", Reason: "needs approval",
			HookFailPolicies: map[string]string{"OnSAMLLogin": "fail_open", "ConfigurationWillBeSaved": "fail_closed"}},
	}

	s.Run("plain", func() {
		printer.Clean()
		s.client.EXPECT().GetPluginV2Approvals(context.TODO()).Return(approvals, &model.Response{}, nil).Times(1)
		s.Require().NoError(pluginApprovalsListCmdF(s.client, newTestCmd(s.T(), PluginApprovalsListCmd), nil))
		s.Require().Equal([]any{
			"com.example.a: state=auto_allowed allowed=true tier=standard database_access=none hash=aa scopes=[config:site]",
			`com.example.b: state=pending allowed=false tier=privileged database_access=all_tables hash=bb scopes=[] hook_fail_policies=[ConfigurationWillBeSaved=fail_closed,OnSAMLLogin=fail_open] reason="needs approval"`,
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
	s.Run("sends the reviewed hash and the acknowledgement", func() {
		printer.Clean()
		s.client.EXPECT().ApprovePluginV2Permissions(context.TODO(), "com.example.a", &model.PluginV2ApproveRequest{
			PermissionsSHA256:      "aa",
			PrivilegedAcknowledged: true,
		}).Return(&model.PluginV2ApprovalStatus{PluginID: "com.example.a", PermissionsSHA256: "aa"}, &model.Response{}, nil).Times(1)

		cmd := newTestCmd(s.T(), PluginApprovalsApproveCmd)
		s.Require().NoError(cmd.Flags().Set("hash", "aa"))
		s.Require().NoError(cmd.Flags().Set("acknowledge-privileged", "true"))
		s.Require().NoError(pluginApprovalsApproveCmdF(s.client, cmd, []string{"com.example.a"}))
		s.Require().Equal([]any{"Approved permissions aa for plugin: com.example.a"}, printer.GetLines())
	})

	s.Run("refuses an empty hash", func() {
		cmd := newTestCmd(s.T(), PluginApprovalsApproveCmd)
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
