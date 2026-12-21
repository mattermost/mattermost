// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

// TopicFilterSync is the BroadcastReplicaEvent topic used to replicate FilterStore
// updates across HA Core pods.
const TopicFilterSync = "pluginv2:filter_sync"

// FilterSyncEvent is the wire payload carried over BroadcastReplicaEvent when a Core
// node updates a plugin's FilterStore entry.
type FilterSyncEvent struct {
	PluginID   string                `json:"plugin_id"`
	HookName   string                `json:"hook_name"`
	Revision   int64                 `json:"revision"`
	Active     bool                  `json:"active"`
	Privileged bool                  `json:"privileged,omitempty"`
	Static     registry.StaticFilter `json:"static,omitempty"`
	UseDynamic bool                  `json:"use_dynamic,omitempty"`
	ChannelIDs []string              `json:"channel_ids,omitempty"`
	FailPolicy FailPolicy            `json:"fail_policy,omitempty"`
	IsAuthHook bool                  `json:"is_auth_hook,omitempty"`
}

// ReplicaEventBroadcastFunc matches PluginV2GatewayBackend.BroadcastReplicaEvent.
type ReplicaEventBroadcastFunc func(ctx context.Context, pluginID, topic string, payload []byte) error

// MarshalFilterSyncEvent encodes a HookFilterEntry for cross-pod replication.
func MarshalFilterSyncEvent(entry *HookFilterEntry) ([]byte, error) {
	if entry == nil {
		return nil, errors.New("filters: nil entry")
	}
	channelIDs := make([]string, 0, len(entry.DynamicIDs))
	for id := range entry.DynamicIDs {
		channelIDs = append(channelIDs, id)
	}
	sort.Strings(channelIDs)

	ev := FilterSyncEvent{
		PluginID:   entry.PluginID,
		HookName:   entry.HookName,
		Revision:   entry.Revision,
		Active:     entry.Active,
		Privileged: entry.Privileged,
		Static:     entry.Static,
		UseDynamic: entry.UseDynamic,
		ChannelIDs: channelIDs,
		FailPolicy: entry.FailPolicy,
		IsAuthHook: entry.IsAuthHook,
	}
	return json.Marshal(ev)
}

// UnmarshalFilterSyncEvent decodes a replicated FilterSyncEvent into a HookFilterEntry.
func UnmarshalFilterSyncEvent(data []byte) (*HookFilterEntry, error) {
	var ev FilterSyncEvent
	if err := json.Unmarshal(data, &ev); err != nil {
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
		PluginID:   ev.PluginID,
		HookName:   ev.HookName,
		Revision:   ev.Revision,
		Active:     ev.Active,
		Privileged: ev.Privileged,
		Static:     ev.Static,
		UseDynamic: ev.UseDynamic,
		DynamicIDs: dyn,
		FailPolicy: ev.FailPolicy,
		IsAuthHook: ev.IsAuthHook,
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
// when topic == TopicFilterSync.
func HandleReplicaFilterSync(store *FilterStore, topic string, payload []byte) (bool, error) {
	if store == nil || topic != TopicFilterSync {
		return false, nil
	}
	entry, err := UnmarshalFilterSyncEvent(payload)
	if err != nil {
		return false, err
	}
	return store.ApplyReplicatedEntry(*entry), nil
}
