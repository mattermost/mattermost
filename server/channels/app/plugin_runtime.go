// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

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

// ResolvePluginPlacement determines a plugin's execution mode from its bundle manifest
// and optional PluginRegistry placement entry.
//
// Precedence rules (explicit, deterministic):
//  1. Remote registry placement wins over local bundle defaults:
//     - regEntry.Placement == PlacementRemote && (regEntry.Runtime == RuntimeNative || regEntry.ProtocolVersion >= 2 || (regEntry.Runtime == "" && manifest.IsV2()))
//     -> PluginMode4RemoteV2
//     - regEntry.Placement == PlacementRemote (otherwise)
//     -> PluginMode2RemoteRunner
//  2. Local/in-process placement (no remote registry entry):
//     - manifest.IsV2() || (regEntry != nil && (regEntry.Runtime == RuntimeNative || regEntry.ProtocolVersion >= 2))
//     -> PluginMode3LocalUDS
//     - otherwise
//     -> PluginMode1InProcessV1
func ResolvePluginPlacement(manifest *model.Manifest, regEntry *registry.PluginEntry) PluginMode {
	if regEntry != nil && regEntry.Placement == registry.PlacementRemote {
		if regEntry.Runtime == registry.RuntimeNative || regEntry.ProtocolVersion >= 2 {
			return PluginMode4RemoteV2
		}
		if regEntry.Runtime == "" && manifest != nil && manifest.IsV2() {
			return PluginMode4RemoteV2
		}
		return PluginMode2RemoteRunner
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
// Scope intentionally covers dispatch, lifecycle state, health/status, and
// OnConfigurationChange. Upload/manifest parsing, consent, and the outbound
// Gateway remain outside PluginRuntime.
type PluginRuntime interface {
	// Lifecycle state.
	Activate(pluginID string) (*model.Manifest, bool, error)
	Deactivate(pluginID string) bool
	IsActive(pluginID string) bool
	Active() []*model.BundleInfo
	Shutdown()

	// Health and status.
	Statuses() (model.PluginStatuses, error)
	PerformHealthCheck(pluginID string) error

	// Configuration propagation.
	OnConfigurationChange(ctx context.Context)

	// Inbound dispatch.
	HooksForPlugin(pluginID string) (plugin.Hooks, error)
	ServeHTTP(pluginID string, pctx *plugin.Context, w http.ResponseWriter, r *http.Request) error
	ServeInternalPluginRequest(userID string, w http.ResponseWriter, r *http.Request, sourcePluginID, targetPluginID string) error
	ExecuteCommand(ctx context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError)

	// Contract A: Ordered sync interceptors.
	DispatchMessageWillBePosted(ctx context.Context, pctx *plugin.Context, post *model.Post) (*model.Post, string, []string, *model.AppError)
	DispatchMessageWillBeUpdated(ctx context.Context, pctx *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string, []string, *model.AppError)

	// Contract B: Async notifications (best-effort in-memory for v2).
	DispatchMessageHasBeenPosted(ctx context.Context, pctx *plugin.Context, post *model.Post) []string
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
	log mlog.LoggerIFace
}

func NewV1PluginRuntime(env *plugin.Environment, log mlog.LoggerIFace) *V1PluginRuntime {
	return &V1PluginRuntime{
		env: env,
		log: log,
	}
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

func (r *V1PluginRuntime) OnConfigurationChange(_ context.Context) {
	if r.env == nil {
		return
	}
	r.env.RunMultiPluginHook(func(hooks plugin.Hooks, _ *model.Manifest) bool {
		if err := hooks.OnConfigurationChange(); err != nil && r.log != nil {
			r.log.Error("Plugin OnConfigurationChange hook failed", mlog.Err(err))
		}
		return true
	}, plugin.OnConfigurationChangeID)
}

func (r *V1PluginRuntime) HooksForPlugin(pluginID string) (plugin.Hooks, error) {
	if r.env == nil {
		return nil, ErrPluginNotManagedByRuntime
	}
	return r.env.HooksForPlugin(pluginID)
}

func (r *V1PluginRuntime) ServeHTTP(pluginID string, pctx *plugin.Context, w http.ResponseWriter, req *http.Request) error {
	hooks, err := r.HooksForPlugin(pluginID)
	if err != nil {
		return err
	}
	hooks.ServeHTTP(pctx, w, req)
	return nil
}

func (r *V1PluginRuntime) ServeInternalPluginRequest(userID string, w http.ResponseWriter, req *http.Request, sourcePluginID, targetPluginID string) error {
	hooks, err := r.HooksForPlugin(targetPluginID)
	if err != nil {
		return err
	}
	pctx := &plugin.Context{
		RequestId: model.NewId(),
		UserAgent: req.UserAgent(),
	}
	req.Header.Set("Mattermost-User-Id", userID)
	if sourcePluginID != "" {
		req.Header.Set("Mattermost-Plugin-ID", sourcePluginID)
	} else {
		req.Header.Set("Mattermost-Plugin-ID", model.CoreServerPluginID)
	}
	hooks.ServeHTTP(pctx, w, req)
	return nil
}

func (r *V1PluginRuntime) ExecuteCommand(_ context.Context, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	hooks, err := r.HooksForPlugin(pluginID)
	if err != nil {
		return nil, model.NewAppError("ExecutePluginCommand", "model.plugin_command.error.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return hooks.ExecuteCommand(pctx, args)
}

func (r *V1PluginRuntime) DispatchMessageWillBePosted(_ context.Context, pctx *plugin.Context, post *model.Post) (*model.Post, string, []string, *model.AppError) {
	if r.env == nil {
		return post, "", nil, nil
	}
	var rejectionReason string
	var delivered []string
	cur := post
	r.env.RunMultiPluginHook(func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		replacement, reason := hooks.MessageWillBePosted(pctx, cur.ForPlugin())
		if manifest != nil {
			delivered = append(delivered, manifest.Id)
		}
		if reason != "" {
			rejectionReason = reason
			return false
		}
		if replacement != nil {
			cur = replacement
		}
		return true
	}, plugin.MessageWillBePostedID)
	if rejectionReason != "" {
		id := "Post rejected by plugin. " + rejectionReason
		if rejectionReason == plugin.DismissPostError {
			id = plugin.DismissPostError
		}
		return nil, rejectionReason, delivered, model.NewAppError("createPost", id, nil, "", http.StatusBadRequest)
	}
	return cur, "", delivered, nil
}

func (r *V1PluginRuntime) DispatchMessageWillBeUpdated(_ context.Context, pctx *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string, []string, *model.AppError) {
	if r.env == nil {
		return newPost, "", nil, nil
	}
	var rejectionReason string
	var delivered []string
	cur := newPost
	r.env.RunMultiPluginHook(func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		replacement, reason := hooks.MessageWillBeUpdated(pctx, cur.ForPlugin(), oldPost.ForPlugin())
		if replacement != nil && manifest != nil {
			delivered = append(delivered, manifest.Id)
		}
		if replacement == nil {
			rejectionReason = reason
			cur = nil
			return false
		}
		cur = replacement
		return true
	}, plugin.MessageWillBeUpdatedID)
	if cur == nil {
		id := "Post rejected by plugin. " + rejectionReason
		if rejectionReason == plugin.DismissPostError {
			id = plugin.DismissPostError
		}
		return nil, rejectionReason, delivered, model.NewAppError("UpdatePost", id, nil, "", http.StatusBadRequest)
	}
	return cur, "", delivered, nil
}

func (r *V1PluginRuntime) DispatchMessageHasBeenPosted(_ context.Context, pctx *plugin.Context, post *model.Post) []string {
	if r.env == nil {
		return nil
	}
	var delivered []string
	r.env.RunMultiPluginHook(func(hooks plugin.Hooks, manifest *model.Manifest) bool {
		hooks.MessageHasBeenPosted(pctx, post)
		if manifest != nil {
			delivered = append(delivered, manifest.Id)
		}
		return true
	}, plugin.MessageHasBeenPostedID)
	return delivered
}

// PluginRuntimeManager owns both V1PluginRuntime and V2PluginRuntime on Channels and routes
// lifecycle, status, configuration, and inbound dispatch calls according to ResolvePluginPlacement.
type PluginRuntimeManager struct {
	ch *Channels
	v1 *V1PluginRuntime
	v2 *V2PluginRuntime

	mu sync.RWMutex
}

func NewPluginRuntimeManager(ch *Channels, env *plugin.Environment) *PluginRuntimeManager {
	var log mlog.LoggerIFace
	if ch != nil && ch.srv != nil {
		log = ch.srv.Log()
	}
	return &PluginRuntimeManager{
		ch: ch,
		v1: NewV1PluginRuntime(env, log),
		v2: NewV2PluginRuntime(ch, env),
	}
}

func (m *PluginRuntimeManager) V1() *V1PluginRuntime { return m.v1 }
func (m *PluginRuntimeManager) V2() *V2PluginRuntime { return m.v2 }

// ResolveMode resolves the execution mode for pluginID using the installed bundle manifest
// (if present) and any entry in Server.PluginV2Registry().
func (m *PluginRuntimeManager) ResolveMode(pluginID string, manifest *model.Manifest) PluginMode {
	var regEntry *registry.PluginEntry
	if m.ch != nil && m.ch.srv != nil {
		if reg := m.ch.srv.PluginV2Registry(); reg != nil {
			if e, ok := reg.Get(pluginID); ok && e != nil {
				cp := *e
				regEntry = &cp
			}
		}
	}
	return ResolvePluginPlacement(manifest, regEntry)
}

func (m *PluginRuntimeManager) ActivateBundle(bundle *model.BundleInfo) (*model.Manifest, bool, error) {
	if bundle == nil || bundle.Manifest == nil {
		return nil, false, fmt.Errorf("plugin runtime: nil bundle or manifest")
	}
	mode := m.ResolveMode(bundle.Manifest.Id, bundle.Manifest)
	if mode == PluginMode1InProcessV1 {
		return m.v1.Activate(bundle.Manifest.Id)
	}
	return m.v2.ActivateWithBundle(bundle, mode)
}

func (m *PluginRuntimeManager) Deactivate(pluginID string) bool {
	if m.v2.IsActive(pluginID) || m.v2.HasPlugin(pluginID) {
		if m.v2.Deactivate(pluginID) {
			return true
		}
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

// SyncRemoteRegistryPlugins synchronizes Mode 2 / Mode 4 plugins declared in PluginV2Registry()
// that may not have a local tarball installed on disk.
func (m *PluginRuntimeManager) SyncRemoteRegistryPlugins(enabled bool) {
	m.v2.SyncRemoteRegistryPlugins(enabled)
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

func (m *PluginRuntimeManager) OnConfigurationChange(ctx context.Context) {
	m.v2.OnConfigurationChange(ctx)
}

func (m *PluginRuntimeManager) ExecuteCommand(ctx context.Context, owner PluginCommandOwner, pluginID string, pctx *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	if owner == PluginCommandOwnerV2 || m.v2.IsActive(pluginID) {
		return m.v2.ExecuteCommand(ctx, pluginID, pctx, args)
	}
	return m.v1.ExecuteCommand(ctx, pluginID, pctx, args)
}
