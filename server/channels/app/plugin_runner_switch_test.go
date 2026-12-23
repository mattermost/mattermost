// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"gopkg.in/yaml.v3"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	pb "github.com/mattermost/mattermost/server/public/pluginv2/proto/v2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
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

func (p *v1) OnDeactivate() error {
	if appErr := p.API.KVSet("deactivated", []byte("yes")); appErr != nil {
		return appErr
	}
	return nil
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

func (h *runnerSwitchHelper) setEntry(entry registry.PluginEntry) {
	h.t.Helper()
	raw, err := yaml.Marshal(map[string]any{"plugins": []registry.PluginEntry{entry}})
	require.NoError(h.t, err)
	require.NoError(h.t, os.WriteFile(*h.App.Config().PluginSettings.PluginV2RegistryPath, raw, 0600))
	require.NoError(h.t, h.Server.PluginV2Registry().(*registry.StaticYAMLRegistry).Reload())
}

// storeBundle puts the plugin where a restarted server installs it from.
func (h *runnerSwitchHelper) storeBundle() {
	h.t.Helper()
	bundle, err := exec.Command("tar", "-czC", filepath.Dir(h.bundleDir), h.pluginID).Output()
	require.NoError(h.t, err)
	_, appErr := h.Server.writeFile(bytes.NewReader(bundle), getBundleStorePath(h.pluginID))
	require.Nil(h.t, appErr)
}

func (h *runnerSwitchHelper) approve() {
	h.t.Helper()
	list, err := h.App.ListPluginV2Approvals(h.t.Context())
	require.NoError(h.t, err)
	// A version that waits for its approval comes after the installed one.
	slices.Reverse(list)
	i := slices.IndexFunc(list, func(st *model.PluginV2ApprovalStatus) bool { return st.PluginID == h.pluginID && !st.Allowed })
	if i < 0 {
		i = slices.IndexFunc(list, func(st *model.PluginV2ApprovalStatus) bool { return st.PluginID == h.pluginID })
	}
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
	r := runner.NewRunner(runner.Config{TLSAddr: h.podAddr, CoreSAN: switchTestCoreName, ProbeAddr: "127.0.0.1:0", Reloader: reloader, Target: target, StayInterval: 200 * time.Millisecond})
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

func TestAPodStartsOverAfterV2WasOffForAWhile(t *testing.T) {
	const id = "com.example.switchstale"
	h := setupRunnerSwitch(t, id)
	stopped, _ := h.startPod()
	h.approve()
	h.waitForMode2()

	// The server restarts with Plugin v2 turned off, so the pod does not hear of it.
	h.storeBundle()
	h.App.ch.ShutDownPlugins()
	h.Server.forgetRunnersWhileV2IsOff()
	require.Empty(t, stopped)
	h.App.InitPlugins(h.Context, *h.App.Config().PluginSettings.Directory, *h.App.Config().PluginSettings.ClientDirectory)

	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		require.Fail(t, "two copies of the plugin run")
	}
	h.waitForMode1()
	h.startPod() // as Kubernetes does
	h.waitForMode2()
}

func TestOnlyTheLastPodDeactivatesThePlugin(t *testing.T) {
	const id = "com.example.switchlast"
	h := setupRunnerSwitch(t, id)
	_, stopPod := h.startPod()
	h.approve()
	h.waitForMode2()
	require.Eventually(t, func() bool { return h.record().State == runnerRemote }, 20*time.Second, 50*time.Millisecond)
	rt := h.runtime()
	run := transport.RunnerStart{Version: "1.0.0", Hooks: h.record().Hooks, Host: "pod", Run: h.record().Run}
	mayDeactivate := func() bool {
		t.Helper()
		answer, err := rt.runnerStopping(id, run)
		require.NoError(t, err)
		return answer.Yes
	}
	setReplicas := func(n int) {
		t.Helper()
		entry := *h.App.ch.pluginV2RegistryEntry(id)
		entry.MaxReplicas = n
		h.setEntry(entry)
	}
	setReadyPods := func(addrs ...string) {
		t.Helper()
		mp, err := rt.v2.activePlugin(id)
		require.NoError(t, err)
		mp.resolver.UpdateEndpoints(addrs)
	}

	setReadyPods()
	assert.False(t, mayDeactivate(), "the number of replicas is not known")
	setReplicas(2)
	assert.False(t, mayDeactivate(), "the plugin has two replicas")
	setReplicas(1)

	setReadyPods("127.0.0.1:1")
	assert.False(t, mayDeactivate(), "after a scale-down, the other pod still runs")

	// During an update the new pod starts before the old one stops.
	setReadyPods()
	other := transport.RunnerStart{Version: "1.0.0", Hooks: run.Hooks, Host: "other", Run: "other"}
	answer, err := rt.runnerMayActivate(id, other)
	require.NoError(t, err)
	require.True(t, answer.Yes)
	assert.False(t, mayDeactivate(), "another pod starts the plugin")
	_, err = rt.runnerActivated(id, other)
	require.NoError(t, err)
	assert.False(t, mayDeactivate(), "another pod runs the plugin")

	// The pod is the only one again.
	_, err = rt.runnerActivated(id, run)
	require.NoError(t, err)
	require.True(t, mayDeactivate())
	answer, err = rt.runnerMayActivate(id, other)
	require.NoError(t, err)
	assert.Equal(t, transport.RunnerAnswer{}, answer, "another pod must wait for OnDeactivate")
	_, err = rt.runnerStopped(id, run)
	require.NoError(t, err)
	answer, err = rt.runnerMayActivate(id, other)
	require.NoError(t, err)
	assert.True(t, answer.Yes)
	_, err = rt.runnerActivated(id, run)
	require.NoError(t, err)

	// With the real plugin. Leaving Mode 1 has called OnDeactivate too.
	api := h.App.NewPluginAPI(h.Context, &model.Manifest{Id: id})
	require.Nil(t, api.KVDelete("deactivated"))
	setReadyPods()
	stopPod()
	value, appErr := api.KVGet("deactivated")
	require.Nil(t, appErr)
	assert.Equal(t, "yes", string(value))
	assert.True(t, h.record().Leaving.IsZero())
}

func TestARunnerPluginBecomesNative(t *testing.T) {
	const id = "com.example.switchnative"
	h := setupRunnerSwitch(t, id)
	stopped, _ := h.startPod()
	h.approve()
	h.waitForMode2()
	require.Eventually(t, func() bool { return len(h.App.ch.pluginCommandsOf(id)) == 1 }, 10*time.Second, 50*time.Millisecond)

	reloader, err := mtls.NewCertReloader(h.podCerts)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reloader.Close() })
	pod := sdk.NewServer(nil)
	addr, err := pod.ServeMTLS("127.0.0.1:0", reloader, switchTestCoreName)
	require.NoError(t, err)
	require.NoError(t, pod.Activate(t.Context()))
	t.Cleanup(func() { _ = pod.Drain(context.Background()) })

	installVersion := func(version string) {
		t.Helper()
		manifest := fmt.Appendf(nil, `{"id": %q, "version": %q, "protocol_version": 2, "runtime": "native", "server": {"executable": "plugin"}}`, id, version)
		for _, dir := range []string{h.bundleDir, filepath.Join(*h.App.Config().PluginSettings.Directory, id)} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plugin.json"), manifest, 0600))
		}
		h.storeBundle()
	}
	installVersion("2.0.0")
	entry := registry.PluginEntry{
		PluginID: id, Placement: registry.PlacementRemote, Runtime: registry.RuntimeNative, ProtocolVersion: 2,
		Namespace: "mattermost", Endpoints: []string{addr}, Scopes: []string{"commands:register"}, DeclaredCommandTriggers: []string{"one", "two"},
	}
	h.setEntry(approvedEntry(entry))
	inMode4 := func() bool {
		mp, activeErr := h.runtime().v2.activePlugin(id)
		return activeErr == nil && mp.mode == PluginMode4RemoteV2
	}
	require.Eventually(t, inMode4, 30*time.Second, 50*time.Millisecond, "the server still uses the runner")
	require.NoError(t, <-stopped)
	assert.Nil(t, h.record())
	assert.Empty(t, h.App.ch.pluginCommandsOf(id), "the runner's commands are left")

	triggers := func() []string {
		var all []string
		for _, pc := range h.App.ch.pluginCommandsOf(id) {
			all = append(all, pc.Command.Trigger)
		}
		slices.Sort(all)
		return all
	}
	waitForTriggers := func(want ...string) {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) { assert.Equal(c, want, triggers()) }, 20*time.Second, 50*time.Millisecond)
	}
	backend := NewPluginV2GatewayBackend(h.App, nil, nil, nil)
	for _, trigger := range []string{"one", "two"} {
		require.NoError(t, backend.RegisterCommand(t.Context(), id, &gateway.V2CommandRegistration{Trigger: trigger}))
	}
	waitForTriggers("one", "two")

	// Another server gets a message.
	h.App.ch.setPluginCommands(id, nil)
	h.App.ch.runnerChanged(id)
	assert.Equal(t, []string{"one", "two"}, triggers())

	// A restarted server.
	restart := func() {
		h.App.ch.ShutDownPlugins()
		h.App.ch.setPluginCommands(id, nil)
		h.App.InitPlugins(h.Context, *h.App.Config().PluginSettings.Directory, *h.App.Config().PluginSettings.ClientDirectory)
		require.Eventually(t, inMode4, 30*time.Second, 50*time.Millisecond)
	}
	restart()
	waitForTriggers("one", "two")

	// The next version has one command less.
	installVersion("2.1.0")
	restart()
	waitForTriggers("one", "two")
	require.NoError(t, backend.RegisterCommand(t.Context(), id, &gateway.V2CommandRegistration{Trigger: "two"}))
	waitForTriggers("two")

	require.Nil(t, h.App.ch.RemovePlugin(id))
	left, err := h.runtime().storedCommands(nativeCommands, id)
	require.NoError(t, err)
	assert.Empty(t, left)
}

