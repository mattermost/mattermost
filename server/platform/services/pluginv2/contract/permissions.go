// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

// Permission keys that are not API scopes. A manifest uses the same keys in its justifications.
const (
	PermissionDatabaseAccess = "database_access"
	PermissionEgressHosts    = "egress_hosts"
	PermissionCoreMetrics    = "core_metrics"
	PermissionFailClosed     = "fail_closed"
	PermissionLegacyFull     = "legacy_full"
	PermissionHookPrefix     = "hook:"
)

// implicitScopes come with every Plugin v2 plugin, so an admin has nothing to decide about them.
var implicitScopes = []string{ScopeKVOwn, "lifecycle:register"}

// Permission is one thing a plugin can do, with its own risk tier.
type Permission struct {
	Key    string   `json:"key"`
	Tier   RiskTier `json:"tier"`
	Values []string `json:"values,omitempty"` // Folders, slash commands, hosts, the database access level or a hook's fail policy.
}

// PermissionSnapshot is what an admin reviews: the permissions of one plugin version and the author's reasons.
type PermissionSnapshot struct {
	Name           string
	Version        string
	Permissions    ManifestPermissions
	Justifications map[string]string
}

// ListPermissions splits a manifest's permissions into items, highest tier first.
// The highest item tier always equals ClassifyRiskTier.
func ListPermissions(m ManifestPermissions) []Permission {
	var out []Permission
	add := func(key string, tier RiskTier, values ...string) {
		out = append(out, Permission{Key: key, Tier: tier, Values: sortedUnique(values)})
	}

	// ClassifyRiskTier also counts an unknown database_access as all_tables.
	if m.DatabaseAccess != "" || m.IsolationLevel == IsolationShared {
		add(PermissionDatabaseAccess, TierPrivileged, DatabaseAccessAllTables)
	}
	if m.LegacyFull {
		add(PermissionLegacyFull, TierPrivileged)
	}
	if m.CoreMetrics {
		add(PermissionCoreMetrics, TierPrivileged)
	}
	if len(m.EgressHosts) > 0 {
		add(PermissionEgressHosts, TierElevated, m.EgressHosts...)
	}
	if m.FailClosed {
		add(PermissionFailClosed, TierElevated)
	}
	for _, hook := range sortedUnique(m.StaticHooks) {
		// Classify each hook alone, so the registry stays the only list of high-risk hooks.
		if tier := ClassifyRiskTier(ManifestPermissions{PluginID: m.PluginID, StaticHooks: []string{hook}}); tier != TierStandard {
			add(PermissionHookPrefix+hook, tier, hookFailPolicy(m, hook)...)
		}
	}
	for _, scope := range sortedUnique(m.Scopes) {
		if slices.Contains(implicitScopes, scope) {
			continue
		}
		switch scope {
		case "files:write_prefix":
			tier := ClassifyRiskTier(ManifestPermissions{
				PluginID:                 m.PluginID,
				Scopes:                   []string{scope},
				AllowedFilestorePrefixes: m.AllowedFilestorePrefixes,
			})
			add(scope, tier, m.AllowedFilestorePrefixes...)
		case "commands:write":
			add(scope, ScopeTier(scope), m.DeclaredCommandTriggers...)
		default:
			add(scope, ScopeTier(scope))
		}
	}

	slices.SortStableFunc(out, func(a, b Permission) int { return tierRank(b.Tier) - tierRank(a.Tier) })
	return out
}

// hookFailPolicy returns what happens when the plugin does not answer, for the hooks that can block.
func hookFailPolicy(m ManifestPermissions, hook string) []string {
	switch {
	case !model.HookFailsClosed(hook):
		return nil
	case slices.Contains(m.FailOpenHooks(), hook):
		return []string{model.HookFailOpen}
	default:
		return []string{model.HookFailClosed}
	}
}

// MissingJustifications returns the permissions above the Standard tier that have no justification.
// A v1 plugin in the runner has no manifest field for one, and always gets the database.
func MissingJustifications(m ManifestPermissions, justifications map[string]string) []string {
	var missing []string
	for _, p := range ListPermissions(m) {
		if p.Tier == TierStandard || p.Key == PermissionLegacyFull || (m.LegacyFull && p.Key == PermissionDatabaseAccess) {
			continue
		}
		if strings.TrimSpace(justifications[p.Key]) == "" {
			missing = append(missing, p.Key)
		}
	}
	return missing
}

// UnknownJustifications returns justification keys for permissions the manifest does not request.
func UnknownJustifications(m ManifestPermissions, justifications map[string]string) []string {
	requested := make(map[string]struct{})
	for _, p := range ListPermissions(m) {
		requested[p.Key] = struct{}{}
	}
	for _, scope := range implicitScopes {
		requested[scope] = struct{}{}
	}
	var unknown []string
	for _, key := range slices.Sorted(maps.Keys(justifications)) {
		if _, ok := requested[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

// ReviewDigest identifies everything an admin sees when reviewing a snapshot. The permissions
// hash alone does not cover the name, the version or the justifications.
func (s PermissionSnapshot) ReviewDigest() string {
	justifications := s.Justifications
	if len(justifications) == 0 {
		justifications = nil
	}
	b, _ := json.Marshal(struct {
		PluginID          string            `json:"plugin_id"`
		Name              string            `json:"name"`
		Version           string            `json:"version"`
		PermissionsSHA256 string            `json:"permissions_sha256"`
		Permissions       []Permission      `json:"permissions"`
		Justifications    map[string]string `json:"justifications"`
	}{s.Permissions.PluginID, s.Name, s.Version, s.Permissions.PermissionsSHA256(), ListPermissions(s.Permissions), justifications})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sortedUnique(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}
