// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

var (
	ErrFailClosedRejected = errors.New("filters/dispatch: rejected by fail-closed hook")
)

type HookKind string

const (
	KindTransformer HookKind = "transformer"
	KindValidator   HookKind = "validator"
)

// DispatchRequest is the sync hook invocation context.
type DispatchRequest struct {
	HookName           string
	Input              registry.FilterInput
	Payload            string
	IsLocalModeSession bool // Auth hooks NEVER fail closed for local-mode sessions (GC2 #8).
}

// HookInvoker executes a single remote/local plugin hook call.
type HookInvoker func(ctx context.Context, pluginID, payload string) (newPayload string, rejectReason string, err error)

// SyncDispatcher runs sequential transformers followed by parallel validators,
// enforcing per-call caps and the 12s total chain budget, applying each match set's
// fail_policy on error, timeout, or budget exhaustion.
type SyncDispatcher struct {
	store          *FilterStore
	chainBudget    time.Duration
	perCallTimeout time.Duration
	invokers       map[string]HookInvoker
	kinds          map[string]HookKind
	mu             sync.RWMutex
}

func NewSyncDispatcher(store *FilterStore, chainBudget, perCallTimeout time.Duration) *SyncDispatcher {
	if chainBudget <= 0 {
		chainBudget = DefaultChainBudget
	}
	if perCallTimeout <= 0 {
		perCallTimeout = CapClass2Validator
	}
	return &SyncDispatcher{
		store:          store,
		chainBudget:    chainBudget,
		perCallTimeout: perCallTimeout,
		invokers:       make(map[string]HookInvoker),
		kinds:          make(map[string]HookKind),
	}
}

func (d *SyncDispatcher) RegisterInvoker(pluginID string, kind HookKind, fn HookInvoker) {
	d.mu.Lock()
	d.invokers[pluginID] = fn
	d.kinds[pluginID] = kind
	d.mu.Unlock()
}

func effectiveFailClosed(entry *HookFilterEntry, isLocalModeSession bool) bool {
	if entry.IsAuthHook && isLocalModeSession {
		return false // GC2 #8: auth hooks never fail closed for local-mode sessions.
	}
	return entry.FailPolicy == FailClosed
}

// Dispatch evaluates filters (0 RPCs when nothing matches), executes matching
// transformers sequentially in lexical plugin_id order, then executes matching
// validators in parallel, enforcing the total chain budget.
func (d *SyncDispatcher) Dispatch(ctx context.Context, req DispatchRequest) (string, error) {
	matched := d.store.MatchingEntries(req.HookName, req.Input)
	if len(matched) == 0 {
		return req.Payload, nil
	}

	sort.Slice(matched, func(i, j int) bool { return matched[i].PluginID < matched[j].PluginID })

	d.mu.RLock()
	var transformers, validators []*HookFilterEntry
	invokers := make(map[string]HookInvoker, len(matched))
	for _, m := range matched {
		invokers[m.PluginID] = d.invokers[m.PluginID]
		if d.kinds[m.PluginID] == KindValidator {
			validators = append(validators, m)
		} else {
			transformers = append(transformers, m)
		}
	}
	d.mu.RUnlock()

	chainCtx, chainCancel := context.WithTimeout(ctx, d.chainBudget)
	defer chainCancel()

	curPayload := req.Payload

	// Phase 1: Sequential transformers.
	for _, entry := range transformers {
		if chainCtx.Err() != nil {
			if effectiveFailClosed(entry, req.IsLocalModeSession) {
				return "", fmt.Errorf("%w: plugin=%s chain budget exhausted", ErrFailClosedRejected, entry.PluginID)
			}
			continue
		}
		fn := invokers[entry.PluginID]
		if fn == nil {
			if effectiveFailClosed(entry, req.IsLocalModeSession) {
				return "", fmt.Errorf("%w: plugin=%s unavailable", ErrFailClosedRejected, entry.PluginID)
			}
			continue
		}
		callCtx, cancel := context.WithTimeout(chainCtx, d.perCallTimeout)
		newPayload, reject, err := fn(callCtx, entry.PluginID, curPayload)
		cancel()
		if reject != "" {
			return "", fmt.Errorf("%w: plugin=%s reason=%s", ErrFailClosedRejected, entry.PluginID, reject)
		}
		if err != nil {
			if effectiveFailClosed(entry, req.IsLocalModeSession) {
				return "", fmt.Errorf("%w: plugin=%s err=%v", ErrFailClosedRejected, entry.PluginID, err)
			}
			continue
		}
		curPayload = newPayload
	}

	// Phase 2: Parallel validators.
	if len(validators) > 0 {
		errCh := make(chan error, len(validators))
		var wg sync.WaitGroup
		for _, entry := range validators {
			wg.Add(1)
			go func(e *HookFilterEntry) {
				defer wg.Done()
				if chainCtx.Err() != nil {
					if effectiveFailClosed(e, req.IsLocalModeSession) {
						errCh <- fmt.Errorf("%w: plugin=%s chain budget exhausted", ErrFailClosedRejected, e.PluginID)
					}
					return
				}
				fn := invokers[e.PluginID]
				if fn == nil {
					if effectiveFailClosed(e, req.IsLocalModeSession) {
						errCh <- fmt.Errorf("%w: plugin=%s unavailable", ErrFailClosedRejected, e.PluginID)
					}
					return
				}
				callCtx, cancel := context.WithTimeout(chainCtx, d.perCallTimeout)
				_, reject, err := fn(callCtx, e.PluginID, curPayload)
				cancel()
				if reject != "" {
					errCh <- fmt.Errorf("%w: plugin=%s reason=%s", ErrFailClosedRejected, e.PluginID, reject)
					return
				}
				if err != nil && effectiveFailClosed(e, req.IsLocalModeSession) {
					errCh <- fmt.Errorf("%w: plugin=%s err=%v", ErrFailClosedRejected, e.PluginID, err)
				}
			}(entry)
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			if err != nil {
				return "", err
			}
		}
	}

	return curPayload, nil
}
