// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestPluginV2ApprovalsPermissions(t *testing.T) {
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
	})

	ctx := context.Background()
	validSHA := strings.Repeat("a", 64)

	t.Run("basic user is denied on all endpoints", func(t *testing.T) {
		_, resp, err := th.Client.GetPluginV2Approvals(ctx)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = th.Client.GetPluginV2ApprovalHistory(ctx, "com.example.v2", "", 10)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = th.Client.ApprovePluginV2Permissions(ctx, "com.example.v2", &model.PluginV2ApproveRequest{
			PermissionsSHA256: validSHA,
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		resp, err = th.Client.RevokePluginV2Permissions(ctx, "com.example.v2", validSHA)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("read-only plugin admin can list but cannot approve or revoke", func(t *testing.T) {
		th.LoginSystemManager(t)
		th.AddPermissionToRole(t, model.PermissionSysconsoleReadPlugins.Id, model.SystemManagerRoleId)
		th.RemovePermissionFromRole(t, model.PermissionSysconsoleWritePlugins.Id, model.SystemManagerRoleId)

		list, resp, err := th.SystemManagerClient.GetPluginV2Approvals(ctx)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.NotNil(t, list)

		history, resp, err := th.SystemManagerClient.GetPluginV2ApprovalHistory(ctx, "com.example.v2", "", 10)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.NotNil(t, history)

		_, resp, err = th.SystemManagerClient.ApprovePluginV2Permissions(ctx, "com.example.v2", &model.PluginV2ApproveRequest{
			PermissionsSHA256: validSHA,
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		resp, err = th.SystemManagerClient.RevokePluginV2Permissions(ctx, "com.example.v2", validSHA)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("plugins disabled returns 501", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Enable = false
		})
		defer th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.PluginSettings.Enable = true
		})

		_, resp, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		_, resp, err = th.SystemAdminClient.GetPluginV2ApprovalHistory(ctx, "com.example.v2", "", 10)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.v2", &model.PluginV2ApproveRequest{
			PermissionsSHA256: validSHA,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		resp, err = th.SystemAdminClient.RevokePluginV2Permissions(ctx, "com.example.v2", validSHA)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})
}

func TestPluginV2ApprovalsLifecycle(t *testing.T) {
	pluginDir := t.TempDir()
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.Directory = pluginDir
		*cfg.PluginSettings.ClientDirectory = t.TempDir()
	}).InitBasic(t)

	manifest := &model.Manifest{
		Id:              "com.example.installed-priv-v2",
		Name:            "Installed Privileged V2",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes:      []string{"posts:read"},
			DatabaseAccess: contract.DatabaseAccessAllTables,
			Privileged:     true,
			Justifications: map[string]string{"posts:read": "Looks up a message for an issue.", "database_access": "Builds reports from message history."},
		},
	}
	bundleDir := filepath.Join(pluginDir, manifest.Id)
	require.NoError(t, os.MkdirAll(bundleDir, 0o755))
	manifestBytes, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), manifestBytes, 0o600))

	ctx := context.Background()
	status := func(t *testing.T) *model.PluginV2ApprovalStatus {
		t.Helper()
		list, resp, listErr := th.SystemAdminClient.GetPluginV2Approvals(ctx)
		require.NoError(t, listErr)
		CheckOKStatus(t, resp)
		require.Len(t, list, 1)
		return list[0]
	}

	pending := status(t)
	assert.True(t, pending.Installed)
	assert.Equal(t, manifest.Name, pending.Name)
	assert.Equal(t, string(contract.TierPrivileged), pending.RiskTier)
	assert.Equal(t, model.PluginV2ApprovalStatePending, pending.State)
	assert.Equal(t, model.PluginV2BlockedPrivilegedDisabled, pending.BlockedReason)
	require.Len(t, pending.Permissions, 2)
	assert.Equal(t, "database_access", pending.Permissions[0].Key)
	assert.Equal(t, []string{contract.DatabaseAccessAllTables}, pending.Permissions[0].Values)
	assert.Equal(t, "Builds reports from message history.", pending.Permissions[0].Justification)

	resp, err := th.SystemAdminClient.EnablePlugin(ctx, manifest.Id)
	CheckErrorID(t, err, "api.plugin.approval.privileged_disabled.app_error")
	CheckForbiddenStatus(t, resp)

	req := &model.PluginV2ApproveRequest{PermissionsSHA256: pending.PermissionsSHA256, ReviewDigest: pending.ReviewDigest, ConfirmPluginID: manifest.Id}
	_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, req)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true)
	})

	resp, err = th.SystemAdminClient.EnablePlugin(ctx, manifest.Id)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
	appErr, ok := err.(*model.AppError)
	require.True(t, ok)
	assert.Equal(t, manifest.Id, appErr.Props[model.PluginConsentPropPluginID])

	withoutID := *req
	withoutID.ConfirmPluginID = ""
	_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, &withoutID)
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	// Concurrent approvals of the same version count as one decision.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_, _, approveErr := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, req)
			assert.NoError(t, approveErr)
		})
		wg.Go(func() {
			_, _, listErr := th.SystemAdminClient.GetPluginV2Approvals(ctx)
			assert.NoError(t, listErr)
		})
	}
	wg.Wait()

	approved := status(t)
	assert.Equal(t, model.PluginV2ApprovalStateApproved, approved.State)
	assert.True(t, approved.Allowed)
	assert.Equal(t, th.SystemAdminUser.Username, approved.ApprovedByUsername)
	assert.Equal(t, 1, approved.HistoryCount)

	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(false) })
	turnedOff := status(t)
	assert.Equal(t, model.PluginV2ApprovalStateApproved, turnedOff.State, "the setting does not take the approval away")
	assert.Equal(t, model.PluginV2BlockedPrivilegedDisabled, turnedOff.BlockedReason)
	assert.False(t, turnedOff.Allowed)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true) })

	resp, err = th.SystemAdminClient.RevokePluginV2Permissions(ctx, manifest.Id, "")
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	revoked := status(t)
	assert.Equal(t, model.PluginV2ApprovalStateRevoked, revoked.State)
	assert.Equal(t, th.SystemAdminUser.Username, revoked.RevokedByUsername)

	resp, err = th.SystemAdminClient.EnablePlugin(ctx, manifest.Id)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	history, resp, err := th.SystemAdminClient.GetPluginV2ApprovalHistory(ctx, manifest.Id, "", 10)
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	require.Len(t, history, 2)
	assert.Equal(t, contract.ApprovalEventRevoked, history[0].Event)
	assert.Equal(t, contract.ApprovalEventApproved, history[1].Event)
	assert.Equal(t, contract.SignOffTypedPluginID, history[1].SignOff)
	assert.Equal(t, "Builds reports from message history.", history[1].Permissions[0].Justification)
}

