// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	saml2 "github.com/mattermost/gosaml2"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdk "github.com/mattermost/mattermost/server/public/pluginv2"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

var requiredHooks = []string{hookOnSAMLLogin, hookConfigurationWillBeSaved}

// checkingPlugin has both hooks. answer decides what they do.
type checkingPlugin struct {
	id       string
	mode     PluginMode
	manifest *model.Manifest
	calls    atomic.Int32
	answer   atomic.Pointer[func(context.Context) error]
	breakIt  func() // makes every later call a transport error
}

func (p *checkingPlugin) set(answer func(context.Context) error) { p.answer.Store(&answer) }

func (p *checkingPlugin) ask(ctx context.Context) error {
	p.calls.Add(1)
	return (*p.answer.Load())(ctx)
}

func accept(context.Context) error { return nil }
func reject(context.Context) error { return errors.New("not today") }
func hang(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// v1CheckingHooks is the same plugin built for v1.
type v1CheckingHooks struct {
	plugin.Hooks
	p *checkingPlugin
}

func (h v1CheckingHooks) OnSAMLLogin(*plugin.Context, *model.User, *saml2.AssertionInfo) error {
	return h.p.ask(context.Background())
}

func (h v1CheckingHooks) ConfigurationWillBeSaved(*model.Config) (*model.Config, error) {
	return nil, h.p.ask(context.Background())
}

type requiredHooksTest struct {
	*TestHelper
	t         *testing.T
	pluginDir string
	registry  *registry.OperatorRegistry
}

func setupRequiredHooks(t *testing.T) *requiredHooksTest {
	t.Helper()
	th := &requiredHooksTest{TestHelper: Setup(t), t: t, pluginDir: t.TempDir(), registry: registry.NewOperatorRegistry()}
	enablePluginV2Mode3(th.TestHelper)
	th.InitBasic(t)
	env, err := plugin.NewEnvironment(
		func(m *model.Manifest) plugin.API { return th.App.NewPluginAPI(th.Context, m) },
		NewDriverImpl(th.Server), th.pluginDir, t.TempDir(), th.App.Log(), nil,
	)
	require.NoError(t, err)
	th.App.ch.SetPluginsEnvironment(env)
	t.Cleanup(th.App.ch.GetPluginRuntime().Shutdown)
	th.Server.SetOnPluginV2ApprovalRevoked(th.App.ch.stopDisallowedV2Plugins)
	require.NoError(t, th.Server.ensurePluginV2Services())
	th.Server.pluginV2Mu.Lock()
	th.Server.pluginV2Registry = th.registry
	th.Server.pluginV2Mu.Unlock()
	return th
}

// install enables, installs and approves a plugin that has both hooks. It does not run.
func (th *requiredHooksTest) install(mode PluginMode, id, policy string) *checkingPlugin {
	th.t.Helper()
	p := &checkingPlugin{id: id, mode: mode}
	p.set(accept)

	var policies map[string]string
	if policy != "" {
		policies = map[string]string{hookOnSAMLLogin: policy, hookConfigurationWillBeSaved: policy}
	}
	// Enabled first, because this makes Core start what is installed.
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.PluginStates[id] = &model.PluginState{Enable: true} })
	var mp contract.ManifestPermissions
	if mode == PluginMode3LocalUDS {
		p.manifest = &model.Manifest{
			Id: id, Name: id, Version: "1.0.0", ProtocolVersion: 2, Hooks: requiredHooks,
			Server:      &model.ManifestServer{Executable: "missing"},
			Permissions: &model.ManifestPermissions{APIScopes: []string{"config:own", "users:read"}, HookFailPolicies: policies},
		}
		raw, err := json.Marshal(p.manifest)
		require.NoError(th.t, err)
		require.NoError(th.t, os.MkdirAll(filepath.Join(th.pluginDir, id), 0700))
		require.NoError(th.t, os.WriteFile(filepath.Join(th.pluginDir, id, "plugin.json"), raw, 0600))
		mp = ManifestPermissionsFromModel(p.manifest)
	} else {
		runtime := registry.RuntimeNative
		if mode == PluginMode2RemoteRunner {
			runtime = registry.RuntimeRunner
		}
		require.NoError(th.t, th.registry.Upsert(registry.PluginEntry{
			PluginID: id, Placement: registry.PlacementRemote, Runtime: runtime, Namespace: "mm",
			Scopes: []string{"users:read"}, Hooks: requiredHooks, HookFailPolicies: policies,
		}))
		entry := th.App.ch.pluginV2RegistryEntry(id)
		p.manifest = remoteRegistryManifest(id, entry)
		mp = manifestPermissionsFromRegistryEntry(entry)
	}
	require.Equal(th.t, mode, ResolvePluginPlacement(p.manifest, th.App.ch.pluginV2RegistryEntry(id)))
	require.NoError(th.t, th.Server.ApprovePluginV2Permissions(contract.ApprovalRecord{
		PluginID: id, PermissionsSHA256: mp.PermissionsSHA256(), Tier: contract.ClassifyRiskTier(mp),
		IsolationLevel: mp.IsolationLevel, ApprovedBy: "admin", PrivilegedAcknowledged: true,
	}))
	return p
}

