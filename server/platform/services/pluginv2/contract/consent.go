// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	sdkcontract "github.com/mattermost/mattermost/server/public/pluginv2/contract"
)

// RiskTier classifies plugin permission risk for install and upgrade consent.
type RiskTier = sdkcontract.RiskTier

const (
	TierStandard   RiskTier = sdkcontract.TierStandard
	TierElevated   RiskTier = sdkcontract.TierElevated
	TierPrivileged RiskTier = sdkcontract.TierPrivileged
)

// InstallSurface identifies an install path. Every surface must evaluate consent identically.
type InstallSurface string

const (
	SurfaceSystemConsole InstallSurface = "system_console"
	SurfaceMMCTL         InstallSurface = "mmctl"
	SurfacePrepackaged   InstallSurface = "prepackaged"
	SurfaceConfig        InstallSurface = "config"
	SurfaceGitOpsCR      InstallSurface = "gitops_cr"
	SurfaceReplicaReg    InstallSurface = "register_replica"
)

// AllSurfaces lists all six consent evaluation surfaces.
var AllSurfaces = []InstallSurface{
	SurfaceSystemConsole,
	SurfaceMMCTL,
	SurfacePrepackaged,
	SurfaceConfig,
	SurfaceGitOpsCR,
	SurfaceReplicaReg,
}

// IsolationLevel records the database isolation posture for a plugin.
type IsolationLevel = sdkcontract.IsolationLevel

const (
	IsolationNone   IsolationLevel = sdkcontract.IsolationNone
	IsolationShared IsolationLevel = sdkcontract.IsolationShared
)

// ManifestPermissions is the canonical permission block hashed into permissions_sha256.
type ManifestPermissions = sdkcontract.ManifestPermissions

const (
	DatabaseAccessAllTables = sdkcontract.DatabaseAccessAllTables
	ScopeKVOwn              = sdkcontract.ScopeKVOwn

	ApproverAutoStandard = "system:auto_standard"

	ApprovalStatePending  = "pending"
	ApprovalStateApproved = "approved"
	ApprovalStateRevoked  = "revoked"

	PrivilegedConsentWarning = "WARNING: This plugin gets full access to the Mattermost database: it can read, change and delete everything in it. An administrator must acknowledge this before the plugin is installed."

	FullConfigConsentWarning = "WARNING: This plugin gets the whole Mattermost configuration, including the database address and password, the S3 keys and all other secrets, and full access to the database: it can read, change and delete everything in it. An administrator must acknowledge this before the plugin is installed."
)

// ReasonPrivilegedNotAcknowledged is the Reason when a Privileged plugin was approved without the
// admin's acknowledgement.
const ReasonPrivilegedNotAcknowledged = "Privileged plugin requires explicit admin acknowledgement"

// ReasonPrivilegedDisabled is the Reason when AllowPrivilegedPlugins is off.
const ReasonPrivilegedDisabled = "Privileged plugins are turned off (PluginSettings.AllowPrivilegedPlugins)"

// ReasonApprovalsUnavailable is the Reason when it is not known whether the plugin is approved.
const ReasonApprovalsUnavailable = "failed to load plugin approvals from store"

// PrivilegedAuditEvent records privileged grant, install, and use actions for compliance auditing.
type PrivilegedAuditEvent struct {
	EventType         string         `json:"event_type"` // privileged_grant | privileged_install | privileged_use
	PluginID          string         `json:"plugin_id"`
	Actor             string         `json:"actor,omitempty"`
	Surface           InstallSurface `json:"surface,omitempty"`
	PermissionsSHA256 string         `json:"permissions_sha256,omitempty"`
	Details           string         `json:"details,omitempty"`
	Timestamp         time.Time      `json:"timestamp"`

	approvedAt time.Time // of the approval behind a privileged_install event
}

// IsPrivilegedManifest reports whether a manifest requests direct access to all tables.
func IsPrivilegedManifest(m ManifestPermissions) bool {
	return m.DatabaseAccess == DatabaseAccessAllTables
}

