// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// decisionTTL bounds how long a node that missed the cluster message about a revoked approval
	// keeps allowing the plugin.
	decisionTTL = 10 * time.Second
	// decisionRetry is how long a denial, or a decision kept during a database outage, is reused.
	decisionRetry = 2 * time.Second
	// decisionOutageGrace is how long an approval stays usable after it was last read from the
	// database, while the database cannot be reached.
	decisionOutageGrace = time.Minute
)

type cachedDecision struct {
	ConsentDecision
	readAt    time.Time // when the approvals behind the decision were read
	refreshAt time.Time
	outage    bool // the last attempt to read the approvals failed
}

func (d cachedDecision) expired(now time.Time) bool {
	return !d.ApprovalExpiresAt.IsZero() && !now.Before(d.ApprovalExpiresAt)
}

func (d cachedDecision) usableInOutage(now time.Time) bool {
	return d.Allowed && !d.expired(now) && now.Sub(d.readAt) < decisionOutageGrace
}

// decisionCache holds the consent decisions for gateway calls.
type decisionCache struct {
	mu         sync.RWMutex
	entries    map[string]map[string]cachedDecision // plugin ID -> permissions hash
	generation uint64                               // changes with every invalidation
	flight     singleflight.Group
}

func (c *decisionCache) get(pluginID, sha string) (cachedDecision, bool, uint64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	d, ok := c.entries[pluginID][sha]
	return d, ok, c.generation
}

// set stores d unless something was invalidated since generation was read. Otherwise a decision
// made just before a revoke would be stored just after it.
func (c *decisionCache) set(pluginID, sha string, d cachedDecision, generation uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return false
	}
	if c.entries == nil {
		c.entries = make(map[string]map[string]cachedDecision)
	}
	if c.entries[pluginID] == nil {
		c.entries[pluginID] = make(map[string]cachedDecision)
	}
	c.entries[pluginID][sha] = d
	return true
}

// InvalidateDecisions drops the cached decisions for a plugin, or for all plugins if pluginID is
// empty. Every node must call it when an approval changes.
func (e *ConsentEvaluator) InvalidateDecisions(pluginID string) {
	c := &e.decisions
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	if pluginID == "" {
		clear(c.entries)
		return
	}
	delete(c.entries, pluginID)
}

// EvaluateCall is Evaluate for a single gateway call. It reuses a recent decision, so a call
// normally needs no database query. sha is the permissions hash of m.
//
// If the database cannot be reached, an approval that was read within the last minute stays valid.
// A revoked or expired approval does not, and neither does one that this node has not read yet.
func (e *ConsentEvaluator) EvaluateCall(m ManifestPermissions, sha string) ConsentDecision {
	e.mu.RLock()
	now := e.nowFn()
	privilegedAllowed := e.privilegedAllowed
	e.mu.RUnlock()

	cached, ok, generation := e.decisions.get(m.PluginID, sha)
	if ok && cached.RequiredTier == TierPrivileged && privilegedAllowed != nil && !privilegedAllowed() {
		return e.Evaluate(SurfaceReplicaReg, m)
	}
	if ok && now.Before(cached.refreshAt) && !cached.expired(now) {
		return cached.ConsentDecision
	}

	// Without the generation in the key, a call that comes after a revoke could join a lookup that
	// started before it.
	key := strconv.FormatUint(generation, 10) + "|" + sha + "|" + m.PluginID
	refresh := func() (any, error) {
		return e.refreshDecision(m, sha, cached, generation), nil
	}
	if cached.usableInOutage(now) && cached.outage {
		// A query can hang until its timeout, so calls don't wait for the next attempt.
		e.decisions.flight.DoChan(key, refresh)
		return cached.ConsentDecision
	}
	res, _, _ := e.decisions.flight.Do(key, refresh)
	return res.(ConsentDecision)
}

func (e *ConsentEvaluator) refreshDecision(m ManifestPermissions, sha string, cached cachedDecision, generation uint64) ConsentDecision {
	start := e.clock()
	// Another call may have finished the lookup since the caller read the cache.
	if fresh, ok, current := e.decisions.get(m.PluginID, sha); ok && current == generation && start.Before(fresh.refreshAt) && !fresh.expired(start) {
		return fresh.ConsentDecision
	}
	d := cachedDecision{ConsentDecision: e.Evaluate(SurfaceReplicaReg, m), readAt: start}
	end := e.clock()
	d.refreshAt = end.Add(decisionRetry)
	if d.Allowed {
		d.refreshAt = end.Add(decisionTTL)
	}
	if d.Reason == ReasonApprovalsUnavailable && cached.usableInOutage(end) {
		kept := cached
		kept.outage = true
		kept.refreshAt = d.refreshAt
		if e.decisions.set(m.PluginID, sha, kept, generation) {
			return kept.ConsentDecision
		}
		return d.ConsentDecision
	}
	e.decisions.set(m.PluginID, sha, d, generation)
	return d.ConsentDecision
}

func (e *ConsentEvaluator) clock() time.Time {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.nowFn()
}
