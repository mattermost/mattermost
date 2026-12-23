// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestMode3ChildIsKilledWithTheServer(t *testing.T) {
	cmd := exec.Command("/bin/true")
	configureMode3SysProcAttr(cmd)
	require.NotNil(t, cmd.SysProcAttr)
	require.Equal(t, syscall.SIGTERM, cmd.SysProcAttr.Pdeathsig)
}

func TestOnlyAnAllTablesPluginGetsTheDatabaseInMode3(t *testing.T) {
	th := Setup(t)
	enablePluginV2Mode3(th)
	reportPath := filepath.Join(t.TempDir(), "child_report.json")
	bin := filepath.Join(t.TempDir(), "plugin-v2")
	utils.CompileGo(t, `package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type probe struct{ sdk.BasePlugin }

func (p *probe) OnActivate(ctx context.Context) error {
	report := map[string]any{"env": strings.Join(os.Environ(), "\n")}
	if db := p.DB(); db != nil {
		var users int
		var applicationName string
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&users); err != nil {
			return err
		}
		if err := db.QueryRowContext(ctx, "SELECT current_setting('application_name')").Scan(&applicationName); err != nil {
			return err
		}
		report["application_name"] = applicationName
		info, err := os.Stat(os.Getenv("MM_PLUGIN_DB_DSN_FILE"))
		if err != nil {
			return err
		}
		report["dsn_file"], report["dsn_mode"] = os.Getenv("MM_PLUGIN_DB_DSN_FILE"), info.Mode().Perm()
		report["conn_limit"] = db.Stats().MaxOpenConnections
	}
	b, _ := json.Marshal(report)
	return os.WriteFile(`+strconv.Quote(reportPath)+`, b, 0600)
}

func main() { sdk.Main(&probe{}) }
`, bin)
	rawBin, err := os.ReadFile(bin)
	require.NoError(t, err)

	t.Setenv("MM_SQLSETTINGS_DATASOURCE", "postgres://should-never-leak")
	t.Setenv("MM_PLUGIN_DB_CONN_LIMIT", "3")
	pluginDir := t.TempDir()
	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()), pluginDir, t.TempDir(), th.App.Log(), nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	rt := th.App.ch.GetPluginRuntime()
	t.Cleanup(rt.Shutdown)

	run := func(t *testing.T, id, access string) map[string]any {
		manifest := &model.Manifest{
			Id: id, Version: "2.0.0", ProtocolVersion: 2, Runtime: "native",
			Server:      &model.ManifestServer{Executable: "plugin-v2"},
			Permissions: &model.ManifestPermissions{DatabaseAccess: access},
		}
		mp := ManifestPermissionsFromModel(manifest)
		require.NoError(t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
			PluginID: id, PermissionsSHA256: mp.PermissionsSHA256(), Tier: contract.ClassifyRiskTier(mp),
			ApprovedBy: "test-admin", PrivilegedAcknowledged: true,
		}))
		bundleDir := filepath.Join(pluginDir, id)
		require.NoError(t, os.MkdirAll(bundleDir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin-v2"), rawBin, 0755))
		_, activated, activateErr := rt.ActivateBundle(&model.BundleInfo{Path: bundleDir, Manifest: manifest})
		require.NoError(t, activateErr)
		require.True(t, activated)

		raw, readErr := os.ReadFile(reportPath)
		require.NoError(t, readErr)
		var report map[string]any
		require.NoError(t, json.Unmarshal(raw, &report))
		require.NotContains(t, report["env"], "postgres://")
		require.NotContains(t, report["env"], "MM_SQLSETTINGS")
		return report
	}

	t.Run("all_tables", func(t *testing.T) {
		report := run(t, "com.example.db", "all_tables")
		require.EqualValues(t, 0600, report["dsn_mode"])
		require.EqualValues(t, 3, report["conn_limit"])
		require.Equal(t, "com.example.db", report["application_name"])
		require.Contains(t, report["env"], "MM_PLUGIN_DB_ACCESS=all_tables")

		require.True(t, rt.Deactivate("com.example.db"))
		require.NoFileExists(t, report["dsn_file"].(string))
	})
	t.Run("no database access", func(t *testing.T) {
		report := run(t, "com.example.nodb", "")
		require.NotContains(t, report, "dsn_file")
		require.NotContains(t, report["env"], "MM_PLUGIN_DB")
	})
}