// ApprovalRecord stores an admin's approval (or pending request) for a specific permissions_sha256.
type ApprovalRecord struct {
	PluginID                 string
	PermissionsSHA256        string
	State                    string // pending | approved | revoked (empty treated as approved for backwards compatibility)
	Tier                     RiskTier
	IsolationLevel           IsolationLevel
	ApprovedBy               string
	ApprovedAt               time.Time
	ExpiresAt                time.Time // Zero means non-expiring.
	Revoked                  bool
	PrivilegedAcknowledged   bool
	AcknowledgedCapabilities []string
	ApprovalSource           string
	BundleOrImageDigest      string
	SignatureVerified        bool

	PluginName     string
	PluginVersion  string
	Permissions    ManifestPermissions
	Justifications map[string]string
	RequestedAt    time.Time // Set while a refused install of this version waits for approval.

	// Written to the history only.
	ApprovedByUsername string
	SignOff            string
}

// Snapshot returns the plugin version that this record is about.
func (a ApprovalRecord) Snapshot() PermissionSnapshot {
	return PermissionSnapshot{Name: a.PluginName, Version: a.PluginVersion, Permissions: a.Permissions, Justifications: a.Justifications}
}

func (a ApprovalRecord) IsValidAt(now time.Time) bool {
	if a.Revoked {
		return false
	}
	if a.State != "" && a.State != ApprovalStateApproved {
		return false
	}
	if !a.ExpiresAt.IsZero() && !now.Before(a.ExpiresAt) {
		return false
	}
	return true
}

// ConsentDecision is the uniform decision returned across all six surfaces.
type ConsentDecision struct {
	Allowed            bool
	RequiredTier       RiskTier
	RequiresReapproval bool
	Reason             string
	ConfirmedIsolation IsolationLevel
	PrivilegedWarning  string
	ApprovalExpiresAt  time.Time // Zero if the approval behind an allowed decision does not expire.
}

// ConsentEvaluator evaluates install, upgrade, rollback, and RegisterReplica decisions
// identically across all install surfaces.
type ConsentEvaluator struct {
	mu     sync.RWMutex
	active map[string]ManifestPermissions
	// activeGeneration changes with every write to active.
	activeGeneration uint64
	nowFn            func() time.Time
	auditLog         []PrivilegedAuditEvent
	auditSink        func(PrivilegedAuditEvent)
	store            ApprovalStore

	privilegedAllowed func() bool // nil allows

	decisions decisionCache
	// installAudited holds the approval time of each privileged_install event, by plugin, hash and
	// surface, so that every approval is reported once and not at every evaluation.
	installAudited map[string]time.Time
}

const maxAuditLog = 1000

func NewConsentEvaluator() *ConsentEvaluator {
	e := &ConsentEvaluator{
		active: make(map[string]ManifestPermissions),
		nowFn:  time.Now,

		installAudited: make(map[string]time.Time),
	}
	e.store = newMemoryApprovalStore(e.clock)
	return e
}

const approvalStoreTimeout = 5 * time.Second

// Store returns the approval store. Without a database it keeps approvals in memory.
func (e *ConsentEvaluator) Store() ApprovalStore {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.store
}

// SetStore attaches a durable ApprovalStore (e.g. PGApprovalStore) after checking that it can be read.
func (e *ConsentEvaluator) SetStore(ctx context.Context, store ApprovalStore) error {
	if store == nil {
		store = newMemoryApprovalStore(e.clock)
	}
	if _, err := store.ListAllApprovals(ctx); err != nil {
		return err
	}
	e.mu.Lock()
	e.store = store
	e.mu.Unlock()
	return nil
}

func (e *ConsentEvaluator) SetClock(fn func() time.Time) {
	e.mu.Lock()
	e.nowFn = fn
	e.mu.Unlock()
}

// SetPrivilegedAllowed registers the check for PluginSettings.AllowPrivilegedPlugins. While it
// returns false, Evaluate denies every Privileged plugin, approved or not.
func (e *ConsentEvaluator) SetPrivilegedAllowed(fn func() bool) {
	e.mu.Lock()
	e.privilegedAllowed = fn
	e.mu.Unlock()
}

