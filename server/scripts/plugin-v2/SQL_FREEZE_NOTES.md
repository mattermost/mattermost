# Plugin v2 SQL Freeze Notes

## 1. PostgreSQL 16 `SECURITY DEFINER` Role Adoption Idempotency

- PostgreSQL 16 forbids `ALTER ROLE ... SET role = ...` inside a `SECURITY DEFINER` function (SQLSTATE `42501`).
- `AdoptLoginRole` runs on a direct connection as the newly provisioned login role immediately after `plugin_set_login` and before any connection enters PgBouncer's pool.
- On reinstall or re-adopt, an already-adopted login starts as the adopted role, and `RESET ROLE` goes back to that same role. `AdoptLoginRole` therefore runs `SET ROLE NONE` before `ALTER ROLE CURRENT_USER ... SET role`.

## 2. `all_tables`

- `plugin_grant_privileged` makes the plugin's owner role a member of Mattermost's own database role. The plugin can then do what Mattermost can do with every table, under its own login.
- It returns the role the logins must adopt: Mattermost's role when `plugin_ensure` ran with `p_own_schema = false`, so tables created in `public` belong to Mattermost, or the owner role when the plugin has its own schema. Run `AdoptLoginRole` with that value after each grant and for each new login.
- Mattermost's role must exist and must not be a superuser. `mm_plugin_admin` needs `ADMIN` on it, which the bootstrap grants when it runs as a superuser or as a role that has `ADMIN` itself. A role has no `ADMIN` on itself, so on managed PostgreSQL Mattermost must not connect as the master user.
- After `plugin_revoke_privileged`, run `AdoptLoginRole` with the owner role.
