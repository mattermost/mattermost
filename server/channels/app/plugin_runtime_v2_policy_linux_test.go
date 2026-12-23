// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// policyPlugin is a Mode 3 plugin that leaves a file named after its process ID on every start.
type policyPlugin struct {
	th        *TestHelper
	bundle    *model.BundleInfo
	pidDir    string
	webappDir string
	approval  contract.ApprovalRecord
}

func setupPolicyPlugin(t *testing.T, th *TestHelper, perms *model.ManifestPermissions, hooks ...string) *policyPlugin {
	t.Helper()
	enablePluginV2Mode3(th)

	pluginDir := t.TempDir()
	p := &policyPlugin{th: th, pidDir: t.TempDir(), webappDir: t.TempDir()}
	manifest := &model.Manifest{
		Id:              "com.example.policy",
		Name:            "Policy",
		Version:         "1.0.0",
		ProtocolVersion: 2,
		Runtime:         "native",
		Server:          &model.ManifestServer{Executable: "plugin-v2"},
		Permissions:     perms,
		Hooks:           hooks,
	}
	bundleDir := filepath.Join(pluginDir, manifest.Id)
	require.NoError(t, os.MkdirAll(bundleDir, 0755))
	utils.CompileGo(t, `package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type policy struct {
	gw  *sdk.GatewayClient
	log *slog.Logger
}

func (p *policy) SetRuntime(rt *sdk.Runtime) { p.gw, p.log = rt.Gateway, rt.Logger }

// ServeHTTP answers after the time in the query.
func (p *policy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.log.Warn("request started", "path", r.URL.Path)
	d, _ := time.ParseDuration(r.URL.Query().Get("wait"))
	time.Sleep(d)
	_, _ = w.Write([]byte("done"))
}

func (p *policy) OnActivate(ctx context.Context) error {
	// Refused unless the test grants config:own.
	_ = p.gw.SavePluginConfig(ctx, map[string]any{"started": true})
	return os.WriteFile(filepath.Join(`+strconv.Quote(p.pidDir)+`, strconv.Itoa(os.Getpid())), nil, 0600)
}

func (*policy) MessageWillBePosted(_ context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	if req.Message == "block" {
		return &sdk.MessageHookResponse{RejectReason: "blocked by v2"}, nil
	}
	return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [v2]"}, nil
}

func main() {
	sdk.Main(&policy{})
}
`, filepath.Join(bundleDir, "plugin-v2"))
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"), raw, 0600))

	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.App.Srv()), pluginDir, p.webappDir, th.App.Log(), nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	t.Cleanup(th.App.ch.GetPluginRuntime().Shutdown)
	th.Server.SetOnPluginV2ApprovalRevoked(th.App.ch.stopDisallowedV2Plugins)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.PluginStates[manifest.Id] = &model.PluginState{Enable: true}
	})

	p.bundle = &model.BundleInfo{Path: bundleDir, Manifest: manifest}
	mp := ManifestPermissionsFromModel(manifest)
	p.approval = contract.ApprovalRecord{
		PluginID: manifest.Id, PermissionsSHA256: mp.PermissionsSHA256(), Tier: contract.ClassifyRiskTier(mp),
		IsolationLevel: mp.IsolationLevel, ApprovedBy: "admin", PrivilegedAcknowledged: true,
	}
	return p
}

func (p *policyPlugin) approve(t *testing.T) {
	t.Helper()
	require.NoError(t, p.th.Server.ApprovePluginV2Permissions(p.approval))
}

func (p *policyPlugin) activate() (bool, error) {
	_, activated, err := p.th.App.ch.GetPluginRuntime().ActivateBundle(p.bundle)
	return activated, err
}

func (p *policyPlugin) starts(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(p.pidDir)
	require.NoError(t, err)
	return len(entries)
}

func (p *policyPlugin) running(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(p.pidDir)
	require.NoError(t, err)
	n := 0
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		require.NoError(t, err)
		if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			n++
		}
	}
	return n
}

func (p *policyPlugin) requireRunning(t *testing.T, want int) {
	t.Helper()
	require.Eventually(t, func() bool { return p.running(t) == want }, 10*time.Second, 50*time.Millisecond)
}

func (p *policyPlugin) status(t *testing.T) *model.PluginStatus {
	t.Helper()
	st, appErr := p.th.App.GetPluginStatus(p.bundle.Manifest.Id)
	require.Nil(t, appErr)
	return st
}

