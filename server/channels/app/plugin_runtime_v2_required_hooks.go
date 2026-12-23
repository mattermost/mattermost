// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	saml2 "github.com/mattermost/gosaml2"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// OnSAMLLogin and ConfigurationWillBeSaved block the login or the save when a v2 plugin that should
// check it does not answer, also when the plugin is not running. See model.HookFailsClosed.
const (
	hookOnSAMLLogin              = "OnSAMLLogin"
	hookConfigurationWillBeSaved = "ConfigurationWillBeSaved"
)

// hookCallError is returned by those two hooks when the plugin did not answer, as opposed to the
// plugin rejecting the login or the save.
type hookCallError struct {
	err           error
	stillStarting bool // see firstStartLimit
}

func (e *hookCallError) Error() string { return e.err.Error() }
func (e *hookCallError) Unwrap() error { return e.err }

// RunV2OnSAMLLogin asks the v2 plugins about a SAML login.
func (ch *Channels) RunV2OnSAMLLogin(c *plugin.Context, user *model.User, assertion *saml2.AssertionInfo) error {
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return nil
	}
	r := rt.V2()
	for _, mp := range r.pluginsWithRequiredHook(hookOnSAMLLogin) {
		running, err := r.waitUntilRunning(mp, r.effectiveTimeout(mp, hookPolicyFor(hookOnSAMLLogin).Timeout))
		if err == nil {
			err = running.hooks.OnSAMLLogin(c, user, assertion)
		}
		if err == nil {
			continue
		}
		if _, failed := errors.AsType[*hookCallError](err); !failed {
			return model.NewAppError("completeSaml", "api.user.authorize_oauth_user.saml_hook_error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
		}
		if r.failureBlocks(mp, hookOnSAMLLogin, err) {
			return model.NewAppError("completeSaml", "api.user.authorize_oauth_user.saml_plugin_unavailable.app_error", nil, "", http.StatusServiceUnavailable).Wrap(err)
		}
	}
	return nil
}

// RunV2ConfigurationWillBeSaved asks the v2 plugins about new settings and returns the settings to
// save. It does not ask plugins that the new settings turn off, so that they can always be turned off.
// See beginSaveByPlugin for the one case in which a save goes ahead without a plugin's answer.
func (ch *Channels) RunV2ConfigurationWillBeSaved(newCfg *model.Config, opts platform.SaveConfigOptions) (*model.Config, error) {
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return newCfg, nil
	}
	r := rt.V2()
	for _, mp := range r.pluginsWithRequiredHook(hookConfigurationWillBeSaved) {
		if !r.privilegedTurnedOn(newCfg, mp) || (mp.pluginID == opts.PluginID && !r.IsActive(mp.pluginID)) {
			continue
		}
		var cfg *model.Config
		wait := r.effectiveTimeout(mp, hookPolicyFor(hookConfigurationWillBeSaved).Timeout)
		if !opts.StartDeadline.IsZero() {
			wait = time.Until(opts.StartDeadline)
		}
		running, err := r.waitUntilRunning(mp, wait)
		if err == nil {
			cfg, err = running.hooks.ConfigurationWillBeSaved(newCfg)
		}
		if err == nil {
			if cfg != nil {
				newCfg = cfg
			}
			continue
		}
		callErr, failed := errors.AsType[*hookCallError](err)
		if !failed {
			return nil, err
		}
		if callErr.stillStarting && !opts.StartDeadline.IsZero() && r.pluginLock(opts.PluginID).start.Load().isFirst() {
			r.log().Warn("Saved the settings of a starting plugin without asking a plugin that checks them, because both are still starting",
				mlog.String("saving_plugin_id", opts.PluginID), mlog.String("skipped_plugin_id", mp.pluginID))
			continue
		}
		if opts.IgnoreFailingPlugins {
			r.logHookFailed(mp.pluginID, hookConfigurationWillBeSaved, err)
			continue
		}
		if r.failureBlocks(mp, hookConfigurationWillBeSaved, err) {
			return nil, model.NewAppError("saveConfig", "app.save_config.plugin_unavailable.app_error",
				map[string]any{"Plugin": mp.pluginID}, "", http.StatusServiceUnavailable).Wrap(err)
		}
	}
	return newCfg, nil
}

