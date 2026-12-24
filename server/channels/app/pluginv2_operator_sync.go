// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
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
	if !pluginV2Enabled(ch.cfgSvc.Config()) {
		return nil
	}
	return ch.srv.PluginV2OperatorStore()
}

// syncPluginV2Operator tells the Operator which version of a plugin to run. That is the one in the file
// store, because this server may still have an older one. installed is for a plugin that is not there.
func (ch *Channels) syncPluginV2Operator(pluginID string, installed *model.Manifest) {
	store := ch.pluginV2OperatorStore()
	if store == nil || pluginID == "" {
		return
	}

	const attempts = 10
	err := gateway.ErrDesiredPluginChanged
	for i := 0; i < attempts && errors.Is(err, gateway.ErrDesiredPluginChanged); i++ {
		err = ch.updateOperatorDesiredPlugin(store, strings.ToLower(pluginID), installed)
	}
	if err != nil {
		ch.srv.Log().Error("Failed to mirror a plugin to the Plugin v2 operator store", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// syncPluginV2OperatorAfterFailedStart also publishes a plugin that is installed but did not start on
// this server. It may need its pod, and the pod gets the bundle from here.
func (ch *Channels) syncPluginV2OperatorAfterFailedStart(pluginID string, installErr *model.AppError) {
	if installErr.Id == "app.plugin.restart.app_error" {
		ch.syncPluginV2Operator(pluginID, nil)
	}
}

func (ch *Channels) updateOperatorDesiredPlugin(store gateway.OperatorBundleStore, pluginID string, installed *model.Manifest) error {
	ctx := context.Background()
	// This comes first, so that a change of anything read below makes UpsertPlugin fail.
	existing, err := findDesiredPlugin(ctx, store, pluginID)
	if err != nil {
		return err
	}
	manifest, bundle, err := ch.pluginFromFileStore(pluginID)
	if err != nil {
		return err
	}
	if manifest == nil {
		if installed == nil || (existing != nil && existing.BundleSHA256 != "") {
			return nil // the plugin is being removed
		}
		manifest = installed
	}

	ch.srv.InvalidatePluginV2ConsentCache(pluginID)
	desired := ch.buildOperatorDesiredPlugin(manifest, ch.isPluginDesiredEnabled(manifest), existing, len(bundle) > 0)
	if existing != nil {
		desired.Revision = existing.Revision
	}
	_, err = store.UpsertPlugin(ctx, desired, bundle)
	return err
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

// pluginFromFileStore returns nil if the file store does not have the plugin.
func (ch *Channels) pluginFromFileStore(pluginID string) (*model.Manifest, []byte, error) {
	bundlePath := getBundleStorePath(pluginID)
	exists, appErr := ch.srv.fileExists(bundlePath)
	if appErr != nil {
		return nil, nil, appErr
	}
	if !exists {
		return nil, nil, nil
	}
	bundle, err := ch.readFromFileStore(bundlePath)
	if err != nil {
		return nil, nil, err
	}
	if *ch.cfgSvc.Config().PluginSettings.RequirePluginSignature {
		signature, sigErr := ch.readFromFileStore(getSignatureStorePath(pluginID))
		if sigErr != nil {
			return nil, nil, sigErr
		}
		if err = ch.verifyPlugin(ch.srv.Log(), bytes.NewReader(bundle), bytes.NewReader(signature)); err != nil {
			return nil, nil, err
		}
	}
	manifest, err := manifestFromBundle(bundle)
	if err != nil {
		return nil, nil, err
	}
	if manifest.Id != pluginID {
		return nil, nil, fmt.Errorf("the bundle %s has the plugin %q", bundlePath, manifest.Id)
	}
	return manifest, bundle, nil
}

func (ch *Channels) readFromFileStore(path string) ([]byte, error) {
	r, appErr := ch.srv.fileReader(path)
	if appErr != nil {
		return nil, appErr
	}
	defer r.Close()
	return io.ReadAll(r)
}

// manifestFromBundle finds the manifest where extractPlugin does, without unpacking the rest.
func manifestFromBundle(bundle []byte) (*model.Manifest, error) {
	gz, err := gzip.NewReader(bytes.NewReader(bundle))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tmpDir, err := os.MkdirTemp("", "plugin-manifest")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	topFolders, filesAtTop := map[string]bool{}, false
	for tr := tar.NewReader(gz); ; {
		header, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nil, nextErr
		}
		name := strings.TrimPrefix(path.Clean("/"+header.Name), "/")
		if name == "" || (header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir) {
			continue
		}
		top, rest, nested := strings.Cut(name, "/")
		if nested || header.Typeflag == tar.TypeDir {
			topFolders[top] = true
		} else {
			filesAtTop = true
			rest = top
		}
		if header.Typeflag != tar.TypeReg || !slices.Contains([]string{"plugin.json", "plugin.yaml", "plugin.yml"}, rest) {
			continue
		}
		dir := filepath.Join(tmpDir, "top")
		if nested {
			dir = filepath.Join(tmpDir, "folder")
		}
		content, readErr := io.ReadAll(tr)
		if readErr != nil {
			return nil, readErr
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(dir, rest), content, 0600); err != nil {
			return nil, err
		}
	}

	dir := filepath.Join(tmpDir, "top")
	if len(topFolders) == 1 && !filesAtTop {
		dir = filepath.Join(tmpDir, "folder")
	}
	manifest, _, err := model.FindManifest(dir)
	return manifest, err
}

func findDesiredPlugin(ctx context.Context, store gateway.OperatorBundleStore, pluginID string) (*gateway.DesiredPlugin, error) {
	resp, err := store.ListDesiredPlugins(ctx)
	if err != nil {
		return nil, err
	}
	for i := range resp.Plugins {
		if strings.EqualFold(resp.Plugins[i].PluginID, pluginID) {
			return &resp.Plugins[i], nil
		}
	}
	return nil, nil
}

func (ch *Channels) buildOperatorDesiredPlugin(manifest *model.Manifest, enabled bool, existing *gateway.DesiredPlugin, hasNewBundle bool) gateway.DesiredPlugin {
	pluginID := strings.ToLower(strings.TrimSpace(manifest.Id))

	pluginCfg := ch.operatorPluginSettings(manifest)

	// The registry may still have the entry of another version, so only the manifest counts.
	protocolVersion, runtimeName := 1, registry.RuntimeRunner
	if manifest.IsV2() {
		protocolVersion, runtimeName = max(manifest.ProtocolVersion, 2), registry.RuntimeNative
	}
	perms := ch.operatorPermissions(manifest)
	permissionsSHA256 := perms.PermissionsSHA256()

	// Consent and privileged approvals are strictly decided by the consent evaluator
	// backed by plugin_approvals (never by PluginSettings config keys or manifest self-approval).
	consentApproved := false
	privilegedApproved := false
	if eval := ch.srv.PluginV2ConsentEvaluator(); eval != nil {
		dec := eval.Evaluate(contract.SurfaceSystemConsole, perms)
		if dec.Allowed {
			consentApproved = true
			privilegedApproved = dec.RequiredTier == contract.TierPrivileged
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
		DatabaseAccess:     perms.DatabaseAccess,
		PrivilegedApproved: privilegedApproved,
		Replicas:           replicas,
		MaxReplicas:        maxReplicas,
		Hooks:              perms.StaticHooks,
		HookFailPolicies:   perms.HookFailPolicies,
		EgressHosts:        slices.Sorted(slices.Values(perms.EgressHosts)),
		CoreMetrics:        perms.CoreMetrics,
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

func (ch *Channels) operatorPluginSettings(manifest *model.Manifest) map[string]any {
	pluginID := strings.ToLower(strings.TrimSpace(manifest.Id))
	plugins := ch.cfgSvc.Config().PluginSettings.Plugins
	pluginCfg, ok := plugins[pluginID]
	if !ok {
		pluginCfg = plugins[manifest.Id]
	}
	return pluginCfg
}

// operatorPermissions returns the permissions of a plugin that the Operator runs, which are those
// that Core sends to it. A v1 plugin has no scopes, so in the runner it gets the whole API.
func (ch *Channels) operatorPermissions(manifest *model.Manifest) contract.ManifestPermissions {
	if manifest.IsV2() {
		return ManifestPermissionsFromModel(manifest)
	}
	entry := registry.PluginEntry{PluginID: strings.ToLower(strings.TrimSpace(manifest.Id))}
	// After a downgrade the entry can still be the native version's. The Operator replaces it, and an
	// approval must survive that.
	if regEntry := ch.pluginV2RegistryEntry(entry.PluginID); regEntry != nil && regEntry.IsRunner() {
		entry = *regEntry
	}
	entry.Placement, entry.Runtime = registry.PlacementRemote, registry.RuntimeRunner
	fromManifest := ManifestPermissionsFromModel(manifest)
	// The Operator copies the hooks of a plugin that was installed in Mattermost from here.
	if len(fromManifest.StaticHooks) > 0 || entry.ManagedBy == "console" {
		entry.Hooks, entry.HookFailPolicies = fromManifest.StaticHooks, fromManifest.HookFailPolicies
	}
	return manifestPermissionsFromRegistryEntry(&entry)
}

// syncPluginV2OperatorOnApprovalChange refreshes a plugin's desired state in the
// Operator store after an admin approves or revokes its permissions.
func (ch *Channels) syncPluginV2OperatorOnApprovalChange(pluginID string) {
	if ch.pluginV2OperatorStore() == nil {
		return
	}
	var installed *model.Manifest
	if rt := ch.GetPluginRuntime(); rt != nil {
		if bundle := rt.installedBundle(strings.ToLower(pluginID)); bundle != nil {
			installed = bundle.Manifest
		}
	}
	ch.syncPluginV2Operator(pluginID, installed)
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
