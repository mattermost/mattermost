// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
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

		_, resp, err = th.Client.ApprovePluginV2Permissions(ctx, "com.example.v2", &model.PluginV2ApproveRequest{
			PermissionsSHA256: validSHA,
			Tier:              string(contract.TierElevated),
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

		_, resp, err = th.SystemManagerClient.ApprovePluginV2Permissions(ctx, "com.example.v2", &model.PluginV2ApproveRequest{
			PermissionsSHA256: validSHA,
			Tier:              string(contract.TierElevated),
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
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true)
	})

	ctx := context.Background()

	t.Run("validation errors", func(t *testing.T) {
		// Uninstalled plugin without SHA fails with 400.
		_, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.missing", &model.PluginV2ApproveRequest{})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		// Invalid SHA length fails with 400.
		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.missing", &model.PluginV2ApproveRequest{
			PermissionsSHA256: "not-a-sha",
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		// Invalid risk tier fails with 400.
		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.missing", &model.PluginV2ApproveRequest{
			PermissionsSHA256: strings.Repeat("b", 64),
			Tier:              "bogus",
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		// Privileged (critical + shared) without acknowledgement fails with 400.
		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.priv", &model.PluginV2ApproveRequest{
			PermissionsSHA256:      strings.Repeat("c", 64),
			Tier:                   string(contract.TierCritical),
			IsolationLevel:         string(contract.IsolationShared),
			PrivilegedAcknowledged: false,
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("pre-approve elevated and privileged plugins then revoke", func(t *testing.T) {
		elevatedSHA := strings.Repeat("1", 64)
		privSHA := strings.Repeat("2", 64)

		st, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.elevated", &model.PluginV2ApproveRequest{
			PermissionsSHA256: elevatedSHA,
			Tier:              string(contract.TierElevated),
			IsolationLevel:    string(contract.IsolationIsolated),
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Equal(t, "com.example.elevated", st.PluginID)
		assert.Equal(t, elevatedSHA, st.PermissionsSHA256)
		assert.Equal(t, string(contract.TierElevated), st.RiskTier)
		assert.Equal(t, model.PluginV2ApprovalStateApproved, st.ApprovalState)
		assert.True(t, st.Allowed)
		assert.Equal(t, th.SystemAdminUser.Id, st.ApprovedBy)

		privSt, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.priv", &model.PluginV2ApproveRequest{
			PermissionsSHA256:      privSHA,
			Tier:                   string(contract.TierCritical),
			IsolationLevel:         string(contract.IsolationShared),
			PrivilegedAcknowledged: true,
		})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.True(t, privSt.Privileged)
		assert.True(t, privSt.PrivilegedAcknowledged)
		assert.Equal(t, contract.PrivilegedConsentWarning, privSt.PrivilegedWarning)
		assert.Equal(t, model.PluginV2ApprovalStateApproved, privSt.ApprovalState)

		list, resp, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		byID := make(map[string]*model.PluginV2ApprovalStatus)
		for _, item := range list {
			byID[item.PluginID] = item
		}
		require.Contains(t, byID, "com.example.elevated")
		require.Contains(t, byID, "com.example.priv")
		assert.Equal(t, model.PluginV2ApprovalStateApproved, byID["com.example.elevated"].ApprovalState)
		assert.Equal(t, model.PluginV2ApprovalStateApproved, byID["com.example.priv"].ApprovalState)

		// Revoke elevated plugin approval.
		resp, err = th.SystemAdminClient.RevokePluginV2Permissions(ctx, "com.example.elevated", elevatedSHA)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		list, resp, err = th.SystemAdminClient.GetPluginV2Approvals(ctx)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		for _, item := range list {
			if item.PluginID == "com.example.elevated" {
				assert.Equal(t, model.PluginV2ApprovalStateRevoked, item.ApprovalState)
				assert.True(t, item.Revoked)
				assert.False(t, item.Allowed)
			}
			if item.PluginID == "com.example.priv" {
				assert.Equal(t, model.PluginV2ApprovalStateApproved, item.ApprovalState)
			}
		}
	})
}