// beginSaveByPlugin prepares a save of the settings by a plugin. The caller builds the settings after
// it, and calls done when they are saved.
//
// Two plugins that check settings and save theirs while they start would wait for each other until
// both fail. So if the plugin is starting, this waits for the others first, and the save may then go
// ahead without those that are still starting.
func (ch *Channels) beginSaveByPlugin(pluginID string) (opts platform.SaveConfigOptions, done func()) {
	opts, done = platform.SaveConfigOptions{PluginID: pluginID}, func() {}
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return opts, done
	}
	r := rt.V2()
	if !r.pluginLock(pluginID).start.Load().isFirst() {
		return opts, done
	}
	opts.StartDeadline = time.Now().Add(hookPolicyFor(hookConfigurationWillBeSaved).Timeout)
	for _, mp := range r.pluginsWithRequiredHook(hookConfigurationWillBeSaved) {
		if mp.pluginID != pluginID {
			_, _ = r.waitUntilRunning(mp, time.Until(opts.StartDeadline))
		}
	}
	// Plugins that waited for each other continue at the same moment. One after another, none
	// overwrites what another just saved.
	select {
	case r.startingSaves <- struct{}{}:
		return opts, func() { <-r.startingSaves }
	case <-time.After(startingSavesLimit):
		return opts, done
	}
}

// startingSavesLimit is short because saving can start another plugin that also saves.
const startingSavesLimit = time.Second

// pluginsWithRequiredHook returns, in plugin ID order, the running plugins with the hook and those
// that should be running.
func (r *V2PluginRuntime) pluginsWithRequiredHook(hook string) []*managedV2Plugin {
	r.mu.RLock()
	found := make(map[string]*managedV2Plugin, len(r.plugins))
	isRunning := make(map[string]bool, len(r.plugins))
	for id, mp := range r.plugins {
		found[id] = mp
		isRunning[id] = mp.state == model.PluginStateRunning
	}
	r.mu.RUnlock()
	if r.ch != nil && r.ch.srv != nil && pluginV2Enabled(r.ch.cfgSvc.Config()) {
		for _, mp := range r.pluginsNeverStarted(found) {
			found[mp.pluginID] = mp
		}
	}

	var out []*managedV2Plugin
	for _, mp := range found {
		if r.isSuspended(mp.pluginID, hook) {
			continue
		}
		if isRunning[mp.pluginID] {
			if mp.implemented[hook] {
				out = append(out, mp)
			}
		} else if r.declaresHook(mp, hook) && r.shouldRun(mp) {
			out = append(out, mp)
		}
	}
	slices.SortFunc(out, func(a, b *managedV2Plugin) int { return strings.Compare(a.pluginID, b.pluginID) })
	return out
}

// isSuspended reports whether an admin suspended the hook with break-glass.
func (r *V2PluginRuntime) isSuspended(pluginID, hook string) bool {
	fs := r.filterStore()
	if fs == nil {
		return false
	}
	entry, ok := fs.Entry(pluginID, hook)
	return ok && entry.Suspended
}

// closedRequiredHooks returns the login and settings hooks of a plugin that fail closed.
func (r *V2PluginRuntime) closedRequiredHooks(pluginID string) []string {
	var hooks []string
	for _, hook := range []string{hookOnSAMLLogin, hookConfigurationWillBeSaved} {
		for _, mp := range r.pluginsWithRequiredHook(hook) {
			if mp.pluginID == pluginID && !slices.Contains(r.enforcedPermissions(mp.manifest, mp.mode).FailOpenHooks(), hook) {
				hooks = append(hooks, hook)
			}
		}
	}
	return hooks
}

// pluginsNeverStarted returns the installed and remote v2 plugins that are not in known, which has
// every plugin that Core tried to start.
func (r *V2PluginRuntime) pluginsNeverStarted(known map[string]*managedV2Plugin) []*managedV2Plugin {
	var bundles []*model.BundleInfo
	if r.env != nil {
		installed, err := r.env.Available()
		if err != nil {
			r.log().Error("Could not list the installed plugins to find those with a login or settings hook", mlog.Err(err))
		}
		bundles = installed
	}
	hasBundle := make(map[string]bool, len(bundles))
	for _, b := range bundles {
		if b.Manifest != nil {
			hasBundle[b.Manifest.Id] = true
		}
	}
	if reg := r.ch.srv.PluginV2Registry(); reg != nil {
		for _, entry := range reg.List() {
			if entry.Placement == registry.PlacementRemote && !hasBundle[entry.PluginID] {
				bundles = append(bundles, &model.BundleInfo{Path: remoteBundlePrefix + entry.PluginID, Manifest: remoteRegistryManifest(entry.PluginID, entry)})
			}
		}
	}

	var out []*managedV2Plugin
	for _, b := range bundles {
		if b.Manifest == nil || known[b.Manifest.Id] != nil {
			continue
		}
		mode := r.effectiveMode(b.Manifest, r.ch.pluginV2RegistryEntry(b.Manifest.Id), !isRemoteBundle(b))
		if mode == PluginMode1InProcessV1 {
			continue
		}
		out = append(out, &managedV2Plugin{pluginID: b.Manifest.Id, mode: mode, bundle: b, manifest: b.Manifest, state: model.PluginStateNotRunning})
	}
	return out
}

