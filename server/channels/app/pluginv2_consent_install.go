// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func pluginV2SnapshotFromManifest(manifest *model.Manifest) contract.PermissionSnapshot {
	snapshot := contract.PermissionSnapshot{Permissions: ManifestPermissionsFromModel(manifest)}
	if manifest == nil {
		return snapshot
	}
	snapshot.Name = manifest.Name
	snapshot.Version = manifest.Version
	if manifest.Permissions != nil && len(manifest.Permissions.Justifications) > 0 {
		snapshot.Justifications = make(map[string]string, len(manifest.Permissions.Justifications))
		for key, text := range manifest.Permissions.Justifications {
			snapshot.Justifications[key] = strings.TrimSpace(text)
		}
	}
	return snapshot
}

// installedPluginV2Permissions returns what an installed plugin may do. ok is false for a v1 plugin
// that needs no approval.
func (ch *Channels) installedPluginV2Permissions(manifest *model.Manifest) (permissions contract.ManifestPermissions, ok bool) {
	if entry := ch.pluginV2RegistryEntry(manifest.Id); entry != nil && entry.IsRunner() {
		return manifestPermissionsFromRegistryEntry(entry), true
	}
	if usesPluginV2Permissions(manifest) {
		return ManifestPermissionsFromModel(manifest), true
	}
	return contract.ManifestPermissions{}, false
}

// validatePluginV2Justifications refuses a v2 manifest that does not say why it needs its permissions.
func validatePluginV2Justifications(manifest *model.Manifest) error {
	if !manifest.IsV2() {
		return nil
	}
	if err := manifest.Permissions.ValidateJustifications(); err != nil {
		return model.NewAppError("validatePluginV2Justifications", "app.plugin.justification_invalid.app_error", map[string]any{
			"Min": model.PluginJustificationMinRunes,
			"Max": model.PluginJustificationMaxRunes,
		}, "", http.StatusBadRequest).Wrap(err)
	}
	snapshot := pluginV2SnapshotFromManifest(manifest)
	if missing := contract.MissingJustifications(snapshot.Permissions, snapshot.Justifications); len(missing) > 0 {
		return model.NewAppError("validatePluginV2Justifications", "app.plugin.justification_missing.app_error", map[string]any{
			"Keys": strings.Join(missing, ", "),
		}, "", http.StatusBadRequest)
	}
	if unknown := contract.UnknownJustifications(snapshot.Permissions, snapshot.Justifications); len(unknown) > 0 {
		return model.NewAppError("validatePluginV2Justifications", "app.plugin.justification_unknown.app_error", map[string]any{
			"Keys": strings.Join(unknown, ", "),
		}, "", http.StatusBadRequest)
	}
	return nil
}

// requestPluginV2Approval records that a refused upgrade waits for approval.
func (ch *Channels) requestPluginV2Approval(manifest *model.Manifest) {
	eval := ch.srv.PluginV2ConsentEvaluator()
	if eval == nil {
		return
	}
	snapshot, _ := ch.pluginV2SnapshotForReview(manifest)
	err := eval.Store().SaveRequest(context.Background(), contract.ApprovalRecord{
		PluginID:          manifest.Id,
		PermissionsSHA256: snapshot.Permissions.PermissionsSHA256(),
		Tier:              contract.ClassifyRiskTier(snapshot.Permissions),
		IsolationLevel:    snapshot.Permissions.IsolationLevel,
		PluginName:        snapshot.Name,
		PluginVersion:     snapshot.Version,
		Permissions:       snapshot.Permissions,
		Justifications:    snapshot.Justifications,
	})
	if err != nil {
		ch.srv.Log().Error("Failed to record that a plugin upgrade waits for approval", mlog.String("plugin_id", manifest.Id), mlog.Err(err))
	}
}

func (ch *Channels) clearPluginV2ApprovalRequests(pluginID string) {
	eval := ch.srv.PluginV2ConsentEvaluator()
	if eval == nil {
		return
	}
	if err := eval.Store().ClearRequests(context.Background(), pluginID); err != nil {
		ch.srv.Log().Error("Failed to clear plugin versions that wait for approval", mlog.String("plugin_id", pluginID), mlog.Err(err))
	}
}

// checkPluginV2Consent refuses a plugin that an admin has not approved. Pass the installed
// manifest when this is an upgrade.
func (ch *Channels) checkPluginV2Consent(manifest, installed *model.Manifest, where string) error {
	if !usesPluginV2Permissions(manifest) {
		return nil
	}
	snapshot, _ := ch.pluginV2SnapshotForReview(manifest)
	return ch.checkPluginV2Permissions(snapshot, installed, where)
}

func (ch *Channels) checkPluginV2Permissions(snapshot contract.PermissionSnapshot, installed *model.Manifest, where string) error {
	dec := ch.srv.evaluatePluginV2Permissions(contract.SurfaceSystemConsole, snapshot)
	if dec.Allowed {
		return nil
	}

	pluginID := snapshot.Permissions.PluginID
	if dec.Reason == contract.ReasonPrivilegedDisabled {
		return model.NewAppError(where, "api.plugin.approval.privileged_disabled.app_error", nil, "plugin_id="+pluginID, http.StatusForbidden)
	}

	name := cmp.Or(snapshot.Name, pluginID)
	details := fmt.Sprintf("plugin %q requires %s tier approval (permissions_sha256=%s): %s",
		pluginID, dec.RequiredTier, snapshot.Permissions.PermissionsSHA256(), dec.Reason)
	var appErr *model.AppError
	if installed == nil {
		appErr = model.NewAppError(where, "app.plugin.consent_required.app_error", map[string]any{
			"Name": name, "Version": snapshot.Version,
		}, details, http.StatusForbidden)
	} else {
		appErr = model.NewAppError(where, "app.plugin.consent_required_upgrade.app_error", map[string]any{
			"Name": name, "Version": snapshot.Version, "InstalledVersion": installed.Version,
		}, details, http.StatusForbidden)
	}
	appErr.Props = model.StringMap{
		model.PluginConsentPropPluginID:      pluginID,
		model.PluginConsentPropPluginName:    name,
		model.PluginConsentPropPluginVersion: snapshot.Version,
	}
	return appErr
}
