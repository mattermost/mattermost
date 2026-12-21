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
	storeA.SetPeers(NewReplicaEventPeerBarrier(storeA, func(_ context.Context, _, topic string, payload []byte) error {
		aToB.Add(1)
		applied, err := HandleReplicaFilterSync(storeB, topic, payload)
		require.NoError(t, err)
		require.True(t, applied)
		return nil
	}))
	storeB.SetPeers(NewReplicaEventPeerBarrier(storeB, func(_ context.Context, _, topic string, payload []byte) error {
		bToA.Add(1)
		applied, err := HandleReplicaFilterSync(storeA, topic, payload)
		require.NoError(t, err)
		require.True(t, applied)
		return nil
	}))

	// Update on A must be visible on B before UpdateHookFilter returns, without echoing back.
	rev, err := storeA.UpdateHookFilter(context.Background(), "com.example.guard", "MessageWillBePosted", 0, []string{"ch-1", "ch-2"}, FailClosed, nil)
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
	applied, err := HandleReplicaFilterSync(storeB, TopicFilterSync, stalePayload)
	require.NoError(t, err)
	require.False(t, applied)

	// Peer barrier failure must surface ErrBarrierTimeout.
	storeA.SetPeers(NewReplicaEventPeerBarrier(storeA, func(_ context.Context, _, _ string, _ []byte) error {
		return errors.New("peer unreachable")
	}))
	_, err = storeA.UpdateHookFilter(context.Background(), "com.example.guard", "MessageWillBePosted", 1, []string{"ch-1"}, FailClosed, nil)
	require.ErrorIs(t, err, ErrBarrierTimeout)
}
