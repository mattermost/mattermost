// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/cutover"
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

func normalizePluginDBTier(manifest *model.Manifest, regEntry *registry.PluginEntry) (tier string, isolation string, privileged bool, privilegedApproved bool) {
	if regEntry != nil {
		privileged = regEntry.Privileged
		privilegedApproved = regEntry.PrivilegedApproved
	}
	if manifest != nil && manifest.Permissions != nil {
		if manifest.Permissions.Privileged {
			privileged = true
		}
		switch strings.ToLower(strings.TrimSpace(manifest.Permissions.DatabaseTier)) {
		case "privileged", "all_tables", "shared_role":
			tier = contract.DatabaseTierPrivileged
			privileged = true
		case "own_tables", "dedicated":
			tier = "own_tables"
		case "none", "":
			tier = "none"
		default:
			tier = strings.ToLower(strings.TrimSpace(manifest.Permissions.DatabaseTier))
		}
	}
	if privileged {
		tier = contract.DatabaseTierPrivileged
	}
	if tier == "" {
		tier = "none"
	}

	switch tier {
	case contract.DatabaseTierPrivileged:
		isolation = string(contract.IsolationShared)
	case "own_tables":
		isolation = string(contract.IsolationIsolated)
	default:
		isolation = string(contract.IsolationNone)
	}
	return tier, isolation, privileged, privilegedApproved
}

// SuspendPluginFiltersLocal immediately suspends active fail-closed hook filters for pluginID.
// Intended for `mmctl plugin filters suspend --local <plugin-id>` break-glass recovery.
func (a *App) SuspendPluginFiltersLocal(pluginID string) (*model.PluginFilterSuspendResponse, *model.AppError) {
	id := strings.ToLower(strings.TrimSpace(pluginID))
	if id == "" {
		return nil, model.NewAppError("SuspendPluginFiltersLocal", "api.context.invalid_url_param.app_error", map[string]any{"Name": "plugin_id"}, "", http.StatusBadRequest)
	}

	suspended := 0
	if fs := a.Srv().PluginV2FilterStore(); fs != nil {
		suspended = fs.SuspendClosedFiltersLocal(id)
	}

	a.Srv().Log().Warn("Break-glass local suspension of fail-closed plugin filters executed",
		mlog.String("plugin_id", id),
		mlog.Int("suspended_filters", suspended),
	)

	return &model.PluginFilterSuspendResponse{
		PluginId:         id,
		SuspendedFilters: suspended,
	}, nil
}

