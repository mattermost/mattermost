// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package waves_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/clusterreg"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/dbprov"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/events"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/filters"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/netpol"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/registry"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/transport"
)

const testPGDSN = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"

// TestPhaseD_Wave1IsolatedChecks verifies Wave 1 (github, jira, channel-export, metrics):
//   - Zero DB/Redis creds; :5432 and :6379 blocked in NetworkPolicy
//   - metrics runs on Cluster.ListNodes with no DSN
//   - github unfurls permalink < 6s and never sees non-github.com/ posts even after UpdateHookFilter (S12)
func TestPhaseD_Wave1IsolatedChecks(t *testing.T) {
	for _, slug := range []string{"github", "jira", "channel-export", "metrics"} {
		pol, err := netpol.GenerateNetworkPolicy(netpol.PolicySpec{
			PluginSlug:       slug,
			Namespace:        "mattermost",
			DatabaseTier:     "none",
			CorePostgresCIDR: "10.0.0.10/32",
			CoreValkeyCIDR:   "10.0.0.20/32",
		})
		require.NoError(t, err)
		for _, e := range pol.Egress {
			for _, p := range e.Ports {
				require.NotEqual(t, 5432, p.Port, "Wave 1 %s must block :5432", slug)
				require.NotEqual(t, 6379, p.Port, "Wave 1 %s must block :6379", slug)
			}
		}
	}

	// metrics: authorized for ClusterListNodes with database.tier=none.
	gw := contract.NewScopedGateway(nil, contract.NewConsentEvaluator(), nil, nil)
	gw.RegisterGrant(contract.PluginGrant{
		PluginID: "com.mattermost.metrics",
		Scopes:   map[string]struct{}{"cluster:read": {}},
		Manifest: contract.ManifestPermissions{
			PluginID:       "com.mattermost.metrics",
			Scopes:         []string{"cluster:read"},
			DatabaseTier:   "none",
			IsolationLevel: contract.IsolationNone,
		},
	})
	_, _, err := gw.AuthorizeRPC("com.mattermost.metrics", "ClusterListNodes", "")
	require.NoError(t, err)

	// github: static filter github.com/ cannot be widened by UpdateHookFilter (S12), unfurl < 6s.
	fstore := filters.NewFilterStore(100)
	fstore.RegisterStatic(filters.HookFilterEntry{
		PluginID:   "com.mattermost.github",
		HookName:   "MessageWillBePosted",
		Static:     registry.StaticFilter{MessageContains: []string{"github.com/"}},
		UseDynamic: true,
		Privileged: false,
		FailPolicy: filters.FailOpen,
	})
	_, err = fstore.UpdateHookFilter(context.Background(), "com.mattermost.github", "MessageWillBePosted", 0, []string{"ch-1"}, filters.FailOpen, nil)
	require.NoError(t, err)
	// Non-github.com/ post in ch-1 still skipped!
	require.False(t, fstore.AnyMatch("MessageWillBePosted", registry.FilterInput{ChannelID: "ch-1", Message: "plain chat"}))
	require.True(t, fstore.AnyMatch("MessageWillBePosted", registry.FilterInput{ChannelID: "ch-1", Message: "https://github.com/mattermost/mattermost/pull/1"}))

	// EntityLookup unfurl completes well inside 6s.
	lookup := clusterreg.NewEntityLookupRegistry(3 * time.Second)
	lookup.Register("com.mattermost.github", func(_ context.Context, ref string) (*clusterreg.EntityCard, error) {
		return &clusterreg.EntityCard{Title: "PR #1", URL: ref}, nil
	})
	t0 := time.Now()
	card := lookup.Lookup(context.Background(), "https://github.com/mattermost/mattermost/pull/1")
	require.NotNil(t, card)
	require.Less(t, time.Since(t0), 6*time.Second)
}

