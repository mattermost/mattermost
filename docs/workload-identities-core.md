# Workload Identities in Mattermost Core

This document summarizes the native port of **Workload Identities** from `mattermost-plugin-workload-identities` into Mattermost server and webapp behind `FeatureFlags.WorkloadIdentities` (default `false`).

## Unified Conceptual Model

A **Workload Identity** is the canonical authentication, ownership, and governance abstraction for **any** external non-human identity in Mattermost — **not** only OIDC-federated workloads.

- **Capabilities (Targets)**: A Workload Identity can own a Bot Account (`bot_login`), one or more Incoming Webhooks (`incoming_webhook`), and/or plugin triggers (`plugin_trigger`). Bots and Incoming Webhooks remain first-class Mattermost entities (bot persona/RBAC/ABAC; webhook channel/lock/overrides). Plugin-owned and system-owned bots remain outside external Workload Identities.
- **Pluggable Credentials (Auth Methods)**: An identity may carry any policy-permitted combination of:
  - `oidc_federation` — short-lived OIDC JWTs verified against a Trusted Issuer (recommended default).
  - `client_credentials` — `client_id` + hashed `client_secret` exchanged at `POST /api/v4/workload_identities/token` for short-lived tokens, with overlap rotation.
  - `static_token` — governed static bot PATs (adopted or minted under identity policy, revoked on suspend / end-tokens).
  - `webhook_secret` — legacy `/hooks/{id}` secret URLs tracked during migration and removable via rotation.
- **Semantics of `use_workload_identity`**: Server-managed (read-only on legacy bot/webhook create/update APIs). Indicates that authentication is governed by the linked Workload Identity and its policy — and **fails closed** even if `FeatureFlags.WorkloadIdentities` is subsequently turned off.

## Feature Flag & Gating

- Config field: `FeatureFlags.WorkloadIdentities` (`bool`, default `false`), helper `FeatureFlags.IsWorkloadIdentitiesEnabled()`.
- When `false`:
  - Every `/api/v4/workload_identities/*` route returns `404` via `requireWorkloadIdentitiesFlag` middleware.
  - No Integrations sidebar/landing entry or System Console section is rendered.
  - The `workload_identity_governance` background job scheduler does not schedule runs.
  - Owner-deactivation reconciliation hook is a no-op.
  - Only the additive schema migrations exist (no runtime DB writes).

## Database Migrations

Core only maintains PostgreSQL migrations under `server/channels/db/migrations/postgres/` (MySQL support was previously removed from Mattermost core). Two additive migration pairs were added:

1. `000248_create_workload_identities_tables.{up,down}.sql`:
   - `wi_issuers`
   - `wi_identities`
   - `wi_owners`
   - `wi_auth_methods`
   - `wi_target_bindings`
   - `wi_policies` (seeds the built-in `default-workload-policy` at position `999999`)
   - `wi_activity_events`
   - `wi_replay_jti` (replay cache with expiry index)
   - `wi_issued_tokens`
2. `000249_add_workload_identity_columns.{up,down}.sql`:
   - `bots.useworkloadidentity` (`boolean NOT NULL DEFAULT false`)
   - `incomingwebhooks.useworkloadidentity` (`boolean NOT NULL DEFAULT false`)
   - `useraccesstokens.createat` (`bigint NOT NULL DEFAULT 0`)
   - `useraccesstokens.workloadidentityid` (`varchar(26) NOT NULL DEFAULT ''`)
3. `000250_workload_identity_constraints_and_telemetry.{up,down}.sql`:
   - Partial unique index `idx_wi_target_bindings_unique_webhook` preventing one incoming webhook from being bound to two identities.
   - `wi_target_bindings.legacy_last_used_at` and `wi_target_bindings.federated_last_used_at` for cutover telemetry.
   - Updates untouched `default-workload-policy` to `min_owners: 1` and includes `client_credentials` and `webhook_secret` in `allowed_method_types`.

## Security Model & Decisions Beyond the Prompt

The following decisions were made (and confirmed where security-relevant):

