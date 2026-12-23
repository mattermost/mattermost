// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	approvalTestPluginID = "com.example.approvalflow"
	approvalTestReason   = "Looks up a message for an issue."
)

var approvalTestAdmin = contract.ApprovalActor{ID: "admin-id", Username: "maria", Source: contract.ApprovalSourceAdmin}

func setupPluginV2Approvals(t *testing.T) *TestHelper {
	t.Helper()
	return SetupConfig(t, func(cfg *model.Config) {
		cfg.PluginSettings.Enable = new(true)
		cfg.PluginSettings.EnableUploads = new(true)
		cfg.PluginSettings.AllowPrivilegedPlugins = new(false)
		cfg.PluginSettings.Directory = new(t.TempDir())
		cfg.PluginSettings.ClientDirectory = new(t.TempDir())
		cfg.FileSettings.DriverName = new(model.ImageDriverLocal)
		cfg.FileSettings.Directory = new(t.TempDir())
	})
}

func approvalTestManifest(version string, scopes ...string) *model.Manifest {
	m := &model.Manifest{
		Id:              approvalTestPluginID,
		Name:            "Approval Flow",
		Version:         version,
		ProtocolVersion: 2,
		Permissions:     &model.ManifestPermissions{APIScopes: scopes},
	}
	for _, p := range contract.ListPermissions(ManifestPermissionsFromModel(m)) {
		if p.Tier != contract.TierStandard {
			if m.Permissions.Justifications == nil {
				m.Permissions.Justifications = map[string]string{}
			}
			m.Permissions.Justifications[p.Key] = approvalTestReason
		}
	}
	return m
}

func buildTestPluginBundleBytes(t *testing.T, manifest *model.Manifest) []byte {
	t.Helper()
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	files := []testFile{
		{Name: "plugin.json", Body: string(raw)},
	}
	if manifest.Webapp != nil && manifest.Webapp.BundlePath != "" {
		files = append(files, testFile{Name: manifest.Webapp.BundlePath, Body: "console.log('test-plugin');"})
	}
	r := makeInMemoryGzipTarFile(t, files)
	b, err := io.ReadAll(r)
	require.NoError(t, err)
	return b
}

func installApprovalTestPlugin(t *testing.T, th *TestHelper, manifest *model.Manifest) *model.AppError {
	t.Helper()
	_, appErr := th.App.InstallPlugin(bytes.NewReader(buildTestPluginBundleBytes(t, manifest)), true)
	return appErr
}

func approveTestPlugin(th *TestHelper, req *model.PluginV2ApproveRequest) (*model.PluginV2ApprovalStatus, *model.PluginV2ApprovalEvent, *model.AppError) {
	st, event, err := th.App.ApprovePluginV2PermissionsFromAPI(context.Background(), approvalTestPluginID, approvalTestAdmin, req)
	return st, event, model.AsAppError(err)
}

func approvalTestHistory(t *testing.T, th *TestHelper, before string, limit int) []*model.PluginV2ApprovalEvent {
	t.Helper()
	events, err := th.App.GetPluginV2ApprovalHistory(context.Background(), approvalTestPluginID, before, limit)
	require.NoError(t, err)
	return events
}

func setPluginEnabled(th *TestHelper, pluginID string, enabled bool) {
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.PluginStates[pluginID] = &model.PluginState{Enable: enabled}
	})
}

func approvalStatus(t *testing.T, th *TestHelper, version string) *model.PluginV2ApprovalStatus {
	t.Helper()
	list, err := th.App.ListPluginV2Approvals(context.Background())
	require.NoError(t, err)
	for _, st := range list {
		if st.PluginID == approvalTestPluginID && st.Version == version {
			return st
		}
	}
	return nil
}

func approveRequest(st *model.PluginV2ApprovalStatus) *model.PluginV2ApproveRequest {
	return &model.PluginV2ApproveRequest{PermissionsSHA256: st.PermissionsSHA256, ReviewDigest: st.ReviewDigest}
}

