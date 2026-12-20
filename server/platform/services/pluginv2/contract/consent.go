// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// RiskTier classifies plugin permission risk for install and upgrade consent.
type RiskTier string

const (
	TierStandard RiskTier = "standard"
	TierElevated RiskTier = "elevated"
	TierCritical RiskTier = "critical"
)

// InstallSurface enumerates all six surfaces that must evaluate consent identically (GC1 #4).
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

// IsolationLevel records the database isolation posture for a plugin (S13).
type IsolationLevel string

const (
	IsolationNone     IsolationLevel = "none"
	IsolationIsolated IsolationLevel = "isolated"
	IsolationShared   IsolationLevel = "shared"
)

// ManifestPermissions is the canonical permission block hashed into permissions_sha256.
type ManifestPermissions struct {
	PluginID       string         `json:"plugin_id"`
	Scopes         []string       `json:"scopes"`
	DatabaseTier   string         `json:"database_tier"` // none | durable_kv | own_tables | core_views | all_tables | shared_role
	IsolationLevel IsolationLevel `json:"isolation_level"`
	StaticHooks    []string       `json:"static_hooks,omitempty"`
	FailClosed     bool           `json:"fail_closed,omitempty"`
	LegacyFull     bool           `json:"legacy_full,omitempty"`
}