// fail records a failed start, as if the plugin crashed or its pods were gone.
func (th *requiredHooksTest) fail(p *checkingPlugin) {
	rt := th.App.ch.GetPluginRuntime().V2()
	rt.setFailed(&model.BundleInfo{Path: remoteBundlePrefix + p.id, Manifest: p.manifest}, p.mode, errors.New("no pods"))
}

func (th *requiredHooksTest) login() *model.AppError {
	return model.AsAppError(th.App.ch.RunV2OnSAMLLogin(&plugin.Context{}, th.BasicUser, nil))
}

func (th *requiredHooksTest) save() *model.AppError {
	_, _, err := th.App.SaveConfig(th.App.Config().Clone(), true)
	return err
}

// start makes the plugin run, as if its process or pods were up.
func (th *requiredHooksTest) start(p *checkingPlugin) {
	t := th.t
	t.Helper()
	rt := th.App.ch.GetPluginRuntime().V2()
	srv := sdk.NewServer(nil)
	for _, hook := range requiredHooks {
		srv.HandleHook(hook, func(ctx context.Context, _ string, _ []byte) ([]byte, error) {
			err := p.ask(ctx)
			if err == nil || ctx.Err() != nil {
				return nil, err
			}
			return json.Marshal(map[string]string{"error": err.Error()})
		})
	}
	require.NoError(t, srv.Activate(t.Context()))
	t.Cleanup(func() { _ = srv.Close() })
	p.breakIt = func() { _ = srv.Close() }

	switch p.mode {
	case PluginMode2RemoteRunner:
		var broken atomic.Bool
		p.breakIt = func() { broken.Store(true) }
		dispatch := plugin.NewHooksDispatcher(v1CheckingHooks{plugin.NewNoopHooks(), p}, requiredHooks)
		mp := &managedV2Plugin{pluginID: p.id, mode: p.mode, manifest: p.manifest, implemented: map[string]bool{hookOnSAMLLogin: true, hookConfigurationWillBeSaved: true}}
		call := func(ctx context.Context, method string, payload []byte) ([]byte, error) {
			if broken.Load() {
				return nil, errors.New("connection refused")
			}
			ctx, cancel := context.WithTimeout(ctx, rt.effectiveTimeout(mp, time.Minute))
			defer cancel()
			type result struct {
				resp []byte
				err  error
			}
			done := make(chan result, 1)
			go func() {
				resp, err := dispatch(ctx, method, payload)
				done <- result{resp, err}
			}()
			select {
			case r := <-done:
				return r.resp, r.err
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		mp.mode2Hooks, mp.mode2HooksErr, mp.mode2Closer = plugin.NewRPCClientHooks(call, th.Server.Log(), requiredHooks)
		attachRemotePlugin(rt, mp)
	case PluginMode3LocalUDS:
		sock := filepath.Join(t.TempDir(), "p.sock")
		go func() { _ = srv.ServeUDS(sock) }()
		require.Eventually(t, func() bool { _, err := os.Stat(sock); return err == nil }, 5*time.Second, 5*time.Millisecond)
		require.NoError(t, rt.AttachExternalUDSPlugin(p.manifest, sock))
	case PluginMode4RemoteV2:
		srvReloader, cliReloader := setupMode4MTLSFixtures(t, p.id, "mm")
		addr, err := srv.ServeMTLS("127.0.0.1:0", srvReloader, "mm-core.mm.svc")
		require.NoError(t, err)
		th.Server.syncPluginV2Grant(&model.BundleInfo{Path: remoteBundlePrefix + p.id, Manifest: p.manifest})
		attachRemotePlugin(rt, &managedV2Plugin{
			pluginID: p.id, mode: p.mode, manifest: p.manifest, implemented: map[string]bool{},
			mode4Pool: newMode4ClientPool(registry.SANForPlugin(p.id, "mm"), cliReloader, resolverFor(addr)),
		})
	}
	rt.SetHookTimeoutOverride(p.id, 300*time.Millisecond)
}

const (
	loginUnavailable  = "api.user.authorize_oauth_user.saml_plugin_unavailable.app_error"
	loginRejected     = "api.user.authorize_oauth_user.saml_hook_error.app_error"
	configUnavailable = "app.save_config.plugin_unavailable.app_error"
	configRejected    = "app.save_config.plugin_hook_error"
)

func requireAppError(t *testing.T, id string, err *model.AppError) {
	t.Helper()
	if id == "" {
		require.Nil(t, err)
		return
	}
	require.NotNil(t, err)
	require.Equal(t, id, err.Id, err.Error())
}

func TestRequiredHooksOfAPluginThatDoesNotAnswer(t *testing.T) {
	for _, mode := range []PluginMode{PluginMode2RemoteRunner, PluginMode3LocalUDS, PluginMode4RemoteV2} {
		for _, policy := range []string{"", model.HookFailClosed, model.HookFailOpen} {
			t.Run(mode.String()+"/policy="+policy, func(t *testing.T) {
				th := setupRequiredHooks(t)
				p := th.install(mode, "com.example.check", policy)
				wantLogin, wantConfig := loginUnavailable, configUnavailable
				if policy == model.HookFailOpen {
					wantLogin, wantConfig = "", ""
				}

				// Installed and enabled, but it did not start.
				th.fail(p)
				requireAppError(t, wantLogin, th.login())
				requireAppError(t, wantConfig, th.save())

				th.start(p)
				requireAppError(t, "", th.login())
				requireAppError(t, "", th.save())
				require.EqualValues(t, 2, p.calls.Load())

				p.set(reject)
				requireAppError(t, loginRejected, th.login())
				requireAppError(t, configRejected, th.save())

				p.set(hang)
				requireAppError(t, wantLogin, th.login())
				requireAppError(t, wantConfig, th.save())

				p.set(accept)
				p.breakIt()
				requireAppError(t, wantLogin, th.login())
				requireAppError(t, wantConfig, th.save())
			})
		}
	}
}

func TestRequiredHooksOfAPluginThatShouldNotRun(t *testing.T) {
	for _, mode := range []PluginMode{PluginMode2RemoteRunner, PluginMode3LocalUDS, PluginMode4RemoteV2} {
		t.Run(mode.String(), func(t *testing.T) {
			th := setupRequiredHooks(t)
			p := th.install(mode, "com.example.check", "")
			requireAppError(t, loginUnavailable, th.login())

			// A login that comes while the plugin still starts waits for it.
			unlock := make(chan struct{})
			go func() {
				defer close(unlock)
				time.Sleep(100 * time.Millisecond)
				th.start(p)
			}()
			requireAppError(t, "", th.login())
			<-unlock

			// The admin revokes the approval of the broken plugin.
			p.set(hang)
			require.NoError(t, th.Server.RevokePluginV2Permissions(p.id, ""))
			requireAppError(t, "", th.login())
			requireAppError(t, "", th.save())
		})
	}
}

func TestAdminCanTurnOffAPluginWhoseSettingsHookFails(t *testing.T) {
	for _, mode := range []PluginMode{PluginMode2RemoteRunner, PluginMode3LocalUDS, PluginMode4RemoteV2} {
		for name, turnOff := range map[string]func(th *requiredHooksTest, id string) *model.AppError{
			"disable": func(th *requiredHooksTest, id string) *model.AppError { return th.App.DisablePlugin(id) },
			"plugin state": func(th *requiredHooksTest, id string) *model.AppError {
				cfg := th.App.Config().Clone()
				cfg.PluginSettings.PluginStates[id].Enable = false
				cfg.PluginSettings.PluginStates["com.example.other"].Enable = false
				_, _, err := th.App.SaveConfig(cfg, true)
				return err
			},
			"plugin v2 off": func(th *requiredHooksTest, _ string) *model.AppError {
				cfg := th.App.Config().Clone()
				*cfg.PluginSettings.EnablePluginV2 = false
				_, _, err := th.App.SaveConfig(cfg, true)
				return err
			},
			"privileged plugins off": func(th *requiredHooksTest, _ string) *model.AppError {
				cfg := th.App.Config().Clone()
				*cfg.PluginSettings.AllowPrivilegedPlugins = false
				_, _, err := th.App.SaveConfig(cfg, true)
				return err
			},
			"all plugins off": func(th *requiredHooksTest, _ string) *model.AppError {
				cfg := th.App.Config().Clone()
				*cfg.PluginSettings.Enable = false
				_, _, err := th.App.SaveConfig(cfg, true)
				return err
			},
		} {
			t.Run(mode.String()+"/"+name, func(t *testing.T) {
				th := setupRequiredHooks(t)
				hanging := th.install(mode, "com.example.check", "")
				// A second broken plugin must not keep the first one enabled.
				down := th.install(mode, "com.example.other", "")
				th.start(hanging)
				hanging.set(hang)
				th.fail(down)
				requireAppError(t, configUnavailable, th.save())

				requireAppError(t, "", turnOff(th, hanging.id))
				require.False(t, th.App.ch.GetPluginRuntime().V2().IsActive(hanging.id))
				if name == "disable" {
					require.False(t, th.App.Config().PluginSettings.PluginStates[hanging.id].Enable)
					requireAppError(t, configUnavailable, th.save())
					requireAppError(t, "", th.App.DisablePlugin(down.id))
				}
				requireAppError(t, "", th.save())
				requireAppError(t, "", th.login())
			})
		}
	}
}

func TestAdminCanRemoveAPluginWhoseSettingsHookFails(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode3LocalUDS, "com.example.check", "")
	th.start(p)
	p.set(hang)
	requireAppError(t, "", th.App.ch.RemovePlugin(p.id))
	require.NoDirExists(t, filepath.Join(th.pluginDir, p.id))
	requireAppError(t, "", th.save())
}

func TestSettingsHookStillRejectsDisablingAnotherPlugin(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode4RemoteV2, "com.example.check", "")
	other := th.install(PluginMode4RemoteV2, "com.example.other", "")
	th.start(p)
	th.start(other)
	p.set(reject)
	require.NotNil(t, th.App.DisablePlugin(other.id))
	requireAppError(t, "", th.App.DisablePlugin(p.id))
}

