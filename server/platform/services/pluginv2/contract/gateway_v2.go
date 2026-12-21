// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrScopeDenied      = errors.New("contract/gateway: plugin lacks required scope for RPC")
	ErrCrossPluginDeny  = errors.New("contract/gateway: cross-plugin resource access denied")
	ErrConfigSecretDeny = errors.New("contract/gateway: core secret config key denied")
	ErrRateLimited      = errors.New("contract/gateway: per-plugin QPS quota exceeded")
)

// RPCScopeTable maps every CoreGatewayService RPC to the scope in its required_scope
// annotation. An RPC missing from the table is denied.
var RPCScopeTable = map[string]string{
	"RegisterReplica":              "lifecycle:register",
	"GetOwnPluginConfig":           "config:own",
	"SavePluginConfig":             "config:own",
	"GetConfig":                    "config:site",
	"GetLicense":                   "config:site",
	"GetServerVersion":             "config:site",
	"GetPost":                      "posts:read",
	"CreatePost":                   "posts:write",
	"UpdatePost":                   "posts:write",
	"DeletePost":                   "posts:delete",
	"GetPostsSince":                "posts:read",
	"GetPostThread":                "posts:read",
	"GetPostsForChannel":           "posts:read",
	"SendEphemeralPost":            "posts:write",
	"PostsQueryByProp":             "posts:read",
	"GetChannel":                   "channels:read",
	"GetChannelMember":             "channels:read",
	"GetDirectChannel":             "channels:write",
	"GetChannelsForTeamForUser":    "channels:read",
	"ChannelsGetAdmins":            "channels:read",
	"ChannelsGetSchemeRoles":       "channels:read",
	"GetUser":                      "users:read",
	"GetUserByUsername":            "users:read",
	"UpdateUser":                   "users:write",
	"OpenInteractiveDialog":        "dialogs:write",
	"LogAuditRec":                  "audit:write",
	"RegisterChannelGuard":         "hooks:filter",
	"UnregisterChannelGuard":       "hooks:filter",
	"HasPermissionToFileAction":    "permissions:read",
	"HasPermissionToChannelAction": "permissions:read",
	"GetTeam":                      "teams:read",
	"GetTeamsForUser":              "teams:read",
	"HasPermissionToChannel":       "permissions:read",
	"HasPermissionToTeam":          "permissions:read",
	"EnsureBotUser":                "bots:write",
	"SetProfileImage":              "bots:write",
	"PublishWebSocketEvent":        "websocket:write",
	"GetReactions":                 "reactions:read",
	"AddReaction":                  "reactions:write",
	"ClusterListNodes":             "cluster:read",
	"BroadcastReplicaEvent":        "cluster:broadcast",
	"GetFileInfo":                  "files:read",
	"GetFile":                      "files:read",
	"UploadFile":                   "files:write",
	"FilesAttachToPost":            "files:write",
	"FilesWritePrefix":             "files:write_prefix",
	"FilesReadContent":             "files:read_all_bypass_membership",
	"RegisterCommand":              "commands:write",
	"UnregisterCommand":            "commands:write",
	"UpdateHookFilter":             "hooks:filter",
	"CacheGet":                     "cache:own",
	"CacheSet":                     "cache:own",
	"CacheDelete":                  "cache:own",
	"CacheIncrWithTTL":             "cache:own",
	"KVGet":                        "kv:own",
	"KVSet":                        "kv:own",
	"KVCompareAndSet":              "kv:own",
	"KVDelete":                     "kv:own",
	"KVList":                       "kv:own",
	"LeaseAcquire":                 "leases:own",
	"LeaseRenew":                   "leases:own",
	"LeaseRelease":                 "leases:own",
	"RecordPostDeliveryToPlugins":  "audit:delivery",
	"GetPropertyGroup":             "properties:read",
	"GetPropertyField":             "properties:read",
	"CreatePropertyField":          "properties:write",
	"UpdatePropertyField":          "properties:write",
	"DeletePropertyField":          "properties:write",
	"SearchPropertyFields":         "properties:read",
	"GetPropertyFieldOptions":      "properties:read",
	"SearchPropertyValues":         "properties:read",
	"UpsertPropertyValue":          "properties:write",
	"UpsertPropertyValues":         "properties:write",
	"DeletePropertyValue":          "properties:write",
	"GetPluginStatus":              "plugins:read",
	"DisablePlugin":                "plugins:write",
	"HasPermissionTo":              "permissions:read",
	"GetDiagnosticId":              "config:site",
	"GetChannelStats":              "channels:read",
	"GetChannelByNameForTeamName":  "channels:read",
	"GetChannelMembers":            "channels:read",
	"GetUsers":                     "users:read",
	"GetUsersInChannel":            "users:read",
	"DeleteEphemeralPost":          "posts:write",
}

