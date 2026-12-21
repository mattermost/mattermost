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
	IsLocalModeSession bool // Auth hooks never fail closed for local-mode sessions.
}

// HookInvoker executes a single remote/local plugin hook call.
type HookInvoker func(ctx context.Context, pluginID, payload string) (newPayload string, rejectReason string, err error)

// SyncDispatcher runs sync hook chains within a per-call cap and a total chain budget,
// applying each entry's fail_policy on error, timeout, or budget exhaustion.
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
		return false // Otherwise a broken auth plugin could lock out local administration.
	}
	return entry.FailPolicy == FailClosed
}

// call runs one hook. ok reports that newPayload is usable; a failing fail-open hook returns
// neither ok nor an error.
func (d *SyncDispatcher) call(chainCtx context.Context, entry *HookFilterEntry, fn HookInvoker, payload string, isLocalModeSession bool) (newPayload string, ok bool, err error) {
	failClosed := effectiveFailClosed(entry, isLocalModeSession)
	if chainCtx.Err() != nil {
		if failClosed {
			return "", false, fmt.Errorf("%w: plugin=%s chain budget exhausted", ErrFailClosedRejected, entry.PluginID)
		}
		return "", false, nil
	}
	if fn == nil {
		if failClosed {
			return "", false, fmt.Errorf("%w: plugin=%s unavailable", ErrFailClosedRejected, entry.PluginID)
		}
		return "", false, nil
	}
	callCtx, cancel := context.WithTimeout(chainCtx, d.perCallTimeout)
	newPayload, reject, callErr := fn(callCtx, entry.PluginID, payload)
	cancel()
	if reject != "" {
		return "", false, fmt.Errorf("%w: plugin=%s reason=%s", ErrFailClosedRejected, entry.PluginID, reject)
	}
	if callErr != nil {
		if failClosed {
			return "", false, fmt.Errorf("%w: plugin=%s err=%v", ErrFailClosedRejected, entry.PluginID, callErr)
		}
		return "", false, nil
	}
	return newPayload, true, nil
}

// Dispatch runs the matching transformers sequentially in lexical plugin_id order, then
// the matching validators in parallel. It makes no calls when nothing matches.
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

	for _, entry := range transformers {
		newPayload, ok, err := d.call(chainCtx, entry, invokers[entry.PluginID], curPayload, req.IsLocalModeSession)
		if err != nil {
			return "", err
		}
		if ok {
			curPayload = newPayload
		}
	}

	if len(validators) > 0 {
		errCh := make(chan error, len(validators))
		var wg sync.WaitGroup
		for _, entry := range validators {
			wg.Add(1)
			go func(e *HookFilterEntry) {
				defer wg.Done()
				if _, _, err := d.call(chainCtx, e, invokers[e.PluginID], curPayload, req.IsLocalModeSession); err != nil {
					errCh <- err
				}
			}(entry)
		}
		wg.Wait()
		close(errCh)
		if err := <-errCh; err != nil {
			return "", err
		}
	}

	return curPayload, nil
}