// BreakGlassDisablePlugin disables a plugin via the local break-glass path:
// it immediately deactivates all Plugin v2 FilterStore entries for the plugin
// (stopping fail-closed hooks even if pods are crash-looping) before persisting
// the disabled state in config and deactivating the plugin runtime.
func (a *App) BreakGlassDisablePlugin(pluginID string) *model.AppError {
	id := strings.ToLower(strings.TrimSpace(pluginID))
	if id == "" {
		return model.NewAppError("BreakGlassDisablePlugin", "api.context.invalid_url_param.app_error", map[string]any{"Name": "plugin_id"}, "", http.StatusBadRequest)
	}

	var suspended int
	if fs := a.Srv().PluginV2FilterStore(); fs != nil {
		suspended = fs.SuspendClosedFiltersLocal(id)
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
	pluginID  string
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
			pluginID:  mp.pluginID,
			mode:      mp.mode,
			manifest:  mp.manifest,
			state:     mp.state,
			lastError: mp.lastError,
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
	sort.Slice(entries, func(i, j int) bool { return entries[i].id < entries[j].id })
	return entries
}

// GetPluginV2Diagnostics returns per-plugin v2 runtime diagnostics (mode, runtime,
// DB tier, endpoints, filter counts, and health).
func (a *App) GetPluginV2Diagnostics(pluginID string) ([]*model.PluginV2Diagnostic, *model.AppError) {
	entries := a.collectPluginCatalog(pluginID)
	cfg := a.Config()
	fs := a.Srv().PluginV2FilterStore()
	rt := a.ch.GetPluginRuntime()

	out := make([]*model.PluginV2Diagnostic, 0, len(entries))
	for _, e := range entries {
		mode := ResolvePluginPlacement(e.manifest, e.regEntry)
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
			switch state {
			case model.PluginStateRunning:
				if rt != nil && rt.V2() != nil {
					if hcErr := rt.V2().PerformHealthCheck(e.id); hcErr != nil {
						health = "unhealthy"
						healthErr = hcErr.Error()
					} else {
						health = "healthy"
					}
				} else {
					health = "healthy"
				}
			case model.PluginStateFailedToStart, model.PluginStateFailedToStayRunning:
				health = "unhealthy"
			case model.PluginStateStarting:
				health = "starting"
			}
		} else if e.v1Status != nil {
			state = e.v1Status.State
			healthErr = e.v1Status.Error
			switch state {
			case model.PluginStateRunning:
				health = "healthy"
			case model.PluginStateFailedToStart, model.PluginStateFailedToStayRunning:
				health = "unhealthy"
			case model.PluginStateStarting:
				health = "starting"
			}
		}

		dbTier, isolation, privileged, privilegedApproved := normalizePluginDBTier(e.manifest, e.regEntry)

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
			DBTier:             dbTier,
			IsolationLevel:     isolation,
			Privileged:         privileged,
			PrivilegedApproved: privilegedApproved,
			ManagedBy:          managedBy,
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

func (a *App) masterSQLDB() (*sql.DB, string) {
	if a.Srv() == nil || a.Srv().Store() == nil {
		return nil, ""
	}
	engine := ""
	if cfg := a.Config(); cfg != nil && cfg.SqlSettings.DriverName != nil {
		engine = *cfg.SqlSettings.DriverName
	}
	return a.Srv().Store().GetInternalMasterDB(), engine
}

func queryBootstrapReady(ctx context.Context, db *sql.DB) bool {
	if db == nil {
		return false
	}
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = 'mm_provision')`).Scan(&exists)
	return err == nil && exists
}

func queryPluginProvisioned(ctx context.Context, db *sql.DB, pgSlug string) bool {
	if db == nil || pgSlug == "" {
		return false
	}
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mm_provision.plugin_configs WHERE slug = $1)`, pgSlug).Scan(&exists)
	return err == nil && exists
}