// SanitizedConfigDenyList lists Core secret config paths, derived from Config.Sanitize(),
// that are blocked for every plugin.
var SanitizedConfigDenyList = []string{
	"SqlSettings.DataSource",
	"SqlSettings.DataSourceReplicas",
	"SqlSettings.AtRestEncryptKey",
	"EmailSettings.SMTPPassword",
	"FileSettings.AmazonS3SecretAccessKey",
	"CacheSettings.RedisPassword",
}

var coreConfigSectionPrefixes = []string{
	"sqlsettings.",
	"emailsettings.",
	"filesettings.",
	"cachesettings.",
	"ldapsettings.",
	"samlsettings.",
	"gitlabsettings.",
	"openidsettings.",
}

// IsCoreSecretConfigPath returns true if key names a Core server config path that is
// unconditionally denied regardless of a plugin's own settings_schema declarations.
func IsCoreSecretConfigPath(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, p := range coreConfigSectionPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	for _, denied := range SanitizedConfigDenyList {
		if strings.EqualFold(lower, denied) {
			return true
		}
	}
	return false
}

func IsSecretConfigKey(key string) bool {
	lower := strings.ToLower(key)
	for _, secret := range []string{
		"datasource", "password", "secret", "encryptkey", "encrypt_key", "privatekey", "private_key", "token", "apikey", "api_key",
	} {
		if strings.Contains(lower, secret) {
			return true
		}
	}
	return false
}

// NewDeclaredSecretKeys builds a normalized set of secret config keys declared in a
// plugin's own plugin.json settings_schema.
func NewDeclaredSecretKeys(keys ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		if trimmed := strings.TrimSpace(k); trimmed != "" {
			out[strings.ToLower(trimmed)] = struct{}{}
		}
	}
	return out
}

// PluginGrant holds a registered v2 plugin's approved scopes and QPS quota.
type PluginGrant struct {
	PluginID                 string
	Scopes                   map[string]struct{}
	QPSLimit                 int
	OwnConfig                map[string]any
	DeclaredSecretKeys       map[string]struct{} // Keys declared as secret:true in this plugin's own settings_schema.
	AllowedFilestorePrefixes []string            // Plugin-declared path prefixes (e.g. "legal-hold/") for FilesWritePrefix.
	Manifest                 ManifestPermissions

	permissionsSHA256 string // of Manifest, set by RegisterGrant
}

// ErrFilestorePrefixDenied is returned when a plugin attempts to write outside its declared filestore prefix.
var ErrFilestorePrefixDenied = errors.New("contract/gateway: filestore path escapes plugin-declared prefix")

// ValidateFilestorePath normalizes relPath and verifies it falls strictly within one of the
// plugin's AllowedFilestorePrefixes. Fails closed if no prefixes are declared or on traversal.
func (g *ScopedGateway) ValidateFilestorePath(pluginID, relPath string) (string, error) {
	if relPath == "" || strings.Contains(relPath, "\\") || strings.HasPrefix(relPath, "/") {
		return "", fmt.Errorf("%w: invalid path %q", ErrFilestorePrefixDenied, relPath)
	}
	if slices.Contains(strings.Split(relPath, "/"), "..") {
		return "", fmt.Errorf("%w: traversal segment in %q", ErrFilestorePrefixDenied, relPath)
	}
	cleaned := path.Clean(relPath)
	if cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("%w: invalid cleaned path %q", ErrFilestorePrefixDenied, relPath)
	}

	g.mu.RLock()
	grant, ok := g.grants[pluginID]
	g.mu.RUnlock()
	if !ok || len(grant.AllowedFilestorePrefixes) == 0 {
		return "", fmt.Errorf("%w: plugin %q has no declared filestore prefixes", ErrFilestorePrefixDenied, pluginID)
	}
	for _, rawPrefix := range grant.AllowedFilestorePrefixes {
		p := strings.TrimPrefix(strings.TrimSpace(rawPrefix), "/")
		if p == "" {
			continue
		}
		if !strings.HasSuffix(p, "/") {
			p += "/"
		}
		if strings.HasPrefix(cleaned, p) && len(cleaned) > len(p) {
			return cleaned, nil
		}
	}
	return "", fmt.Errorf("%w: path %q not under plugin %q prefixes", ErrFilestorePrefixDenied, cleaned, pluginID)
}

