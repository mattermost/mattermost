// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const switchTestCoreName = "mm-core-gateway.mattermost.svc"

// runnerSwitchHelper has a v1 plugin that is installed and turned on, and that the registry already
// places in a pod.
type runnerSwitchHelper struct {
	*TestHelper
	t         *testing.T
	pluginID  string
	bundleDir string
	podAddr   string
	podCerts  string
}

func setupRunnerSwitch(t *testing.T, pluginID string) *runnerSwitchHelper {
	t.Helper()
	ca, err := mtls.GenerateInternalCA("runner-switch", time.Hour)
	require.NoError(t, err)
	certDir := func(name string) string {
		cert, key, certErr := ca.IssueLeafCert(name, time.Hour)
		require.NoError(t, certErr)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		return dir
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	podAddr := ln.Addr().String()
	require.NoError(t, ln.Close())

	registryPath := filepath.Join(t.TempDir(), "registry.yaml")
	require.NoError(t, os.WriteFile(registryPath, fmt.Appendf(nil,
		"plugins:\n  - {plugin_id: %s, placement: remote, runtime: runner, namespace: mattermost, endpoints: [%q]}\n", pluginID, podAddr), 0600))

	bundleDir := filepath.Join(t.TempDir(), pluginID)
	require.NoError(t, os.Mkdir(bundleDir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"),
		fmt.Appendf(nil, `{"id": %q, "version": "1.0.0", "server": {"executable": "plugin"}}`, pluginID), 0600))
	utils.CompileGo(t, `package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type v1 struct{ plugin.MattermostPlugin }

func (p *v1) OnActivate() error {
	self, _ := os.Executable()
	if dir := os.Getenv("SWITCH_TEST_FAIL_IN"); dir != "" && filepath.Dir(self) == dir {
		return errors.New("no start in a pod")
	}
	autocomplete := model.NewAutocompleteData("where", "", "tells where")
	autocomplete.AddStaticListArgument("an empty list, as GitLab has without instances", true, nil)
	return p.API.RegisterCommand(&model.Command{Trigger: "where", AutoComplete: true, AutocompleteData: autocomplete})
}

func (p *v1) ExecuteCommand(_ *plugin.Context, _ *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	return &model.CommandResponse{Text: *p.API.GetUnsanitizedConfig().SqlSettings.DataSource}, nil
}

func main() { plugin.ClientMain(&v1{}) }
`, filepath.Join(bundleDir, "plugin"))

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
		cfg.PluginSettings.AllowPrivilegedPlugins = new(true)
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
		cfg.PluginSettings.PluginV2GatewayTLSDir = new(certDir(switchTestCoreName))
		cfg.PluginSettings.PluginV2RegistryPath = &registryPath
	}).InitBasic(t)
	h := &runnerSwitchHelper{
		TestHelper: th, t: t, pluginID: pluginID, bundleDir: bundleDir, podAddr: podAddr,
		podCerts: certDir(registry.SANForPlugin(pluginID, "mattermost")),
	}
	require.NoError(t, os.CopyFS(filepath.Join(*th.App.Config().PluginSettings.Directory, pluginID), os.DirFS(bundleDir)))
	require.Nil(t, th.App.EnablePlugin(pluginID))
	h.waitForMode1()
	return h
}

func (h *runnerSwitchHelper) runtime() *PluginRuntimeManager { return h.App.ch.GetPluginRuntime() }

func (h *runnerSwitchHelper) approve() {
	h.t.Helper()
	list, err := h.App.ListPluginV2Approvals(h.t.Context())
	require.NoError(h.t, err)
	i := slices.IndexFunc(list, func(st *model.PluginV2ApprovalStatus) bool { return st.PluginID == h.pluginID })
	require.GreaterOrEqual(h.t, i, 0)
	_, _, err = h.App.ApprovePluginV2PermissionsFromAPI(h.t.Context(), h.pluginID, contract.ApprovalActor{ID: "admin", Source: contract.ApprovalSourceAdmin}, &model.PluginV2ApproveRequest{
		PermissionsSHA256: list[i].PermissionsSHA256, ReviewDigest: list[i].ReviewDigest, ConfirmPluginID: h.pluginID,
	})
	require.NoError(h.t, err)
}

func (h *runnerSwitchHelper) record() *runnerRecord {
	h.t.Helper()
	rec, _, err := h.runtime().v2.runners.read(h.pluginID)
	require.NoError(h.t, err)
	return rec
}

func (h *runnerSwitchHelper) waitForMode1() {
	h.t.Helper()
	require.Eventually(h.t, func() bool {
		return h.runtime().v1.IsActive(h.pluginID) && !h.runtime().v2.IsActive(h.pluginID)
	}, 30*time.Second, 50*time.Millisecond, "the plugin does not run in Mode 1")
}

func (h *runnerSwitchHelper) waitForMode2() {
	h.t.Helper()
	require.Eventually(h.t, func() bool {
		return h.runtime().v2.IsActive(h.pluginID) && !h.runtime().v1.IsActive(h.pluginID)
	}, 30*time.Second, 50*time.Millisecond, "the plugin does not run in its pod")
}

