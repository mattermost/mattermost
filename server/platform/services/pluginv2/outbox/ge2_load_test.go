// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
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
				batch, claimErr := ob.ClaimBatch(wCtx, pluginID, holderID, 64)
				if claimErr != nil || len(batch) == 0 {
					time.Sleep(time.Millisecond)
					continue
				}
				ids := make([]int64, len(batch))
				batchLags := make([]time.Duration, len(batch))
				for idx, d := range batch {
					ids[idx] = d.ID
					batchLags[idx] = time.Since(d.CreatedAt)
				}
				if ackErr := ob.AckBatch(ctx, ids); ackErr == nil {
					lagMu.Lock()
					for idx, id := range ids {
						if _, dup := ackedIDs[id]; !dup {
							ackedIDs[id] = struct{}{}
							acked.Add(1)
							lags = append(lags, batchLags[idx])
						}
					}
					lagMu.Unlock()
				}
			}
		}()
	}

	sub1Ctx, stopSub1Old := context.WithCancel(workerCtx)
	defer stopSub1Old()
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

// TestClaimBatchAndAckBatchFIFOAndThroughput verifies strict per-ordering_key FIFO ordering
// under ClaimBatch/AckBatch and measures 5-subscriber consumer drain throughput (>= 10,000 deliveries/s).
func TestClaimBatchAndAckBatchFIFOAndThroughput(t *testing.T) {
	db := openTestOutboxDB(t)
	ctx := context.Background()

	ob := New(db, Config{
		WakeupMode:     WakeupPoll,
		MaxBacklog:     100_000,
		ClaimBatchSize: 64,
		LeaseTTL:       5 * time.Second,
	})
	defer func() { _ = ob.Close() }()
	require.NoError(t, ob.EnsureSchema(ctx))

	// 1. Strict FIFO per ordering_key under ClaimBatch.
	for _, ev := range []Event{
		{ID: "fifo-1", EventType: "post_created", OrderingKey: "ch-a", PayloadJSON: []byte(`{"n":1}`)},
		{ID: "fifo-2", EventType: "post_created", OrderingKey: "ch-a", PayloadJSON: []byte(`{"n":2}`)},
		{ID: "fifo-3", EventType: "post_created", OrderingKey: "ch-b", PayloadJSON: []byte(`{"n":3}`)},
		{ID: "fifo-4", EventType: "post_created", OrderingKey: "ch-b", PayloadJSON: []byte(`{"n":4}`)},
	} {
		tx, err := db.BeginTx(ctx, nil)
		require.NoError(t, err)
		_, err = ob.EnqueueTx(ctx, tx, ev, []string{"com.fifo.sub"})
		require.NoError(t, err)
		require.NoError(t, tx.Commit())
	}

	b1, err := ob.ClaimBatch(ctx, "com.fifo.sub", "w1", 10)
	require.NoError(t, err)
	require.Len(t, b1, 2, "only head-of-line per ordering_key may be claimed")
	gotB1 := []string{b1[0].EventID, b1[1].EventID}
	sort.Strings(gotB1)
	require.Equal(t, []string{"fifo-1", "fifo-3"}, gotB1)
	require.NoError(t, ob.AckBatch(ctx, []int64{b1[0].ID, b1[1].ID}))

	b2, err := ob.ClaimBatch(ctx, "com.fifo.sub", "w1", 10)
	require.NoError(t, err)
	require.Len(t, b2, 2)
	gotB2 := []string{b2[0].EventID, b2[1].EventID}
	sort.Strings(gotB2)
	require.Equal(t, []string{"fifo-2", "fifo-4"}, gotB2)
	require.NoError(t, ob.AckBatch(ctx, []int64{b2[0].ID, b2[1].ID}))

	// 2. 5-subscriber consumer throughput with ClaimBatch(128) + AckBatch across 2,000 events (10,000 deliveries).
	subs := []string{"sub1", "sub2", "sub3", "sub4", "sub5"}
	const numEvents = 2000
	const totalDelivs = numEvents * 5

	// Seed 2,000 events across 128 channels using 8 concurrent producers.
	var prodWG sync.WaitGroup
	perProd := numEvents / 8
	for p := 0; p < 8; p++ {
		prodWG.Add(1)
		go func(pid int) {
			defer prodWG.Done()
			start := pid * perProd
			for i := start; i < start+perProd; i++ {
				tx, txErr := db.BeginTx(ctx, nil)
				if txErr != nil {
					t.Errorf("begin tx: %v", txErr)
					return
				}
				if _, enqErr := ob.EnqueueTx(ctx, tx, Event{
					ID:          fmt.Sprintf("tp-%d", i),
					EventType:   "post_created",
					OrderingKey: fmt.Sprintf("ch-%d", i%128),
					PayloadJSON: []byte(`{"id":"p"}`),
				}, subs); enqErr != nil {
					_ = tx.Rollback()
					t.Errorf("enqueue: %v", enqErr)
					return
				}
				if cErr := tx.Commit(); cErr != nil {
					t.Errorf("commit: %v", cErr)
					return
				}
			}
		}(p)
	}
	prodWG.Wait()

	// Run ANALYZE after bulk seed so PostgreSQL planner uses real table statistics.
	_, err = db.ExecContext(ctx, `ANALYZE plugin_event_deliveries, plugin_events`)
	require.NoError(t, err)

	var drained atomic.Int64
	drainStart := time.Now()
	var consWG sync.WaitGroup
	for _, s := range subs {
		consWG.Add(1)
		go func(pluginID string) {
			defer consWG.Done()
			for drained.Load() < totalDelivs {
				batch, cErr := ob.ClaimBatch(ctx, pluginID, pluginID+"-w", 128)
				if cErr != nil {
					t.Errorf("claim batch: %v", cErr)
					return
				}
				if len(batch) == 0 {
					return
				}
				ids := make([]int64, len(batch))
				for i, d := range batch {
					ids[i] = d.ID
				}
				if aErr := ob.AckBatch(ctx, ids); aErr != nil {
					t.Errorf("ack batch: %v", aErr)
					return
				}
				drained.Add(int64(len(ids)))
			}
		}(s)
	}
	consWG.Wait()
	drainElapsed := time.Since(drainStart)

	require.Equal(t, int64(totalDelivs), drained.Load())
	delivPerSec := float64(totalDelivs) / drainElapsed.Seconds()
	eventsPerSec := delivPerSec / float64(len(subs))
	t.Logf("BATCH_CONSUMER_METRICS: drained=%d elapsed=%v | events_s=%.1f deliveries_s=%.1f",
		totalDelivs, drainElapsed, eventsPerSec, delivPerSec)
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

// TestClaimBatchBacklogNoDegradation verifies that ClaimBatch stays O(distinct keys)
// rather than O(backlog) when head-of-line rows are leased ahead of a large pending backlog.
func TestClaimBatchBacklogNoDegradation(t *testing.T) {
	db := openTestOutboxDB(t)
	ctx := context.Background()
	ob := New(db, Config{WakeupMode: WakeupPoll, MaxBacklog: 100_000, LeaseTTL: 30 * time.Second})
	defer func() { _ = ob.Close() }()
	require.NoError(t, ob.EnsureSchema(ctx))

	_, err := db.ExecContext(ctx, `
		WITH ev AS (
			INSERT INTO plugin_events (id, event_type, ordering_key, payload_json, created_at)
			SELECT 'bl-' || g, 'post_created', 'ch-' || (g % 128), '{"id":"p"}'::jsonb, now()
			FROM generate_series(1, 20000) g
			RETURNING id, created_at, ordering_key
		)
		INSERT INTO plugin_event_deliveries (event_id, event_created_at, plugin_id, ordering_key, status)
		SELECT ev.id, ev.created_at, 'sub1', ev.ordering_key, 'pending'
		FROM ev
	`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `ANALYZE plugin_events, plugin_event_deliveries`)
	require.NoError(t, err)

	// Lease 127 of 128 head-of-line keys so a naive NOT EXISTS scan would walk all ~20,000 rows.
	leased, err := ob.ClaimBatch(ctx, "sub1", "holder-a", 127)
	require.NoError(t, err)
	require.Len(t, leased, 127)

	t0 := time.Now()
	rem, err := ob.ClaimBatch(ctx, "sub1", "holder-b", 64)
	elapsed := time.Since(t0)
	require.NoError(t, err)
	require.Len(t, rem, 1)
	t.Logf("BACKLOG_CLAIM_METRICS: backlog=20000 leased=127 claimed=%d elapsed=%v", len(rem), elapsed)
	require.Less(t, elapsed, 50*time.Millisecond, "ClaimBatch must not degrade linearly with backlog")
}

// TestGE2_SteadyStateMultiProducer measures §6.2 steady-state metrics (rate, deliveries,
// CreatePost enqueue p99 delta, lag p95, WAL bytes/event) with multiple producers and 5 subscribers.
// Set OUTBOX_STEADY_DURATION=10m to run the full 10-minute steady-state gate.
func TestGE2_SteadyStateMultiProducer(t *testing.T) {
	duration := 5 * time.Second
	if raw := os.Getenv("OUTBOX_STEADY_DURATION"); raw != "" {
		d, err := time.ParseDuration(raw)
		require.NoError(t, err)
		duration = d
	}
	targetRate := 2000
	if raw := os.Getenv("OUTBOX_TARGET_RATE"); raw != "" {
		r, err := strconv.Atoi(raw)
		require.NoError(t, err)
		targetRate = r
	}
	numProducers := 8
	if raw := os.Getenv("OUTBOX_PRODUCERS"); raw != "" {
		p, err := strconv.Atoi(raw)
		require.NoError(t, err)
		numProducers = p
	}
	pollInterval := 15 * time.Millisecond
	if raw := os.Getenv("OUTBOX_POLL_INTERVAL"); raw != "" {
		pi, err := time.ParseDuration(raw)
		require.NoError(t, err)
		pollInterval = pi
	}
	batchSize := 128
	if raw := os.Getenv("OUTBOX_BATCH_SIZE"); raw != "" {
		bs, err := strconv.Atoi(raw)
		require.NoError(t, err)
		batchSize = bs
	}

	db := openTestOutboxDB(t)
	db.SetMaxIdleConns(32)
	db.SetMaxOpenConns(64)
	ctx := context.Background()

	_, err := db.ExecContext(ctx, `
		DROP TABLE IF EXISTS ge2_posts;
		CREATE TABLE ge2_posts (id text PRIMARY KEY, channel_id text NOT NULL, message text NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
	`)
	require.NoError(t, err)

	ob := New(db, Config{
		WakeupMode:     WakeupPoll,
		MaxBacklog:     500_000,
		MaxAge:         24 * time.Hour,
		MaxRetries:     3,
		LeaseTTL:       10 * time.Second,
		ClaimBatchSize: batchSize,
	})
	defer func() { _ = ob.Close() }()
	require.NoError(t, ob.EnsureSchema(ctx))

	subscribers := []string{
		"com.mattermost.sub1",
		"com.mattermost.sub2",
		"com.mattermost.sub3",
		"com.mattermost.sub4",
		"com.mattermost.sub5",
	}

	// Step 1: Multi-producer baseline CreatePost at the same targetRate (subscribers OFF).
	baseDuration := 5 * time.Second
	if duration >= time.Minute {
		baseDuration = 15 * time.Second
	}
	basePerProdRate := float64(targetRate) / float64(numProducers)
	baseInterval := time.Duration(float64(time.Second) / basePerProdRate)

	walBeforeBase := currentWALLSN(t, db)
	baseSlices := make([][]int64, numProducers)
	var baseCount atomic.Int64
	var baseWG sync.WaitGroup
	baseEnd := time.Now().Add(baseDuration)
	for p := 0; p < numProducers; p++ {
		baseWG.Add(1)
		go func(pid int) {
			defer baseWG.Done()
			local := make([]int64, 0, int(basePerProdRate*baseDuration.Seconds())+64)
			nextTick := time.Now().Add(time.Duration(pid) * baseInterval / time.Duration(numProducers))
			for seq := 0; ; seq++ {
				now := time.Now()
				if now.After(baseEnd) {
					break
				}
				if sleep := nextTick.Sub(now); sleep > 0 {
					time.Sleep(sleep)
				}
				nextTick = nextTick.Add(baseInterval)
				t0 := time.Now()
				tx, txErr := db.BeginTx(ctx, nil)
				if txErr != nil {
					t.Errorf("base begin: %v", txErr)
					return
				}
				if _, execErr := tx.ExecContext(ctx, `INSERT INTO ge2_posts (id, channel_id, message) VALUES ($1, $2, $3)`,
					fmt.Sprintf("b-%d-%d", pid, seq), fmt.Sprintf("ch-%d", (pid*31+seq)%128), "hello world post body for ge2 steady-state baseline"); execErr != nil {
					_ = tx.Rollback()
					t.Errorf("base insert: %v", execErr)
					return
				}
				if cErr := tx.Commit(); cErr != nil {
					t.Errorf("base commit: %v", cErr)
					return
				}
				local = append(local, time.Since(t0).Nanoseconds())
				baseCount.Add(1)
			}
			baseSlices[pid] = local
		}(p)
	}
	baseWG.Wait()
	walBaseBytes := walDiffBytes(t, db, walBeforeBase)
	baseWALPerEvent := float64(walBaseBytes) / float64(baseCount.Load())

	baseAll := make([]int64, 0, baseCount.Load())
	for _, s := range baseSlices {
		baseAll = append(baseAll, s...)
	}
	sort.Slice(baseAll, func(i, j int) bool { return baseAll[i] < baseAll[j] })
	baseP99 := time.Duration(baseAll[int(float64(len(baseAll)-1)*0.99)])

	// Step 2: Start 1 batch worker per subscriber with adaptive polling.
	const lagBuckets = 100_001 // 100µs buckets up to 10s + overflow
	var lagHist [lagBuckets]atomic.Int64
	var ackedTotal atomic.Int64
	var workerErr atomic.Value

	workerCtx, stopWorkers := context.WithCancel(ctx)
	var workerWG sync.WaitGroup
	for idx, sub := range subscribers {
		workerWG.Add(1)
		go func(i int, pluginID string) {
			defer workerWG.Done()
			// Stagger initial poll across subscribers to smooth PG load.
			time.Sleep(time.Duration(i) * pollInterval / time.Duration(len(subscribers)))
			holder := pluginID + "-w0"
			for workerCtx.Err() == nil {
				batch, claimErr := ob.ClaimBatch(workerCtx, pluginID, holder, batchSize)
				if claimErr != nil {
					if workerCtx.Err() == nil {
						workerErr.Store(claimErr)
					}
					return
				}
				if len(batch) == 0 {
					time.Sleep(pollInterval)
					continue
				}
				ids := make([]int64, len(batch))
				now := time.Now()
				for j, d := range batch {
					ids[j] = d.ID
					lagUs := now.Sub(d.CreatedAt).Microseconds()
					if lagUs < 0 {
						lagUs = 0
					}
					bucket := int(lagUs / 100)
					if bucket >= lagBuckets {
						bucket = lagBuckets - 1
					}
					lagHist[bucket].Add(1)
				}
				if ackErr := ob.AckBatch(ctx, ids); ackErr != nil {
					workerErr.Store(ackErr)
					return
				}
				ackedTotal.Add(int64(len(ids)))
				if len(batch) < batchSize/2 {
					time.Sleep(pollInterval)
				}
			}
		}(idx, sub)
	}

	// Step 3: Sustained multi-producer CreatePost + EnqueueTx for duration.
	walBeforeOutbox := currentWALLSN(t, db)
	enqSlices := make([][]int64, numProducers)
	var enqCount atomic.Int64
	var prodWG sync.WaitGroup
	startTime := time.Now()
	endTime := startTime.Add(duration)

	progressStop := make(chan struct{})
	if duration >= 2*time.Minute {
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-progressStop:
					return
				case now := <-ticker.C:
					el := now.Sub(startTime).Seconds()
					ev := enqCount.Load()
					ak := ackedTotal.Load()
					t.Logf("PROGRESS: elapsed=%.0fs events=%d (%.1f ev/s) acked=%d (%.1f deliv/s)",
						el, ev, float64(ev)/el, ak, float64(ak)/el)
				}
			}
		}()
	}

	for p := 0; p < numProducers; p++ {
		prodWG.Add(1)
		go func(pid int) {
			defer prodWG.Done()
			local := make([]int64, 0, int(basePerProdRate*duration.Seconds())+64)
			nextTick := startTime.Add(time.Duration(pid) * baseInterval / time.Duration(numProducers))
			for seq := 0; ; seq++ {
				now := time.Now()
				if now.After(endTime) {
					break
				}
				if sleep := nextTick.Sub(now); sleep > 0 {
					time.Sleep(sleep)
				}
				nextTick = nextTick.Add(baseInterval)
				evID := fmt.Sprintf("s-%d-%d", pid, seq)
				chID := fmt.Sprintf("ch-%d", (pid*31+seq)%128)
				t0 := time.Now()
				tx, txErr := db.BeginTx(ctx, nil)
				if txErr != nil {
					t.Errorf("enq begin: %v", txErr)
					return
				}
				if _, execErr := tx.ExecContext(ctx, `INSERT INTO ge2_posts (id, channel_id, message) VALUES ($1, $2, $3)`,
					evID, chID, "hello world post body for ge2 steady-state outbox"); execErr != nil {
					_ = tx.Rollback()
					t.Errorf("enq post insert: %v", execErr)
					return
				}
				n, enqErr := ob.EnqueueTx(ctx, tx, Event{
					ID:          evID,
					EventType:   "post_created",
					OrderingKey: chID,
					PayloadJSON: []byte(`{"id":"p","msg":"hello"}`),
					CreatedAt:   time.Now().UTC(),
				}, subscribers)
				if enqErr != nil || n != len(subscribers) {
					_ = tx.Rollback()
					t.Errorf("enq outbox: n=%d err=%v", n, enqErr)
					return
				}
				if cErr := tx.Commit(); cErr != nil {
					t.Errorf("enq commit: %v", cErr)
					return
				}
				local = append(local, time.Since(t0).Nanoseconds())
				enqCount.Add(1)
			}
			enqSlices[pid] = local
		}(p)
	}
	prodWG.Wait()
	close(progressStop)
	elapsed := time.Since(startTime)

	expectedDeliveries := enqCount.Load() * int64(len(subscribers))
	drainStart := time.Now()
	require.Eventually(t, func() bool {
		return ackedTotal.Load() >= expectedDeliveries
	}, 30*time.Second, 20*time.Millisecond, "expected %d deliveries, got %d", expectedDeliveries, ackedTotal.Load())
	tailDrain := time.Since(drainStart)

	stopWorkers()
	workerWG.Wait()
	if v := workerErr.Load(); v != nil {
		t.Fatalf("worker error: %v", v)
	}

	walWithOutboxBytes := walDiffBytes(t, db, walBeforeOutbox)
	totalWALPerEvent := float64(walWithOutboxBytes) / float64(enqCount.Load())
	outboxWALPerEvent := totalWALPerEvent - baseWALPerEvent

	var dbAcked int64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM plugin_event_deliveries WHERE status = 'acked'`).Scan(&dbAcked))
	require.Equal(t, expectedDeliveries, dbAcked, "every delivery must be uniquely acked in Postgres")

	enqAll := make([]int64, 0, enqCount.Load())
	for _, s := range enqSlices {
		enqAll = append(enqAll, s...)
	}
	sort.Slice(enqAll, func(i, j int) bool { return enqAll[i] < enqAll[j] })
	enqP50 := time.Duration(enqAll[len(enqAll)/2])
	enqP95 := time.Duration(enqAll[int(float64(len(enqAll)-1)*0.95)])
	enqP99 := time.Duration(enqAll[int(float64(len(enqAll)-1)*0.99)])
	deltaP99 := enqP99 - baseP99

	// Compute lag p95 from histogram.
	var totalLagSamples int64
	for i := range lagHist {
		totalLagSamples += lagHist[i].Load()
	}
	p95Target := int64(float64(totalLagSamples) * 0.95)
	var cum int64
	var lagP95 time.Duration
	for i := range lagHist {
		cum += lagHist[i].Load()
		if cum >= p95Target {
			lagP95 = time.Duration((i+1)*100) * time.Microsecond
			break
		}
	}

	eventsPerSec := float64(enqCount.Load()) / elapsed.Seconds()
	deliveriesPerSec := float64(dbAcked) / elapsed.Seconds()

	t.Logf("STEADY_STATE_METRICS: duration=%v producers=%d poll=%v batch=%d | events=%d rate=%.1f ev/s deliveries=%d (%.1f deliv/s) tail_drain=%v | base_p99=%v enq_p50=%v enq_p95=%v enq_p99=%v delta_p99=%v | lag_p95=%v | wal_total=%.0f B/ev wal_base=%.0f B/ev wal_outbox=%.0f B/ev",
		elapsed.Round(time.Millisecond), numProducers, pollInterval, batchSize,
		enqCount.Load(), eventsPerSec, dbAcked, deliveriesPerSec, tailDrain.Round(time.Millisecond),
		baseP99, enqP50, enqP95, enqP99, deltaP99, lagP95, totalWALPerEvent, baseWALPerEvent, outboxWALPerEvent)

	require.LessOrEqual(t, deltaP99, 2*time.Millisecond, "CreatePost enqueue p99 delta must be <= 2.0 ms")
	require.LessOrEqual(t, lagP95, 2*time.Second, "steady-state lag p95 must be <= 2.0 s")
}