// PermissionsSHA256 returns the deterministic canonical SHA-256 hex digest of a manifest's
// permissions. Ordering of Scopes and StaticHooks is normalized so equivalent manifests
// always produce the same golden hash (GC1 #5).
func (m ManifestPermissions) PermissionsSHA256() string {
	norm := m
	norm.Scopes = sortedUnique(m.Scopes)
	norm.StaticHooks = sortedUnique(m.StaticHooks)
	if norm.DatabaseTier == "" {
		norm.DatabaseTier = "none"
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

const (
	DatabaseTierPrivileged = "privileged"
	ScopeDBPrivileged      = "db:privileged"

	PrivilegedConsentWarning = "WARNING: This plugin is privileged and can read and write all Core database tables. Explicit administrator acknowledgement is required before installation."
)

// PrivilegedAuditEvent records privileged grant, install, and use actions for compliance auditing.
type PrivilegedAuditEvent struct {
	EventType         string         `json:"event_type"` // privileged_grant | privileged_install | privileged_use
	PluginID          string         `json:"plugin_id"`
	Actor             string         `json:"actor,omitempty"`
	Surface           InstallSurface `json:"surface,omitempty"`
	PermissionsSHA256 string         `json:"permissions_sha256,omitempty"`
	Details           string         `json:"details,omitempty"`
	Timestamp         time.Time      `json:"timestamp"`
}

// IsPrivilegedManifest reports whether a manifest requests the privileged all-table DB tier or grant.
func IsPrivilegedManifest(m ManifestPermissions) bool {
	if m.DatabaseTier == DatabaseTierPrivileged {
		return true
	}
	for _, sc := range m.Scopes {
		if sc == ScopeDBPrivileged {
			return true
		}
	}
	return false
}

// ClassifyRiskTier maps a plugin's permissions to Standard, Elevated, or Critical.
func ClassifyRiskTier(m ManifestPermissions) RiskTier {
	if m.LegacyFull || m.DatabaseTier == "all_tables" || m.DatabaseTier == "shared_role" || m.DatabaseTier == DatabaseTierPrivileged || m.IsolationLevel == IsolationShared {
		return TierCritical
	}
	for _, sc := range m.Scopes {
		if sc == "files:read_all_bypass_membership" || sc == "db:shared_role" || sc == ScopeDBPrivileged {
			return TierCritical
		}
	}
	if m.FailClosed || m.DatabaseTier == "core_views" || m.DatabaseTier == "own_tables" {
		return TierElevated
	}
	for _, sc := range m.Scopes {
		if sc == "posts:write" || sc == "commands:write" || sc == "hooks:filter" {
			return TierElevated
		}
	}
	return TierStandard
}

// ApprovalRecord stores an admin's approval for a specific permissions_sha256.
type ApprovalRecord struct {
	PluginID               string
	PermissionsSHA256      string
	Tier                   RiskTier
	IsolationLevel         IsolationLevel
	ApprovedBy             string
	ApprovedAt             time.Time
	ExpiresAt              time.Time // Zero means non-expiring.
	Revoked                bool
	PrivilegedAcknowledged bool
}

func (a ApprovalRecord) IsValidAt(now time.Time) bool {
	if a.Revoked {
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
}

// ConsentEvaluator evaluates install, upgrade, rollback (S10), and RegisterReplica decisions
// identically across all six install surfaces (GC1 #4, #6).
type ConsentEvaluator struct {
	mu        sync.RWMutex
	approvals map[string][]ApprovalRecord // pluginID -> historical approvals
	active    map[string]ManifestPermissions
	nowFn     func() time.Time
	auditLog  []PrivilegedAuditEvent
	auditSink func(PrivilegedAuditEvent)
}

func NewConsentEvaluator() *ConsentEvaluator {
	return &ConsentEvaluator{
		approvals: make(map[string][]ApprovalRecord),
		active:    make(map[string]ManifestPermissions),
		nowFn:     time.Now,
	}
}

func (e *ConsentEvaluator) SetClock(fn func() time.Time) {
	e.mu.Lock()
	e.nowFn = fn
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
	if ev.Timestamp.IsZero() {
		ev.Timestamp = e.nowFn().UTC()
	}
	e.auditLog = append(e.auditLog, ev)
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

func (e *ConsentEvaluator) RecordApproval(rec ApprovalRecord) error {
	if rec.PluginID == "" || rec.PermissionsSHA256 == "" {
		return errors.New("contract: plugin_id and permissions_sha256 are required")
	}
	if rec.ApprovedAt.IsZero() {
		rec.ApprovedAt = e.nowFn().UTC()
	}
	e.mu.Lock()
	e.approvals[rec.PluginID] = append(e.approvals[rec.PluginID], rec)
	e.mu.Unlock()
	if rec.PrivilegedAcknowledged {
		e.emitPrivilegedAudit(PrivilegedAuditEvent{
			EventType:         "privileged_grant",
			PluginID:          rec.PluginID,
			Actor:             rec.ApprovedBy,
			PermissionsSHA256: rec.PermissionsSHA256,
			Details:           "admin acknowledged privileged all-table read/write grant",
		})
	}
	return nil
}

func (e *ConsentEvaluator) RevokeApproval(pluginID, sha string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	recs := e.approvals[pluginID]
	for i := range recs {
		if recs[i].PermissionsSHA256 == sha {
			recs[i].Revoked = true
		}
	}
}

func (e *ConsentEvaluator) SetActiveManifest(m ManifestPermissions) {
	e.mu.Lock()
	e.active[m.PluginID] = m
	e.mu.Unlock()
}

// Evaluate applies the identical consent and upgrade-diff matrix on every surface.
// Rules:
//   - Standard tier installs are auto-allowed unless upgrading/changing into a higher tier.
//   - Elevated and Critical installs require an unexpired, unrevoked approval matching permissions_sha256.
//   - On upgrade from an active manifest:
//     * Same permissions_sha256: allowed if active approval is still valid (or Standard).
//     * Strictly narrowing scopes without increasing tier/db/fail_closed: allowed if prior approval valid.
//     * Any scope widening, new hook, fail_closed escalation, or tier increase: requires new approval matching new permissions_sha256.
//   - Rollback (S10): rolling back to an older permissions_sha256 is allowed ONLY if that older
//     permissions_sha256 has an approval that is both UNEXPIRED and UNREVOKED.
func (e *ConsentEvaluator) Evaluate(surface InstallSurface, candidate ManifestPermissions) ConsentDecision {
	e.mu.RLock()
	now := e.nowFn()
	recs := e.approvals[candidate.PluginID]
	prev, hasPrev := e.active[candidate.PluginID]
	e.mu.RUnlock()

	tier := ClassifyRiskTier(candidate)
	sha := candidate.PermissionsSHA256()
	privileged := IsPrivilegedManifest(candidate)
	warning := ""
	if privileged {
		warning = PrivilegedConsentWarning
	}

	hasValidApproval := false
	hasPrivilegedAck := false
	approvedBy := ""
	for _, r := range recs {
		if r.PermissionsSHA256 == sha && r.IsValidAt(now) {
			hasValidApproval = true
			if r.PrivilegedAcknowledged {
				hasPrivilegedAck = true
				approvedBy = r.ApprovedBy
				break
			}
		}
	}

	if hasValidApproval {
		if privileged && !hasPrivilegedAck {
			return ConsentDecision{
				Allowed:            false,
				RequiredTier:       tier,
				RequiresReapproval: true,
				Reason:             "privileged plugin requires explicit admin acknowledgement of all-table read/write access",
				PrivilegedWarning:  warning,
			}
		}
		if privileged {
			e.emitPrivilegedAudit(PrivilegedAuditEvent{
				EventType:         "privileged_install",
				PluginID:          candidate.PluginID,
				Actor:             approvedBy,
				Surface:           surface,
				PermissionsSHA256: sha,
				Details:           "privileged plugin install/activation approved",
			})
		}
		return ConsentDecision{
			Allowed:            true,
			RequiredTier:       tier,
			Reason:             "approved",
			ConfirmedIsolation: candidate.IsolationLevel,
			PrivilegedWarning:  warning,
		}
	}

	// If rolling back to a previously approved hash that is now expired or revoked (S10), reject explicitly.
	for _, r := range recs {
		if r.PermissionsSHA256 == sha && !r.IsValidAt(now) {
			return ConsentDecision{
				Allowed:            false,
				RequiredTier:       tier,
				RequiresReapproval: true,
				Reason:             "prior approval for permissions_sha256 is expired or revoked",
				PrivilegedWarning:  warning,
			}
		}
	}

	// Standard tier with no prior higher-risk escalation is auto-allowed on fresh install.
	if tier == TierStandard && !hasPrev {
		return ConsentDecision{
			Allowed:            true,
			RequiredTier:       tier,
			Reason:             "standard_tier_auto_allowed",
			ConfirmedIsolation: candidate.IsolationLevel,
		}
	}

	// Upgrade narrowing check: if candidate is a strict subset of an already-approved active manifest
	// at equal or lower risk tier, allow without re-prompting.
	if !privileged && hasPrev && isStrictNarrowing(prev, candidate) {
		prevSHA := prev.PermissionsSHA256()
		for _, r := range recs {
			if r.PermissionsSHA256 == prevSHA && r.IsValidAt(now) {
				return ConsentDecision{
					Allowed:            true,
					RequiredTier:       tier,
					Reason:             "narrowed_within_active_approval",
					ConfirmedIsolation: candidate.IsolationLevel,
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

func tierRank(t RiskTier) int {
	switch t {
	case TierStandard:
		return 1
	case TierElevated:
		return 2
	case TierCritical:
		return 3
	default:
		return 3
	}
}

func isStrictNarrowing(prev, next ManifestPermissions) bool {
	if tierRank(ClassifyRiskTier(next)) > tierRank(ClassifyRiskTier(prev)) {
		return false
	}
	if next.FailClosed && !prev.FailClosed {
		return false
	}
	if next.DatabaseTier != prev.DatabaseTier && next.DatabaseTier != "none" && !(prev.DatabaseTier == "own_tables" && next.DatabaseTier == DatabaseTierDurableKV) {
		return false
	}
	if next.IsolationLevel != prev.IsolationLevel && next.IsolationLevel != IsolationNone {
		return false
	}
	prevScopes := make(map[string]struct{}, len(prev.Scopes))
	for _, s := range prev.Scopes {
		prevScopes[s] = struct{}{}
	}
	for _, s := range next.Scopes {
		if _, ok := prevScopes[s]; !ok {
			return false
		}
	}
	prevHooks := make(map[string]struct{}, len(prev.StaticHooks))
	for _, h := range prev.StaticHooks {
		prevHooks[h] = struct{}{}
	}
	for _, h := range next.StaticHooks {
		if _, ok := prevHooks[h]; !ok {
			return false
		}
	}
	return true
}
