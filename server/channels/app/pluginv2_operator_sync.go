// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func (ch *Channels) pluginV2OperatorStore() gateway.OperatorBundleStore {
	if ch == nil || ch.srv == nil || ch.cfgSvc == nil || ch.cfgSvc.Config() == nil {
		return nil
	}
	if !ch.cfgSvc.Config().FeatureFlags.PluginV2Gateway {
		return nil
	}
	return ch.srv.PluginV2OperatorStore()
}

func (ch *Channels) syncPluginV2OperatorOnInstall(manifest *model.Manifest, bundle io.ReadSeeker) {
	store := ch.pluginV2OperatorStore()
	if store == nil || manifest == nil || manifest.Id == "" {
		return
	}

	logger := ch.srv.Log().With(mlog.String("plugin_id", manifest.Id))

	var bundleBytes []byte
	if bundle != nil {
		if _, err := bundle.Seek(0, io.SeekStart); err != nil {
			logger.Error("Failed to seek plugin bundle for Plugin v2 operator store", mlog.Err(err))
			return
		}
		var err error
		bundleBytes, err = io.ReadAll(bundle)
		if err != nil {
			logger.Error("Failed to read plugin bundle for Plugin v2 operator store", mlog.Err(err))
			return
		}
	}

	ctx := context.Background()
	existing := findDesiredPlugin(ctx, store, strings.ToLower(manifest.Id))
	enabled := ch.isPluginDesiredEnabled(manifest)
	desired := ch.buildOperatorDesiredPlugin(manifest, enabled, existing, len(bundleBytes) > 0)

	if _, err := store.UpsertPlugin(ctx, desired, bundleBytes); err != nil {
		logger.Error("Failed to mirror installed plugin to Plugin v2 operator store", mlog.Err(err))
	}
}

func (ch *Channels) syncPluginV2OperatorOnStateChange(manifest *model.Manifest, enabled bool) {
	store := ch.pluginV2OperatorStore()
	if store == nil || manifest == nil || manifest.Id == "" {
		return
	}

	pluginID := strings.ToLower(manifest.Id)
	logger := ch.srv.Log().With(mlog.String("plugin_id", pluginID))
	ctx := context.Background()

	existing := findDesiredPlugin(ctx, store, pluginID)

	var bundleBytes []byte
	if existing == nil || existing.BundleSHA256 == "" {
		bundleBytes = ch.readPluginBundleFromFilestore(pluginID)
	}

	desired := ch.buildOperatorDesiredPlugin(manifest, enabled, existing, len(bundleBytes) > 0)
	if _, err := store.UpsertPlugin(ctx, desired, bundleBytes); err != nil {
		logger.Error("Failed to mirror plugin state to Plugin v2 operator store", mlog.Bool("enabled", enabled), mlog.Err(err))
	}
}

func (ch *Channels) deletePluginV2OperatorState(pluginID string) {
	store := ch.pluginV2OperatorStore()
	if store == nil || strings.TrimSpace(pluginID) == "" {
		return
	}

	id := strings.ToLower(strings.TrimSpace(pluginID))
	if err := store.DeletePlugin(context.Background(), id); err != nil {
		ch.srv.Log().Error("Failed to remove plugin from Plugin v2 operator store", mlog.String("plugin_id", id), mlog.Err(err))
	}
}

func (ch *Channels) readPluginBundleFromFilestore(pluginID string) []byte {
	bundlePath := getBundleStorePath(pluginID)
	exists, appErr := ch.srv.fileExists(bundlePath)
	if appErr != nil || !exists {
		return nil
	}
	rc, appErr := ch.srv.fileReader(bundlePath)
	if appErr != nil {
		return nil
	}
	defer rc.Close()

	data, readErr := io.ReadAll(rc)
	if readErr != nil {
		return nil
	}
	return data
}

