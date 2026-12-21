// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

// ApprovePluginV2FromOperatorCR records a "gitops" approval when an Operator
// CustomResource's spec.permissionsSha256 matches the manifest hash. Core never
// trusts the CR's hash: it computes the hash from the installed manifest itself.
func (a *App) ApprovePluginV2FromOperatorCR(_ context.Context, manifest *model.Manifest, crPermissionsSHA256 string, privilegedApproved bool) *model.AppError {
	if manifest == nil || strings.TrimSpace(manifest.Id) == "" {
		return model.NewAppError("ApprovePluginV2FromOperatorCR", "api.plugin.approval.missing_plugin_id.app_error", nil, "", http.StatusBadRequest)
	}
	mp := ManifestPermissionsFromModel(manifest)
	computedSHA := mp.PermissionsSHA256()
	crSHA := strings.ToLower(strings.TrimSpace(crPermissionsSHA256))
	if crSHA == "" || crSHA != computedSHA {
		return model.NewAppError(
			"ApprovePluginV2FromOperatorCR",
			"api.plugin.approval.cr_hash_mismatch.app_error",
			map[string]any{"Id": manifest.Id, "Expected": computedSHA, "Got": crSHA},
			fmt.Sprintf("CR permissions_sha256 %q does not match Core computed manifest hash %q", crSHA, computedSHA),
			http.StatusForbidden,
		)
	}

	privileged := contract.IsPrivilegedManifest(mp)
	if privileged {
		if a.Config() != nil && !model.SafeDereference(a.Config().PluginSettings.AllowPrivilegedPlugins) {
			return model.NewAppError("ApprovePluginV2FromOperatorCR", "api.plugin.approval.privileged_disabled.app_error", map[string]any{
				"Id": manifest.Id,
			}, "privileged plugins are disabled by PluginSettings.AllowPrivilegedPlugins", http.StatusForbidden)
		}
		if !privilegedApproved {
			return model.NewAppError("ApprovePluginV2FromOperatorCR", "api.plugin.approval.privileged_ack_required.app_error", map[string]any{
				"Id":                manifest.Id,
				"PrivilegedWarning": contract.PrivilegedConsentWarning,
			}, "privileged plugin CR must set spec.privilegedApproved=true", http.StatusForbidden)
		}
	}

	rec := contract.ApprovalRecord{
		PluginID:               manifest.Id,
		PermissionsSHA256:      computedSHA,
		State:                  contract.ApprovalStateApproved,
		Tier:                   contract.ClassifyRiskTier(mp),
		IsolationLevel:         mp.IsolationLevel,
		ApprovedBy:             "gitops-operator",
		ApprovedAt:             time.Now().UTC(),
		GrantedScopes:          mp.Scopes,
		PrivilegedAcknowledged: privilegedApproved,
		ApprovalSource:         "gitops",
	}
	if err := a.ApprovePluginV2Permissions(rec); err != nil {
		return model.NewAppError("ApprovePluginV2FromOperatorCR", "app.plugin.approvals.save.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	a.Srv().InvalidatePluginV2ConsentCache(manifest.Id, true)
	return nil
}
