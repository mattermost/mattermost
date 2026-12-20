# Plugin v2 SQL Freeze Notes (Phase C / Phase D)

## 1. PostgreSQL 16 `DEFAULT` Partition vs. `DETACH PARTITION CONCURRENTLY` (GC3 #5 & #6)

During Phase C Track C3 isolated E2E verification against PostgreSQL 16 (`server/platform/services/pluginv2/outbox`), we observed a PostgreSQL 16 engine restriction:

- `ALTER TABLE plugin_events DETACH PARTITION <part> CONCURRENTLY` fails with **SQLSTATE `55000`** (`cannot detach partitions concurrently when a default partition exists`) whenever `plugin_events_default` (`PARTITION OF plugin_events DEFAULT`) is attached.
- Removing the `DEFAULT` partition would violate GC3 #5 (a missing future time partition must never fail `CreatePost`).

### Documented Production Path

1. Keep `plugin_events_default` attached so `CreatePost` never fails if partition pre-creation lags.
2. Before detaching any expired time partition `[from, to)`, verify zero `pending` or `leased` rows exist in `plugin_event_deliveries` for `[from, to)`.
3. Attempt `ALTER TABLE plugin_events DETACH PARTITION <part> CONCURRENTLY`; when PostgreSQL returns SQLSTATE `55000` due to the `DEFAULT` partition, execute the bounded-lock fallback inside a transaction:
   ```sql
   SET LOCAL lock_timeout = '3s';
   ALTER TABLE plugin_events DETACH PARTITION <part>;
   ```
   This guarantees `CreatePost` is never blocked indefinitely while preserving `DEFAULT` partition safety.

## 2. PostgreSQL 16 `SECURITY DEFINER` Role Adoption Idempotency (S3 / GC4 #5)

- PostgreSQL 16 forbids `ALTER ROLE ... SET role = ...` inside a `SECURITY DEFINER` function (SQLSTATE `42501`).
- `AdoptLoginRole` runs on a direct connection as the newly provisioned login role immediately after `plugin_set_login` and before any connection enters PgBouncer's pool.
- On reinstall or re-adopt, an already-adopted login enters with `current_user == owner` rather than `session_user == login`, so `AdoptLoginRole` must execute `RESET ROLE;` before `ALTER ROLE CURRENT_USER SET role = <owner>;` to remain idempotent.