func findDesiredPlugin(ctx context.Context, store gateway.OperatorBundleStore, pluginID string) *gateway.DesiredPlugin {
	resp, err := store.ListDesiredPlugins(ctx)
	if err != nil {
		return nil
	}
	for i := range resp.Plugins {
		if strings.EqualFold(resp.Plugins[i].PluginID, pluginID) {
			cp := resp.Plugins[i]
			return &cp
		}
	}
	return nil
}

func (ch *Channels) isPluginDesiredEnabled(manifest *model.Manifest) bool {
	enabled := false
	if state := ch.cfgSvc.Config().PluginSettings.PluginStates[strings.ToLower(manifest.Id)]; state != nil {
		enabled = state.Enable
	}
	if hasOverride, val := ch.getPluginStateOverride(manifest); hasOverride {
		enabled = val
	}
	return enabled
}

func (ch *Channels) buildOperatorDesiredPlugin(manifest *model.Manifest, enabled bool, existing *gateway.DesiredPlugin, hasNewBundle bool) gateway.DesiredPlugin {
	pluginID := strings.ToLower(strings.TrimSpace(manifest.Id))

	var regEntry *registry.PluginEntry
	if reg := ch.srv.PluginV2Registry(); reg != nil {
		if e, ok := reg.Get(pluginID); ok && e != nil {
			cp := *e
			regEntry = &cp
		}
	}

	plugins := ch.cfgSvc.Config().PluginSettings.Plugins
	pluginCfg, ok := plugins[pluginID]
	if !ok {
		pluginCfg = plugins[manifest.Id]
	}

	protocolVersion, runtimeName := resolveOperatorProtocolAndRuntime(manifest, regEntry)
	dbTier := resolveOperatorDatabaseTier(manifest, regEntry, pluginCfg)
	manifestPerms := ManifestPermissionsFromModel(manifest)
	permissionsSHA256 := manifestPerms.PermissionsSHA256()

	// Consent and privileged approvals are strictly decided by the consent evaluator
	// backed by plugin_approvals (never by PluginSettings config keys or manifest self-approval).
	consentApproved := false
	privilegedApproved := false
	if eval := ch.srv.PluginV2ConsentEvaluator(); eval != nil {
		allowPriv := model.SafeDereference(ch.cfgSvc.Config().PluginSettings.AllowPrivilegedPlugins)
		dec := eval.Evaluate(contract.SurfaceSystemConsole, manifestPerms)
		if dec.Allowed {
			consentApproved = true
			if dec.RequiredTier == contract.TierCritical && allowPriv {
				privilegedApproved = true
			}
		}
	}

	replicas, replicasSet := resolveOperatorReplicaCount(pluginCfg, manifest.Props, "replicas")
	if !replicasSet && existing != nil && existing.Replicas > 0 {
		replicas = existing.Replicas
	}
	maxReplicas, maxReplicasSet := resolveOperatorReplicaCount(pluginCfg, manifest.Props, "max_replicas")
	if !maxReplicasSet && existing != nil && existing.MaxReplicas > 0 {
		maxReplicas = existing.MaxReplicas
	}

	desired := gateway.DesiredPlugin{
		PluginID:           pluginID,
		Version:            manifest.Version,
		Enabled:            enabled,
		PermissionsSHA256:  permissionsSHA256,
		ConsentApproved:    consentApproved,
		ProtocolVersion:    protocolVersion,
		Runtime:            runtimeName,
		DatabaseTier:       dbTier,
		PrivilegedApproved: privilegedApproved,
		Replicas:           replicas,
		MaxReplicas:        maxReplicas,
	}

	if hasNewBundle {
		desired.Source = gateway.SourceBundle
	} else if existing != nil {
		desired.Source = existing.Source
		desired.BundleSHA256 = existing.BundleSHA256
		desired.BundleURL = existing.BundleURL
		desired.Image = existing.Image
		if desired.Version == "" {
			desired.Version = existing.Version
		}
	} else {
		desired.Source = gateway.SourceOCI
	}

	return desired
}

