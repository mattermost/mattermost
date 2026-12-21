// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/hex"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

// ListPluginV2Approvals returns consent approval status for all installed or registered
// Plugin v2 plugins as well as any persisted approval records.
func (a *App) ListPluginV2Approvals(ctx context.Context) ([]*model.PluginV2ApprovalStatus, *model.AppError) {
	if err := a.Srv().ensurePluginV2Services(); err != nil {
		return nil, model.NewAppError("ListPluginV2Approvals", "app.plugin.approvals.unavailable.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	eval := a.Srv().PluginV2ConsentEvaluator()
	if eval == nil {
		return nil, model.NewAppError("ListPluginV2Approvals", "app.plugin.approvals.unavailable.app_error", nil, "consent evaluator not initialized", http.StatusInternalServerError)
	}

	allRecs, err := eval.ListAllApprovals(ctx)
	if err != nil {
		return nil, model.NewAppError("ListPluginV2Approvals", "app.plugin.approvals.list.app_error", nil, err.Error(), http.StatusInternalServerError)
	}

	recsByPlugin := make(map[string][]contract.ApprovalRecord)
	for _, rec := range allRecs {
		recsByPlugin[rec.PluginID] = append(recsByPlugin[rec.PluginID], rec)
	}

	now := time.Now().UTC()
	out := make([]*model.PluginV2ApprovalStatus, 0)
	seenPlugin := make(map[string]bool)
	seenKey := make(map[string]bool)

	addInstalled := func(plugins []*model.PluginInfo, active bool) {
		for _, m := range plugins {
			if m == nil || (!m.IsV2() && m.Permissions == nil) || seenPlugin[m.Id] {
				continue
			}
			mp := ManifestPermissionsFromModel(&m.Manifest)
			st := buildPluginV2ApprovalStatus(eval, mp, m.Name, m.Version, true, active, recsByPlugin[m.Id], now)
			out = append(out, st)
			seenPlugin[m.Id] = true
			seenKey[m.Id+":"+st.PermissionsSHA256] = true
		}
	}
	if pluginsResp, appErr := a.GetPlugins(); appErr == nil && pluginsResp != nil {
		addInstalled(pluginsResp.Active, true)
		addInstalled(pluginsResp.Inactive, false)
	}

	if reg := a.Srv().PluginV2Registry(); reg != nil {
		for _, entry := range reg.List() {
			if entry == nil || seenPlugin[entry.PluginID] {
				continue
			}
			mp := manifestPermissionsFromRegistryEntry(entry)
			st := buildPluginV2ApprovalStatus(eval, mp, entry.PluginID, "", false, len(entry.Endpoints) > 0, recsByPlugin[entry.PluginID], now)
			out = append(out, st)
			seenPlugin[entry.PluginID] = true
			seenKey[entry.PluginID+":"+st.PermissionsSHA256] = true
		}
	}

	for _, rec := range allRecs {
		key := rec.PluginID + ":" + rec.PermissionsSHA256
		if seenKey[key] {
			continue
		}
		seenKey[key] = true
		out = append(out, buildOrphanedApprovalStatus(rec, now))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		if out[i].Installed != out[j].Installed {
			return out[i].Installed
		}
		return out[i].PermissionsSHA256 < out[j].PermissionsSHA256
	})

	return out, nil
}

// ApprovePluginV2PermissionsFromAPI validates and persists an admin consent approval request.
func (a *App) ApprovePluginV2PermissionsFromAPI(ctx context.Context, pluginID, approvedBy string, req *model.PluginV2ApproveRequest) (*model.PluginV2ApprovalStatus, *model.AppError) {
	if pluginID == "" {
		return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "api.plugin.approval.missing_plugin_id.app_error", nil, "", http.StatusBadRequest)
	}
	if req == nil {
		req = &model.PluginV2ApproveRequest{}
	}

	if err := a.Srv().ensurePluginV2Services(); err != nil {
		return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "app.plugin.approvals.unavailable.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	eval := a.Srv().PluginV2ConsentEvaluator()
	if eval == nil {
		return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "app.plugin.approvals.unavailable.app_error", nil, "consent evaluator not initialized", http.StatusInternalServerError)
	}

	var (
		installedManifest *model.Manifest
		installedActive   bool
		mp                contract.ManifestPermissions
		hasManifest       bool
	)

	if pluginsResp, appErr := a.GetPlugins(); appErr == nil && pluginsResp != nil {
		isTarget := func(m *model.PluginInfo) bool { return m != nil && m.Id == pluginID }
		if i := slices.IndexFunc(pluginsResp.Active, isTarget); i >= 0 {
			installedManifest = &pluginsResp.Active[i].Manifest
			installedActive = true
		} else if i := slices.IndexFunc(pluginsResp.Inactive, isTarget); i >= 0 {
			installedManifest = &pluginsResp.Inactive[i].Manifest
		}
	}

	if installedManifest != nil {
		mp = ManifestPermissionsFromModel(installedManifest)
		hasManifest = true
	} else if reg := a.Srv().PluginV2Registry(); reg != nil {
		if entry, ok := reg.Get(pluginID); ok && entry != nil {
			mp = manifestPermissionsFromRegistryEntry(entry)
			installedActive = len(entry.Endpoints) > 0
			hasManifest = true
		}
	}

	sha := strings.TrimSpace(req.PermissionsSHA256)
	var (
		tier       contract.RiskTier
		isolation  contract.IsolationLevel
		privileged bool
	)

	if hasManifest && (sha == "" || sha == mp.PermissionsSHA256()) {
		sha = mp.PermissionsSHA256()
		tier = contract.ClassifyRiskTier(mp)
		isolation = mp.IsolationLevel
		privileged = contract.IsPrivilegedManifest(mp)
	} else {
		if !isValidSHA256Hex(sha) {
			return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "api.plugin.approval.invalid_sha.app_error", nil, "permissions_sha256 must be a valid 64-character hex SHA-256 digest", http.StatusBadRequest)
		}
		var err *model.AppError
		tier, err = parseRiskTier(req.Tier)
		if err != nil {
			return nil, err
		}
		isolation, err = parseIsolationLevel(req.IsolationLevel)
		if err != nil {
			return nil, err
		}
		privileged = tier == contract.TierCritical && isolation == contract.IsolationShared
	}

	if privileged {
		if a.Config() != nil && !model.SafeDereference(a.Config().PluginSettings.AllowPrivilegedPlugins) {
			return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "api.plugin.approval.privileged_disabled.app_error", map[string]any{
				"Id": pluginID,
			}, "privileged plugins are disabled by PluginSettings.AllowPrivilegedPlugins", http.StatusForbidden)
		}
		if !req.PrivilegedAcknowledged {
			return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "api.plugin.approval.privileged_ack_required.app_error", map[string]any{
				"Id":                pluginID,
				"PrivilegedWarning": contract.PrivilegedConsentWarning,
			}, contract.PrivilegedConsentWarning, http.StatusBadRequest)
		}
	}

	now := time.Now().UTC()
	rec := contract.ApprovalRecord{
		PluginID:               pluginID,
		PermissionsSHA256:      sha,
		State:                  contract.ApprovalStateApproved,
		Tier:                   tier,
		IsolationLevel:         isolation,
		ApprovedBy:             approvedBy,
		ApprovedAt:             now,
		Revoked:                false,
		PrivilegedAcknowledged: req.PrivilegedAcknowledged,
		ApprovalSource:         "system_console",
	}
	if req.ExpiresAt > 0 {
		rec.ExpiresAt = time.UnixMilli(req.ExpiresAt).UTC()
	}

	if err := a.ApprovePluginV2Permissions(rec); err != nil {
		return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "app.plugin.approvals.save.app_error", nil, err.Error(), http.StatusInternalServerError)
	}
	a.Srv().InvalidatePluginV2ConsentCache(pluginID, true)

	recs, err := eval.ListApprovals(ctx, pluginID)
	if err != nil {
		return nil, model.NewAppError("ApprovePluginV2PermissionsFromAPI", "app.plugin.approvals.list.app_error", nil, err.Error(), http.StatusInternalServerError)
	}

	if hasManifest && sha == mp.PermissionsSHA256() {
		name := pluginID
		version := ""
		installed := false
		if installedManifest != nil {
			name = installedManifest.Name
			version = installedManifest.Version
			installed = true
		}
		return buildPluginV2ApprovalStatus(eval, mp, name, version, installed, installedActive, recs, time.Now().UTC()), nil
	}

	return buildOrphanedApprovalStatus(rec, time.Now().UTC()), nil
}

