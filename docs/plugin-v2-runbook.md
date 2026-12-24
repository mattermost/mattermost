# Mattermost Plugin v2 Operations & SRE Runbook

## 1. Prerequisites

Plugin v2 has no database requirement of its own. It runs on every PostgreSQL version that Mattermost supports.

## 2. Kill Switch & Rollback to v1

- **Disable Plugin v2 immediately**: set `PluginSettings.EnablePluginV2 = false` and `FeatureFlags.PluginV2Gateway = false` via System Console or `mmctl config set`.
- With both off, `PluginRuntimeManager` delegates all plugin lifecycle and hook calls to Mode 1 (`V1PluginRuntime`) and the gRPC gateway listener does not bind.
- v1 plugins that ran in a pod (Mode 2) then run in the server again. v2 plugins stop.

### A plugin moves between v1 and v2

Both versions use the same key-value data, in the table `PluginKeyValueStore`, so you do not have to copy anything for an update or a rollback. A key can have up to 150 characters.

To go back to v1, upload the v1 version. It runs in the server (Mode 1) until its permissions are approved and its pod is ready. If the registry entry comes from GitOps (`managed_by: gitops`), change it there first.

A test database that ran a build with the table `plugin_durable_kv` needs this once, before the new version starts. It deletes the key-value data of v2 plugins:

```sql
DROP TABLE IF EXISTS plugin_durable_kv;
DELETE FROM db_migrations WHERE name = 'create_plugin_durable_kv';
```

### v1 plugins move to a pod by themselves

A v1 plugin with a pod keeps running in the server (Mode 1) until its permissions are approved and the pod's plugin process has started. Mattermost then stops it on every server, and the pod starts it. It is unavailable in between. If it does not start within 3 minutes, it runs in the server again. Mattermost tries again after you disable and enable, approve or update the plugin. The server log says why it failed.

After the move the plugin stays in its pod, also while the pod is down. It returns to the server when its registry entry is no longer remote or when you turn Plugin v2 off.

If Plugin v2 was off for a while, a pod that still runs the plugin starts over within about 10 seconds after you turn it on again.

Use at least 2 replicas for a plugin that supports them. With 1 replica, the plugin is unavailable when its pod or node fails, until a new pod is ready.

Mattermost calls `OnDeactivate` of a v1 plugin in a pod when you disable or remove the plugin. When a pod stops, it is called only if `max_replicas` in the registry entry is 1 and no other pod runs the plugin or starts it. So it is not called when a new pod takes over, during a scale-down, or if the entry has fixed addresses instead of Kubernetes endpoints.

Calls (`com.mattermost.calls`) moves only if `rtcd` is set up: its address in the setting `RTCDServiceURL` or in `MM_CALLS_RTCD_SERVICE_URL` on the Mattermost servers, and a license that includes it. Set the same variable in the pod. Without an address, Calls stays in the server.

## 3. Consent & Risk Tiers

| Tier | Approval Path | Examples |
| --- | --- | --- |
| **Standard** | Stored as approved automatically (no prompt) | `config:site`, `websocket:write`, `cluster:read`, `cluster:broadcast`, `commands:write` (declared triggers), `plugins:read`, `plugins:write` |
| **Elevated** | One System Admin confirmation (or a plugin registry file with a matching `permissions_sha256`) | `posts:read`, `posts:write`, `posts:delete`, `users:write`, `properties:write`, the hook `FileWillBeUploaded`, `files:write_prefix` under `plugins/<plugin_id>/`, `hooks:filter`, `commands:register_dynamic`, `egress_hosts`, any unlisted scope |
| **Privileged** | `PluginSettings.AllowPrivilegedPlugins = true` and the plugin ID typed as confirmation | `database_access: all_tables`, `"privileged": true`, `core_metrics`, `files:read_all_bypass_membership`, `files:write_prefix` outside `plugins/<plugin_id>/`, every v1 plugin in a runner (Mode 2), `UserWillLogIn`/`OnSAMLLogin`/`ConfigurationWillBeSaved` |

Mattermost calls only the hooks that a v2 plugin declares in its manifest. If the plugin implements a hook that it does not declare, the server log has a warning.

A hook that receives data needs the scope to read that data. A plugin that declares a hook without its scope does not start.

| Scope | Hooks |
| --- | --- |
| `posts:read` | hooks for messages, drafts, scheduled posts, notifications and shared channel posts |
| `files:read` | `FileWillBeUploaded`, `FileWillBeDownloaded` |
| `users:read` | hooks for users, logins and preferences |
| `channels:read` | hooks for channels and their members |
| `teams:read` | hooks for teams and their members |
| `reactions:read` | `ReactionHasBeenAdded`, `ReactionHasBeenRemoved` |
| `properties:read` | `PropertyValuesHaveBeenUpdated` |