// Every pod gets an event once, whatever server the sending pod is connected to.
func TestClusterEventsOfAPluginInPods(t *testing.T) {
	const id = "com.example.podevents"
	cluster := &testlib.FakeClusterInterface{}
	th := SetupWithClusterMock(t, cluster)
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
		cfg.PluginSettings.AllowPrivilegedPlugins = new(true)
	})
	srvReloader, cliReloader := setupMode4MTLSFixtures(t, id, "mm")
	received := make(chan string, 10)
	var addrs []string
	for _, ip := range []string{"127.0.0.1", "127.0.0.2", "127.0.0.3"} {
		ln, err := net.Listen("tcp", ip+":0")
		require.NoError(t, err)
		srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(srvReloader.ServerTLSConfig())))
		dispatch := plugin.NewHooksDispatcher(&eventReceiver{ip: ip, received: received}, []string{"OnPluginClusterEvent"})
		pb.RegisterBridgeServiceServer(srv, transport.NewBridgeGRPCService(transport.BridgeServerConfig{SchemaVersion: transport.BridgeSchemaVersion, Handler: transport.BridgeHandler(dispatch)}))
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(srv.Stop)
		addrs = append(addrs, ln.Addr().String())
	}
	resolver := transport.NewEndpointResolver(transport.ResolverConfig{})
	resolver.UpdateEndpoints(addrs)
	client := transport.NewBridgeClient(id, registry.SANForPlugin(id, "mm"), cliReloader, resolver)
	t.Cleanup(func() { _ = client.Close() })

	api := &runnerAPI{PluginAPI: NewPluginAPI(th.App, th.Context, &model.Manifest{Id: id})}
	from := peer.NewContext(t.Context(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2), Port: 1234}})
	pod, closer := plugin.NewRPCClientAPI(func(_ context.Context, method string, payload []byte) ([]byte, error) {
		return th.App.legacyDispatcher(api)(from, method, payload)
	})
	t.Cleanup(func() { _ = closer.Close() })
	cluster.ClearMessages()
	require.NoError(t, pod.PublishPluginClusterEvent(model.PluginClusterEvent{Id: "done", Data: []byte("u1")}, model.PluginClusterEventSendOptions{TargetId: "a server"}))

	// The server may connect to the plugin only after the event.
	mp := &managedV2Plugin{
		pluginID: id, mode: PluginMode2RemoteRunner, manifest: &model.Manifest{Id: id}, bridgeClient: client, resolver: resolver,
		implemented: map[string]bool{"OnPluginClusterEvent": true}, state: model.PluginStateRunning,
	}
	mp.bundle = &model.BundleInfo{Manifest: mp.manifest}
	mp.mode2Hooks, mp.mode2HooksErr, mp.mode2Closer = plugin.NewRPCClientHooks(client.Call, th.Server.Log(), []string{"OnPluginClusterEvent"})
	rt := th.App.ch.GetPluginRuntime().V2()
	mp.hooks = rt.newV2PluginHooks(mp)
	rt.mu.Lock()
	rt.plugins[id] = mp
	rt.mu.Unlock()
	require.Eventually(t, func() bool { return len(received) == 2 }, 10*time.Second, 20*time.Millisecond)
	isPluginEvent := func(m *model.ClusterMessage) bool { return m.Event == model.ClusterEventPluginEvent }
	assert.Empty(t, cluster.SelectMessages(isPluginEvent))

	// A server that still runs the plugin itself sends events over the cluster.
	th.Server.clusterPluginEventHandler(&model.ClusterMessage{Event: model.ClusterEventPluginEvent, Props: map[string]string{"PluginID": id, "EventID": "again"}})
	time.Sleep(200 * time.Millisecond)
	require.Len(t, received, 2)
	assert.ElementsMatch(t, []string{"127.0.0.1 done u1", "127.0.0.3 done u1"}, []string{<-received, <-received})
}

type eventReceiver struct {
	plugin.Hooks
	ip       string
	received chan string
}

func (r *eventReceiver) OnPluginClusterEvent(_ *plugin.Context, ev model.PluginClusterEvent) {
	r.received <- r.ip + " " + ev.Id + " " + string(ev.Data)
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

func TestTurnedOnWithoutPrivilegedPlugins(t *testing.T) {
	th := Setup(t)
	r := NewV2PluginRuntime(th.App.ch, nil)
	cfg := th.App.Config().Clone()
	cfg.PluginSettings.EnablePluginV2 = new(true)
	cfg.PluginSettings.EnablePluginV2Mode3 = new(true)
	require.False(t, *cfg.PluginSettings.AllowPrivilegedPlugins)

	const id = "com.example.plugin"
	cfg.PluginSettings.PluginStates[id] = &model.PluginState{Enable: true}
	for mode, want := range map[PluginMode]bool{
		PluginMode2RemoteRunner: false,
		PluginMode3LocalUDS:     true,
		PluginMode4RemoteV2:     true,
	} {
		mp := &managedV2Plugin{pluginID: id, manifest: &model.Manifest{Id: id}, mode: mode}
		require.Equal(t, want, r.turnedOn(cfg, mp), mode)
	}
}
