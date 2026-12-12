# Cursor Cloud Agent Instructions

These instructions apply to Cursor Cloud Agents after `.cursor/scripts/cloud-agent-start.sh` materializes this file as `.cursor/AGENTS.md`.

## Environment

- Docker must be available. If `docker info` fails, inspect `/tmp/docker-service-start.log` and `/tmp/dockerd.log`; do not assume a snapshot will provide Docker.
- The image includes Go, Node/npm, Docker Compose, and AWS CLI v2.
- Prefer Cursor's multi-repo layout for `mattermost/enterprise` when it is available: sibling repositories such as `/agent/repos/mattermost` and `/agent/repos/enterprise`, matching `server/Makefile`'s default `../../enterprise` path.
- Git-triggered automations start as a single-repo checkout. If enterprise is missing, `cloud-agent-install.sh` clones it with the token scoped by `repositoryDependencies`, preferring an exact like-named branch and falling back to Enterprise's default branch. If that clone lands somewhere other than `../enterprise`, `BUILD_ENTERPRISE_DIR` is written to `server/config.override.mk`, which `server/Makefile` reads before Enterprise detection.
- If `cloud-agent-install.sh` logs `WARNING: plugin hydration failed`, the rest of the environment is fine. Rerun the hydration for that plugin before working in it: `.cursor/scripts/super-env.sh exec <plugin> -- go mod download` (if the plugin has `go.mod`), then `.cursor/scripts/super-env.sh exec <plugin> -- make webapp/node_modules`.

## Running Mattermost

1. Start dependencies:

   ```bash
   cd server
   make start-docker
   ```

2. Start the server:

   ```bash
   cd server
   make run-server
   ```

3. Start the web app in another terminal when UI work needs live verification:

   ```bash
   cd webapp
   make run
   ```

The Mattermost server is expected at `http://localhost:8065`. The webapp dev server commonly uses `http://localhost:9005`.

### Known-good Cloud flow

- In this multi-repo Cloud environment, `mattermost` and `enterprise` are expected to start from `master`, so sibling checkout skew should not need extra handling.
- `server/Makefile`'s `run` target only reaches `run-client` if the server is backgrounded. In Cloud, the reliable combined startup is:

  ```bash
  cd server
  export MM_SERVICESETTINGS_ENABLELOCALMODE=true MM_PLUGINSETTINGS_ENABLEUPLOADS=true MM_SERVICESETTINGS_SITEURL=http://localhost:8065
  ENABLED_DOCKER_SERVICES='postgres redis' RUN_SERVER_IN_BACKGROUND=true make run
  ```

- If you want split terminals instead, use:

  ```bash
  cd server
  export MM_SERVICESETTINGS_ENABLELOCALMODE=true MM_PLUGINSETTINGS_ENABLEUPLOADS=true MM_SERVICESETTINGS_SITEURL=http://localhost:8065
  ENABLED_DOCKER_SERVICES='postgres redis' make run-server
  ```

- `MM_SERVICESETTINGS_ENABLELOCALMODE=true` opens the local mode socket (`/var/tmp/mattermost_local.socket`) that `mmctl --local` and plugin deploys use; it is off by default. `MM_PLUGINSETTINGS_ENABLEUPLOADS=true` lets `make deploy` upload plugin bundles. Plugins such as Agents refuse to start without `MM_SERVICESETTINGS_SITEURL`.

  and then:

  ```bash
  cd webapp
  make run
  ```

- When the server starts and `MM_LICENSE` is present in the environment, the server applies that license automatically. If `MM_LICENSE` is not set, starting the server automatically applies an Entry license, which provides nearly all functionality needed for development.
- When `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` are configured as Cloud Agent secrets, `cloud-agent-start.sh` logs in to Docker Hub and the full default `make start-docker` dependency set can be used without trimming services.
- `ENABLED_DOCKER_SERVICES='postgres redis'` avoids optional local-dev services such as Prometheus, Grafana, Loki, Minio, Azurite, and OpenLDAP. Use this fallback when Docker Hub credentials are unavailable and anonymous pulls hit rate limits.
- If the first-user signup UI is flaky but the server is already healthy, seed local state with `mmctl` and then log in through the browser:

  ```bash
  cd server
  ./bin/mmctl --local user create --email cursor@example.com --username cursoradmin --password Password123! --system-admin --email-verified --disable-welcome-email
  ./bin/mmctl --local team create --name cursorteam --display-name "Cursor Team" --email cursor@example.com
  ```