// SetAuditSink registers an optional callback invoked for every privileged grant, install, and use.
func (e *ConsentEvaluator) SetAuditSink(fn func(PrivilegedAuditEvent)) {
	e.mu.Lock()
	e.auditSink = fn
	e.mu.Unlock()
}

// AuditLog returns a snapshot of all recorded privileged audit events.
func (e *ConsentEvaluator) AuditLog() []PrivilegedAuditEvent {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]PrivilegedAuditEvent, len(e.auditLog))
	copy(out, e.auditLog)
	return out
}

func (e *ConsentEvaluator) emitPrivilegedAudit(ev PrivilegedAuditEvent) {
	e.mu.Lock()
	if ev.EventType == "privileged_install" {
		key := ev.PluginID + "|" + ev.PermissionsSHA256 + "|" + string(ev.Surface)
		if at, ok := e.installAudited[key]; ok && at.Equal(ev.approvedAt) {
			e.mu.Unlock()
			return
		}
		e.installAudited[key] = ev.approvedAt
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = e.nowFn().UTC()
	}
	e.auditLog = append(e.auditLog, ev)
	if n := len(e.auditLog); n > maxAuditLog {
		e.auditLog = slices.Delete(e.auditLog, 0, n-maxAuditLog)
	}
	sink := e.auditSink
	e.mu.Unlock()
	if sink != nil {
		sink(ev)
	}
}

// RecordPrivilegedUse emits an audit event whenever a privileged plugin exercises all-table access.
func (e *ConsentEvaluator) RecordPrivilegedUse(pluginID, actor, details string) {
	e.emitPrivilegedAudit(PrivilegedAuditEvent{
		EventType: "privileged_use",
		PluginID:  pluginID,
		Actor:     actor,
		Details:   details,
	})
}

// RecordApproval stores rec, replacing any record with the same plugin and hash.
func (e *ConsentEvaluator) RecordApproval(rec ApprovalRecord) error {
	_, _, err := e.UpdateApproval(context.Background(), rec.PluginID, rec.PermissionsSHA256, func(*ApprovalRecord) (ApprovalRecord, error) {
		return rec, nil
	})
	return err
}

// UpdateApproval changes one approval. See ApprovalStore.UpdateApproval.
func (e *ConsentEvaluator) UpdateApproval(ctx context.Context, pluginID, sha string, fn func(current *ApprovalRecord) (ApprovalRecord, error)) (ApprovalRecord, *ApprovalEvent, error) {
	defer e.InvalidateDecisions(pluginID)
	ctx, cancel := context.WithTimeout(ctx, approvalStoreTimeout)
	defer cancel()
	rec, event, err := e.Store().UpdateApproval(ctx, pluginID, sha, fn)
	if err != nil {
		return ApprovalRecord{}, nil, err
	}
	if event != nil && rec.PrivilegedAcknowledged {
		e.emitPrivilegedAudit(PrivilegedAuditEvent{
			EventType:         "privileged_grant",
			PluginID:          rec.PluginID,
			Actor:             rec.ApprovedBy,
			PermissionsSHA256: rec.PermissionsSHA256,
			Details:           "admin acknowledged a privileged grant",
		})
	}
	return rec, event, nil
}

func (e *ConsentEvaluator) RevokeApproval(pluginID, sha string) {
	_ = e.RevokeApprovalContext(context.Background(), pluginID, sha)
}

func (e *ConsentEvaluator) RevokeApprovalContext(ctx context.Context, pluginID, sha string) error {
	_, err := e.RevokeApprovalBy(ctx, pluginID, sha, ApprovalActor{})
	return err
}

