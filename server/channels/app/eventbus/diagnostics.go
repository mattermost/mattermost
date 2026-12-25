// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"slices"
	"sync"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// maxRecentRefusals is how many refusals the bus remembers for diagnostics.
const maxRecentRefusals = 100

// Refusal is an emit or action call refused by an admission check.
type Refusal struct {
	// At is in Unix milliseconds.
	At       int64  `json:"at" yaml:"at"`
	PluginID string `json:"plugin_id" yaml:"plugin_id"`
	Limit    string `json:"limit" yaml:"limit"`
	ErrorID  string `json:"error_id,omitempty" yaml:"error_id,omitempty"`
	// TraceID is empty when the refused call had no valid cause.
	TraceID string   `json:"trace_id,omitempty" yaml:"trace_id,omitempty"`
	Path    []string `json:"path,omitempty" yaml:"path,omitempty"`
}

// refusalLog keeps the most recent refusals in a ring.
type refusalLog struct {
	mu      sync.Mutex
	entries []Refusal
	next    int
}

func (l *refusalLog) add(r Refusal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) < maxRecentRefusals {
		l.entries = append(l.entries, r)
		return
	}
	l.entries[l.next] = r
	l.next = (l.next + 1) % maxRecentRefusals
}

// list returns the refusals, oldest first.
func (l *refusalLog) list() []Refusal {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Concat(l.entries[l.next:], l.entries[:l.next])
}

// PluginRegistrations counts what one plugin registered.
type PluginRegistrations struct {
	Groups  int `json:"groups" yaml:"groups"`
	Events  int `json:"events" yaml:"events"`
	Actions int `json:"actions" yaml:"actions"`
}

// SubscriberStats describes one subscriber's queue.
type SubscriberStats struct {
	Subscriptions int   `json:"subscriptions" yaml:"subscriptions"`
	QueueSize     int   `json:"queue_size" yaml:"queue_size"`
	Workers       int   `json:"workers" yaml:"workers"`
	QueueDepth    int   `json:"queue_depth" yaml:"queue_depth"`
	QueueBytes    int64 `json:"queue_bytes" yaml:"queue_bytes"`
	StuckCalls    int64 `json:"stuck_calls" yaml:"stuck_calls"`
}

// Diagnostics is a snapshot of the bus on this node.
type Diagnostics struct {
	Enabled       bool                           `json:"enabled" yaml:"enabled"`
	Registrations map[string]PluginRegistrations `json:"registrations" yaml:"registrations"`
	Subscribers   map[string]SubscriberStats     `json:"subscribers" yaml:"subscribers"`
	// StuckActionCalls counts, per target plugin, action calls past their timeout that have not
	// returned. Targets with none are left out.
	StuckActionCalls map[string]int `json:"stuck_action_calls" yaml:"stuck_action_calls"`
	RecentRefusals   []Refusal      `json:"recent_refusals" yaml:"recent_refusals"`
}

// Diagnostics returns what each plugin registered, each subscriber's queue, the targets with
// stuck action calls, and the most recent refusals. It works whether or not the bus is enabled.
func (b *Bus) Diagnostics() *Diagnostics {
	return &Diagnostics{
		Enabled:          b.isEnabled(),
		Registrations:    b.registry.counts(),
		Subscribers:      b.subs.stats(),
		StuckActionCalls: b.stuckActions.snapshot(),
		RecentRefusals:   b.refusals.list(),
	}
}

func (r *registry) counts() map[string]PluginRegistrations {
	r.mu.RLock()
	defer r.mu.RUnlock()
	counts := make(map[string]PluginRegistrations, len(r.plugins))
	for pluginID, e := range r.plugins {
		counts[pluginID] = PluginRegistrations{Groups: len(e.groups), Events: len(e.events), Actions: len(e.actions)}
	}
	return counts
}

func (s *subscriptionSet) stats() map[string]SubscriberStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := make(map[string]SubscriberStats, len(s.subscribers))
	for pluginID, existing := range s.subscribers {
		stats[pluginID] = SubscriberStats{
			Subscriptions: len(existing.byID),
			QueueSize:     existing.opts.size,
			Workers:       existing.opts.workers,
			QueueDepth:    len(existing.queue.ch),
			QueueBytes:    existing.queue.bytes.Load(),
			StuckCalls:    existing.queue.stuck.Load(),
		}
	}
	return stats
}

// tracing reports whether trace logs would be written, so callers can skip building their fields.
func (b *Bus) tracing() bool {
	return b.logger.IsLevelEnabled(mlog.LvlTrace) || b.logger.IsLevelEnabled(mlog.LvlPluginEventBusTrace)
}

func (b *Bus) trace(msg string, fields ...mlog.Field) {
	b.logger.LogM(mlog.MlvlPluginEventBusTrace, msg, fields...)
}
