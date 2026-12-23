// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

// A v1 plugin keeps running in Mode 1 until its pod is ready for it. The runner then asks Core
// whether it may activate the plugin. Core stops the plugin on every server, says yes, and every
// server connects to the pod. If the plugin does not start there, Mode 1 starts again.
//
// A record in the database holds how far a plugin is. Without one it runs in Mode 1.

const (
	runnerRecords  = "core:runner"
	runnerCommands = "core:runner-commands"

	nativeCommands        = "core:native-commands"
	nativeCommandVersions = "core:native-command-versions"

	clusterEventPluginV2RunnerChanged = model.ClusterEvent("plugin_v2_runner_changed")

	// runnerSwitchLimit is how long Mode 1 may take to stop, and how long the plugin may then take
	// to start in the pod.
	runnerSwitchLimit = 3 * time.Minute
	// runnerStopReserve is the part of it in which a runner that did not make it stops the plugin.
	runnerStopReserve = 30 * time.Second
	// runnerGrantDelay is longer than a server needs from reading the record to showing the plugin
	// as starting.
	runnerGrantDelay = time.Second

	// runnerLeaveLimit is how long a pod may take to deactivate the plugin before another pod starts it.
	runnerLeaveLimit = 30 * time.Second

	runnerSyncInterval = 5 * time.Second
	runnerStoreLimit   = 10 * time.Second
)

type runnerState string

const (
	runnerSwitching runnerState = "switching" // Mode 1 stops, then the pod starts the plugin
	runnerRemote    runnerState = "remote"    // the plugin runs in the pod, or nowhere
	runnerFailed    runnerState = "failed"    // Mode 1, and this version is not tried again
)

type runnerRecord struct {
	State   runnerState `json:"state"`
	Version string      `json:"version"`
	Hooks   []string    `json:"hooks,omitempty"`
	Since   time.Time   `json:"since"`
	Granted bool        `json:"granted,omitempty"`
	Host    string      `json:"host,omitempty"`
	Run     string      `json:"run,omitempty"`
	Error   string      `json:"error,omitempty"`

	// For a plugin with one replica: the run that was allowed to start last, and when the active run
	// was allowed to deactivate the plugin.
	Starting string    `json:"starting,omitempty"`
	Leaving  time.Time `json:"leaving,omitzero"`
}

func (rec *runnerRecord) leftMode1() bool {
	return rec != nil && rec.State != runnerFailed
}

func (rec *runnerRecord) expired() bool {
	return rec.State == runnerSwitching && time.Since(rec.Since) > runnerSwitchLimit
}

// sameConnection reports whether a server that connected with other can stay connected.
func (rec *runnerRecord) sameConnection(other *runnerRecord) bool {
	return other != nil && rec.Version == other.Version && slices.Equal(rec.Hooks, other.Hooks)
}

// runnerPlugin is what this server knows about a plugin with a record.
type runnerPlugin struct {
	mu        sync.Mutex
	busy      bool // one call at a time applies the record
	again     bool // and applies it again if something changed meanwhile
	bundle    *model.BundleInfo
	record    *runnerRecord // as last read
	connected *runnerRecord // as of the last connection to the pod
	stopped   bool          // Mode 1 was stopped for a switch
	lastError string

	commandsMu sync.Mutex
}

type runnerSwitch struct {
	ch      *Channels
	plugins sync.Map // plugin ID -> *runnerPlugin
}

func (s *runnerSwitch) plugin(pluginID string) *runnerPlugin {
	p, _ := s.plugins.LoadOrStore(pluginID, &runnerPlugin{})
	return p.(*runnerPlugin)
}

// lastRecord returns the record without reading the database.
func (s *runnerSwitch) lastRecord(pluginID string) *runnerRecord {
	p := s.plugin(pluginID)
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.record
}