- A healthy server responds at:

  ```bash
  curl http://127.0.0.1:8065/api/v4/system/ping
  ```

## Super Environment (Mattermost + Plugins)

This repository is the base of a pseudo-monorepo: the same image and hooks can also bring up the core plugins so one agent can change the server, webapp, Enterprise, and plugins together.

- Plugin checkouts live next to this one as `../mattermost-plugin-<name>` (falling back to `$HOME/mattermost-plugin-<name>`). Run `.cursor/scripts/super-env.sh list` to see which are present, their branch, and their Node pin.
- The install hook hydrates every `mattermost-plugin-*` checkout it finds (`go mod download` plus `make webapp/node_modules`, each with the plugin's own `.nvmrc` Node through nvm; the default Node stays on this repo's `.nvmrc`).
- With `CLOUD_AGENT_SUPER_ENV=true`, the install hook also clones every core plugin (`CORE_PLUGIN_SLUGS` in `scripts/cloud-agent-lib.sh`) that is missing, as far as the run's git credentials can read them. Plugins in the multi-repo saved environment are already checked out by Cursor. `CLOUD_AGENT_PLUGINS=playbooks,agents` clones only those. Clones prefer a branch with the same name as this checkout's branch (or `CLOUD_AGENT_PLUGIN_BRANCH`) and fall back to the plugin's default branch.
- To add a plugin mid-run: `CLOUD_AGENT_PLUGINS=<name> CLOUD_AGENT_SKIP_GO_DEPS=true CLOUD_AGENT_SKIP_WEBAPP_DEPS=true CLOUD_AGENT_SKIP_PLAYWRIGHT_DEPS=true bash .cursor/scripts/cloud-agent-install.sh`.
- Clones made by the hook are shallow and single-branch. Run `git fetch --unshallow` or `git remote set-branches origin '*'` in that plugin before work that needs history or other branches. `super-env.sh sync` fast-forwards clean, hook-made clones.

Working in a plugin:

1. Read that plugin's `AGENTS.md` before editing it and follow its conventions. Ignore the plugin's own `.cursor/` instructions here; they describe a standalone environment running a prebuilt Mattermost image, while this environment runs Mattermost from source.
2. Start the server with local mode and plugin uploads enabled (see Running Mattermost).
3. Run plugin commands through the helper so the right Node is on `PATH`:

   ```bash
   .cursor/scripts/super-env.sh exec playbooks -- make test
   .cursor/scripts/super-env.sh deploy playbooks agents   # or: deploy all
   ```

   `deploy` runs the plugin's `make deploy` over the local mode socket with `MM_SERVICESETTINGS_ENABLEDEVELOPER=true`, so only the current platform's binary is built. Set `MM_ADMIN_TOKEN` or `MM_ADMIN_USERNAME`/`MM_ADMIN_PASSWORD` to deploy over HTTP instead.

   If a deployed plugin stays inactive, look for `Unable to activate plugin` in the server log. Some plugins refuse to start until their required settings are set; Google Calendar, for example, needs OAuth credentials and an encryption key. Placeholder values are enough for local development:

   ```bash
   curl -s --unix-socket /var/tmp/mattermost_local.socket -X PUT http://_/api/v4/config/patch \
     -d '{"PluginSettings":{"Plugins":{"com.mattermost.gcal":{"OAuth2ClientId":"placeholder","OAuth2ClientSecret":"placeholder","EncryptionKey":"'"$(openssl rand -hex 16)"'"}}}}' >/dev/null
   curl -s --unix-socket /var/tmp/mattermost_local.socket -X POST http://_/api/v4/plugins/com.mattermost.gcal/enable
   ```

4. For changes that span the plugin API (`server/public`) and a plugin, link the plugin to this checkout:

   ```bash
   .cursor/scripts/super-env.sh link playbooks  # also links server/v8 if the plugin requires it
   .cursor/scripts/super-env.sh deploy playbooks  # builds against the local server/public
   .cursor/scripts/super-env.sh unlink playbooks
   ```

   The link is an out-of-tree `go.work` under `~/.cache/mattermost-super-env/`; nothing is written to the plugin repo, so it can never be committed by accident. Don't change a plugin's `go.mod` to point at the local server. Plugin webapps still use published `@mattermost/*` npm packages.