func TestEnablePluginAsksTheSettingsHooksFirst(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode4RemoteV2, "com.example.check", "")
	target := th.install(PluginMode3LocalUDS, "com.example.target", "")
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.PluginSettings.PluginStates[target.id].Enable = false })
	th.start(p)

	p.set(hang)
	requireAppError(t, configUnavailable, th.App.EnablePlugin(target.id))
	require.False(t, th.App.Config().PluginSettings.PluginStates[target.id].Enable)

	// The plugin that is being enabled does not block its own start.
	p.set(accept)
	requireAppError(t, "", th.App.EnablePlugin(target.id))
	require.True(t, th.App.Config().PluginSettings.PluginStates[target.id].Enable)
}

func TestAPluginThatStartsCanSaveItsSettings(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode4RemoteV2, "com.example.check", "")
	th.fail(p)
	api := th.App.NewPluginAPI(th.Context, p.manifest)
	requireAppError(t, "", api.SavePluginConfig(map[string]any{"started": true}))

	other := th.App.NewPluginAPI(th.Context, &model.Manifest{Id: "com.example.other"})
	requireAppError(t, configUnavailable, other.SavePluginConfig(map[string]any{"started": true}))
}

func TestSettingsHookIsAskedOncePerCluster(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode4RemoteV2, "com.example.check", "")
	th.start(p)
	p.set(reject)
	// A peer applies what another server already checked and saved.
	_, _, err := th.App.SaveConfig(th.App.Config().Clone(), false)
	requireAppError(t, "", err)
	require.Zero(t, p.calls.Load())
}

