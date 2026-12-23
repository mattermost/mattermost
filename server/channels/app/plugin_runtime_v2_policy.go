// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

var (
	errPluginsOff       = errors.New("plugins are turned off (PluginSettings.Enable)")
	errPluginV2Off      = errors.New("Plugin v2 is turned off (PluginSettings.EnablePluginV2)")
	errPluginV2Mode3Off = errors.New("running Plugin v2 plugins on the Mattermost server is turned off (PluginSettings.EnablePluginV2Mode3)")
	errPluginStartEnded = errors.New("the plugin was stopped while it started")
)

// pluginLock serializes starting and stopping a plugin, so that it never has two processes.
type pluginLock struct {
	sync.Mutex
	start atomic.Pointer[pluginStart] // set while a start is in progress

	// firstStart is when Core first tried to start the plugin since it was turned on. Restarts do
	// not change it.
	firstStart time.Time
}

type pluginStart struct {
	bundlePath string
	version    string
	mode       PluginMode
	cancel     context.CancelFunc
	firstStart time.Time
}

// firstStartLimit is how long a plugin may count as starting for the exception in
// beginSaveByPlugin, so that a plugin that keeps restarting does not count forever.
const firstStartLimit = 2 * time.Minute

func (s *pluginStart) isFirst() bool {
	return s != nil && time.Since(s.firstStart) < firstStartLimit
}

func (s *pluginStart) sameAs(bundle *model.BundleInfo, mode PluginMode) bool {
	return s.bundlePath == bundle.Path && s.version == bundle.Manifest.Version && s.mode == mode
}

func (r *V2PluginRuntime) pluginLock(pluginID string) *pluginLock {
	l, _ := r.locks.LoadOrStore(pluginID, &pluginLock{})
	return l.(*pluginLock)
}

// lockPlugin ends a start that is in progress and takes the lock. Waiting for the start instead
// would be a deadlock when the start waits for what the caller does.
func (r *V2PluginRuntime) lockPlugin(pluginID string) (unlock func()) {
	l := r.pluginLock(pluginID)
	if start := l.start.Load(); start != nil {
		start.cancel()
	}
	l.Lock()
	return l.Unlock
}

// checkAllowed reports why a plugin may not run, or nil. It reads the settings and the approval
// fresh every time.
func (r *V2PluginRuntime) checkAllowed(manifest *model.Manifest, mode PluginMode) error {
	if r.ch == nil || r.ch.srv == nil {
		return nil
	}
	cfg := r.ch.cfgSvc.Config()
	switch {
	case !model.SafeDereference(cfg.PluginSettings.Enable):
		return errPluginsOff
	case !pluginV2Enabled(cfg):
		return errPluginV2Off
	case mode == PluginMode3LocalUDS && !model.SafeDereference(cfg.PluginSettings.EnablePluginV2Mode3):
		return errPluginV2Mode3Off
	}

	if manifest.MinServerVersion != "" {
		if met, err := manifest.MeetMinServerVersion(model.CurrentVersion); err != nil {
			return err
		} else if !met {
			return fmt.Errorf("plugin requires Mattermost %s", manifest.MinServerVersion)
		}
	}

	mp := r.enforcedPermissions(manifest, mode)
	if err := sdkcontract.CheckDatabaseAccess(mp.DatabaseAccess); err != nil {
		return err
	}

	for _, hook := range manifest.Hooks {
		if !hasHookScope(mp, mode, hook) {
			return fmt.Errorf("the hook %s needs the scope %s", hook, contract.HookScope(hook))
		}
	}

	if err := model.ValidateHookFailPolicies(mp.HookFailPolicies, mp.StaticHooks); err != nil {
		return err
	}
	if err := model.ValidateEgressHosts(mp.EgressHosts); err != nil {
		return err
	}

	eval := r.ch.srv.PluginV2ConsentEvaluator()
	if eval == nil {
		return errors.New("plugin approvals are not available")
	}
	if dec := eval.Evaluate(contract.SurfaceConfig, mp); !dec.Allowed {
		return fmt.Errorf("plugin is not approved to run: %s", dec.Reason)
	}
	return nil
}

// enforcedPermissions returns the permissions the gateway enforces for a plugin.
func (r *V2PluginRuntime) enforcedPermissions(manifest *model.Manifest, mode PluginMode) contract.ManifestPermissions {
	if mode == PluginMode2RemoteRunner {
		return manifestPermissionsFromRegistryEntry(r.ch.pluginV2RegistryEntry(manifest.Id))
	}
	if r.ch != nil && r.ch.srv != nil {
		if gw := r.ch.srv.PluginV2ScopedGateway(); gw != nil {
			if grant, ok := gw.GetGrant(manifest.Id); ok {
				return grant.Manifest
			}
		}
	}
	return ManifestPermissionsFromModel(manifest)
}