// approveListedPlugin approves the only version of a plugin that the approvals list has.
func approveListedPlugin(t *testing.T, th *TestHelper, pluginID string) *model.PluginV2ApprovalStatus {
	t.Helper()
	list, err := th.App.ListPluginV2Approvals(t.Context())
	require.NoError(t, err)
	list = slices.DeleteFunc(list, func(st *model.PluginV2ApprovalStatus) bool { return st.PluginID != pluginID })
	require.Len(t, list, 1)
	req := approveRequest(list[0])
	req.ConfirmPluginID = pluginID
	st, _, err := th.App.ApprovePluginV2PermissionsFromAPI(t.Context(), pluginID, approvalTestAdmin, req)
	require.NoError(t, err)
	require.True(t, st.Allowed)
	return st
}

func permissionByKey(st *model.PluginV2ApprovalStatus, key string) *model.PluginV2Permission {
	i := slices.IndexFunc(st.Permissions, func(p *model.PluginV2Permission) bool { return p.Key == key })
	if i < 0 {
		return nil
	}
	return st.Permissions[i]
}

func TestInstallPluginV2RequiresJustifications(t *testing.T) {
	th := setupPluginV2Approvals(t)

	tests := []struct {
		name           string
		justifications map[string]string
		wantErr        string
	}{
		{"missing", nil, "app.plugin.justification_missing.app_error"},
		{"too short", map[string]string{"posts:read": "Why not"}, "app.plugin.justification_invalid.app_error"},
		{"too long", map[string]string{"posts:read": strings.Repeat("a", 301)}, "app.plugin.justification_invalid.app_error"},
		{"changes text direction", map[string]string{"posts:read": "Reads \u202emessages for issues."}, "app.plugin.justification_invalid.app_error"},
		{"permission that is not requested", map[string]string{"posts:read": approvalTestReason, "posts:write": approvalTestReason}, "app.plugin.justification_unknown.app_error"},
		{"valid", map[string]string{"posts:read": approvalTestReason}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := approvalTestManifest("1.0.0", "posts:read")
			m.Permissions.Justifications = tc.justifications
			appErr := installApprovalTestPlugin(t, th, m)
			if tc.wantErr == "" {
				require.Nil(t, appErr)
				return
			}
			require.NotNil(t, appErr)
			assert.Equal(t, tc.wantErr, appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		})
	}

	t.Run("private host", func(t *testing.T) {
		m := approvalTestManifest("1.0.0")
		m.Permissions.EgressHosts = []string{"10.0.0.1"}
		appErr := installApprovalTestPlugin(t, th, m)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.egress_hosts_invalid.app_error", appErr.Id)
	})

	t.Run("Privileged hook", func(t *testing.T) {
		m := approvalTestManifest("1.0.0", "posts:read")
		m.Hooks = []string{"MessageHasBeenPosted", "UserWillLogIn"}
		appErr := installApprovalTestPlugin(t, th, m)
		require.NotNil(t, appErr)
		assert.Equal(t, "app.plugin.justification_missing.app_error", appErr.Id)
		assert.Contains(t, appErr.Message, "hook:UserWillLogIn")
		assert.NotContains(t, appErr.Message, "MessageHasBeenPosted")
	})
}

