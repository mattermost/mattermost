# Mattermost Plugin v2 Operations & SRE Runbook

## 1. Prerequisites & PostgreSQL 16 Gate

- Plugin v2 requires **PostgreSQL 16 or newer** (`model.PluginV2MinimumPostgresMajorVersion = 16`).
- Whenever `PluginSettings.EnablePluginV2` or `FeatureFlags.PluginV2Gateway` is enabled, Core verifies `server_version_num >= 160000` at startup (before binding the gateway listener) and on `SaveConfig`.
- Run the database gatekeeper preflight before enabling Plugin v2 in production:
  ```bash
  mmctl plugin db doctor --json
  ```

## 2. Kill Switch & Rollback to v1

- **Disable Plugin v2 immediately**: set `PluginSettings.EnablePluginV2 = false` and `FeatureFlags.PluginV2Gateway = false` via System Console or `mmctl config set`.
- With both off, `PluginRuntimeManager` delegates all plugin lifecycle and hook calls to Mode 1 (`V1PluginRuntime`) and the gRPC gateway listener does not bind.

## 3. Consent & Risk Tiers

| Tier | Approval Path | Examples |
| --- | --- | --- |
| **Standard** | Stored as approved automatically (no prompt) | `config:site`, `websocket:write`, `cluster:read`, `cluster:broadcast`, `commands:write` (declared triggers), `plugins:read`, `plugins:write`, `database_access: own_tables` (Mode 4 only) |
| **Elevated** | One System Admin confirmation (or GitOps CR with matching `permissions_sha256`) | `posts:read`, `posts:write`, `posts:delete`, `users:write`, `files:write_prefix` under `plugins/<plugin_id>/`, `hooks:filter`, `commands:register_dynamic`, any unlisted scope |
| **Privileged** | `PluginSettings.AllowPrivilegedPlugins = true` and an explicit acknowledgement | `database_access: all_tables`, `"privileged": true`, `files:read_all_bypass_membership`, `db:privileged`, `db:shared_role`, `files:write_prefix` outside `plugins/<plugin_id>/`, every v1 plugin in a runner (Mode 2), `UserWillLogIn`/`OnSAMLLogin`/`ConfigurationWillBeSaved` |

The hooks that receive messages, such as `MessageHasBeenPosted`, need the scope `posts:read`. A plugin that declares one without it does not start.

Inspect and manage approvals:
```bash
mmctl plugin approvals list
mmctl plugin approvals approve <plugin-id> --hash <permissions-sha256>
mmctl plugin approvals approve <plugin-id> --hash <permissions-sha256> --acknowledge-privileged
mmctl plugin approvals revoke <plugin-id>
mmctl plugin manifest-hash <path-to-plugin.json>
```

## 4. Break-Glass Filter Suspension

If a plugin with fail-closed `MessageWillBePosted` / `MessageWillBeUpdated` filters is crash-looping and blocking posts:
```bash
mmctl plugin filters suspend --local <plugin-id>
mmctl plugin disable --local <plugin-id>
```

A suspension reaches all servers and survives a restart. It ends when an admin enables the plugin again. The command prints a warning if the suspension applies only to the server it ran on.

## 5. Database Gatekeeper & Credential Rotation

```bash
mmctl plugin db status [plugin-id]
mmctl plugin db doctor [plugin-id]
mmctl plugin db grants [plugin-id]
mmctl plugin db rotate <plugin-id>
mmctl plugin db revoke <plugin-id>
```

## 6. Side-by-Side Webapp Assets

- Webapp bundles (`main.js` + `public/*`) are stored content-addressed under `plugins/<plugin_id>/webapp/<sha256>/` in the shared file store and tracked in `plugin_webapp_assets`.
- Staging a new version never flips the active served hash; Core flips the active hash atomically only when a replica of the new version calls `RegisterReplica`.
- If a rollout fails, the previous version remains active with zero downtime.

## 7. Observability & Alerts

- Grafana dashboard: `server/platform/services/pluginv2/observability/dashboard.json`
- Prometheus alert rules: `server/platform/services/pluginv2/observability/alerts.yaml`
- Key series: `mattermost_pluginv2_gateway_rpc_requests_total`, `mattermost_pluginv2_gateway_rpc_duration_seconds_bucket`, `mattermost_pluginv2_sdk_hook_requests_total`, `mattermost_pluginv2_sdk_panics_total`.
