// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package contract defines the shared Plugin v2 contract types, canonical permissions
// hashing, environment variable names, ports, and SAN conventions shared between
// Mattermost Core, the Mattermost Operator, and plugins. It imports only the Go standard library.
package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// RiskTier classifies plugin permission risk for install and upgrade consent. TierPrivileged
// covers DatabaseAccessAllTables and also some API scopes and hooks.
type RiskTier string

const (
	TierStandard   RiskTier = "standard"
	TierElevated   RiskTier = "elevated"
	TierPrivileged RiskTier = "privileged"
)

// IsolationLevel records the database isolation posture for a plugin.
type IsolationLevel string

const (
	IsolationNone   IsolationLevel = "none"
	IsolationShared IsolationLevel = "shared"
)

// DatabaseAccessAllTables is the only value of ManifestPermissions.DatabaseAccess. It gives full
// access to the whole Mattermost database. Empty means no direct database access.
const DatabaseAccessAllTables = "all_tables"

// CheckDatabaseAccess returns an error for a database_access value that Mattermost does not
// support. Nothing may treat such a value as all_tables.
func CheckDatabaseAccess(access string) error {
	switch access {
	case "", DatabaseAccessAllTables:
		return nil
	case "own_tables":
		return fmt.Errorf("database_access %q is not supported yet", access)
	default:
		return fmt.Errorf("invalid database_access %q", access)
	}
}

// ScopeKVOwn is granted to every plugin. Manifests may still list it, but it is never a request.
const ScopeKVOwn = "kv:own"

// IsolationForDatabaseAccess returns the database isolation that a database_access value gives.
func IsolationForDatabaseAccess(access string) IsolationLevel {
	if access == "" {
		return IsolationNone
	}
	return IsolationShared
}

// Shared environment variable names injected by Core (Mode 3) and the Operator (Mode 2 / Mode 4).
const (
	EnvPluginID          = "MM_PLUGIN_ID"
	EnvPluginVersion     = "MM_PLUGIN_VERSION"
	EnvPermissionsSHA256 = "MM_PLUGIN_PERMISSIONS_SHA256"
	EnvGatewayAddr       = "MM_CORE_GATEWAY_ADDR"
	EnvGatewaySAN        = "MM_CORE_GATEWAY_SAN"
	EnvHooksListenAddr   = "MM_PLUGIN_LISTEN_ADDR"
	EnvTLSDir            = "MM_PLUGIN_TLS_DIR"
	EnvAuthFD            = "MM_PLUGIN_AUTH_FD"
	EnvDBDSNFile         = "MM_PLUGIN_DB_DSN_FILE"
	EnvDBAccess          = "MM_PLUGIN_DB_ACCESS"
	EnvDBConnLimit       = "MM_PLUGIN_DB_CONN_LIMIT"
)

// Default network ports and schema versions for the Plugin v2 contract.
const (
	DefaultHooksPort      = 8443
	DefaultGatewayPort    = 8444
	RegistrySchemaVersion = 1
)

// SANForPlugin returns the canonical mTLS DNS SAN for a plugin in a Kubernetes namespace.
func SANForPlugin(pluginID, namespace string) string {
	return fmt.Sprintf("plugin-%s.%s.svc.cluster.local", DNSSlug(pluginID), strings.TrimSpace(namespace))
}

// DNSSlug normalizes a plugin ID to a lowercase DNS-1123-safe label with a deterministic hash suffix
// when characters are transformed or truncated.
func DNSSlug(pluginID string) string {
	clean := strings.ToLower(strings.TrimSpace(pluginID))
	var b strings.Builder
	for _, r := range clean {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 40 {
		slug = slug[:40]
	}
	h := sha256.Sum256([]byte(pluginID))
	suffix := hex.EncodeToString(h[:4])
	if slug == "" {
		return "p-" + suffix
	}
	return slug + "-" + suffix
}

// ManifestPermissions is the canonical permission block hashed into permissions_sha256.
type ManifestPermissions struct {
	PluginID                 string         `json:"plugin_id"`
	Scopes                   []string       `json:"scopes"`
	DatabaseAccess           string         `json:"database_access"` // all_tables, or empty for none
	IsolationLevel           IsolationLevel `json:"isolation_level"`
	StaticHooks              []string       `json:"static_hooks,omitempty"`
	FailClosed               bool           `json:"fail_closed,omitempty"`
	LegacyFull               bool           `json:"legacy_full,omitempty"`
	AllowedFilestorePrefixes []string       `json:"allowed_filestore_prefixes,omitempty"`
	DeclaredCommandTriggers  []string       `json:"declared_command_triggers,omitempty"`

	HookFailPolicies map[string]string `json:"hook_fail_policies,omitempty"`

	// EgressHosts and CoreMetrics are what a plugin pod may reach besides Core, DNS and the database.
	EgressHosts []string `json:"egress_hosts,omitempty"`
	CoreMetrics bool     `json:"core_metrics,omitempty"`
}

// FailOpenHooks returns the hooks, sorted, for which the plugin asks to let logins or settings
// changes through when it does not answer.
func (m ManifestPermissions) FailOpenHooks() []string {
	var hooks []string
	for hook, policy := range m.HookFailPolicies {
		if policy == "fail_open" {
			hooks = append(hooks, hook)
		}
	}
	return sortedUnique(hooks)
}

// PermissionsSHA256 returns the deterministic canonical SHA-256 hex digest of a manifest's
// permissions. Ordering of the lists is normalized so equivalent manifests always produce the same hash.
// ScopeKVOwn is left out because every plugin has it, and a fail_closed policy because it is the default.
func (m ManifestPermissions) PermissionsSHA256() string {
	norm := m
	norm.Scopes = sortedUnique(slices.DeleteFunc(slices.Clone(m.Scopes), func(s string) bool { return s == ScopeKVOwn }))
	norm.StaticHooks = sortedUnique(m.StaticHooks)
	norm.AllowedFilestorePrefixes = sortedUnique(m.AllowedFilestorePrefixes)
	norm.DeclaredCommandTriggers = sortedUnique(m.DeclaredCommandTriggers)
	norm.EgressHosts = sortedUnique(m.EgressHosts)
	norm.HookFailPolicies = map[string]string{}
	for _, hook := range m.FailOpenHooks() {
		norm.HookFailPolicies[hook] = "fail_open"
	}
	if norm.IsolationLevel == "" {
		norm.IsolationLevel = IsolationNone
	}
	b, _ := json.Marshal(norm)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sortedUnique(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	cp := make([]string, len(in))
	copy(cp, in)
	sort.Strings(cp)
	out := cp[:0]
	for _, s := range cp {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}