// RevokeApprovalBy revokes one or all approvals of a plugin and returns the history events it added.
func (e *ConsentEvaluator) RevokeApprovalBy(ctx context.Context, pluginID, sha string, actor ApprovalActor) ([]ApprovalEvent, error) {
	defer e.InvalidateDecisions(pluginID)
	ctx, cancel := context.WithTimeout(ctx, approvalStoreTimeout)
	defer cancel()
	return e.Store().RevokeApproval(ctx, pluginID, sha, actor)
}

func (e *ConsentEvaluator) SetActiveManifest(m ManifestPermissions) {
	e.mu.Lock()
	e.active[m.PluginID] = m
	e.activeGeneration++
	e.mu.Unlock()
}

// ListApprovals returns all recorded approvals for pluginID.
func (e *ConsentEvaluator) ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, approvalStoreTimeout)
	defer cancel()
	return e.Store().ListApprovals(ctx, pluginID)
}

// ListAllApprovals returns all recorded approvals across all plugins.
func (e *ConsentEvaluator) ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, approvalStoreTimeout)
	defer cancel()
	return e.Store().ListAllApprovals(ctx)
}

type consentSnapshot struct {
	now       time.Time
	active    ManifestPermissions
	hasActive bool
	approvals []ApprovalRecord
}

const maxSnapshotReads = 10

// snapshot reads the active manifest and the approvals as they were at one moment, so a decision
// never pairs a manifest with approvals from another time. It reads again if the manifest changed.
func (e *ConsentEvaluator) snapshot(pluginID string) (consentSnapshot, error) {
	for range maxSnapshotReads {
		e.mu.RLock()
		generation := e.activeGeneration
		snap := consentSnapshot{now: e.nowFn()}
		snap.active, snap.hasActive = e.active[pluginID]
		e.mu.RUnlock()

		var err error
		if snap.approvals, err = e.ListApprovals(context.Background(), pluginID); err != nil {
			return consentSnapshot{}, err
		}

		e.mu.RLock()
		unchanged := generation == e.activeGeneration
		e.mu.RUnlock()
		if unchanged {
			return snap, nil
		}
	}
	return consentSnapshot{}, errors.New("contract: the active manifest keeps changing")
}

// Evaluate applies the consent and upgrade-diff rules, which are the same on every surface:
//   - Standard tier is approved automatically.
//   - Elevated and Privileged tiers require an unexpired, unrevoked approval for permissions_sha256.
//     For the Privileged tier it must include the admin's acknowledgement.
//   - A strict narrowing of the active manifest is covered by the active manifest's approval,
//     unless it is still Privileged. Any widening needs a new approval.
//   - A permissions_sha256 whose approval is expired or revoked is rejected, so rollback
//     cannot revive it.
func (e *ConsentEvaluator) Evaluate(surface InstallSurface, candidate ManifestPermissions) ConsentDecision {
	return e.EvaluateSnapshot(surface, PermissionSnapshot{Permissions: candidate})
}

// EvaluateSnapshot is Evaluate for a known plugin version. An approval that the system gives
// itself then has the name, version and justifications in the history.
func (e *ConsentEvaluator) EvaluateSnapshot(surface InstallSurface, snapshot PermissionSnapshot) ConsentDecision {
	return e.evaluate(surface, snapshot, true)
}

// Preview returns the decision that Evaluate would give, without storing an approval or an audit event.
func (e *ConsentEvaluator) Preview(candidate ManifestPermissions) ConsentDecision {
	return e.evaluate("", PermissionSnapshot{Permissions: candidate}, false)
}