func (p *PluginGrant) isDeclaredSecretKey(key string) bool {
	if _, ok := p.DeclaredSecretKeys[key]; ok {
		return true
	}
	_, ok := p.DeclaredSecretKeys[strings.ToLower(key)]
	return ok
}

type qpsBucket struct {
	windowStart time.Time
	count       int
}

// ScopedGateway enforces per-RPC scopes, actor token verification, consent approval,
// the Core secret config deny-list, payload field projection and per-plugin QPS quotas.
type ScopedGateway struct {
	authority *ActorTokenAuthority
	consent   *ConsentEvaluator
	cache     CacheService
	kv        DurableKVService
	leases    LeaseStore

	mu             sync.RWMutex
	grants         map[string]*PluginGrant
	qps            map[string]*qpsBucket
	throttledTotal atomic.Int64
}

func NewScopedGateway(authority *ActorTokenAuthority, consent *ConsentEvaluator, cache CacheService, leases LeaseStore) *ScopedGateway {
	return &ScopedGateway{
		authority: authority,
		consent:   consent,
		cache:     cache,
		leases:    leases,
		grants:    make(map[string]*PluginGrant),
		qps:       make(map[string]*qpsBucket),
	}
}

func (g *ScopedGateway) Authority() *ActorTokenAuthority {
	return g.authority
}

func (g *ScopedGateway) RegisterGrant(grant PluginGrant) {
	if grant.QPSLimit <= 0 {
		grant.QPSLimit = 1000
	}
	grant.permissionsSHA256 = grant.Manifest.PermissionsSHA256()
	g.mu.Lock()
	g.grants[grant.PluginID] = &grant
	g.mu.Unlock()
}

func (g *ScopedGateway) GetGrant(pluginID string) (*PluginGrant, bool) {
	g.mu.RLock()
	grant, ok := g.grants[pluginID]
	g.mu.RUnlock()
	if !ok {
		return nil, false
	}
	cp := *grant
	return &cp, true
}

func (g *ScopedGateway) RemoveGrant(pluginID string) {
	g.mu.Lock()
	delete(g.grants, pluginID)
	delete(g.qps, pluginID)
	g.mu.Unlock()
}

// ThrottledTotal exposes mm_plugin_gateway_throttled_total.
func (g *ScopedGateway) ThrottledTotal() int64 {
	return g.throttledTotal.Load()
}

// AuthorizeRPC checks consent, per-plugin QPS quota, and exact RPC × scope permission.
func (g *ScopedGateway) AuthorizeRPC(pluginID, rpcName, actorToken string) (*PluginGrant, *ActorClaims, error) {
	requiredScope, known := RPCScopeTable[rpcName]
	if !known {
		return nil, nil, fmt.Errorf("%w: unknown rpc %s", ErrScopeDenied, rpcName)
	}

	g.mu.Lock()
	grant, ok := g.grants[pluginID]
	if !ok {
		g.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: plugin %s not granted", ErrScopeDenied, pluginID)
	}
	now := time.Now()
	b, exists := g.qps[pluginID]
	if !exists || now.Sub(b.windowStart) >= time.Second {
		b = &qpsBucket{windowStart: now, count: 0}
		g.qps[pluginID] = b
	}
	if b.count >= grant.QPSLimit {
		g.mu.Unlock()
		g.throttledTotal.Add(1)
		return nil, nil, ErrRateLimited
	}
	b.count++
	g.mu.Unlock()

	if g.consent != nil {
		dec := g.consent.EvaluateCall(grant.Manifest, grant.permissionsSHA256)
		if !dec.Allowed {
			return nil, nil, fmt.Errorf("%w: consent rejected (%s)", ErrScopeDenied, dec.Reason)
		}
	}

	if _, hasScope := grant.Scopes[requiredScope]; !hasScope && requiredScope != ScopeKVOwn {
		return nil, nil, fmt.Errorf("%w: rpc=%s requires=%s", ErrScopeDenied, rpcName, requiredScope)
	}

	var claims *ActorClaims
	if actorToken != "" {
		if g.authority == nil {
			return nil, nil, ErrActorTokenInvalidSig
		}
		var err error
		claims, err = g.authority.Verify(actorToken, pluginID)
		if err != nil {
			return nil, nil, err
		}
	}
	return grant, claims, nil
}

