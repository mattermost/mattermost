// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// TopicFilterSync is the BroadcastReplicaEvent topic used to replicate FilterStore
// updates across HA Core pods.
const TopicFilterSync = "pluginv2:filter_sync"

// FilterSyncEvent is the wire payload carried over BroadcastReplicaEvent when a Core
// node updates a plugin's FilterStore entry.
type FilterSyncEvent struct {
	PluginID      string                `json:"plugin_id"`
	HookName      string                `json:"hook_name"`
	Revision      int64                 `json:"revision"`
	Active        bool                  `json:"active"`
	Suspended     bool                  `json:"suspended,omitempty"`
	Privileged    bool                  `json:"privileged,omitempty"`
	Static        registry.StaticFilter `json:"static,omitzero"`
	UseDynamic    bool                  `json:"use_dynamic,omitempty"`
	ChannelIDs    []string              `json:"channel_ids,omitempty"`
	DynamicFilter registry.StaticFilter `json:"dynamic_filter,omitzero"`
	FailPolicy    FailPolicy            `json:"fail_policy,omitempty"`
	IsAuthHook    bool                  `json:"is_auth_hook,omitempty"`
}

// ReplicaEventBroadcastFunc matches PluginV2GatewayBackend.BroadcastReplicaEvent.
type ReplicaEventBroadcastFunc func(ctx context.Context, pluginID, topic string, payload []byte) error

// MarshalFilterSyncEvent encodes a HookFilterEntry for cross-pod replication.
func MarshalFilterSyncEvent(entry *HookFilterEntry) ([]byte, error) {
	if entry == nil {
		return nil, errors.New("filters: nil entry")
	}
	channelIDs := slices.Sorted(maps.Keys(entry.DynamicIDs))

	ev := FilterSyncEvent{
		PluginID:      entry.PluginID,
		HookName:      entry.HookName,
		Revision:      entry.Revision,
		Active:        entry.Active,
		Suspended:     entry.Suspended,
		Privileged:    entry.Privileged,
		Static:        entry.Static,
		UseDynamic:    entry.UseDynamic,
		ChannelIDs:    channelIDs,
		DynamicFilter: entry.DynamicFilter,
		FailPolicy:    entry.FailPolicy,
		IsAuthHook:    entry.IsAuthHook,
	}
	return json.Marshal(ev)
}

// UnmarshalFilterSyncEvent decodes a replicated FilterSyncEvent into a HookFilterEntry.
// Unknown fields are an error: a newer node may have sent a predicate this node cannot apply.
func UnmarshalFilterSyncEvent(data []byte) (*HookFilterEntry, error) {
	var ev FilterSyncEvent
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil {
		return nil, fmt.Errorf("filters: decode filter sync event: %w", err)
	}
	if ev.PluginID == "" || ev.HookName == "" {
		return nil, errors.New("filters: filter sync event missing plugin_id or hook_name")
	}
	dyn := make(map[string]struct{}, len(ev.ChannelIDs))
	for _, id := range ev.ChannelIDs {
		if id != "" {
			dyn[id] = struct{}{}
		}
	}
	return &HookFilterEntry{
		PluginID:      ev.PluginID,
		HookName:      ev.HookName,
		Revision:      ev.Revision,
		Active:        ev.Active,
		Suspended:     ev.Suspended,
		Privileged:    ev.Privileged,
		Static:        ev.Static,
		UseDynamic:    ev.UseDynamic,
		DynamicIDs:    dyn,
		DynamicFilter: ev.DynamicFilter,
		FailPolicy:    ev.FailPolicy,
		IsAuthHook:    ev.IsAuthHook,
	}, nil
}

// NewReplicaEventPeerBarrier returns a PeerBarrierFunc that snapshots the updated
// FilterStore entry and broadcasts it to peer Core replicas via BroadcastReplicaEvent.
func NewReplicaEventPeerBarrier(store *FilterStore, broadcast ReplicaEventBroadcastFunc) PeerBarrierFunc {
	return func(ctx context.Context, pluginID, hookName string, revision int64) error {
		if store == nil || broadcast == nil {
			return nil
		}
		entry, ok := store.Entry(pluginID, hookName)
		if !ok {
			return nil
		}
		if entry.Revision < revision {
			entry.Revision = revision
		}
		payload, err := MarshalFilterSyncEvent(entry)
		if err != nil {
			return err
		}
		return broadcast(ctx, pluginID, TopicFilterSync, payload)
	}
}

// HandleReplicaFilterSync applies an incoming BroadcastReplicaEvent payload to store
// when topic == TopicFilterSync. pluginID is the plugin named by the cluster message. If the
// payload cannot be decoded, the plugin's fail-closed entries match everything.
func HandleReplicaFilterSync(store *FilterStore, pluginID, topic string, payload []byte) (bool, error) {
	if store == nil || topic != TopicFilterSync {
		return false, nil
	}
	entry, err := UnmarshalFilterSyncEvent(payload)
	if err == nil && entry.PluginID != pluginID {
		return false, fmt.Errorf("filters: filter sync event for %q sent as %q", entry.PluginID, pluginID)
	}
	if err != nil {
		if known, stopped := recoverSyncEvent(payload); !stopped {
			known.PluginID = pluginID
			store.failClosedOnUnknown(known)
		}
		return false, err
	}
	return store.ApplyReplicatedEntry(*entry), nil
}

// recoverSyncEvent reads what it can from an undecodable event. stopped reports that the
// sender has the filter disabled or suspended, so it must not start blocking here.
func recoverSyncEvent(payload []byte) (known HookFilterEntry, stopped bool) {
	var raw map[string]json.RawMessage
	if json.Unmarshal(payload, &raw) != nil {
		return known, false
	}
	active, suspended := true, false
	_ = json.Unmarshal(raw["hook_name"], &known.HookName)
	_ = json.Unmarshal(raw["fail_policy"], &known.FailPolicy)
	_ = json.Unmarshal(raw["active"], &active)
	_ = json.Unmarshal(raw["suspended"], &suspended)
	return known, !active || suspended
}