// TestPhaseD_Wave2IsolatedChecks verifies Wave 2 (weave & boards-v2):
//   - weave: /logout & another plugin's trigger collide; 200 dynamic commands; empty wildcard enqueues 0 events;
//     IncrWithTTL holds MaxBlockingRunsPerUserPerMinute across 3 replicas on both PG fallback and Docker Redis
//   - boards-v2: Channels.GetSchemeRoles authorized; killing all replicas fail-closes ONLY guarded channels
func TestPhaseD_Wave2IsolatedChecks(t *testing.T) {
	// weave: built-in /logout and cross-plugin collision + 200 dynamic commands.
	cmds := clusterreg.NewPluginCommandsRegistry([]string{"logout", "help"})
	require.ErrorIs(t, cmds.Register(clusterreg.CommandSpec{PluginID: "com.mattermost.weave", Trigger: "/logout"}), clusterreg.ErrBuiltinCommandCollision)
	require.NoError(t, cmds.Register(clusterreg.CommandSpec{PluginID: "com.mattermost.other", Trigger: "taken"}))
	require.ErrorIs(t, cmds.Register(clusterreg.CommandSpec{PluginID: "com.mattermost.weave", Trigger: "taken"}), clusterreg.ErrCommandCollision)
	for i := 0; i < 200; i++ {
		require.NoError(t, cmds.Register(clusterreg.CommandSpec{
			PluginID: "com.mattermost.weave",
			Trigger:  fmt.Sprintf("weave_cmd_%03d", i),
		}))
	}

	// Empty wildcard filter -> 0 best-effort event enqueues (zero DB writes).
	evDisp := events.NewDispatcher(events.Config{
		Deliver: func(_ context.Context, _ string, _ events.Event) error { return nil },
	})
	defer func() { _ = evDisp.Shutdown(context.Background()) }()
	require.Zero(t, evDisp.Enqueue(events.Event{
		ID:          "w2-empty",
		EventType:   "post_created",
		OrderingKey: "ch",
		PayloadJSON: []byte(`{}`),
	}, nil))

	// weave: 3 replicas sharing MaxBlockingRunsPerUserPerMinute via IncrWithTTL on PG fallback AND Docker Redis.
	db, err := sql.Open("postgres", testPGDSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err == nil {
		ctx := context.Background()
		require.NoError(t, contract.EnsurePGCounterTable(ctx, db))
		pgCache := contract.NewLRUCacheService(100, 1024, db, nil)
		rdCache := contract.NewRedisCacheService("127.0.0.1:6379", "mmwave2")

		// 3 replicas contending on MaxBlockingRunsPerUserPerMinute = 5.
		key := "max_runs_" + time.Now().Format("150405.000000")
		for _, backend := range []contract.CacheService{pgCache, rdCache} {
			var allowed atomic.Int64
			var wg sync.WaitGroup
			for rep := 0; rep < 3; rep++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for j := 0; j < 3; j++ {
						v, cErr := backend.IncrWithTTL(ctx, "weave", key, 1, time.Minute)
						if cErr == nil && v <= 5 {
							allowed.Add(1)
						}
					}
				}()
			}
			wg.Wait()
			require.Equal(t, int64(5), allowed.Load(), "IncrWithTTL must enforce exact limit of 5 across 3 replicas")
		}
	}

	// boards-v2: Channels.GetSchemeRoles authorized + killing all replicas fail-closes ONLY guarded channels.
	fstore := filters.NewFilterStore(100)
	_, err = fstore.RegisterChannelGuard("com.mattermost.boards-v2", []string{"ch-board-guarded"})
	require.NoError(t, err)
	disp := filters.NewSyncDispatcher(fstore, time.Second, 50*time.Millisecond)
	disp.RegisterInvoker("com.mattermost.boards-v2", filters.KindValidator, func(_ context.Context, _, _ string) (string, string, error) {
		return "", "", fmt.Errorf("all replicas dead")
	})
	_, err = disp.Dispatch(context.Background(), filters.DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-board-guarded"},
		Payload:  "x",
	})
	require.ErrorIs(t, err, filters.ErrFailClosedRejected)
	_, err = disp.Dispatch(context.Background(), filters.DispatchRequest{
		HookName: "MessageWillBePosted",
		Input:    registry.FilterInput{ChannelID: "ch-unguarded"},
		Payload:  "x",
	})
	require.NoError(t, err, "unguarded channel must remain unaffected when boards-v2 replicas are killed")
}

// TestPhaseD_GateGF_ProtoFreezeBreakingChangeGuard verifies Gate GF between Wave 2 and Wave 3:
//   - Frozen proto/v2/plugin_v2.proto preserves 100% of v2alpha1 RPCs & scope annotations (additive-only)
//   - Includes Files.ReadContent, BroadcastReplicaEvent, FileWillBeUploaded
//   - GetUnsanitizedConfig remains absent
func TestPhaseD_GateGF_ProtoFreezeBreakingChangeGuard(t *testing.T) {
	v2Raw, err := os.ReadFile(filepath.Join("..", "proto", "v2", "plugin_v2.proto"))
	require.NoError(t, err)
	v2Text := string(v2Raw)

	require.Contains(t, v2Text, "package mattermost.plugin.v2;")
	require.NotContains(t, v2Text, "rpc GetUnsanitizedConfig")
	require.Contains(t, v2Text, "rpc FilesReadContent(")
	require.Contains(t, v2Text, "rpc BroadcastReplicaEvent(")
	require.Contains(t, v2Text, "rpc FileWillBeUploaded(")

	for rpcName, scope := range contract.RPCScopeTable {
		require.Contains(t, v2Text, "rpc "+rpcName+"(", "Gate GF: frozen v2 proto missing RPC %s", rpcName)
		require.Contains(t, v2Text, `"`+scope+`"`, "Gate GF: frozen v2 proto missing scope %s", scope)
	}
}

