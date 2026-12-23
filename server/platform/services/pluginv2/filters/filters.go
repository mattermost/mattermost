// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

type FailPolicy string

const (
	FailOpen   FailPolicy = "fail_open"
	FailClosed FailPolicy = "fail_closed"

	DefaultMaxEntriesPerPlugin = 1000

	guardHook = "MessageWillBePosted"
)

var (
	ErrRevisionMismatch  = errors.New("filters: revision CAS mismatch")
	ErrFilterCapExceeded = errors.New("filters: dynamic filter row cap exceeded")
	ErrStaticWidenDenied = errors.New("filters: non-privileged plugin cannot widen manifest static predicate")
	ErrBarrierTimeout    = errors.New("filters: cross-node revision barrier timed out")
)

type filterKey struct {
	pluginID string
	hookName string
}

// HookFilterEntry stores a plugin's static manifest predicate (immutable at runtime for
// non-privileged plugins) ANDed with its dynamic runtime filter set.
type HookFilterEntry struct {
	PluginID      string
	HookName      string
	Revision      int64
	Active        bool // false while the plugin is disabled
	Suspended     bool // break-glass; only an admin enabling the plugin clears it
	Privileged    bool
	Static        registry.StaticFilter
	UseDynamic    bool
	DynamicIDs    map[string]struct{} // e.g. channel_ids guarded dynamically
	DynamicFilter registry.StaticFilter
	FailPolicy    FailPolicy
	IsAuthHook    bool

	// matchAll is set on a fail-closed entry whose latest replicated update could not be
	// decoded, so an unknown guard blocks instead of being skipped.
	matchAll bool
}

// Matches evaluates whether an event matches this filter entry.
//   - Inactive and suspended entries never match.
//   - The static predicate is always ANDed with the dynamic set and predicates.
//   - A dynamic hook with an empty dynamic set and no dynamic predicates never matches.
func (e *HookFilterEntry) Matches(in registry.FilterInput) bool {
	if e == nil || !e.Active || e.Suspended {
		return false
	}
	if e.matchAll {
		return true
	}
	if !e.Static.Matches(in) {
		return false
	}
	if !e.UseDynamic {
		return true
	}
	if len(e.DynamicIDs) == 0 {
		return !e.DynamicFilter.IsEmpty() && e.DynamicFilter.Matches(in)
	}
	_, ok := e.DynamicIDs[in.ChannelID]
	return ok && e.DynamicFilter.Matches(in)
}

// NeedsChannel reports whether Matches reads the channel's team or type.
func (e *HookFilterEntry) NeedsChannel() bool {
	return len(e.Static.TeamIDs) > 0 || len(e.Static.ChannelTypes) > 0 ||
		len(e.DynamicFilter.TeamIDs) > 0 || len(e.DynamicFilter.ChannelTypes) > 0
}

// PeerBarrierFunc notifies a peer Core node of a new filter revision and blocks until ACK or ctx cancel.
type PeerBarrierFunc func(ctx context.Context, pluginID, hookName string, revision int64) error

// Persistence stores filters so that they and their suspensions survive a restart.
type Persistence interface {
	Save(ctx context.Context, entry *HookFilterEntry) error
	DeleteForPlugin(ctx context.Context, pluginID string) error
}

// FilterStore manages PluginHookFilters with revision CAS, per-plugin row caps,
// automatic disable/re-enable/uninstall cleanup, and local break-glass recovery.
type FilterStore struct {
	mu         sync.RWMutex
	maxEntries int
	entries    map[filterKey]*HookFilterEntry
	peers      []PeerBarrierFunc

	persistMu   sync.Mutex // makes the last save the latest state
	persistence Persistence
}

func NewFilterStore(maxEntriesPerPlugin int) *FilterStore {
	if maxEntriesPerPlugin <= 0 {
		maxEntriesPerPlugin = DefaultMaxEntriesPerPlugin
	}
	return &FilterStore{
		maxEntries: maxEntriesPerPlugin,
		entries:    make(map[filterKey]*HookFilterEntry),
	}
}

func (s *FilterStore) SetPeers(peers ...PeerBarrierFunc) {
	s.mu.Lock()
	s.peers = peers
	s.mu.Unlock()
}

// SetPersistence must be called before the store is shared.
func (s *FilterStore) SetPersistence(p Persistence) {
	s.persistence = p
}

