// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func pluginStateName(state int) string {
	switch state {
	case model.PluginStateNotRunning:
		return "not_running"
	case model.PluginStateStarting:
		return "starting"
	case model.PluginStateRunning:
		return "running"
	case model.PluginStateFailedToStart:
		return "failed_to_start"
	case model.PluginStateFailedToStayRunning:
		return "failed_to_stay_running"
	case model.PluginStateStopping:
		return "stopping"
	default:
		return "unknown"
	}
}

// pluginDatabaseAccess returns what a plugin may do with the database. approval is nil if the plugin
// needs none.
func pluginDatabaseAccess(manifest *model.Manifest, regEntry *registry.PluginEntry, approval *model.PluginV2ApprovalStatus) (access string, isolation string, privileged bool, privilegedApproved bool) {
	if regEntry != nil {
		access = regEntry.DatabaseAccess
		privileged = regEntry.Privileged
	}
	if manifest != nil && manifest.Permissions != nil {
		access = cmp.Or(strings.TrimSpace(manifest.Permissions.DatabaseAccess), access)
		privileged = privileged || manifest.Permissions.Privileged
	}
	privileged = privileged || access == contract.DatabaseAccessAllTables
	isolation = string(databaseIsolation(access, privileged))
	if approval != nil {
		privileged = privileged || approval.RiskTier == string(contract.TierPrivileged)
		privilegedApproved = privileged && approval.Allowed
	}
	return access, isolation, privileged, privilegedApproved
}

// pluginV2Approval returns the approval of the permissions a plugin has now, as the System Console
// shows it, or nil if the plugin needs none.
func (a *App) pluginV2Approval(ctx context.Context, e *pluginCatalogEntry) (*model.PluginV2ApprovalStatus, error) {
	var mp contract.ManifestPermissions
	mode2 := ResolvePluginPlacement(e.manifest, e.regEntry) == PluginMode2RemoteRunner
	switch {
	case usesPluginV2Permissions(e.manifest) && !mode2:
		mp = ManifestPermissionsFromModel(e.manifest)
	case e.regEntry != nil:
		mp = manifestPermissionsFromRegistryEntry(e.regEntry)
	default:
		return nil, nil
	}
	if err := a.Srv().ensurePluginV2Services(); err != nil {
		return nil, err
	}
	eval := a.Srv().PluginV2ConsentEvaluator()
	recs, err := eval.ListApprovals(ctx, mp.PluginID)
	if err != nil {
		return nil, err
	}
	return buildPluginV2ApprovalStatus(eval, mp, "", "", true, false, recs, time.Now().UTC()), nil
}

// SuspendPluginFiltersLocal immediately suspends active fail-closed hook filters for pluginID.
// Intended for `mmctl plugin filters suspend --local <plugin-id>` break-glass recovery.
func (a *App) SuspendPluginFiltersLocal(pluginID string) (*model.PluginFilterSuspendResponse, error) {
	id := strings.ToLower(strings.TrimSpace(pluginID))
	if id == "" {
		return nil, model.NewAppError("SuspendPluginFiltersLocal", "api.context.invalid_url_param.app_error", map[string]any{"Name": "plugin_id"}, "", http.StatusBadRequest)
	}

	suspended, err := a.suspendPluginFilters(id)

	a.Srv().Log().Warn("Break-glass local suspension of fail-closed plugin filters executed",
		mlog.String("plugin_id", id),
		mlog.Int("suspended_filters", suspended),
	)

	resp := &model.PluginFilterSuspendResponse{PluginId: id, SuspendedFilters: suspended}
	if err != nil {
		resp.Warning = err.Error()
	}
	return resp, nil
}

// suspendPluginFilters returns an error if the suspension may not reach the other servers or
// survive a restart.
func (a *App) suspendPluginFilters(id string) (int, error) {
	if !pluginV2Enabled(a.Config()) {
		return 0, nil
	}
	if err := a.Srv().ensurePluginV2Services(); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var closedHooks []string
	if rt := a.ch.GetPluginRuntime(); rt != nil {
		closedHooks = rt.V2().closedRequiredHooks(id)
	}
	suspended, err := a.Srv().PluginV2FilterStore().SuspendClosedFilters(ctx, id, closedHooks...)
	if err != nil {
		a.Srv().Log().Error("A filter suspension may not reach the other servers or survive a restart",
			mlog.String("plugin_id", id), mlog.Err(err))
	}
	return suspended, err
}

// resumePluginV2Filters ends a break-glass suspension when an admin enables the plugin again.
func (ch *Channels) resumePluginV2Filters(id string) {
	fs := ch.srv.PluginV2FilterStore()
	if fs == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := fs.ResumeForPlugin(ctx, id); err != nil {
		ch.srv.Log().Error("Resumed filters may stay suspended on other servers or after a restart",
			mlog.String("plugin_id", id), mlog.Err(err))
	}
}