func (e *ConsentEvaluator) evaluate(surface InstallSurface, snapshot PermissionSnapshot, record bool) ConsentDecision {
	candidate := snapshot.Permissions
	tier := ClassifyRiskTier(candidate)
	sha := candidate.PermissionsSHA256()
	warning := ""
	if IsPrivilegedManifest(candidate) {
		warning = PrivilegedConsentWarning
		if candidate.LegacyFull {
			warning = FullConfigConsentWarning
		}
	}

	e.mu.RLock()
	privilegedAllowed := e.privilegedAllowed
	e.mu.RUnlock()
	if tier == TierPrivileged && privilegedAllowed != nil && !privilegedAllowed() {
		return ConsentDecision{
			RequiredTier:      tier,
			Reason:            ReasonPrivilegedDisabled,
			PrivilegedWarning: warning,
		}
	}

	snap, err := e.snapshot(candidate.PluginID)
	if err != nil {
		return ConsentDecision{
			Allowed:            false,
			RequiredTier:       tier,
			RequiresReapproval: true,
			Reason:             ReasonApprovalsUnavailable,
			PrivilegedWarning:  warning,
		}
	}

	now, recs := snap.now, snap.approvals

	unacknowledged := false
	for _, r := range recs {
		if !r.coversTier(sha, tier, now) {
			continue
		}
		if tier == TierPrivileged && !r.PrivilegedAcknowledged {
			unacknowledged = true
			continue
		}
		if tier == TierPrivileged && record {
			e.emitPrivilegedAudit(PrivilegedAuditEvent{
				EventType:         "privileged_install",
				PluginID:          candidate.PluginID,
				Actor:             r.ApprovedBy,
				Surface:           surface,
				PermissionsSHA256: sha,
				Details:           "privileged plugin install/activation approved",
				approvedAt:        r.ApprovedAt,
			})
		}
		return ConsentDecision{
			Allowed:            true,
			RequiredTier:       tier,
			Reason:             "approved",
			ConfirmedIsolation: candidate.IsolationLevel,
			PrivilegedWarning:  warning,
			ApprovalExpiresAt:  r.ExpiresAt,
		}
	}
	if unacknowledged {
		return ConsentDecision{
			Allowed:            false,
			RequiredTier:       tier,
			RequiresReapproval: true,
			Reason:             ReasonPrivilegedNotAcknowledged,
			PrivilegedWarning:  warning,
		}
	}

	// An expired or revoked approval must not be revived by the auto-approval or narrowing paths below.
	for _, r := range recs {
		if r.PermissionsSHA256 == sha && r.State != ApprovalStatePending && !r.IsValidAt(now) {
			return ConsentDecision{
				Allowed:            false,
				RequiredTier:       tier,
				RequiresReapproval: true,
				Reason:             "prior approval for permissions_sha256 is expired or revoked",
				PrivilegedWarning:  warning,
			}
		}
	}

	// Standard tier is approved by the system and persisted, so every later evaluation
	// (enable, RegisterReplica, AuthorizeRPC) takes the same-hash path above.
	if tier == TierStandard {
		if !record {
			return ConsentDecision{Allowed: true, RequiredTier: tier, Reason: "standard_tier_auto_approved", ConfirmedIsolation: candidate.IsolationLevel}
		}
		if err := e.recordSystemApproval(snapshot, tier, ApprovalSourceAutomatic, ApproverAutoStandard, time.Time{}); err != nil {
			return ConsentDecision{
				Allowed:            false,
				RequiredTier:       tier,
				RequiresReapproval: true,
				Reason:             "failed to record standard-tier approval",
			}
		}
		return ConsentDecision{
			Allowed:            true,
			RequiredTier:       tier,
			Reason:             "standard_tier_auto_approved",
			ConfirmedIsolation: candidate.IsolationLevel,
		}
	}

	// A narrowing of the approved active manifest does not re-prompt.
	if tier != TierPrivileged && snap.hasActive && isStrictNarrowing(snap.active, candidate) {
		prevSHA, prevTier := snap.active.PermissionsSHA256(), ClassifyRiskTier(snap.active)
		for _, r := range recs {
			if r.coversTier(prevSHA, prevTier, now) && (prevTier != TierPrivileged || r.PrivilegedAcknowledged) {
				if !record {
					return ConsentDecision{Allowed: true, RequiredTier: tier, Reason: "narrowed_within_active_approval", ConfirmedIsolation: candidate.IsolationLevel}
				}
				if err := e.recordSystemApproval(snapshot, tier, ApprovalSourceCovered, r.ApprovedBy, r.ExpiresAt); err != nil {
					return ConsentDecision{
						Allowed:            false,
						RequiredTier:       tier,
						RequiresReapproval: true,
						Reason:             "failed to record the narrowed approval",
					}
				}
				return ConsentDecision{
					Allowed:            true,
					RequiredTier:       tier,
					Reason:             "narrowed_within_active_approval",
					ConfirmedIsolation: candidate.IsolationLevel,
					ApprovalExpiresAt:  r.ExpiresAt,
				}
			}
		}
	}

	return ConsentDecision{
		Allowed:            false,
		RequiredTier:       tier,
		RequiresReapproval: true,
		Reason:             "missing valid admin approval for permissions_sha256",
		PrivilegedWarning:  warning,
	}
}