func (s *FilterStore) persist(ctx context.Context, pluginID, hookName string) error {
	if s.persistence == nil {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	entry, ok := s.Entry(pluginID, hookName)
	if !ok {
		return nil
	}
	if err := s.persistence.Save(ctx, entry); err != nil {
		return fmt.Errorf("filters: save the %s filter of %s: %w", hookName, pluginID, err)
	}
	return nil
}

// RegisterStatic registers the manifest's baseline static filter for (pluginID, hookName).
// Filters the plugin set at runtime, its revision and any suspension are kept.
func (s *FilterStore) RegisterStatic(entry HookFilterEntry) {
	if entry.FailPolicy == "" {
		entry.FailPolicy = FailOpen
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := filterKey{pluginID: entry.PluginID, hookName: entry.HookName}
	cur, ok := s.entries[key]
	if !ok {
		entry.Active = true
		s.entries[key] = cloneEntry(&entry)
		return
	}
	cur.Static = entry.Static
	cur.Privileged = entry.Privileged
	cur.IsAuthHook = entry.IsAuthHook
	cur.UseDynamic = cur.UseDynamic || entry.UseDynamic
	if cur.Revision == 0 {
		cur.FailPolicy = entry.FailPolicy
	}
}

// RegisterChannelGuard is the ChannelGuards compatibility shim. It adds channelIDs to the
// plugin's MessageWillBePosted entry and makes the entry fail closed.
func (s *FilterStore) RegisterChannelGuard(pluginID string, channelIDs []string) (int64, error) {
	return s.update(context.Background(), pluginID, guardHook, func(cur *HookFilterEntry) error {
		for _, id := range channelIDs {
			cur.DynamicIDs[id] = struct{}{}
		}
		if len(cur.DynamicIDs) > s.maxEntries {
			return fmt.Errorf("%w: got %d > max %d", ErrFilterCapExceeded, len(cur.DynamicIDs), s.maxEntries)
		}
		cur.FailPolicy = FailClosed
		return nil
	})
}

// UnregisterChannelGuard removes channelIDs from a plugin's dynamic fail-closed channel guard.
// If channelIDs is empty, all guarded channels for the plugin are cleared.
func (s *FilterStore) UnregisterChannelGuard(pluginID string, channelIDs []string) (int64, error) {
	if _, ok := s.Entry(pluginID, guardHook); !ok {
		return 0, nil
	}
	return s.update(context.Background(), pluginID, guardHook, func(cur *HookFilterEntry) error {
		if len(channelIDs) == 0 {
			clear(cur.DynamicIDs)
		}
		for _, id := range channelIDs {
			delete(cur.DynamicIDs, id)
		}
		return nil
	})
}

// UpdateHookFilter atomically replaces a plugin's dynamic channel IDs and predicates
// (team_ids, channel_types, post_types, message_contains) using revision CAS, enforces row
// caps, blocks non-privileged static widening, and awaits the cross-node revision barrier
// when peers are configured.
func (s *FilterStore) UpdateHookFilter(
	ctx context.Context,
	pluginID, hookName string,
	expectedRevision int64,
	channelIDs []string,
	failPolicy FailPolicy,
	predicates *registry.StaticFilter,
	attemptedStaticOverride *registry.StaticFilter,
) (int64, error) {
	rows := len(channelIDs)
	var dynamic registry.StaticFilter
	if predicates != nil {
		dynamic = cloneFilter(*predicates)
		dynamic.ChannelIDs = nil
		rows += len(dynamic.TeamIDs) + len(dynamic.ChannelTypes) + len(dynamic.PostTypes) + len(dynamic.MessageContains)
	}
	if rows > s.maxEntries {
		return 0, fmt.Errorf("%w: got %d > max %d", ErrFilterCapExceeded, rows, s.maxEntries)
	}

	return s.update(ctx, pluginID, hookName, func(cur *HookFilterEntry) error {
		if cur.Revision != expectedRevision {
			return fmt.Errorf("%w: expected=%d actual=%d", ErrRevisionMismatch, expectedRevision, cur.Revision)
		}
		if attemptedStaticOverride != nil && !cur.Privileged {
			return ErrStaticWidenDenied
		}
		cur.DynamicIDs = make(map[string]struct{}, len(channelIDs))
		for _, id := range channelIDs {
			cur.DynamicIDs[id] = struct{}{}
		}
		cur.DynamicFilter = dynamic
		if failPolicy != "" {
			cur.FailPolicy = failPolicy
		}
		return nil
	})
}

// update applies fn to a copy of the entry (creating it if needed), stores the copy with the
// next revision and waits for the peers. An error from fn leaves the stored entry unchanged.
func (s *FilterStore) update(ctx context.Context, pluginID, hookName string, fn func(*HookFilterEntry) error) (int64, error) {
	s.mu.Lock()
	key := filterKey{pluginID: pluginID, hookName: hookName}
	next := &HookFilterEntry{PluginID: pluginID, HookName: hookName, Active: true, FailPolicy: FailOpen}
	if cur, ok := s.entries[key]; ok {
		next = cloneEntry(cur)
	}
	if next.DynamicIDs == nil {
		next.DynamicIDs = make(map[string]struct{})
	}
	if err := fn(next); err != nil {
		s.mu.Unlock()
		return 0, err
	}
	next.UseDynamic = true
	next.matchAll = false
	next.Revision++
	s.entries[key] = next
	s.mu.Unlock()

	saveErr := s.persist(ctx, pluginID, hookName)
	if err := s.notifyPeers(ctx, pluginID, hookName, next.Revision); err != nil {
		return next.Revision, errors.Join(fmt.Errorf("%w: %w", ErrBarrierTimeout, err), saveErr)
	}
	return next.Revision, saveErr
}

func (s *FilterStore) notifyPeers(ctx context.Context, pluginID, hookName string, revision int64) error {
	s.mu.RLock()
	peers := append([]PeerBarrierFunc(nil), s.peers...)
	s.mu.RUnlock()

	errs := make([]error, len(peers))
	var wg sync.WaitGroup
	for i, peer := range peers {
		wg.Go(func() { errs[i] = peer(ctx, pluginID, hookName, revision) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// setState applies fn to each of the plugin's entries and returns the hook names it changed.
func (s *FilterStore) setState(pluginID string, fn func(*HookFilterEntry) bool) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []string
	for k, e := range s.entries {
		if e.PluginID != pluginID {
			continue
		}
		next := cloneEntry(e)
		if fn(next) {
			s.entries[k] = next
			changed = append(changed, e.HookName)
		}
	}
	return changed
}

// DeactivateForPlugin marks all filter rows for pluginID inactive without the plugin's help (disable).
func (s *FilterStore) DeactivateForPlugin(pluginID string) {
	s.setState(pluginID, func(e *HookFilterEntry) bool {
		changed := e.Active
		e.Active = false
		return changed
	})
}

// ReactivateForPlugin restores rows deactivated by a disable. Suspended rows stay suspended,
// so a crash-looping plugin cannot undo a break-glass by restarting.
func (s *FilterStore) ReactivateForPlugin(pluginID string) {
	s.setState(pluginID, func(e *HookFilterEntry) bool {
		changed := !e.Active
		e.Active = true
		return changed
	})
}

// DeleteForPlugin removes all filter rows for pluginID on uninstall.
func (s *FilterStore) DeleteForPlugin(ctx context.Context, pluginID string) error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.mu.Lock()
	for k, e := range s.entries {
		if e.PluginID == pluginID {
			delete(s.entries, k)
		}
	}
	s.mu.Unlock()
	if s.persistence == nil {
		return nil
	}
	return s.persistence.DeleteForPlugin(ctx, pluginID)
}

// SuspendClosedFilters is the `mmctl plugin filters suspend --local` break-glass: it stops
// pluginID's fail-closed filters even while its pods crash-loop. The suspension is applied
// here first; a non-nil error means peers may not have it yet or a restart may undo it.
// closedHooks are fail-closed hooks that Core calls without a filter; they are suspended too.
func (s *FilterStore) SuspendClosedFilters(ctx context.Context, pluginID string, closedHooks ...string) (int, error) {
	s.mu.Lock()
	for _, hook := range closedHooks {
		key := filterKey{pluginID: pluginID, hookName: hook}
		if _, ok := s.entries[key]; !ok {
			s.entries[key] = &HookFilterEntry{PluginID: pluginID, HookName: hook, Active: true, FailPolicy: FailClosed}
		}
	}
	s.mu.Unlock()
	hooks := s.setState(pluginID, func(e *HookFilterEntry) bool {
		if e.Suspended || (!slices.Contains(closedHooks, e.HookName) && (e.FailPolicy != FailClosed || !e.Active)) {
			return false
		}
		e.Suspended = true
		return true
	})
	return len(hooks), s.replicateState(ctx, pluginID, hooks)
}

// ResumeForPlugin clears a break-glass suspension when an admin enables the plugin again.
func (s *FilterStore) ResumeForPlugin(ctx context.Context, pluginID string) error {
	hooks := s.setState(pluginID, func(e *HookFilterEntry) bool {
		changed := e.Suspended
		e.Suspended = false
		return changed
	})
	return s.replicateState(ctx, pluginID, hooks)
}

func (s *FilterStore) replicateState(ctx context.Context, pluginID string, hooks []string) error {
	var errs []error
	for _, hook := range hooks {
		if e, ok := s.Entry(pluginID, hook); ok {
			errs = append(errs, s.persist(ctx, pluginID, hook), s.notifyPeers(ctx, pluginID, hook, e.Revision))
		}
	}
	return errors.Join(errs...)
}

func cloneFilter(f registry.StaticFilter) registry.StaticFilter {
	return registry.StaticFilter{
		ChannelIDs:      slices.Clone(f.ChannelIDs),
		TeamIDs:         slices.Clone(f.TeamIDs),
		ChannelTypes:    slices.Clone(f.ChannelTypes),
		PostTypes:       slices.Clone(f.PostTypes),
		MessageContains: slices.Clone(f.MessageContains),
	}
}

func cloneEntry(e *HookFilterEntry) *HookFilterEntry {
	cp := *e
	cp.DynamicIDs = maps.Clone(e.DynamicIDs)
	cp.Static = cloneFilter(e.Static)
	cp.DynamicFilter = cloneFilter(e.DynamicFilter)
	return &cp
}

// ApplyReplicatedEntry applies a filter entry replicated from a peer Core node without
// re-triggering peer barriers. Stale revisions are ignored so out-of-order deliveries
// cannot roll back newer state.
func (s *FilterStore) ApplyReplicatedEntry(entry HookFilterEntry) bool {
	if entry.PluginID == "" || entry.HookName == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := filterKey{pluginID: entry.PluginID, hookName: entry.HookName}
	if cur, ok := s.entries[key]; ok {
		if entry.Revision < cur.Revision {
			return false
		}
		sameState := entry.Active == cur.Active && entry.Suspended == cur.Suspended
		if entry.Revision == cur.Revision && sameState && !cur.matchAll {
			return false
		}
	}
	s.entries[key] = cloneEntry(&entry)
	return true
}

// failClosedOnUnknown makes the plugin's fail-closed entries match everything until the next
// update that can be decoded. known holds the fields recovered from the bad update; an empty
// HookName means any hook, an empty FailPolicy means the policy each entry already has.
func (s *FilterStore) failClosedOnUnknown(known HookFilterEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.entries {
		if e.PluginID != known.PluginID || (known.HookName != "" && e.HookName != known.HookName) {
			continue
		}
		next := cloneEntry(e)
		if known.FailPolicy != "" {
			next.FailPolicy = known.FailPolicy
		}
		next.matchAll = next.FailPolicy == FailClosed
		s.entries[k] = next
	}
	key := filterKey{pluginID: known.PluginID, hookName: known.HookName}
	if _, ok := s.entries[key]; !ok && known.HookName != "" && known.FailPolicy == FailClosed {
		s.entries[key] = &HookFilterEntry{
			PluginID:   known.PluginID,
			HookName:   known.HookName,
			Active:     true,
			FailPolicy: FailClosed,
			matchAll:   true,
		}
	}
}

// SummaryForPlugin returns the counts of active filters, active fail-closed filters,
// and suspended (inactive) filters registered for pluginID.
func (s *FilterStore) SummaryForPlugin(pluginID string) (active, closed, suspended int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.entries {
		if e.PluginID != pluginID {
			continue
		}
		if e.Active && !e.Suspended {
			active++
			if e.FailPolicy == FailClosed {
				closed++
			}
		} else {
			suspended++
		}
	}
	return active, closed, suspended
}

// Entry returns a copy of the registered HookFilterEntry for (pluginID, hookName), if any.
func (s *FilterStore) Entry(pluginID, hookName string) (*HookFilterEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[filterKey{pluginID: pluginID, hookName: hookName}]
	if !ok {
		return nil, false
	}
	return cloneEntry(e), true
}

// Server-enforced hook timeout caps per hook class, and the total sync chain budget.
var (
	CapClass1Transformer = 6000 * time.Millisecond
	CapClass2Validator   = 5000 * time.Millisecond
	CapClass3Interactive = 5000 * time.Millisecond
	CapClass4Lifecycle   = 10000 * time.Millisecond
	DefaultChainBudget   = 12 * time.Second
)