func TestV2PluginSavesItsSettingsWhileItStarts(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"config:own", "posts:read"}})
	p.approve(t)

	require.Zero(t, p.starts(t))
	start := time.Now()
	_, err := p.activate()
	require.NoError(t, err)
	require.Less(t, time.Since(start), 8*time.Second, "the save waited for the start")
	require.Equal(t, true, th.App.Config().PluginSettings.Plugins[p.bundle.Manifest.Id]["started"])
	require.Equal(t, 1, p.starts(t))
	p.requireRunning(t, 1)
}

// A plugin already counts as running just before its start ends.
func TestSettingsChangeDoesNotEndTheStartOfAnAllowedPlugin(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read"}})
	p.approve(t)
	_, err := p.activate()
	require.NoError(t, err)

	rt := th.App.ch.GetPluginRuntime().V2()
	canceled := false
	rt.pluginLock(p.bundle.Manifest.Id).start.Store(&pluginStart{cancel: func() { canceled = true }})
	require.Empty(t, rt.StopDisallowed(""))
	require.False(t, canceled)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.EnablePluginV2Mode3 = false })
	rt.StopDisallowed("")
	p.requireRunning(t, 0)
	require.True(t, canceled)
}

// Both plugins check settings, and neither starts unless its own are saved.
func TestTwoPluginsThatCheckSettingsSaveTheirsWhileTheyStart(t *testing.T) {
	th := setupRequiredHooks(t)
	plugins := []*checkingPlugin{
		th.install(PluginMode3LocalUDS, "com.example.a", ""),
		th.install(PluginMode3LocalUDS, "com.example.b", ""),
	}
	for _, p := range plugins {
		utils.CompileGo(t, `package main

import (
	"context"

	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
)

type checker struct{ gw *sdk.GatewayClient }

func (c *checker) SetRuntime(rt *sdk.Runtime) {
	c.gw = rt.Gateway
	rt.Server.HandleHook("ConfigurationWillBeSaved", func(context.Context, string, []byte) ([]byte, error) { return nil, nil })
}

func (c *checker) OnActivate(ctx context.Context) error {
	return c.gw.SavePluginConfig(ctx, map[string]any{"started": true})
}

func main() {
	sdk.Main(&checker{})
}
`, filepath.Join(th.pluginDir, p.id, p.manifest.Server.Executable))
	}
	requireAppError(t, configUnavailable, th.save())

	th.App.ch.syncPluginsActiveState()
	for _, p := range plugins {
		require.True(t, th.App.ch.GetPluginRuntime().IsActive(p.id), p.id)
		require.Equal(t, true, th.App.Config().PluginSettings.Plugins[p.id]["started"])
	}
	requireAppError(t, "", th.save())
}

func TestV2PluginNeedsItsMinimumServerVersion(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read"}})
	p.approve(t)
	p.bundle.Manifest.MinServerVersion = "999.0.0"

	_, err := p.activate()
	require.ErrorContains(t, err, "requires Mattermost 999.0.0")
	require.Zero(t, p.starts(t))
}

func TestV2PluginDisabledWhileItStarts(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"config:own", "posts:read"}})
	p.approve(t)
	require.Zero(t, p.starts(t))
	th.App.ch.AddConfigListener(func(_, _ *model.Config) {
		th.App.ch.GetPluginRuntime().Deactivate(p.bundle.Manifest.Id)
	})

	_, err := p.activate()
	require.ErrorIs(t, err, errPluginStartEnded)
	p.requireRunning(t, 0)
	require.False(t, th.App.ch.GetPluginRuntime().IsActive(p.bundle.Manifest.Id))
	// The save outlives the plugin and must not overlap with the end of the test.
	select {
	case th.App.ch.GetPluginRuntime().V2().startingSaves <- struct{}{}:
	case <-time.After(10 * time.Second):
		require.Fail(t, "the save did not end")
	}
}

func TestV2PluginHasOneProcess(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read"}})
	p.approve(t)

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			_, err := p.activate()
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	require.Equal(t, 1, p.starts(t))
	p.requireRunning(t, 1)
	require.Equal(t, model.PluginStateRunning, p.status(t).State)

	require.NoError(t, th.Server.RevokePluginV2Permissions(p.bundle.Manifest.Id, ""))
	p.requireRunning(t, 0)
	require.False(t, th.App.ch.GetPluginRuntime().IsActive(p.bundle.Manifest.Id))

	p.approve(t)
	for range 6 {
		wg.Go(func() { _, _ = p.activate() })
		wg.Go(func() { th.App.ch.GetPluginRuntime().Deactivate(p.bundle.Manifest.Id) })
	}
	wg.Wait()
	th.App.ch.GetPluginRuntime().Deactivate(p.bundle.Manifest.Id)
	p.requireRunning(t, 0)
}