func TestRequiredHooksWithPluginV2Off(t *testing.T) {
	th := setupRequiredHooks(t)
	th.fail(th.install(PluginMode4RemoteV2, "com.example.check", ""))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.PluginSettings.EnablePluginV2 = false })
	requireAppError(t, "", th.login())
	requireAppError(t, "", th.save())
}

const testSettingValue = "a-setting-value"

// starting makes Core count the plugin as starting, for the first time at firstStart.
func (th *requiredHooksTest) starting(p *checkingPlugin, firstStart time.Time) {
	th.fail(p)
	rt := th.App.ch.GetPluginRuntime().V2()
	rt.SetHookTimeoutOverride(p.id, 300*time.Millisecond)
	rt.pluginLock(p.id).start.Store(&pluginStart{cancel: func() {}, firstStart: firstStart})
}

func (th *requiredHooksTest) saveOwn(p *checkingPlugin) *model.AppError {
	return th.App.NewPluginAPI(th.Context, p.manifest).SavePluginConfig(map[string]any{"token": testSettingValue})
}

func TestSaveByAStartingPluginWithoutAnotherStartingPlugin(t *testing.T) {
	th := setupRequiredHooks(t)
	saver := th.install(PluginMode4RemoteV2, "com.example.saver", "")
	other := th.install(PluginMode4RemoteV2, "com.example.other", "")
	th.starting(saver, time.Now())
	th.starting(other, time.Now())

	begin := time.Now()
	requireAppError(t, "", th.saveOwn(saver))
	require.GreaterOrEqual(t, time.Since(begin), 5*time.Second)

	require.NoError(t, th.TestLogger.Flush())
	var warnings []string
	for line := range strings.Lines(th.LogBuffer.String()) {
		if strings.Contains(line, "both are still starting") {
			warnings = append(warnings, line)
		}
	}
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], `"level":"warn"`)
	require.Contains(t, warnings[0], `"saving_plugin_id":"com.example.saver"`)
	require.Contains(t, warnings[0], `"skipped_plugin_id":"com.example.other"`)
	require.NotContains(t, warnings[0], testSettingValue)

	// A plugin that is ready in time is asked.
	th.starting(saver, time.Now())
	th.starting(other, time.Now())
	other.set(reject)
	saved := make(chan *model.AppError, 1)
	go func() { saved <- th.saveOwn(saver) }()
	time.Sleep(100 * time.Millisecond)
	th.start(other)
	requireAppError(t, configRejected, <-saved)
}