// declaresHook reports whether a plugin that is not running has the hook. A v1 plugin has no list of
// its hooks in its manifest, so they come from its runner or the registry.
func (r *V2PluginRuntime) declaresHook(mp *managedV2Plugin, hook string) bool {
	if mp.mode != PluginMode2RemoteRunner {
		return slices.Contains(mp.manifest.Hooks, hook)
	}
	if rec := r.runners.lastRecord(mp.pluginID); rec != nil && slices.Contains(rec.Hooks, hook) {
		return true
	}
	entry := r.ch.pluginV2RegistryEntry(mp.pluginID)
	return entry != nil && slices.Contains(entry.Hooks, hook)
}

// privilegedTurnedOn is turnedOn for a plugin with a required hook, which makes it Privileged.
func (r *V2PluginRuntime) privilegedTurnedOn(cfg *model.Config, mp *managedV2Plugin) bool {
	allowed := cfg.PluginSettings.AllowPrivilegedPlugins
	return (allowed == nil || *allowed) && r.turnedOn(cfg, mp)
}

// shouldRun reports whether a plugin is turned on and approved. If its approval cannot be read, it
// counts as approved.
func (r *V2PluginRuntime) shouldRun(mp *managedV2Plugin) bool {
	if r.ch == nil || r.ch.srv == nil {
		return true
	}
	cfg := r.ch.cfgSvc.Config()
	if !pluginV2Enabled(cfg) || !r.privilegedTurnedOn(cfg, mp) {
		return false
	}
	if err := r.ch.srv.ensurePluginV2Services(); err != nil {
		return true
	}
	// Without a grant, a plugin that never started would look unapproved.
	if gw := r.ch.srv.PluginV2ScopedGateway(); gw != nil {
		if _, ok := gw.GetGrant(mp.pluginID); !ok {
			r.ch.srv.syncPluginV2Grant(mp.bundle)
		}
	}
	eval := r.ch.srv.PluginV2ConsentEvaluator()
	if eval == nil {
		return true
	}
	dec := eval.Evaluate(contract.SurfaceConfig, r.enforcedPermissions(mp.manifest, mp.mode))
	return dec.Allowed || dec.Reason == contract.ReasonApprovalsUnavailable
}

// waitUntilRunning returns the running plugin. It waits for a plugin that is starting, or that the
// server has not tried to start yet.
func (r *V2PluginRuntime) waitUntilRunning(mp *managedV2Plugin, limit time.Duration) (*managedV2Plugin, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	for {
		// Read before activePlugin, so that a start that ends in between is not missed.
		start := r.pluginLock(mp.pluginID).start.Load()
		if running, err := r.activePlugin(mp.pluginID); err == nil {
			return running, nil
		}
		waiting := start != nil || !r.HasPlugin(mp.pluginID)
		if !waiting || ctx.Err() != nil {
			return nil, &hookCallError{err: r.notRunningError(mp.pluginID), stillStarting: start.isFirst()}
		}
		select {
		case <-ctx.Done():
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (r *V2PluginRuntime) notRunningError(pluginID string) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if mp := r.plugins[pluginID]; mp != nil && mp.lastError != "" {
		return fmt.Errorf("plugin %q is not running: %s", pluginID, mp.lastError)
	}
	return fmt.Errorf("plugin %q is not running", pluginID)
}

// failureBlocks applies the approved fail policy to a hook that failed, and logs it.
func (r *V2PluginRuntime) failureBlocks(mp *managedV2Plugin, hook string, err error) bool {
	// The plugin may have been turned off or lost its approval meanwhile.
	if !r.shouldRun(mp) || slices.Contains(r.enforcedPermissions(mp.manifest, mp.mode).FailOpenHooks(), hook) {
		r.logHookFailed(mp.pluginID, hook, err)
		return false
	}
	r.log().Error("Blocked a login or a settings change because the plugin that checks it did not answer",
		mlog.String("plugin_id", mp.pluginID), mlog.String("hook", hook), mlog.Err(err))
	return true
}
