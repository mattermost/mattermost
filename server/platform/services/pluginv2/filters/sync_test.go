// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestFilterStore_MultiCoreBarrier(t *testing.T) {
	storeA := NewFilterStore(100)
	storeB := NewFilterStore(100)

	var aToB, bToA atomic.Int64
	storeA.SetPeers(NewReplicaEventPeerBarrier(storeA, func(_ context.Context, pluginID, topic string, payload []byte) error {
		aToB.Add(1)
		applied, err := HandleReplicaFilterSync(storeB, pluginID, topic, payload)
		require.NoError(t, err)
		require.True(t, applied)
		return nil
	}))
	storeB.SetPeers(NewReplicaEventPeerBarrier(storeB, func(_ context.Context, pluginID, topic string, payload []byte) error {
		bToA.Add(1)
		applied, err := HandleReplicaFilterSync(storeA, pluginID, topic, payload)
		require.NoError(t, err)
		require.True(t, applied)
		return nil
	}))

	// Update on A must be visible on B before UpdateHookFilter returns, without echoing back.
	rev, err := storeA.UpdateHookFilter(context.Background(), "com.example.guard", "MessageWillBePosted", 0, []string{"ch-1", "ch-2"}, FailClosed, nil, nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), rev)
	require.Equal(t, int64(1), aToB.Load())
	require.Equal(t, int64(0), bToA.Load(), "ApplyReplicatedEntry must not re-broadcast")

	entryB, ok := storeB.Entry("com.example.guard", "MessageWillBePosted")
	require.True(t, ok)
	require.Equal(t, int64(1), entryB.Revision)
	require.Equal(t, FailClosed, entryB.FailPolicy)
	require.True(t, entryB.Matches(registry.FilterInput{ChannelID: "ch-1"}))
	require.False(t, entryB.Matches(registry.FilterInput{ChannelID: "ch-other"}))

	// Stale revision delivery must be ignored.
	stalePayload, err := MarshalFilterSyncEvent(&HookFilterEntry{
		PluginID:   "com.example.guard",
		HookName:   "MessageWillBePosted",
		Revision:   0,
		Active:     true,
		UseDynamic: true,
		DynamicIDs: map[string]struct{}{"stale": {}},
		FailPolicy: FailOpen,
	})
	require.NoError(t, err)
	applied, err := HandleReplicaFilterSync(storeB, "com.example.guard", TopicFilterSync, stalePayload)
	require.NoError(t, err)
	require.False(t, applied)

	// Peer barrier failure must surface ErrBarrierTimeout.
	storeA.SetPeers(NewReplicaEventPeerBarrier(storeA, func(_ context.Context, _, _ string, _ []byte) error {
		return errors.New("peer unreachable")
	}))
	_, err = storeA.UpdateHookFilter(context.Background(), "com.example.guard", "MessageWillBePosted", 1, []string{"ch-1"}, FailClosed, nil, nil)
	require.ErrorIs(t, err, ErrBarrierTimeout)
}

func TestFilterSync_PeerMatchesTheSamePosts(t *testing.T) {
	ctx := context.Background()
	predicates := &registry.StaticFilter{TeamIDs: []string{"team-1"}, MessageContains: []string{"secret"}}

	for name, channelIDs := range map[string][]string{
		"predicates only":            nil,
		"channel IDs and predicates": {"ch-1"},
	} {
		t.Run(name, func(t *testing.T) {
			nodeA, nodeB := NewFilterStore(100), NewFilterStore(100)
			nodeA.SetPeers(NewReplicaEventPeerBarrier(nodeA, func(_ context.Context, pluginID, topic string, payload []byte) error {
				_, err := HandleReplicaFilterSync(nodeB, pluginID, topic, payload)
				return err
			}))
			_, err := nodeA.UpdateHookFilter(ctx, testPlugin, guardHook, 0, channelIDs, FailClosed, predicates, nil)
			require.NoError(t, err)

			for _, channel := range []string{"ch-1", "ch-2"} {
				for _, team := range []string{"team-1", "team-2"} {
					for _, message := range []string{"a secret", "hello"} {
						in := registry.FilterInput{ChannelID: channel, TeamID: team, Message: message}
						want := team == "team-1" && message == "a secret" && (channelIDs == nil || channel == "ch-1")
						requireMatch(t, nodeA, want, in)
						requireMatch(t, nodeB, want, in)
					}
				}
			}

			suspended, err := nodeA.SuspendClosedFilters(ctx, testPlugin)
			require.NoError(t, err)
			require.Equal(t, 1, suspended)
			requireMatch(t, nodeB, false, registry.FilterInput{ChannelID: "ch-1", TeamID: "team-1", Message: "secret"})
		})
	}
}

func TestFilterSync_UndecodableEventFailsClosed(t *testing.T) {
	const newerNode = `{"plugin_id":"com.example.guard","hook_name":"MessageWillBePosted","revision":2,"active":true,"fail_policy":"fail_closed","new_predicate":["x"]}`

	guarded := func(t *testing.T, policy FailPolicy) *FilterStore {
		store := NewFilterStore(100)
		_, err := store.UpdateHookFilter(context.Background(), testPlugin, guardHook, 0, []string{"ch-1"}, policy, nil, nil)
		require.NoError(t, err)
		return store
	}
	sync := func(t *testing.T, store *FilterStore, payload string) {
		_, err := HandleReplicaFilterSync(store, testPlugin, TopicFilterSync, []byte(payload))
		require.Error(t, err)
	}

	t.Run("unknown field", func(t *testing.T) {
		store := guarded(t, FailClosed)
		sync(t, store, newerNode)
		requireMatch(t, store, true, post("ch-other", ""))

		// The next good update restores normal matching.
		payload, err := MarshalFilterSyncEvent(&HookFilterEntry{
			PluginID: testPlugin, HookName: guardHook, Revision: 3, Active: true, UseDynamic: true,
			DynamicIDs: map[string]struct{}{"ch-1": {}}, FailPolicy: FailClosed,
		})
		require.NoError(t, err)
		applied, err := HandleReplicaFilterSync(store, testPlugin, TopicFilterSync, payload)
		require.NoError(t, err)
		require.True(t, applied)
		requireMatch(t, store, false, post("ch-other", ""))
	})

	t.Run("hook this node has not seen", func(t *testing.T) {
		store := NewFilterStore(100)
		sync(t, store, newerNode)
		requireMatch(t, store, true, post("ch-other", ""))
	})

	t.Run("not JSON", func(t *testing.T) {
		store := guarded(t, FailClosed)
		sync(t, store, "\x00")
		requireMatch(t, store, true, post("ch-other", ""))
	})

	t.Run("fail-open entry keeps its filter", func(t *testing.T) {
		store := guarded(t, FailOpen)
		sync(t, store, "\x00")
		requireMatch(t, store, false, post("ch-other", ""))
	})

	t.Run("suspended on the sender", func(t *testing.T) {
		store := guarded(t, FailClosed)
		sync(t, store, `{"hook_name":"MessageWillBePosted","active":true,"suspended":true,"fail_policy":"fail_closed","new_predicate":1}`)
		requireMatch(t, store, false, post("ch-other", ""))
	})

	t.Run("event for another plugin", func(t *testing.T) {
		store := NewFilterStore(100)
		payload, err := MarshalFilterSyncEvent(&HookFilterEntry{PluginID: "com.example.other", HookName: guardHook, Revision: 1, Active: true})
		require.NoError(t, err)
		sync(t, store, string(payload))
		_, ok := store.Entry("com.example.other", guardHook)
		require.False(t, ok)
	})
}
