# Review risk

This folder is the risk policy for pull requests in `mattermost/mattermost`. An
assessor rates every PR **Low**, **Medium** or **High** against it, so reviewers
spend less time on low-risk PRs and know exactly where to look on risky ones. It
decides how deep a review goes, not whether code is correct; every PR still
needs a human approval.

## How it works

The assessor is the `review-risk` app on Corellia, Mattermost's agent control
plane. Depending on the deployment it assesses every push to an open, non-draft
PR, or only PRs given the `AI/review risk` label. For each head commit it:

1. loads this policy from the head of the **default branch** (`master`), never
   from the PR, so a PR cannot relax the rules it is judged by, and PRs on
   older bases or release branches use the current policy;
2. maps the changed files to areas with `areas.yaml`;
3. starts a Cursor agent that follows the app's shared contract, rates each
   area against its rubric and submits findings anchored on changed lines;
4. validates the submission and computes the PR's tier in code. Any failure
   rates the PR High;
5. when a challenger is configured, starts a second agent on another model that
   upholds or dismisses each Medium and High finding, and re-rates the PR
   without the dismissed ones. If it fails, the first rating stands.

The shared contract (tier meanings, how area ratings combine, the escalators,
doubt, anchors, the finding cap and the assessment fields) is the same for every
repository and lives in the app, in
`apps/review-risk/src/workflows/assess/policy/contract.ts` in
mattermost/corellia, not in this folder.

When posting is on, each head gets one post: new Medium and High findings go
in one review whose body is the summary, and otherwise the live summary is
edited in place. A tier change notifies the PR; other edits are silent.
Dismissed findings are listed, folded, in the summary with the challenger's
reason instead of inline. A short tier header is kept at the top of the PR
description unless `areas.yaml` sets `pr_description_header: false`. When result labels are on, the PR gets
`AI/risk: Low`, `AI/risk: Medium` or `AI/risk: High`, and the other tier labels
and the `AI/review risk` trigger label are removed. Fork PRs are rated High
without an assessment for now.

You can get a rough rating before opening a PR: ask an agent to follow
`.claude/skills/review-risk/SKILL.md`, or use `/review-risk` in a tool that
loads skills from `.claude/skills/`.

## Files

| File | What it holds |
| --- | --- |
| `areas.yaml` | The area index (`version: 2`): id, name, owners, rubric, floor and path globs, the `default_rubric` file, the `ignore` list of generated files and the optional `pr_description_header` switch (default on) |
| `general.md` | The rubric for the area `general`: files no area maps (`default_rubric`) |
| `areas/<id>.md` | One rubric per area, owned by the team that knows it |
| `SKILL.md` | A local-run guide for people and coding agents. The assessor does not read it |
| `README.md` | This file, for people. The assessor does not read it |

Any change in this folder rates the PR High and needs a review from the
review-risk maintainers in `CODEOWNERS`. A change takes effect for assessments
that start after it merges to `master`.

## What this policy controls

The files here set which areas exist and their path globs, the `ignore` list,
each area's floor, the rule ids and tiers in each rubric, `default_rubric` and
`pr_description_header`. An optional `calibration` file (at most 8 KB of
prose on what CI already guarantees) is supported but not used yet. Everything
else is the app's contract; change it in mattermost/corellia, not here.

## `areas.yaml`

```yaml
version: 2                  # version 1 is rejected
default_rubric: general.md  # rubric for files no area matches (area `general`)
pr_description_header: true # optional, default true; false turns off the PR description header
ignore:                     # generated files; same set as .coderabbit.yaml path_filters
  - "**/*_generated.go"
areas:
  - id: db-migrations              # lowercase kebab-case; `general` is reserved
    name: Database migrations      # shown to reviewers
    owners: ["@mattermost/<team>"] # who maintains the rubric; not posted on PRs
    rubric: areas/db-migrations.md # relative to this folder
    floor: medium                  # lowest tier this area can get: low, medium or high
    paths:
      - "server/channels/db/migrations/**"
```

- Paths are repository-relative. `*` matches within one path segment, `**`
  matches any number of segments, and both match names that start with a dot.
  Negated globs (`!…`) are not allowed. Every glob must match at least one file.
- A file can match several areas; each one is assessed.
- Unknown keys make the whole file invalid, and an invalid policy on `master`
  rates every PR High until it is fixed there. Check it before merging (see
  below). Corellia also rejects more than 100 areas, more than 200 globs in a
  list, a glob over 200 characters, more than 20 owners on an area, and a
  policy over 32 KB once parsed.
- Keep `ignore` in sync with `path_filters` in `.coderabbit.yaml`, leaving out
  any filter that matches no file.

## Adding or changing an area

1. Write `areas/<id>.md` from the template below. Encode rules your team already
   agrees on, and link existing docs instead of copying them.
2. Add the area to `areas.yaml` with its owners, rubric, floor and paths.
3. Add a `CODEOWNERS` line for the rubric file so your team reviews changes to
   it.
4. Check the change: the YAML parses, every glob matches a file
   (`git ls-files '<glob>'`), and the rubric's rules follow the format below.

Changing a rubric changes how PRs are rated. Never reuse a rule id for a
different rule, and prefer adding a rule over rewording one so earlier
findings stay meaningful.

## Rubric template

Every rubric, `general.md` included, lists its rules under headings named
exactly `## High`, `## Medium` and `## Low`; a rule's tier is the heading it
sits under. Each rule is one list item that starts with a lowercase kebab-case
rule id in backticks, unique within the rubric, then a colon and the rule.

```markdown
# Database migrations

Owners: @mattermost/<team>
Why it matters: migrations run on databases with 100M+ posts. A table lock is an outage.
Reference: server/channels/db/migrations/README.md

## High

- `create-index-without-concurrently`: CREATE INDEX without CONCURRENTLY.

## Medium

- `additive-migration`: new table, nullable column, or index created CONCURRENTLY.

## Low

- `comment-or-test-only`: comment-only or test-only changes.

## Focus hints

Anchor on the SQL statement. Say what to verify: lock behavior at 100M rows,
compatibility with the last ESR, and that the down migration reverses it.
```
