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
	if ch == nil || ch.srv == nil {
		return nil
	}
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
	if ch == nil || ch.cfgSvc == nil || ch.cfgSvc.Config() == nil || manifest == nil {
		return false
	}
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
	if ch.srv != nil {
		if reg := ch.srv.PluginV2Registry(); reg != nil {
			if e, ok := reg.Get(pluginID); ok && e != nil {
				cp := *e
				regEntry = &cp
			}
		}
	}

	var pluginCfg map[string]any
	if ch.cfgSvc != nil && ch.cfgSvc.Config() != nil && ch.cfgSvc.Config().PluginSettings.Plugins != nil {
		if m, ok := ch.cfgSvc.Config().PluginSettings.Plugins[pluginID]; ok {
			pluginCfg = m
		} else if m, ok := ch.cfgSvc.Config().PluginSettings.Plugins[manifest.Id]; ok {
			pluginCfg = m
		}
	}

	protocolVersion, runtimeName := resolveOperatorProtocolAndRuntime(manifest, regEntry)
	dbTier, rawDBTier := resolveOperatorDatabaseTier(manifest, regEntry, pluginCfg)
	manifestPerms := buildContractManifestPermissions(pluginID, manifest, regEntry, runtimeName, dbTier, rawDBTier)
	permissionsSHA256 := manifestPerms.PermissionsSHA256()

	// Privileged approval is never self-granted by the plugin manifest.
	privilegedApproved := false
	if regEntry != nil && regEntry.PrivilegedApproved {
		privilegedApproved = true
	} else if approved, ok := lookupBool(pluginCfg, "privileged_approved"); ok {
		privilegedApproved = approved
	}

	consentApproved := false
	if regEntry != nil && regEntry.ConsentApproved {
		consentApproved = true
	} else if approved, ok := lookupBool(pluginCfg, "consent_approved"); ok {
		consentApproved = approved
	} else if dbTier != contract.DatabaseTierPrivileged && contract.ClassifyRiskTier(manifestPerms) == contract.TierStandard {
		consentApproved = true
	}

	replicas := resolveOperatorReplicaCount(pluginCfg, manifest.Props, "replicas")
	maxReplicas := resolveOperatorReplicaCount(pluginCfg, manifest.Props, "max_replicas")
	if replicas == 0 && existing != nil && existing.Replicas > 0 {
		if _, setInCfg := lookupInt32(pluginCfg, "replicas"); !setInCfg {
			if _, setInProps := lookupInt32(manifest.Props, "replicas"); !setInProps {
				replicas = existing.Replicas
			}
		}
	}
	if maxReplicas == 0 && existing != nil && existing.MaxReplicas > 0 {
		if _, setInCfg := lookupInt32(pluginCfg, "max_replicas"); !setInCfg {
			if _, setInProps := lookupInt32(manifest.Props, "max_replicas"); !setInProps {
				maxReplicas = existing.MaxReplicas
			}
		}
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
	if manifest != nil && manifest.IsV2() {
		pv := manifest.ProtocolVersion
		if pv < 2 {
			pv = 2
		}
		return pv, registry.RuntimeNative
	}
	if regEntry != nil && (regEntry.ProtocolVersion >= 2 || strings.EqualFold(strings.TrimSpace(regEntry.Runtime), registry.RuntimeNative)) {
		pv := regEntry.ProtocolVersion
		if pv < 2 {
			pv = 2
		}
		return pv, registry.RuntimeNative
	}
	return 1, registry.RuntimeRunner
}

func resolveOperatorDatabaseTier(manifest *model.Manifest, regEntry *registry.PluginEntry, pluginCfg map[string]any) (operatorTier, rawTier string) {
	if manifest != nil && manifest.Permissions != nil {
		rawTier = strings.ToLower(strings.TrimSpace(manifest.Permissions.DatabaseTier))
		if manifest.Permissions.Privileged || slices.Contains(manifest.Permissions.APIScopes, contract.ScopeDBPrivileged) {
			return contract.DatabaseTierPrivileged, contract.DatabaseTierPrivileged
		}
		if rawTier != "" {
			return normalizeOperatorDatabaseTier(rawTier), rawTier
		}
	}
	if regEntry != nil && regEntry.Privileged {
		return contract.DatabaseTierPrivileged, contract.DatabaseTierPrivileged
	}
	if cfgTier, ok := lookupString(pluginCfg, "database_tier"); ok && cfgTier != "" {
		raw := strings.ToLower(strings.TrimSpace(cfgTier))
		return normalizeOperatorDatabaseTier(raw), raw
	}
	return "none", "none"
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

func buildContractManifestPermissions(pluginID string, manifest *model.Manifest, regEntry *registry.PluginEntry, runtimeName, dbTier, rawDBTier string) contract.ManifestPermissions {
	var scopes []string
	var hooks []string

	if manifest != nil {
		if manifest.Permissions != nil {
			scopes = append(scopes, manifest.Permissions.APIScopes...)
		}
		hooks = append(hooks, manifest.Hooks...)
	}
	if regEntry != nil {
		scopes = append(scopes, regEntry.Scopes...)
		if len(hooks) == 0 {
			hooks = append(hooks, regEntry.Hooks...)
		}
	}

	effectiveDBTier := rawDBTier
	if effectiveDBTier == "" {
		effectiveDBTier = dbTier
	}

	isolation := contract.IsolationNone
	if regEntry != nil && regEntry.LegacySharedDBOptIn {
		isolation = contract.IsolationShared
	} else if dbTier == "own_tables" || dbTier == contract.DatabaseTierPrivileged {
		isolation = contract.IsolationIsolated
	}

	return contract.ManifestPermissions{
		PluginID:       pluginID,
		Scopes:         scopes,
		DatabaseTier:   effectiveDBTier,
		IsolationLevel: isolation,
		StaticHooks:    hooks,
		LegacyFull:     runtimeName == registry.RuntimeRunner,
	}
}

func resolveOperatorReplicaCount(pluginCfg, manifestProps map[string]any, key string) int32 {
	if v, ok := lookupInt32(pluginCfg, key); ok {
		return v
	}
	if v, ok := lookupInt32(manifestProps, key); ok {
		return v
	}
	return 0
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

func lookupBool(m map[string]any, key string) (bool, bool) {
	raw, ok := lookupValue(m, key)
	if !ok {
		return false, false
	}
	b, ok := raw.(bool)
	return b, ok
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
