// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/runner"
)

type noOperatorPlugin struct{ gw *sdk.GatewayClient }

func (p *noOperatorPlugin) SetRuntime(rt *sdk.Runtime) { p.gw = rt.Gateway }

func (p *noOperatorPlugin) MessageWillBePosted(ctx context.Context, req *sdk.MessageHookRequest) (*sdk.MessageHookResponse, error) {
	version, err := p.gw.GetServerVersion(ctx)
	if err != nil {
		return nil, err
	}
	return &sdk.MessageHookResponse{ModifiedMessage: req.Message + " [v2 on " + version + "]"}, nil
}

// TestRemotePluginsWithoutAnOperator follows section 8 of docs/plugin-v2-runbook.md: Core reads the
// plugins from a file, and an administrator approves and enables them.
func TestRemotePluginsWithoutAnOperator(t *testing.T) {
	const (
		nativeID = "com.example.native"
		runnerID = "com.example.runner"
		coreName = "mm-core-gateway.mattermost.svc"
	)
	ca, err := mtls.GenerateInternalCA("no-operator", time.Hour)
	require.NoError(t, err)
	certDir := func(name string) string {
		cert, key, certErr := ca.IssueLeafCert(name, time.Hour)
		require.NoError(t, certErr)
		dir := t.TempDir()
		require.NoError(t, mtls.WriteCertDir(dir, cert, key, ca.CertPEM))
		return dir
	}
	freeAddr := func() string {
		ln, listenErr := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, listenErr)
		defer ln.Close()
		return ln.Addr().String()
	}
	nativeAddr, runnerAddr := freeAddr(), freeAddr()

	registryPath := filepath.Join(t.TempDir(), "registry.yaml")
	require.NoError(t, os.WriteFile(registryPath, fmt.Appendf(nil, `
plugins:
  - plugin_id: %s
    placement: remote
    runtime: native
    namespace: mattermost
    endpoints: [%q]
    hooks: [MessageWillBePosted]
    scopes: [posts:read, posts:write, config:site]
  - plugin_id: %s
    placement: remote
    runtime: runner
    namespace: mattermost
    endpoints: [%q]
`, nativeID, nativeAddr, runnerID, runnerAddr), 0600))

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.PluginSettings.EnablePluginV2 = new(true)
		cfg.PluginSettings.PluginV2GatewayListenAddress = new("127.0.0.1:0")
		cfg.PluginSettings.PluginV2GatewayTLSDir = new(certDir(coreName))
		cfg.PluginSettings.PluginV2RegistryPath = &registryPath
	}).InitBasic(t)
	gatewayAddr := th.Server.PluginV2GatewayListenAddr.String()

	requireActive := func(id string, active bool) {
		t.Helper()
		require.Eventually(t, func() bool { return th.App.ch.GetPluginRuntime().IsActive(id) == active }, 20*time.Second, 50*time.Millisecond, id)
	}
	allowPrivileged := func(allow bool) {
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.AllowPrivilegedPlugins = &allow })
	}

	require.False(t, *th.App.Config().PluginSettings.AllowPrivilegedPlugins, "the default changed")
	for _, id := range []string{nativeID, runnerID} {
		require.NotNil(t, th.App.EnablePlugin(id), "a plugin without an approval starts")
	}
	hash := approveListedPlugin(t, th, nativeID).PermissionsSHA256

	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		assert.NoError(t, sdk.Run(ctx, &noOperatorPlugin{}, sdk.WithRunConfig(sdk.RunConfig{
			PluginID: nativeID, Version: "1.0.0", PermissionsSHA256: hash, ListenAddr: nativeAddr, ProbeAddr: "disabled",
			TLSDir: certDir(registry.SANForPlugin(nativeID, "mattermost")), GatewayURL: "https://" + gatewayAddr, GatewaySAN: coreName,
		})))
	}()
	t.Cleanup(func() { cancel(); <-stopped })
	require.Nil(t, th.App.EnablePlugin(nativeID))
	requireActive(nativeID, true)

	// Every v1 plugin in a runner is Privileged.
	allowPrivileged(true)
	approveListedPlugin(t, th, runnerID)
	allowPrivileged(false)
	require.NotNil(t, th.App.EnablePlugin(runnerID))
	allowPrivileged(true)

	bundleDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bundleDir, "plugin.json"),
		[]byte(`{"id": "com.example.runner", "version": "1.0.0", "server": {"executable": "plugin"}}`), 0600))
	utils.CompileGo(t, `package main

import (
	"os"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type v1 struct{ plugin.MattermostPlugin }

func (p *v1) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	if args.Command == "/crash" {
		os.Exit(1)
	}
	return &model.CommandResponse{Text: "v1 on " + p.API.GetServerVersion()}, nil
}

func main() { plugin.ClientMain(&v1{}) }
`, filepath.Join(bundleDir, "plugin"))
	reloader, err := mtls.NewCertReloader(certDir(registry.SANForPlugin(runnerID, "mattermost")))
	require.NoError(t, err)
	t.Cleanup(func() { _ = reloader.Close() })
	gw := gateway.NewClient("https://"+gatewayAddr, coreName, reloader)
	t.Cleanup(func() { _ = gw.Close() })
	target, err := runner.NewV1Supervisor(runner.V1SupervisorConfig{BundleDir: bundleDir, GatewayClient: gw, Logger: mlog.CreateConsoleTestLogger(t)})
	require.NoError(t, err)
	r := runner.NewRunner(runner.Config{TLSAddr: runnerAddr, CoreSAN: coreName, ProbeAddr: "127.0.0.1:0", Reloader: reloader, Target: target})
	require.NoError(t, r.Start())
	t.Cleanup(func() { _ = r.Drain(context.Background()) })

	go func() { _ = r.Run(t.Context(), gw, "1.0.0") }()
	require.Nil(t, th.App.EnablePlugin(runnerID))
	requireActive(runnerID, true)

	post, _, appErr := th.App.CreatePost(th.Context, &model.Post{ChannelId: th.BasicChannel.Id, UserId: th.BasicUser.Id, Message: "hi"}, th.BasicChannel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	assert.Equal(t, "hi [v2 on "+model.CurrentVersion+"]", post.Message)

	v2 := th.App.ch.GetPluginRuntime().V2()
	resp, err := v2.ExecuteCommand(t.Context(), runnerID, &plugin.Context{}, &model.CommandArgs{Command: "/version"})
	require.NoError(t, err)
	assert.Equal(t, "v1 on "+model.CurrentVersion, resp.Text)
	_, err = v2.ExecuteCommand(t.Context(), runnerID, &plugin.Context{}, &model.CommandArgs{Command: "/crash"})
	require.Error(t, err)

	diagnostics, err := th.App.GetPluginV2Diagnostics("")
	require.NoError(t, err)
	names := map[string]string{}
	for _, d := range diagnostics {
		names[d.PluginId] = d.CertificateName
	}
	assert.Equal(t, registry.SANForPlugin(nativeID, "mattermost"), names[nativeID])

	allowPrivileged(false)
	requireActive(runnerID, false)
	requireActive(nativeID, true)
}
