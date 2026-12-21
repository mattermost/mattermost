// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

type FailPolicy string

const (
	FailOpen   FailPolicy = "fail_open"
	FailClosed FailPolicy = "fail_closed"

	DefaultMaxEntriesPerPlugin = 1000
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
// non-privileged plugins per S12) ANDed with its dynamic runtime filter set.
type HookFilterEntry struct {
	PluginID   string
	HookName   string
	Revision   int64
	Active     bool
	Privileged bool
	Static     registry.StaticFilter
	UseDynamic bool
	DynamicIDs map[string]struct{} // e.g. channel_ids guarded dynamically
	FailPolicy FailPolicy
	IsAuthHook bool
}

// Matches evaluates whether an event matches this filter entry.
//   - Inactive entries never match (0 RPCs).
//   - Static predicate is ALWAYS ANDed with dynamic set (S12).
//   - Dynamic hook with an empty dynamic set NEVER matches (0 RPCs, GC2 #4).
func (e *HookFilterEntry) Matches(in registry.FilterInput) bool {
	if e == nil || !e.Active {
		return false
	}
	if !e.Static.IsEmpty() && !e.Static.Matches(in) {
		return false
	}
	if e.UseDynamic {
		if len(e.DynamicIDs) == 0 {
			return false
		}
		if _, ok := e.DynamicIDs[in.ChannelID]; !ok {
			return false
		}
	}
	return true
}

// PeerBarrierFunc notifies a peer Core node of a new filter revision and blocks until ACK or ctx cancel.
type PeerBarrierFunc func(ctx context.Context, pluginID, hookName string, revision int64) error

// FilterStore manages PluginHookFilters with revision CAS, per-plugin row caps,
// automatic disable/re-enable/uninstall cleanup, and local break-glass recovery.
type FilterStore struct {
	mu         sync.RWMutex
	maxEntries int
	entries    map[filterKey]*HookFilterEntry
	peers      []PeerBarrierFunc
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

// RegisterStatic registers the manifest's baseline static filter for (pluginID, hookName).
func (s *FilterStore) RegisterStatic(entry HookFilterEntry) {
	if entry.FailPolicy == "" {
		entry.FailPolicy = FailOpen
	}
	if entry.DynamicIDs == nil {
		entry.DynamicIDs = make(map[string]struct{})
	}
	entry.Active = true
	s.mu.Lock()
	s.entries[filterKey{pluginID: entry.PluginID, hookName: entry.HookName}] = &entry
	s.mu.Unlock()
}

// RegisterChannelGuard is the ChannelGuards compatibility shim (fail-closed dynamic channel guard).
func (s *FilterStore) RegisterChannelGuard(pluginID string, channelIDs []string) (int64, error) {
	s.RegisterStatic(HookFilterEntry{
		PluginID:   pluginID,
		HookName:   "MessageWillBePosted",
		UseDynamic: true,
		FailPolicy: FailClosed,
	})
	return s.UpdateHookFilter(context.Background(), pluginID, "MessageWillBePosted", 0, channelIDs, FailClosed, nil)
}

// UnregisterChannelGuard removes channelIDs from a plugin's dynamic fail-closed channel guard.
// If channelIDs is empty, all guarded channels for the plugin are cleared.
func (s *FilterStore) UnregisterChannelGuard(pluginID string, channelIDs []string) (int64, error) {
	s.mu.RLock()
	key := filterKey{pluginID: pluginID, hookName: "MessageWillBePosted"}
	cur, ok := s.entries[key]
	if !ok {
		s.mu.RUnlock()
		return 0, nil
	}
	rev := cur.Revision
	remove := make(map[string]struct{}, len(channelIDs))
	for _, id := range channelIDs {
		remove[id] = struct{}{}
	}
	var remaining []string
	if len(remove) > 0 {
		for id := range cur.DynamicIDs {
			if _, drop := remove[id]; !drop {
				remaining = append(remaining, id)
			}
		}
	}
	s.mu.RUnlock()
	return s.UpdateHookFilter(context.Background(), pluginID, "MessageWillBePosted", rev, remaining, FailClosed, nil)
}

// UpdateHookFilter atomically updates a plugin's dynamic filter set using revision CAS,
// enforces row caps, blocks non-privileged static widening (S12), and awaits the
// cross-node revision barrier when peers are configured.
func (s *FilterStore) UpdateHookFilter(
	ctx context.Context,
	pluginID, hookName string,
	expectedRevision int64,
	channelIDs []string,
	failPolicy FailPolicy,
	attemptedStaticOverride *registry.StaticFilter,
) (int64, error) {
	if len(channelIDs) > s.maxEntries {
		return 0, fmt.Errorf("%w: got %d > max %d", ErrFilterCapExceeded, len(channelIDs), s.maxEntries)
	}

	s.mu.Lock()
	key := filterKey{pluginID: pluginID, hookName: hookName}
	cur, ok := s.entries[key]
	if !ok {
		cur = &HookFilterEntry{
			PluginID:   pluginID,
			HookName:   hookName,
			Active:     true,
			UseDynamic: true,
			FailPolicy: FailOpen,
		}
		s.entries[key] = cur
	}
	if cur.Revision != expectedRevision {
		s.mu.Unlock()
		return 0, fmt.Errorf("%w: expected=%d actual=%d", ErrRevisionMismatch, expectedRevision, cur.Revision)
	}
	// S12: Non-privileged plugin cannot widen its manifest static predicate at runtime.
	if attemptedStaticOverride != nil && !cur.Privileged {
		s.mu.Unlock()
		return 0, ErrStaticWidenDenied
	}

	set := make(map[string]struct{}, len(channelIDs))
	for _, id := range channelIDs {
		set[id] = struct{}{}
	}
	cur.UseDynamic = true
	cur.DynamicIDs = set
	if failPolicy != "" {
		cur.FailPolicy = failPolicy
	}
	cur.Revision++
	newRev := cur.Revision
	peers := append([]PeerBarrierFunc(nil), s.peers...)
	s.mu.Unlock()

	// Cross-node revision barrier.
	if len(peers) > 0 {
		var wg sync.WaitGroup
		errCh := make(chan error, len(peers))
		for _, peer := range peers {
			wg.Add(1)
			go func(fn PeerBarrierFunc) {
				defer wg.Done()
				if err := fn(ctx, pluginID, hookName, newRev); err != nil {
					errCh <- err
				}
			}(peer)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			if err != nil {
				return newRev, fmt.Errorf("%w: %v", ErrBarrierTimeout, err)
			}
		}
	}
	return newRev, nil
}

// DeactivateForPlugin marks all filter rows for pluginID inactive without the plugin's help (disable).
func (s *FilterStore) DeactivateForPlugin(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.PluginID == pluginID {
			e.Active = false
		}
	}
}

// ReactivateForPlugin restores previously deactivated rows on re-enable (ready for reconcile).
func (s *FilterStore) ReactivateForPlugin(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.PluginID == pluginID {
			e.Active = true
		}
	}
}

