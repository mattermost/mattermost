# E2E Test Pipelines

Three automated E2E test pipelines cover different stages of the development lifecycle.

## Pipelines

| Pipeline | Trigger | Editions Tested | Image Source |
|----------|---------|----------------|--------------|
| **PR** (`e2e-tests-ci.yml`) | Argo Events on `Enterprise CI/docker-image` status | enterprise | `mattermostdevelopment/**` |
| **Merge to master/release** (`e2e-tests-on-merge.yml`) | Platform delivery after docker build (`delivery-platform/.github/workflows/mattermost-platform-delivery.yaml`) | enterprise, fips | `mattermostdevelopment/**` |
| **Release cut** (`e2e-tests-on-release.yml`) | Platform release after docker build (`delivery-platform/.github/workflows/release-mattermost-platform.yml`) | enterprise, fips, team (future) | `mattermost/**` |

All pipelines follow the **smoke-then-full** pattern: smoke tests run first, full tests only run if smoke passes.

Each pipeline also runs the [unlicensed lane](#unlicensed-lane) beside the licensed suite: the specs in
`e2e-tests/specs/functional/unlicensed` on an enterprise server booted without a license. It is always on for master and release cuts,
and on a PR only when those specs change.

## Workflow Files

```
.github/workflows/
├── e2e-tests-ci.yml                       # PR orchestrator
├── e2e-tests-on-merge.yml                 # Merge orchestrator (master/release branches)
├── e2e-tests-on-release.yml               # Release cut orchestrator
├── server-image-check.yml                 # Gate: one edition's server image is on Docker Hub (not part of E2E)
├── e2e-tests-playwright.yml               # Shared wrapper: calls the playwright template
├── e2e-tests-playwright-unlicensed.yml    # Unlicensed lane: counts the specs, calls the wrapper (also runnable by hand)
├── e2e-tests-playwright-rolling-upgrades.yml           # resolves the from-version matrix, calls the template per version
├── e2e-tests-playwright-template.yml      # playwright + test-system-io dispatch
├── e2e-tests-lane-result.yml              # status, triage, webhook and gate for one lane (called last by the templates)
└── e2e-tests-playwright-rolling-upgrades-template.yml  # one from-version: upgrade-from/to, then dispatch on the upgraded server
```

### Call hierarchy

```
e2e-tests-ci.yml ─────────────────┐
e2e-tests-on-merge.yml ───────────┤──► e2e-tests-playwright.yml ─► e2e-tests-playwright-template.yml
e2e-tests-on-release.yml ─────────┘    │                          └► e2e-tests-playwright-rolling-upgrades.yml
        │                              │
        └─► e2e-tests-playwright-unlicensed.yml ─► e2e-tests-playwright.yml (same wrapper, project `unlicensed`)
                                       │                               └► e2e-tests-playwright-rolling-upgrades-template.yml
                                       │                                  (once per resolved from-version)
```

`e2e-tests-playwright-rolling-upgrades.yml` is also directly runnable from the Actions UI, so it has no caller in that case.

Before any of this, each orchestrator runs `server-image-check.yml` once per edition it tests, as the jobs `server-image-enterprise` and `server-image-fips`, and every lane of an edition `needs` that edition's job (rolling-upgrade lanes through their Playwright lane). See [Server image check](#server-image-check).

---

## Workflow Architecture

The template splits into five jobs — `prepare-run`, `prep-deps`, `dispatch-begin`, `workers` (matrix), and `report` — and pushes spec-level execution to [Test System IO](https://github.com/mattermost/mattermost-test-system-io) so workers stay thin and identical.

```
┌──────────────────────────────────────────────────────────────────────────┐
│  Template: e2e-tests-playwright-template.yml                             │
│                                                                            │
│   ┌───────────────────┐                ┌──────────────────────────────┐   │
│   │ prepare-run       │                │ prep-deps                    │   │
│   │ (1 runner)        │    parallel    │ (1 runner)                   │   │
│   │                   │ ◄────────────► │                              │   │
│   │ • build workers   │                │                              │   │
│   │   matrix [1..N]   │                │                              │   │
│   │ • compute commit  │                │                              │   │
│   │   status context  │                │                              │   │
│   │ • emit composite  │                │ Playwright:                  │   │
│   │   identity        │                │   • webapp/platform/{client, │   │
│   │                   │                │       types}/{lib,node_mod}  │   │
│   │                   │                │   • e2e-tests/node_modules   │   │
│   │                   │                │   • e2e-tests/lib/dist       │   │
│   │                   │                │   • ~/.cache/ms-playwright   │   │
│   │                   │                │     (chromium only)          │   │
│   │                   │                │                              │   │
│   │                   │                │   → saved to actions/cache   │   │
│   └─────────┬─────────┘                └───────────────┬──────────────┘   │
│             │                                          │                  │
│             │                                          ▼                  │
│             │                          ┌──────────────────────────────┐  │
│             │                          │ dispatch-begin               │  │
│             │                          │ • register run with          │  │
│             │                          │   Test System IO             │  │
│             │                          │ • runs immediately before    │  │
│             │                          │   workers to minimise the    │  │
│             │                          │   inactivity-timeout window  │  │
│             │                          └───────────────┬──────────────┘  │
│             │                                          │                  │
│             └────────────────────┬─────────────────────┘                  │
│                                  ▼                                        │
│   ┌─────────────────────────────────────────────────────────────────┐    │
│   │ workers  (matrix, fail-fast: false)                             │    │
│   │   Playwright full: N=10                                │    │
│   │                                                                 │    │
│   │   each worker, in parallel:                                     │    │
│   │     1. sparse-checkout actions + full checkout-repo             │    │
│   │     2. setup-node                                                │    │
│   │     3. restore caches  ◄─── actions/cache (from prep-deps)      │    │
│   │        (fail-on-cache-miss: true)                               │    │
│   │     4. cloud-init + start-server  (docker compose stack)        │    │
│   │     5. prepare-playwright (run setup project)           │    │
│   │     6. dispatch-run  ──────────────────────────────────┐        │    │
│   │        (pulls specs from Test System IO, runs locally,  │       │    │
│   │         posts result, loops until queue is empty)       │       │    │
│   │     7. cloud-teardown                                   │       │    │
│   └────────────────────┬────────────────────────────────────┼───────┘    │
│                        │                                    │            │
│                        ▼                                    │            │
│   ┌─────────────────────────────────────────────────┐       │            │
│   │ report                                           │       │            │
│   │ • pull aggregated results from Test System IO    │  ◄────┘            │
│   │ • post commit status                             │                    │
│   │ • send webhook notification                      │                    │
│   └─────────────────────────────────────────────────┘                    │
└────────────────────────────────────────────────────────────────────────┬─┘
                                                                          │
                                              ┌───────────────────────────▼───┐
                                              │ Test System IO (external)     │
                                              │ • spec-level dispatch         │
                                              │ • result aggregation          │
                                              │ • retry orchestration         │
                                              └───────────────────────────────┘
```

### Key properties

- **Spec-level vs. job-level parallelism.** The matrix sizes the runner pool; Test System IO does the spec assignment. Slow specs don't block a worker — fast workers keep pulling the next spec from the queue.
- **Cache-only workers.** `prep-deps` installs once per workflow run and saves to `actions/cache`. Every worker restores with `fail-on-cache-miss: true` and runs zero `npm ci`. Eliminates the 40-way `EEXIST/ENOENT` race in npm's shared cacache writer.
- **dispatch-begin runs late.** It depends on `prep-deps` so the gap between Test System IO run registration and the first worker calling `dispatch-run` is just per-worker setup (~3–5 min). Registering earlier risks the run timing out before any worker checks in, bulk-failing every spec.
- **No image wait in the templates.** The templates assume the server image exists; the orchestrators check it first (see [Server image check](#server-image-check)).
- **Playwright slim slice.** Playwright only consumes `@mattermost/client` and `@mattermost/types` from webapp, so prep-deps caches just those two packages' built `lib/` and `node_modules` (~10–30 MB) instead of the full `webapp/node_modules` tree (~1–2 GB).
- **Browser/binary caches.** Playwright caches `~/.cache/ms-playwright` (chromium only), keyed on the framework's lockfile so it invalidates on version bumps.
- **No retry plumbing in the template.** Test System IO handles per-spec retries; the workflow only sees aggregated results.

### Spec cap and queue order

Only the enterprise run executes the whole suite (70 workers). The FIPS, subpath and rolling-upgrade runs cap
themselves at `max_specs: "100"` on 10 workers, and Test System IO's `dispatch-begin` picks the specs:

- **Rotation.** `playwright-select-mode` defaults to `rotate`. The specs are put in a fixed hash order and cut into
  windows of 100; window `index mod K` runs, so every spec runs once per `K` runs. The counter (`playwright-select-index`)
  is the PR number on a pull request and `git rev-list --count <sha>` on master and release branches (the `ci/select-specs`
  step in the template). Re-running a commit or pushing to the same PR keeps the same window. Every rolling-upgrade
  from-version of one run uses the same window.
- **Always included.** Specs the change adds, renames or modifies, so new and edited coverage is not rotated out of its own
  run: on a PR they come from the base repository's API, and on a merge to master or a release branch from the merged commit
  against its first parent (the whole PR when it was squashed or merged). A release cut has no merged commit to diff, so it
  only rotates. Added or renamed specs come first and at most a quarter of the cap (25) is taken, the rest come through the
  rotation. For the subpath run the `specs/functional/subpath/` specs are always included too. They count against the 100. The unlicensed run passes `include_specs`
  (`specs/functional/unlicensed/**`) with a cap equal to that folder's spec count, so it queues only those specs.
- **Order.** `duration-base-branch` is off; tags decide the queue, and the action reads literal tag strings (`{tag: ['@ldap']}`),
  so specs write the tag, not a constant. A capped run can leave tagged specs out unless the window picks them.
  - **First** (`playwright-sort-first`), one group per tag in list order: `@bulk_index` (the Elasticsearch bulk index covers
    all data on the server), `@compliance_export`, `@elasticsearch`, `@ldap_group`, `@ldap`. These work against a shared
    service (Elasticsearch, LDAP, the export jobs), so they run before anything else changes the server.
  - **Last** (`playwright-sort-last`), least disruptive first: `@plugins_uninstall`, `@mfa`, `@domain_restriction`,
    `@email_verification_required`, `@signin_restriction`, `@mfa_enforcement`, `@restrict_system_admin`, `@license_removal`.
    They change a server-wide setting that could lock the admin out or break later specs, or remove a plugin or the
    license, so each kind has its own tag. Each of those tests also has its settings restored after it, pass or fail
    (`e2e-tests/lib/README.md`).
  - A spec may not carry a first and a last tag: `dispatch-begin` fails the run when one does.
- **Excluded specs.** `dispatch-begin` lists every spec file of the repo, whatever the project, so the template passes
  `playwright-exclude-specs`: the enterprise and FIPS runs and rolling upgrades drop `specs/functional/subpath/**` and
  `specs/functional/unlicensed/**`, and the subpath run drops `specs/functional/unlicensed/**`. Those specs are never
  registered, so they cannot show up as skipped, and they do not count against `max_specs`. The unlicensed lane keeps its
  own folder through `include_specs` and the cap.
- **Report link.** A failed lane keeps its test-system-io report as the status link: `e2e-tests-lane-result.yml` passes
  it to the triage step as `report-url`, so triage changes the status text and not its link.

### Unlicensed lane

The licensed suite cannot cover specs that need a server with no license (the Entry-style features, license-gated
screens, what an unlicensed admin sees): its servers always carry `MM_LICENSE`. They live in their own folder and run
in their own lane.

- **Folder and project.** `e2e-tests/specs/functional/unlicensed/` holds only unlicensed specs. They run under the Playwright project
  `unlicensed`; the `chrome`, `firefox` and `ipad` projects ignore the folder, so the licensed suite never queues them.
- **License mode.** `PW_SERVER_LICENSE=none` makes Testcontainers boot the enterprise image unlicensed (`MM_LICENSE` empty,
  Entry flag off). The lane runs on the enterprise image (`mattermost-enterprise-edition`), and no license secret is
  passed to it: `e2e-tests-playwright-unlicensed.yml` declares no `MM_LICENSE` secret, and the template blanks `MM_LICENSE` and exports
  `PW_SERVER_LICENSE` whenever its `server_license` input is `none`.
- **Workflow.** `e2e-tests-playwright-unlicensed.yml` has `workflow_dispatch` (`server_image_tag` default `master`,
  `server_image_repo`, `commit_sha` default the ref's HEAD, `pr_number`) and `workflow_call`. Its `plan` job counts the
  `*.spec.ts` files under `e2e-tests/specs/functional/unlicensed` at the tested commit (zero skips the lane, as on a release
  branch cut before the folder existed). Its second job calls `e2e-tests-playwright.yml` with `playwright_project: unlicensed`,
  `server_license: none`, `server_edition: enterprise`, `workers: 5`, `include_specs: specs/functional/unlicensed/**` and
  `max_specs` equal to the count. It neither rotates nor caps the main suite.
- **Queue.** Test System IO's `dispatch-begin` lists every spec file of the repo whatever the project. The template's
  `select-specs` step passes `include_specs` as `playwright-include-specs`; included specs are always kept and consume the
  cap, so a cap equal to their number leaves exactly the unlicensed specs in the queue.
- **Context.** `e2e-test/playwright/enterprise/unlicensed` on a PR (listed in `e2e-status-lanes.json`);
  `…/master`, `…/release` and `…/release-cut` go before `/unlicensed` on those pipelines (`enterprise/master/unlicensed`), as the suffix does for subpath. Test System IO's lane
  name is `playwright-unlicensed-enterprise`.
- **When it runs.**

| Trigger | Runs |
|---------|------|
| PR (Argo / automated or manual `e2e-tests-ci.yml`) | only when the diff touches `^e2e-tests/specs/functional/unlicensed/` (`check-changes` output `unlicensed_relevant`); otherwise the job is skipped and posts no status, so the listed lane is treated as not run, like the other conditional lanes |
| Merge to `master` / `release-*` | always (job `e2e-playwright-unlicensed` in `e2e-tests-on-merge.yml`) |
| Release cut | always (job `e2e-playwright-unlicensed` in `e2e-tests-on-release.yml`, `mattermost/**` images) |
| Ad-hoc | **Run workflow** on `e2e-tests-playwright-unlicensed.yml`, including on a PR's head (set `commit_sha` and `pr_number`) |

Locally, from `e2e-tests`:

```bash
PW_SERVER_LICENSE=none PW_USE_TESTCONTAINERS=true npx playwright test --project=unlicensed
```

### Playwright rolling upgrades (separate from full suite)

Two workflows, split on the question each answers:

- **`e2e-tests-playwright-rolling-upgrades.yml`** — *which* versions to upgrade from. Resolves the matrix via `script/resolve_upgrade_matrix.mjs` (last 3 minors + active ESR; ESR entries carry `isESR: true` and a `contextLabel` ending in `-esr`), then calls the template once per entry in a `strategy.matrix` of reusable-workflow invocations.
- **`e2e-tests-playwright-rolling-upgrades-template.yml`** — *how* to test one version, given two images: `upgrade_from_server_image` (that entry's `dockerTag`) and `SERVER_IMAGE` (the to-image). Same job shape as `e2e-tests-playwright-template.yml` — `prepare-run` → `prep-deps` → `dispatch-begin` → `workers` → `report` — with the harness prepended to each worker.

Per worker, within one from-version:

1. `upgrade-from` → `upgrade-to`
2. `dispatch-run` against the just-upgraded server

So the upgraded server does not stop at the harness — it goes on to run the normal suite, which is the coverage this pipeline exists for. Nothing sits between the two: no `--project=setup`, no re-patching, no restart, since an upgrade that needed the suite's setup re-run before the server was usable would not be a passing upgrade. The upgrade specs never enter the queue themselves: `upgrade-specs/` sits outside the Playwright `testDir`, so `dispatch-begin` cannot enqueue them.

**Statuses match the matrix.** A 4-entry matrix posts 4 contexts, `e2e-test/playwright/{edition}/upgrade-from-{contextLabel}`, each covering that version's harness *and* its post-upgrade suite — claimed pending by its `prepare-run` and resolved by its lane result (`e2e-tests-lane-result.yml`). There is no aggregate context. An empty matrix is the exception: the workflow posts a single `upgrade-from-none` context and never invokes the template.

Each worker upgrades its own server (a server cannot be shared across runners), so the harness runs `workers` times per from-version and the pipeline costs `matrix size × workers` runners. `workers` defaults to 20, matching the full suite, and is an input; workers get 60m (vs the full suite's 30m) to cover the harness's two image pulls and swap on top of their share of the suite.

There is deliberately no `testcontainers:down` first — the runner is fresh, so `upgrade-from`'s clean-slate guard has nothing to trip over. `PW_TESTCONTAINERS_REUSE=true` is what lets `upgrade-to` adopt the stack, survive the swap, and keep every per-spec dispatch on the same upgraded server. `TESTCONTAINERS_RYUK_DISABLED=true` keeps the swapped-in server, which is not started with `withReuse()`, from being reaped when `upgrade-to` exits. Step 2 is skipped when the harness fails; that worker then never reports, the run closes short of `total-reports-expected`, and the version's context goes red.

**Commit status description** — written by the Test System IO summary, same shape as the full suite (`image_tag:` is the target/to image). The from-version needs no description field of its own: it is already in the context name, one context per version.

**When it runs.** `e2e-tests-ci.yml`'s `check-changes` turns it on for a PR whose diff touches `e2e-tests/upgrade-specs/`, `e2e-tests/script/resolve_upgrade_matrix.mjs`, either `e2e-tests-playwright-rolling-upgrades*` workflow, or a server migration (`server/channels/db/migrations/`, `server/config/migrations/`, `server/channels/app/migrations.go`, `server/channels/app/permissions_migrations.go`, `server/public/model/version.go`). Everything else — including `e2e-tests/lib/` and `playwright.config.ts` — is unmatched and needs the manual dispatch's opt-in checkbox to run within this workflow. That decision is the only gate: unlike the full suite, this pipeline does not also consult `should_run`, because `should_run` matches `^e2e-tests/.*\.(ts|tsx|js|jsx)$` and would veto a run whose only change is the `.mjs` matrix resolver. Consequently there is no "skipped" status — when it is not requested, nothing is posted.

`e2e-tests-on-merge.yml` mirrors this same gate on merges to `master`/`release-*`: its own `check-changes` job diffs the merge commit against its parent (`git diff HEAD~1 HEAD`, since there is no PR base to diff against) and applies the identical harness/migration conditions above (it has no manual opt-in checkbox, unlike the PR pipeline). Release cut (`e2e-tests-on-release.yml`) stays unconditional — no gate, always `true`.

Failed rolling-upgrade contexts are included when applying **E2E Tests/verified** or the override-status workflow (discovered by pattern `e2e-test/playwright/{edition}/upgrade-from-*`, same principle as full-suite contexts).

This pipeline is invoked from `e2e-tests-playwright.yml` when `run_rolling_upgrades: "true"`. It is **not** embedded in `e2e-tests-playwright-template.yml`.

| Trigger | `run_rolling_upgrades` |
|---------|------------------------|
| PR (Argo / automated) | `false` (default) |
| PR (`workflow_dispatch`, manual) | Opt-in: **Run rolling upgrades** on `e2e-tests-ci.yml` |
| Merge to `master` / `release-*` | Auto — same file-change gate as PR (touches harness/migrations), evaluated against the merge commit's parent |
| Release cut | `true` |
| Ad-hoc | n/a — **Run workflow** directly on `e2e-tests-playwright-rolling-upgrades.yml` |

`e2e-tests-playwright-rolling-upgrades.yml` carries its own `workflow_dispatch` so the coverage can be run from the Actions UI without a PR: `commit_sha` defaults to the selected ref's HEAD, `server_image_tag` to `master`, and the license / webhook secrets fall back to the repo secrets the calling workflows would have forwarded.

When `resolve_upgrade_matrix.mjs` returns `[]` (no supported from-versions), the entry workflow posts success on `e2e-test/playwright/{edition}/upgrade-from-none` and never invokes the template.

---

## Pipeline 1: PR (`e2e-tests-ci.yml`)

Runs E2E tests for every PR commit after the enterprise docker image is built. Fails if the commit is not associated with an open PR.

**Trigger chain:**
```
PR commit ─► Enterprise CI builds docker image
           ─► Argo Events detects "Enterprise CI/docker-image" status
           ─► dispatches e2e-tests-ci.yml
```

For PRs from forks, `body.branches` may be empty so the workflow falls back to `master` for workflow files (trusted code), while `commit_sha` still points to the fork's commit.

**Jobs:** 1 (playwright), smoke -> full

**Commit statuses (2 total):**

| Context | Description (pending) | Description (result) |
|---------|----------------------|---------------------|
| `e2e-test/playwright-smoke\|enterprise` | `tests running, image_tag:abc1234` | `100% passed (200), 50 specs, image_tag:abc1234` |
| `e2e-test/playwright-full\|enterprise` | `tests running, image_tag:abc1234` | `99.5% passed (199/200), 1 failed, 50 specs, image_tag:abc1234` |

**Manual trigger (CLI):**
```bash
gh workflow run e2e-tests-ci.yml \
  --repo mattermost/mattermost \
  --field pr_number="35171"
```

**Manual trigger (GitHub UI):**
1. Go to **Actions** > **E2E Tests (smoke-then-full)**
2. Click **Run workflow**
3. Fill in `pr_number` (e.g., `35171`)
4. Click **Run workflow**

### On-demand testing

For on-demand E2E testing, the existing triggers still work:
- **Comment triggers**: `/e2e-test`, `/e2e-test fips`, or with `MM_ENV` parameters
- **Label trigger**: `E2E/Run`

These are separate from the automated workflow and can be used for custom test configurations or re-runs.

---

## Pipeline 2: Merge (`e2e-tests-on-merge.yml`)

Runs E2E tests after every push/merge to `master` or `release-*` branches.

**Trigger chain:**
```
Push to master/release-*
  ─► Argo Events (mattermost-platform-package sensor)
  ─► delivery-platform/.github/workflows/mattermost-platform-delivery.yaml
  ─► builds docker images (enterprise + fips)
  ─► trigger-e2e-tests job dispatches e2e-tests-on-merge.yml
```

**Jobs:** 2 (playwright) x (enterprise + fips), smoke skipped, full tests only, plus the unlicensed lane (`e2e-playwright-unlicensed`, always), and a `check-changes` job that conditionally forwards `run_rolling_upgrades` to the two playwright jobs (see [Playwright rolling upgrades](#playwright-rolling-upgrades-separate-from-full-suite) above).

**Commit statuses (2 total, +1 per rolling-upgrade from-version when triggered):**

| Context | Description example |
|---------|-------------------|
| `e2e-test/playwright-full\|enterprise` | `100% passed (200), 50 specs, image_tag:abc1234_def5678` |
| `e2e-test/playwright\|fips` | `100% passed (200), 50 specs, image_tag:abc1234_def5678` |

**Manual trigger (CLI):**
```bash
# For master
gh workflow run e2e-tests-on-merge.yml \
  --repo mattermost/mattermost \
  --field branch="master" \
  --field commit_sha="<full_commit_sha>" \
  --field server_image_tag="<image_tag>"

# For release branch
gh workflow run e2e-tests-on-merge.yml \
  --repo mattermost/mattermost \
  --field branch="release-11.4" \
  --field commit_sha="<full_commit_sha>" \
  --field server_image_tag="<image_tag>"
```

**Manual trigger (GitHub UI):**
1. Go to **Actions** > **E2E Tests (master/release - merge)**
2. Click **Run workflow**
3. Fill in:
   - `branch`: `master` or `release-11.4`
   - `commit_sha`: full 40-char SHA
   - `server_image_tag`: e.g., `abc1234_def5678`
4. Click **Run workflow**

---

## Pipeline 3: Release Cut (`e2e-tests-on-release.yml`)

Runs E2E tests after a release cut against the published release images.

**Trigger chain:**
```
Manual release cut
  ─► delivery-platform/.github/workflows/release-mattermost-platform.yml
  ─► builds and publishes release docker images
  ─► trigger-e2e-tests job dispatches e2e-tests-on-release.yml
```

**Jobs:** 2 (playwright) x (enterprise + fips), smoke skipped, full tests only, plus the unlicensed lane (`e2e-playwright-unlicensed`). Team edition planned for future.

**Commit statuses (2 total, 3 when team is enabled):**

Descriptions include alias tags showing which rolling docker tags point to the same image.

RC example (11.4.0-rc3):

| Context | Description example |
|---------|-------------------|

Stable example (11.4.0) — includes `MAJOR.MINOR` alias:

| Context | Description example |
|---------|-------------------|

**Manual trigger (CLI):**
```bash
gh workflow run e2e-tests-on-release.yml \
  --repo mattermost/mattermost \
  --field branch="release-11.4" \
  --field commit_sha="<full_commit_sha>" \
  --field server_image_tag="11.4.0" \
  --field server_image_aliases="release-11.4, release-11, 11.4"
```

**Manual trigger (GitHub UI):**
1. Go to **Actions** > **E2E Tests (release cut)**
2. Click **Run workflow**
3. Fill in:
   - `branch`: `release-11.4`
   - `commit_sha`: full 40-char SHA
   - `server_image_tag`: e.g., `11.4.0` or `11.4.0-rc3`
   - `server_image_aliases`: e.g., `release-11.4, release-11, 11.4` (optional)
4. Click **Run workflow**

---

## Commit Status Format

**Context name:** `e2e-test/<phase>|<edition>`

Where `<phase>` is `playwright-full` for the one lane that runs the whole suite (`playwright-full/enterprise`) and `playwright` for every lane that runs a slice or a variant of it: `playwright/fips` (a capped slice on the FIPS image), `playwright/enterprise/subpath`, `playwright/{edition}/upgrade-from-<label>` and `playwright/enterprise/unlicensed`. Master, release and release-cut runs append `/master`, `/release` or `/release-cut` before the variant (`playwright/enterprise/master/unlicensed`).

**Description format:**
- All passed: `100% passed (<count>), <specs> specs, image_tag:<tag>[ (<aliases>)]`
- With failures: `<rate>% passed (<passed>/<total>), <failed> failed, <specs> specs, image_tag:<tag>[ (<aliases>)]`
- Pending: `tests running, image_tag:<tag>[ (<aliases>)]`
- Rolling upgrades: identical shape — the from-version lives in the context
  (`…/upgrade-from-release-11.9`), one per resolved version, not in the description

- Pass rate: `100%` if all pass, otherwise one decimal (e.g., `99.5%`)
- Aliases only present for release cuts
- `image_tag:` is the target/to server image. Rolling upgrades put the from-version in the context name only, not in the description.

### Failure behavior

1. **Smoke test fails**: Full tests are skipped, only smoke commit status shows failure
2. **Full test fails**: Full commit status shows failure with pass rate
3. **Both pass**: Both smoke and full commit statuses show success
4. **No PR found** (PR pipeline only): Workflow fails immediately
5. **Server image missing**: `server-image/<edition>` fails and that edition's lanes do not start (see below)

### Server image check

`server-image-check.yml` is its own workflow and has nothing to do with the E2E pipeline beyond gating it. Given an edition, a Docker Hub namespace and a tag, it builds the image name the lanes use (`<namespace>/mattermost-{enterprise,enterprise-fips,team}-edition:<tag>`) and sends a `HEAD` request for the manifest every 30 s, which doesn't count against pull limits.

| Caller | Enterprise image | FIPS image (when FIPS runs) |
|--------|------------------|-----------------------------|
| `e2e-tests-ci.yml` | `mattermostdevelopment/mattermost-enterprise-edition:<SERVER_IMAGE_TAG>` | `mattermostdevelopment/mattermost-enterprise-fips-edition:<SERVER_IMAGE_TAG>` |
| `e2e-tests-on-merge.yml` | `mattermostdevelopment/mattermost-enterprise-edition:<server_image_tag>` | `mattermostdevelopment/mattermost-enterprise-fips-edition:<server_image_tag>` |
| `e2e-tests-on-release.yml` | `mattermost/mattermost-enterprise-edition:<server_image_tag>` | `mattermost/mattermost-enterprise-fips-edition:<server_image_tag>` |

- **Limits:** it polls for at most 5 minutes, and the job is cut off at 10 (`timeout-minutes: 10`). Neither is an input.
- **Skip-only PRs:** when `check-changes` finds no E2E-relevant change, the enterprise lanes still run, but only to post `No E2E-relevant changes - skipped`. `e2e-tests-ci.yml` then passes `should_run: 'false'` to `server-image-enterprise`, and the check passes at once without probing or publishing a status. It still probes when a rolling-upgrade or subpath lane will run, because those lanes have their own gates and boot a server even when `should_run` is false. The merge and release callers leave it at the default `'true'`.
- **Image missing at the deadline:** the job fails with `Server image not available`, naming the image, how long it waited and how many checks it made. None of that edition's lanes start. A late image is a delivery problem: fix the pipeline that pushes the image, then re-run. E2E does not wait longer.
- **Channel alert on failure:** a failed check skips its lanes, so no lane result posts to the report webhook. On merge to master, merge to a release branch and release cut, the check posts its own `Server image not available` message instead (see [Webhook Message Format](#server-image-not-available)). The merge and release callers pass `MM_E2E_REPORT_WEBHOOK_URL` to it as `REPORT_WEBHOOK_URL`, the same secret their lanes get; `e2e-tests-ci.yml` passes none, and the step also skips `report_type: PR`, so PR runs never alert. It runs only on `failure()`: not on a pass, a skip-only pass or a cancel. It is best effort (`continue-on-error`, 1-minute step limit, 20 s request timeout), so a webhook problem never changes the check's result or lengthens its job.
- **Its own commit status:** on the tested commit it publishes `server-image/<edition>` (`/master`, `/release` or `/release-cut` appended as the lanes do), `success` or `failure`, linked to the run. It is outside the `e2e-test/` prefix, so the `e2e-test/triage` summary neither reads nor changes it. It never writes `pending`, so a cancelled check leaves nothing waiting.
- **Registry unreachable** (5xx, 429, 401 or no answer at the deadline): it warns, publishes `success` with "not verified", and the lanes start and pull as before. A Docker Hub outage is not reported as a missing image. Only the last answer counts, by design: a `404` followed by a 5xx or no answer at the deadline is treated as an outage and passes, and the lanes' own pulls then report a truly missing image.
- **Effect on the lanes' statuses:** a lane that never started never claims its context, so nothing is left `pending`. The triage summary treats a lane with no status as one that did not run. If the enterprise image is missing, the required `e2e-test/playwright-full/enterprise` stays unreported, and the red `server-image/enterprise` status beside them says why. A re-run after the image is pushed runs the check again and then the lanes.
- **No automatic re-run:** `e2e-tests-rerun.yml` re-runs only when a lane's triage left a marker. A lane that never started never triages, so a failed check is never re-run automatically.

---

## Smoke-then-Full Pattern

The wrapper follows this flow:

```
generate-build-variables (branch, build_id, server_image)
  ─► smoke tests (1 worker, minimal docker services)
    ─► if smoke passes ─► full tests (1 worker, all docker services)
      ─► report (aggregate results)
        ─► lane result (commit status, triage, webhook, pass/fail gate; e2e-tests-lane-result.yml)
```

### Test filtering

| Framework | Smoke | Full |
|-----------|-------|------|
| **Playwright** | `--grep @smoke` | `--grep-invert "@smoke\|@visual"` |

### Worker configuration

| Framework | Smoke Workers | Full Workers |
|-----------|---------------|--------------|
| **Playwright** | 1 | 1 (uses internal parallelism via `PW_WORKERS`) |

### Docker services

| Test Phase | Docker Services |
|------------|-----------------|
| Smoke | `postgres inbucket` |
| Full | `postgres inbucket minio openldap elasticsearch keycloak` |

---

## Tagging Smoke Tests

Add `@smoke` to the test tag option:

```typescript
test('critical login flow', {tag: ['@smoke', '@login']}, async ({pw}) => {
    // ...
});
```

---

## Shared Wrapper Inputs

The wrapper (`e2e-tests-playwright.yml`) accepts these inputs:

| Input | Default | Description |
|-------|---------|-------------|
| `server_edition` | `enterprise` | Edition: `enterprise`, `fips`, or `team` |
| `server_image_repo` | `mattermostdevelopment` | Docker namespace: `mattermostdevelopment` or `mattermost` |
| `server_image_tag` | derived from `commit_sha` | Docker image tag |
| `server_image_aliases` | _(empty)_ | Alias tags shown in commit status description |
| `ref_branch` | _(empty)_ | Source branch name for webhook messages (e.g., `master` or `release-11.4`) |

The automation dashboard branch name is derived from context:
- PR: `pr-<pr_number>` (e.g., `pr-35205`)
- Master merge: `master`
- Release merge: `release-<version>` (e.g., `release-11.7`)
- Fallback: `commit-<short_sha>` (e.g., `commit-abc1234`)

Master and release runs use the real branch verbatim so the
`/reports/{repo}/{branch}` view aggregates every build on that branch
into one history. PR runs use a `pr-<n>` token because there's no real
branch to use; the commit-only fallback uses a `commit-<short_sha>`
token (defensive — no current caller hits this path).

The test type suffix (`-smoke` or `-full`) is appended by the template.

The server image is derived as:
```
{server_image_repo}/{edition_image_name}:{server_image_tag}
```

Where `edition_image_name` maps to:
- `enterprise` -> `mattermost-enterprise-edition`
- `fips` -> `mattermost-enterprise-fips-edition`
- `team` -> `mattermost-team-edition`

---

## Webhook Message Format

After full tests complete, a webhook notification is sent to the configured `REPORT_WEBHOOK_URL`. The results line uses the same `commit_status_message` as the GitHub commit status. The source line varies by pipeline using `report_type` and `ref_branch`.

**Report types:** `PR`, `MASTER`, `RELEASE`, `RELEASE_CUT`

### PR

```
:open-pull-request: mattermost-pr-35205
:docker: mattermostdevelopment/mattermost-enterprise-edition:abc1234
100% passed (1313), 440 specs | full report
```

### Merge to master

```
:git_merge: abc1234 on master
:docker: mattermostdevelopment/mattermost-enterprise-edition:abc1234_def5678
100% passed (1313), 440 specs | full report
```

### Merge to release branch

```
:git_merge: abc1234 on release-11.4
:docker: mattermostdevelopment/mattermost-enterprise-edition:abc1234_def5678
100% passed (1313), 440 specs | full report
```

### Release cut

```
:github_round: abc1234 on release-11.4
:docker: mattermost/mattermost-enterprise-edition:11.4.0-rc3
100% passed (1313), 440 specs | full report
```

The commit short SHA links to the commit on GitHub. The PR number links to the pull request.

### Server image not available

Posted by `server-image-check.yml`, not a lane, when the image check fails on a merge or release-cut run (never on a PR). Same layout and red color; release cuts use `:github_round:`.

```
Server image not available - server-image/fips/master
:git_merge: abc1234 on master
:docker: mattermostdevelopment/mattermost-enterprise-fips-edition:abc1234_def5678
Edition fips: no E2E lane for it started. Still missing after 5m 0s (11 checks, limit 5 min).
Fix the pipeline that builds and pushes this image, then re-run; E2E does not wait for it. | run
```

---

## Related Files

- `e2e-tests/` - Playwright test suite (servers come from Testcontainers)

## Status ownership across dispatch paths

Playwright serializes each lane by resolved PR, suite, edition and
report type, independent of the workflow dispatch ref. Status publishers also
share `e2e-status-publish-<full tested SHA>` with `cancel-in-progress: false` and
`queue: max`, because statuses and the cross-lane summary belong to a commit.
The toolkit `e2e-status` action claims pending before preparation and guards all
raw results, skips and triage verdicts by run ID and publishing attempt. The
TSIO actions collect diagnostics with their status side effects disabled.
Cancelled runs retain diagnostic summaries/artifacts and cannot publish.
A job its own time limit cancels (a hung worker) does not cancel the run: the
lane result still publishes, red while reports are missing, and triage can ask
`e2e-tests-rerun.yml` for a re-run, which re-runs only after a time limit, never
after a person or a newer run cancelled the run.
Missing current reports remain red, and a later pending/raw result refreshes
the aggregate instead of leaving an old all-green snapshot.

The orchestration summary can pass before workers finish uploading reports.
Before publishing success, the owned writer checks the exact run/attempt's
complete, nonempty report group on the same TSIO environment as dispatch.
Preparation, dispatch and all workers must also succeed. Triage runs in
`enforce` mode by default (`E2E_TRIAGE_MODE=report-only` turns it off) and gives
every red lane a verdict. A lane red outside its tests (failed execution, or
missing/unreadable reports) turns green only when triage's verdict rests on
TSIO's orchestration (`basis` `orchestration`): every dispatched spec ran and
passed there. A verdict from the tests or the lane's jobs never clears it. A
manual re-run of failed jobs keeps the first attempt's TSIO identity, so that
attempt runs triage in report-only mode and passes only on the raw result. The
final job assertion uses these same gates, a successful triage step with a
confirmed status write, and triage's effective mode after applying the PR's
report-only label.

### Lane result and the lane list

`e2e-tests-lane-result.yml` is the one place a lane publishes its result. The Playwright
and rolling-upgrades templates call it after `report`, with the lane's identity, `execution_success`
(preparation, dispatch and every worker succeeded), the summary outcome and the report URL. It
holds the publication lock, publishes the owned status, triages a red run, refreshes the
aggregate, posts the webhook, and then asserts the gate. Triage can only clear a failure in
`enforce` mode, and a missing or incomplete report only on an orchestration-based verdict (see above).
A publication that fails (typically the repository's `GITHUB_TOKEN` quota) is tried once more with the
same inputs, after waiting for the quota to reset when that is within 15 minutes; the retry decides the job.

The PR lanes that feed the `e2e-test/triage` aggregate are listed once, in
`.github/e2e-status-lanes.json`. Every writer checks out `.github` at the workflow's own ref (`github.sha`) into
`.e2e-trusted` and runs `.e2e-trusted/.github/actions/e2e-status-lanes`, which reads
the list beside it. The list therefore never comes from the tested commit or the
PR head, and a malformed list fails the job. The toolkit
refreshes the aggregate only for a context in that list.

| Context | Published by | Feeds the aggregate and triage |
|---|---|---|
| `e2e-test/playwright-full/enterprise` (PR) | template claim and lane result; skip path | yes |
| `e2e-test/playwright/enterprise/subpath` (PR) | playwright template with `server_deploy: subpath` | yes, when `should_run_subpath` (set by `.github/scripts/e2e-subpath-relevant.sh`: subpath code and specs, the webapp build (webpack pin, config, root.html) and the server Dockerfile) |
| `e2e-test/playwright/fips` (PR) | template claim and lane result; skip path | yes, when `should_run_fips`: the branch name contains `fips`, `go.mod` or the FIPS Dockerfiles change, or the **run_fips** input is set on a manual dispatch |
| `e2e-test/playwright/enterprise/unlicensed` (PR) | wrapper with `playwright_project: unlicensed`, called by `e2e-tests-playwright-unlicensed.yml` | yes, when `unlicensed_relevant` (the PR changes `e2e-tests/specs/functional/unlicensed/`) or the lane is run by hand |
| `e2e-test/playwright/{edition}/upgrade-from-<label>` | rolling-upgrades template: claimed by prepare-run, resolved by the lane result | no. Labels come from the upgrade matrix, so a static list cannot cover them; override-status finds them by pattern. Each lane gets its own triage check (PR runs pass `ANTHROPIC_API_KEY`; merge and release callers omit it) |
| `…/master`, `…/release`, `…/release-cut` and their `/subpath` variants (`…/master/subpath`) and the unlicensed lane's (`e2e-test/playwright/enterprise/master/unlicensed`) | on-merge and on-release callers | no. Each lane gets its own triage check and writes only its own status |

A suffixed context never equals a listed lane, so it never claims or refreshes the aggregate. A
listed lane that did not run is ignored by the summary. `override-status` and **E2E Tests/verified**
take the same list from the lane reader (the one source, subpath included) and write failed statuses
for every PR lane in it (the unlicensed lane included), plus the rolling-upgrade contexts found by pattern. A failing subpath lane
is therefore verifiable, and the verified refresh of the aggregate can clear it. The lane reader
runs before the writer step in both workflows.

Regression checks:

```sh
python3 .github/scripts/test_e2e_status_workflows.py  # requires PyYAML
# In mattermost-test-automation-toolkit:
node --test scripts/e2e-*.test.js
```

For workflow lint, actionlint 1.7.11 and 1.7.12 predate GitHub's `queue: max` property.
Until the installed linter supports it, exclude only its `unexpected key
"queue" for "concurrency" section` diagnostic and run the structural test above;
keep all other workflow checks enabled.

Rollout requires these workflow changes on **both** dispatch source refs:
automated dispatch uses the selected PR ref, while manual dispatch can use
master. `e2e-tests-check.yml` also dispatches without `--ref`, so its automatic
E2E-only trigger uses the default branch (master). The existing toolkit PR supplies the pinned owned writer; its immutable
commit is usable by this branch before toolkit main is updated. Merging the
Mattermost workflow changes into master is still required for manual/master
dispatches (and other branches need the updated workflows). The manual override and verified-label workflows must also contain the SHA
publication lock. Running workflows
keep their original YAML and pinned actions, so drain older unguarded runs
before relying on ownership. Branch tests and a push do not repair production
or update already-running reporters. No TSIO service deployment is required.
