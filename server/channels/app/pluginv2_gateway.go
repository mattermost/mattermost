// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/gateway"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/mtls"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const (
	pluginV2ActorTokenSystemKey = "PluginV2ActorTokenSecret"
	pluginV2ActorTokenKeyID     = "v1"
)

// PluginV2GatewayBackend adapts Mattermost Core (*App) to the Plugin v2 Gateway backend interfaces.
type PluginV2GatewayBackend struct {
	app         *App
	scoped      *contract.ScopedGateway
	consent     *contract.ConsentEvaluator
	kv          contract.DurableKVService
	leases      contract.LeaseStore
	cache       contract.CacheService
	filterStore *filters.FilterStore
	broadcaster func(ctx context.Context, pluginID, topic string, payload []byte) error

	mu        sync.RWMutex
	manifests map[string]*model.Manifest
}

var (
	_ gateway.V2CoreBackend            = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PropertyBackend        = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2KVBackend              = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2LeaseBackend           = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PostAndFileExtBackend  = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2PluginAPIExtBackend    = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2FilestoreBackend       = (*PluginV2GatewayBackend)(nil)
	_ gateway.V2ExtendedGatewayBackend = (*PluginV2GatewayBackend)(nil)
)

// NewPluginV2GatewayBackend constructs a Core production backend for the Plugin v2 Gateway.
func NewPluginV2GatewayBackend(a *App, scoped *contract.ScopedGateway, kv contract.DurableKVService, leases contract.LeaseStore) *PluginV2GatewayBackend {
	return &PluginV2GatewayBackend{
		app:         a,
		scoped:      scoped,
		kv:          kv,
		leases:      leases,
		cache:       contract.NewLRUCacheService(0, 0, nil, nil),
		filterStore: filters.NewFilterStore(100),
		manifests:   make(map[string]*model.Manifest),
	}
}

// SetCacheService overrides the CacheService used for Cache* RPCs.
func (b *PluginV2GatewayBackend) SetCacheService(c contract.CacheService) {
	b.cache = c
}

// SetFilterStore overrides the FilterStore used for RegisterChannelGuard / UnregisterChannelGuard / UpdateHookFilter.
func (b *PluginV2GatewayBackend) SetFilterStore(fs *filters.FilterStore) {
	b.filterStore = fs
}

// SetConsentEvaluator wires the ConsentEvaluator used for RegisterReplica verification.
func (b *PluginV2GatewayBackend) SetConsentEvaluator(ce *contract.ConsentEvaluator) {
	b.consent = ce
}

// SetReplicaBroadcaster wires a cluster fan-out callback for BroadcastReplicaEvent.
func (b *PluginV2GatewayBackend) SetReplicaBroadcaster(fn func(ctx context.Context, pluginID, topic string, payload []byte) error) {
	b.broadcaster = fn
}

// SetManifest records a plugin's manifest for secret key sanitization in GetOwnPluginConfig.
func (b *PluginV2GatewayBackend) SetManifest(m *model.Manifest) {
	if m == nil || m.Id == "" {
		return
	}
	b.mu.Lock()
	b.manifests[strings.ToLower(m.Id)] = m
	b.mu.Unlock()
}

type sanitizedLegacyAPI struct {
	*PluginAPI
}

func (s *sanitizedLegacyAPI) GetUnsanitizedConfig() *model.Config {
	return SanitizeLegacyBridgeConfig(s.PluginAPI.GetUnsanitizedConfig())
}

func (a *App) PluginV2LegacyAPIHandler() gateway.LegacyAPIHandler {
	var dispatchers sync.Map
	return func(ctx context.Context, pluginID, method string, payload []byte) ([]byte, error) {
		if fn, ok := dispatchers.Load(pluginID); ok {
			return fn.(plugin.LegacyCallFunc)(ctx, method, payload)
		}
		api := &sanitizedLegacyAPI{PluginAPI: NewPluginAPI(a, request.EmptyContext(a.Log()), &model.Manifest{Id: pluginID})}
		created := plugin.NewLegacyAPIDispatcher(api)
		actual, _ := dispatchers.LoadOrStore(pluginID, created)
		return actual.(plugin.LegacyCallFunc)(ctx, method, payload)
	}
}

// NewPluginV2GatewayServer constructs a gateway.Server with ServerConfig.V2Backend wired to
// this App's production V2CoreBackend and V2PropertyBackend (unless cfg.V2Backend is already set).
func (a *App) NewPluginV2GatewayServer(cfg gateway.ServerConfig, kv contract.DurableKVService, leases contract.LeaseStore) *gateway.Server {
	if cfg.V2Backend == nil {
		cfg.V2Backend = NewPluginV2GatewayBackend(a, cfg.ScopedGateway, kv, leases)
	}
	if cfg.LegacyHandler == nil {
		cfg.LegacyHandler = a.PluginV2LegacyAPIHandler()
	}
	return gateway.NewServer(cfg)
}

type registryConsentStore struct {
	reg     registry.PluginRegistry
	consent *contract.ConsentEvaluator
	cache   *ConsentDecisionCache
}

func (s *registryConsentStore) Approve(rec gateway.ConsentRecord) error {
	s.cache.Invalidate(rec.PluginID)
	if s.consent == nil {
		return nil
	}
	mp := contract.ManifestPermissions{
		PluginID:       rec.PluginID,
		LegacyFull:     true,
		IsolationLevel: contract.IsolationNone,
	}
	if rec.LegacySharedDBOptIn {
		mp.DatabaseAccess = contract.DatabaseAccessAllTables
		mp.IsolationLevel = contract.IsolationShared
	}
	return s.consent.RecordApproval(contract.ApprovalRecord{
		PluginID:               rec.PluginID,
		PermissionsSHA256:      mp.PermissionsSHA256(),
		Tier:                   contract.ClassifyRiskTier(mp),
		IsolationLevel:         mp.IsolationLevel,
		ApprovedBy:             rec.ApprovedByUserID,
		ApprovedAt:             rec.ApprovedAt,
		PrivilegedAcknowledged: rec.LegacyFullApproved,
	})
}

func (s *registryConsentStore) Revoke(pluginID string) error {
	s.cache.Invalidate(pluginID)
	if s.consent == nil {
		return nil
	}
	return s.consent.RevokeApprovalContext(context.Background(), pluginID, "")
}

func (s *registryConsentStore) Check(pluginID string, needsSharedDB bool) error {
	if hit, cachedErr := s.cache.Get(pluginID, needsSharedDB); hit {
		return cachedErr
	}
	err := s.checkUncached(pluginID, needsSharedDB)
	s.cache.Set(pluginID, needsSharedDB, err)
	return err
}

func (s *registryConsentStore) checkUncached(pluginID string, needsSharedDB bool) error {
	entry, ok := s.reg.Get(pluginID)
	if !ok || s.consent == nil {
		return gateway.ErrConsentRequired
	}
	if needsSharedDB && !entry.LegacySharedDBOptIn {
		return gateway.ErrSharedDBConsentRequired
	}
	// An approval in the registry entry is stored too, so the stored approvals decide alone.
	mp := manifestPermissionsFromRegistryEntry(entry)
	if needsSharedDB {
		mp.DatabaseAccess = contract.DatabaseAccessAllTables
		mp.IsolationLevel = contract.IsolationShared
	}
	if dec := s.consent.Evaluate(contract.SurfaceReplicaReg, mp); !dec.Allowed {
		if needsSharedDB {
			return gateway.ErrSharedDBConsentRequired
		}
		return gateway.ErrConsentRequired
	}
	return nil
}

// ManifestPermissionsFromModel builds the canonical contract.ManifestPermissions from a model.Manifest.
func ManifestPermissionsFromModel(manifest *model.Manifest) contract.ManifestPermissions {
	if manifest == nil {
		return contract.ManifestPermissions{}
	}
	mp := contract.ManifestPermissions{
		PluginID:       manifest.Id,
		StaticHooks:    trimmedNonEmpty(manifest.Hooks),
		IsolationLevel: contract.IsolationNone,
	}
	if p := manifest.Permissions; p != nil {
		mp.Scopes = trimmedNonEmpty(p.APIScopes)
		mp.AllowedFilestorePrefixes = trimmedNonEmpty(p.AllowedFilestorePrefixes)
		mp.DeclaredCommandTriggers = trimmedNonEmpty(p.DeclaredCommandTriggers)
		mp.HookFailPolicies = maps.Clone(p.HookFailPolicies)
		mp.DatabaseAccess = strings.TrimSpace(p.DatabaseAccess)
		mp.IsolationLevel = databaseIsolation(mp.DatabaseAccess, p.Privileged)
	}
	if manifest.IsV2() {
		mp.Scopes = append(mp.Scopes, "lifecycle:register")
	}
	return mp
}

func trimmedNonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// databaseIsolation derives the isolation level. A plugin that calls itself privileged is always
// classified as Privileged, even if it asks for no database access.
func databaseIsolation(databaseAccess string, privileged bool) contract.IsolationLevel {
	if privileged {
		return contract.IsolationShared
	}
	return sdkcontract.IsolationForDatabaseAccess(databaseAccess)
}

func manifestPermissionsFromRegistryEntry(entry *registry.PluginEntry) contract.ManifestPermissions {
	if entry == nil {
		return contract.ManifestPermissions{}
	}
	scopes := trimmedNonEmpty(entry.Scopes)
	if entry.ProtocolVersion >= 2 || entry.Runtime == registry.RuntimeNative {
		scopes = append(scopes, "lifecycle:register")
	}
	databaseAccess := strings.TrimSpace(entry.DatabaseAccess)
	if entry.LegacySharedDBOptIn {
		databaseAccess = contract.DatabaseAccessAllTables
	}
	return contract.ManifestPermissions{
		PluginID:       entry.PluginID,
		Scopes:         scopes,
		DatabaseAccess: databaseAccess,
		IsolationLevel: databaseIsolation(databaseAccess, entry.Privileged),
		LegacyFull:     entry.Runtime == registry.RuntimeRunner,

		StaticHooks:              trimmedNonEmpty(entry.Hooks),
		HookFailPolicies:         maps.Clone(entry.HookFailPolicies),
		AllowedFilestorePrefixes: trimmedNonEmpty(entry.AllowedFilestorePrefixes),
	}
}

func (s *Server) PluginV2ConsentEvaluator() *contract.ConsentEvaluator {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2Consent
}

// EvaluatePluginV2Consent evaluates consent for a manifest on the given surface.
func (s *Server) EvaluatePluginV2Consent(surface contract.InstallSurface, manifest *model.Manifest) contract.ConsentDecision {
	mp := ManifestPermissionsFromModel(manifest)
	if err := s.ensurePluginV2Services(); err != nil {
		return contract.ConsentDecision{
			Allowed:            false,
			RequiredTier:       contract.ClassifyRiskTier(mp),
			RequiresReapproval: true,
			Reason:             fmt.Sprintf("consent evaluator unavailable: %v", err),
		}
	}
	eval := s.PluginV2ConsentEvaluator()
	if eval == nil {
		return contract.ConsentDecision{
			Allowed:            false,
			RequiredTier:       contract.ClassifyRiskTier(mp),
			RequiresReapproval: true,
			Reason:             "consent evaluator not initialized",
		}
	}
	return eval.Evaluate(surface, mp)
}