func TestApprovePluginV2Refusals(t *testing.T) {
	th := setupPluginV2Approvals(t)

	refused := func(t *testing.T, req *model.PluginV2ApproveRequest, wantID string, wantStatus int) {
		t.Helper()
		_, event, appErr := approveTestPlugin(th, req)
		require.NotNil(t, appErr)
		assert.Nil(t, event)
		assert.Equal(t, wantID, appErr.Id)
		assert.Equal(t, wantStatus, appErr.StatusCode)
		history := approvalTestHistory(t, th, "", 10)
		assert.Empty(t, history)
	}

	require.Nil(t, installApprovalTestPlugin(t, th, approvalTestManifest("1.0.0", "posts:read")))
	st := approvalStatus(t, th, "1.0.0")
	require.Equal(t, model.PluginV2ApprovalStatePending, st.State)

	req := approveRequest(st)
	req.PermissionsSHA256 = "nope"
	refused(t, req, "api.plugin.approval.invalid_sha.app_error", http.StatusBadRequest)

	req = approveRequest(st)
	req.ReviewDigest = ""
	refused(t, req, "api.plugin.approval.missing_review_digest.app_error", http.StatusBadRequest)

	req = approveRequest(st)
	req.PermissionsSHA256 = strings.Repeat("a", 64)
	refused(t, req, "api.plugin.approval.not_waiting.app_error", http.StatusNotFound)

	req = approveRequest(st)
	req.ExpiresAt = 1
	refused(t, req, "api.plugin.approval.invalid_expiry.app_error", http.StatusBadRequest)

	// The permissions stay the same, so only the digest notices the new reason.
	changed := approvalTestManifest("1.0.0", "posts:read")
	changed.Permissions.Justifications["posts:read"] = "Copies every message to another system."
	require.Nil(t, installApprovalTestPlugin(t, th, changed))
	refused(t, approveRequest(st), "api.plugin.approval.changed.app_error", http.StatusConflict)

	privileged := approvalTestManifest("2.0.0", "files:read_all_bypass_membership")
	require.Nil(t, installApprovalTestPlugin(t, th, privileged))
	st = approvalStatus(t, th, "2.0.0")
	assert.Equal(t, model.PluginV2BlockedPrivilegedDisabled, st.BlockedReason)
	req = approveRequest(st)
	req.ConfirmPluginID = approvalTestPluginID
	refused(t, req, "api.plugin.approval.privileged_disabled.app_error", http.StatusForbidden)

	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = new(true) })
	refused(t, approveRequest(st), "api.plugin.approval.confirm_mismatch.app_error", http.StatusBadRequest)
	req.ConfirmPluginID = "com.example.approvalFlow"
	refused(t, req, "api.plugin.approval.confirm_mismatch.app_error", http.StatusBadRequest)

	req.ConfirmPluginID = approvalTestPluginID
	approved, event, appErr := approveTestPlugin(th, req)
	require.Nil(t, appErr)
	assert.Equal(t, model.PluginV2ApprovalStateApproved, approved.State)
	assert.Equal(t, "maria", approved.ApprovedByUsername)
	assert.Equal(t, contract.SignOffTypedPluginID, event.SignOff)

	_, event, appErr = approveTestPlugin(th, req)
	require.Nil(t, appErr)
	assert.Nil(t, event, "approving again must not add to the history")
}

func TestApprovePluginV2RefusesInstalledPluginWithoutJustification(t *testing.T) {
	th := setupPluginV2Approvals(t)
	m := approvalTestManifest("1.0.0", "posts:read")
	m.Permissions.Justifications = nil
	dir := filepath.Join(*th.App.Config().PluginSettings.Directory, m.Id)
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "plugin.json"), raw, 0o600))

	_, _, appErr := approveTestPlugin(th, approveRequest(approvalStatus(t, th, "1.0.0")))
	require.NotNil(t, appErr)
	assert.Equal(t, "api.plugin.approval.justification_missing.app_error", appErr.Id)
	assert.Contains(t, appErr.Message, "posts:read")
}

