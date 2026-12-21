# Plugin v2 SQL Freeze Notes

## 1. PostgreSQL 16 `SECURITY DEFINER` Role Adoption Idempotency

- PostgreSQL 16 forbids `ALTER ROLE ... SET role = ...` inside a `SECURITY DEFINER` function (SQLSTATE `42501`).
- `AdoptLoginRole` runs on a direct connection as the newly provisioned login role immediately after `plugin_set_login` and before any connection enters PgBouncer's pool.
- On reinstall or re-adopt, an already-adopted login enters with `current_user == owner` rather than `session_user == login`, so `AdoptLoginRole` must execute `RESET ROLE;` before `ALTER ROLE CURRENT_USER SET role = <owner>;` to remain idempotent.