func (s *runnerSwitch) kv() (contract.DurableKVService, error) {
	if err := s.ch.srv.ensurePluginV2Services(); err != nil {
		return nil, err
	}
	s.ch.srv.pluginV2Mu.Lock()
	defer s.ch.srv.pluginV2Mu.Unlock()
	return s.ch.srv.pluginV2KV, nil
}

// read returns nil if there is no record. raw is for write.
func (s *runnerSwitch) read(pluginID string) (rec *runnerRecord, raw []byte, err error) {
	kv, err := s.kv()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	raw, found, err := kv.Get(ctx, runnerRecords, pluginID)
	if err != nil {
		return nil, nil, fmt.Errorf("read where the plugin runs: %w", err)
	}
	if found {
		rec = &runnerRecord{}
		if err = json.Unmarshal(raw, rec); err != nil {
			return nil, nil, err
		}
	}
	p := s.plugin(pluginID)
	p.mu.Lock()
	p.record = rec
	p.mu.Unlock()
	return rec, raw, nil
}

var errRunnerRecordChanged = errors.New("another server changed the record at the same time")

// write replaces the record that read returned as raw, and tells every server.
func (s *runnerSwitch) write(pluginID string, raw []byte, rec *runnerRecord) error {
	kv, err := s.kv()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	var next []byte
	if rec != nil {
		if next, err = json.Marshal(rec); err != nil {
			return err
		}
	}
	ok, err := kv.CompareAndSet(ctx, runnerRecords, pluginID, raw != nil, raw, rec == nil, next, 0)
	if err != nil {
		return err
	}
	if !ok {
		return errRunnerRecordChanged
	}
	s.changed(pluginID)
	return nil
}

func (s *runnerSwitch) changed(pluginID string) {
	s.ch.srv.Go(func() { s.ch.runnerChanged(pluginID) })
	if cluster := s.ch.srv.platform.Cluster(); cluster != nil {
		cluster.SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventPluginV2RunnerChanged,
			SendType: model.ClusterSendReliable,
			Props:    map[string]string{"plugin_id": pluginID},
		})
	}
}

func (s *Server) clusterPluginV2RunnerChangedHandler(msg *model.ClusterMessage) {
	s.Go(func() { s.Channels().runnerChanged(msg.Props["plugin_id"]) })
}

func (ch *Channels) runnerChanged(pluginID string) {
	rt := ch.GetPluginRuntime()
	entry := ch.pluginV2RegistryEntry(pluginID)
	if rt == nil || entry == nil {
		return
	}
	rt.syncRemote(entry, rt.installedBundle(pluginID))
	if rt.v2.isRemote(pluginID) {
		rt.loadRunnerCommands(pluginID)
	}
}

func (m *PluginRuntimeManager) installedBundle(pluginID string) *model.BundleInfo {
	return m.installedBundles()[pluginID]
}

func (m *PluginRuntimeManager) installedBundles() map[string]*model.BundleInfo {
	if m.v1.env == nil {
		return nil
	}
	bundles, err := m.v1.env.Available()
	if err != nil {
		m.v2.log().Error("Could not list the installed plugins", mlog.Err(err))
	}
	byID := make(map[string]*model.BundleInfo, len(bundles))
	for _, b := range bundles {
		if b.Manifest != nil {
			byID[b.Manifest.Id] = b
		}
	}
	return byID
}

func (r *V2PluginRuntime) isRemote(pluginID string) bool {
	mp, err := r.activePlugin(pluginID)
	return err == nil && mp.mode != PluginMode3LocalUDS
}

func bundleOrRemote(pluginID string, bundle *model.BundleInfo, entry *registry.PluginEntry) *model.BundleInfo {
	if bundle != nil {
		return bundle
	}
	return &model.BundleInfo{Path: remoteBundlePrefix + pluginID, Manifest: remoteRegistryManifest(pluginID, entry)}
}

func isRemoteBundle(bundle *model.BundleInfo) bool {
	return strings.HasPrefix(bundle.Path, remoteBundlePrefix)
}