func TestPluginV2ApprovalsWithInstalledManifestAndRace(t *testing.T) {
	pluginDir := t.TempDir()
	clientDir := t.TempDir()

	th := SetupConfig(t, func(cfg *model.Config) {
		*cfg.PluginSettings.Enable = true
		*cfg.PluginSettings.Directory = pluginDir
		*cfg.PluginSettings.ClientDirectory = clientDir
	})

	manifest := &model.Manifest{
		Id:              "com.example.installed-priv-v2",
		Name:            "Installed Privileged V2",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Permissions: &model.ManifestPermissions{
			APIScopes:    []string{"posts:read", "db:privileged"},
			DatabaseTier: contract.DatabaseTierPrivileged,
			Privileged:   true,
		},
	}

	bundleDir := filepath.Join(pluginDir, manifest.Id)
	require.NoError(t, os.MkdirAll(bundleDir, 0o755))
	manifestBytes, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), manifestBytes, 0o600))

	ctx := context.Background()
	expectedSHA := app.ManifestPermissionsFromModel(manifest).PermissionsSHA256()

	// Installed manifest appears in GET /api/v4/plugins/v2/approvals as pending critical/privileged.
	list, resp, err := th.SystemAdminClient.GetPluginV2Approvals(ctx)
	require.NoError(t, err)
	CheckOKStatus(t, resp)

	var found *model.PluginV2ApprovalStatus
	for _, item := range list {
		if item.PluginID == manifest.Id {
			found = item
			break
		}
	}
	require.NotNil(t, found, "installed v2 plugin should appear in approvals list")
	assert.True(t, found.Installed)
	assert.Equal(t, manifest.Name, found.Name)
	assert.Equal(t, expectedSHA, found.PermissionsSHA256)
	assert.Equal(t, string(contract.TierCritical), found.RiskTier)
	assert.True(t, found.Privileged)
	assert.Equal(t, contract.PrivilegedConsentWarning, found.PrivilegedWarning)
	assert.Equal(t, model.PluginV2ApprovalStatePending, found.ApprovalState)
	assert.False(t, found.Allowed)

	// EnablePlugin is blocked by consent before approval.
	resp, err = th.SystemAdminClient.EnablePlugin(ctx, manifest.Id)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	// Privileged approval is blocked with 403 while AllowPrivilegedPlugins is false.
	_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, &model.PluginV2ApproveRequest{
		PrivilegedAcknowledged: true,
	})
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	// Enable AllowPrivilegedPlugins policy so explicit-ack tests proceed.
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true)
	})

	// Approving without PrivilegedAcknowledged fails with 400.
	_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, &model.PluginV2ApproveRequest{
		PrivilegedAcknowledged: false,
	})
	require.Error(t, err)
	CheckBadRequestStatus(t, resp)

	// Approving with PrivilegedAcknowledged derives SHA from manifest and transitions to approved.
	approved, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, &model.PluginV2ApproveRequest{
		PrivilegedAcknowledged: true,
	})
	require.NoError(t, err)
	CheckOKStatus(t, resp)
	assert.Equal(t, expectedSHA, approved.PermissionsSHA256)
	assert.Equal(t, model.PluginV2ApprovalStateApproved, approved.ApprovalState)
	assert.True(t, approved.Allowed)
	assert.True(t, approved.PrivilegedAcknowledged)

	// Concurrent reads and approval writes should be race-free.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				_, _, _ = th.SystemAdminClient.GetPluginV2Approvals(ctx)
			} else {
				_, _, _ = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, manifest.Id, &model.PluginV2ApproveRequest{
					PermissionsSHA256:      expectedSHA,
					PrivilegedAcknowledged: true,
				})
			}
		}(i)
	}
	wg.Wait()

	// Revoking transitions state to revoked and blocks EnablePlugin again.
	resp, err = th.SystemAdminClient.RevokePluginV2Permissions(ctx, manifest.Id, "")
	require.NoError(t, err)
	CheckOKStatus(t, resp)

	resp, err = th.SystemAdminClient.EnablePlugin(ctx, manifest.Id)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)
}