1. **PostgreSQL-only migrations**: Mattermost core only ships `server/channels/db/migrations/postgres/`. No MySQL migration files were added because `migrations/mysql/` does not exist in `origin/master`.
2. **Webhook JWT replay protection vs reuse**:
   - Token exchange (`POST /api/v4/workload_identities/token`) always enforces single-use `jti` replay protection with TTL.
   - Direct incoming webhook presentations (`POST /api/v4/workload_identities/hooks/{binding_id}`) allow reusing a valid JWT until expiry or revocation by default, with a per-policy opt-in `TokenRules.RequireSingleUseWebhookTokens` (default `false`) that enforces single-use `jti` checks for direct webhook calls.
3. **Immediate revocation of direct webhook JWTs on Suspend / End all tokens**:
   - `WorkloadIdentity.TokensRevokedBefore` (epoch milliseconds) is stamped on `Suspend` and `End all tokens`.
   - `Present` (and `Exchange`) refuses any JWT whose `iat` claim is missing or `<= TokensRevokedBefore`, immediately revoking direct webhook presentations alongside exchange-issued bot tokens, adopted static PATs, and bot sessions.
4. **No `/verify` endpoint in core**:
   - External callers use exchanged bot tokens directly against standard Mattermost APIs, so no plugin-style `/verify` route was added to core.
5. **Webhook delivery**:
   - `POST /api/v4/workload_identities/hooks/{binding_id}` validates the bearer JWT via `exchange.Service.Present` and invokes Mattermost's in-process `c.App.HandleIncomingWebhook` directly (no HTTP loopback to `/hooks/{id}`), ensuring `UseWorkloadIdentity: true` webhooks continue to return `401` on `/hooks/{id}` while accepting federated calls on the Caller URL.
6. **Granular permissions**:
   - Added `PermissionManageWorkloadIdentities` (`manage_workload_identities`), granted by default to `system_admin`.
   - Issuers, policies, and full activity log require `manage_workload_identities`.
   - Object-level identity/webhook actions honor `manage_bots` / `create_bot` / `manage_others_bots` and `manage_own_incoming_webhooks` / `manage_others_incoming_webhooks` (as well as `manage_workload_identities`).
7. **Opaque refs & secret hygiene**:
   - Unmanaged webhooks are addressed by HMAC-SHA256 opaque refs keyed from a 256-bit CSPRNG key persisted in the `Systems` table (`workload_identity_webhook_ref_key`) via insert-if-absent so HA nodes share the same key.
   - Managed webhook bindings mask `target_ref` in API views, never render `/hooks/{id}` in the DOM (including on `InstalledIncomingWebhook`), and log only masked IDs in debug webhook logs.
   - External caller errors are strictly opaque (`400 invalid_grant` on `/token`, `401 invalid_token` on `/hooks/{binding_id}`), with detailed reasons written only to the admin Activity Log.
   - All OIDC discovery and JWKS fetches use Mattermost's SSRF-safe HTTP client honoring `ServiceSettings.AllowedUntrustedInternalConnections`.
8. **Expiring token notification exclusion**:
   - `SqlUserAccessTokenStore.GetExpiringTokens` filters `WorkloadIdentityId = ''`, excluding short-lived exchange-issued tokens from `notify_expiring_access_tokens`.

## Deferred / Follow-up Items

- **Playwright execution against live Testcontainers**: The Playwright spec (`e2e-tests/playwright/specs/functional/integrations/workload_identities.spec.ts`) was written following `e2e-tests/playwright/AGENTS.md` conventions, but was not executed locally against a Testcontainers stack in this environment. It should be run in CI's Playwright job.
- **Local `webapp/node_modules` drift**: The local workspace had an older `node_modules` install (`@mattermost/compass-ui@0.1.0-alpha.18` vs `0.1.0-alpha.28` in `package-lock.json`), so `common.tsx` provides a lightweight Compass-styled `SegmentedControl` helper and `workload_identities.test.tsx` includes a virtual mock for `@atlaskit/pragmatic-drag-and-drop/utils/preserve-offset-on-source` (an unrelated transitive import of `admin_definition.tsx`). Once `node_modules` matches `package-lock.json`, CI runs cleanly with or without the virtual mock.
- **Policy reordering drag-and-drop**: Policy priority `position` is supported in the store and API (`PUT /policies/{id}`); drag-and-drop reordering in `PoliciesPage` can be added as a follow-up UI polish.