func TestPluginV2UpgradeApproval(t *testing.T) {
	th := setupPluginV2Approvals(t)
	ctx := context.Background()

	require.Nil(t, installApprovalTestPlugin(t, th, approvalTestManifest("1.0.0", "posts:read", "users:write", "channels:read")))
	_, _, appErr := approveTestPlugin(th, approveRequest(approvalStatus(t, th, "1.0.0")))
	require.Nil(t, appErr)
	setPluginEnabled(th, approvalTestPluginID, true)

	upgrade := approvalTestManifest("1.1.0", "posts:read", "posts:delete", "channels:read")
	upgrade.Permissions.Justifications["posts:read"] = "Checks messages for issue numbers."
	appErr = installApprovalTestPlugin(t, th, upgrade)
	require.NotNil(t, appErr)
	assert.Equal(t, "app.plugin.consent_required_upgrade.app_error", appErr.Id)
	assert.Contains(t, appErr.Message, "Version 1.0.0 is still installed")
	assert.Equal(t, approvalTestPluginID, appErr.Props[model.PluginConsentPropPluginID])
	assert.Equal(t, "1.1.0", appErr.Props[model.PluginConsentPropPluginVersion])

	st := approvalStatus(t, th, "1.1.0")
	require.NotNil(t, st)
	assert.Equal(t, "Approval Flow", st.Name)
	assert.False(t, st.Installed)
	assert.Equal(t, model.PluginV2ApprovalStatePending, st.State)
	assert.Equal(t, "1.0.0", st.ComparedToVersion)
	assert.Equal(t, model.PluginV2PermissionAdded, permissionByKey(st, "posts:delete").Change)
	assert.Equal(t, model.PluginV2PermissionRemoved, permissionByKey(st, "users:write").Change)
	assert.Equal(t, model.PluginV2PermissionUnchanged, permissionByKey(st, "posts:read").Change)
	assert.Equal(t, approvalTestReason, permissionByKey(st, "posts:read").ApprovedJustification)
	assert.Zero(t, st.ApprovedAt)

	// Approving the upgrade does not install it or change the installed version.
	_, _, appErr = approveTestPlugin(th, approveRequest(st))
	require.Nil(t, appErr)
	assert.True(t, approvalStatus(t, th, "1.0.0").Installed)
	// The test bundle has nothing to run, so an enabled plugin can't be installed.
	setPluginEnabled(th, approvalTestPluginID, false)
	require.Nil(t, installApprovalTestPlugin(t, th, upgrade))
	assert.True(t, approvalStatus(t, th, "1.1.0").Installed)

	// The earlier version stays approved, so a rollback works without a new approval.
	old := approvalStatus(t, th, "1.0.0")
	require.NotNil(t, old)
	assert.Equal(t, model.PluginV2ApprovalStateApproved, old.State)
	require.Nil(t, installApprovalTestPlugin(t, th, approvalTestManifest("1.0.0", "posts:read", "users:write", "channels:read")))

	// A revoked version that is not installed is only in the history.
	_, err := th.Server.RevokePluginV2Permissions(ctx, approvalTestPluginID, st.PermissionsSHA256, approvalTestAdmin)
	require.NoError(t, err)
	assert.Nil(t, approvalStatus(t, th, "1.1.0"))

	// Trying again asks for a new approval and keeps the revocation in place until then.
	setPluginEnabled(th, approvalTestPluginID, true)
	require.NotNil(t, installApprovalTestPlugin(t, th, upgrade))
	st = approvalStatus(t, th, "1.1.0")
	require.NotNil(t, st)
	assert.Equal(t, model.PluginV2ApprovalStatePending, st.State)
	assert.Equal(t, "maria", st.RevokedByUsername)

	history := approvalTestHistory(t, th, "", 2)
	require.Len(t, history, 2)
	assert.Equal(t, contract.ApprovalEventRevoked, history[0].Event)
	assert.Equal(t, "1.1.0", history[0].Version)
	next := approvalTestHistory(t, th, history[1].ID, 2)
	require.Len(t, next, 1)
	assert.Equal(t, "1.0.0", next[0].Version)

	// History outlives the plugin.
	require.Nil(t, th.App.ch.RemovePlugin(approvalTestPluginID))
	assert.Nil(t, approvalStatus(t, th, "1.1.0"), "a removal clears waiting versions")
}

// The registry decides what a plugin in the runner may do, also when its bundle asks for permissions.
func TestApprovePluginInTheRunner(t *testing.T) {
	th := setupPluginV2Approvals(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = new(true) })
	manifest := approvalTestManifest("1.0.0", "posts:read")
	manifest.ProtocolVersion = 1
	require.Nil(t, installApprovalTestPlugin(t, th, manifest))

	reg := registry.NewOperatorRegistry()
	entry := registry.PluginEntry{
		PluginID: approvalTestPluginID, Placement: registry.PlacementRemote, Runtime: registry.RuntimeRunner,
		Endpoints: []string{"127.0.0.1:1"},
	}
	require.NoError(t, reg.Upsert(entry))
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()

	require.NotNil(t, th.App.EnablePlugin(approvalTestPluginID))
	st := approveListedPlugin(t, th, approvalTestPluginID)
	assert.True(t, st.Installed)
	assert.Equal(t, manifestPermissionsFromRegistryEntry(&entry).PermissionsSHA256(), st.PermissionsSHA256)
	require.Nil(t, th.App.EnablePlugin(approvalTestPluginID))
}