// GetPluginV2DBStatus returns database tier and provisioning diagnostics for plugins.
func (a *App) GetPluginV2DBStatus(pluginID string) ([]*model.PluginV2DBStatus, *model.AppError) {
	entries := a.collectPluginCatalog(pluginID)
	db, engine := a.masterSQLDB()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bootstrapReady := false
	if db != nil && (engine == "" || engine == model.DatabaseDriverPostgres) {
		bootstrapReady = queryBootstrapReady(ctx, db)
	}

	out := make([]*model.PluginV2DBStatus, 0, len(entries))
	for _, e := range entries {
		dbTier, isolation, privileged, privilegedApproved := normalizePluginDBTier(e.manifest, e.regEntry)
		pgSlug := registry.PGSlug(e.id)
		st := &model.PluginV2DBStatus{
			PluginId:           e.id,
			DBTier:             dbTier,
			IsolationLevel:     isolation,
			Privileged:         privileged,
			PrivilegedApproved: privilegedApproved,
			PGSlug:             pgSlug,
			BootstrapReady:     bootstrapReady,
			DatabaseEngine:     engine,
		}
		if dbTier == "own_tables" || dbTier == contract.DatabaseTierPrivileged {
			base := "mm_p_" + pgSlug
			st.SchemaName = base
			st.OwnerRole = base + "_o"
			st.LoginRoleA = base + "_a"
			st.LoginRoleB = base + "_b"
			if bootstrapReady {
				st.Provisioned = queryPluginProvisioned(ctx, db, pgSlug)
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// RunPluginV2DBDoctor runs database provisioning and privilege isolation checks.
func (a *App) RunPluginV2DBDoctor(ctx context.Context, pluginID string) (*model.PluginV2DBDoctorReport, *model.AppError) {
	if ctx == nil {
		ctx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	report := &model.PluginV2DBDoctorReport{
		Healthy: true,
		Checks:  []*model.PluginV2DBDoctorCheck{},
	}

	db, engine := a.masterSQLDB()
	if db != nil && (engine == "" || engine == model.DatabaseDriverPostgres) {
		var verStr string
		if err := db.QueryRowContext(checkCtx, `SHOW server_version_num`).Scan(&verStr); err == nil {
			if verNum, convErr := strconv.Atoi(strings.TrimSpace(verStr)); convErr == nil {
				report.PGVersionNum = verNum
				if verNum >= 160000 {
					report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
						Check:   "postgres_version",
						Status:  "pass",
						Message: fmt.Sprintf("PostgreSQL server_version_num=%d (>= 160000 required)", verNum),
					})
				} else {
					report.Healthy = false
					report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
						Check:   "postgres_version",
						Status:  "fail",
						Message: fmt.Sprintf("PostgreSQL server_version_num=%d is below minimum 160000 (PG 16+)", verNum),
					})
				}
			}
		}

		report.BootstrapReady = queryBootstrapReady(checkCtx, db)
		if report.BootstrapReady {
			report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
				Check:   "mm_provision_bootstrap",
				Status:  "pass",
				Message: "mm_provision gatekeeper schema is present",
			})
		} else {
			report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
				Check:   "mm_provision_bootstrap",
				Status:  "warn",
				Message: "mm_provision gatekeeper schema is not installed (run mm_provision_bootstrap.sql before provisioning own_tables/privileged plugins)",
			})
		}
	} else {
		report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
			Check:   "database_connection",
			Status:  "warn",
			Message: "PostgreSQL master DB handle unavailable; skipping live SQL privilege checks",
		})
	}

	entries := a.collectPluginCatalog(pluginID)
	for _, e := range entries {
		dbTier, _, privileged, privilegedApproved := normalizePluginDBTier(e.manifest, e.regEntry)
		pgSlug := registry.PGSlug(e.id)
		switch dbTier {
		case "none":
			report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
				PluginId: e.id,
				Check:    "db_tier_isolation",
				Status:   "pass",
				Message:  "tier=none (no database credentials or schema required)",
			})
		case "own_tables":
			if db == nil {
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId: e.id,
					Check:    "core_table_privilege_isolation",
					Status:   "warn",
					Message:  "skipped live privilege check (no DB handle)",
				})
				continue
			}
			base := "mm_p_" + pgSlug
			var allViolations []string
			var queryErr error
			for _, role := range []string{base + "_o", base + "_a", base + "_b"} {
				violations, err := cutover.DoctorCheckCorePrivileges(checkCtx, db, role)
				if err != nil {
					queryErr = err
					break
				}
				for _, v := range violations {
					allViolations = append(allViolations, role+":"+v)
				}
			}
			if queryErr != nil {
				report.Healthy = false
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId: e.id,
					Check:    "core_table_privilege_isolation",
					Status:   "fail",
					Message:  fmt.Sprintf("failed to inspect Core table grants: %v", queryErr),
				})
			} else if len(allViolations) > 0 {
				report.Healthy = false
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId:   e.id,
					Check:      "core_table_privilege_isolation",
					Status:     "fail",
					Message:    fmt.Sprintf("own_tables plugin role has %d unauthorized grant(s) on public schema", len(allViolations)),
					Violations: allViolations,
				})
			} else {
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId: e.id,
					Check:    "core_table_privilege_isolation",
					Status:   "pass",
					Message:  fmt.Sprintf("tier=own_tables roles (%s_{o,a,b}) have 0 privileges on public schema", base),
				})
			}
		case contract.DatabaseTierPrivileged:
			if privileged && !privilegedApproved {
				report.Healthy = false
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId: e.id,
					Check:    "privileged_approval",
					Status:   "fail",
					Message:  "tier=privileged plugin is missing explicit privileged_approved acknowledgement",
				})
			} else {
				report.Checks = append(report.Checks, &model.PluginV2DBDoctorCheck{
					PluginId: e.id,
					Check:    "privileged_approval",
					Status:   "pass",
					Message:  "tier=privileged plugin has explicit privileged_approved acknowledgement",
				})
			}
		}
	}

	return report, nil
}