// remotePluginTurnedOn reports whether a plugin with a remote registry entry should run. Only one
// without a bundle runs without being enabled.
func (m *PluginRuntimeManager) remotePluginTurnedOn(bundle *model.BundleInfo, mode PluginMode) bool {
	cfg := m.ch.cfgSvc.Config()
	mp := &managedV2Plugin{pluginID: bundle.Manifest.Id, manifest: bundle.Manifest, mode: mode}
	if !pluginV2Enabled(cfg) || !m.v2.turnedOn(cfg, mp) {
		return false
	}
	hasOverride, _ := m.ch.getPluginStateOverride(bundle.Manifest)
	return isRemoteBundle(bundle) || hasOverride || cfg.PluginSettings.PluginStates[bundle.Manifest.Id] != nil
}

// turnedOn reports whether cfg lets a plugin run, approval aside.
func (r *V2PluginRuntime) turnedOn(cfg *model.Config, mp *managedV2Plugin) bool {
	s := cfg.PluginSettings
	isOff := func(setting *bool) bool { return setting != nil && !*setting }
	if isOff(s.Enable) || isOff(s.EnablePluginV2) ||
		(mp.mode == PluginMode2RemoteRunner && isOff(s.AllowPrivilegedPlugins)) ||
		(mp.mode == PluginMode3LocalUDS && isOff(s.EnablePluginV2Mode3)) {
		return false
	}
	if hasOverride, enabled := r.ch.getPluginStateOverride(mp.manifest); hasOverride {
		return enabled
	}
	if state := s.PluginStates[mp.pluginID]; state != nil {
		return state.Enable
	}
	// SyncRemoteRegistryPlugins starts remote plugins without a state.
	return mp.mode != PluginMode3LocalUDS
}

// effectiveMode is ResolveMode, except that a v1 plugin that has not switched to its pod is in Mode 1.
func (r *V2PluginRuntime) effectiveMode(manifest *model.Manifest, entry *registry.PluginEntry, installed bool) PluginMode {
	mode := r.ch.pluginPlacement(manifest, entry)
	if mode == PluginMode2RemoteRunner && installed && !r.runners.lastRecord(entry.PluginID).leftMode1() {
		return PluginMode1InProcessV1
	}
	return mode
}

// follow makes this server run a plugin where its record says, or stop it if bundle is nil. A plugin
// that saves its settings while it starts ends up here again and must not wait for itself, so then
// the call that is in progress does the work.
func (m *PluginRuntimeManager) follow(pluginID string, bundle *model.BundleInfo) (manifest *model.Manifest, changed bool, err error) {
	p := m.v2.runners.plugin(pluginID)
	p.mu.Lock()
	p.bundle = bundle
	if p.busy {
		p.again = true
		p.mu.Unlock()
		if bundle == nil {
			m.v2.cancelStart(pluginID)
			return nil, false, nil
		}
		return bundle.Manifest, false, nil
	}
	p.busy = true
	for {
		bundle, p.again = p.bundle, false
		p.mu.Unlock()
		var changedNow bool
		if bundle == nil {
			changedNow, err = m.leaveRunner(pluginID)
			changedNow = m.v1.Deactivate(pluginID) || changedNow
		} else {
			var current *model.Manifest
			if current, changedNow, err = m.applyRunnerRecord(p, bundle); current != nil || err != nil {
				manifest = current
			}
		}
		changed = changed || changedNow
		p.mu.Lock()
		if !p.again {
			p.busy = false
			p.mu.Unlock()
			return manifest, changed, err
		}
	}
}