// ApprovePluginV2Permissions records and persists an admin approval for a plugin's permissions_sha256.
func (s *Server) ApprovePluginV2Permissions(rec contract.ApprovalRecord) error {
	if err := s.ensurePluginV2Services(); err != nil {
		return err
	}
	eval := s.PluginV2ConsentEvaluator()
	if eval == nil {
		return errors.New("pluginv2: consent evaluator not initialized")
	}
	return eval.RecordApproval(rec)
}

// RevokePluginV2Permissions revokes a persisted approval for pluginID (and optional permissions_sha256).
func (s *Server) RevokePluginV2Permissions(pluginID, permissionsSHA256 string) error {
	if err := s.ensurePluginV2Services(); err != nil {
		return err
	}
	eval := s.PluginV2ConsentEvaluator()
	if eval == nil {
		return errors.New("pluginv2: consent evaluator not initialized")
	}
	return eval.RevokeApprovalContext(context.Background(), pluginID, permissionsSHA256)
}

// EvaluatePluginV2Consent evaluates consent for a manifest on the given surface.
func (a *App) EvaluatePluginV2Consent(surface contract.InstallSurface, manifest *model.Manifest) contract.ConsentDecision {
	return a.Srv().EvaluatePluginV2Consent(surface, manifest)
}

// ApprovePluginV2Permissions records and persists an admin approval for a plugin's permissions_sha256.
func (a *App) ApprovePluginV2Permissions(rec contract.ApprovalRecord) error {
	return a.Srv().ApprovePluginV2Permissions(rec)
}

// RevokePluginV2Permissions revokes a persisted approval for pluginID (and optional permissions_sha256).
func (a *App) RevokePluginV2Permissions(pluginID, permissionsSHA256 string) error {
	return a.Srv().RevokePluginV2Permissions(pluginID, permissionsSHA256)
}

func (s *Server) PluginV2Registry() registry.PluginRegistry {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2Registry
}

func (s *Server) PluginV2ScopedGateway() *contract.ScopedGateway {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2ScopedGateway
}

func (s *Server) PluginV2ActorAuthority() *contract.ActorTokenAuthority {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2ActorAuthority
}

func (s *Server) PluginV2FilterStore() *filters.FilterStore {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2FilterStore
}

func (s *Server) PluginV2CertReloader() *mtls.CertReloader {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2CertReloader
}

func (s *Server) PluginV2GatewayBackend() *PluginV2GatewayBackend {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2GatewayBackend
}

func (s *Server) PluginV2OperatorStore() gateway.OperatorBundleStore {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.pluginV2OperatorStore
}

func (s *Server) SetPluginV2OperatorStore(store gateway.OperatorBundleStore) {
	s.pluginV2Mu.Lock()
	s.pluginV2OperatorStore = store
	s.pluginV2Mu.Unlock()
}

func (s *Server) ensurePluginV2OperatorStoreLocked(cfg *model.Config) (gateway.OperatorBundleStore, error) {
	if s.pluginV2OperatorStore != nil {
		return s.pluginV2OperatorStore, nil
	}
	var bundleDir string
	if cfg != nil && cfg.PluginSettings.Directory != nil {
		if dir := strings.TrimSpace(*cfg.PluginSettings.Directory); dir != "" {
			bundleDir = filepath.Join(dir, ".pluginv2-operator-bundles")
		}
	}
	store, err := gateway.NewLocalOperatorBundleStore(bundleDir)
	if err != nil {
		return nil, err
	}
	s.pluginV2OperatorStore = store
	return store, nil
}

func resolvePluginV2OperatorSANs(tlsDir string, reg registry.PluginRegistry) (operatorSANs, loaderSANs []string) {
	opSet := make(map[string]struct{})
	addOp := func(san string) {
		san = strings.TrimSpace(san)
		if san != "" {
			opSet[san] = struct{}{}
		}
	}
	addNamespace := func(ns string) {
		ns = strings.TrimSpace(ns)
		if ns == "" {
			return
		}
		addOp(fmt.Sprintf("mm-operator.%s.svc", ns))
		addOp(fmt.Sprintf("mm-operator.%s.svc.cluster.local", ns))
	}

	if raw := os.Getenv("MM_PLUGIN_V2_OPERATOR_SANS"); raw != "" {
		for san := range strings.SplitSeq(raw, ",") {
			addOp(san)
		}
	}
	for _, envKey := range []string{"POD_NAMESPACE", "MM_K8S_NAMESPACE"} {
		addNamespace(os.Getenv(envKey))
	}
	if nsBytes, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace"); err == nil {
		addNamespace(string(nsBytes))
	}
	if tlsDir != "" {
		if certPEM, err := os.ReadFile(filepath.Join(tlsDir, mtls.CertFileName)); err == nil {
			if block, _ := pem.Decode(certPEM); block != nil {
				if cert, parseErr := x509.ParseCertificate(block.Bytes); parseErr == nil {
					for _, dns := range cert.DNSNames {
						if rest, ok := strings.CutPrefix(dns, "mm-core-gateway."); ok {
							if ns, _, ok := strings.Cut(rest, "."); ok {
								addNamespace(ns)
							}
						}
					}
				}
			}
		}
	}
	if reg != nil {
		for _, entry := range reg.List() {
			if entry.Namespace != "" {
				addNamespace(entry.Namespace)
			}
		}
	}

	operatorSANs = make([]string, 0, len(opSet))
	for san := range opSet {
		operatorSANs = append(operatorSANs, san)
	}

	if raw := os.Getenv("MM_PLUGIN_V2_LOADER_SANS"); raw != "" {
		for san := range strings.SplitSeq(raw, ",") {
			if trimmed := strings.TrimSpace(san); trimmed != "" {
				loaderSANs = append(loaderSANs, trimmed)
			}
		}
	}
	return operatorSANs, loaderSANs
}

func (s *Server) initPluginV2ActorAuthorityLocked() *contract.ActorTokenAuthority {
	if s.pluginV2ActorAuthority != nil {
		return s.pluginV2ActorAuthority
	}

	var secret []byte
	if s.Store() != nil && s.Store().System() != nil {
		loadSecret := func() []byte {
			sys, err := s.Store().System().GetByName(pluginV2ActorTokenSystemKey)
			if err != nil || sys == nil {
				return nil
			}
			decoded, err := base64.StdEncoding.DecodeString(sys.Value)
			if err != nil || len(decoded) < 32 {
				return nil
			}
			return decoded
		}
		secret = loadSecret()
		if len(secret) == 0 {
			generated := make([]byte, 32)
			_, _ = rand.Read(generated)
			encoded := base64.StdEncoding.EncodeToString(generated)
			if saveErr := s.Store().System().Save(&model.System{
				Name:  pluginV2ActorTokenSystemKey,
				Value: encoded,
			}); saveErr != nil {
				// Another HA node may have raced and saved the key first; re-read it.
				secret = loadSecret()
			} else {
				secret = generated
			}
		}
	}

	s.pluginV2ActorAuthority = contract.NewActorTokenAuthority(pluginV2ActorTokenKeyID, secret)
	return s.pluginV2ActorAuthority
}

// ensurePluginV2Services initializes the shared PostgreSQL-backed KV, Lease, Cache,
// ActorTokenAuthority, FilterStore, ScopedGateway, and PluginV2GatewayBackend used by
// both Mode 4 (:8444 mTLS) and Mode 3 (local UDS) plugins.
func (s *Server) ensurePluginV2Services() error {
	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()
	return s.ensurePluginV2ServicesLocked()
}

func (s *Server) ensurePluginV2ServicesLocked() error {
	if s.pluginV2ScopedGateway != nil && s.pluginV2GatewayBackend != nil {
		return nil
	}

	authority := s.initPluginV2ActorAuthorityLocked()

	var kv contract.DurableKVService
	var leases contract.LeaseStore
	var cacheSvc contract.CacheService
	consentEval := contract.NewConsentEvaluator()

	if s.Store() != nil && s.Store().GetInternalMasterDB() != nil {
		db := s.Store().GetInternalMasterDB()
		initCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		// Tables are managed by Morph migrations 000250-000256.
		if err := consentEval.SetStore(initCtx, contract.NewPGApprovalStore(db)); err != nil {
			return fmt.Errorf("load plugin_approvals: %w", err)
		}
		kv = contract.NewPGDurableKVService(db)
		leases = contract.NewPGLeaseService(db)
		cacheSvc = contract.NewLRUCacheService(0, 0, db, nil)
	} else {
		kv = contract.NewMemoryDurableKVService()
		leases = contract.NewLeaseService()
		cacheSvc = contract.NewLRUCacheService(0, 0, nil, nil)
	}

	consentEval.SetPrivilegedAllowed(func() bool {
		return model.SafeDereference(s.platform.Config().PluginSettings.AllowPrivilegedPlugins)
	})
	s.platform.AddConfigListener(func(oldCfg, newCfg *model.Config) {
		if model.SafeDereference(oldCfg.PluginSettings.AllowPrivilegedPlugins) != model.SafeDereference(newCfg.PluginSettings.AllowPrivilegedPlugins) {
			s.InvalidatePluginV2ConsentCache("", false)
		}
	})

	filterStore := filters.NewFilterStore(0)
	scoped := contract.NewScopedGateway(authority, consentEval, cacheSvc, leases)
	scoped.SetDurableKV(kv)

	a := New(ServerConnector(s.Channels()))
	backend := NewPluginV2GatewayBackend(a, scoped, kv, leases)
	backend.SetCacheService(cacheSvc)
	backend.SetFilterStore(filterStore)
	backend.SetConsentEvaluator(consentEval)

	filterStore.SetPeers(filters.NewReplicaEventPeerBarrier(filterStore, func(ctx context.Context, pluginID, topic string, payload []byte) error {
		return backend.BroadcastReplicaEvent(ctx, pluginID, &gateway.V2ReplicaEvent{
			Topic:   topic,
			Payload: payload,
		})
	}))

	s.pluginV2KV = kv
	s.pluginV2Leases = leases
	s.pluginV2FilterStore = filterStore
	s.pluginV2Consent = consentEval
	s.pluginV2ScopedGateway = scoped
	s.pluginV2GatewayBackend = backend

	if s.pluginV2Registry != nil {
		for _, entry := range s.pluginV2Registry.List() {
			s.registerGrantFromRegistryEntryLocked(entry)
		}
	}
	return nil
}

