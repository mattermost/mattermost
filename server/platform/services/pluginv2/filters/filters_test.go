// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package filters

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
)

func TestGC2_AllEightExitCriteriaAndChaosBarrier(t *testing.T) {
	store := NewFilterStore(3)

	// A dynamic hook with an empty set causes no RPCs.
	store.RegisterStatic(HookFilterEntry{
		PluginID:   "com.plugin.empty",
		HookName:   "MessageWillBePosted",
		UseDynamic: true,
		FailPolicy: FailClosed,
	})
	var rpcCalls atomic.Int64
	disp := NewSyncDispatcher(store, 120*time.Millisecond, 40*time.Millisecond)
	disp.RegisterInvoker("com.plugin.empty", KindValidator, func(_ context.Context, _, p string) (string, string, error) {
		rpcCalls.Add(1)
		return p, "", nil
	})
	out, err := disp.Dispatch(context.Background(), DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch1"},
		Payload:  "hello",
	})
	require.NoError(t, err)
	require.Equal(t, "hello", out)
	require.Zero(t, rpcCalls.Load(), "empty dynamic set must cause 0 RPCs")

	// An over-cap UpdateHookFilter is rejected.
	_, err = store.UpdateHookFilter(context.Background(), "com.plugin.empty", "MessageWillBePosted", 0, []string{"c1", "c2", "c3", "c4"}, FailClosed, nil)
	require.ErrorIs(t, err, ErrFilterCapExceeded)

	// A non-privileged plugin cannot widen its static predicate.
	store.RegisterStatic(HookFilterEntry{
		PluginID:   "com.plugin.s12",
		HookName:   "MessageWillBePosted",
		Static:     registry.StaticFilter{MessageContains: []string{"github.com/"}},
		UseDynamic: true,
		Privileged: false,
		FailPolicy: FailOpen,
	})
	_, err = store.UpdateHookFilter(context.Background(), "com.plugin.s12", "MessageWillBePosted", 0, []string{"ch1"}, FailOpen, &registry.StaticFilter{})
	require.ErrorIs(t, err, ErrStaticWidenDenied)

	// With the plugin dead, fail-closed sets reject inside the deadline and fail-open sets pass.
	_, err = store.RegisterChannelGuard("com.plugin.dead-closed", []string{"ch-guarded"})
	require.NoError(t, err)
	store.RegisterStatic(HookFilterEntry{
		PluginID:   "com.plugin.dead-open",
		HookName:   "MessageWillBePosted",
		FailPolicy: FailOpen,
	})
	disp.RegisterInvoker("com.plugin.dead-closed", KindValidator, func(ctx context.Context, _, _ string) (string, string, error) {
		<-ctx.Done()
		return "", "", ctx.Err()
	})
	disp.RegisterInvoker("com.plugin.dead-open", KindValidator, func(_ context.Context, _, _ string) (string, string, error) {
		return "", "", errors.New("connection refused")
	})

	start := time.Now()
	_, err = disp.Dispatch(context.Background(), DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-guarded"},
		Payload:  "post",
	})
	require.ErrorIs(t, err, ErrFailClosedRejected)
	require.Less(t, time.Since(start), 200*time.Millisecond)

	// Unguarded channel only hits dead-open -> passes!
	out, err = disp.Dispatch(context.Background(), DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-normal"},
		Payload:  "post",
	})
	require.NoError(t, err)
	require.Equal(t, "post", out)

	// mmctl --local clears the fail-closed set while the plugin crash-loops.
	require.Equal(t, 1, store.SuspendClosedFiltersLocal("com.plugin.dead-closed"))
	out, err = disp.Dispatch(context.Background(), DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-guarded"},
		Payload:  "post-after-breakglass",
	})
	require.NoError(t, err)
	require.Equal(t, "post-after-breakglass", out)

	// Disable deactivates, re-enable restores, uninstall deletes.
	hasClosed := func() bool {
		for _, m := range store.MatchingEntries("MessageWillBePosted", registry.FilterInput{ChannelID: "ch-guarded"}) {
			if m.PluginID == "com.plugin.dead-closed" {
				return true
			}
		}
		return false
	}
	store.ReactivateForPlugin("com.plugin.dead-closed")
	require.True(t, hasClosed())
	store.DeactivateForPlugin("com.plugin.dead-closed")
	require.False(t, hasClosed())
	store.DeleteForPlugin("com.plugin.dead-closed")
	store.ReactivateForPlugin("com.plugin.dead-closed")
	require.False(t, hasClosed())

	// Chain-budget exhaustion applies each entry's fail_policy.
	budgetStore := NewFilterStore(10)
	budgetStore.RegisterStatic(HookFilterEntry{PluginID: "a-slow", HookName: "MessageWillBePosted", FailPolicy: FailOpen})
	budgetStore.RegisterStatic(HookFilterEntry{PluginID: "b-closed", HookName: "MessageWillBePosted", FailPolicy: FailClosed})
	budgetDisp := NewSyncDispatcher(budgetStore, 30*time.Millisecond, 50*time.Millisecond)
	budgetDisp.RegisterInvoker("a-slow", KindTransformer, func(ctx context.Context, _, p string) (string, string, error) {
		<-ctx.Done()
		return p, "", ctx.Err()
	})
	budgetDisp.RegisterInvoker("b-closed", KindTransformer, func(_ context.Context, _, p string) (string, string, error) {
		return p, "", nil
	})
	_, err = budgetDisp.Dispatch(context.Background(), DispatchRequest{HookName: "MessageWillBePosted", Payload: "x"})
	require.ErrorIs(t, err, ErrFailClosedRejected)

	// Auth hooks never fail closed for local-mode sessions.
	authStore := NewFilterStore(10)
	authStore.RegisterStatic(HookFilterEntry{PluginID: "com.auth.guard", HookName: "SessionWillBeVerified", FailPolicy: FailClosed, IsAuthHook: true})
	authDisp := NewSyncDispatcher(authStore, time.Second, 50*time.Millisecond)
	authDisp.RegisterInvoker("com.auth.guard", KindValidator, func(_ context.Context, _, _ string) (string, string, error) {
		return "", "", errors.New("plugin dead")
	})
	_, err = authDisp.Dispatch(context.Background(), DispatchRequest{HookName: "SessionWillBeVerified", IsLocalModeSession: true})
	require.NoError(t, err, "local-mode session must never fail closed on auth hook")
	_, err = authDisp.Dispatch(context.Background(), DispatchRequest{HookName: "SessionWillBeVerified", IsLocalModeSession: false})
	require.ErrorIs(t, err, ErrFailClosedRejected)

	// Chaos: partitioned Core node times out cross-node revision barrier.
	barrierStore := NewFilterStore(10)
	barrierStore.SetPeers(func(ctx context.Context, _, _ string, _ int64) error {
		<-ctx.Done()
		return ctx.Err()
	})
	bCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = barrierStore.UpdateHookFilter(bCtx, "com.peer.test", "MessageWillBePosted", 0, []string{"c1"}, FailOpen, nil)
	require.ErrorIs(t, err, ErrBarrierTimeout)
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

	require.Equal(t, 1, store.SuspendClosedFiltersLocal("com.plugin.a"))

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

func BenchmarkGC2_SkipPathCostByFilterRows(b *testing.B) {
	for _, rows := range []int{0, 1000, 100000} {
		b.Run(fmt.Sprintf("rows_%d", rows), func(b *testing.B) {
			store := NewFilterStore(rows + 1)
			if rows > 0 {
				ids := make([]string, rows)
				for i := 0; i < rows; i++ {
					ids[i] = fmt.Sprintf("ch-%06d", i)
				}
				_, err := store.UpdateHookFilter(context.Background(), "com.guard.bench", "MessageWillBePosted", 0, ids, FailClosed, nil)
				require.NoError(b, err)
			}
			in := registry.FilterInput{ChannelID: "ch-nonmatching"}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if store.AnyMatch("MessageWillBePosted", in) {
					b.Fatal("unexpected match")
				}
			}
		})
	}
}