func (m *PluginRuntimeManager) applyRunnerRecord(p *runnerPlugin, bundle *model.BundleInfo) (*model.Manifest, bool, error) {
	pluginID := bundle.Manifest.Id
	// If it is not known where the plugin runs, starting it could give two active copies.
	rec, _, err := m.v2.runners.read(pluginID)
	if err != nil {
		return nil, false, err
	}
	mode := m.ResolveMode(pluginID, bundle.Manifest)
	if mode != PluginMode2RemoteRunner {
		if rec != nil {
			if _, err = m.leaveRunner(pluginID); err != nil {
				return nil, false, err
			}
		}
		return m.activateLocalBundle(bundle, mode)
	}

	switch {
	case rec != nil && rec.State == runnerSwitching:
		if m.v1.Deactivate(pluginID) {
			p.mu.Lock()
			p.stopped = true
			p.mu.Unlock()
		}
		return bundle.Manifest, false, nil

	case rec.leftMode1() || isRemoteBundle(bundle):
		m.v1.Deactivate(pluginID)
		p.mu.Lock()
		p.stopped = false
		reconnect := rec != nil && !rec.sameConnection(p.connected)
		p.mu.Unlock()
		if reconnect {
			m.v2.disconnect(pluginID)
		}
		manifest, activated, activateErr := m.v2.ActivateWithBundle(bundle, PluginMode2RemoteRunner)
		if activateErr != nil {
			return nil, false, activateErr
		}
		p.mu.Lock()
		p.connected = rec
		p.mu.Unlock()
		if activated {
			m.loadRunnerCommands(pluginID)
			m.ch.srv.Go(func() { m.v2.configurationChanged(pluginID) })
		}
		return manifest, activated, nil
	}

	if m.v2.HasPlugin(pluginID) {
		m.v2.Remove(pluginID)
	}
	manifest, activated, err := m.v1.Activate(pluginID)
	p.mu.Lock()
	p.stopped = false
	p.mu.Unlock()
	if err != nil {
		return nil, false, err
	}
	// A switch that began meanwhile did not see this copy.
	if rec, _, err = m.v2.runners.read(pluginID); err != nil || rec.leftMode1() {
		m.v1.Deactivate(pluginID)
		p.mu.Lock()
		p.stopped, p.again = true, err == nil
		p.mu.Unlock()
		return bundle.Manifest, false, err
	}
	return manifest, activated, nil
}

// leaveRunner deactivates the plugin in its pods and forgets that it ran there.
func (m *PluginRuntimeManager) leaveRunner(pluginID string) (wasActive bool, err error) {
	rec, raw, err := m.v2.runners.read(pluginID)
	if err != nil {
		return m.v2.Deactivate(pluginID), err
	}
	wasActive = m.v2.Deactivate(pluginID)
	if rec == nil {
		return wasActive, nil
	}
	if !wasActive && rec.leftMode1() {
		m.v2.deactivatePods(pluginID)
	}
	if err = m.deleteCommands(runnerCommands, pluginID); err != nil {
		return wasActive, err
	}
	if err = m.v2.runners.write(pluginID, raw, nil); errors.Is(err, errRunnerRecordChanged) {
		// Another server was faster, or the plugin was turned on again.
		_, _, err = m.v2.runners.read(pluginID)
	}
	return wasActive, err
}

// leaveAllRunners is for turning Plugin v2 off.
func (m *PluginRuntimeManager) leaveAllRunners() {
	kv, err := m.v2.runners.kv()
	var ids []string
	if err == nil {
		ids, err = listAllKeys(kv, runnerRecords, "")
	}
	if err != nil {
		m.v2.log().Error("Could not read which plugins run in a pod", mlog.Err(err))
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if _, err := m.leaveRunner(id); err != nil {
				m.v2.log().Error("Could not take a plugin back from its pod", mlog.String("plugin_id", id), mlog.Err(err))
			}
		})
	}
	wg.Wait()
}

func listAllKeys(kv contract.DurableKVService, slug, prefix string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	const perPage = 100
	var all []string
	for page := 0; ; page++ {
		keys, err := kv.List(ctx, slug, prefix, page, perPage)
		if err != nil {
			return nil, err
		}
		all = append(all, keys...)
		if len(keys) < perPage {
			return all, nil
		}
	}
}