func buildPluginV2ApprovalStatus(
	eval *contract.ConsentEvaluator,
	mp contract.ManifestPermissions,
	name string,
	version string,
	installed bool,
	active bool,
	recs []contract.ApprovalRecord,
	now time.Time,
) *model.PluginV2ApprovalStatus {
	tier := contract.ClassifyRiskTier(mp)
	sha := mp.PermissionsSHA256()
	privileged := contract.IsPrivilegedManifest(mp)
	dec := eval.Evaluate(contract.SurfaceSystemConsole, mp)

	scopes := make([]string, len(mp.Scopes))
	copy(scopes, mp.Scopes)
	sort.Strings(scopes)

	st := &model.PluginV2ApprovalStatus{
		PluginID:           mp.PluginID,
		Name:               name,
		Version:            version,
		Installed:          installed,
		Active:             active,
		RiskTier:           string(tier),
		PermissionsSHA256:  sha,
		DatabaseTier:       mp.DatabaseTier,
		IsolationLevel:     string(mp.IsolationLevel),
		Scopes:             scopes,
		Privileged:         privileged,
		PrivilegedWarning:  dec.PrivilegedWarning,
		Allowed:            dec.Allowed,
		RequiresReapproval: dec.RequiresReapproval,
		Reason:             dec.Reason,
		ApprovalState:      model.PluginV2ApprovalStatePending,
	}

	var matched *contract.ApprovalRecord
	for i := range recs {
		if recs[i].PermissionsSHA256 == sha {
			r := recs[i]
			matched = &r
			break
		}
	}

	if matched != nil {
		st.ApprovedBy = matched.ApprovedBy
		if !matched.ApprovedAt.IsZero() {
			st.ApprovedAt = matched.ApprovedAt.UnixMilli()
		}
		if !matched.ExpiresAt.IsZero() {
			st.ExpiresAt = matched.ExpiresAt.UnixMilli()
		}
		st.Revoked = matched.Revoked
		st.PrivilegedAcknowledged = matched.PrivilegedAcknowledged

		switch {
		case matched.Revoked:
			st.ApprovalState = model.PluginV2ApprovalStateRevoked
		case !matched.IsValidAt(now):
			st.ApprovalState = model.PluginV2ApprovalStateExpired
		case privileged && !matched.PrivilegedAcknowledged:
			st.ApprovalState = model.PluginV2ApprovalStatePending
		default:
			st.ApprovalState = model.PluginV2ApprovalStateApproved
		}
	} else if dec.Allowed && dec.Reason == "standard_tier_auto_allowed" {
		st.ApprovalState = model.PluginV2ApprovalStateAutoAllowed
	}

	return st
}