func resolveOperatorProtocolAndRuntime(manifest *model.Manifest, regEntry *registry.PluginEntry) (int, string) {
	if manifest.IsV2() {
		return max(manifest.ProtocolVersion, 2), registry.RuntimeNative
	}
	if regEntry != nil && (regEntry.ProtocolVersion >= 2 || strings.EqualFold(strings.TrimSpace(regEntry.Runtime), registry.RuntimeNative)) {
		return max(regEntry.ProtocolVersion, 2), registry.RuntimeNative
	}
	return 1, registry.RuntimeRunner
}

func resolveOperatorDatabaseTier(manifest *model.Manifest, regEntry *registry.PluginEntry, pluginCfg map[string]any) string {
	if manifest.Permissions != nil {
		if manifest.Permissions.Privileged || slices.Contains(manifest.Permissions.APIScopes, contract.ScopeDBPrivileged) {
			return contract.DatabaseTierPrivileged
		}
		if tier := strings.TrimSpace(manifest.Permissions.DatabaseTier); tier != "" {
			return normalizeOperatorDatabaseTier(tier)
		}
	}
	if regEntry != nil && regEntry.Privileged {
		return contract.DatabaseTierPrivileged
	}
	if cfgTier, ok := lookupString(pluginCfg, "database_tier"); ok && cfgTier != "" {
		return normalizeOperatorDatabaseTier(cfgTier)
	}
	return "none"
}

func normalizeOperatorDatabaseTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "none", contract.DatabaseTierDurableKV:
		return "none"
	case "own_tables":
		return "own_tables"
	case contract.DatabaseTierPrivileged:
		return contract.DatabaseTierPrivileged
	default:
		// Return unrecognized tiers unchanged so OperatorStore rejects them fail-closed.
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// syncPluginV2OperatorOnApprovalChange refreshes a plugin's desired state in the
// Operator store after an admin approves its permissions.
func (ch *Channels) syncPluginV2OperatorOnApprovalChange(pluginID string) {
	if ch == nil || ch.srv == nil || ch.srv.PluginV2OperatorStore() == nil || pluginID == "" {
		return
	}
	var manifest *model.Manifest
	if env := ch.GetPluginsEnvironment(); env != nil {
		if bundles, err := env.Available(); err == nil {
			for _, b := range bundles {
				if b.Manifest != nil && strings.EqualFold(b.Manifest.Id, pluginID) {
					manifest = b.Manifest
					break
				}
			}
		}
	}
	if manifest == nil {
		return
	}
	ch.syncPluginV2OperatorOnStateChange(manifest, ch.isPluginDesiredEnabled(manifest))
}

// resolveOperatorReplicaCount reads key from the plugin config, falling back to the manifest props.
func resolveOperatorReplicaCount(pluginCfg, manifestProps map[string]any, key string) (int32, bool) {
	if v, ok := lookupInt32(pluginCfg, key); ok {
		return v, true
	}
	return lookupInt32(manifestProps, key)
}

func lookupValue(m map[string]any, key string) (any, bool) {
	if len(m) == 0 {
		return nil, false
	}
	if v, ok := m[key]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func lookupString(m map[string]any, key string) (string, bool) {
	raw, ok := lookupValue(m, key)
	if !ok {
		return "", false
	}
	s, ok := raw.(string)
	return s, ok
}

func lookupInt32(m map[string]any, key string) (int32, bool) {
	raw, ok := lookupValue(m, key)
	if !ok {
		return 0, false
	}
	switch v := raw.(type) {
	case int:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case int32:
		return v, true
	case int64:
		if v < math.MinInt32 || v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case uint:
		if v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case uint32:
		if v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case uint64:
		if v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case float64:
		if math.Trunc(v) != v || v < math.MinInt32 || v > math.MaxInt32 {
			return 0, false
		}
		return int32(v), true
	case json.Number:
		i, err := v.Int64()
		if err != nil || i < math.MinInt32 || i > math.MaxInt32 {
			return 0, false
		}
		return int32(i), true
	default:
		return 0, false
	}
}