func TestListPluginV2ApprovalsDoesNotWrite(t *testing.T) {
	th := setupPluginV2Approvals(t)
	require.Nil(t, installApprovalTestPlugin(t, th, approvalTestManifest("1.0.0", "channels:read")))

	st := approvalStatus(t, th, "1.0.0")
	assert.Equal(t, model.PluginV2ApprovalStateApproved, st.State)
	assert.Equal(t, contract.ApprovalSourceAutomatic, st.StateSource)
	records, err := th.Server.PluginV2ConsentEvaluator().ListAllApprovals(context.Background())
	require.NoError(t, err)
	assert.Empty(t, records)
}

// Approving again restarts the plugin on the node that got the request and on the others.
func TestPluginV2ApprovalStartsAndStopsPlugin(t *testing.T) {
	th := setupPluginV2Approvals(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
		cfg.PluginSettings.EnablePluginV2Mode3 = new(true)
	})
	ctx := context.Background()

	startsPath := filepath.Join(t.TempDir(), "starts")
	m := approvalTestManifest("1.0.0", "posts:read")
	m.Runtime = "native"
	m.Server = &model.ManifestServer{Executable: "plugin-v2"}
	require.Nil(t, installApprovalTestPlugin(t, th, m))
	utils.CompileGo(t, `package main

import (
	"context"
	"os"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type plugin struct{}

func (p *plugin) OnActivate(_ context.Context) error {
	f, err := os.OpenFile(`+strconv.Quote(startsPath)+`, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("x")
	return err
}

func main() {
	if err := sdk.Run(context.Background(), &plugin{}); err != nil {
		os.Exit(1)
	}
}
`, filepath.Join(*th.App.Config().PluginSettings.Directory, m.Id, "plugin-v2"))

	starts := func() int {
		b, _ := os.ReadFile(startsPath)
		return len(b)
	}
	active := func() bool { return approvalStatus(t, th, "1.0.0").Active }
	sha := approvalStatus(t, th, "1.0.0").PermissionsSHA256

	approve := func() {
		t.Helper()
		_, _, appErr := approveTestPlugin(th, approveRequest(approvalStatus(t, th, "1.0.0")))
		require.Nil(t, appErr)
	}

	approve()
	assert.Zero(t, starts(), "approving must not start a plugin that is not enabled")

	setPluginEnabled(th, m.Id, true)
	require.Nil(t, th.App.EnablePlugin(m.Id))
	require.Eventually(t, func() bool { return active() && starts() > 0 }, 20*time.Second, 50*time.Millisecond)

	_, err := th.Server.RevokePluginV2Permissions(ctx, m.Id, sha, approvalTestAdmin)
	require.NoError(t, err)
	assert.False(t, active())
	pluginStatuses, statusErr := th.App.ch.GetPluginRuntime().Statuses()
	require.NoError(t, statusErr)
	i := slices.IndexFunc(pluginStatuses, func(ps *model.PluginStatus) bool { return ps.PluginId == m.Id })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, model.PluginStateFailedToStart, pluginStatuses[i].State)
	assert.NotEmpty(t, pluginStatuses[i].Error)

	before := starts()
	approve()
	assert.True(t, active())
	assert.Equal(t, before+1, starts())

	msg := &model.ClusterMessage{Props: map[string]string{"plugin_id": m.Id, "permissions_sha256": sha}}

	// Another node revoked the approval in the shared store.
	_, err = th.Server.PluginV2ConsentEvaluator().Store().RevokeApproval(ctx, m.Id, sha, approvalTestAdmin)
	require.NoError(t, err)
	th.Server.clusterPluginV2ApprovalChangedHandler(msg)
	require.Eventually(t, func() bool { return !active() }, 10*time.Second, 50*time.Millisecond)

	// An event for a version that this node does not run changes nothing.
	approve()
	before = starts()
	th.Server.applyPluginV2ApprovalChange(m.Id, strings.Repeat("a", 64))
	assert.True(t, active())
	assert.Equal(t, before, starts())
}