func TestSavesThatNeedAPluginThatIsNotReady(t *testing.T) {
	recent := func() time.Time { return time.Now() }
	longAgo := func() time.Time { return time.Now().Add(-firstStartLimit) }
	bySaver := (*requiredHooksTest).saveOwn

	for name, tc := range map[string]struct {
		saver func(th *requiredHooksTest, p *checkingPlugin)
		other func(th *requiredHooksTest, p *checkingPlugin)
		save  func(th *requiredHooksTest, saver *checkingPlugin) *model.AppError
	}{
		"an admin saves": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.start(p) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			save:  func(th *requiredHooksTest, _ *checkingPlugin) *model.AppError { return th.save() },
		},
		"an admin enables a starting plugin": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			save: func(th *requiredHooksTest, saver *checkingPlugin) *model.AppError {
				return th.App.EnablePlugin(saver.id)
			},
		},
		"a running plugin saves": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.start(p) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			save:  bySaver,
		},
		"the other plugin failed to start": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.fail(p) },
			save:  bySaver,
		},
		"the other plugin crashed": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) {
				th.start(p)
				p.breakIt()
			},
			save: bySaver,
		},
		"the other plugin does not answer": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) {
				th.start(p)
				p.set(hang)
			},
			save: bySaver,
		},
		"the other plugin keeps restarting": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, longAgo()) },
			save:  bySaver,
		},
		"the saving plugin keeps restarting": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, longAgo()) },
			other: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			save:  bySaver,
		},
		"the server never tried to start the other plugin": {
			saver: func(th *requiredHooksTest, p *checkingPlugin) { th.starting(p, recent()) },
			other: func(*requiredHooksTest, *checkingPlugin) {},
			save:  bySaver,
		},
	} {
		t.Run(name, func(t *testing.T) {
			th := setupRequiredHooks(t)
			saver := th.install(PluginMode4RemoteV2, "com.example.saver", "")
			other := th.install(PluginMode4RemoteV2, "com.example.other", "")
			tc.saver(th, saver)
			tc.other(th, other)
			requireAppError(t, configUnavailable, tc.save(th, saver))
			require.Empty(t, th.App.Config().PluginSettings.Plugins[saver.id])
		})
	}
}

