// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

const testPlugin = "com.example.guard"

func post(channelID, message string) registry.FilterInput {
	return registry.FilterInput{ChannelID: channelID, Message: message}
}

func requireMatch(t *testing.T, store *FilterStore, want bool, in registry.FilterInput) {
	t.Helper()
	entry, ok := store.Entry(testPlugin, guardHook)
	require.True(t, ok)
	require.Equal(t, want, entry.Matches(in))
}

func TestFilterStore_UpdateHookFilter(t *testing.T) {
	ctx := context.Background()

	t.Run("empty dynamic set never matches", func(t *testing.T) {
		store := NewFilterStore(3)
		store.RegisterStatic(HookFilterEntry{PluginID: testPlugin, HookName: guardHook, UseDynamic: true, FailPolicy: FailClosed})
		requireMatch(t, store, false, post("ch-1", "hello"))
	})

	t.Run("row cap counts IDs and predicates", func(t *testing.T) {
		store := NewFilterStore(3)
		_, err := store.UpdateHookFilter(ctx, testPlugin, guardHook, 0, []string{"1", "2", "3", "4"}, FailClosed, nil, nil)
		require.ErrorIs(t, err, ErrFilterCapExceeded)
		_, err = store.UpdateHookFilter(ctx, testPlugin, guardHook, 0, []string{"1", "2"}, FailClosed, &registry.StaticFilter{MessageContains: []string{"a", "b"}}, nil)
		require.ErrorIs(t, err, ErrFilterCapExceeded)
	})

	t.Run("a non-privileged plugin cannot widen its static predicate", func(t *testing.T) {
		store := NewFilterStore(3)
		_, err := store.UpdateHookFilter(ctx, testPlugin, guardHook, 0, []string{"ch-1"}, FailOpen, nil, &registry.StaticFilter{})
		require.ErrorIs(t, err, ErrStaticWidenDenied)
	})

	t.Run("a stale revision is rejected and changes nothing", func(t *testing.T) {
		store := NewFilterStore(3)
		rev, err := store.UpdateHookFilter(ctx, testPlugin, guardHook, 0, []string{"ch-1"}, FailClosed, nil, nil)
		require.NoError(t, err)
		_, err = store.UpdateHookFilter(ctx, testPlugin, guardHook, rev-1, []string{"ch-2"}, FailOpen, nil, nil)
		require.ErrorIs(t, err, ErrRevisionMismatch)
		requireMatch(t, store, true, post("ch-1", ""))
		requireMatch(t, store, false, post("ch-2", ""))
	})

	t.Run("a partitioned peer times out the barrier", func(t *testing.T) {
		store := NewFilterStore(3)
		store.SetPeers(func(ctx context.Context, _, _ string, _ int64) error {
			<-ctx.Done()
			return ctx.Err()
		})
		timeout, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
		defer cancel()
		_, err := store.UpdateHookFilter(timeout, testPlugin, guardHook, 0, []string{"ch-1"}, FailOpen, nil, nil)
		require.ErrorIs(t, err, ErrBarrierTimeout)
	})
}

func TestFilterStore_ChannelGuardKeepsStaticFilter(t *testing.T) {
	store := NewFilterStore(3)
	store.RegisterStatic(HookFilterEntry{
		PluginID: testPlugin,
		HookName: guardHook,
		Static:   registry.StaticFilter{MessageContains: []string{"github.com/"}},
	})

	_, err := store.RegisterChannelGuard(testPlugin, []string{"ch-1"})
	require.NoError(t, err)
	_, err = store.RegisterChannelGuard(testPlugin, []string{"ch-2"})
	require.NoError(t, err)

	for _, ch := range []string{"ch-1", "ch-2"} {
		requireMatch(t, store, true, post(ch, "see github.com/x"))
		requireMatch(t, store, false, post(ch, "hello"))
	}
	requireMatch(t, store, false, post("ch-3", "see github.com/x"))
	entry, _ := store.Entry(testPlugin, guardHook)
	require.Equal(t, FailClosed, entry.FailPolicy)

	_, err = store.RegisterChannelGuard(testPlugin, []string{"ch-3", "ch-4"})
	require.ErrorIs(t, err, ErrFilterCapExceeded)

	// Refreshing the manifest keeps the guard.
	store.RegisterStatic(HookFilterEntry{PluginID: testPlugin, HookName: guardHook})
	requireMatch(t, store, true, post("ch-1", "hello"))
	entry, _ = store.Entry(testPlugin, guardHook)
	require.Equal(t, FailClosed, entry.FailPolicy)

	_, err = store.UnregisterChannelGuard(testPlugin, []string{"ch-1"})
	require.NoError(t, err)
	requireMatch(t, store, false, post("ch-1", "hello"))
	requireMatch(t, store, true, post("ch-2", "hello"))
}