Cross-repo changes:

- Use the same branch name in every repo you change, and open one PR per repo. Each repo has its own PR template and `AGENTS.md`; follow them. Mention the related PRs in each description.
- Merge order matters when a plugin depends on a new `server/public` API: the server PR lands first, then the plugin bumps its `github.com/mattermost/mattermost/server/public` requirement.

## Translations

- Change only `en.json` (`server/i18n/en.json`, `webapp/channels/src/i18n/en.json`). Never edit another locale's catalog unless you are doing a translation run on a `translations/*` branch, even to remove keys `en.json` dropped or to fix a translation your English change broke. CI fails any other branch that changes one, and the next translation run does both.

## Tests And Setup

- Backend workspace setup is handled by `cd server && make setup-go-work`; never run `go mod tidy` directly.
- Webapp dependencies are installed with `cd webapp && make node_modules`.
- Playwright dependencies are installed with `cd e2e-tests/playwright && npm ci`.
- For full Playwright compose flows, use the existing `e2e-tests` Makefile and scripts. Docker Compose is available in the Cloud Agent image.

### Playwright rolling-upgrade tests

Rolling-upgrade coverage lives in its own CI pipeline (`e2e-tests-playwright-rolling-upgrades.yml`),
not in `e2e-tests-playwright-template.yml`. Locally, only the harness runs, and `upgrade-to` adopts
the stack `upgrade-from` created, so Testcontainers reuse must be on
(`echo testcontainers.reuse.enable=true >> ~/.testcontainers.properties`; see
`e2e-tests/playwright/lib/README.md`):

```bash
cd e2e-tests/playwright
npm run testcontainers:down
MM_LICENSE='<your-license-key>' PW_UPGRADE_FROM_SERVER_IMAGE=mattermostdevelopment/mattermost-enterprise-edition:release-11.9 npm run test:upgrade:from
SERVER_IMAGE=mattermostdevelopment/mattermost-enterprise-edition:master npm run test:upgrade:to
npm run testcontainers:down
```

- `script/resolve_upgrade_matrix.mjs` prints the from-version matrix (`dockerTag`, `isESR`,
  `contextLabel`), or `[]` when none are supported.
- CI runs on release cut and on demand via the workflow's **Run workflow** button — not on merge. A
  PR runs it by enabling `run_rolling_upgrades` on a manual `e2e-tests-ci.yml` dispatch, or
  automatically when it touches the harness.
- The entry workflow calls the template once per from-version. Each worker upgrades, then continues
  into the full suite with no re-preparation, so the suite runs against an upgraded server. One
  commit status per from-version.

## Browser Verification

Use the `computerUse` subagent's desktop (Chrome is preinstalled) for browser automation and screenshots. Prefer verifying UI changes against the running local Mattermost instance before opening or updating a PR.

## Agentic QA (AMQA)

When a PR has CodeRabbit **Change Impact** and **QA Recommendation**, execute those steps — do not rewrite the plan.

@.cursor/qa-playbook.md

1. Read CodeRabbit block in PR body (`## Change Impact`, `**QA Recommendation:**`)
2. Start Mattermost (known-good Cloud flow above)
3. Run each QA Recommendation scenario; capture screenshots per playbook
4. Upload evidence to S3; post links on the PR
5. For 🔴 High impact, file defects with label `agentic-qa` on failure

Trigger via `/qa-verify` on the PR or when `QA/execution` is pending.

## AWS And PR Artifacts

AWS CLI v2 is installed for uploading screenshots or reports. Cloud Agents should receive `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, and `AWS_S3_BUCKET_NAME` as environment variables.

Before uploading, verify credentials with:

```bash
aws sts get-caller-identity
```

- If the configured S3 bucket is public, upload with `aws s3 cp` and share the plain object URL `https://$AWS_S3_BUCKET_NAME.s3.amazonaws.com/<key>` instead of generating a presigned URL.
Do not hardcode AWS credentials or bucket secrets in the repository.
