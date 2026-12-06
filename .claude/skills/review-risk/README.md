# Review risk

This folder is the risk policy for pull requests in `mattermost/mattermost`. An
assessor rates every PR **Low**, **Medium** or **High** against it, so reviewers
spend less time on low-risk PRs and know exactly where to look on risky ones. It
decides how deep a review goes, not whether code is correct; every PR still
needs a human approval.

## How it works

The assessor is the `review-risk` app on Corellia, Mattermost's agent control
plane. On every push to a non-draft PR it:

1. loads this policy from the PR's **base** commit, so a PR cannot relax the
   rules it is judged by;
2. maps the changed files to areas with `areas.yaml`;
3. starts a Cursor agent that follows `SKILL.md`, rates each area against its
   rubric and submits findings anchored on changed lines;
4. validates the submission, then applies floors, escalators and the maximum
   from `POLICY.md` in code. Any failure rates the PR High.

When posting is on, the result is one summary comment per PR, edited in place on
each push, plus inline comments on the lines that need a reviewer. Fork PRs are
rated High without an assessment for now.

You can run the same procedure before opening a PR: ask an agent to follow
`.claude/skills/review-risk/SKILL.md`, or use `/review-risk` in a tool that
loads skills from `.claude/skills/`.

## Files

| File | What it holds |
| --- | --- |
| `SKILL.md` | The procedure the assessor follows |
| `POLICY.md` | Tier meanings, how area ratings combine, the general rubric for unmapped files, and the assessment fields |
| `areas.yaml` | The area index: id, name, owners, rubric, floor and path globs, plus the `ignore` list of generated files |
| `areas/<id>.md` | One rubric per area, owned by the team that knows it |
| `README.md` | This file, for people. The assessor does not read it |

Any change in this folder rates the PR High and needs a review from the
review-risk maintainers in `CODEOWNERS`.

## `areas.yaml`

```yaml
version: 1
default_rubric: POLICY.md   # rubric for files no area matches (area `general`)
ignore:                     # generated files; same set as .coderabbit.yaml path_filters
  - "**/*_generated.go"
areas:
  - id: db-migrations              # lowercase kebab-case; `general` is reserved
    name: Database migrations      # shown to reviewers
    owners: ["@mattermost/<team>"] # named on High PRs
    rubric: areas/db-migrations.md # relative to this folder
    floor: medium                  # lowest tier this area can get: low, medium or high
    paths:
      - "server/channels/db/migrations/**"
```

- Paths are repository-relative. `*` matches within one path segment, `**`
  matches any number of segments, and both match names that start with a dot.
  Every glob must match at least one file.
- A file can match several areas; each one is assessed.
- Unknown keys make the whole file invalid, and an invalid policy rates every PR
  High until it is fixed. Check it before merging (see below).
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

Each rule is one list item: a rule id in backticks, a colon, then the rule. The
heading it sits under is its tier. `POLICY.md`'s "Rubric format" has the exact
rules.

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
