// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package localcachelayer

import (
	"sync/atomic"

	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

// searchIndexHook passes the session attribute cache's writes to the access control search
// index, which keeps its own copy. Every function that writes sessionAttributeCache calls it;
// TestSessionAttributeCacheWritesReachSearchIndex enforces that.
type searchIndexHook struct {
	observer atomic.Pointer[einterfaces.AccessControlSearchIndexObserver]
}

func (h *searchIndexHook) get() einterfaces.AccessControlSearchIndexObserver {
	if h == nil {
		return nil
	}
	if o := h.observer.Load(); o != nil {
		return *o
	}
	return nil
}

func (h *searchIndexHook) sessionAttributes(sessionID string, attrs map[string]any, updatedAt int64) {
	if o := h.get(); o != nil {
		o.ObserveSessionAttributes(sessionID, attrs, updatedAt)
	}
}

func (h *searchIndexHook) sessionRemoved(sessionID string) {
	if o := h.get(); o != nil {
		o.ObserveSessionRemoved(sessionID)
	}
}

func (h *searchIndexHook) allSessionsRemoved() {
	if o := h.get(); o != nil {
		o.ObserveAllSessionAttributesRemoved()
	}
}

func (h *searchIndexHook) attributesChanged(objectType, targetID string) {
	if o := h.get(); o != nil {
		o.ObserveAttributesChanged(objectType, []string{targetID})
	}
}

func (h *searchIndexHook) schemaChanged() {
	if o := h.get(); o != nil {
		o.ObserveAttributeSchemaChanged()
	}
}

// SetSearchIndexObserver attaches the access control search index; nil detaches it.
func (s LocalCacheStore) SetSearchIndexObserver(o einterfaces.AccessControlSearchIndexObserver) {
	if o == nil {
		s.searchIndex.observer.Store(nil)
		return
	}
	s.searchIndex.observer.Store(&o)
}