func (h *runnerSwitchHelper) waitForYes(start transport.RunnerStart) {
	h.t.Helper()
	require.Eventually(h.t, func() bool {
		answer, err := h.runtime().runnerMayActivate(h.pluginID, start)
		if !assert.NoError(h.t, err) || !assert.Empty(h.t, answer.Refused) {
			return false
		}
		if answer.Yes {
			assert.False(h.t, h.runtime().v1.IsActive(h.pluginID), "Core said yes while Mode 1 was active")
		}
		return answer.Yes
	}, 30*time.Second, 100*time.Millisecond)
}

// startPod returns the result of the runner, which exits when the plugin should stop.
func (h *runnerSwitchHelper) startPod() (result <-chan error, stop func()) {
	h.t.Helper()
	reloader, err := mtls.NewCertReloader(h.podCerts)
	require.NoError(h.t, err)
	gw := gateway.NewClient("https://"+h.Server.PluginV2GatewayListenAddr.String(), switchTestCoreName, reloader)
	target, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{BundleDir: h.bundleDir, GatewayClient: gw, Logger: mlog.CreateConsoleTestLogger(h.t)})
	require.NoError(h.t, err)
	r := runner.NewRunner(runner.Config{TLSAddr: h.podAddr, CoreSAN: switchTestCoreName, ProbeAddr: "127.0.0.1:0", Reloader: reloader, Target: target})
	require.NoError(h.t, r.Start())

	ctx, cancel := context.WithCancel(context.Background())
	done, ran := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(ran)
		done <- r.Run(ctx, gw, "1.0.0")
		_ = r.Drain(context.Background())
		_ = gw.Close()
		_ = reloader.Close()
	}()
	stop = func() { cancel(); <-ran }
	h.t.Cleanup(stop)
	return done, stop
}

func TestAV1PluginSwitchesToItsPod(t *testing.T) {
	const id = "com.example.switch"
	h := setupRunnerSwitch(t, id)
	stopped, stopPod := h.startPod()

	// Without an approval nothing changes.
	time.Sleep(3 * time.Second)
	h.waitForMode1()
	require.Nil(t, h.record())

	h.approve()
	h.waitForMode2()
	run := func() string {
		resp, appErr := h.App.ExecuteCommand(request.TestContext(t), &model.CommandArgs{Command: "/where", TeamId: h.BasicTeam.Id, ChannelId: h.BasicChannel.Id, UserId: h.BasicUser.Id})
		require.Nil(t, appErr)
		return resp.Text
	}
	require.Eventually(t, func() bool { return len(h.App.ch.pluginCommandsOf(id)) == 1 }, 10*time.Second, 50*time.Millisecond)
	assert.Equal(t, *h.App.Config().SqlSettings.DataSource, run(), "the plugin does not get the whole configuration")
	require.Equal(t, runnerRemote, h.record().State)

	// A restarted server finds the plugin and its commands without the plugin's help.
	h.App.ch.ShutDownPlugins()
	h.App.InitPlugins(h.Context, *h.App.Config().PluginSettings.Directory, *h.App.Config().PluginSettings.ClientDirectory)
	h.waitForMode2()
	assert.Equal(t, *h.App.Config().SqlSettings.DataSource, run())

	// While the pod is gone, Mode 1 does not start.
	stopPod()
	require.NoError(t, <-stopped)
	h.runtime().SyncRemoteRegistryPlugins()
	assert.False(t, h.runtime().v1.IsActive(id))
	stopped, _ = h.startPod()
	require.Eventually(t, func() bool {
		_, appErr := h.App.ExecuteCommand(request.TestContext(t), &model.CommandArgs{Command: "/where", TeamId: h.BasicTeam.Id, ChannelId: h.BasicChannel.Id, UserId: h.BasicUser.Id})
		return appErr == nil
	}, 30*time.Second, 100*time.Millisecond)

	require.Nil(t, h.App.DisablePlugin(id))
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		require.Fail(t, "the plugin still runs in its pod after it was disabled")
	}
	assert.False(t, h.runtime().IsActive(id))
	assert.Nil(t, h.record())
	assert.Empty(t, h.App.ch.pluginCommandsOf(id))
}

func TestMode1ComesBackWhenThePodFails(t *testing.T) {
	const id = "com.example.switchfails"
	h := setupRunnerSwitch(t, id)
	t.Setenv("SWITCH_TEST_FAIL_IN", h.bundleDir)
	h.approve()
	stopped, _ := h.startPod()
	require.ErrorContains(t, <-stopped, "no start in a pod")
	require.Eventually(t, func() bool { return h.runtime().v1.IsActive(id) }, 30*time.Second, 50*time.Millisecond)
	require.Equal(t, runnerFailed, h.record().State)

	start := transport.RunnerStart{Version: "1.0.0", Host: "pod", Run: model.NewId()}
	answer, err := h.runtime().runnerMayActivate(id, start)
	require.NoError(t, err)
	assert.Contains(t, answer.Refused, "no start in a pod")

	h.approve()
	h.waitForYes(start)
}