func TestFilterStore_DisableSuspendAndUninstall(t *testing.T) {
	ctx := context.Background()
	store := NewFilterStore(3)
	_, err := store.RegisterChannelGuard(testPlugin, []string{"ch-1"})
	require.NoError(t, err)
	guarded := post("ch-1", "")

	store.DeactivateForPlugin(testPlugin)
	requireMatch(t, store, false, guarded)
	store.ReactivateForPlugin(testPlugin)
	requireMatch(t, store, true, guarded)

	suspended, err := store.SuspendClosedFilters(ctx, testPlugin)
	require.NoError(t, err)
	require.Equal(t, 1, suspended)
	requireMatch(t, store, false, guarded)

	// A crash-looping plugin restarts and registers its guard again.
	store.ReactivateForPlugin(testPlugin)
	_, err = store.RegisterChannelGuard(testPlugin, []string{"ch-1"})
	require.NoError(t, err)
	requireMatch(t, store, false, guarded)

	require.NoError(t, store.ResumeForPlugin(ctx, testPlugin))
	requireMatch(t, store, true, guarded)

	// A hook without a filter is suspended too, also while the plugin is disabled.
	store.DeactivateForPlugin(testPlugin)
	for _, want := range []int{1, 0} {
		suspended, err = store.SuspendClosedFilters(ctx, testPlugin, "OnSAMLLogin")
		require.NoError(t, err)
		require.Equal(t, want, suspended)
		entry, ok := store.Entry(testPlugin, "OnSAMLLogin")
		require.True(t, ok)
		require.True(t, entry.Suspended)
	}
	require.NoError(t, store.ResumeForPlugin(ctx, testPlugin))
	entry, _ := store.Entry(testPlugin, "OnSAMLLogin")
	require.False(t, entry.Suspended)

	require.NoError(t, store.DeleteForPlugin(context.Background(), testPlugin))
	_, ok := store.Entry(testPlugin, guardHook)
	require.False(t, ok)
}

func TestFilterStore_SummaryForPlugin(t *testing.T) {
	store := NewFilterStore(10)
	store.RegisterStatic(HookFilterEntry{PluginID: "com.plugin.a", HookName: "MessageWillBePosted", FailPolicy: FailClosed})
	store.RegisterStatic(HookFilterEntry{PluginID: "com.plugin.a", HookName: "MessageWillBeUpdated", FailPolicy: FailOpen})
	store.RegisterStatic(HookFilterEntry{PluginID: "com.plugin.b", HookName: "MessageWillBePosted", FailPolicy: FailClosed})

	active, closed, suspended := store.SummaryForPlugin("com.plugin.a")
	require.Equal(t, 2, active)
	require.Equal(t, 1, closed)
	require.Equal(t, 0, suspended)

	suspendedNow, err := store.SuspendClosedFilters(context.Background(), "com.plugin.a")
	require.NoError(t, err)
	require.Equal(t, 1, suspendedNow)

	active, closed, suspended = store.SummaryForPlugin("com.plugin.a")
	require.Equal(t, 1, active)
	require.Equal(t, 0, closed)
	require.Equal(t, 1, suspended)

	// Other plugins are unaffected.
	active, closed, suspended = store.SummaryForPlugin("com.plugin.b")
	require.Equal(t, 1, active)
	require.Equal(t, 1, closed)
	require.Equal(t, 0, suspended)
}