A plugin that changes messages in a hook also needs `posts:write`. Without it, a change counts as a failed hook call: the message stays as it was, or is rejected if the plugin's filter is fail-closed. The plugin can still reject a message itself. A v1 plugin in a runner (Mode 2) has no scopes. It is always Privileged, and it gets the whole Mattermost configuration, including the database password, the S3 keys and all other secrets, as it does inside the server.

Some scopes have limits:

- A plugin posts, edits posts and changes profile pictures, usernames and email addresses only as one of its own bots, or as the user of the actor token that it sends. For an edit, the author of the stored post counts.
- A plugin gets an actor token for a post only if the author sent the post from their own session. A post that a plugin wrote, or that someone else edits, has no token.
- `properties:read` and `properties:write` do not cover the property group `access_control`, which access policies use.

### Network access

A v2 plugin in its own pod can reach only Mattermost, DNS and, with `all_tables`, the database. It asks for more in its manifest:
```json
"permissions": {
  "egress_hosts": ["api.example.com", "*.example.org"],
  "core_metrics": true
}
```

- `egress_hosts` lists public hosts for ports 80 and 443. `*` alone means every public host. Addresses, ports and private hosts are refused.
- `core_metrics` opens Mattermost's metrics port 8067. That port also serves memory dumps, so the plugin is Privileged.
- The Operator turns both into the network policy of the pod. Without the Operator, you write the policy yourself.
- The Operator can limit a plugin to its hosts only with Cilium. Without Cilium, a plugin with `egress_hosts` can reach every address and port, including private ones and the metrics port.

### Logins and settings changes

A plugin with the hook `OnSAMLLogin` or `ConfigurationWillBeSaved` checks every SAML login or settings change. If the plugin is enabled and approved but does not answer, Mattermost blocks the login or the change. This also applies while the plugin is not running. The server log names the plugin and the hook.

A plugin can opt out for each hook in its manifest:
```json
"hooks": ["OnSAMLLogin", "ConfigurationWillBeSaved"],
"permissions": {
  "hook_fail_policies": {"OnSAMLLogin": "fail_open"}
}
```

- The values are `fail_closed` (the default) and `fail_open`. If the plugin itself rejects a login or a change, both block it.
- `mmctl plugin approvals list` shows the values. Changing one needs a new approval. A plugin cannot change them while it runs.
- A v1 plugin in a runner (Mode 2) has the same rules. Mattermost learns its hooks from the runner. `hook_fail_policies` is in the registry entry.
- v1 plugins inside the server (Mode 1) are not affected.

There is one exception. Two plugins that both check settings, and both save their own settings while they start, would otherwise wait for each other until both fail to start. When a starting plugin saves settings, Mattermost waits up to 5 seconds for the other plugins that check settings. It then saves without asking those that are still starting, and logs this warning with both plugin IDs (`saving_plugin_id`, `skipped_plugin_id`):

```
Saved the settings of a starting plugin without asking a plugin that checks them, because both are still starting
```

- After this warning, check the saved settings yourself. The skipped plugin is not asked about them later.
- "Starting" ends 2 minutes after the first start attempt. Restarts do not extend it. It begins again when the plugin is disabled and enabled, or when Mattermost restarts.
- Still blocked: changes by an admin or by a running plugin, and any change while a plugin that checks settings has crashed, failed to start, or runs but does not answer.
- The exception helps only plugins inside the server (Mode 3). Mattermost treats a remote plugin (Modes 2 and 4) that is not ready as failed, so the change is blocked at once.

`BroadcastReplicaEvent` calls the hook `ReceiveReplicaEvent` of every replica, also of the one that sent the event. Delivery is not guaranteed and has no order.

Inspect and manage approvals:
```bash
mmctl plugin approvals list
mmctl plugin approvals approve <plugin-id> --hash <permissions-sha256> --review-digest <review-digest>
mmctl plugin approvals approve <plugin-id> --hash <permissions-sha256> --review-digest <review-digest> --confirm-plugin-id <plugin-id>
mmctl plugin approvals revoke <plugin-id>
mmctl plugin manifest-hash <path-to-plugin.json>
```

After a revoke, a plugin loses access on all servers at once. If a server misses the message, it reads the approval again within 10 seconds.