func TestARunnerThatDiesOrIsTooLateLosesTheSwitch(t *testing.T) {
	const id = "com.example.switchlate"
	h := setupRunnerSwitch(t, id)
	h.approve()
	rt := h.runtime()
	first := transport.RunnerStart{Version: "1.0.0", Host: "pod", Run: "first"}
	h.waitForYes(first)

	other := transport.RunnerStart{Version: "1.0.0", Host: "other", Run: "second"}
	answer, err := rt.runnerMayActivate(id, other)
	require.NoError(t, err)
	assert.Equal(t, transport.RunnerAnswer{}, answer, "two pods may activate the plugin")

	answer, err = rt.runnerMayActivate(id, transport.RunnerStart{Version: "1.0.0", Host: "pod", Run: "third"})
	require.NoError(t, err)
	assert.False(t, answer.Yes)
	h.waitForMode1()
	answer, err = rt.runnerActivated(id, first)
	require.NoError(t, err)
	assert.NotEmpty(t, answer.Refused, "a second copy may go on")

	h.approve()
	h.waitForYes(first)
	rec, raw, err := rt.v2.runners.read(id)
	require.NoError(t, err)
	rec.Since = time.Now().Add(-runnerSwitchLimit - time.Second)
	require.NoError(t, rt.v2.runners.write(id, raw, rec))
	h.waitForMode1()
}

func TestTheRunnerProtocolNeedsApproval(t *testing.T) {
	const id = "com.example.switchunapproved"
	h := setupRunnerSwitch(t, id)
	payload, err := json.Marshal(transport.RunnerStart{Version: "1.0.0"})
	require.NoError(t, err)
	raw, err := h.App.ch.answerRunner(id, transport.MethodRunnerMayActivate, payload)
	require.NoError(t, err)
	var answer transport.RunnerAnswer
	require.NoError(t, json.Unmarshal(raw, &answer))
	assert.Contains(t, answer.Refused, "not approved")
	assert.Nil(t, h.record())
}

func TestTurningV2OffBringsMode1Back(t *testing.T) {
	const id = "com.example.switchoff"
	h := setupRunnerSwitch(t, id)
	stopped, _ := h.startPod()
	h.approve()
	h.waitForMode2()
	h.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.EnablePluginV2 = new(false) })
	require.NoError(t, <-stopped)
	h.waitForMode1()
}

func (ch *Channels) pluginCommandsOf(pluginID string) []*PluginCommand {
	ch.pluginCommandsLock.RLock()
	defer ch.pluginCommandsLock.RUnlock()
	var commands []*PluginCommand
	for _, command := range ch.pluginCommands {
		if command.PluginId == pluginID {
			commands = append(commands, command)
		}
	}
	return commands
}

func TestKeepUnsentSettings(t *testing.T) {
	current := &model.Config{}
	current.SetDefaults()
	current.FileSettings.AmazonS3AccessKeyId = new("key id")
	current.PluginSettings.Plugins["other"] = map[string]any{"a": "b"}
	current.PluginSettings.PluginStates["other"] = &model.PluginState{Enable: true}

	sent := &model.Config{}
	sent.ServiceSettings.SiteURL = new("https://new.example.com")
	sent.PluginSettings.Plugins = map[string]map[string]any{"mine": {"x": false}}
	keepUnsentSettings(sent, current)

	assert.Equal(t, "https://new.example.com", *sent.ServiceSettings.SiteURL)
	assert.Equal(t, "key id", *sent.FileSettings.AmazonS3AccessKeyId)
	assert.Equal(t, map[string]any{"x": false}, sent.PluginSettings.Plugins["mine"])
	assert.Equal(t, map[string]any{"a": "b"}, sent.PluginSettings.Plugins["other"])
	assert.True(t, sent.PluginSettings.PluginStates["other"].Enable)
	assert.Equal(t, current.SqlSettings.DataSource, sent.SqlSettings.DataSource)
}

// Metrics saves the whole configuration when it starts, with a model that does not know Plugin v2.
func TestASaveByAnOldPluginKeepsPluginV2On(t *testing.T) {
	th := Setup(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
		cfg.PluginSettings.EnablePluginV2Mode3 = new(true)
		cfg.PluginSettings.AllowPrivilegedPlugins = new(true)
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
	})
	api := th.App.NewPluginAPI(th.Context, &model.Manifest{Id: "com.example.old"})
	before := api.GetUnsanitizedConfig().PluginSettings

	sent := api.GetUnsanitizedConfig()
	old := &sent.PluginSettings
	old.EnablePluginV2, old.EnablePluginV2Mode3, old.AllowPrivilegedPlugins = nil, nil, nil
	old.PluginV2GatewayListenAddress, old.PluginV2GatewayTLSDir, old.PluginV2RegistryPath = nil, nil, nil
	sent.ServiceSettings.SiteURL = new("https://new.example.com")
	require.Nil(t, api.SaveConfig(sent))

	require.Equal(t, "https://new.example.com", *th.App.Config().ServiceSettings.SiteURL)
	require.Equal(t, before, th.App.Config().PluginSettings)
}
