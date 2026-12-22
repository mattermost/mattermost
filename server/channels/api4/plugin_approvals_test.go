// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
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
	recordPending := func(t *testing.T, pluginID, sha string, tier contract.RiskTier, isolation contract.IsolationLevel) {
		require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
			PluginID: pluginID, PermissionsSHA256: sha, State: contract.ApprovalStatePending, Tier: tier, IsolationLevel: isolation,
		}))
	}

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

		// A hash the server has never seen fails with 404.
		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.missing", &model.PluginV2ApproveRequest{
			PermissionsSHA256: strings.Repeat("b", 64),
		})
		CheckErrorID(t, err, "api.plugin.approval.unknown_sha.app_error")
		CheckNotFoundStatus(t, resp)

		// Privileged without acknowledgement fails with 400.
		recordPending(t, "com.example.unacked", strings.Repeat("c", 64), contract.TierPrivileged, contract.IsolationShared)
		_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.unacked", &model.PluginV2ApproveRequest{
			PermissionsSHA256:      strings.Repeat("c", 64),
			PrivilegedAcknowledged: false,
		})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("pre-approve elevated and privileged plugins then revoke", func(t *testing.T) {
		elevatedSHA := strings.Repeat("1", 64)
		privSHA := strings.Repeat("2", 64)
		recordPending(t, "com.example.elevated", elevatedSHA, contract.TierElevated, contract.IsolationIsolated)
		recordPending(t, "com.example.priv", privSHA, contract.TierPrivileged, contract.IsolationShared)

		st, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, "com.example.elevated", &model.PluginV2ApproveRequest{
			PermissionsSHA256: elevatedSHA,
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
		assert.Equal(t, model.PluginV2ApprovalStatePending, byID["com.example.unacked"].ApprovalState)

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
			APIScopes:      []string{"posts:read", "db:privileged"},
			DatabaseAccess: contract.DatabaseAccessAllTables,
			Privileged:     true,
		},
	}

	bundleDir := filepath.Join(pluginDir, manifest.Id)
	require.NoError(t, os.MkdirAll(bundleDir, 0o755))
	manifestBytes, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), manifestBytes, 0o600))

	ctx := context.Background()
	expectedSHA := app.ManifestPermissionsFromModel(manifest).PermissionsSHA256()

	// Installed manifest appears in GET /api/v4/plugins/v2/approvals as pending and Privileged.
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
	assert.Equal(t, string(contract.TierPrivileged), found.RiskTier)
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
		"com.example.scope-only": {APIScopes: []string{"files:read_all_bypass_membership"}},
		"com.example.all-tables": {DatabaseAccess: contract.DatabaseAccessAllTables},
	} {
		t.Run(id, func(t *testing.T) {
			manifest := &model.Manifest{Id: id, Name: id, Version: "1.0.0", ProtocolVersion: 2, Runtime: "native", Permissions: perms}
			require.NoError(t, os.MkdirAll(filepath.Join(pluginDir, id), 0o755))
			raw, err := json.Marshal(manifest)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(pluginDir, id, "plugin.json"), raw, 0o600))
			ack := &model.PluginV2ApproveRequest{PrivilegedAcknowledged: true}

			allow(false)
			_, resp, err := th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, ack)
			CheckErrorID(t, err, "api.plugin.approval.privileged_disabled.app_error")
			CheckForbiddenStatus(t, resp)

			allow(true)
			_, resp, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, &model.PluginV2ApproveRequest{})
			CheckErrorID(t, err, "api.plugin.approval.privileged_ack_required.app_error")
			CheckBadRequestStatus(t, resp)
			_, _, err = th.SystemAdminClient.ApprovePluginV2Permissions(ctx, id, ack)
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
	}))

	approve := func(acknowledged bool) error {
		body := fmt.Sprintf(`{"permissions_sha256":%q,"tier":"elevated","isolation_level":"none","privileged_acknowledged":%t}`, mp.PermissionsSHA256(), acknowledged)
		r, err := th.SystemAdminClient.DoAPIPost(ctx, "/plugins/"+pluginID+"/approvals", body)
		if r != nil {
			_ = r.Body.Close()
		}
		return err
	}

	CheckErrorID(t, approve(true), "api.plugin.approval.privileged_disabled.app_error")
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = model.NewPointer(true) })
	CheckErrorID(t, approve(false), "api.plugin.approval.privileged_ack_required.app_error")
	require.False(t, th.Server.PluginV2ConsentEvaluator().Evaluate(contract.SurfaceSystemConsole, mp).Allowed)

	require.NoError(t, approve(true))
	require.True(t, th.Server.PluginV2ConsentEvaluator().Evaluate(contract.SurfaceSystemConsole, mp).Allowed)
}
