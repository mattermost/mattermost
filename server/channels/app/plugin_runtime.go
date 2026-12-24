// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// PluginMode identifies which execution mode hosts a given plugin.
type PluginMode int

const (
	// PluginMode1InProcessV1 runs a v1 plugin locally via HashiCorp go-plugin.
	PluginMode1InProcessV1 PluginMode = 1
	// PluginMode2RemoteRunner runs a v1 plugin remotely behind plugin-runner over mTLS.
	PluginMode2RemoteRunner PluginMode = 2
	// PluginMode3LocalUDS runs a native v2 plugin locally over Linux UDS (no go-plugin).
	PluginMode3LocalUDS PluginMode = 3
	// PluginMode4RemoteV2 runs a native v2 plugin remotely over mTLS HTTP/2.
	PluginMode4RemoteV2 PluginMode = 4
)

func (m PluginMode) String() string {
	switch m {
	case PluginMode1InProcessV1:
		return "mode1-v1-local"
	case PluginMode2RemoteRunner:
		return "mode2-v1-remote-runner"
	case PluginMode3LocalUDS:
		return "mode3-v2-local-uds"
	case PluginMode4RemoteV2:
		return "mode4-v2-remote-mtls"
	default:
		return "unknown"
	}
}

// ResolvePluginPlacement picks a plugin's execution mode. A remote registry entry
// wins over the bundle: its runtime selects Mode 2 or Mode 4. Without one the plugin
// runs locally, in Mode 3 if either the manifest or the entry declares v2.
//
// After a downgrade from v2 to v1 the entry is still the one of the v2 version, because the Operator
// replaces it only once Core has published the v1 bundle. Until then the v1 plugin runs locally, as it
// does before it gets its first pod. An entry that the cluster admin wrote does not follow the bundle.
func ResolvePluginPlacement(manifest *model.Manifest, regEntry *registry.PluginEntry) PluginMode {
	if regEntry != nil && regEntry.Placement == registry.PlacementRemote {
		if regEntry.IsRunner() {
			return PluginMode2RemoteRunner
		}
		if manifest != nil && !manifest.IsV2() && regEntry.ManagedBy == "console" {
			return PluginMode1InProcessV1
		}
		return PluginMode4RemoteV2
	}

	if (manifest != nil && manifest.IsV2()) ||
		(regEntry != nil && (regEntry.Runtime == registry.RuntimeNative || regEntry.ProtocolVersion >= 2)) {
		return PluginMode3LocalUDS
	}

	return PluginMode1InProcessV1
}

// PluginRuntime is the unified Core-side runtime contract implemented by both
// V1PluginRuntime (Mode 1 go-plugin) and V2PluginRuntime (Mode 2 plugin-runner,
// Mode 3 local UDS native v2, and Mode 4 remote mTLS native v2).
//
// It covers lifecycle, state, health and commands. The hooks of messages, HTTP requests and settings
// differ per runtime and are called on it directly.
type PluginRuntime interface {
	Activate(pluginID string) (*model.Manifest, bool, error)
	Deactivate(pluginID string) bool
	IsActive(pluginID string) bool
	Active() []*model.BundleInfo
	Shutdown()

	Statuses() (model.PluginStatuses, error)
	PerformHealthCheck(pluginID string) error

	HooksForPlugin(pluginID string) (plugin.Hooks, error)
	ExecuteCommand(ctx context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, error)
}

var (
	_ PluginRuntime = (*V1PluginRuntime)(nil)
	_ PluginRuntime = (*V2PluginRuntime)(nil)
)

// ErrPluginNotManagedByRuntime indicates the target plugin is not active in this runtime.
var ErrPluginNotManagedByRuntime = errors.New("plugin not managed by runtime")

// V1PluginRuntime adapts the existing HashiCorp go-plugin *plugin.Environment to PluginRuntime
// with zero behavior change for Mode 1 plugins.
type V1PluginRuntime struct {
	env *plugin.Environment
}

func NewV1PluginRuntime(env *plugin.Environment) *V1PluginRuntime {
	return &V1PluginRuntime{env: env}
}

func (r *V1PluginRuntime) Activate(pluginID string) (*model.Manifest, bool, error) {
	if r.env == nil {
		return nil, false, ErrPluginNotManagedByRuntime
	}
	return r.env.Activate(pluginID)
}

func (r *V1PluginRuntime) Deactivate(pluginID string) bool {
	if r.env == nil {
		return false
	}
	return r.env.Deactivate(pluginID)
}

func (r *V1PluginRuntime) IsActive(pluginID string) bool {
	if r.env == nil {
		return false
	}
	return r.env.IsActive(pluginID)
}

