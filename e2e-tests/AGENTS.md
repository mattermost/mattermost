# AGENTS.md

## Parallelism: 1 worker per server, many servers in parallel

Playwright runs with a single worker per server (`PW_WORKERS` defaults to `1`
in `lib/src/test_config.ts`): tests execute serially against any one server,
never concurrently, since many specs mutate shared server-wide state (feature
flags, config, licenses).

CI parallelizes across jobs instead: each job in the `workers` matrix
(`e2e-tests-playwright-template.yml`) boots its own Testcontainers server and
runs its own single-worker Playwright process (`dispatch-run`), pulling spec
files off a shared queue. The suite runs many servers in parallel, but always
one worker per server -- never multiple workers sharing one server.

Don't use `test.describe.configure({mode: 'parallel'})` or assume two tests in
different files could race: they never do within a job.

## `ensureFeatureFlag`: patched at runtime, restart only as a fallback

`pw.ensureFeatureFlag(flagName, value)` / `pw.ensureFeatureFlag({flagA: true,
flagB: false})` (`lib/src/server/feature_flags.ts`) sets feature flags through
the config API, with no restart. The Testcontainers server boots with a dummy
`MM_SERVICESETTINGS_SPLITKEY` (`SERVER_ENV_BASELINE`), which makes its feature
flags writable. A flag the server still reports unchanged afterwards is pinned
by an `MM_FEATUREFLAGS_*` env var or read only at startup, and the helper falls
back to restarting the server with that env var set. Without a Split key,
the server drops a `patchConfig` on `FeatureFlags`.

- Call it at the top of every test that needs it, inside the test body -- not
  from a bare top-level call or `test.beforeAll()`. `pw` is a test-scoped
  fixture (depends on per-test `page`/`context`) and isn't available in
  `beforeAll`.
- A test needs no cleanup: before the first test of each spec file, the fixture
  puts back the flags a previous file patched (`restoreFeatureFlags`).
- A server restart drops flags patched at runtime: call `ensureFeatureFlag` after the `ensure*()` helpers that restart the
  server (`ensureSiteUrl()`, `ensureMinio()`, `ensureElasticsearch()`, ...), not before.
- Prefer one flag combination per spec file. When the server already matches,
  the call is a no-op. A test that needs a different combination can patch it
  itself, but a flag that falls back to a restart costs one per change, so give
  such a test its own file. See
  `specs/functional/channels/categories/managed_categories_flag_off.spec.ts`
  and
  `specs/functional/system_console/global_attributes/global_attributes_listing_classification_markings.spec.ts`.

- Before the first test of each spec file, the test fixture restarts the server
  with the env a fresh boot gets (`ensureDefaultServerEnv`), dropping every
  `MM_*` var an earlier file set (feature flags, `ensureMinio()`,
  `ensureOpensearch()`, ...), so a spec only sees what it requests itself. Don't
  rely on leftovers. Consecutive files that request the same non-default env each
  pay a restart to clear and set it.

This is enforced by review, not tooling.

## Server config between tests

Before every test, the `resetConfigAndRoles` auto fixture
(`lib/src/test_fixture.ts`) re-applies the on-prem config patch from
`getOnPremServerConfigPatch()` (`lib/src/server/default_config.ts`) and resets
roles (except when the upgrade-path project is selected). Settings in that
patch need no `afterEach` restore. If a test changes any other setting, restore
the value it found, not a hardcoded default, even when an `ensure*()` helper
also sets it: those helpers set only what their feature needs and do not undo
what earlier tests changed. For settings that can lock out the
admin, call the `restore()` returned by `patchConfig()` in a `finally` block.

## `ensurePhase2MigrationCompleted`: only for specs that use schemes

The server is ready once `/api/v4/system/ping` answers; the permissions migration
(`lib/src/server/migrations.ts`) is not waited for at boot. Scheme endpoints
(`createScheme`, `updateTeamScheme`, ...) return 501 until it finishes, so a spec
that calls them runs `await pw.ensurePhase2MigrationCompleted()` first. It starts
the migration through `mmctl --local` instead of waiting for the server's 60s
scheduler.

## Licensing

Use `await pw.skipIfNoLicense()` to skip a test when the server has no
license.

When a test needs a license, call `await pw.ensureLicense()` and then
`await pw.skipIfNoLicense()`. Change shared licensing behaviour in
`ensureLicense()` itself, not in individual specs.

An unlicensed server refuses new users once it has 250 active ones
(`ERROR_SAFETY_LIMITS_EXCEEDED`, `maxUsersHardLimit` in
`server/channels/app/limits.go`); deactivated users don't count. Every test
creates users, so the `unlicensed` project would hit that limit as it grows.
After each test, the fixture runs `keepActiveUsersBelowLimit()`
(`lib/src/server/user_limit.ts`): once 150 users are active it deactivates the
rest except the admin (and any user the server won't deactivate, such as an
LDAP-managed one), and it warns when 200 or more stay active. It does nothing
on a licensed server. Don't create users outside the helpers that the sweep
covers, and don't rely on a user from an earlier test.

## Helpers and tooling

- Call `setupFileServer()` at describe scope and capture its URL in
  `.then((url) => { ... })`. It registers its own
  `test.beforeAll`/`test.afterAll` and resolves before any test runs.
- When bumping `@playwright/test`, set the `mcr.microsoft.com/playwright` image
  tag in `e2e-tests/README.md` to the latest published image for the
  same minor version. It need not match the npm patch version.
