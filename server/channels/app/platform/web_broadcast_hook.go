// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package platform

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type BroadcastHook interface {
	// Process takes a WebSocket event and modifies it in some way. It is passed a HookedWebSocketEvent which allows
	// safe modification of the event.
	Process(msg *HookedWebSocketEvent, webConn *WebConn, args map[string]any) error
}

// BroadcastHookCache holds values that broadcast hooks compute once per event and reuse for
// every recipient connection on a hub. A hub runs its hooks on a single goroutine and makes
// a new cache for each event, so the cache needs no locking. Only store values that are the
// same for every recipient; permission decisions must stay per connection.
type BroadcastHookCache struct {
	values map[any]any
}

func NewBroadcastHookCache() *BroadcastHookCache {
	return &BroadcastHookCache{values: make(map[any]any)}
}

// GetOrCompute returns the value cached under key, computing and storing it on first use.
// With a nil cache it always computes.
func GetOrCompute[T any](cache *BroadcastHookCache, key any, compute func() T) T {
	if cache == nil {
		return compute()
	}
	if value, ok := cache.values[key]; ok {
		return value.(T)
	}
	value := compute()
	cache.values[key] = value
	return value
}

func (h *Hub) runBroadcastHooks(msg *model.WebSocketEvent, webConn *WebConn, hookIDs []string, hookArgs []map[string]any, cache *BroadcastHookCache) *model.WebSocketEvent {
	if len(hookIDs) == 0 {
		return msg
	}

	hookedEvent := MakeHookedWebSocketEventWithCache(msg, cache)

	for i, hookID := range hookIDs {
		hook := h.broadcastHooks[hookID]
		args := hookArgs[i]
		if hook == nil {
			mlog.Warn("runBroadcastHooks: Unable to find broadcast hook", mlog.String("hook_id", hookID))
			continue
		}

		err := hook.Process(hookedEvent, webConn, args)
		if err != nil {
			mlog.Warn("runBroadcastHooks: Error processing hook", mlog.String("hook_id", hookID), mlog.Err(err))
		}

		if hookedEvent.IsRejected() {
			break
		}
	}

	return hookedEvent.Event()
}

// HookedWebSocketEvent is a wrapper for model.WebSocketEvent that is intended to provide a similar interface, except
// it ensures the original WebSocket event is not modified.
type HookedWebSocketEvent struct {
	original *model.WebSocketEvent
	copy     *model.WebSocketEvent
	cache    *BroadcastHookCache
}

func MakeHookedWebSocketEvent(event *model.WebSocketEvent) *HookedWebSocketEvent {
	return MakeHookedWebSocketEventWithCache(event, nil)
}

func MakeHookedWebSocketEventWithCache(event *model.WebSocketEvent, cache *BroadcastHookCache) *HookedWebSocketEvent {
	return &HookedWebSocketEvent{
		original: event,
		cache:    cache,
	}
}

// Cache returns the cache shared by every recipient of this event on the hub, or nil.
func (he *HookedWebSocketEvent) Cache() *BroadcastHookCache {
	return he.cache
}

func (he *HookedWebSocketEvent) Add(key string, value any) {
	he.copyIfNecessary()

	he.copy.Add(key, value)
}

// Reject drops the event for this connection only. The hub hands the same event to
// every connection, so rejecting it in place would drop it for all of them; Reject
// marks this connection's copy instead.
func (he *HookedWebSocketEvent) Reject() {
	he.copyIfNecessary()

	he.copy.Reject()
}

func (he *HookedWebSocketEvent) EventType() model.WebsocketEventType {
	if he.copy == nil {
		return he.original.EventType()
	}

	return he.copy.EventType()
}

// Get returns a value from the WebSocket event data. You should never mutate a value returned by this method.
func (he *HookedWebSocketEvent) Get(key string) any {
	if he.copy == nil {
		return he.original.GetData()[key]
	}

	return he.copy.GetData()[key]
}

// copyIfNecessary should be called by any mutative method to ensure that the copy is instantiated.
func (he *HookedWebSocketEvent) copyIfNecessary() {
	if he.copy == nil {
		he.copy = he.original.RemovePrecomputedJSON()
	}
}

func (he *HookedWebSocketEvent) IsRejected() bool {
	if he.copy == nil {
		return he.original.IsRejected()
	}

	return he.copy.IsRejected()
}

func (he *HookedWebSocketEvent) Event() *model.WebSocketEvent {
	if he.copy == nil {
		return he.original
	}

	return he.copy
}