func (r *V1PluginRuntime) Active() []*model.BundleInfo {
	if r.env == nil {
		return nil
	}
	return r.env.Active()
}

func (r *V1PluginRuntime) Shutdown() {
	if r.env != nil {
		r.env.Shutdown()
	}
}

func (r *V1PluginRuntime) Statuses() (model.PluginStatuses, error) {
	if r.env == nil {
		return nil, nil
	}
	return r.env.Statuses()
}

func (r *V1PluginRuntime) PerformHealthCheck(pluginID string) error {
	if r.env == nil {
		return ErrPluginNotManagedByRuntime
	}
	return r.env.PerformHealthCheck(pluginID)
}

func (r *V1PluginRuntime) HooksForPlugin(pluginID string) (plugin.Hooks, error) {
	if r.env == nil {
		return nil, ErrPluginNotManagedByRuntime
	}
	return r.env.HooksForPlugin(pluginID)
}

func (r *V1PluginRuntime) ExecuteCommand(_ context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, error) {
	hooks, err := r.HooksForPlugin(pluginID)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return commandResult(hooks.ExecuteCommand(pctx, args))
}

// commandResult returns a nil *model.AppError as a nil error.
func commandResult(resp *model.CommandResponse, appErr *model.AppError) (*model.CommandResponse, error) {
	if appErr != nil {
		return resp, appErr
	}
	return resp, nil
}

// PluginRuntimeManager owns both V1PluginRuntime and V2PluginRuntime on Channels and routes
// lifecycle, status, configuration, and inbound dispatch calls according to ResolvePluginPlacement.
type PluginRuntimeManager struct {
	ch *Channels
	v1 *V1PluginRuntime
	v2 *V2PluginRuntime

	started atomic.Bool // this server has installed its plugins
}

func NewPluginRuntimeManager(ch *Channels, env *plugin.Environment) *PluginRuntimeManager {
	v2 := NewV2PluginRuntime(ch, env)
	if env != nil {
		env.SetHealthCheckTarget(mode3HealthCheck{rt: v2})
	}
	return &PluginRuntimeManager{
		ch: ch,
		v1: NewV1PluginRuntime(env),
		v2: v2,
	}
}

func (m *PluginRuntimeManager) V1() *V1PluginRuntime { return m.v1 }
func (m *PluginRuntimeManager) V2() *V2PluginRuntime { return m.v2 }

// ResolveMode resolves the execution mode for pluginID using the installed bundle manifest
// (if present) and any entry in Server.PluginV2Registry().
func (m *PluginRuntimeManager) ResolveMode(pluginID string, manifest *model.Manifest) PluginMode {
	return m.ch.pluginPlacement(manifest, m.ch.pluginV2RegistryEntry(pluginID))
}

// pluginV2RegistryEntry returns pluginID's placement entry, or nil. The entry is
// shared with the registry and must not be modified.
func (ch *Channels) pluginV2RegistryEntry(pluginID string) *registry.PluginEntry {
	if ch == nil || ch.srv == nil {
		return nil
	}
	reg := ch.srv.PluginV2Registry()
	if reg == nil {
		return nil
	}
	entry, _ := reg.Get(pluginID)
	return entry
}

// remoteRegistryManifest stands in for the manifest of a remote plugin that has no
// bundle installed on this node.
func remoteRegistryManifest(pluginID string, entry *registry.PluginEntry) *model.Manifest {
	return &model.Manifest{
		Id:              pluginID,
		Name:            pluginID,
		Version:         "remote",
		ProtocolVersion: entry.ProtocolVersion,
		Runtime:         entry.Runtime,
		Hooks:           append([]string(nil), entry.Hooks...),
	}
}

func (m *PluginRuntimeManager) ActivateBundle(bundle *model.BundleInfo) (*model.Manifest, bool, error) {
	if bundle == nil || bundle.Manifest == nil {
		return nil, false, fmt.Errorf("plugin runtime: nil bundle or manifest")
	}
	id := bundle.Manifest.Id
	entry := m.ch.pluginV2RegistryEntry(id)
	if m.ch.srv == nil || m.ch.srv.PluginV2Registry() == nil || (bundle.Manifest.IsV2() && entry == nil) {
		return m.activateLocalBundle(bundle, m.ResolveMode(id, bundle.Manifest))
	}
	return m.follow(id, bundle)
}

// activateLocalBundle starts a plugin that does not run in the runner.
func (m *PluginRuntimeManager) activateLocalBundle(bundle *model.BundleInfo, mode PluginMode) (*model.Manifest, bool, error) {
	id := bundle.Manifest.Id
	if mode == PluginMode1InProcessV1 {
		if m.v2.HasPlugin(id) {
			m.v2.Remove(id)
		}
		return m.v1.Activate(id)
	}
	m.v1.Deactivate(id)
	manifest, activated, err := m.v2.ActivateWithBundle(bundle, mode)
	if activated && mode == PluginMode4RemoteV2 {
		m.loadRunnerCommands(id)
	}
	return manifest, activated, err
}