While the database is down, a server keeps an approval that it read within the last minute. It does not extend one that is revoked or expired, and it approves nothing new.

## 4. Break-Glass Filter Suspension

If a plugin with fail-closed `MessageWillBePosted` / `MessageWillBeUpdated` filters is crash-looping and blocking posts:
```bash
mmctl plugin filters suspend --local <plugin-id>
mmctl plugin disable --local <plugin-id>
```

A suspension reaches all servers and survives a restart. It ends when an admin enables the plugin again. The command prints a warning if the suspension applies only to the server it ran on.

### A plugin blocks logins or settings changes

These always work, also while the plugin does not answer:

- Disable or remove the plugin in the System Console or with `mmctl plugin disable <plugin-id>`.
- Revoke its approval with `mmctl plugin approvals revoke <plugin-id>`.
- Turn off `EnablePluginV2`, `AllowPrivilegedPlugins` or all plugins.
- If no admin can log in, use the two `--local` commands above on the server. `filters suspend` also stops the login and settings checks that fail closed.

## 5. Database Access

A plugin has one of two kinds of database access:

- **None.** The manifest has no `database_access`. The plugin gets no connection settings.
- **`all_tables`. This gives the plugin full access to the Mattermost database.** It connects with Mattermost's own login, so it can read, change and delete everything. Mattermost cannot limit it. Approve such a plugin only if you trust it like Mattermost itself.

`own_tables` is not supported yet. Mattermost refuses such a plugin.

The plugin connects directly to PostgreSQL. It gets two environment variables, always together. Inside the server (Mode 3), Mattermost sets them. For a remote plugin (Modes 2 and 4), the Operator or you do:

| Variable | Value |
| --- | --- |
| `MM_PLUGIN_DB_ACCESS` | `all_tables` |
| `MM_PLUGIN_DB_DSN_FILE` | the file with Mattermost's connection string |

- `MM_PLUGIN_DB_CONN_LIMIT` limits the open connections of each replica. The default is 4. Do not use 1: a plugin that runs a second query during a transaction then waits for itself. In Mode 3, set it on the Mattermost server. It applies to every plugin there, on each server.
- For `max_connections` in PostgreSQL, add for each SQL plugin the limit times its number of replicas, plus one replica during an update. With the default, 15 plugins with 2 replicas add 120 connections, or up to 180 during updates.
- A v2 plugin closes a connection that is idle for 1 minute. PostgreSQL shows the plugin ID as the `application_name` of its connections:
  ```sql
  SELECT application_name, count(*) FROM pg_stat_activity GROUP BY 1;
  ```
- A plugin can change these settings for itself. They do not stop a malicious plugin.
- A plugin reads the file again for each new connection. It uses a new password without a restart if the file is updated in place.
- A v1 plugin in a runner always has `all_tables`. Its reads for a replica database go to the primary.
- A v2 plugin inside the Mattermost server (Mode 3) runs as the same system user as Mattermost. Without `all_tables`, Mattermost gives it no connection settings, but this does not stop a malicious plugin.

After a revoke, a plugin that has read the connection string still knows it. Change the database password if you no longer trust the plugin.

## 6. Side-by-Side Webapp Assets

- Webapp bundles (`main.js` + `public/*`) are stored content-addressed under `plugins/<plugin_id>/webapp/<sha256>/` in the shared file store and tracked in `plugin_webapp_assets`.
- Staging a new version never flips the active served hash; Core flips the active hash atomically only when a replica of the new version calls `RegisterReplica`.
- If a rollout fails, the previous version remains active with zero downtime.

## 7. Observability & Alerts

- Grafana dashboard: `server/platform/services/pluginv2/observability/dashboard.json`
- Prometheus alert rules: `server/platform/services/pluginv2/observability/alerts.yaml`
- Key series: `mattermost_pluginv2_gateway_rpc_requests_total`, `mattermost_pluginv2_gateway_rpc_duration_seconds_bucket`, `mattermost_pluginv2_sdk_hook_requests_total`, `mattermost_pluginv2_sdk_panics_total`.

- Mattermost serves the `gateway` series on its own `/metrics`. Each plugin serves the `sdk` series on port 9090 at `/metrics`.

### Plugins that stop working

- **Inside the server (Mode 3):** Mattermost checks the plugin every 30 seconds and restarts it after a crash, with the same limits as for v1 plugins. After 3 restarts in one hour it stops the plugin. Enable the plugin to start it again. The plugin's output is in the server log with its `plugin_id`.
- **In a runner (Mode 2):** if the v1 plugin crashes, `/livez` and `/readyz` fail and the runner exits. Kubernetes restarts the pod.

