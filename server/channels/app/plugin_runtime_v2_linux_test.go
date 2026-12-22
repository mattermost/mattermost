// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestPluginRuntime_Mode3LinuxHardening_PdeathsigAndSQLDSNFile(t *testing.T) {
	// 1. Verify configureMode3SysProcAttr sets PR_SET_PDEATHSIG=SIGTERM on Linux.
	cmd := exec.Command("/bin/true")
	configureMode3SysProcAttr(cmd)
	require.NotNil(t, cmd.SysProcAttr)
	require.Equal(t, syscall.SIGTERM, cmd.SysProcAttr.Pdeathsig)

	// 2. Verify Mode 3 SQL plugin receives 0600 MM_PLUGIN_DB_DSN_FILE and no MM_SQLSETTINGS_DATASOURCE.
	th := Setup(t)
	enablePluginV2Mode3(th)

	pluginDir := t.TempDir()
	webappDir := t.TempDir()
	pluginID := "com.example.mode3.sql"
	bundleDir := filepath.Join(pluginDir, pluginID)
	require.NoError(t, os.MkdirAll(bundleDir, 0755))

	reportPath := filepath.Join(t.TempDir(), "child_report.json")
	childCode := `package main

import (
	"context"
	"encoding/json"
	"os"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type sqlProbePlugin struct{}

func (p *sqlProbePlugin) OnActivate(_ context.Context) error {
	dsnFile := os.Getenv("MM_PLUGIN_DB_DSN_FILE")
	info, err := os.Stat(dsnFile)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(dsnFile)
	if err != nil {
		return err
	}
	report := map[string]any{
		"dsn_file":          dsnFile,
		"dsn_mode":          uint32(info.Mode().Perm()),
		"dsn_non_empty":     len(raw) > 0,
		"db_access":         os.Getenv("MM_PLUGIN_DB_ACCESS"),
		"db_isolation":      os.Getenv("MM_PLUGIN_DB_ISOLATION"),
		"leaked_core_ds":    os.Getenv("MM_SQLSETTINGS_DATASOURCE"),
		"permissions_sha":   os.Getenv("MM_PLUGIN_PERMISSIONS_SHA256"),
	}
	b, _ := json.Marshal(report)
	return os.WriteFile(` + "`" + reportPath + "`" + `, b, 0600)
}

func main() {
	// Skip StableDB opening in this probe binary by clearing MM_PLUGIN_DB_DSN_FILE only in RunConfig
	// after verifying it in OnActivate via os.Getenv.
	if err := sdk.Run(context.Background(), &sqlProbePlugin{}, sdk.WithDBDSNFile("")); err != nil {
		os.Exit(1)
	}
}
`
	binPath := filepath.Join(bundleDir, "plugin-v2")
	utils.CompileGo(t, childCode, binPath)

	manifest := &model.Manifest{
		Id:              pluginID,
		Name:            "Mode 3 SQL Probe",
		Version:         "2.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Server:          &model.ManifestServer{Executable: "plugin-v2"},
		Permissions: &model.ManifestPermissions{
			APIScopes:      []string{"kv:own"},
			DatabaseAccess: "all_tables",
		},
	}
	mpPerms := ManifestPermissionsFromModel(manifest)
	require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID:          manifest.Id,
		PermissionsSHA256: mpPerms.PermissionsSHA256(),
		Tier:              contract.ClassifyRiskTier(mpPerms),
		IsolationLevel:    mpPerms.IsolationLevel,
		ApprovedBy:        "test-admin",

		PrivilegedAcknowledged: true,
	}))
	rawManifest, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), rawManifest, 0600))

	t.Setenv("MM_SQLSETTINGS_DATASOURCE", "postgres://should-never-leak")

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()),
		pluginDir,
		webappDir,
		th.App.Log(),
		nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	_, activated, err := rt.ActivateBundle(&model.BundleInfo{Path: bundleDir, Manifest: manifest})
	require.NoError(t, err)
	require.True(t, activated)

	rawReport, err := os.ReadFile(reportPath)
	require.NoError(t, err)
	var report map[string]any
	require.NoError(t, json.Unmarshal(rawReport, &report))

	dsnFile, _ := report["dsn_file"].(string)
	require.NotEmpty(t, dsnFile)
	require.Equal(t, float64(0600), report["dsn_mode"])
	require.Equal(t, true, report["dsn_non_empty"])
	require.Equal(t, "all_tables", report["db_access"])
	require.Equal(t, "shared", report["db_isolation"])
	require.Empty(t, report["leaked_core_ds"])
	require.Equal(t, mpPerms.PermissionsSHA256(), report["permissions_sha"])

	// Deactivating removes the 0600 DSN file.
	require.True(t, rt.Deactivate(pluginID))
	_, statErr := os.Stat(dsnFile)
	require.True(t, os.IsNotExist(statErr), "DSN file must be cleaned up on deactivation")
}
