# @mattermost/playwright-lib

A comprehensive end-to-end testing library for Mattermost web, desktop and plugin applications using Playwright.

## Overview

This library provides:

- Pre-built page objects and components for common Mattermost UI elements
- Server configuration and initialization utilities
- Test fixtures and helpers
- Visual testing support with Percy integration
- Accessibility testing support with [axe-core](https://github.com/dequelabs/axe-core)
- Browser notification mocking
- File handling utilities
- Common test actions and assertions

## Installation

```bash
npm install @mattermost/playwright-lib
```

### Peer Dependencies

This library requires `@playwright/test` version 1.55.0 or higher:

```bash
npm install @playwright/test@^1.55.0
```

## Usage

Basic example of logging in and posting a message:

```typescript
import {test, expect} from '@mattermost/playwright-lib';

test('user can post message', async ({pw}) => {
    // # Create and login a new user
    const {user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);

    // # Navigate and post a message
    await channelsPage.goto();
    const message = 'Hello World!';
    await channelsPage.postMessage(message);

    // * Verify message appears
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost).toHaveText(message);
});
```

## Key Components

### Page Objects

Ready-to-use page objects for common Mattermost pages:

- Login
- Signup
- Channels
- System Console
- And more...

### UI Components

Reusable component objects for UI elements:

- Headers
- Posts
- Menus
- Modals
- And more...

### Test Utilities

Helper functions for common testing needs:

- Server setup and configuration
- User/team creation
- File handling
- Visual testing
- And more...

Global setup leaves only the plugins a fresh install has active (Calls, Playbooks, Agents, NPS) and
deactivates the rest, so a plugin one spec enabled cannot alter the webapp for the next one — the
demo plugin, for instance, replaces the attachment button with its own upload menu. A spec needing
another plugin enables it itself with `pw.installAndEnablePlugin()` or `pw.ensurePluginsLoaded()`.
`PW_ENSURE_PLUGINS_INSTALLED` is honoured and left active.

## Configuration

The library can be configured via optional environment variables:

### Environment Variables

All environment variables are optional with sensible defaults.

#### Server Configuration

| Variable                      | Description                                | Default                          |
| ----------------------------- | ------------------------------------------ | -------------------------------- |
| `PW_BASE_URL`                 | Server URL                                 | `http://localhost:8065`          |
| `PW_ADMIN_USERNAME`           | Admin username                             | `sysadmin`                       |
| `PW_ADMIN_PASSWORD`           | Admin password                             | `Sys@dmin-sample1`               |
| `PW_ADMIN_EMAIL`              | Admin email                                | `sysadmin@sample.mattermost.com` |
| `PW_ENSURE_PLUGINS_INSTALLED` | Comma-separated list of plugins to install | `[]`                             |
| `PW_RESET_BEFORE_TEST`        | Reset server before test                   | `false`                          |
| `PW_SMTP_URL`                 | Inbucket HTTP API URL                      | `http://localhost:9001`          |

#### High Availability Cluster Settings

| Variable                   | Description             | Default          |
| -------------------------- | ----------------------- | ---------------- |
| `PW_HA_CLUSTER_ENABLED`    | Enable HA cluster       | `false`          |
| `PW_HA_CLUSTER_NODE_COUNT` | Number of cluster nodes | `2`              |
| `PW_HA_CLUSTER_NAME`       | Cluster name            | `mm_dev_cluster` |

#### Push Notifications

| Variable                      | Description                  | Default                            |
| ----------------------------- | ---------------------------- | ---------------------------------- |
| `PW_PUSH_NOTIFICATION_SERVER` | Push notification server URL | `https://push-test.mattermost.com` |

#### Playwright Settings

| Variable      | Description                     | Default |
| ------------- | ------------------------------- | ------- |
| `PW_HEADLESS` | Run tests headless              | `true`  |
| `PW_SLOWMO`   | Add delay between actions in ms | `0`     |
| `PW_WORKERS`  | Number of parallel workers      | `1`     |

#### Visual Testing

| Variable             | Description                 | Default |
| -------------------- | --------------------------- | ------- |
| `PW_SNAPSHOT_ENABLE` | Enable snapshot testing     | `false` |
| `PW_PERCY_ENABLE`    | Enable Percy visual testing | `false` |

#### CI Settings

| Variable | Description                          | Default |
| -------- | ------------------------------------ | ------- |
| `CI`     | Set automatically in CI environments | N/A     |

#### Licensing

- `pw.ensureLicense()` / `pw.skipIfNoLicense()`: require or skip on a licensed server (see `AGENTS.md`).
- `pw.requireUnlicensedServer()`: for specs under `specs/functional/unlicensed`. Fails (not skips) when the server reports a
  license, telling you to run with `PW_SERVER_LICENSE=none --project=unlicensed`. That mode boots the server
  unlicensed from the start (`MM_LICENSE=''` and `MM_FEATUREFLAGS_ENABLEMATTERMOSTENTRY=false`, part of the default
  boot env, so no spec file restarts it back to a licensed server). In it `pw.removeLicense()`, `pw.restoreLicense()`
  and the `@license_removal` safety net do nothing and `pw.ensureLicense()` skips the test. A spec that only needs
  an unlicensed server belongs in `specs/functional/unlicensed`, not behind `removeLicense()`.
- `pw.removeLicense()` / `pw.restoreLicense()`: for specs that toggle the license mid-test. Remove the license in the
  test and put it back in a `finally` block. Restoring only works when the license is in the `MM_LICENSE` env var under
  Testcontainers: `restoreLicense()` restarts the server, which reloads the license from `MM_LICENSE` (no trial
  request, no other source). Without both, `removeLicense()` skips the test and leaves the license untouched, so a
  spec never leaves the server unlicensed. Tag such specs with the literal `'@license_removal'` (not a constant: the dispatcher reads tag strings) so CI runs
  them last: `--grep @license_removal` selects them and `--grep-invert @license_removal` the rest.

```ts
test('no license', {tag: ['@system_console', '@license_removal']}, async ({pw}) => {
    try {
        await pw.removeLicense();
        // ...
    } finally {
        await pw.restoreLicense();
    }
});
```

Specs that change a server-wide setting that could lock the admin out or break the specs after them if left behind
carry a tag for that kind of change, as a literal string (the dispatcher reads tag strings, not constants):

| Tag                              | Change                                    |
| -------------------------------- | ----------------------------------------- |
| `'@domain_restriction'`          | Team creation restricted to email domains |
| `'@email_verification_required'` | Email verification required to log in     |
| `'@signin_restriction'`          | Sign-in by username or email turned off   |
| `'@mfa_enforcement'`             | Multi-factor authentication enforced      |
| `'@license_removal'`             | License removed                           |

CI dispatches them after every other spec, in the order of the table (`playwright-sort-last` in the dispatch
workflows lists the same tags in the same order, and the dispatcher runs one group per tag in list order), so the
change that can do the most damage if its restore fails runs last. A new kind of change gets its own tag and a place
in that order. After every test carrying one of the settings tags, the `destructiveSafetyNet` fixture restores the
lockout-risk settings through `mmctl --local`, and after a `'@license_removal'` test it puts the license back from
`MM_LICENSE`, whether the test passed, failed or threw. Restore what the test changed in a `finally` block as well:
settings the admin can no longer reach through the API (for example server-wide MFA enforcement) must be set and
restored with `runMmctlLocal`, only around the step that needs them.

#### Mock servers

`lib/src/mock_servers/` holds the small Node servers a test process starts on the host, for things the Mattermost
server (in its container) or the browser must call. Each has its own folder with a plain CommonJS `server.js` and an
`index.ts` that starts it through `forkMockServer()` (`launcher.ts`): the script reads `PORT` (0 picks a free one) and
reports it over IPC. The Mattermost container reaches them at the Docker host address (`hostServerHost()`). Run one by
hand with `npm run start:file-server-mock`, `start:libretranslate-mock` or `start:webhook-mock`.

| Folder            | Start with                                             | What it is                                                                                  |
| ----------------- | ------------------------------------------------------ | ------------------------------------------------------------------------------------------- |
| `file_server/`    | `setupFileServer()` (describe scope; uses `beforeAll`) | Serves `e2e-tests/asset`, for link previews and Markdown images                             |
| `libretranslate/` | `setupLibreTranslateMockServer()` (same pattern)       | Mock of the LibreTranslate API, for autotranslation; returns the URL to set as the provider |
| `webhook/`        | `pw.requireWebhook(request)`; started once per worker  | Interactive messages, dialogs, slash command, outgoing webhook and OAuth callbacks          |

To add one, copy a folder: a `server.js` that honours `PORT` and posts `{type: 'listening', port}`, and an `index.ts`
that calls `forkMockServer()`. The build copies the scripts to `dist` (see `rollup.config.js`: one target per folder).

#### Webhook test server

`await pw.requireWebhook(request)` skips the test unless the webhook test server (interactive messages, dialogs, slash
command callbacks) is reachable, then points it at the server under test. Testcontainers runs start it themselves with
`setupWebhookServer()` as a Node process on the host (one per Playwright worker, like `setupFileServer()`), so it needs
no container or npm packages; the Mattermost container reaches it at the Docker host address
(`testConfig.webhookInternalUrl`). To use an external instance instead, set `PW_WEBHOOK_BASE_URL`.

Helpers over the webhook test server and the server's webhook endpoints, all exported from the library:

- `postIncomingWebhook(hookIdOrUrl, payload)` POSTs to an incoming webhook (hook id or full URL) and returns the raw
  `Response`; `sendIncomingWebhook(...)` does the same but throws unless the server accepted it.
- `outgoingWebhookCallbackUrl(query?)` and `sendMessageToChannelUrl(channelId, query?)` build the webhook test server endpoint URLs
  (as reachable from the Mattermost server) for outgoing webhooks and slash commands.

#### Config helpers

- `patchConfigWithRestore(client, patch)` / `withPatchedConfig(client, patch, run)` patch the config and put back the
  values found. `disableCollapsedThreads(client)` is the same for turning collapsed reply threads off.
- `restoreConfigSectionsAfterEach(['ServiceSettings', ...])` registers `beforeEach`/`afterEach` hooks (call it at file
  or describe scope) that snapshot whole config sections and write them back, for specs that change settings through
  the System Console UI.

#### API clients

Server REST calls go through the Mattermost client (`adminClient`/`userClient` from `pw.initSetup()`, `pw.makeClient`,
`PlaywrightClient4`); use raw HTTP only for what the client has no method for, or to intercept/mock a request.
`makeTokenClient(token)` returns a client authenticated with a personal access token (user or bot), for requests that
must not use a login session. `PlaywrightClient4` also adds `getGroupSyncable`, `triggerNotifyAdminPosts`,
`permanentDeleteUser`, `permanentDeletePost`, `addPropertyFieldOptions` and assign/unassign access control policy methods that tolerate the endpoints' empty response body.

#### UI helpers

- `getDayPickerDayCell(container, dayOfMonth)` and `goToDisplayedMonth(container, date)` drive a react-day-picker
  calendar; `hexToRgb('#rrggbb')` converts a color for `toHaveCSS` assertions; `getScrollTop(page, selector)`
  returns an element's `scrollTop`; `optionId(field, name)` returns the id of a (multi)select property field option.
- `trackCreatedTeams()` (call at file scope) registers an `afterEach` that deletes tracked teams and returns
  `initSetupTracked(pw)` (`pw.initSetup()` plus tracking) and `trackTeam(teamId)`.
- `ChannelsPage` wraps multi-step post and search flows: `pinPost(post)` / `unpinPost(post)`,
  `openForwardModal(post)` / `expectForwardedLink(postId)`, and `submitSearch(query)` /
  `expectSearchResult(text, query?)` (re-runs the search until the result shows up).

#### Testcontainers

Selects `testcontainers` mode — Playwright brings up the server + dependencies itself via [Testcontainers](https://node.testcontainers.org/) — instead of the `external` mode default, which expects a server already running at `PW_BASE_URL`.

| Variable                             | Description                                                                                                                                                                                                                                                                                                                                                                        | Default                                                      |
| ------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------ |
| `PW_USE_TESTCONTAINERS`              | Selects `testcontainers` mode                                                                                                                                                                                                                                                                                                                                                      | `false`                                                      |
| `PW_TESTCONTAINERS_SERVICES`         | Comma-separated additional services to start (`openldap`, `keycloak`, `elasticsearch`, `opensearch`, `minio`, `azurite`, `nginx`); set to an empty string to start none                                                                                                                                                                                                            | `minio,openldap,keycloak,elasticsearch,nginx`                |
| `PW_TESTCONTAINERS_REUSE`            | Reuse containers across repeated local runs instead of recreating them; tear down with `npm run testcontainers:down` (requires `testcontainers.reuse.enable=true` in `~/.testcontainers.properties`)                                                                                                                                                                               | `true`                                                       |
| `PW_TESTCONTAINERS_CONTAINER_RUNNER` | Set when the Playwright process itself runs inside a Docker container (e.g. CI), to join it to the Testcontainers network                                                                                                                                                                                                                                                          | `false`                                                      |
| `SERVER_IMAGE`                       | Prebuilt Mattermost server image `testcontainers` mode starts — also the upgrade tests' to-image                                                                                                                                                                                                                                                                                   | `mattermostdevelopment/mattermost-enterprise-edition:master` |
| `PW_UPGRADE_FROM_SERVER_IMAGE`       | Older server image `test:upgrade:from` boots fresh on — use a `release-X.Y` tag (see `script/resolve_upgrade_matrix.mjs`). Required; if `.env.testcontainers` already exists, run `npm run testcontainers:down` first                                                                                                                                                              | none — required for `--project=upgrade-from`                 |
| `MM_ENV`                             | Comma-separated `KEY=VALUE` server config overrides, merged over the test baseline                                                                                                                                                                                                                                                                                                 | none                                                         |
| `PW_LDAP_HOST` / `PW_LDAP_PORT`      | OpenLDAP host/port (only used when `openldap` is started)                                                                                                                                                                                                                                                                                                                          | `localhost` / `389`                                          |
| `PW_KEYCLOAK_URL`                    | Keycloak URL (only used when `keycloak` is started)                                                                                                                                                                                                                                                                                                                                | `http://localhost:8484`                                      |
| `PW_ELASTICSEARCH_URL`               | Elasticsearch URL (only used when `elasticsearch` is started)                                                                                                                                                                                                                                                                                                                      | `http://localhost:9200`                                      |
| `PW_OPENSEARCH_URL`                  | OpenSearch URL (only used when `opensearch` is started)                                                                                                                                                                                                                                                                                                                            | `http://localhost:9201`                                      |
| `PW_MINIO_URL`                       | Minio URL (only used when `minio` is started)                                                                                                                                                                                                                                                                                                                                      | `http://localhost:9000`                                      |
| `PW_AZURITE_URL`                     | Azurite URL (only used when `azurite` is started)                                                                                                                                                                                                                                                                                                                                  | `http://localhost:10000`                                     |
| `PW_NGINX_URL`                       | Nginx reverse-proxy URL fronting the server (only used when `nginx` is started)                                                                                                                                                                                                                                                                                                    | `http://localhost:8057`                                      |
| `PW_SERVER_SSL`                      | Serve the nginx proxy over HTTPS (devcert-issued locally-trusted cert, falling back to self-signed) instead of plain HTTP                                                                                                                                                                                                                                                          | `false`                                                      |
| `PW_SERVER_DEPLOY`                   | Deployment topology to boot the server as: unset (a typical single-node server), `subpath` (boots directly with SiteURL under the nginx proxy's subpath — every other test sharing this server would also see the prefix, so use it only for a run dedicated entirely to subpath specs, e.g. standalone `--project subpath`), or `ha` (defaults `PW_HA_CLUSTER_ENABLED` to `true`) | (empty)                                                      |
| `PW_SERVER_LICENSE`                  | Server license to boot with: unset (whatever `MM_LICENSE` provides) or `none` (boots unlicensed from the start, even when `MM_LICENSE` is set; for `--project=unlicensed`)                                                                                                                                                                                                         | unset                                                        |

In `testcontainers` mode, these host/port defaults above are never actually used — Testcontainers assigns its own dynamic port or network alias per run for every one of these services, so a `testcontainers`-mode run can never collide with a same-machine `external`-mode session using the fixed defaults above.

The one exception is the **Mattermost server container itself**, which publishes to a **fixed host port, `8055`** (`MATTERMOST_FIXED_HOST_PORT` in `lib/src/containers/constants.ts`) rather than a dynamic one. This is deliberately not `8065` (the `external`-mode/`PW_BASE_URL` default above), so a `testcontainers`-mode run still doesn't collide with a locally-run dev server on the same machine. The fixed port exists so `testConfig.baseURL` stays stable across a `restartMattermostContainer()` call — some settings (e.g. `ServiceSettings.SiteURL`, via `pw.ensureSiteUrl()`) depend on that stability to converge at all; a dynamic port would go stale the instant a restart replaced the container. This assumes one Mattermost `testcontainers` stack per host at a time (already true of `PW_TESTCONTAINERS_REUSE`'s single-stack model); CI runs each matrix job on its own isolated runner, so it doesn't collide there either.

Starting the stack, restarting the server and the global setup run under a lock (`.testcontainers.lock`, ignored by git). A second invocation started while the first is still booting waits, then reuses the stack and admin the first one set up, instead of fighting for port `8055` or wiping the server's data directory. It waits at most 2 minutes, and takes over a lock whose owner has exited or stopped refreshing it. Before each server start, leftover containers from a failed attempt are removed and the host port is awaited until it is free. A server of this stack that is still running but no longer recorded in `.env.testcontainers`, which an interrupted run can leave behind (the worker is killed without cleanup), is removed at the next start and at teardown. If something else holds the port, the run fails right away and names the holder.

Tear a reused stack down explicitly with `npm run testcontainers:down` (from the `e2e-tests/` package).

## Accessibility Testing

The library includes built-in accessibility testing using [axe-core](https://github.com/dequelabs/axe-core):

```typescript
import {test, expect} from '@mattermost/playwright-lib';

test('verify login page accessibility', async ({page, axe}) => {
    // # Navigate to login page
    await page.goto('/login');

    // # Run accessibility scan
    const results = await axe.builder(page).analyze();

    // * Verify no accessibility violations
    expect(results.violations).toHaveLength(0);
});
```

The axe-core integration:

- Runs WCAG 2.0 Level A & AA rules by default
- Provides detailed violation reports
- Supports rule customization
- Can be configured per-test or globally

## Visual Testing

The library supports visual testing through [Playwright's built-in visual comparisons](https://playwright.dev/docs/test-snapshots) and [Percy](https://www.browserstack.com/percy) integration:

```typescript
import {test, expect} from '@mattermost/playwright-lib';

test('verify channel header appearance', async ({pw, browserName, viewport}, testInfo) => {
    // # Setup and login
    const {user} = await pw.initSetup();
    const {page, channelsPage} = await pw.testBrowser.login(user);

    // # Navigate and prepare page
    await channelsPage.goto();
    await expect(channelsPage.appBar.playbooksIcon).toBeVisible();
    await pw.hideDynamicChannelsContent(page);

    // * Take and verify snapshot
    await pw.matchSnapshot(testInfo, {page, browserName, viewport});
});
```

## Browser Notifications

Mock and verify browser notifications:

```typescript
import {test, expect} from '@mattermost/playwright-lib';

test('verify notification on mention', async ({pw}) => {
    // # Setup users and team
    const {team, adminUser, user} = await pw.initSetup();

    // # Setup admin browser with notifications
    const {page: adminPage, channelsPage: adminChannelsPage} = await pw.testBrowser.login(adminUser);
    await adminChannelsPage.goto(team.name, 'town-square');
    await pw.stubNotification(adminPage, 'granted');

    // # Setup user browser and post mention
    const {channelsPage: userChannelsPage} = await pw.testBrowser.login(user);
    await userChannelsPage.goto(team.name, 'off-topic');
    await userChannelsPage.postMessage(`@ALL good morning, ${team.name}!`);

    // * Verify notification received
    const notifications = await pw.waitForNotification(adminPage);
    expect(notifications.length).toBe(1);
});
```

## Contributing

See [CONTRIBUTING.md](https://github.com/mattermost/mattermost/blob/master/CONTRIBUTING.md) for development setup and guidelines.

## License

See [LICENSE.txt](https://github.com/mattermost/mattermost/blob/master/LICENSE.txt) for license information.
