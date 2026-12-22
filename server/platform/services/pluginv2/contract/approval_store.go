// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

// Who or what gave an approval.
const (
	ApprovalSourceAdmin     = "admin"
	ApprovalSourceLocal     = "local"     // mmctl --local, which has no user
	ApprovalSourceGitOps    = "gitops"    // the Kubernetes resource
	ApprovalSourceAutomatic = "automatic" // Standard tier
	ApprovalSourceCovered   = "covered"   // fewer permissions than the approved version
	ApprovalSourceRegistry  = "registry"  // consent_approved in the plugin registry file
)

const (
	ApprovalEventApproved = "approved"
	ApprovalEventRevoked  = "revoked"

	SignOffConfirmed     = "confirmed"
	SignOffTypedPluginID = "typed_plugin_id"
	SignOffGitOps        = "gitops"
)

// ApprovalActor is the person behind a change. Both fields are empty when no user was involved.
type ApprovalActor struct {
	ID       string
	Username string
	Source   string
}

// ApprovalEvent is one entry in a plugin's approval history. Stores only ever add events.
type ApprovalEvent struct {
	ID                string
	PluginID          string
	PermissionsSHA256 string
	PluginName        string
	PluginVersion     string
	Event             string
	Source            string
	SignOff           string
	ActorID           string
	ActorUsername     string
	CreatedAt         time.Time
	ExpiresAt         time.Time
	Tier              RiskTier
	Permissions       ManifestPermissions
	Justifications    map[string]string
}

// ApprovalStore persists approvals and their history. Each change and its history event are
// written together, and changes to one plugin never overlap.
type ApprovalStore interface {
	// UpdateApproval passes the stored record, or nil, to fn and saves what fn returns.
	// It adds an event only when the approval changes. An error from fn cancels the update.
	UpdateApproval(ctx context.Context, pluginID, sha string, fn func(current *ApprovalRecord) (ApprovalRecord, error)) (ApprovalRecord, *ApprovalEvent, error)

	// SaveRequest records that a version waits for approval, in place of any earlier waiting
	// version. It keeps the state of a record that was already approved or revoked.
	SaveRequest(ctx context.Context, rec ApprovalRecord) error

	// ClearRequests removes the waiting version of a plugin.
	ClearRequests(ctx context.Context, pluginID string) error

	// RevokeApproval revokes one approval, or all of a plugin's approvals when sha is empty.
	RevokeApproval(ctx context.Context, pluginID, sha string, actor ApprovalActor) ([]ApprovalEvent, error)

	ListApprovals(ctx context.Context, pluginID string) ([]ApprovalRecord, error)
	ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error)

	// ListEvents returns a plugin's history, newest first. Pass the last event's ID as before
	// to get the next page.
	ListEvents(ctx context.Context, pluginID, before string, limit int) ([]ApprovalEvent, error)

	// ListLatestEvents returns the newest event of each kind for each plugin and hash.
	ListLatestEvents(ctx context.Context) ([]ApprovalEvent, error)

	// CountEvents returns the number of history entries of each plugin.
	CountEvents(ctx context.Context) (map[string]int, error)
}

// approvalChanged reports whether next grants something that current did not.
func approvalChanged(current *ApprovalRecord, next ApprovalRecord, now time.Time) bool {
	if !next.IsValidAt(now) {
		return false
	}
	return current == nil || !current.IsValidAt(now) ||
		tierRank(current.Tier) < tierRank(next.Tier) ||
		current.PrivilegedAcknowledged != next.PrivilegedAcknowledged ||
		!current.ExpiresAt.Equal(next.ExpiresAt)
}

func newApprovalEvent(rec ApprovalRecord, event string, actor ApprovalActor, signOff string, now time.Time) ApprovalEvent {
	return ApprovalEvent{
		ID:                model.NewId(),
		PluginID:          rec.PluginID,
		PermissionsSHA256: rec.PermissionsSHA256,
		PluginName:        rec.PluginName,
		PluginVersion:     rec.PluginVersion,
		Event:             event,
		Source:            actor.Source,
		SignOff:           signOff,
		ActorID:           actor.ID,
		ActorUsername:     actor.Username,
		CreatedAt:         now,
		ExpiresAt:         rec.ExpiresAt,
		Tier:              rec.Tier,
		Permissions:       rec.Permissions,
		Justifications:    rec.Justifications,
	}
}

func approvalEventFromRecord(rec ApprovalRecord, now time.Time) ApprovalEvent {
	actor := ApprovalActor{Source: rec.ApprovalSource}
	if rec.ApprovalSource == ApprovalSourceAdmin {
		actor.ID = rec.ApprovedBy
		actor.Username = rec.ApprovedByUsername
	}
	return newApprovalEvent(rec, ApprovalEventApproved, actor, rec.SignOff, now)
}

func normalizeApproval(rec ApprovalRecord, now time.Time) ApprovalRecord {
	if rec.IsolationLevel == "" {
		rec.IsolationLevel = IsolationNone
	}
	if rec.State == "" {
		rec.State = ApprovalStateApproved
		if rec.Revoked {
			rec.State = ApprovalStateRevoked
		}
	}
	if rec.State == ApprovalStateApproved && rec.ApprovedAt.IsZero() {
		rec.ApprovedAt = now
	}
	return rec
}

func checkApprovalKey(pluginID, sha string) error {
	if pluginID == "" || sha == "" {
		return errors.New("contract: plugin_id and permissions_sha256 are required")
	}
	return nil
}