func TestRestartsDoNotExtendTheFirstStart(t *testing.T) {
	th := setupRequiredHooks(t)
	p := th.install(PluginMode3LocalUDS, "com.example.check", "") // its executable is missing
	rt := th.App.ch.GetPluginRuntime().V2()
	lock := rt.pluginLock(p.id)
	start := func() {
		_, _, err := rt.Activate(p.id)
		require.Error(t, err)
	}

	start()
	first := lock.firstStart
	require.False(t, first.IsZero())
	start()
	require.Equal(t, first, lock.firstStart)

	rt.Deactivate(p.id)
	start()
	require.True(t, lock.firstStart.After(first))
}

func TestBreakGlassForAPluginWhoseSettingsHookFails(t *testing.T) {
	for _, mode := range []PluginMode{PluginMode2RemoteRunner, PluginMode3LocalUDS, PluginMode4RemoteV2} {
		t.Run(mode.String(), func(t *testing.T) {
			th := setupRequiredHooks(t)
			p := th.install(mode, "com.example.check", "")
			th.start(p)
			p.set(hang)
			requireAppError(t, loginUnavailable, th.login())

			resp, err := th.App.SuspendPluginFiltersLocal(p.id)
			require.NoError(t, err)
			require.Equal(t, 2, resp.SuspendedFilters)
			calls := p.calls.Load()
			requireAppError(t, "", th.login())
			requireAppError(t, "", th.save())
			require.Equal(t, calls, p.calls.Load())

			// A restart of the plugin does not end the suspension; an admin who enables it does.
			th.fail(p)
			requireAppError(t, "", th.login())
			requireAppError(t, "", th.App.EnablePlugin(p.id))
			requireAppError(t, loginUnavailable, th.login())
			requireAppError(t, configUnavailable, th.save())

			require.NoError(t, th.App.BreakGlassDisablePlugin(p.id))
			require.False(t, th.App.Config().PluginSettings.PluginStates[p.id].Enable)
			requireAppError(t, "", th.login())
			requireAppError(t, "", th.save())
		})
	}
}