// forgetRunnersWhileV2IsOff is for a server that was restarted with Plugin v2 turned off.
func (s *Server) forgetRunnersWhileV2IsOff() {
	if s.Store() == nil {
		return
	}
	db := s.Store().GetInternalMasterDB()
	if db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStoreLimit)
	defer cancel()
	if _, err := db.ExecContext(ctx, `DELETE FROM pluginkeyvaluestore WHERE pluginid IN ($1, $2)`, runnerRecords, runnerCommands); err != nil {
		s.Log().Warn("Could not forget which plugins ran in a pod", mlog.Err(err))
	}
}

// SyncRemoteRegistryPlugins starts the plugins that the registry places remotely, also those without
// a bundle on this server.
func (m *PluginRuntimeManager) SyncRemoteRegistryPlugins() {
	reg := m.ch.srv.PluginV2Registry()
	if reg == nil {
		return
	}
	bundles := m.installedBundles()
	var wg sync.WaitGroup
	// The registry may have taken a plugin back.
	for _, active := range m.v2.Active() {
		id := active.Manifest.Id
		entry, _ := reg.Get(id)
		if (entry == nil || entry.Placement != registry.PlacementRemote) && m.v2.isRemote(id) {
			wg.Go(func() {
				if bundle := bundles[id]; bundle != nil {
					_, _, err := m.ActivateBundle(bundle)
					m.logRemoteError(id, err)
				} else {
					m.Deactivate(id)
				}
			})
		}
	}
	for _, entry := range reg.List() {
		if entry.Placement == registry.PlacementRemote {
			wg.Go(func() { m.syncRemote(entry, bundles[entry.PluginID]) })
		}
	}
	wg.Wait()
}

func (m *PluginRuntimeManager) syncRemote(entry *registry.PluginEntry, bundle *model.BundleInfo) {
	pluginID := entry.PluginID
	installed := bundle != nil
	bundle = bundleOrRemote(pluginID, bundle, entry)
	mode := m.ResolveMode(pluginID, bundle.Manifest)
	if !m.remotePluginTurnedOn(bundle, mode) {
		// An installed plugin is stopped by syncPluginsActiveState.
		if !installed {
			m.Deactivate(pluginID)
		}
		return
	}

	p := m.v2.runners.plugin(pluginID)
	p.mu.Lock()
	busy, stopped := p.busy, p.stopped
	p.mu.Unlock()
	if busy {
		return
	}
	if mode == PluginMode2RemoteRunner && installed {
		rec, raw, err := m.v2.runners.read(pluginID)
		if err == nil && rec != nil && rec.expired() {
			err = m.v2.runners.fail(pluginID, raw, *rec, "it did not start in its pod in time")
		}
		if err != nil {
			m.logRemoteError(pluginID, err)
			return
		}
		p.mu.Lock()
		upToDate := rec.leftMode1() && rec.sameConnection(p.connected) && m.v2.IsActive(pluginID) && !m.v1.IsActive(pluginID)
		p.mu.Unlock()
		if upToDate {
			return
		}
		// Without a record, Mode 1 is started and restarted as for any other plugin.
		if !rec.leftMode1() && !stopped && !m.v2.HasPlugin(pluginID) {
			return
		}
	} else if active, err := m.v2.activePlugin(pluginID); (err == nil && active.mode == mode) || (err != nil && mode == PluginMode1InProcessV1) {
		// Mode 1 starts as for any other plugin, unless the plugin has to leave its pod first.
		return
	}

	manifest, activated, err := m.ActivateBundle(bundle)
	m.logRemoteError(pluginID, err)
	if activated && err == nil {
		if err = m.ch.notifyPluginEnabled(manifest); err != nil {
			m.v2.log().Error("Failed to notify cluster on plugin enable", mlog.String("plugin_id", pluginID), mlog.Err(err))
		}
		m.ch.notifyPluginStatusesChanged()
	}
}