func (s *Server) registerGrantFromRegistryEntryLocked(entry *registry.PluginEntry) {
	if s.pluginV2ScopedGateway == nil || entry == nil || entry.PluginID == "" {
		return
	}
	scopes := make(map[string]struct{}, len(entry.Scopes))
	for _, sc := range entry.Scopes {
		if trimmed := strings.TrimSpace(sc); trimmed != "" {
			scopes[trimmed] = struct{}{}
		}
	}
	// Preserve any previously merged scopes/secrets from an installed manifest.
	var existing *contract.PluginGrant
	if prev, ok := s.pluginV2ScopedGateway.GetGrant(entry.PluginID); ok {
		existing = prev
		for sc := range prev.Scopes {
			scopes[sc] = struct{}{}
		}
	}
	// Lifecycle handshake is always granted to registered v2 plugins.
	if entry.ProtocolVersion >= 2 || entry.Runtime == registry.RuntimeNative {
		scopes["lifecycle:register"] = struct{}{}
	}

	prefixes := trimmedNonEmpty(entry.AllowedFilestorePrefixes)
	if existing != nil && len(prefixes) == 0 {
		prefixes = append([]string(nil), existing.AllowedFilestorePrefixes...)
	}
	qps := entry.QPSLimit
	if qps <= 0 && existing != nil {
		qps = existing.QPSLimit
	}
	declaredSecrets := contract.NewDeclaredSecretKeys(entry.DeclaredSecretKeys...)
	if existing != nil {
		for k := range existing.DeclaredSecretKeys {
			declaredSecrets[k] = struct{}{}
		}
	}

	mp := manifestPermissionsFromRegistryEntry(entry)
	mp.Scopes = slices.Collect(maps.Keys(scopes))
	mp.AllowedFilestorePrefixes = prefixes
	if existing != nil {
		mp.DeclaredCommandTriggers = existing.Manifest.DeclaredCommandTriggers
		if len(mp.StaticHooks) == 0 {
			mp.StaticHooks = existing.Manifest.StaticHooks
			mp.HookFailPolicies = existing.Manifest.HookFailPolicies
		}
	}
	s.pluginV2ScopedGateway.RegisterGrant(contract.PluginGrant{
		PluginID:                 entry.PluginID,
		Scopes:                   scopes,
		QPSLimit:                 qps,
		DeclaredSecretKeys:       declaredSecrets,
		AllowedFilestorePrefixes: prefixes,
		Manifest:                 mp,
	})
	if entry.ConsentApproved && s.pluginV2Consent != nil {
		_ = s.pluginV2Consent.RecordApproval(contract.ApprovalRecord{
			PluginID:               entry.PluginID,
			PermissionsSHA256:      mp.PermissionsSHA256(),
			Tier:                   contract.ClassifyRiskTier(mp),
			IsolationLevel:         mp.IsolationLevel,
			ApprovedBy:             "registry",
			PrivilegedAcknowledged: entry.PrivilegedApproved,
		})
	}

	if s.pluginV2FilterStore != nil && len(entry.StaticFilters) > 0 {
		for hookName, sf := range entry.StaticFilters {
			if sf.IsEmpty() {
				continue
			}
			s.pluginV2FilterStore.RegisterStatic(filters.HookFilterEntry{
				PluginID:   entry.PluginID,
				HookName:   hookName,
				Privileged: entry.Privileged,
				Static:     sf,
			})
		}
	}
}

// SyncPluginV2GrantFromManifest registers or updates a plugin's ScopedGateway grant
// from its parsed model.Manifest (used for Mode 3 local UDS plugins and installed Mode 4 manifests).
func (s *Server) SyncPluginV2GrantFromManifest(manifest *model.Manifest) {
	if manifest == nil || manifest.Id == "" {
		return
	}
	if err := s.ensurePluginV2Services(); err != nil {
		s.Log().Warn("Failed to ensure plugin v2 services while syncing manifest grant", mlog.String("plugin_id", manifest.Id), mlog.Err(err))
		return
	}

	s.pluginV2Mu.Lock()
	defer s.pluginV2Mu.Unlock()

	if s.pluginV2GatewayBackend != nil {
		s.pluginV2GatewayBackend.SetManifest(manifest)
	}

	mp := ManifestPermissionsFromModel(manifest)
	scopes := make(map[string]struct{})
	for _, sc := range mp.Scopes {
		scopes[sc] = struct{}{}
	}
	prefixes := mp.AllowedFilestorePrefixes
	var qps int
	if manifest.Permissions != nil {
		qps = manifest.Permissions.QPSLimit
	}

	declaredSecrets := contract.NewDeclaredSecretKeys(manifest.DeclaredSecretKeys()...)

	// Merge with any registry entry scopes/prefixes/limits if present.
	if s.pluginV2Registry != nil {
		if entry, ok := s.pluginV2Registry.Get(manifest.Id); ok {
			for _, sc := range entry.Scopes {
				if trimmed := strings.TrimSpace(sc); trimmed != "" {
					scopes[trimmed] = struct{}{}
				}
			}
			if len(prefixes) == 0 {
				prefixes = trimmedNonEmpty(entry.AllowedFilestorePrefixes)
			}
			if qps <= 0 {
				qps = entry.QPSLimit
			}
			for _, k := range entry.DeclaredSecretKeys {
				if trimmed := strings.TrimSpace(k); trimmed != "" {
					declaredSecrets[strings.ToLower(trimmed)] = struct{}{}
				}
			}
		}
	}

	// The grant's manifest carries what is enforced, so consent is checked against that.
	mp.Scopes = slices.Collect(maps.Keys(scopes))
	mp.AllowedFilestorePrefixes = prefixes
	s.pluginV2ScopedGateway.RegisterGrant(contract.PluginGrant{
		PluginID:                 manifest.Id,
		Scopes:                   scopes,
		QPSLimit:                 qps,
		DeclaredSecretKeys:       declaredSecrets,
		AllowedFilestorePrefixes: prefixes,
		Manifest:                 mp,
	})
}

func (s *Server) startPluginV2Gateway() error {
	if s.platform == nil || s.platform.Config() == nil || !pluginV2Enabled(s.platform.Config()) {
		return nil
	}

	if err := s.checkPluginV2PostgresVersion(); err != nil {
		return err
	}

	cfg := s.platform.Config()
	addr := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2GatewayListenAddress))
	if addr == "" {
		addr = model.PluginSettingsDefaultV2GatewayListenAddress
	}
	tlsDir := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2GatewayTLSDir))
	if tlsDir == "" {
		return errors.New("PluginSettings.PluginV2GatewayTLSDir is required when Plugin v2 is enabled")
	}

	var reg registry.PluginRegistry
	var regCloser io.Closer
	if registryPath := strings.TrimSpace(model.SafeDereference(cfg.PluginSettings.PluginV2RegistryPath)); registryPath != "" {
		staticReg, err := registry.NewStaticYAMLRegistry(registryPath)
		if err != nil {
			return fmt.Errorf("load plugin v2 registry: %w", err)
		}
		reg = staticReg
		regCloser = staticReg
	} else {
		reg = registry.NewOperatorRegistry()
	}

	reloader, err := mtls.NewCertReloader(tlsDir)
	if err != nil {
		if regCloser != nil {
			_ = regCloser.Close()
		}
		return fmt.Errorf("init plugin v2 gateway tls: %w", err)
	}

	closeResources := func() {
		_ = reloader.Close()
		if regCloser != nil {
			_ = regCloser.Close()
		}
	}

	s.pluginV2Mu.Lock()
	s.pluginV2Registry = reg
	s.pluginV2RegistryCloser = regCloser
	if svcErr := s.ensurePluginV2ServicesLocked(); svcErr != nil {
		s.pluginV2Registry = nil
		s.pluginV2RegistryCloser = nil
		s.pluginV2Mu.Unlock()
		closeResources()
		return fmt.Errorf("init plugin v2 gateway services: %w", svcErr)
	}
	operatorStore, opErr := s.ensurePluginV2OperatorStoreLocked(cfg)
	if opErr != nil {
		s.pluginV2Registry = nil
		s.pluginV2RegistryCloser = nil
		s.pluginV2Mu.Unlock()
		closeResources()
		return fmt.Errorf("init plugin v2 operator store: %w", opErr)
	}
	scoped := s.pluginV2ScopedGateway
	kv := s.pluginV2KV
	leases := s.pluginV2Leases
	backend := s.pluginV2GatewayBackend
	s.pluginV2Mu.Unlock()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		closeResources()
		return fmt.Errorf("listen plugin v2 gateway on %q: %w", addr, err)
	}

	operatorSANs, loaderSANs := resolvePluginV2OperatorSANs(tlsDir, reg)

	s.pluginV2Mu.Lock()
	if s.pluginV2ConsentCache == nil {
		s.pluginV2ConsentCache = NewConsentDecisionCache(defaultConsentCacheTTL)
	}
	consentCache := s.pluginV2ConsentCache
	s.pluginV2Mu.Unlock()

	gw := New(ServerConnector(s.Channels())).NewPluginV2GatewayServer(gateway.ServerConfig{
		Registry:            reg,
		Consent:             &registryConsentStore{reg: reg, consent: s.PluginV2ConsentEvaluator(), cache: consentCache},
		ScopedGateway:       scoped,
		V2Backend:           backend,
		OperatorStore:       operatorStore,
		OperatorAllowedSANs: operatorSANs,
		LoaderAllowedSANs:   loaderSANs,
		// Registry entries added after startup (e.g. a StaticYAMLRegistry reload) get their grant on first use.
		OnBeforeAuthorize: func(pluginID string) {
			if _, hasGrant := scoped.GetGrant(pluginID); !hasGrant {
				entry, ok := reg.Get(pluginID)
				if !ok || entry == nil {
					return
				}
				s.pluginV2Mu.Lock()
				s.registerGrantFromRegistryEntryLocked(entry)
				s.pluginV2Mu.Unlock()
			}
		},
	}, kv, leases)

	httpSrv, grpcSrv := gw.NewMultiplexedServer(reloader)

	done := make(chan struct{})
	s.pluginV2Mu.Lock()
	s.PluginV2GatewayListenAddr = ln.Addr().(*net.TCPAddr)
	s.pluginV2GatewayServer = grpcSrv
	s.pluginV2GatewayHTTPServer = httpSrv
	s.pluginV2GatewayDidFinishListen = done
	s.pluginV2CertReloader = reloader
	s.pluginV2Mu.Unlock()

	s.Log().Info("Plugin v2 gRPC/HTTP gateway is listening", mlog.String("address", ln.Addr().String()))

	go func() {
		defer close(done)
		if serveErr := httpSrv.ServeTLS(ln, "", ""); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) && !errors.Is(serveErr, grpc.ErrServerStopped) && !errors.Is(serveErr, net.ErrClosed) {
			s.Log().Error("Error serving plugin v2 gateway", mlog.Err(serveErr))
		}
	}()

	return nil
}

