// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package outbox

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const testPGDSN = "postgres://mmuser:mostest_password@127.0.0.1:5432/mattermost_test?sslmode=disable"

func openTestOutboxDB(t testing.TB) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", testPGDSN)
	require.NoError(t, err)
	db.SetMaxIdleConns(16)
	db.SetMaxOpenConns(32)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Skipf("local Docker PG 16 not reachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// Clean tables for deterministic isolated runs.
	_, err = db.Exec(`DROP TABLE IF EXISTS plugin_events_dlq, plugin_event_deliveries, plugin_events CASCADE`)
	require.NoError(t, err)
	return db
}

func TestGC3_OutboxE2EAllExitCriteria(t *testing.T) {
	db := openTestOutboxDB(t)
	ctx := context.Background()

	ob := New(db, Config{
		WakeupMode:   WakeupListen,
		MaxBacklog:   5,
		MaxAge:       24 * time.Hour,
		MaxRetries:   3,
		RetryBackoff: 5 * time.Millisecond,
		LeaseTTL:     5 * time.Second,
	})
	require.NoError(t, ob.EnsureSchema(ctx))

	// (8) Verify payload-free NOTIFY (payload length == 0) via pq.Listener.
	listener := pq.NewListener(testPGDSN, 50*time.Millisecond, time.Second, nil)
	defer func() { _ = listener.Close() }()
	require.NoError(t, listener.Listen(NotifyChannel))

	// (1) Frozen per-event table check (S7).
	require.Equal(t, GuaranteeTransactional, EventGuaranteeTable["post_created"])
	require.Equal(t, GuaranteeTransactional, EventGuaranteeTable["post_deleted"])
	require.Equal(t, GuaranteePostCommitBestEffort, EventGuaranteeTable["user_has_logged_in"])

	// (9) Zero subscribers -> zero delivery rows.
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	n, err := ob.EnqueueTx(ctx, tx, Event{ID: "ev-nosub", EventType: "post_created", OrderingKey: "ch0", PayloadJSON: []byte(`{"ok":true}`)}, nil)
	require.NoError(t, err)
	require.Zero(t, n)
	require.NoError(t, tx.Commit())

	// (5) Missing time partition lands in DEFAULT partition and CreatePost/Enqueue succeeds.
	tx, err = db.BeginTx(ctx, nil)
	require.NoError(t, err)
	n, err = ob.EnqueueTx(ctx, tx, Event{
		ID:          "ev-default",
		EventType:   "post_created",
		OrderingKey: "ch-def",
		PayloadJSON: []byte(`{"msg":"default-part"}`),
		CreatedAt:   time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
	}, []string{"com.plug.a"})
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.NoError(t, tx.Commit())

	select {
	case notif := <-listener.Notify:
		require.NotNil(t, notif)
		require.Empty(t, notif.Extra, "NOTIFY payload length must be 0 (GC3 #8)")
	case <-time.After(2 * time.Second):
		t.Fatal("expected NOTIFY wakeup")
	}

	// Ack default event so ordering/partition tests stay isolated.
	defDel, err := ob.ClaimNext(ctx, "com.plug.a", "worker-1")
	require.NoError(t, err)
	require.NotNil(t, defDel)
	require.NoError(t, ob.Ack(ctx, defDel.ID))

	// (2) Ordering holds under redelivery + (3) Poison message frees ordering key after 3 fast retries
	// + (4) DLQ replay works after source partition is dropped + (6) Unacked blocks detach, acked allows DETACH CONCURRENTLY.
	partFrom := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	partTo := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	require.NoError(t, ob.CreateTimePartition(ctx, "plugin_events_20261201", partFrom, partTo))

	tx, err = db.BeginTx(ctx, nil)
	require.NoError(t, err)
	_, err = ob.EnqueueTx(ctx, tx, Event{
		ID: "ev-poison", EventType: "post_deleted", OrderingKey: "ch-1",
		PayloadJSON: []byte(`{"post_id":"p-poison"}`), CreatedAt: partFrom.Add(time.Minute),
	}, []string{"com.plug.a"})
	require.NoError(t, err)
	_, err = ob.EnqueueTx(ctx, tx, Event{
		ID: "ev-good-after-poison", EventType: "post_created", OrderingKey: "ch-1",
		PayloadJSON: []byte(`{"post_id":"p-good"}`), CreatedAt: partFrom.Add(2 * time.Minute),
	}, []string{"com.plug.a"})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	// (6) Unacked row blocks partition detach!
	err = ob.DetachPartitionConcurrently(ctx, "plugin_events_20261201", partFrom, partTo)
	require.ErrorIs(t, err, ErrPartitionHasUnacked)

	// (10) UDS child crash releases lease in < 1s.
	dCrash, err := ob.ClaimNext(ctx, "com.plug.a", "uds-child-dead")
	require.NoError(t, err)
	require.Equal(t, "ev-poison", dCrash.EventID)
	tCrash := time.Now()
	released, err := ob.ReleaseHolderLeases(ctx, "uds-child-dead")
	require.NoError(t, err)
	require.Equal(t, int64(1), released)
	require.Less(t, time.Since(tCrash), time.Second)

	// (2) & (3) Fail ev-poison 3 times: ordering keeps ev-good-after-poison blocked until poison moves to DLQ.
	for attempt := 1; attempt <= 3; attempt++ {
		d, claimErr := ob.ClaimNext(ctx, "com.plug.a", "worker-1")
		require.NoError(t, claimErr)
		require.NotNil(t, d)
		require.Equal(t, "ev-poison", d.EventID, "ordering must keep ev-poison ahead of ev-good-after-poison")
		dlq, failErr := ob.Fail(ctx, d, fmt.Sprintf("boom-%d", attempt))
		require.NoError(t, failErr)
		if attempt < 3 {
			require.False(t, dlq)
			time.Sleep(10 * time.Millisecond)
		} else {
			require.True(t, dlq)
		}
	}

	// Now ordering key ch-1 is free -> ev-good-after-poison delivers cleanly!
	dGood, err := ob.ClaimNext(ctx, "com.plug.a", "worker-1")
	require.NoError(t, err)
	require.NotNil(t, dGood)
	require.Equal(t, "ev-good-after-poison", dGood.EventID)
	require.NoError(t, ob.Ack(ctx, dGood.ID))

	// (6) Now all rows in [partFrom, partTo) are acked/dead_lettered -> DETACH CONCURRENTLY + DROP succeeds!
	require.NoError(t, ob.DetachPartitionConcurrently(ctx, "plugin_events_20261201", partFrom, partTo))
	_, err = db.ExecContext(ctx, `DROP TABLE plugin_events_20261201`)
	require.NoError(t, err)

	// (4) DLQ replay STILL works after source partition was dropped (copied payload_json)!
	var replayedPayloads []string
	replayed, err := ob.ReplayDLQ(ctx, "com.plug.a", func(e DLQEntry) error {
		replayedPayloads = append(replayedPayloads, string(e.PayloadJSON))
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, replayed)
	require.Equal(t, []string{`{"post_id": "p-poison"}`}, replayedPayloads)

	// (7) max_backlog shedding (cap = 5) sheds 6th event.
	for i := 0; i < 6; i++ {
		tx, err = db.BeginTx(ctx, nil)
		require.NoError(t, err)
		_, err = ob.EnqueueTx(ctx, tx, Event{
			ID: fmt.Sprintf("ev-cap-%d", i), EventType: "post_created", OrderingKey: "ch-cap",
			PayloadJSON: []byte(`{}`),
		}, []string{"com.plug.cap"})
		require.NoError(t, err)
		require.NoError(t, tx.Commit())
	}
	require.Equal(t, int64(1), ob.ShedCount())
}

func BenchmarkGC3_OutboxEnqueueLatency(b *testing.B) {
	db := openTestOutboxDB(b)
	ctx := context.Background()
	ob := New(db, Config{WakeupMode: WakeupPoll, MaxBacklog: 1_000_000})
	require.NoError(b, ob.EnsureSchema(ctx))

	durs := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t0 := time.Now()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := ob.EnqueueTx(ctx, tx, Event{
			ID:          fmt.Sprintf("b-%d", i),
			EventType:   "post_created",
			OrderingKey: "ch-bench",
			PayloadJSON: []byte(`{"id":"p1","message":"bench"}`),
		}, []string{"com.plug.bench"}); err != nil {
			b.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
		durs = append(durs, time.Since(t0))
	}
	b.StopTimer()
	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	b.ReportMetric(float64(durs[len(durs)/2].Nanoseconds())/1000.0, "p50_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.95)].Nanoseconds())/1000.0, "p95_us")
	b.ReportMetric(float64(durs[int(float64(len(durs)-1)*0.99)].Nanoseconds())/1000.0, "p99_us")
}