func buildOrphanedApprovalStatus(rec contract.ApprovalRecord, now time.Time) *model.PluginV2ApprovalStatus {
	privileged := rec.Tier == contract.TierCritical && rec.IsolationLevel == contract.IsolationShared
	warning := ""
	if privileged {
		warning = contract.PrivilegedConsentWarning
	}

	state := model.PluginV2ApprovalStateApproved
	allowed := true
	switch {
	case rec.Revoked:
		state = model.PluginV2ApprovalStateRevoked
		allowed = false
	case !rec.IsValidAt(now):
		state = model.PluginV2ApprovalStateExpired
		allowed = false
	case privileged && !rec.PrivilegedAcknowledged:
		state = model.PluginV2ApprovalStatePending
		allowed = false
	}

	st := &model.PluginV2ApprovalStatus{
		PluginID:               rec.PluginID,
		Name:                   rec.PluginID,
		Installed:              false,
		Active:                 false,
		RiskTier:               string(rec.Tier),
		PermissionsSHA256:      rec.PermissionsSHA256,
		IsolationLevel:         string(rec.IsolationLevel),
		Scopes:                 []string{},
		Privileged:             privileged,
		PrivilegedWarning:      warning,
		ApprovalState:          state,
		Allowed:                allowed,
		RequiresReapproval:     !allowed,
		ApprovedBy:             rec.ApprovedBy,
		Revoked:                rec.Revoked,
		PrivilegedAcknowledged: rec.PrivilegedAcknowledged,
	}
	if !rec.ApprovedAt.IsZero() {
		st.ApprovedAt = rec.ApprovedAt.UnixMilli()
	}
	if !rec.ExpiresAt.IsZero() {
		st.ExpiresAt = rec.ExpiresAt.UnixMilli()
	}
	return st
}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func parseRiskTier(raw string) (contract.RiskTier, *model.AppError) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(contract.TierElevated):
		return contract.TierElevated, nil
	case string(contract.TierStandard):
		return contract.TierStandard, nil
	case string(contract.TierCritical):
		return contract.TierCritical, nil
	default:
		return "", model.NewAppError("parseRiskTier", "api.plugin.approval.invalid_tier.app_error", nil, "invalid risk tier", http.StatusBadRequest)
	}
}

func parseIsolationLevel(raw string) (contract.IsolationLevel, *model.AppError) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(contract.IsolationNone):
		return contract.IsolationNone, nil
	case string(contract.IsolationIsolated):
		return contract.IsolationIsolated, nil
	case string(contract.IsolationShared):
		return contract.IsolationShared, nil
	default:
		return "", model.NewAppError("parseIsolationLevel", "api.plugin.approval.invalid_isolation.app_error", nil, "invalid isolation level", http.StatusBadRequest)
	}
}