func (s *Server) stopPluginV2Gateway() {
	s.pluginV2Mu.Lock()
	srv := s.pluginV2GatewayServer
	httpSrv := s.pluginV2GatewayHTTPServer
	done := s.pluginV2GatewayDidFinishListen
	reloader := s.pluginV2CertReloader
	regCloser := s.pluginV2RegistryCloser
	s.pluginV2GatewayServer = nil
	s.pluginV2GatewayHTTPServer = nil
	s.pluginV2GatewayDidFinishListen = nil
	s.pluginV2CertReloader = nil
	s.pluginV2RegistryCloser = nil
	s.pluginV2Registry = nil
	s.PluginV2GatewayListenAddr = nil
	s.pluginV2Mu.Unlock()

	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), TimeToWaitForConnectionsToCloseOnServerShutdown)
		if err := httpSrv.Shutdown(ctx); err != nil {
			s.Log().Warn("Plugin v2 gateway HTTP graceful shutdown timed out; forcing close", mlog.Err(err))
			_ = httpSrv.Close()
		}
		cancel()
	}
	if srv != nil {
		stopped := make(chan struct{})
		go func() {
			srv.GracefulStop()
			close(stopped)
		}()
		timer := time.NewTimer(TimeToWaitForConnectionsToCloseOnServerShutdown)
		select {
		case <-stopped:
			timer.Stop()
		case <-timer.C:
			s.Log().Warn("Plugin v2 gRPC gateway graceful stop timed out; forcing stop")
			srv.Stop()
			<-stopped
		}
	}
	if done != nil {
		<-done
	}
	if reloader != nil {
		_ = reloader.Close()
	}
	if regCloser != nil {
		_ = regCloser.Close()
	}
}

func (b *PluginV2GatewayBackend) apiFor(pluginID string) *PluginAPI {
	return NewPluginAPI(b.app, request.EmptyContext(b.app.Log()), &model.Manifest{Id: pluginID})
}

// verifiedActorClaims extracts Core-verified ActorClaims from ctx (populated by gateway.dispatchV2RPC),
// or verifies the raw actor token from ctx against b.scoped.Authority() when invoked directly.
func (b *PluginV2GatewayBackend) verifiedActorClaims(ctx context.Context, pluginID string) (*contract.ActorClaims, error) {
	if claims := gateway.ActorClaimsFromContext(ctx); claims != nil {
		if claims.PluginID != "" && claims.PluginID != pluginID {
			return nil, contract.ErrActorTokenPluginMatch
		}
		return claims, nil
	}
	rawToken := gateway.ActorTokenFromContext(ctx)
	if rawToken == "" {
		return nil, nil
	}
	if b.scoped == nil || b.scoped.Authority() == nil {
		return nil, contract.ErrActorTokenInvalidSig
	}
	return b.scoped.Authority().Verify(rawToken, pluginID)
}

// enforceActorUserMatch verifies that if an actor token is present in ctx, the RPC does not
// spoof a different user_id. When requestedUserID is empty and an actor is present, returns
// the verified ActingUserID.
func (b *PluginV2GatewayBackend) enforceActorUserMatch(ctx context.Context, pluginID, requestedUserID string) (string, error) {
	claims, err := b.verifiedActorClaims(ctx, pluginID)
	if err != nil {
		return "", err
	}
	if claims == nil {
		return requestedUserID, nil
	}
	if requestedUserID != "" && requestedUserID != claims.ActingUserID {
		return "", fmt.Errorf("%w: requested user_id %q does not match verified actor %q", contract.ErrScopeDenied, requestedUserID, claims.ActingUserID)
	}
	return claims.ActingUserID, nil
}

func (b *PluginV2GatewayBackend) declaredSecretKeysFor(pluginID string) map[string]struct{} {
	out := make(map[string]struct{})
	lowerID := strings.ToLower(pluginID)

	b.mu.RLock()
	m := b.manifests[lowerID]
	b.mu.RUnlock()
	if m != nil {
		for _, k := range m.DeclaredSecretKeys() {
			out[strings.ToLower(k)] = struct{}{}
		}
	}
	if env := b.app.GetPluginsEnvironment(); env != nil {
		if manifests, err := env.Available(); err == nil {
			for _, bundle := range manifests {
				if bundle != nil && bundle.Manifest != nil && strings.EqualFold(bundle.Manifest.Id, pluginID) {
					for _, k := range bundle.Manifest.DeclaredSecretKeys() {
						out[strings.ToLower(k)] = struct{}{}
					}
				}
			}
		}
	}
	if b.scoped != nil {
		if grant, ok := b.scoped.GetGrant(pluginID); ok {
			for k := range grant.DeclaredSecretKeys {
				out[strings.ToLower(k)] = struct{}{}
			}
		}
	}
	return out
}

// GetOwnPluginConfig returns only the caller plugin's own configuration with v1 secret
// sanitization (replacing manifest secret:true keys with model.FakeSetting), omission of
// undeclared secret-looking keys, and unconditional 403 denial of Core secret config paths.
func (b *PluginV2GatewayBackend) GetOwnPluginConfig(_ context.Context, pluginID string, req *gateway.V2GetOwnPluginConfigRequest) (*gateway.V2GetOwnPluginConfigResponse, error) {
	if req != nil && req.PluginID != "" && !strings.EqualFold(req.PluginID, pluginID) {
		return nil, fmt.Errorf("%w: plugin %q requested config for %q", contract.ErrCrossPluginDeny, pluginID, req.PluginID)
	}
	plugins := b.app.Config().PluginSettings.Plugins
	raw, ok := plugins[strings.ToLower(pluginID)]
	if !ok {
		raw = plugins[pluginID]
	}

	declaredSecrets := b.declaredSecretKeysFor(pluginID)
	filtered := make(map[string]any, len(raw))
	for k, v := range raw {
		if contract.IsCoreSecretConfigPath(k) {
			return nil, fmt.Errorf("%w: %s", contract.ErrConfigSecretDeny, k)
		}
		if _, isDeclaredSecret := declaredSecrets[strings.ToLower(k)]; isDeclaredSecret {
			// Match v1 PluginSettings.Sanitize: mask declared secret settings with model.FakeSetting.
			filtered[k] = model.FakeSetting
			continue
		}
		if contract.IsSecretConfigKey(k) {
			b.app.Log().Warn("Omitting undeclared secret-looking key from GetOwnPluginConfig",
				mlog.String("plugin_id", pluginID),
				mlog.String("key", k),
			)
			continue
		}
		filtered[k] = v
	}
	return &gateway.V2GetOwnPluginConfigResponse{Config: filtered}, nil
}

func (b *PluginV2GatewayBackend) GetConfig(_ context.Context, _ string) (*gateway.V2SiteConfigResponse, error) {
	cfg := b.app.Config()
	resp := &gateway.V2SiteConfigResponse{
		ChimeraOAuthProxyURL: os.Getenv("MM_PLUGINSETTINGS_CHIMERAOAUTHPROXYURL"),
	}
	if cfg != nil {
		if cfg.ServiceSettings.SiteURL != nil {
			resp.SiteURL = *cfg.ServiceSettings.SiteURL
		}
		if cfg.FileSettings.MaxFileSize != nil {
			resp.MaxFileSize = *cfg.FileSettings.MaxFileSize
		}
		if cfg.FileSettings.EnableFileAttachments != nil {
			resp.EnableFileAttachments = *cfg.FileSettings.EnableFileAttachments
		}
	}
	return resp, nil
}