func TestV2PluginNeedsApprovalToRun(t *testing.T) {
	for name, perms := range map[string]*model.ManifestPermissions{
		"elevated":   {APIScopes: []string{"posts:read"}},
		"scope only": {APIScopes: []string{"files:read_all_bypass_membership"}},
		"all_tables": {DatabaseAccess: "all_tables"},
	} {
		t.Run(name, func(t *testing.T) {
			th := Setup(t)
			p := setupPolicyPlugin(t, th, perms)
			refused := func(reason string) {
				t.Helper()
				_, err := p.activate()
				require.ErrorContains(t, err, reason)
				require.Zero(t, p.starts(t))
				require.Equal(t, model.PluginStateFailedToStart, p.status(t).State)
				require.Contains(t, p.status(t).Error, reason)
			}

			refused("missing valid admin approval")
			if p.approval.Tier == contract.TierPrivileged {
				p.approval.PrivilegedAcknowledged = false
				p.approve(t)
				refused(contract.ReasonPrivilegedNotAcknowledged)
				p.approval.PrivilegedAcknowledged = true
			}
			p.approve(t)
			activated, err := p.activate()
			require.NoError(t, err)
			require.True(t, activated)
			p.requireRunning(t, 1)
		})
	}
}

func TestV2PluginStopsWhenASettingIsTurnedOff(t *testing.T) {
	allowPrivileged := func(cfg *model.Config, on bool) { *cfg.PluginSettings.AllowPrivilegedPlugins = on }
	for name, tc := range map[string]struct {
		perms  *model.ManifestPermissions
		set    func(*model.Config, bool)
		reason string
		stays  bool
	}{
		"AllowPrivilegedPlugins, scope only": {perms: &model.ManifestPermissions{APIScopes: []string{"files:read_all_bypass_membership"}}, set: allowPrivileged, reason: contract.ReasonPrivilegedDisabled},
		"AllowPrivilegedPlugins, all_tables": {perms: &model.ManifestPermissions{DatabaseAccess: "all_tables"}, set: allowPrivileged, reason: contract.ReasonPrivilegedDisabled},
		"AllowPrivilegedPlugins, elevated":   {perms: &model.ManifestPermissions{APIScopes: []string{"posts:read"}}, set: allowPrivileged, stays: true},
		"EnablePluginV2":                     {perms: &model.ManifestPermissions{APIScopes: []string{"posts:read"}}, set: func(cfg *model.Config, on bool) { *cfg.PluginSettings.EnablePluginV2 = on }, reason: errPluginV2Off.Error()},
		"EnablePluginV2Mode3":                {perms: &model.ManifestPermissions{APIScopes: []string{"posts:read"}}, set: func(cfg *model.Config, on bool) { *cfg.PluginSettings.EnablePluginV2Mode3 = on }, reason: errPluginV2Mode3Off.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			th := Setup(t)
			p := setupPolicyPlugin(t, th, tc.perms)
			p.approve(t)
			th.App.ch.syncPluginsActiveState()
			p.requireRunning(t, 1)

			th.App.UpdateConfig(func(cfg *model.Config) { tc.set(cfg, false) })
			th.App.ch.syncPluginsActiveState()
			if tc.stays {
				p.requireRunning(t, 1)
				require.Equal(t, 1, p.starts(t))
				return
			}
			p.requireRunning(t, 0)
			require.Contains(t, p.status(t).Error, tc.reason)

			th.App.UpdateConfig(func(cfg *model.Config) { tc.set(cfg, true) })
			th.App.ch.syncPluginsActiveState()
			p.requireRunning(t, 1)
		})
	}
}

func TestOwnTablesIsRefusedOnTheMattermostServer(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{DatabaseAccess: "own_tables"})
	p.approve(t)
	_, err := p.activate()
	require.ErrorContains(t, err, `database_access "own_tables" is not supported yet`)
	require.Zero(t, p.starts(t))
}

func TestCreatePostReachesAV2Plugin(t *testing.T) {
	th := Setup(t).InitBasic(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}}, "MessageWillBePosted")
	p.approve(t)
	_, err := p.activate()
	require.NoError(t, err)

	create := func(message string) (*model.Post, *model.AppError) {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: message,
		}, th.BasicChannel, model.CreatePostFlags{})
		return post, appErr
	}
	post, appErr := create("hello")
	require.Nil(t, appErr)
	require.Equal(t, "hello [v2]", post.Message)
	_, appErr = create("block")
	require.NotNil(t, appErr)
}

