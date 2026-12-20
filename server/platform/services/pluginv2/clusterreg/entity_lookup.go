// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package clusterreg

import (
	"context"
	"sort"
	"sync"
	"time"
)

// DefaultLookupTimeout is the per-plugin timeout for sequential EntityLookup fall-through.
const DefaultLookupTimeout = 3 * time.Second

// EntityCard is the resolved entity preview returned by a plugin.
type EntityCard struct {
	PluginID string
	Title    string
	Subtitle string
	URL      string
}

// EntityLookupFunc executes a single plugin's entity lookup for url/entityRef.
// Returning (nil, nil) means "not handled by this plugin — fall through".
type EntityLookupFunc func(ctx context.Context, entityRef string) (*EntityCard, error)

// EntityLookupRegistry dispatches entity lookups sequentially in deterministic lexical
// plugin_id order: the first non-nil EntityCard wins, and any error or timeout (default 3s)
// falls through open to the next registered plugin.
type EntityLookupRegistry struct {
	mu      sync.RWMutex
	timeout time.Duration
	entries map[string]EntityLookupFunc
}

func NewEntityLookupRegistry(perPluginTimeout time.Duration) *EntityLookupRegistry {
	if perPluginTimeout <= 0 {
		perPluginTimeout = DefaultLookupTimeout
	}
	return &EntityLookupRegistry{
		timeout: perPluginTimeout,
		entries: make(map[string]EntityLookupFunc),
	}
}

func (r *EntityLookupRegistry) Register(pluginID string, fn EntityLookupFunc) {
	if pluginID == "" || fn == nil {
		return
	}
	r.mu.Lock()
	r.entries[pluginID] = fn
	r.mu.Unlock()
}

func (r *EntityLookupRegistry) Unregister(pluginID string) {
	r.mu.Lock()
	delete(r.entries, pluginID)
	r.mu.Unlock()
}

// Lookup runs registered handlers in lexical plugin_id order, returning the first non-nil
// EntityCard. Errors and per-plugin timeouts fall through open to subsequent plugins.
func (r *EntityLookupRegistry) Lookup(ctx context.Context, entityRef string) *EntityCard {
	r.mu.RLock()
	ids := make([]string, 0, len(r.entries))
	fns := make(map[string]EntityLookupFunc, len(r.entries))
	for id, fn := range r.entries {
		ids = append(ids, id)
		fns[id] = fn
	}
	timeout := r.timeout
	r.mu.RUnlock()

	sort.Strings(ids)
	for _, id := range ids {
		if ctx.Err() != nil {
			return nil
		}
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		card, err := fns[id](callCtx, entityRef)
		cancel()
		if err == nil && card != nil {
			if card.PluginID == "" {
				card.PluginID = id
			}
			return card
		}
	}
	return nil
}