// GetOwnPluginConfig returns ONLY the caller plugin's own configuration, allowing secret
// keys only when declared in that plugin's own settings_schema (DeclaredSecretKeys) and
// unconditionally denying undeclared secrets and all Core secret config paths.
func (g *ScopedGateway) GetOwnPluginConfig(callerPluginID, targetPluginID string) (map[string]any, error) {
	grant, _, err := g.AuthorizeRPC(callerPluginID, "GetOwnPluginConfig", "")
	if err != nil {
		return nil, err
	}
	if targetPluginID != "" && targetPluginID != callerPluginID {
		return nil, ErrCrossPluginDeny
	}
	out := make(map[string]any, len(grant.OwnConfig))
	for k, v := range grant.OwnConfig {
		if IsCoreSecretConfigPath(k) {
			return nil, fmt.Errorf("%w: %s", ErrConfigSecretDeny, k)
		}
		if IsSecretConfigKey(k) && !grant.isDeclaredSecretKey(k) {
			return nil, fmt.Errorf("%w: %s", ErrConfigSecretDeny, k)
		}
		out[k] = v
	}
	return out, nil
}

// ProjectPostPayload copies only the post fields the plugin's scopes allow it to read, so
// internal and secret fields never leave Core.
func (g *ScopedGateway) ProjectPostPayload(pluginID string, fullPost map[string]any) (map[string]any, error) {
	grant, _, err := g.AuthorizeRPC(pluginID, "GetPost", "")
	if err != nil {
		return nil, err
	}
	projected := map[string]any{
		"id":         fullPost["id"],
		"channel_id": fullPost["channel_id"],
		"user_id":    fullPost["user_id"],
		"message":    fullPost["message"],
	}
	if _, canReadFiles := grant.Scopes["files:read"]; canReadFiles {
		if f, ok := fullPost["file_ids"]; ok {
			projected["file_ids"] = f
		}
	}
	return projected, nil
}

// CallCacheIncrWithTTL invokes CacheService.IncrWithTTL after scope & quota checks.
func (g *ScopedGateway) CallCacheIncrWithTTL(ctx context.Context, pluginID, pgSlug, key string, delta int64, ttl time.Duration) (int64, error) {
	if _, _, err := g.AuthorizeRPC(pluginID, "CacheIncrWithTTL", ""); err != nil {
		return 0, err
	}
	return g.cache.IncrWithTTL(ctx, pgSlug, key, delta, ttl)
}

// SetDurableKV attaches a DurableKVService (e.g. PGDurableKVService or MemoryDurableKVService)
// that serves the KV RPCs, which every registered plugin may call for its own keys.
func (g *ScopedGateway) SetDurableKV(kv DurableKVService) {
	g.mu.Lock()
	g.kv = kv
	g.mu.Unlock()
}

func (g *ScopedGateway) durableKV() (DurableKVService, error) {
	g.mu.RLock()
	kv := g.kv
	g.mu.RUnlock()
	if kv == nil {
		return nil, ErrKVNotConfigured
	}
	return kv, nil
}

func (g *ScopedGateway) CallKVGet(ctx context.Context, pluginID, pgSlug, key string) ([]byte, bool, error) {
	if _, _, err := g.AuthorizeRPC(pluginID, "KVGet", ""); err != nil {
		return nil, false, err
	}
	kv, err := g.durableKV()
	if err != nil {
		return nil, false, err
	}
	return kv.Get(ctx, pgSlug, key)
}

func (g *ScopedGateway) CallKVSet(ctx context.Context, pluginID, pgSlug, key string, val []byte, ttl time.Duration) error {
	if _, _, err := g.AuthorizeRPC(pluginID, "KVSet", ""); err != nil {
		return err
	}
	kv, err := g.durableKV()
	if err != nil {
		return err
	}
	return kv.Set(ctx, pgSlug, key, val, ttl)
}