func TestChannelGuardOnAV2Plugin(t *testing.T) {
	th := Setup(t).InitBasic(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read", "posts:write"}}, "MessageWillBePosted")
	p.approve(t)
	_, err := p.activate()
	require.NoError(t, err)
	require.Nil(t, th.App.RegisterChannelGuard(th.Context, th.BasicChannel.Id, p.bundle.Manifest.Id))

	create := func(message string) (*model.Post, *model.AppError) {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: message,
		}, th.BasicChannel, model.CreatePostFlags{})
		return post, appErr
	}
	post, appErr := create("hello")
	require.Nil(t, appErr)
	require.Equal(t, "hello [v2]", post.Message, "the guard must be called exactly once")
	_, appErr = create("block")
	require.NotNil(t, appErr)

	require.True(t, th.App.ch.GetPluginRuntime().Deactivate(p.bundle.Manifest.Id))
	_, appErr = create("hello")
	require.NotNil(t, appErr, "a guarded channel must refuse posts while its guard is stopped")
}

func TestV2PluginEnabledEvent(t *testing.T) {
	cluster := &testlib.FakeClusterInterface{}
	th := SetupWithClusterMock(t, cluster)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"posts:read"}})
	p.bundle.Manifest.Webapp = &model.ManifestWebapp{BundlePath: "webapp/main.js"}
	raw, err := json.Marshal(p.bundle.Manifest)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(p.bundle.Path, "plugin.json"), raw, 0600))
	require.NoError(t, os.MkdirAll(filepath.Join(p.bundle.Path, "webapp"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(p.bundle.Path, "webapp", "main.js"), []byte("// webapp"), 0600))
	p.approve(t)
	events := func() int {
		return len(cluster.SelectMessages(func(m *model.ClusterMessage) bool {
			return bytes.Contains(m.Data, []byte(model.WebsocketEventPluginEnabled))
		}))
	}

	require.NoError(t, th.App.ch.notifyPluginEnabled(p.bundle.Manifest))
	require.Zero(t, events())
	updated, _, err := th.App.ch.GetPluginRuntime().ActivateBundle(p.bundle)
	require.NoError(t, err)
	require.NoError(t, th.App.ch.notifyPluginEnabled(updated))
	require.Equal(t, 1, events())

	// The event and the list of active plugins must name a file that exists.
	active, err := th.App.GetActivePluginManifests()
	require.NoError(t, err)
	require.Len(t, active, 1)
	for _, m := range []*model.Manifest{updated, active[0]} {
		require.NotEmpty(t, m.Webapp.BundleHash)
		require.FileExists(t, filepath.Join(p.webappDir, strings.TrimPrefix(m.ClientManifest().Webapp.BundlePath, "/static/")))
	}
}

func TestDisableARemoteV2PluginWithoutALocalBundle(t *testing.T) {
	th := Setup(t)
	setupPolicyPlugin(t, th, nil)
	const id = "com.example.remote"
	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative,
		ProtocolVersion: 2, Namespace: "mm", ServiceName: "remote",
	}))
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = reg
	th.Server.pluginV2Mu.Unlock()
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.PluginStates[id] = &model.PluginState{Enable: true}
	})

	require.Nil(t, th.App.DisablePlugin(id))
	require.False(t, th.App.Config().PluginSettings.PluginStates[id].Enable)
}

func TestRemovedPluginDoesNotDecideWhatARegistryEntryMayDo(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, &model.ManifestPermissions{APIScopes: []string{"users:read"}})
	id := p.bundle.Manifest.Id
	p.approve(t)
	_, err := p.activate()
	require.NoError(t, err)
	require.Nil(t, th.App.ch.removePluginLocally(id))

	reg := registry.NewOperatorRegistry()
	require.NoError(t, reg.Upsert(registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative,
		ProtocolVersion: 2, Namespace: "mm", ServiceName: "remote", Scopes: []string{"posts:read"},
	}))
	th.Server.refreshPluginV2Grant(reg, id)
	grant, ok := th.Server.PluginV2ScopedGateway().GetGrant(id)
	require.True(t, ok)
	require.Contains(t, grant.Manifest.Scopes, "posts:read")
	require.NotContains(t, grant.Manifest.Scopes, "users:read")
}

func TestDeclaredMessageHookNeedsPostsRead(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, nil, "MessageHasBeenPosted")
	p.approve(t)
	_, err := p.activate()
	require.ErrorContains(t, err, "the hook MessageHasBeenPosted needs the scope posts:read")
	require.Zero(t, p.starts(t))
}

func TestUnsupportedHookStopsActivation(t *testing.T) {
	th := Setup(t)
	p := setupPolicyPlugin(t, th, nil, "FileWillBeDownloaded")
	p.approve(t)
	_, err := p.activate()
	require.ErrorContains(t, err, "FileWillBeDownloaded")
	require.Zero(t, p.starts(t))
	require.Contains(t, p.status(t).Error, "FileWillBeDownloaded")
}