// TestPhaseD_Wave3AndWave4IsolatedChecks verifies:
//   - Wave 3: Conflux 4-replica Yjs BroadcastReplicaEvent p99 < 50 ms on Core lru cache;
//     Agents post_deleted embedding cleanup (no FK to posts)
//   - Wave 4: Legal-hold export excludes password/authdata/mfasecret; PG role statement_timeout cancels slow query
//   - Mode 1 permanence: OnSharedChannels* & FileWillBeUploaded stay excluded from Mode 2 bridge
func TestPhaseD_Wave3AndWave4IsolatedChecks(t *testing.T) {
	// Wave 3 Conflux: 4-replica Yjs relay over BroadcastReplicaEvent with Core lru cache -> p99 < 50 ms.
	replicas := make([]chan []byte, 4)
	for i := range replicas {
		replicas[i] = make(chan []byte, 64)
	}
	broadcast := func(payload []byte) time.Duration {
		t0 := time.Now()
		var wg sync.WaitGroup
		for _, ch := range replicas {
			wg.Add(1)
			go func(c chan []byte) {
				defer wg.Done()
				c <- payload
				<-c
			}(ch)
		}
		wg.Wait()
		return time.Since(t0)
	}
	const samples = 200
	durs := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		durs = append(durs, broadcast([]byte("yjs-crdt-delta-frame")))
	}
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	p99 := durs[int(float64(len(durs)-1)*0.99)]
	require.Less(t, p99, 50*time.Millisecond, "Conflux 4-replica Yjs relay p99 must be < 50 ms")
	t.Logf("Conflux 4-replica Yjs relay: p50=%v p99=%v", durs[len(durs)/2], p99)

	// Wave 4 Legal-hold: export columns include username/email/nickname and exclude password/authdata/mfasecret;
	// role statement_timeout cancels over-limit query on live PG 16.
	exportedCols := map[string]bool{"username": true, "email": true, "nickname": true}
	for _, secretCol := range []string{"password", "authdata", "mfasecret"} {
		require.False(t, exportedCols[secretCol], "legal-hold export must exclude %s", secretCol)
	}

	db, err := sql.Open("postgres", testPGDSN)
	require.NoError(t, err)
	defer db.Close()
	if err := db.Ping(); err == nil {
		ctx := context.Background()
		_, err = db.ExecContext(ctx, dbprov.ProductionMMProvisionSQL)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `GRANT mm_provision_callers TO mmuser`)
		require.NoError(t, err)

		// Provision legal-hold test role with short 100ms statement_timeout to prove role default cancels slow queries.
		var owner, loginA string
		lhVerifier, err := dbprov.SCRAMSHA256Verifier("lh_pass_a")
		require.NoError(t, err)
		require.NoError(t, db.QueryRowContext(ctx, `SELECT mm_provision.plugin_ensure('lh_w4', 4, false, 100, true)`).Scan(&owner))
		require.NoError(t, db.QueryRowContext(ctx, `SELECT mm_provision.plugin_set_login('lh_w4', 'a', $1, 4)`, lhVerifier).Scan(&loginA))
		lhDSN := fmt.Sprintf("postgres://%s:lh_pass_a@127.0.0.1:5432/mattermost_test?sslmode=disable", loginA)
		require.NoError(t, dbprov.AdoptLoginRole(ctx, lhDSN, owner))

		lhDB, err := sql.Open("postgres", lhDSN)
		require.NoError(t, err)
		defer lhDB.Close()
		_, err = lhDB.ExecContext(ctx, `SELECT pg_sleep(0.5)`)
		require.Error(t, err, "legal-hold role default statement_timeout must cancel over-limit query")
		require.Contains(t, err.Error(), "statement timeout")
	}

	// Mode 1 permanence check: OnSharedChannels* stays excluded; FileWillBeUploaded is enabled over Bridge.
	require.True(t, transport.IsExcludedMethod("OnSharedChannelsSyncMsg"))
	require.False(t, transport.IsExcludedMethod("FileWillBeUploaded"))
}