// logRemoteError logs an error once, because the same one comes back with every attempt.
func (m *PluginRuntimeManager) logRemoteError(pluginID string, err error) {
	text := ""
	if err != nil {
		text = err.Error()
	}
	p := m.v2.runners.plugin(pluginID)
	p.mu.Lock()
	isNew := text != p.lastError
	p.lastError = text
	p.mu.Unlock()
	if err != nil && isNew {
		m.v2.log().Warn("A remote plugin is not available yet; trying again", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// keepRemotePluginsSynced also catches up after a missed cluster message.
func (ch *Channels) keepRemotePluginsSynced(m *PluginRuntimeManager, stop <-chan struct{}) {
	ticker := time.NewTicker(runnerSyncInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			cfg := ch.cfgSvc.Config()
			if pluginV2Enabled(cfg) && model.SafeDereference(cfg.PluginSettings.Enable) {
				m.SyncRemoteRegistryPlugins()
			}
		}
	}
}

func (s *runnerSwitch) fail(pluginID string, raw []byte, rec runnerRecord, reason string) error {
	rec.State, rec.Error, rec.Since = runnerFailed, reason, time.Now()
	if err := s.write(pluginID, raw, &rec); err != nil {
		return err
	}
	s.ch.srv.Log().Error("A plugin could not switch to its pod and runs on the Mattermost servers again. Core tries again after the plugin was turned off and on, approved again or updated.",
		mlog.String("plugin_id", pluginID), mlog.String("version", rec.Version), mlog.String("reason", reason))
	return nil
}

// allowAnotherSwitch forgets a failed switch after a new approval.
func (s *runnerSwitch) allowAnotherSwitch(pluginID string) {
	rec, raw, err := s.read(pluginID)
	if err == nil && rec != nil && rec.State == runnerFailed {
		err = s.write(pluginID, raw, nil)
	}
	if err != nil {
		s.ch.srv.Log().Warn("Could not forget the failed switch of a plugin to its pod", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// answerRunner answers a runner that wants to start its plugin or has done so. The gateway has checked
// the approval.
func (ch *Channels) answerRunner(pluginID, method string, payload []byte) ([]byte, error) {
	var start transport.RunnerStart
	if err := json.Unmarshal(payload, &start); err != nil {
		return nil, err
	}
	rt := ch.GetPluginRuntime()
	if ch.GetPluginsEnvironment() == nil || rt == nil {
		return nil, errPluginsOff
	}
	var (
		answer transport.RunnerAnswer
		err    error
	)
	switch method {
	case transport.MethodRunnerMayActivate:
		answer, err = rt.runnerMayActivate(pluginID, start)
	case transport.MethodRunnerActivated:
		answer, err = rt.runnerActivated(pluginID, start)
	case transport.MethodRunnerFailed:
		answer, err = rt.runnerFailedToActivate(pluginID, start)
	case transport.MethodRunnerMayStay:
		answer, err = rt.runnerMayStay(pluginID, start)
	case transport.MethodRunnerStopping:
		answer, err = rt.runnerStopping(pluginID, start)
	case transport.MethodRunnerStopped:
		answer, err = rt.runnerStopped(pluginID, start)
	default:
		return nil, fmt.Errorf("unknown method %q", method)
	}
	if errors.Is(err, errRunnerRecordChanged) {
		answer, err = transport.RunnerAnswer{}, nil
		if method != transport.MethodRunnerMayActivate {
			return nil, errRunnerRecordChanged
		}
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(answer)
}

func (m *PluginRuntimeManager) runnerMayActivate(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	wait := transport.RunnerAnswer{}
	refuse := func(format string, args ...any) (transport.RunnerAnswer, error) {
		return transport.RunnerAnswer{Refused: fmt.Sprintf(format, args...)}, nil
	}

	entry := m.ch.pluginV2RegistryEntry(pluginID)
	if entry == nil || !entry.IsRunner() {
		return refuse("the registry does not place this plugin in a runner")
	}
	if m.ch.pluginPlacement(nil, entry) != PluginMode2RemoteRunner {
		return refuse("Calls runs in a pod only if it uses rtcd: set its RTCD service URL, or MM_CALLS_RTCD_SERVICE_URL, and use a license that allows rtcd")
	}
	bundle := bundleOrRemote(pluginID, m.installedBundle(pluginID), entry)
	if !m.remotePluginTurnedOn(bundle, PluginMode2RemoteRunner) {
		return refuse("the plugin is turned off")
	}
	if err := m.v2.checkAllowed(bundle.Manifest, PluginMode2RemoteRunner); err != nil {
		return refuse("%s", err)
	}

	runners := m.v2.runners
	rec, raw, err := runners.read(pluginID)
	if err != nil {
		return wait, err
	}
	if isRemoteBundle(bundle) && rec == nil {
		if installing, installingErr := m.mayBeInstalling(pluginID); installing || installingErr != nil {
			return wait, installingErr
		}
	}
	next := runnerRecord{State: runnerSwitching, Version: start.Version, Hooks: start.Hooks, Since: time.Now()}

	if rec != nil && rec.State == runnerRemote && time.Since(rec.Leaving) < runnerLeaveLimit {
		return wait, nil
	}
	if (rec != nil && rec.State == runnerRemote) || isRemoteBundle(bundle) {
		if rec == nil || rec.Version != start.Version {
			// The new version registers its own commands.
			if err = m.deleteCommands(runnerCommands, pluginID); err != nil {
				return wait, err
			}
			next.State, next.Run = runnerRemote, start.Run
			if err = runners.write(pluginID, raw, &next); err != nil {
				return wait, err
			}
		} else if entry.MaxReplicas == 1 && rec.Starting != start.Run {
			next = *rec
			next.Starting = start.Run
			if err = runners.write(pluginID, raw, &next); err != nil {
				return wait, err
			}
		}
		return transport.RunnerAnswer{Yes: true}, nil
	}

	if rec == nil || (rec.State == runnerFailed && rec.Version != start.Version) {
		if bundle.Manifest.Version != start.Version {
			return refuse("the pod has version %s of the plugin, but version %s is installed", start.Version, bundle.Manifest.Version)
		}
		return wait, runners.write(pluginID, raw, &next)
	}
	if rec.State == runnerFailed {
		return refuse("the plugin failed to start in its pod: %s", rec.Error)
	}

	if rec.expired() {
		return wait, runners.fail(pluginID, raw, *rec, "it did not start in its pod in time")
	}
	if !rec.Granted {
		if time.Since(rec.Since) < runnerGrantDelay {
			return wait, nil
		}
		if running, runningErr := m.runsInMode1Anywhere(pluginID); running || runningErr != nil {
			return wait, runningErr
		}
		next.Granted, next.Run, next.Host = true, start.Run, start.Host
		if err = m.deleteCommands(runnerCommands, pluginID); err != nil {
			return wait, err
		}
		if err = runners.write(pluginID, raw, &next); err != nil {
			return wait, err
		}
		rec = &next
	}
	switch {
	case rec.Run == start.Run:
		limit := runnerSwitchLimit - runnerStopReserve - time.Since(rec.Since)
		if limit <= 0 {
			return wait, nil
		}
		return transport.RunnerAnswer{Yes: true, LimitMS: limit.Milliseconds()}, nil
	case rec.Host == start.Host:
		return wait, runners.fail(pluginID, raw, *rec, "the runner stopped while the plugin started")
	}
	return wait, nil
}

// mayBeInstalling reports whether a plugin without a bundle on this server has one after all, because
// the server has just started or is updating the plugin.
func (m *PluginRuntimeManager) mayBeInstalling(pluginID string) (bool, error) {
	if !m.started.Load() {
		return true, nil
	}
	exists, appErr := m.ch.srv.fileExists(getBundleStorePath(pluginID))
	if appErr != nil {
		return false, appErr
	}
	if exists {
		return true, nil
	}
	return m.runsInMode1Anywhere(pluginID)
}

func (m *PluginRuntimeManager) runsInMode1Anywhere(pluginID string) (bool, error) {
	statuses, err := m.v1.Statuses()
	if err != nil {
		return false, err
	}
	if cluster := m.ch.srv.platform.Cluster(); cluster != nil {
		others, appErr := cluster.GetPluginStatuses()
		if appErr != nil {
			return false, appErr
		}
		statuses = append(statuses, others...)
	}
	return slices.ContainsFunc(statuses, func(st *model.PluginStatus) bool {
		return st.PluginId == pluginID && (st.State == model.PluginStateStarting || st.State == model.PluginStateRunning)
	}), nil
}

func (m *PluginRuntimeManager) runnerActivated(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	rec, raw, err := m.v2.runners.read(pluginID)
	if err != nil {
		return transport.RunnerAnswer{}, err
	}
	if !rec.leftMode1() || (rec.State == runnerSwitching && rec.Run != start.Run) {
		return transport.RunnerAnswer{Refused: "the plugin was turned off, or started too late"}, nil
	}
	next := runnerRecord{State: runnerRemote, Version: start.Version, Hooks: start.Hooks, Since: time.Now(), Host: start.Host, Run: start.Run}
	return transport.RunnerAnswer{Yes: true}, m.v2.runners.write(pluginID, raw, &next)
}

func (m *PluginRuntimeManager) runnerFailedToActivate(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	rec, raw, err := m.v2.runners.read(pluginID)
	if err != nil || rec == nil || rec.State != runnerSwitching || rec.Run != start.Run {
		return transport.RunnerAnswer{Yes: true}, err
	}
	return transport.RunnerAnswer{Yes: true}, m.v2.runners.fail(pluginID, raw, *rec, start.Error)
}

// runnerMayStay finds pods that ran the plugin before Plugin v2 was turned off and could not be reached
// then. While they are active, Mode 1 must not switch to a pod, and they must not run next to it.
func (m *PluginRuntimeManager) runnerMayStay(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	rec, _, err := m.v2.runners.read(pluginID)
	if err != nil {
		return transport.RunnerAnswer{}, err
	}
	if !rec.leftMode1() || (rec.State == runnerSwitching && rec.Run != start.Run) {
		return transport.RunnerAnswer{Refused: "the plugin runs on the Mattermost servers"}, nil
	}
	return transport.RunnerAnswer{Yes: true}, nil
}

// runnerStopping says yes only if no other pod runs the plugin or was allowed to. The registry alone
// cannot tell: during an update the new pod is ready before the old one stops, and after a scale-down
// the other pods may still run.
func (m *PluginRuntimeManager) runnerStopping(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	no := transport.RunnerAnswer{}
	entry := m.ch.pluginV2RegistryEntry(pluginID)
	if entry == nil || entry.MaxReplicas != 1 {
		return no, nil
	}
	rec, raw, err := m.v2.runners.read(pluginID)
	if err != nil || rec == nil || rec.State != runnerRemote || rec.Run != start.Run || rec.Starting != "" {
		return no, err
	}
	// A pod that stops is not ready anymore. Without Kubernetes endpoints the address of the Service
	// stays, and the answer is no.
	mp, err := m.v2.activePlugin(pluginID)
	if err != nil || mp.mode != PluginMode2RemoteRunner || mp.resolver == nil || len(mp.resolver.Endpoints()) > 0 {
		return no, nil
	}
	next := *rec
	next.Leaving = time.Now()
	return transport.RunnerAnswer{Yes: true}, m.v2.runners.write(pluginID, raw, &next)
}

func (m *PluginRuntimeManager) runnerStopped(pluginID string, start transport.RunnerStart) (transport.RunnerAnswer, error) {
	yes := transport.RunnerAnswer{Yes: true}
	rec, raw, err := m.v2.runners.read(pluginID)
	if err != nil || rec == nil || rec.Run != start.Run || rec.Leaving.IsZero() {
		return yes, err
	}
	next := *rec
	next.Leaving = time.Time{}
	return yes, m.v2.runners.write(pluginID, raw, &next)
}