// BreakGlassDisablePlugin disables a plugin via the local break-glass path:
// it immediately deactivates all Plugin v2 FilterStore entries for the plugin
// (stopping fail-closed hooks even if pods are crash-looping) before persisting
// the disabled state in config and deactivating the plugin runtime.
func (a *App) BreakGlassDisablePlugin(pluginID string) error {
	id := strings.ToLower(strings.TrimSpace(pluginID))
	if id == "" {
		return model.NewAppError("BreakGlassDisablePlugin", "api.context.invalid_url_param.app_error", map[string]any{"Name": "plugin_id"}, "", http.StatusBadRequest)
	}

	suspended, _ := a.suspendPluginFilters(id)
	if fs := a.Srv().PluginV2FilterStore(); fs != nil {
		fs.DeactivateForPlugin(id)
	}
	if rt := a.ch.GetPluginRuntime(); rt != nil && rt.V2() != nil {
		rt.V2().Deactivate(id)
	}

	a.Srv().Log().Warn("Break-glass local plugin disable executed",
		mlog.String("plugin_id", id),
		mlog.Int("suspended_closed_filters", suspended),
	)

	if err := a.DisablePlugin(id); err != nil {
		if err.StatusCode == http.StatusNotFound && suspended > 0 {
			return nil
		}
		return err
	}
	return nil
}

type pluginCatalogEntry struct {
	id       string
	manifest *model.Manifest
	regEntry *registry.PluginEntry
	v2State  *v2PluginSnapshot
	v1Status *model.PluginStatus
}

type v2PluginSnapshot struct {
	mode      PluginMode
	manifest  *model.Manifest
	state     int
	lastError string
	endpoints []string
}

func (r *V2PluginRuntime) snapshotDiagnostics() map[string]*v2PluginSnapshot {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make(map[string]*v2PluginSnapshot, len(r.plugins))
	for id, mp := range r.plugins {
		snap := &v2PluginSnapshot{
			mode:      mp.mode,
			manifest:  mp.manifest,
			state:     mp.state,
			lastError: mp.lastError,
		}
		if mp.bundle != nil && strings.HasPrefix(mp.bundle.Path, remoteBundlePrefix) {
			snap.manifest = nil // a stand-in without the plugin's permissions
		}
		switch {
		case mp.resolver != nil:
			snap.endpoints = mp.resolver.Endpoints()
		case mp.pluginSock != "":
			snap.endpoints = []string{"unix://" + mp.pluginSock}
		}
		out[id] = snap
	}
	return out
}

func (a *App) collectPluginCatalog(filterID string) []*pluginCatalogEntry {
	filterID = strings.ToLower(strings.TrimSpace(filterID))
	byID := make(map[string]*pluginCatalogEntry)

	ensure := func(id string) *pluginCatalogEntry {
		norm := strings.ToLower(strings.TrimSpace(id))
		if norm == "" {
			return nil
		}
		if filterID != "" && norm != filterID {
			return nil
		}
		e, ok := byID[norm]
		if !ok {
			e = &pluginCatalogEntry{id: norm}
			byID[norm] = e
		}
		return e
	}

	if env := a.ch.GetPluginsEnvironment(); env != nil {
		if avail, err := env.Available(); err == nil {
			for _, b := range avail {
				if b == nil || b.Manifest == nil {
					continue
				}
				if e := ensure(b.Manifest.Id); e != nil {
					e.manifest = b.Manifest
				}
			}
		}
		if statuses, err := env.Statuses(); err == nil {
			for _, st := range statuses {
				if st == nil {
					continue
				}
				if e := ensure(st.PluginId); e != nil {
					e.v1Status = st
				}
			}
		}
	}

	if reg := a.Srv().PluginV2Registry(); reg != nil {
		for _, re := range reg.List() {
			if re == nil {
				continue
			}
			if e := ensure(re.PluginID); e != nil {
				cp := *re
				e.regEntry = &cp
			}
		}
	}

	if rt := a.ch.GetPluginRuntime(); rt != nil && rt.V2() != nil {
		for id, snap := range rt.V2().snapshotDiagnostics() {
			if e := ensure(id); e != nil {
				e.v2State = snap
				if e.manifest == nil && snap.manifest != nil {
					e.manifest = snap.manifest
				}
			}
		}
	}

	entries := make([]*pluginCatalogEntry, 0, len(byID))
	for _, e := range byID {
		entries = append(entries, e)
	}
	slices.SortFunc(entries, func(a, b *pluginCatalogEntry) int { return strings.Compare(a.id, b.id) })
	return entries
}