func (b *PluginV2GatewayBackend) GetPost(_ context.Context, pluginID string, req *gateway.V2GetPostRequest) (*gateway.V2Post, error) {
	p, appErr := b.apiFor(pluginID).GetPost(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(p), nil
}

func (b *PluginV2GatewayBackend) CreatePost(ctx context.Context, pluginID string, req *gateway.V2CreatePostRequest) (*gateway.V2Post, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	post := &model.Post{
		ChannelId: req.ChannelID,
		UserId:    userID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
		FileIds:   model.StringArray(req.FileIDs),
		CreateAt:  req.CreateAt,
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	created, appErr := b.apiFor(pluginID).CreatePost(post)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(created), nil
}

func (b *PluginV2GatewayBackend) UpdatePost(ctx context.Context, pluginID string, req *gateway.V2UpdatePostRequest) (*gateway.V2Post, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	post := &model.Post{
		Id:        req.ID,
		ChannelId: req.ChannelID,
		UserId:    userID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
		FileIds:   model.StringArray(req.FileIDs),
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	updated, appErr := b.apiFor(pluginID).UpdatePost(post)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostToV2(updated), nil
}

func (b *PluginV2GatewayBackend) DeletePost(ctx context.Context, pluginID string, req *gateway.V2DeletePostRequest) error {
	claims, err := b.verifiedActorClaims(ctx, pluginID)
	if err != nil {
		return err
	}
	api := b.apiFor(pluginID)
	if claims != nil && claims.ActingUserID != "" {
		post, appErr := api.GetPost(req.PostID)
		if appErr != nil {
			return appErr
		}
		if post.UserId == claims.ActingUserID {
			if !api.HasPermissionToChannel(claims.ActingUserID, post.ChannelId, model.PermissionDeletePost) {
				return fmt.Errorf("%w: actor %q lacks delete_post permission in channel %q", contract.ErrScopeDenied, claims.ActingUserID, post.ChannelId)
			}
		} else if !api.HasPermissionToChannel(claims.ActingUserID, post.ChannelId, model.PermissionDeleteOthersPosts) {
			if _, matchErr := b.enforceActorUserMatch(ctx, pluginID, post.UserId); matchErr != nil {
				return matchErr
			}
		}
	}
	if appErr := api.DeletePost(req.PostID); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetPostsSince(_ context.Context, pluginID string, req *gateway.V2GetPostsSinceRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostsSince(req.ChannelID, req.SinceMS)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

func (b *PluginV2GatewayBackend) GetPostThread(_ context.Context, pluginID string, req *gateway.V2GetPostThreadRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostThread(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

func (b *PluginV2GatewayBackend) GetPostsForChannel(_ context.Context, pluginID string, req *gateway.V2GetPostsForChannelRequest) (*gateway.V2PostsListResponse, error) {
	pl, appErr := b.apiFor(pluginID).GetPostsForChannel(req.ChannelID, req.Page, req.PerPage)
	if appErr != nil {
		return nil, appErr
	}
	return modelPostListToV2(pl), nil
}

// GetFileStream enforces verified Core-signed actor-token authorization and returns a
// streaming io.ReadCloser directly from Core's filestore without buffering the full file in RAM.
func (b *PluginV2GatewayBackend) GetFileStream(ctx context.Context, pluginID string, req *gateway.V2GetFileRequest) (io.ReadCloser, error) {
	claims, err := b.verifiedActorClaims(ctx, pluginID)
	if err != nil {
		return nil, err
	}
	if claims == nil || claims.ActingUserID == "" {
		return nil, fmt.Errorf("%w: GetFile requires verified X-MM-Actor-Token", contract.ErrActorTokenRequired)
	}
	if req.UserID != "" && req.UserID != claims.ActingUserID {
		return nil, fmt.Errorf("%w: GetFile user_id %q does not match verified actor %q", contract.ErrScopeDenied, req.UserID, claims.ActingUserID)
	}
	actingUserID := claims.ActingUserID

	api := b.apiFor(pluginID)
	fi, appErr := api.GetFileInfo(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	if fi.ChannelId == "" || !api.HasPermissionToChannel(actingUserID, fi.ChannelId, model.PermissionReadChannel) {
		return nil, fmt.Errorf("%w: actor %q lacks read access to file %q", contract.ErrScopeDenied, actingUserID, req.FileID)
	}
	rc, appErr := b.app.FileReader(fi.Path)
	if appErr != nil {
		return nil, appErr
	}
	return rc, nil
}

// GetFile enforces verified Core-signed actor-token authorization (never trusting plugin-supplied
// req.UserID) before returning file content. Fails closed with 403 when the actor token is absent,
// invalid, mismatched, or lacks channel read permission.
func (b *PluginV2GatewayBackend) GetFile(ctx context.Context, pluginID string, req *gateway.V2GetFileRequest) (*gateway.V2GetFileResponse, error) {
	rc, err := b.GetFileStream(ctx, pluginID, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	return &gateway.V2GetFileResponse{Data: data}, nil
}

func (b *PluginV2GatewayBackend) SendEphemeralPost(ctx context.Context, pluginID string, req *gateway.V2SendEphemeralPostRequest) (*gateway.V2Post, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	post := &model.Post{
		ChannelId: req.ChannelID,
		Message:   req.Message,
		Type:      req.Type,
		RootId:    req.RootID,
	}
	if props, err := decodeV2PostProps(req.Props, req.PropsJSON); err != nil {
		return nil, err
	} else if len(props) > 0 {
		post.SetProps(props)
	}
	sent := b.apiFor(pluginID).SendEphemeralPost(userID, post)
	return modelPostToV2(sent), nil
}

func (b *PluginV2GatewayBackend) PublishWebSocketEvent(ctx context.Context, pluginID string, req *gateway.V2PublishWebSocketEventRequest) error {
	claims, err := b.verifiedActorClaims(ctx, pluginID)
	if err != nil {
		return err
	}
	targetUserID := req.UserID
	if req.UserID != "" {
		targetUserID, err = b.enforceActorUserMatch(ctx, pluginID, req.UserID)
		if err != nil {
			return err
		}
	} else if claims != nil && req.ChannelID == "" && req.TeamID == "" {
		targetUserID = claims.ActingUserID
	}
	api := b.apiFor(pluginID)
	if claims != nil && claims.ActingUserID != "" {
		if req.ChannelID != "" && !api.HasPermissionToChannel(claims.ActingUserID, req.ChannelID, model.PermissionReadChannel) {
			return fmt.Errorf("%w: actor %q lacks read access to channel %q", contract.ErrScopeDenied, claims.ActingUserID, req.ChannelID)
		}
		if req.TeamID != "" && !api.HasPermissionToTeam(claims.ActingUserID, req.TeamID, model.PermissionViewTeam) {
			return fmt.Errorf("%w: actor %q lacks access to team %q", contract.ErrScopeDenied, claims.ActingUserID, req.TeamID)
		}
	}
	payload := map[string]any{}
	if len(req.PayloadJSON) > 0 {
		if err := json.Unmarshal(req.PayloadJSON, &payload); err != nil {
			return fmt.Errorf("invalid payload_json: %w", err)
		}
	}
	broadcast := &model.WebsocketBroadcast{
		UserId:    targetUserID,
		ChannelId: req.ChannelID,
		TeamId:    req.TeamID,
		OmitUsers: req.OmitUsers,
	}
	api.PublishWebSocketEvent(req.Event, payload, broadcast)
	return nil
}

func (b *PluginV2GatewayBackend) GetUser(_ context.Context, pluginID string, req *gateway.V2GetUserRequest) (*gateway.V2User, error) {
	u, appErr := b.apiFor(pluginID).GetUser(req.UserID)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(u), nil
}

func (b *PluginV2GatewayBackend) GetChannel(_ context.Context, pluginID string, req *gateway.V2GetChannelRequest) (*gateway.V2Channel, error) {
	ch, appErr := b.apiFor(pluginID).GetChannel(req.ChannelID)
	if appErr != nil {
		return nil, appErr
	}
	return modelChannelToV2(ch), nil
}

func (b *PluginV2GatewayBackend) GetChannelMember(_ context.Context, pluginID string, req *gateway.V2GetChannelMemberRequest) (*gateway.V2ChannelMember, error) {
	cm, appErr := b.apiFor(pluginID).GetChannelMember(req.ChannelID, req.UserID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2ChannelMember{
		ChannelID:   cm.ChannelId,
		UserID:      cm.UserId,
		Roles:       cm.Roles,
		SchemeUser:  cm.SchemeUser,
		SchemeAdmin: cm.SchemeAdmin,
		SchemeGuest: cm.SchemeGuest,
	}, nil
}

func (b *PluginV2GatewayBackend) GetDirectChannel(_ context.Context, pluginID string, req *gateway.V2GetDirectChannelRequest) (*gateway.V2Channel, error) {
	ch, appErr := b.apiFor(pluginID).GetDirectChannel(req.UserID1, req.UserID2)
	if appErr != nil {
		return nil, appErr
	}
	return modelChannelToV2(ch), nil
}

func (b *PluginV2GatewayBackend) GetChannelsForTeamForUser(ctx context.Context, pluginID string, req *gateway.V2GetChannelsForTeamForUserRequest) (*gateway.V2ChannelsListResponse, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	chs, appErr := b.apiFor(pluginID).GetChannelsForTeamForUser(req.TeamID, userID, req.IncludeDeleted)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Channel, 0, len(chs))
	for _, ch := range chs {
		out = append(out, modelChannelToV2(ch))
	}
	return &gateway.V2ChannelsListResponse{Channels: out}, nil
}

func (b *PluginV2GatewayBackend) GetTeam(_ context.Context, pluginID string, req *gateway.V2GetTeamRequest) (*gateway.V2Team, error) {
	t, appErr := b.apiFor(pluginID).GetTeam(req.TeamID)
	if appErr != nil {
		return nil, appErr
	}
	return modelTeamToV2(t), nil
}

func (b *PluginV2GatewayBackend) GetTeamsForUser(ctx context.Context, pluginID string, req *gateway.V2GetTeamsForUserRequest) (*gateway.V2TeamsListResponse, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	teams, appErr := b.apiFor(pluginID).GetTeamsForUser(userID)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Team, 0, len(teams))
	for _, t := range teams {
		out = append(out, modelTeamToV2(t))
	}
	return &gateway.V2TeamsListResponse{Teams: out}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToChannel(ctx context.Context, pluginID string, req *gateway.V2HasPermissionToChannelRequest) (*gateway.V2PermissionResponse, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	allowed := b.apiFor(pluginID).HasPermissionToChannel(userID, req.ChannelID, &model.Permission{Id: req.Permission})
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToTeam(ctx context.Context, pluginID string, req *gateway.V2HasPermissionToTeamRequest) (*gateway.V2PermissionResponse, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	allowed := b.apiFor(pluginID).HasPermissionToTeam(userID, req.TeamID, &model.Permission{Id: req.Permission})
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) EnsureBotUser(_ context.Context, pluginID string, req *gateway.V2EnsureBotUserRequest) (*gateway.V2EnsureBotUserResponse, error) {
	id, err := b.apiFor(pluginID).EnsureBotUser(&model.Bot{
		Username:    req.Username,
		DisplayName: req.DisplayName,
		Description: req.Description,
	})
	if err != nil {
		return nil, err
	}
	return &gateway.V2EnsureBotUserResponse{BotUserID: id}, nil
}

func (b *PluginV2GatewayBackend) SetProfileImage(ctx context.Context, pluginID string, req *gateway.V2SetProfileImageRequest) error {
	if req == nil || strings.TrimSpace(req.UserID) == "" {
		return errors.New("pluginv2: user_id is required for SetProfileImage")
	}
	// Allow SetProfileImage only for the plugin's own bot user or the acting user.
	allowed := false
	if bot, appErr := b.app.GetBot(request.EmptyContext(b.app.Log()), req.UserID, false); appErr == nil && bot != nil && bot.OwnerId == pluginID {
		allowed = true
	}
	if !allowed {
		if _, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID); err != nil {
			return fmt.Errorf("%w: SetProfileImage restricted to acting user or plugin-owned bot", contract.ErrScopeDenied)
		}
	}
	if appErr := b.apiFor(pluginID).SetProfileImage(req.UserID, req.ImageData); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetFileInfo(_ context.Context, pluginID string, req *gateway.V2GetFileInfoRequest) (*gateway.V2FileInfo, error) {
	fi, appErr := b.apiFor(pluginID).GetFileInfo(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	return modelFileInfoToV2(fi), nil
}

func (b *PluginV2GatewayBackend) UploadFile(_ context.Context, pluginID string, req *gateway.V2UploadFileRequest) (*gateway.V2FileInfo, error) {
	fi, appErr := b.apiFor(pluginID).UploadFile(req.Data, req.ChannelID, req.Filename)
	if appErr != nil {
		return nil, appErr
	}
	return modelFileInfoToV2(fi), nil
}

func (b *PluginV2GatewayBackend) GetReactions(_ context.Context, pluginID string, req *gateway.V2GetReactionsRequest) (*gateway.V2ReactionsListResponse, error) {
	rxns, appErr := b.apiFor(pluginID).GetReactions(req.PostID)
	if appErr != nil {
		return nil, appErr
	}
	out := make([]*gateway.V2Reaction, 0, len(rxns))
	for _, r := range rxns {
		out = append(out, &gateway.V2Reaction{
			UserID:    r.UserId,
			PostID:    r.PostId,
			EmojiName: r.EmojiName,
			CreateAt:  r.CreateAt,
		})
	}
	return &gateway.V2ReactionsListResponse{Reactions: out}, nil
}

func (b *PluginV2GatewayBackend) AddReaction(ctx context.Context, pluginID string, req *gateway.V2Reaction) (*gateway.V2Reaction, error) {
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.UserID)
	if err != nil {
		return nil, err
	}
	r, appErr := b.apiFor(pluginID).AddReaction(&model.Reaction{
		UserId:    userID,
		PostId:    req.PostID,
		EmojiName: req.EmojiName,
	})
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2Reaction{
		UserID:    r.UserId,
		PostID:    r.PostId,
		EmojiName: r.EmojiName,
		CreateAt:  r.CreateAt,
	}, nil
}

func (b *PluginV2GatewayBackend) RegisterCommand(_ context.Context, pluginID string, req *gateway.V2CommandRegistration) error {
	cmd := &model.Command{
		TeamId:               req.TeamID,
		Trigger:              req.Trigger,
		DisplayName:          req.DisplayName,
		Description:          req.Description,
		AutoComplete:         req.AutoComplete,
		AutoCompleteDesc:     req.AutoCompleteDesc,
		AutoCompleteHint:     req.AutoCompleteHint,
		AutocompleteIconData: req.AutocompleteIconData,
		IconURL:              req.IconURL,
		Username:             req.Username,
	}
	if len(req.AutocompleteDataJSON) > 0 {
		var ac model.AutocompleteData
		if err := json.Unmarshal(req.AutocompleteDataJSON, &ac); err != nil {
			return fmt.Errorf("invalid autocomplete_data_json: %w", err)
		}
		cmd.AutocompleteData = &ac
	}
	return b.apiFor(pluginID).RegisterCommand(cmd)
}

func (b *PluginV2GatewayBackend) UnregisterCommand(_ context.Context, pluginID string, req *gateway.V2CommandUnregistration) error {
	return b.apiFor(pluginID).UnregisterCommand(req.TeamID, req.Trigger)
}

func (b *PluginV2GatewayBackend) GetPropertyGroup(_ context.Context, pluginID string, req *gateway.V2GetPropertyGroupRequest) (*gateway.V2PropertyGroup, error) {
	pg, err := b.apiFor(pluginID).GetPropertyGroup(req.Name)
	if err != nil {
		return nil, err
	}
	return &gateway.V2PropertyGroup{ID: pg.ID, Name: pg.Name}, nil
}

func (b *PluginV2GatewayBackend) GetPropertyField(_ context.Context, pluginID string, req *gateway.V2GetPropertyFieldRequest) (*gateway.V2PropertyField, error) {
	pf, err := b.apiFor(pluginID).GetPropertyField(req.GroupID, req.FieldID)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(pf), nil
}

func (b *PluginV2GatewayBackend) CreatePropertyField(_ context.Context, pluginID string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	mf, err := v2PropertyFieldToModel(field)
	if err != nil {
		return nil, err
	}
	created, err := b.apiFor(pluginID).CreatePropertyField(mf)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(created), nil
}

func (b *PluginV2GatewayBackend) UpdatePropertyField(_ context.Context, pluginID string, field *gateway.V2PropertyField) (*gateway.V2PropertyField, error) {
	mf, err := v2PropertyFieldToModel(field)
	if err != nil {
		return nil, err
	}
	updated, err := b.apiFor(pluginID).UpdatePropertyField(field.GroupID, mf)
	if err != nil {
		return nil, err
	}
	return modelPropertyFieldToV2(updated), nil
}

func (b *PluginV2GatewayBackend) DeletePropertyField(_ context.Context, pluginID string, req *gateway.V2DeletePropertyFieldRequest) error {
	return b.apiFor(pluginID).DeletePropertyField(req.GroupID, req.FieldID)
}

func (b *PluginV2GatewayBackend) SearchPropertyFields(_ context.Context, pluginID string, req *gateway.V2SearchPropertyFieldsRequest) (*gateway.V2PropertyFieldsListResponse, error) {
	opts := model.PropertyFieldSearchOpts{
		GroupID:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIDs:      req.TargetIDs,
		ObjectType:     req.ObjectType,
		IncludeDeleted: req.IncludeDeleted,
		PerPage:        req.PerPage,
	}
	if req.CursorID != "" {
		opts.Cursor.PropertyFieldID = req.CursorID
	}
	fields, err := b.apiFor(pluginID).SearchPropertyFields(req.GroupID, opts)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyField, 0, len(fields))
	for _, f := range fields {
		out = append(out, modelPropertyFieldToV2(f))
	}
	return &gateway.V2PropertyFieldsListResponse{Fields: out}, nil
}

func (b *PluginV2GatewayBackend) GetPropertyFieldOptions(_ context.Context, pluginID string, req *gateway.V2GetPropertyFieldOptionsRequest) (*gateway.V2PropertyFieldOptionsResponse, error) {
	page, err := b.apiFor(pluginID).GetPropertyFieldOptions("", req.FieldID, 0, "", 0)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	return &gateway.V2PropertyFieldOptionsResponse{OptionsJSON: raw}, nil
}

func (b *PluginV2GatewayBackend) SearchPropertyValues(_ context.Context, pluginID string, req *gateway.V2SearchPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	opts := model.PropertyValueSearchOpts{
		GroupID:        req.GroupID,
		TargetType:     req.TargetType,
		TargetIDs:      req.TargetIDs,
		FieldID:        req.FieldID,
		IncludeDeleted: req.IncludeDeleted,
		SinceUpdateAt:  req.SinceUpdateAt,
		PerPage:        req.PerPage,
	}
	if req.CursorID != "" {
		opts.Cursor.PropertyValueID = req.CursorID
	}
	vals, err := b.apiFor(pluginID).SearchPropertyValues(req.GroupID, opts)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyValue, 0, len(vals))
	for _, v := range vals {
		out = append(out, modelPropertyValueToV2(v))
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (b *PluginV2GatewayBackend) UpsertPropertyValue(_ context.Context, pluginID string, val *gateway.V2PropertyValue) (*gateway.V2PropertyValue, error) {
	mv := v2PropertyValueToModel(val)
	upserted, err := b.apiFor(pluginID).UpsertPropertyValue(mv)
	if err != nil {
		return nil, err
	}
	return modelPropertyValueToV2(upserted), nil
}

func (b *PluginV2GatewayBackend) UpsertPropertyValues(_ context.Context, pluginID string, req *gateway.V2UpsertPropertyValuesRequest) (*gateway.V2PropertyValuesListResponse, error) {
	mvs := make([]*model.PropertyValue, 0, len(req.Values))
	for _, v := range req.Values {
		mvs = append(mvs, v2PropertyValueToModel(v))
	}
	upserted, err := b.apiFor(pluginID).UpsertPropertyValues(mvs)
	if err != nil {
		return nil, err
	}
	out := make([]*gateway.V2PropertyValue, 0, len(upserted))
	for _, v := range upserted {
		out = append(out, modelPropertyValueToV2(v))
	}
	return &gateway.V2PropertyValuesListResponse{Values: out}, nil
}

func (b *PluginV2GatewayBackend) DeletePropertyValue(_ context.Context, pluginID string, req *gateway.V2DeletePropertyValueRequest) error {
	return b.apiFor(pluginID).DeletePropertyValue(req.GroupID, req.ValueID)
}

func (b *PluginV2GatewayBackend) KVGet(ctx context.Context, pluginID string, req *gateway.V2KVGetRequest) (*gateway.V2KVGetResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	val, found, err := b.kv.Get(ctx, pluginID, req.Key)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVGetResponse{Found: found, Value: val}, nil
}

func (b *PluginV2GatewayBackend) KVSet(ctx context.Context, pluginID string, req *gateway.V2KVSetRequest) error {
	if b.kv == nil {
		return errors.New("pluginv2: durable kv service not configured")
	}
	return b.kv.Set(ctx, pluginID, req.Key, req.Value, time.Duration(req.TTLSeconds)*time.Second)
}

func (b *PluginV2GatewayBackend) KVCompareAndSet(ctx context.Context, pluginID string, req *gateway.V2KVCompareAndSetRequest) (*gateway.V2KVCompareAndSetResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	swapped, err := b.kv.CompareAndSet(
		ctx,
		pluginID,
		req.Key,
		req.HasOldValue,
		req.OldValue,
		req.DeleteOnMatch,
		req.NewValue,
		time.Duration(req.TTLSeconds)*time.Second,
	)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVCompareAndSetResponse{Swapped: swapped}, nil
}

func (b *PluginV2GatewayBackend) KVDelete(ctx context.Context, pluginID string, req *gateway.V2KVDeleteRequest) error {
	if b.kv == nil {
		return errors.New("pluginv2: durable kv service not configured")
	}
	return b.kv.Delete(ctx, pluginID, req.Key)
}

func (b *PluginV2GatewayBackend) KVList(ctx context.Context, pluginID string, req *gateway.V2KVListRequest) (*gateway.V2KVListResponse, error) {
	if b.kv == nil {
		return nil, errors.New("pluginv2: durable kv service not configured")
	}
	keys, err := b.kv.List(ctx, pluginID, req.Prefix, req.Page, req.PerPage)
	if err != nil {
		return nil, err
	}
	return &gateway.V2KVListResponse{Keys: keys}, nil
}

func (b *PluginV2GatewayBackend) LeaseAcquire(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) (*gateway.V2LeaseResponse, error) {
	if b.leases == nil {
		return nil, errors.New("pluginv2: lease service not configured")
	}
	acquired, holder := b.leases.Acquire(pluginID, req.Key, req.HolderID, time.Duration(req.TTLSeconds)*time.Second)
	return &gateway.V2LeaseResponse{Acquired: acquired, CurrentHolder: holder}, nil
}

func (b *PluginV2GatewayBackend) LeaseRenew(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) (*gateway.V2LeaseResponse, error) {
	if b.leases == nil {
		return nil, errors.New("pluginv2: lease service not configured")
	}
	ok, holder := b.leases.Renew(pluginID, req.Key, req.HolderID, time.Duration(req.TTLSeconds)*time.Second)
	return &gateway.V2LeaseResponse{Acquired: ok, CurrentHolder: holder}, nil
}

func (b *PluginV2GatewayBackend) LeaseRelease(_ context.Context, pluginID string, req *gateway.V2LeaseRequest) error {
	if b.leases == nil {
		return errors.New("pluginv2: lease service not configured")
	}
	b.leases.Release(pluginID, req.Key, req.HolderID)
	return nil
}

func (b *PluginV2GatewayBackend) SavePluginConfig(_ context.Context, pluginID string, req *gateway.V2SavePluginConfigRequest) error {
	if appErr := b.apiFor(pluginID).SavePluginConfig(req.Config); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) GetLicense(_ context.Context, pluginID string) (*gateway.V2LicenseResponse, error) {
	lic := b.apiFor(pluginID).GetLicense()
	if lic == nil {
		return &gateway.V2LicenseResponse{Licensed: false}, nil
	}
	var featuresJSON json.RawMessage
	if lic.Features != nil {
		if raw, err := json.Marshal(lic.Features); err == nil {
			featuresJSON = raw
		}
	}
	return &gateway.V2LicenseResponse{
		ID:           lic.Id,
		SkuShortName: lic.SkuShortName,
		FeaturesJSON: featuresJSON,
		Licensed:     true,
	}, nil
}

// GetServerVersion returns a non-empty semantic version string so callers like
// pluginapi.BotService.EnsureBot never panic on an empty server version.
func (b *PluginV2GatewayBackend) GetServerVersion(_ context.Context, pluginID string) (*gateway.V2ServerVersionResponse, error) {
	ver := strings.TrimSpace(b.apiFor(pluginID).GetServerVersion())
	if ver == "" {
		ver = strings.TrimSpace(model.CurrentVersion)
	}
	return &gateway.V2ServerVersionResponse{Version: ver}, nil
}

func (b *PluginV2GatewayBackend) GetUserByUsername(_ context.Context, pluginID string, req *gateway.V2GetUserByUsernameRequest) (*gateway.V2User, error) {
	u, appErr := b.apiFor(pluginID).GetUserByUsername(req.Username)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(u), nil
}

func (b *PluginV2GatewayBackend) UpdateUser(ctx context.Context, pluginID string, req *gateway.V2UpdateUserRequest) (*gateway.V2User, error) {
	if req == nil || req.User == nil {
		return nil, errors.New("pluginv2: user is required")
	}
	userID, err := b.enforceActorUserMatch(ctx, pluginID, req.User.ID)
	if err != nil {
		return nil, err
	}
	existing, appErr := b.apiFor(pluginID).GetUser(userID)
	if appErr != nil {
		return nil, appErr
	}
	// Copy only profile fields: a plugin may not change Roles, Password, AuthData, AuthService, or MFA.
	u := existing.DeepCopy()
	if req.User.Username != "" {
		u.Username = req.User.Username
	}
	if req.User.Email != "" {
		u.Email = req.User.Email
	}
	u.FirstName = req.User.FirstName
	u.LastName = req.User.LastName
	u.Nickname = req.User.Nickname
	if req.User.Locale != "" {
		u.Locale = req.User.Locale
	}
	if len(req.User.Props) > 0 {
		u.Props = model.StringMap(req.User.Props)
	}
	updated, appErr := b.apiFor(pluginID).UpdateUser(u)
	if appErr != nil {
		return nil, appErr
	}
	return modelUserToV2(updated), nil
}

func (b *PluginV2GatewayBackend) OpenInteractiveDialog(_ context.Context, pluginID string, req *gateway.V2OpenInteractiveDialogRequest) error {
	var dialog model.OpenDialogRequest
	if err := json.Unmarshal(req.DialogJSON, &dialog); err != nil {
		return fmt.Errorf("invalid dialog_json: %w", err)
	}
	if appErr := b.apiFor(pluginID).OpenInteractiveDialog(dialog); appErr != nil {
		return appErr
	}
	return nil
}

func (b *PluginV2GatewayBackend) LogAuditRec(_ context.Context, pluginID string, req *gateway.V2LogAuditRecRequest) error {
	var rec model.AuditRecord
	if err := json.Unmarshal(req.RecordJSON, &rec); err != nil {
		return fmt.Errorf("invalid record_json: %w", err)
	}
	b.apiFor(pluginID).LogAuditRec(&rec)
	return nil
}

func (b *PluginV2GatewayBackend) RegisterChannelGuard(_ context.Context, pluginID string, req *gateway.V2ChannelGuardRequest) error {
	if b.filterStore == nil {
		return errors.New("pluginv2: filter store not configured")
	}
	_, err := b.filterStore.RegisterChannelGuard(pluginID, req.ChannelIDs)
	return err
}

func (b *PluginV2GatewayBackend) UnregisterChannelGuard(_ context.Context, pluginID string, req *gateway.V2ChannelGuardRequest) error {
	if b.filterStore == nil {
		return errors.New("pluginv2: filter store not configured")
	}
	_, err := b.filterStore.UnregisterChannelGuard(pluginID, req.ChannelIDs)
	return err
}

func (b *PluginV2GatewayBackend) HasPermissionToFileAction(_ context.Context, pluginID string, req *gateway.V2HasPermissionToFileActionRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToFileAction(req.SessionID, req.FileID, req.Action)
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

func (b *PluginV2GatewayBackend) HasPermissionToChannelAction(_ context.Context, pluginID string, req *gateway.V2HasPermissionToChannelActionRequest) (*gateway.V2PermissionResponse, error) {
	allowed := b.apiFor(pluginID).HasPermissionToChannelAction(req.SessionID, req.ChannelID, req.Action)
	return &gateway.V2PermissionResponse{Allowed: allowed}, nil
}

const clusterEventPluginV2ReplicaEvent = model.ClusterEvent("plugin_v2_replica_event")

// HandlePluginV2ReplicaEvent processes a replicated Plugin v2 event delivered from a
// peer Core node (via ClusterMessage or an injected replica broadcaster).
func (s *Server) HandlePluginV2ReplicaEvent(pluginID, topic string, payload []byte) error {
	if topic == filters.TopicFilterSync {
		if fs := s.PluginV2FilterStore(); fs != nil {
			_, err := filters.HandleReplicaFilterSync(fs, pluginID, topic, payload)
			return err
		}
	}
	return nil
}

func (b *PluginV2GatewayBackend) BroadcastReplicaEvent(ctx context.Context, pluginID string, req *gateway.V2ReplicaEvent) error {
	if b.broadcaster != nil {
		return b.broadcaster(ctx, pluginID, req.Topic, req.Payload)
	}
	if b.app != nil && b.app.Cluster() != nil {
		b.app.Cluster().SendClusterMessage(&model.ClusterMessage{
			Event:    clusterEventPluginV2ReplicaEvent,
			SendType: model.ClusterSendReliable,
			Props: map[string]string{
				"plugin_id": pluginID,
				"topic":     req.Topic,
			},
			Data: req.Payload,
		})
	}
	return nil
}

// FilesWritePrefix writes archive/export bytes to Core's configured filestore using Core's own
// FileSettings (so storage secrets never leave Core), strictly scoped to the plugin's declared prefix.
func (b *PluginV2GatewayBackend) FilesWritePrefix(_ context.Context, pluginID string, req *gateway.V2FilesWritePrefixRequest) (*gateway.V2FilesWritePrefixResponse, error) {
	if b.scoped == nil {
		return nil, fmt.Errorf("%w: scoped gateway not configured", contract.ErrFilestorePrefixDenied)
	}
	cleanedPath, err := b.scoped.ValidateFilestorePath(pluginID, req.Path)
	if err != nil {
		return nil, err
	}
	written, appErr := b.app.WriteFile(bytes.NewReader(req.Data), cleanedPath)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2FilesWritePrefixResponse{
		Path:         cleanedPath,
		BytesWritten: written,
	}, nil
}

// FilesReadContentStream opens a direct filestore io.ReadCloser for plugins granted
// files:read_all_bypass_membership, avoiding full-file buffering in Core.
func (b *PluginV2GatewayBackend) FilesReadContentStream(_ context.Context, pluginID string, req *gateway.V2FilesReadContentRequest) (io.ReadCloser, error) {
	fi, appErr := b.apiFor(pluginID).GetFileInfo(req.FileID)
	if appErr != nil {
		return nil, appErr
	}
	rc, appErr := b.app.FileReader(fi.Path)
	if appErr != nil {
		return nil, appErr
	}
	return rc, nil
}

// FilesReadContent performs a privileged file read for plugins granted files:read_all_bypass_membership.
func (b *PluginV2GatewayBackend) FilesReadContent(ctx context.Context, pluginID string, req *gateway.V2FilesReadContentRequest) (*gateway.V2FilesReadContentResponse, error) {
	rc, err := b.FilesReadContentStream(ctx, pluginID, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	return &gateway.V2FilesReadContentResponse{Data: data}, nil
}

func (b *PluginV2GatewayBackend) RegisterReplica(_ context.Context, pluginID string, req *gateway.V2RegisterReplicaRequest) (*gateway.V2RegisterReplicaResponse, error) {
	if req == nil {
		return &gateway.V2RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: "missing register_replica request",
		}, nil
	}
	if req.PluginID != "" && !strings.EqualFold(req.PluginID, pluginID) {
		return nil, fmt.Errorf("%w: replica plugin_id %q does not match caller %q", contract.ErrCrossPluginDeny, req.PluginID, pluginID)
	}
	gotSHA := strings.TrimSpace(req.PermissionsSHA256)
	if gotSHA == "" {
		return &gateway.V2RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: "permissions_sha256 is required",
		}, nil
	}
	if b.scoped == nil {
		return &gateway.V2RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: "scoped gateway not configured",
		}, nil
	}
	grant, ok := b.scoped.GetGrant(pluginID)
	if !ok || grant == nil {
		return &gateway.V2RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: fmt.Sprintf("plugin grant not found for %q", pluginID),
		}, nil
	}
	expectedSHA := grant.Manifest.PermissionsSHA256()
	if !strings.EqualFold(gotSHA, expectedSHA) {
		return &gateway.V2RegisterReplicaResponse{
			Accepted:     false,
			RejectReason: fmt.Sprintf("permissions_sha256 mismatch: replica=%s expected=%s", gotSHA, expectedSHA),
		}, nil
	}
	consentEval := b.consent
	if consentEval == nil && b.app != nil && b.app.Srv() != nil {
		consentEval = b.app.Srv().PluginV2ConsentEvaluator()
	}
	if consentEval != nil {
		dec := consentEval.Evaluate(contract.SurfaceReplicaReg, grant.Manifest)
		if !dec.Allowed {
			return &gateway.V2RegisterReplicaResponse{
				Accepted:     false,
				RejectReason: fmt.Sprintf("consent rejected (%s): %s", dec.RequiredTier, dec.Reason),
			}, nil
		}
	}

	iso := string(grant.Manifest.IsolationLevel)
	if iso == "" || iso == string(contract.IsolationNone) {
		iso = "isolated"
		if strings.TrimSpace(req.IsolationLevel) != "" {
			iso = strings.TrimSpace(req.IsolationLevel)
		}
	}
	if b.app != nil && b.app.Srv() != nil {
		if reg := b.app.Srv().PluginV2Registry(); reg != nil {
			if entry, regOK := reg.Get(pluginID); regOK && entry.LegacySharedDBOptIn {
				iso = "shared"
			}
		}
	}
	return &gateway.V2RegisterReplicaResponse{
		Accepted:       true,
		IsolationLevel: iso,
	}, nil
}

func (b *PluginV2GatewayBackend) UpdateHookFilter(ctx context.Context, pluginID string, req *gateway.V2UpdateHookFilterRequest) (*gateway.V2UpdateHookFilterResponse, error) {
	if b.filterStore == nil {
		return nil, errors.New("pluginv2: filter store not configured")
	}
	if req.HookName == "" {
		return nil, errors.New("pluginv2: hook_name is required")
	}
	if model.HookFailsClosed(req.HookName) {
		return nil, fmt.Errorf("pluginv2: %s cannot be filtered; its fail policy is set by hook_fail_policies in the manifest", req.HookName)
	}
	newRev, err := b.filterStore.UpdateHookFilter(
		ctx,
		pluginID,
		req.HookName,
		req.ExpectedRevision,
		req.ChannelIDs,
		filters.FailPolicy(req.FailPolicy),
		nil,
		nil,
	)
	if err != nil {
		return nil, err
	}
	return &gateway.V2UpdateHookFilterResponse{NewRevision: newRev}, nil
}

func (b *PluginV2GatewayBackend) CacheGet(ctx context.Context, pluginID string, req *gateway.V2CacheGetRequest) (*gateway.V2CacheGetResponse, error) {
	if b.cache == nil {
		return nil, errors.New("pluginv2: cache service not configured")
	}
	val, found, err := b.cache.Get(ctx, registry.PGSlug(pluginID), req.Key)
	if err != nil {
		return nil, err
	}
	return &gateway.V2CacheGetResponse{Found: found, Value: val}, nil
}

func (b *PluginV2GatewayBackend) CacheSet(ctx context.Context, pluginID string, req *gateway.V2CacheSetRequest) error {
	if b.cache == nil {
		return errors.New("pluginv2: cache service not configured")
	}
	return b.cache.Set(ctx, registry.PGSlug(pluginID), req.Key, req.Value, time.Duration(req.TTLSeconds)*time.Second)
}

func (b *PluginV2GatewayBackend) CacheDelete(ctx context.Context, pluginID string, req *gateway.V2CacheDeleteRequest) error {
	if b.cache == nil {
		return errors.New("pluginv2: cache service not configured")
	}
	return b.cache.Delete(ctx, registry.PGSlug(pluginID), req.Key)
}

func (b *PluginV2GatewayBackend) CacheIncrWithTTL(ctx context.Context, pluginID string, req *gateway.V2CacheIncrWithTTLRequest) (*gateway.V2CacheIncrWithTTLResponse, error) {
	if b.cache == nil {
		return nil, errors.New("pluginv2: cache service not configured")
	}
	val, err := b.cache.IncrWithTTL(ctx, registry.PGSlug(pluginID), req.Key, req.Delta, time.Duration(req.TTLSeconds)*time.Second)
	if err != nil {
		return nil, err
	}
	return &gateway.V2CacheIncrWithTTLResponse{Value: val}, nil
}

func (b *PluginV2GatewayBackend) ClusterListNodes(_ context.Context, _ string) (*gateway.V2ClusterNodesResponse, error) {
	rctx := request.EmptyContext(b.app.Log())
	infos, err := b.app.GetClusterStatus(rctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(infos))
	for _, info := range infos {
		if info != nil && info.Id != "" {
			ids = append(ids, info.Id)
		}
	}
	if len(ids) == 0 {
		if host, hErr := os.Hostname(); hErr == nil && host != "" {
			ids = append(ids, host)
		} else {
			ids = append(ids, "local")
		}
	}
	return &gateway.V2ClusterNodesResponse{NodeIDs: ids}, nil
}

func (b *PluginV2GatewayBackend) ChannelsGetAdmins(_ context.Context, _ string, req *gateway.V2ChannelsGetAdminsRequest) (*gateway.V2UserIDsResponse, error) {
	if req.ChannelID == "" {
		return nil, errors.New("pluginv2: channel_id is required")
	}
	limit := int(req.Limit)
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	rctx := request.EmptyContext(b.app.Log())
	admins := make([]string, 0)
	const pageSize = 200
	for page := 0; len(admins) < limit; page++ {
		members, appErr := b.app.GetChannelMembersPage(rctx, req.ChannelID, page, pageSize)
		if appErr != nil {
			return nil, appErr
		}
		if len(members) == 0 {
			break
		}
		for _, m := range members {
			if m.SchemeAdmin || strings.Contains(m.Roles, model.ChannelAdminRoleId) {
				admins = append(admins, m.UserId)
				if len(admins) >= limit {
					break
				}
			}
		}
		if len(members) < pageSize {
			break
		}
	}
	return &gateway.V2UserIDsResponse{UserIDs: admins}, nil
}

func (b *PluginV2GatewayBackend) ChannelsGetSchemeRoles(_ context.Context, _ string, req *gateway.V2ChannelsGetSchemeRolesRequest) (*gateway.V2SchemeRolesResponse, error) {
	if req.ChannelID == "" {
		return nil, errors.New("pluginv2: channel_id is required")
	}
	rctx := request.EmptyContext(b.app.Log())
	guestRole, userRole, adminRole, appErr := b.app.GetSchemeRolesForChannel(rctx, req.ChannelID)
	if appErr != nil {
		return nil, appErr
	}
	return &gateway.V2SchemeRolesResponse{
		ChannelUserRole:  userRole,
		ChannelAdminRole: adminRole,
		ChannelGuestRole: guestRole,
	}, nil
}

func (b *PluginV2GatewayBackend) PostsQueryByProp(_ context.Context, pluginID string, req *gateway.V2PostsQueryByPropRequest) (*gateway.V2PostsListResponse, error) {
	if req.ChannelID == "" || req.Key == "" {
		return nil, errors.New("pluginv2: channel_id and key are required")
	}
	api := b.apiFor(pluginID)
	const perPage = 200
	const maxPages = 10
	matched := make([]*gateway.V2Post, 0)
	for page := range maxPages {
		pl, appErr := api.GetPostsForChannel(req.ChannelID, page, perPage)
		if appErr != nil {
			return nil, appErr
		}
		if pl == nil || len(pl.Order) == 0 {
			break
		}
		for _, id := range pl.Order {
			p := pl.Posts[id]
			if p == nil {
				continue
			}
			val, exists := p.GetProps()[req.Key]
			if exists && fmt.Sprint(val) == req.Value {
				matched = append(matched, modelPostToV2(p))
			}
		}
		if len(pl.Order) < perPage {
			break
		}
	}
	return &gateway.V2PostsListResponse{Posts: matched}, nil
}

func (b *PluginV2GatewayBackend) FilesAttachToPost(_ context.Context, pluginID string, req *gateway.V2FilesAttachToPostRequest) error {
	if req.FileID == "" || req.PostID == "" || req.ChannelID == "" {
		return errors.New("pluginv2: file_id, channel_id, and post_id are required")
	}
	api := b.apiFor(pluginID)
	fi, appErr := api.GetFileInfo(req.FileID)
	if appErr != nil {
		return appErr
	}
	rctx := request.EmptyContext(b.app.Log())
	return b.app.Srv().Store().FileInfo().AttachToPost(rctx, req.FileID, req.PostID, req.ChannelID, fi.CreatorId)
}

func (b *PluginV2GatewayBackend) RecordPostDeliveryToPlugins(_ context.Context, pluginID string, req *gateway.V2RecordPostDeliveryRequest) error {
	if req.PostID == "" {
		return errors.New("pluginv2: post_id is required")
	}
	rec := &model.AuditRecord{
		EventName: "plugin_v2_post_delivery",
		Status:    model.AuditStatusSuccess,
		Actor: model.AuditEventActor{
			UserId: pluginID,
		},
		EventData: model.AuditEventData{
			Parameters: map[string]any{
				"post_id":    req.PostID,
				"plugin_ids": req.PluginIDs,
			},
		},
	}
	b.apiFor(pluginID).LogAuditRec(rec)
	return nil
}

func decodeV2PostProps(strProps map[string]string, rawJSON json.RawMessage) (model.StringInterface, error) {
	out := model.StringInterface{}
	if len(rawJSON) > 0 {
		if err := json.Unmarshal(rawJSON, &out); err != nil {
			return nil, fmt.Errorf("invalid props_json: %w", err)
		}
	}
	for k, v := range strProps {
		out[k] = v
	}
	return out, nil
}

func modelPostToV2(p *model.Post) *gateway.V2Post {
	if p == nil {
		return nil
	}
	out := &gateway.V2Post{
		ID:        p.Id,
		ChannelID: p.ChannelId,
		UserID:    p.UserId,
		Message:   p.Message,
		Type:      p.Type,
		RootID:    p.RootId,
		FileIDs:   []string(p.FileIds),
		CreateAt:  p.CreateAt,
		UpdateAt:  p.UpdateAt,
		DeleteAt:  p.DeleteAt,
	}
	if props := p.GetProps(); len(props) > 0 {
		if raw, err := json.Marshal(props); err == nil {
			out.PropsJSON = raw
		}
		strProps := make(map[string]string, len(props))
		for k, v := range props {
			if s, ok := v.(string); ok {
				strProps[k] = s
			}
		}
		if len(strProps) > 0 {
			out.Props = strProps
		}
	}
	return out
}

func modelPostListToV2(pl *model.PostList) *gateway.V2PostsListResponse {
	if pl == nil {
		return &gateway.V2PostsListResponse{}
	}
	out := make([]*gateway.V2Post, 0, len(pl.Order))
	for _, id := range pl.Order {
		if p, ok := pl.Posts[id]; ok {
			out = append(out, modelPostToV2(p))
		}
	}
	return &gateway.V2PostsListResponse{Posts: out}
}

func modelUserToV2(u *model.User) *gateway.V2User {
	if u == nil {
		return nil
	}
	var props map[string]string
	if len(u.Props) > 0 {
		props = maps.Clone(u.Props)
	}
	return &gateway.V2User{
		ID:        u.Id,
		Username:  u.Username,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Nickname:  u.Nickname,
		Roles:     u.Roles,
		IsBot:     u.IsBot,
		DeleteAt:  u.DeleteAt,
		Props:     props,
		Locale:    u.Locale,
	}
}

func modelChannelToV2(ch *model.Channel) *gateway.V2Channel {
	if ch == nil {
		return nil
	}
	return &gateway.V2Channel{
		ID:          ch.Id,
		TeamID:      ch.TeamId,
		Type:        string(ch.Type),
		Name:        ch.Name,
		DisplayName: ch.DisplayName,
		Header:      ch.Header,
		Purpose:     ch.Purpose,
		DeleteAt:    ch.DeleteAt,
	}
}

func modelTeamToV2(t *model.Team) *gateway.V2Team {
	if t == nil {
		return nil
	}
	return &gateway.V2Team{
		ID:          t.Id,
		Name:        t.Name,
		DisplayName: t.DisplayName,
		Type:        t.Type,
		DeleteAt:    t.DeleteAt,
	}
}

func modelFileInfoToV2(fi *model.FileInfo) *gateway.V2FileInfo {
	if fi == nil {
		return nil
	}
	return &gateway.V2FileInfo{
		ID:        fi.Id,
		UserID:    fi.CreatorId,
		PostID:    fi.PostId,
		ChannelID: fi.ChannelId,
		Name:      fi.Name,
		Extension: fi.Extension,
		Size:      fi.Size,
		MimeType:  fi.MimeType,
		CreateAt:  fi.CreateAt,
	}
}

func modelPropertyFieldToV2(pf *model.PropertyField) *gateway.V2PropertyField {
	if pf == nil {
		return nil
	}
	out := &gateway.V2PropertyField{
		ID:         pf.ID,
		GroupID:    pf.GroupID,
		Name:       pf.Name,
		Type:       string(pf.Type),
		TargetID:   pf.TargetID,
		TargetType: pf.TargetType,
		ObjectType: pf.ObjectType,
		CreateAt:   pf.CreateAt,
		UpdateAt:   pf.UpdateAt,
		DeleteAt:   pf.DeleteAt,
	}
	if len(pf.Attrs) > 0 {
		if raw, err := json.Marshal(pf.Attrs); err == nil {
			out.AttrsJSON = raw
		}
	}
	return out
}

func v2PropertyFieldToModel(pf *gateway.V2PropertyField) (*model.PropertyField, error) {
	out := &model.PropertyField{
		ID:         pf.ID,
		GroupID:    pf.GroupID,
		Name:       pf.Name,
		Type:       model.PropertyFieldType(pf.Type),
		TargetID:   pf.TargetID,
		TargetType: pf.TargetType,
		ObjectType: pf.ObjectType,
	}
	if len(pf.AttrsJSON) > 0 {
		var attrs model.StringInterface
		if err := json.Unmarshal(pf.AttrsJSON, &attrs); err != nil {
			return nil, fmt.Errorf("invalid attrs_json: %w", err)
		}
		out.Attrs = attrs
	}
	return out, nil
}

func modelPropertyValueToV2(pv *model.PropertyValue) *gateway.V2PropertyValue {
	if pv == nil {
		return nil
	}
	return &gateway.V2PropertyValue{
		ID:         pv.ID,
		TargetID:   pv.TargetID,
		TargetType: pv.TargetType,
		GroupID:    pv.GroupID,
		FieldID:    pv.FieldID,
		ValueJSON:  pv.Value,
		CreateAt:   pv.CreateAt,
		UpdateAt:   pv.UpdateAt,
		DeleteAt:   pv.DeleteAt,
	}
}

func v2PropertyValueToModel(pv *gateway.V2PropertyValue) *model.PropertyValue {
	return &model.PropertyValue{
		ID:         pv.ID,
		TargetID:   pv.TargetID,
		TargetType: pv.TargetType,
		GroupID:    pv.GroupID,
		FieldID:    pv.FieldID,
		Value:      pv.ValueJSON,
	}
}