- **In a pod (Modes 2 and 4):** if the plugin does not answer a message hook in time, Mattermost does not call its message hooks for 10 seconds, so that posts do not wait. Hooks that must block a message when they fail are still called. If no pod is ready, calls fail at once.

When you disable or upgrade a Mode 3 plugin, it has 25 seconds to finish its open requests. When Mattermost itself stops, it has 5 seconds.

## 8. Remote Plugins Without the Operator

The Operator prepares the certificates, pods and registry of remote plugins. You can do these steps yourself.

1. **Create the certificates.** Use one CA. Mattermost and each plugin get a directory with `tls.crt`, `tls.key` and `ca.crt`. The DNS name of the Mattermost certificate is your choice, for example `mm-core-gateway.<namespace>.svc`. Step 3 shows the name for each plugin.
2. **Describe the plugins in a file** on every Mattermost server:
   ```yaml
   plugins:
     - plugin_id: com.example.native        # a v2 plugin (Mode 4)
       placement: remote
       runtime: native
       namespace: mattermost
       endpoints: ["10.0.0.11:8443"]
       hooks: [MessageWillBePosted]         # same as in the manifest
       scopes: [posts:read, posts:write]    # same as api_scopes in the manifest
     - plugin_id: com.example.v1            # a v1 plugin in the runner (Mode 2)
       placement: remote
       runtime: runner
       namespace: mattermost
       endpoints: ["10.0.0.12:9443"]
   ```
   `runtime` is required. The file can be empty but must exist. If an entry is wrong, Mattermost refuses the whole file.

   Set `PluginSettings.PluginV2RegistryPath` to the file, `PluginV2GatewayTLSDir` to the certificate directory and `EnablePluginV2` to `true`. Set `AllowPrivilegedPlugins` to `true` for v1 plugins. Restart Mattermost. Restart it again after you change the file.
3. **Read the name** for each plugin's certificate, `certificate_name`.
   ```bash
   mmctl plugin v2 status --json
   ```
4. **Prepare the database access** of an `all_tables` plugin and of every v1 plugin: write Mattermost's connection string to a file that only the plugin can read (mode `0600`). See section 5.
5. **Approve the plugin.** It cannot connect to Mattermost before that. The list shows the hash and the review digest.
   ```bash
   mmctl plugin approvals list
   mmctl plugin approvals approve com.example.native --hash <hash> --review-digest <digest>
   mmctl plugin approvals approve com.example.v1 --hash <hash> --review-digest <digest> --confirm-plugin-id com.example.v1
   ```
   You can approve it in the file instead, with `consent_approved: true` and `permissions_sha256: <hash>`. A Privileged plugin also needs `privileged_approved: true`. The hash must match exactly. The file cannot approve a plugin again after an admin revoked it.
6. **Start the plugin.** A v2 plugin is its own program. A v1 plugin runs in `plugin-runner`, with its unpacked bundle in `PLUGIN_BUNDLE_DIR`.

   | Variable | Value |
   | --- | --- |
   | `MM_PLUGIN_ID`, `MM_PLUGIN_VERSION` | as in the manifest (v2 only) |
   | `MM_PLUGIN_PERMISSIONS_SHA256` | the approved hash (v2 only) |
   | `MM_PLUGIN_TLS_DIR` | the plugin's certificate directory |
   | `MM_CORE_GATEWAY_URL` | `https://<mattermost>:8444` |
   | `MM_CORE_GATEWAY_SAN` | the DNS name in the Mattermost certificate. The plugin accepts calls only from this name. The default is the host in `MM_CORE_GATEWAY_URL` |
   | `MM_PLUGIN_DB_ACCESS`, `MM_PLUGIN_DB_DSN_FILE` | `all_tables` and the file from step 4. Set both or neither |
   | `MM_PLUGIN_WORK_DIR` | a writable folder for the plugin's files (v1 only). The default is the temporary folder |

   A v1 plugin also needs the variables that it reads on the Mattermost server, such as `MM_CALLS_*`.

   A v2 plugin listens on port 8443, the runner on 9443. A v1 plugin is not ready until step 7. `/readyz` on port 9090 shows whether it is ready.
7. **Enable the plugin** and check it:
   ```bash
   mmctl plugin enable com.example.native
   mmctl plugin v2 status
   ```

Install the plugin's bundle in Mattermost too if it has a webapp or settings. `TestRemotePluginsWithoutAnOperator` runs these steps, without a database plugin.