// hasHookScope reports whether a plugin may receive what Core passes to hook. A v1 plugin has no
// scopes; the administrator approved it for everything.
func hasHookScope(mp contract.ManifestPermissions, mode PluginMode, hook string) bool {
	scope := contract.HookScope(hook)
	return scope == "" || mode == PluginMode2RemoteRunner || slices.Contains(mp.Scopes, scope)
}

// mayCall reports whether Core may call a hook of a running plugin. It reads the scopes fresh, so
// a scope that is taken away applies at once.
func (r *V2PluginRuntime) mayCall(mp *managedV2Plugin, hook string) bool {
	return mp.implemented[hook] && r.checkHookScope(mp, hook) == nil
}

func (r *V2PluginRuntime) checkHookScope(mp *managedV2Plugin, hook string) error {
	scope := contract.HookScope(hook)
	if scope == "" || mp.mode == PluginMode2RemoteRunner || hasHookScope(r.enforcedPermissions(mp.manifest, mp.mode), mp.mode, hook) {
		return nil
	}
	return fmt.Errorf("plugin %q needs the scope %s for %s", mp.pluginID, scope, hook)
}

// StopDisallowed stops every running plugin, or only pluginID if it is set, that the settings or
// its approval no longer allow. It returns the manifests of the plugins it stopped.
func (r *V2PluginRuntime) StopDisallowed(pluginID string) []*model.Manifest {
	var stopped []*model.Manifest
	for _, mp := range r.snapshotActiveSorted() {
		if pluginID != "" && mp.pluginID != pluginID {
			continue
		}
		if r.stopIfDisallowed(mp) {
			stopped = append(stopped, mp.manifest)
		}
	}
	return stopped
}

func (r *V2PluginRuntime) stopIfDisallowed(mp *managedV2Plugin) bool {
	// Taking the lock ends a start that is about to finish, so an allowed plugin is left alone.
	if r.checkAllowed(mp.manifest, mp.mode) == nil {
		return false
	}
	defer r.lockPlugin(mp.pluginID)()
	if current, err := r.activePlugin(mp.pluginID); err != nil || current != mp {
		return false
	}
	reason := r.checkAllowed(mp.manifest, mp.mode)
	if reason == nil {
		return false
	}
	r.deactivateLocked(mp.pluginID)
	r.setFailed(mp.bundle, mp.mode, reason)
	r.log().Warn("Stopped a plugin that is no longer allowed to run", mlog.String("plugin_id", mp.pluginID), mlog.Err(reason))
	return true
}

func (r *V2PluginRuntime) setFailed(bundle *model.BundleInfo, mode PluginMode, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plugins[bundle.Manifest.Id] = &managedV2Plugin{
		pluginID:  bundle.Manifest.Id,
		mode:      mode,
		bundle:    bundle,
		manifest:  bundle.Manifest,
		state:     model.PluginStateFailedToStart,
		lastError: err.Error(),
	}
}

// Remove disconnects pluginID and forgets it, so it no longer appears in the statuses.
func (r *V2PluginRuntime) Remove(pluginID string) {
	defer r.lockPlugin(pluginID)()
	r.pluginLock(pluginID).firstStart = time.Time{}
	r.stopLocked(pluginID, r.stopLimit(), false)
	r.mu.Lock()
	delete(r.plugins, pluginID)
	r.mu.Unlock()
}

// stopDisallowedV2Plugins applies a changed setting or approval on this node. An empty pluginID
// checks every plugin.
func (ch *Channels) stopDisallowedV2Plugins(pluginID string) {
	rt := ch.GetPluginRuntime()
	if rt == nil {
		return
	}
	turnedOff := pluginID == "" && !pluginV2Enabled(ch.cfgSvc.Config())
	if turnedOff && ch.srv.PluginV2Registry() != nil {
		// Mode 1 may start only after the pods have stopped.
		rt.leaveAllRunners()
	}
	stopped := rt.V2().StopDisallowed(pluginID)
	ids := make([]string, 0, len(stopped))
	for _, manifest := range stopped {
		ids = append(ids, manifest.Id)
		if manifest.HasClient() {
			message := model.NewWebSocketEvent(model.WebsocketEventPluginDisabled, "", "", "", nil, "")
			message.Add("manifest", manifest.ClientManifest())
			ch.srv.platform.Publish(message)
		}
	}
	if len(ids) > 0 {
		ch.revokeScopedSessionsForPlugins(ids)
		ch.notifyPluginStatusesChanged()
	}
	// Remote plugins call the gateway on their own, so stopping dispatch to them is not enough.
	if turnedOff {
		ch.srv.stopPluginV2Gateway()
	}
}

func withoutPlugins(list []*managedV2Plugin, exclude []string) []*managedV2Plugin {
	if len(exclude) == 0 {
		return list
	}
	return slices.DeleteFunc(list, func(mp *managedV2Plugin) bool { return slices.Contains(exclude, mp.pluginID) })
}
