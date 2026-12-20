# Gate GE2 — Outbox Backend Decision Record (Isolated Measurement)

## Status
- **Gate GE2:** **OPEN** (isolated single-container PG 16 measurements recorded below; full 200,000-user load-harness run deferred).
- **Valkey Streams Work:** **NOT OPENED** (per Phase E instruction; Postgres-only outbox remains the active backend).

## §6.2 Thresholds vs. Isolated Measurements (Live Docker PG 16.x)

| Metric | §6.2 Threshold | 1-Subscriber Enqueue (`BenchmarkGC3`) | 5-Subscriber Concurrent + Rolling Restart (`TestGE2`) | Isolated Assessment |
| --- | --- | --- | --- | --- |
| `CreatePost` p99 enqueue delta | `<= 2.0 ms` | `p50 = 0.95 ms`, `p99 = 1.54 ms` | `base_p99 = 0.60 ms`, `enq_p99 = 22.48 ms` (`+21.87 ms`) | 1-sub PASS; 5-sub BREACH (due to per-sub `SELECT count(*)` + unbatched inserts in `EnqueueTx`) |
| Sustained throughput | Up to `2,000 events/s` & `10,000 deliveries/s` | `~1,010 events/s` (serial) | `135.8 events/s`, `679.2 deliveries/s` (single serial producer + 5 polling workers on 1 Docker PG container) | Requires 200k-user multi-producer harness |
| Steady-state p95 delivery lag | `<= 2.0 s` over 10 min | — | **`27.5 ms`** | **PASS** |
| Outbox WAL share / bytes per event | `<= 15%` of primary WAL / write IOPS | — | `8,313 B/event` (`4.29 MB` vs `131 KB` bare 3-col post table) | Requires full Core write-mix baseline (`Posts` + `Channels` + `ChannelMembers` + `Audit`) |
| Rolling restart durability | 0 lost in-transaction events | — | **`2,500 / 2,500` acked (0 lost)** | **PASS** |

## Analysis & Recommendation Before Full 200k-User GE2 Run

1. **Why 5-subscriber `enq_p99` jumped to `22.48 ms` in the isolated run:** `EnqueueTx` currently executes a synchronous `SELECT count(*)` backlog query and individual `INSERT` per subscriber inside the `CreatePost` transaction while 5 workers concurrently lock/update `plugin_event_deliveries`. Moving the backlog cap check to a periodic cached gauge and batching delivery inserts (`INSERT INTO plugin_event_deliveries ... SELECT ... FROM unnest($1::text[])`) will collapse 10 round-trips into 1 before the 200k-user GE2 run.
2. **Decision:** Keep the **Postgres-only outbox** (do not open Valkey Streams work). Re-evaluate the four §6.2 thresholds on the full 200,000-user load harness once the batched `EnqueueTx` optimization and real Core WAL baseline are in place.
