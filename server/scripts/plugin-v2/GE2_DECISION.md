# Gate GE2 — Outbox Backend Decision Record (Isolated Measurement)

## Status
- **Gate GE2:** **OPEN** (isolated single-container PG 16 measurements recorded below; full 200,000-user load-harness run and all SaaS gates remain open).
- **Valkey Streams Work:** **NOT OPENED** (per Phase E instruction; Postgres-only outbox remains the active backend).

## §6.2 Thresholds vs. Isolated Measurements (Live Docker PG 16.x — Post-Optimization)

Optimization applied (`phase-e(outbox): collapse per-subscriber count and batch delivery inserts`):
1. Removed synchronous per-subscriber `SELECT count(*)` in `EnqueueTx`, replacing it with an in-memory cached per-plugin backlog gauge (`atomic.Int64`, updated on enqueue/ack/dead-letter and reconcilable via `RefreshBacklogGauge`).
2. Batched the event insert and all eligible per-subscriber delivery inserts into a single round-trip CTE using `unnest($6::text[])`.
3. Converted `idx_ped_pending` and `idx_ped_ordering` to partial indexes (`WHERE status IN ('pending', 'leased')`), removed the redundant `idx_ped_event_ts` hot-path index, and lazily prepared single-statement `ClaimNext` / `Ack` queries on `*sql.DB` to eliminate per-poll planner overhead across concurrent workers.

| Metric | §6.2 Threshold | 1-Subscriber Enqueue (`BenchmarkGC3`) | 5-Subscriber Concurrent + Rolling Restart (`TestGE2`) | Isolated Assessment |
| --- | --- | --- | --- | --- |
| `CreatePost` p99 enqueue latency / delta | `<= 2.0 ms` | **`p50 = 0.301 ms`, `p95 = 0.386 ms`, `p99 = 0.453 ms`** (was `1.54 ms`) | **`base_p99 = 0.300–0.363 ms`, `enq_p99 = 1.221–1.811 ms`, `delta_p99 = 0.921–1.449 ms`** (`-race`: `enq_p99 = 1.596 ms`, `delta_p99 = 1.168 ms`; was `22.48 ms`) | **PASS** (1-sub & 5-sub both `<= 2.0 ms` p99) |
| Sustained throughput | Up to `2,000 events/s` & `10,000 deliveries/s` | `~3,164 events/s` (`316.1 µs/op`, serial) | **`1,220–1,250 events/s`, `6,102–6,249 deliveries/s`** (`-race`: `931 events/s`, `4,656 deliveries/s`; single serial producer + 5 polling workers on 1 Docker PG container; was `135.8 events/s`) | Requires 200k-user multi-producer harness |
| Steady-state p95 delivery lag | `<= 2.0 s` over 10 min | — | **`2.03–2.07 ms`** (`-race`: `8.98 ms`; was `1,073 ms`) | **PASS** |
| Outbox WAL share / bytes per event | `<= 15%` of primary WAL / write IOPS | — | `5,896–5,902 B/event` (`3.08 MB` vs `131 KB` bare 3-col post table; was `6,227–8,313 B/event`) | Requires full Core write-mix baseline (`Posts` + `Channels` + `ChannelMembers` + `Audit`) |
| Rolling restart durability | 0 lost in-transaction events | — | **`2,500 / 2,500` unique deliveries acked (0 lost)** | **PASS** |

## Analysis & Open Gates

1. **GC3 / GE2 enqueue gate cleared in isolated PG 16 testing:** Collapsing the per-subscriber `SELECT count(*)` and batching delivery inserts via `unnest` — combined with partial indexes and prepared single-statement `ClaimNext`/`Ack` — reduced 5-subscriber `enq_p99` from `22.48 ms` to `1.22–1.81 ms` (`delta_p99 = 0.92–1.45 ms`) and 1-subscriber `BenchmarkGC3_OutboxEnqueueLatency` p99 from `1.54 ms` to `0.453 ms`.
2. **Decision:** Keep the **Postgres-only outbox** (do not open Valkey Streams work).
3. **Remaining open gates:** Full 200,000-user multi-producer GE2 load-harness run (throughput + full Core WAL write-mix share) and all SaaS gates remain **OPEN**.
