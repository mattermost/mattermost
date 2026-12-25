# AGENTS.md

Explicitly import subdirectory instruction files that must always be in context:
@server/AGENTS.md
@e2e-tests/playwright/AGENTS.md

## Agent instruction files

Put agent instructions in `AGENTS.md`, never `CLAUDE.md`: a `CLAUDE.md`
stops Claude Code from loading the `AGENTS.md` beside it.

## Translations

Never edit a non-English catalog (`server/i18n/*.json` or
`webapp/channels/src/i18n/*.json` other than `en.json`) unless you are doing a
translation run on a `translations/*` branch. No exceptions: not to remove keys
`en.json` dropped, not to fix a translation your English change broke, not for
a native speaker's correction. A feature or bug fix changes only `en.json`; the
next translation run prunes, retranslates and repairs the rest. CI fails any
other branch that changes a locale catalog. See `i18n/README.md`.

## Agentic QA (AMQA)

- Ingest CodeRabbit Change Impact from PR body; do not re-score risk when that block exists.
- 🟢 Low + "no manual QA required" → no verification work; respect `QA/skipped`.
- Execute CodeRabbit **QA Recommendation** steps for 🔴 High PRs; evidence in PR comment.
- Release confidence uses merge-time `qa-result` artifacts — see `.github/amqa/BASELINE.md`.
- Manual UI verification: use Cloud Agent `computerUse` per `.cursor/qa-playbook.md` and `.cursor/cursor.md` AMQA section.

## Pull Requests

When creating a pull request, follow `.github/PULL_REQUEST_TEMPLATE.md` exactly:

- Remove all `<!-- -->` comments.
- Omit sections that are not applicable (Ticket Link, Screenshots) — do not write N/A, just remove the header.
- The `#### Release Note` header and its "```release-note" fenced code block **must always be present** (WITHOUT escaping the ``` characters). Write `NONE` if the change has no API, schema, UI, or breaking changes.

## Filing GitHub issues

These rules apply only to issues filed on GitHub (github.com/mattermost/mattermost/issues).

- Only file a bug report for a problem someone actually observed on a running
  Mattermost instance. Use `.github/ISSUE_TEMPLATE/bug_report.yml` and include
  the server version, steps to reproduce, expected vs. observed behavior, and
  logs or screenshots.
- Do not file a bug report based only on reading the code. A suspected bug
  found that way, with no observed impact, will generally be closed.
- Describe the problem from the user's point of view. Do not include suggested
  code changes or links to the lines you think are responsible.
- Do not open a pull request for a GitHub issue until a maintainer has
  commented on the issue that a fix is welcome.
- Outside a translation run (the `translate-i18n` skill), do not open a pull
  request that rewrites translations in a non-English catalog or changes a
  glossary term without saying, for each term, why the current one is wrong. See `i18n/README.md#contributing-translations`.

## Responding to review bots (CodeRabbit, Bugbot)

- Before fixing any finding, verify it against the code: read the callee, check
  whether the behavior is already handled, and confirm the PR's diff introduces
  or worsens it.
- Fix a Critical or Major finding once you have confirmed it is real. If it is
  wrong, or the diff neither introduces nor worsens it, reply with the reason
  instead. Don't dismiss a finding only because the underlying failure predates
  the PR: if the diff makes it worse, it counts.
- Fix a Minor finding only if it is a defect someone would hit: wrong behavior,
  a security or privacy gap, data loss, a crash or hang, a realistic race, a
  flaky or falsely passing test, a docs command that fails, a wrong fact, or a
  control unusable by keyboard or screen reader.
- For any other Minor finding (wording, typos, qualifying accurate text, extra
  assertions, defensive checks for inputs that won't occur, refactors), do not
  change code. Reply once: "Skipping: nit, no user impact."
- Batch all review fixes into one commit per review round.
- Never argue with the bot to create a learning; leave design disagreements for
  a human.
- If CodeRabbit says "Reviews paused", comment `@coderabbitai resume`. If findings
  are fixed but it still requests changes, reply `@coderabbitai resolve` on each
  fixed finding's thread, not as a top-level PR comment.
  Use `@coderabbitai review` only for new commits it has not reviewed.

| Situation | Command |
| --- | --- |
| A notice says "Reviews paused" | `@coderabbitai resume` |
| New commits, not paused, no review after 20 minutes | `@coderabbitai review` |
| Findings fixed, but CodeRabbit still requests changes | `@coderabbitai resolve` as a reply on each fixed finding's thread, not a top-level PR comment |

## Cursor Cloud Agents

Cursor Cloud Agents must follow `.cursor/AGENTS.md`, materialized by `.cursor/scripts/cloud-agent-start.sh`.

## Access control (ABAC)

Permission checks live in server/channels/app/authorization.go, and the
handlers in server/channels/api4/ enforce them. Access control code also
lives in server/channels/app/access_control*.go, server/einterfaces/,
server/public/model/access_*.go and
webapp/platform/types/src/render_permissions.ts, and in any code that asks
for an access decision through AccessEvaluation.

Before you change any of it, read the ABAC rules in the enterprise repo,
checked out next to this one: ../enterprise/abac/rules/. Each rule's
header lists the paths it covers. Follow every rule that covers your
change. No exceptions, however small the change.