// GetPluginV2Diagnostics returns per-plugin v2 runtime diagnostics (mode, runtime,
// database access, endpoints, filter counts, and health).
func (a *App) GetPluginV2Diagnostics(pluginID string) ([]*model.PluginV2Diagnostic, error) {
	entries := a.collectPluginCatalog(pluginID)
	cfg := a.Config()
	fs := a.Srv().PluginV2FilterStore()
	rt := a.ch.GetPluginRuntime()
	out := make([]*model.PluginV2Diagnostic, 0, len(entries))
	for _, e := range entries {
		mode := ResolvePluginPlacement(e.manifest, e.regEntry)
		if rt != nil {
			mode = rt.V2().effectiveMode(e.manifest, e.regEntry, e.manifest != nil)
		}
		if e.v2State != nil {
			mode = e.v2State.mode
		}

		name := e.id
		version := ""
		protoVer := 1
		runtimeName := ""
		if e.manifest != nil {
			if e.manifest.Name != "" {
				name = e.manifest.Name
			}
			version = e.manifest.Version
			if e.manifest.ProtocolVersion > 0 {
				protoVer = e.manifest.ProtocolVersion
			}
			runtimeName = e.manifest.Runtime
		}
		placement := registry.PlacementInProcess
		managedBy := ""
		certificateName := ""
		var endpoints []string
		if e.regEntry != nil {
			if e.regEntry.Placement != "" {
				placement = e.regEntry.Placement
			}
			if e.regEntry.Runtime != "" {
				runtimeName = e.regEntry.Runtime
			}
			if e.regEntry.ProtocolVersion > 0 {
				protoVer = e.regEntry.ProtocolVersion
			}
			managedBy = e.regEntry.ManagedBy
			certificateName = e.regEntry.SAN
			if len(e.regEntry.Endpoints) > 0 {
				endpoints = append([]string(nil), e.regEntry.Endpoints...)
			}
		}
		if runtimeName == "" {
			switch mode {
			case PluginMode2RemoteRunner:
				runtimeName = registry.RuntimeRunner
			case PluginMode3LocalUDS, PluginMode4RemoteV2:
				runtimeName = registry.RuntimeNative
				if protoVer < 2 {
					protoVer = 2
				}
			default:
				runtimeName = "go-plugin"
			}
		}

		if e.v2State != nil && len(e.v2State.endpoints) > 0 {
			endpoints = append([]string(nil), e.v2State.endpoints...)
		}
		if endpoints == nil {
			endpoints = []string{}
		}

		enabled := false
		if cfg != nil && cfg.PluginSettings.PluginStates != nil {
			if st, ok := cfg.PluginSettings.PluginStates[e.id]; ok && st != nil {
				enabled = st.Enable
			}
		}

		state := model.PluginStateNotRunning
		health := "stopped"
		healthErr := ""
		if e.v2State != nil {
			state = e.v2State.state
			healthErr = e.v2State.lastError
		} else if e.v1Status != nil {
			state = e.v1Status.State
			healthErr = e.v1Status.Error
		}
		switch state {
		case model.PluginStateRunning:
			health = "healthy"
			if e.v2State != nil && rt != nil && rt.V2() != nil {
				if hcErr := rt.V2().PerformHealthCheck(e.id); hcErr != nil {
					health = "unhealthy"
					healthErr = hcErr.Error()
				}
			}
		case model.PluginStateFailedToStart, model.PluginStateFailedToStayRunning:
			health = "unhealthy"
		case model.PluginStateStarting:
			health = "starting"
		}

		approval, err := a.pluginV2Approval(context.Background(), e)
		if err != nil {
			return nil, err
		}
		access, isolation, privileged, privilegedApproved := pluginDatabaseAccess(e.manifest, e.regEntry, approval)

		var activeF, closedF, suspendedF int
		if fs != nil {
			activeF, closedF, suspendedF = fs.SummaryForPlugin(e.id)
		}

		out = append(out, &model.PluginV2Diagnostic{
			PluginId:           e.id,
			Name:               name,
			Version:            version,
			Enabled:            enabled,
			State:              state,
			StateName:          pluginStateName(state),
			Mode:               mode.String(),
			Runtime:            runtimeName,
			ProtocolVersion:    protoVer,
			Placement:          placement,
			DatabaseAccess:     access,
			IsolationLevel:     isolation,
			Privileged:         privileged,
			PrivilegedApproved: privilegedApproved,
			ManagedBy:          managedBy,
			CertificateName:    certificateName,
			Endpoints:          endpoints,
			Health:             health,
			HealthError:        healthErr,
			ActiveFilters:      activeF,
			ClosedFilters:      closedF,
			SuspendedFilters:   suspendedF,
		})
	}
	return out, nil
}