// memoryApprovalStore keeps approvals for one process. It is used when no database is available.
type memoryApprovalStore struct {
	mu      sync.Mutex
	records []ApprovalRecord
	events  []ApprovalEvent
	nowFn   func() time.Time
}

func newMemoryApprovalStore(nowFn func() time.Time) *memoryApprovalStore {
	return &memoryApprovalStore{nowFn: nowFn}
}

func (s *memoryApprovalStore) index(pluginID, sha string) int {
	return slices.IndexFunc(s.records, func(r ApprovalRecord) bool {
		return r.PluginID == pluginID && r.PermissionsSHA256 == sha
	})
}

func (s *memoryApprovalStore) UpdateApproval(_ context.Context, pluginID, sha string, fn func(*ApprovalRecord) (ApprovalRecord, error)) (ApprovalRecord, *ApprovalEvent, error) {
	if err := checkApprovalKey(pluginID, sha); err != nil {
		return ApprovalRecord{}, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var current *ApprovalRecord
	i := s.index(pluginID, sha)
	if i >= 0 {
		rec := s.records[i]
		current = &rec
	}
	next, err := fn(current)
	if err != nil {
		return ApprovalRecord{}, nil, err
	}
	now := s.nowFn().UTC()
	next = normalizeApproval(next, now)
	if i >= 0 {
		s.records[i] = next
	} else {
		s.records = append(s.records, next)
	}
	if !approvalChanged(current, next, now) {
		return next, nil, nil
	}
	ev := approvalEventFromRecord(next, now)
	s.events = append(s.events, ev)
	return next, &ev, nil
}

func (s *memoryApprovalStore) SaveRequest(_ context.Context, rec ApprovalRecord) error {
	if err := checkApprovalKey(rec.PluginID, rec.PermissionsSHA256); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn().UTC()
	s.clearRequestsLocked(rec.PluginID)
	i := s.index(rec.PluginID, rec.PermissionsSHA256)
	if i < 0 {
		s.records = append(s.records, ApprovalRecord{
			PluginID:          rec.PluginID,
			PermissionsSHA256: rec.PermissionsSHA256,
			State:             ApprovalStatePending,
			Tier:              rec.Tier,
			IsolationLevel:    rec.IsolationLevel,
			PluginName:        rec.PluginName,
			PluginVersion:     rec.PluginVersion,
			Permissions:       rec.Permissions,
			Justifications:    rec.Justifications,
			RequestedAt:       now,
		})
		return nil
	}
	if s.records[i].IsValidAt(now) {
		return nil
	}
	s.records[i].RequestedAt = now
	s.records[i].PluginName = rec.PluginName
	s.records[i].PluginVersion = rec.PluginVersion
	s.records[i].Permissions = rec.Permissions
	s.records[i].Justifications = rec.Justifications
	return nil
}

func (s *memoryApprovalStore) clearRequestsLocked(pluginID string) {
	s.records = slices.DeleteFunc(s.records, func(r ApprovalRecord) bool {
		return r.PluginID == pluginID && r.State == ApprovalStatePending
	})
	for i := range s.records {
		if s.records[i].PluginID == pluginID {
			s.records[i].RequestedAt = time.Time{}
		}
	}
}

func (s *memoryApprovalStore) ClearRequests(_ context.Context, pluginID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearRequestsLocked(pluginID)
	return nil
}

func (s *memoryApprovalStore) RevokeApproval(_ context.Context, pluginID, sha string, actor ApprovalActor) ([]ApprovalEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.nowFn().UTC()
	var out []ApprovalEvent
	for i := range s.records {
		r := &s.records[i]
		if r.PluginID != pluginID || (sha != "" && r.PermissionsSHA256 != sha) || r.State != ApprovalStateApproved || r.Revoked {
			continue
		}
		r.Revoked = true
		r.State = ApprovalStateRevoked
		out = append(out, newApprovalEvent(*r, ApprovalEventRevoked, actor, "", now))
	}
	s.events = append(s.events, out...)
	return out, nil
}

func (s *memoryApprovalStore) ListApprovals(_ context.Context, pluginID string) ([]ApprovalRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ApprovalRecord
	for _, r := range s.records {
		if r.PluginID == pluginID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *memoryApprovalStore) ListAllApprovals(context.Context) ([]ApprovalRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.records)
	slices.SortStableFunc(out, func(a, b ApprovalRecord) int { return cmp.Compare(a.PluginID, b.PluginID) })
	return out, nil
}

func (s *memoryApprovalStore) ListEvents(_ context.Context, pluginID, before string, limit int) ([]ApprovalEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ApprovalEvent
	started := before == ""
	for _, ev := range slices.Backward(s.events) {
		if len(out) == limit {
			break
		}
		if started && ev.PluginID == pluginID {
			out = append(out, ev)
		}
		started = started || ev.ID == before
	}
	return out, nil
}

func (s *memoryApprovalStore) ListLatestEvents(context.Context) ([]ApprovalEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	type key struct{ pluginID, sha, event string }
	seen := make(map[key]bool)
	var out []ApprovalEvent
	for _, ev := range slices.Backward(s.events) {
		k := key{ev.PluginID, ev.PermissionsSHA256, ev.Event}
		if !seen[k] {
			seen[k] = true
			out = append(out, ev)
		}
	}
	return out, nil
}

func (s *memoryApprovalStore) CountEvents(context.Context) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int)
	for _, ev := range s.events {
		out[ev.PluginID]++
	}
	return out, nil
}
