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
| **Elevated** | One System Admin confirmation (or GitOps CR with matching `permissions_sha256`) | `posts:read`, `posts:write`, `posts:delete`, `users:write`, the hook `FileWillBeUploaded`, `files:write_prefix` under `plugins/<plugin_id>/`, `hooks:filter`, `commands:register_dynamic`, any unlisted scope |
| **Privileged** | `PluginSettings.AllowPrivilegedPlugins = true` and an explicit acknowledgement | `database_access: all_tables`, `"privileged": true`, `files:read_all_bypass_membership`, `db:privileged`, `db:shared_role`, `files:write_prefix` outside `plugins/<plugin_id>/`, every v1 plugin in a runner (Mode 2), `UserWillLogIn`/`OnSAMLLogin`/`ConfigurationWillBeSaved` |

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

A plugin that changes messages in a hook also needs `posts:write`. Without it, a change counts as a failed hook call: the message stays as it was, or is rejected if the plugin's filter is fail-closed. The plugin can still reject a message itself. A v1 plugin in a runner (Mode 2) has no scopes. It is always Privileged.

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
- A v1 plugin in a runner (Mode 2) has the same rules. Its `hooks` and `hook_fail_policies` are in the registry entry. The plugin does not start if it implements one of the two hooks and the entry does not list it.
- v1 plugins inside the server (Mode 1) are not affected.

`BroadcastReplicaEvent` calls the hook `ReceiveReplicaEvent` of every replica, also of the one that sent the event. Delivery is not guaranteed and has no order.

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

### A plugin blocks logins or settings changes

These always work, also while the plugin does not answer:

- Disable or remove the plugin in the System Console or with `mmctl plugin disable <plugin-id>`.
- Revoke its approval with `mmctl plugin approvals revoke <plugin-id>`.
- Turn off `EnablePluginV2`, `AllowPrivilegedPlugins` or all plugins.
- If no admin can log in, use the two `--local` commands above on the server. `filters suspend` also stops the login and settings checks that fail closed.

## 5. Database Gatekeeper

```bash
mmctl plugin db status [plugin-id]
mmctl plugin db doctor [plugin-id]
```

A plugin with `database_access: all_tables` that runs outside the server gets Mattermost's own database role, under its own login. This has two requirements:

- Mattermost must not connect as a superuser.
- On managed PostgreSQL, such as Amazon RDS, Mattermost must not connect as the master user. A role cannot give itself to other roles.

`mmctl plugin db doctor` reports a plugin that does not have the access it needs.

## 6. Side-by-Side Webapp Assets

- Webapp bundles (`main.js` + `public/*`) are stored content-addressed under `plugins/<plugin_id>/webapp/<sha256>/` in the shared file store and tracked in `plugin_webapp_assets`.
- Staging a new version never flips the active served hash; Core flips the active hash atomically only when a replica of the new version calls `RegisterReplica`.
- If a rollout fails, the previous version remains active with zero downtime.

## 7. Observability & Alerts

- Grafana dashboard: `server/platform/services/pluginv2/observability/dashboard.json`
- Prometheus alert rules: `server/platform/services/pluginv2/observability/alerts.yaml`
- Key series: `mattermost_pluginv2_gateway_rpc_requests_total`, `mattermost_pluginv2_gateway_rpc_duration_seconds_bucket`, `mattermost_pluginv2_sdk_hook_requests_total`, `mattermost_pluginv2_sdk_panics_total`.

## 8. Remote Plugins Without the Operator

The Operator prepares the database, certificates, pods and registry of remote plugins. You can do these steps yourself.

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
       endpoints: ["10.0.0.12:8443"]
       database_access: all_tables          # leave out if the plugin has no tables
       hooks: [ConfigurationWillBeSaved]    # only if the plugin implements this hook or OnSAMLLogin
   ```
   Set `PluginSettings.PluginV2RegistryPath` to the file, `PluginV2GatewayTLSDir` to the certificate directory and `EnablePluginV2` to `true`. Set `AllowPrivilegedPlugins` to `true` for v1 plugins. Restart Mattermost. Restart it again after you change the file.
3. **Read the names** that Mattermost expects: `certificate_name` for the plugin's certificate and `pg_slug` for its database roles.
   ```bash
   mmctl plugin v2 status --json
   mmctl plugin db status --json
   ```
4. **Prepare the database** if the plugin has database access. Run the bootstrap once as a PostgreSQL administrator:
   ```bash
   psql "$ADMIN_DSN" -v db=mattermost -v ns_mode=fixed -v fixed_ns=mm -v core_role=mmuser \
     -f server/scripts/plugin-v2/mm_provision_bootstrap.sql
   psql "$ADMIN_DSN" -c 'GRANT mm_provision_callers, mm_provision_privileged_callers TO mmuser'
   ```
   Then, as `mmuser`, create the roles. PostgreSQL gets a SCRAM verifier, never the password. `make_scram` in `server/scripts/plugin-v2/smoke_test_gatekeeper.sh` creates one.
   ```sql
   -- p_own_schema is false for a v1 plugin and true for a v2 plugin
   SELECT mm_provision.plugin_ensure('<pg_slug>', p_own_schema => false);
   SELECT mm_provision.plugin_set_login('<pg_slug>', 'a', '<verifier>');
   -- only for all_tables; prints the role for the next command
   SELECT mm_provision.plugin_grant_privileged('<pg_slug>');
   ```
   Last, connect as the new login `mm_p_<pg_slug>_a`. The role is the one that `plugin_grant_privileged` printed, or `mm_p_<pg_slug>_o` for `own_tables`.
   ```sql
   SET ROLE NONE;
   ALTER ROLE CURRENT_USER IN DATABASE mattermost SET role = '<role>';
   ```
   Write the connection string of this login to a file with mode `0600`.
5. **Approve the plugin.** It cannot connect to Mattermost before that. The list shows the hash.
   ```bash
   mmctl plugin approvals list
   mmctl plugin approvals approve com.example.native --hash <hash>
   mmctl plugin approvals approve com.example.v1 --hash <hash> --acknowledge-privileged
   ```
6. **Start the plugin.** A v2 plugin is its own program. A v1 plugin runs in `plugin-runner`, with its unpacked bundle in `PLUGIN_BUNDLE_DIR`.

   | Variable | Value |
   | --- | --- |
   | `MM_PLUGIN_ID`, `MM_PLUGIN_VERSION` | as in the manifest (v2 only) |
   | `MM_PLUGIN_PERMISSIONS_SHA256` | the approved hash (v2 only) |
   | `MM_PLUGIN_TLS_DIR` | the plugin's certificate directory |
   | `MM_CORE_GATEWAY_URL` | `https://<mattermost>:8444` |
   | `MM_CORE_GATEWAY_SAN` | the DNS name in the Mattermost certificate |
   | `MM_PLUGIN_DB_ACCESS`, `MM_PLUGIN_DB_DSN_FILE` | the database access and the file from step 4 |

   The plugin listens on port 8443. `/readyz` on port 9090 shows whether it is ready.
7. **Enable the plugin** and check it:
   ```bash
   mmctl plugin enable com.example.native
   mmctl plugin v2 status
   mmctl plugin db doctor
   ```

Install the plugin's bundle in Mattermost too if it has a webapp or settings. `TestRemotePluginsWithoutAnOperator` runs these steps, except for the database.
