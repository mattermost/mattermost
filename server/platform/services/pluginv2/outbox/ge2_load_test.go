// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

// TestGE2_OutboxFiveSubscribersLoadWALAndRollingRestart measures the four §6.2 GE2
// decision metrics on live Docker PostgreSQL 16 with 5 subscribed v2 plugins and a
// mid-load subscriber rolling restart (verifying 0 lost in-transaction events).
func TestGE2_OutboxFiveSubscribersLoadWALAndRollingRestart(t *testing.T) {
	// Cross-language golden hash lock: Go == TypeScript == Python.
	const goldenWeaveSHA256 = "fc204922f5dcfe530ba300b24ce02977ca0baf3dbf86bf40a838f48a44773614"
	gotSHA := contract.ManifestPermissions{
		PluginID:       "com.mattermost.weave",
		Scopes:         []string{"posts:read", "cache:own", "leases:own"},
		DatabaseTier:   "own_tables",
		IsolationLevel: contract.IsolationIsolated,
	}.PermissionsSHA256()
	require.Equal(t, goldenWeaveSHA256, gotSHA, "Go, TypeScript, and Python golden permissions_sha256 must match")

	db := openTestOutboxDB(t)
	ctx := context.Background()

	// Create a representative Core posts table for baseline WAL comparison.
	_, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS ge2_posts;
		CREATE TABLE ge2_posts (id text PRIMARY KEY, channel_id text NOT NULL, message text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
	`)
	require.NoError(t, err)

	ob := New(db, Config{
		WakeupMode: WakeupPoll,
		MaxBacklog: 100_000,
		MaxAge:     24 * time.Hour,
		MaxRetries: 3,
		LeaseTTL:   5 * time.Second,
	})
	require.NoError(t, ob.EnsureSchema(ctx))

	subscribers := []string{
		"com.mattermost.sub1",
		"com.mattermost.sub2",
		"com.mattermost.sub3",
		"com.mattermost.sub4",
		"com.mattermost.sub5",
	}

	const totalEvents = 500
	totalDeliveries := totalEvents * len(subscribers)

	// Step 1: Measure baseline Core-only CreatePost latency and WAL bytes (subscribers OFF).
	walBeforeBase := currentWALLSN(t, db)
	baseDurs := make([]time.Duration, 0, totalEvents)
	for i := 0; i < totalEvents; i++ {
		t0 := time.Now()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, `INSERT INTO ge2_posts (id, channel_id, message) VALUES ($1, $2, $3)`,
			fmt.Sprintf("base-%d", i), fmt.Sprintf("ch-%d", i%16), "hello world post body for ge2 baseline measurement")
		require.NoError(t, err)
		require.NoError(t, tx.Commit())
		baseDurs = append(baseDurs, time.Since(t0))
	}
	walBaseBytes := walDiffBytes(t, db, walBeforeBase)

	// Step 2: Start 5 concurrent subscriber workers, run sustained CreatePost + Outbox enqueue,
	// and execute a rolling restart of subscriber 1 mid-flight.
	var acked atomic.Int64
	var lagMu sync.Mutex
	ackedIDs := make(map[int64]struct{}, totalDeliveries)
	lags := make([]time.Duration, 0, totalDeliveries)

	workerCtx, stopWorkers := context.WithCancel(ctx)
	var workerWG sync.WaitGroup
	startWorker := func(pluginID, holderID string, wCtx context.Context) {
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			for wCtx.Err() == nil {
				d, claimErr := ob.ClaimNext(wCtx, pluginID, holderID)
				if claimErr != nil || d == nil {
					time.Sleep(time.Millisecond)
					continue
				}
				lag := time.Since(d.CreatedAt)
				if ackErr := ob.Ack(ctx, d.ID); ackErr == nil {
					lagMu.Lock()
					if _, dup := ackedIDs[d.ID]; !dup {
						ackedIDs[d.ID] = struct{}{}
						acked.Add(1)
						lags = append(lags, lag)
					}
					lagMu.Unlock()
				}
			}
		}()
	}

	sub1Ctx, stopSub1Old := context.WithCancel(workerCtx)
	startWorker(subscribers[0], "sub1-old", sub1Ctx)
	for _, s := range subscribers[1:] {
		startWorker(s, s+"-worker", workerCtx)
	}

	walBeforeOutbox := currentWALLSN(t, db)
	outboxStart := time.Now()
	enqDurs := make([]time.Duration, 0, totalEvents)

	for i := 0; i < totalEvents; i++ {
		// Rolling restart of subscriber 1 halfway through steady-state load.
		if i == totalEvents/2 {
			stopSub1Old()
			_, _ = ob.ReleaseHolderLeases(ctx, "sub1-old")
			startWorker(subscribers[0], "sub1-new", workerCtx)
		}

		t0 := time.Now()
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, `INSERT INTO ge2_posts (id, channel_id, message) VALUES ($1, $2, $3)`,
			fmt.Sprintf("ev-%d", i), fmt.Sprintf("ch-%d", i%16), "hello world post body for ge2 outbox measurement")
		require.NoError(t, err)
		n, err := ob.EnqueueTx(ctx, tx, Event{
			ID:          fmt.Sprintf("ev-%d", i),
			EventType:   "post_created",
			OrderingKey: fmt.Sprintf("ch-%d", i%16),
			PayloadJSON: []byte(`{"id":"p","msg":"hello"}`),
			CreatedAt:   time.Now().UTC(),
		}, subscribers)
		require.NoError(t, err)
		require.Equal(t, len(subscribers), n)
		require.NoError(t, tx.Commit())
		enqDurs = append(enqDurs, time.Since(t0))
	}
	enqueueElapsed := time.Since(outboxStart)
	walWithOutboxBytes := walDiffBytes(t, db, walBeforeOutbox)

	// Wait for all 2,500 deliveries (0 lost in-transaction events across rolling restart).
	require.Eventually(t, func() bool {
		return acked.Load() == int64(totalDeliveries)
	}, 20*time.Second, 10*time.Millisecond, "all %d deliveries must complete with 0 lost events", totalDeliveries)

	stopWorkers()
	workerWG.Wait()

	sort.Slice(baseDurs, func(i, j int) bool { return baseDurs[i] < baseDurs[j] })
	sort.Slice(enqDurs, func(i, j int) bool { return enqDurs[i] < enqDurs[j] })
	sort.Slice(lags, func(i, j int) bool { return lags[i] < lags[j] })

	baseP99 := baseDurs[int(float64(len(baseDurs)-1)*0.99)]
	enqP99 := enqDurs[int(float64(len(enqDurs)-1)*0.99)]
	deltaP99 := enqP99 - baseP99
	lagP95 := lags[int(float64(len(lags)-1)*0.95)]
	eventsPerSec := float64(totalEvents) / enqueueElapsed.Seconds()
	deliveriesPerSec := float64(totalDeliveries) / enqueueElapsed.Seconds()
	outboxWALBytes := walWithOutboxBytes - walBaseBytes
	walBytesPerEvent := float64(outboxWALBytes) / float64(totalEvents)

	t.Logf("GE2_METRICS: base_p99=%v enq_p99=%v delta_p99=%v | events_s=%.1f deliveries_s=%.1f | lag_p95=%v | wal_base=%dB wal_with_outbox=%dB wal_per_event=%.0fB | acked=%d/%d",
		baseP99, enqP99, deltaP99, eventsPerSec, deliveriesPerSec, lagP95, walBaseBytes, walWithOutboxBytes, walBytesPerEvent, acked.Load(), totalDeliveries)

	require.LessOrEqual(t, lagP95, 2*time.Second, "GE2 steady-state p95 delivery lag must be <= 2s")
}

func currentWALLSN(t *testing.T, db *sql.DB) string {
	t.Helper()
	var lsn string
	require.NoError(t, db.QueryRow(`SELECT pg_current_wal_lsn()::text`).Scan(&lsn))
	return lsn
}

func walDiffBytes(t *testing.T, db *sql.DB, startLSN string) int64 {
	t.Helper()
	var diff int64
	require.NoError(t, db.QueryRow(`SELECT pg_wal_lsn_diff(pg_current_wal_lsn(), $1::pg_lsn)::bigint`, startLSN).Scan(&diff))
	return diff
}