func TestPluginV2PrivilegedPluginsTurnedOff(t *testing.T) {
	pluginDir := t.TempDir()
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.Directory = pluginDir
		*cfg.PluginSettings.ClientDirectory = t.TempDir()
	})
	ctx := context.Background()
	allow := func(v bool) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(v) })
	}

	for id, perms := range map[string]*model.ManifestPermissions{
		"com.example.scope-only": {
			APIScopes:      []string{"files:read_all_bypass_membership"},
			Justifications: map[string]string{"files:read_all_bypass_membership": "Exports every file for legal review."},
		},
		"com.example.all-tables": {
			DatabaseAccess: contract.DatabaseAccessAllTables,
			Justifications: map[string]string{"database_access": "Builds reports from message history."},
		},
	} {
		t.Run(id, func(t *testing.T) {
			manifest := &model.Manifest{Id: id, Name: id, Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Permissions: perms}
			require.NoError(t, os.MkdirAll(filepath.Join(pluginDir, id), 0o755))
			raw, err := json.Marshal(manifest)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(pluginDir, id, "plugin.json"), raw, 0o600))
			list, _, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
			require.NoError(t, err)
			i := slices.IndexFunc(list, func(st *model.PluginV2ApprovalStatus) bool { return st.PluginID == id })
			require.GreaterOrEqual(t, i, 0)
			unconfirmed := &model.PluginV2ApproveRequest{PermissionsSHA256: list[i].PermissionsSHA256, ReviewDigest: list[i].ReviewDigest}
			confirmed := *unconfirmed
			confirmed.ConfirmPluginID = id

			allow(false)
			_, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, &confirmed)
			CheckErrorID(t, err, "api.plugin.approval.privileged_disabled.app_error")
			CheckForbiddenStatus(t, resp)

			allow(true)
			_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, unconfirmed)
			CheckErrorID(t, err, "api.plugin.approval.confirm_mismatch.app_error")
			CheckBadRequestStatus(t, resp)
			_, _, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, &confirmed)
			require.NoError(t, err)

			allow(false)
			resp, err = th.SystemAdminClient.EnablePlugin(ctx, id)
			CheckErrorID(t, err, "api.plugin.approval.privileged_disabled.app_error")
			CheckForbiddenStatus(t, resp)
		})
	}
}

// The version is uploaded but not installed, so the server knows it only by its pending approval.
func TestPluginV2ApproveUsesTheRecordedTier(t *testing.T) {
	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
	})
	ctx := context.Background()
	const pluginID = "com.example.upgrade"
	mp := contract.ManifestPermissions{PluginID: pluginID, Scopes: []string{"files:read_all_bypass_membership"}}
	_, _, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
	require.NoError(t, err)
	require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          pluginID,
		PermissionsSHA256: mp.PermissionsSHA256(),
		State:             contract.ApprovalStatePending,
		Tier:              contract.ClassifyRiskTier(mp),
		Permissions:       mp,
		Justifications:    map[string]string{"files:read_all_bypass_membership": "Exports every file for legal review."},
		RequestedAt:       time.Now().UTC(),
	}))
	list, _, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)

	approve := func(confirmID string) error {
		body := fmt.Sprintf(`{"permissions_sha256":%q,"review_digest":%q,"confirm_plugin_id":%q,"tier":"elevated","isolation_level":"none","privileged_acknowledged":true}`, mp.PermissionsSHA256(), list[0].ReviewDigest, confirmID)
		r, err := th.SystemAdminClient.DoAPIPost(ctx, "/plugins/"+pluginID+"/approvals", body)
		if r != nil {
			_ = r.Body.Close()
		}
		return err
	}

	CheckErrorID(t, approve(pluginID), "api.plugin.approval.privileged_disabled.app_error")
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true) })
	CheckErrorID(t, approve(""), "api.plugin.approval.confirm_mismatch.app_error")
	require.False(t, th.Server.PluginV2ConsentEvaluator().Evaluate(contract.SurfaceSystemConsole, mp).Allowed)

	require.NoError(t, approve(pluginID))
	require.True(t, th.Server.PluginV2ConsentEvaluator().Evaluate(contract.SurfaceSystemConsole, mp).Allowed)
}