func (m *PluginRuntimeManager) Deactivate(pluginID string) bool {
	if m.ch != nil && m.ch.srv != nil && m.ch.srv.PluginV2Registry() != nil {
		_, stopped, err := m.follow(pluginID, nil)
		if err != nil {
			m.v2.log().Error("Could not take a plugin back from its pod", mlog.String("plugin_id", pluginID), mlog.Err(err))
		}
		return stopped
	}
	if m.v2.Deactivate(pluginID) {
		return true
	}
	return m.v1.Deactivate(pluginID)
}

func (m *PluginRuntimeManager) IsActive(pluginID string) bool {
	return m.v2.IsActive(pluginID) || m.v1.IsActive(pluginID)
}

func (m *PluginRuntimeManager) Active() []*model.BundleInfo {
	v1Active := m.v1.Active()
	v2Active := m.v2.Active()
	if len(v2Active) == 0 {
		return v1Active
	}
	seen := make(map[string]struct{}, len(v2Active))
	out := make([]*model.BundleInfo, 0, len(v1Active)+len(v2Active))
	for _, b := range v2Active {
		if b != nil && b.Manifest != nil {
			seen[b.Manifest.Id] = struct{}{}
			out = append(out, b)
		}
	}
	for _, b := range v1Active {
		if b != nil && b.Manifest != nil {
			if _, dup := seen[b.Manifest.Id]; dup {
				continue
			}
			out = append(out, b)
		}
	}
	return out
}

func (m *PluginRuntimeManager) Shutdown() {
	m.v2.Shutdown()
	m.v1.Shutdown()
}

// Statuses merges v1 and v2 plugin statuses, letting V2PluginRuntime override Mode 1's
// NotRunning status for plugins hosted by Mode 2, Mode 3, or Mode 4.
func (m *PluginRuntimeManager) Statuses() (model.PluginStatuses, error) {
	v1Statuses, err := m.v1.Statuses()
	if err != nil {
		return nil, err
	}
	v2Statuses, err := m.v2.Statuses()
	if err != nil {
		return nil, err
	}
	if len(v2Statuses) == 0 {
		return v1Statuses, nil
	}

	v2ByID := make(map[string]*model.PluginStatus, len(v2Statuses))
	for _, st := range v2Statuses {
		v2ByID[st.PluginId] = st
	}

	out := make(model.PluginStatuses, 0, len(v1Statuses)+len(v2Statuses))
	seen := make(map[string]struct{}, len(v1Statuses)+len(v2Statuses))
	for _, st := range v1Statuses {
		seen[st.PluginId] = struct{}{}
		if override, ok := v2ByID[st.PluginId]; ok {
			out = append(out, override)
		} else {
			out = append(out, st)
		}
	}
	for _, st := range v2Statuses {
		if _, ok := seen[st.PluginId]; !ok {
			out = append(out, st)
		}
	}
	return out, nil
}

func (m *PluginRuntimeManager) PerformHealthCheck(pluginID string, owner PluginCommandOwner) error {
	if owner == PluginCommandOwnerV2 || m.v2.IsActive(pluginID) {
		return m.v2.PerformHealthCheck(pluginID)
	}
	return m.v1.PerformHealthCheck(pluginID)
}

func (m *PluginRuntimeManager) HooksForPlugin(pluginID string) (plugin.Hooks, error) {
	if m.v2.IsActive(pluginID) {
		return m.v2.HooksForPlugin(pluginID)
	}
	return m.v1.HooksForPlugin(pluginID)
}

func (m *PluginRuntimeManager) HooksForPluginWithRPCErr(pluginID string) (plugin.HooksWithRPCErr, error) {
	if m.v2.IsActive(pluginID) {
		return m.v2.HooksForPluginWithRPCErr(pluginID)
	}
	if m.v1.env == nil {
		return nil, ErrPluginNotManagedByRuntime
	}
	return m.v1.env.HooksForPluginWithRPCErr(pluginID)
}

func (m *PluginRuntimeManager) OnConfigurationChange(ctx context.Context) {
	m.v2.OnConfigurationChange(ctx)
}

func (m *PluginRuntimeManager) ExecuteCommand(ctx context.Context, owner PluginCommandOwner, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, error) {
	if owner == PluginCommandOwnerV2 || m.v2.IsActive(pluginID) {
		return m.v2.ExecuteCommand(ctx, pluginID, pctx, args)
	}
	return m.v1.ExecuteCommand(ctx, pluginID, pctx, args)
}