// coversTier reports whether r is a valid approval of sha. An approval given for a lower tier than
// the hash really has does not count.
func (a ApprovalRecord) coversTier(sha string, tier RiskTier, now time.Time) bool {
	return a.PermissionsSHA256 == sha && a.IsValidAt(now) && tierRank(a.Tier) >= tierRank(tier)
}

var errApprovalNotAllowed = errors.New("contract: this version was revoked")

// recordSystemApproval stores an approval that needs no admin. It never replaces a revoked or expired one.
func (e *ConsentEvaluator) recordSystemApproval(snapshot PermissionSnapshot, tier RiskTier, source, approvedBy string, expiresAt time.Time) error {
	m := snapshot.Permissions
	sha := m.PermissionsSHA256()
	now := e.clock().UTC()
	_, _, err := e.UpdateApproval(context.Background(), m.PluginID, sha, func(current *ApprovalRecord) (ApprovalRecord, error) {
		if current != nil && current.State != ApprovalStatePending {
			if !current.IsValidAt(now) {
				return ApprovalRecord{}, errApprovalNotAllowed
			}
			if current.coversTier(sha, tier, now) {
				return *current, nil
			}
		}
		return ApprovalRecord{
			PluginID:          m.PluginID,
			PermissionsSHA256: sha,
			State:             ApprovalStateApproved,
			Tier:              tier,
			IsolationLevel:    m.IsolationLevel,
			ApprovedBy:        approvedBy,
			ApprovedAt:        now,
			ExpiresAt:         expiresAt,
			ApprovalSource:    source,
			PluginName:        snapshot.Name,
			PluginVersion:     snapshot.Version,
			Permissions:       m,
			Justifications:    snapshot.Justifications,
		}, nil
	})
	return err
}

func tierRank(t RiskTier) int {
	switch t {
	case TierStandard:
		return 1
	case TierElevated:
		return 2
	case TierPrivileged:
		return 3
	default:
		return 3
	}
}

// isSubset reports whether every item of next is also in prev.
func isSubset(next, prev []string) bool {
	return !slices.ContainsFunc(next, func(s string) bool { return !slices.Contains(prev, s) })
}

func isStrictNarrowing(prev, next ManifestPermissions) bool {
	return tierRank(ClassifyRiskTier(next)) <= tierRank(ClassifyRiskTier(prev)) &&
		(next.DatabaseAccess == "" || next.DatabaseAccess == prev.DatabaseAccess) &&
		(next.IsolationLevel != IsolationShared || prev.IsolationLevel == IsolationShared) &&
		(prev.FailClosed || !next.FailClosed) &&
		(prev.LegacyFull || !next.LegacyFull) &&
		isSubset(next.Scopes, append(slices.Clone(prev.Scopes), ScopeKVOwn)) &&
		isSubset(next.StaticHooks, prev.StaticHooks) &&
		// Both policies can hurt: one lets logins through, the other blocks them.
		slices.Equal(next.FailOpenHooks(), prev.FailOpenHooks()) &&
		isSubset(next.AllowedFilestorePrefixes, prev.AllowedFilestorePrefixes) &&
		isSubset(next.DeclaredCommandTriggers, prev.DeclaredCommandTriggers) &&
		isSubset(next.EgressHosts, prev.EgressHosts) &&
		(prev.CoreMetrics || !next.CoreMetrics)
}