// DeleteForPlugin removes all filter rows for pluginID on uninstall.
func (s *FilterStore) DeleteForPlugin(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.entries {
		if e.PluginID == pluginID {
			delete(s.entries, k)
		}
	}
}

// SuspendClosedFiltersLocal is the `mmctl plugin filters suspend --local` break-glass:
// immediately clears/suspends fail-closed sets for pluginID even while its pods crash-loop.
func (s *FilterStore) SuspendClosedFiltersLocal(pluginID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	cleared := 0
	for _, e := range s.entries {
		if e.PluginID == pluginID && e.FailPolicy == FailClosed && e.Active {
			e.Active = false
			cleared++
		}
	}
	return cleared
}

func cloneEntry(e *HookFilterEntry) *HookFilterEntry {
	cp := *e
	if e.DynamicIDs != nil {
		cp.DynamicIDs = make(map[string]struct{}, len(e.DynamicIDs))
		for k := range e.DynamicIDs {
			cp.DynamicIDs[k] = struct{}{}
		}
	}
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
		if entry.Revision == cur.Revision && entry.Active == cur.Active {
			return false
		}
	}
	s.entries[key] = cloneEntry(&entry)
	return true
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

// MatchingEntries returns all active entries for hookName that match in.
func (s *FilterStore) MatchingEntries(hookName string, in registry.FilterInput) []*HookFilterEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var matched []*HookFilterEntry
	for _, e := range s.entries {
		if e.HookName == hookName && e.Matches(in) {
			matched = append(matched, cloneEntry(e))
		}
	}
	return matched
}

// SkipFastPath evaluates whether ANY active entry matches hookName + in without allocating.
func (s *FilterStore) AnyMatch(hookName string, in registry.FilterInput) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.entries {
		if e.HookName == hookName && e.Matches(in) {
			return true
		}
	}
	return false
}

// ServerTimeoutCaps defines the 4 server-enforced hook timeout caps (ms) and 12s chain budget.
var (
	CapClass1Transformer = 6000 * time.Millisecond
	CapClass2Validator   = 5000 * time.Millisecond
	CapClass3Interactive = 5000 * time.Millisecond
	CapClass4Lifecycle   = 10000 * time.Millisecond
	DefaultChainBudget   = 12 * time.Second
)
