---
name: translate-i18n
description: Bring every locale's catalogs up to date with en.json through the checked pipeline in i18n/scripts/, with translator subagents working in parallel, for the monorepo's webapp and server or for another project the pipeline translates (the desktop and mobile apps, the Calls and Playbooks plugins). Use for the monthly translation run, attended or unattended, or when a release needs the catalogs caught up.
---

# Translation runs

[`i18n/README.md`](../../../i18n/README.md) explains how a run fits together.
[`i18n/AGENTS.md`](../../../i18n/AGENTS.md) is the brief for each agent in it,
and documents the worklist, the answer files and the rules. This is the recipe
for running the whole thing, written for any agent that can run commands and
start subagents:

**describe → glossary → plan → translate ⟲ validate → finalize → pull request**

Every step is a command or a file handed to a subagent, every run takes every
step, and a step with nothing to do does nothing. Every command refuses to go
on past a problem, so the recipe is mostly about what to do when one stops.

Run from the repository root. The work directory, `$RUN` below, lives outside
the repository; nothing in it is committed.

## Which model

The writing is done on the most capable model available, whatever model
runs the orchestration. A bad translation is very hard to recover from: it
passes the checks, ships in a language the reviewer does not read, and is
usually found by a user. Pay for the best output at the point it is produced.

In Claude Code, start each subagent as the agent defined for its job in
`.claude/agents/`, which sets its model:

| Job | Agent |
|---|---|
| Describing keys (step 1) | `i18n-describer` |
| Proposing glossary terms, choosing a locale's targets (step 2) | `i18n-glossary` |
| Translating a slice (step 4) | `i18n-translator` |

Do not pass a model when you start them; one passed there overrides theirs.
In another agent, set the most capable model on each subagent yourself.

## 0. Start

A run brings one branch's catalogs up to date: `master` unless you are asked
for a release branch. Each branch has its own `i18n/baseline.json`, so runs
for different branches are independent. A run for a release branch also takes
master's translations; "Translating a release branch" below says what else
changes.

```bash
TARGET=master
git fetch origin "$TARGET"
git switch -c "translations/$TARGET/$(date -u +%F)" "origin/$TARGET"
RUN=$(mktemp -d "${TMPDIR:-/tmp}/i18n-run.XXXXXX")
(cd webapp && npm ci)
```

Every script from step 2 on checks messages with the webapp's ICU rules, and
finalizing runs the Go checker too, so a run needs Go and
`webapp/node_modules`.

The branch is named `translations/<target>/<date>`, so a run for `master` and
one for a release branch on the same day never collide, and the next run can
find this one's pull request. Keep the `translations/` prefix, and push the
branch to this repository, not a fork: only such a branch may change the
non-English catalogs, and CI fails one that changes them from anywhere else.
Locally, `check_changes.mjs` and `make i18n-verify-all` go by the same branch
name; outside it they check only `en.json`.

Unattended, first make sure no run for the same target is open
(`gh pr list --base "$TARGET" --search "head:translations/$TARGET/" --state
open`). If one is, stop: when it merges, the next run picks up everything
since, because each locale's baseline records where it stopped.

## 1. Describe

A translator cannot render `Select` or `No recent session` without knowing
where it appears.

```bash
node i18n/scripts/find_empty_descriptions.mjs $RUN
```

It writes `$RUN/undescribed.json`, every key in either `en.json` with no
description, and always writes it. If it is empty, write `{}` to
`$RUN/descriptions.json` and go on. Otherwise give the keys to
`i18n-describer` subagents, about 100 keys each, with this brief:

> Read `i18n/AGENTS.md`, section "Before translating: the English". For each
> key in `<your keys>`, find where the code uses it, and write a description:
> where the string appears, what each placeholder refers to, and whatever
> disambiguates it (noun or verb, title or body, admin or end user, whether a
> quoted name is localized). Do not restate the English. Where a key carries a
> `suggested` description, use it unless the string has moved somewhere it no
> longer fits. Return the descriptions under the surfaces your keys are listed
> under, `{"<surface>": {"<key>": "<description>"}}`: `webapp` and `server`
> here, `app` for the desktop app. Change no file. Report any defect in the
> English you notice (typo, wrong preposition, hardcoded value) separately.

Merge their answers into `$RUN/descriptions.json`, then:

```bash
node i18n/scripts/fill_empty_descriptions.mjs $RUN
```

It fills only empty descriptions, the one change a run may make to `en.json`,
and writes nothing if any entry is refused: fix the refused entries and run it
again. Never edit `en.json` by hand.

A run never changes the English. Record each defect the describers found for
the PR, and leave it for a PR of its own.

Commit the descriptions on their own: `Describe the strings the <month>
translation run translates`.

## 2. Glossary

```bash
node i18n/scripts/find_new_strings.mjs $RUN
```

It writes `$RUN/strings.json`: every English string some locale will translate
in this run, once, with its description. Run the
[glossary candidate pass](../../../i18n/AGENTS.md#glossary-candidates) over it
before planning, so the worklists carry the new terms. Skipping it is the most
expensive mistake available here: one translator per locale meeting "exposure
report" with no glossary entry produces one term per locale, each defensible,
and nothing notices.

The pass has two halves:

1. **Which terms.** Choosing what is product vocabulary is an English
   decision, made once. `$RUN/strings/` holds the strings in slices one agent
   each can hold: one slice in a normal month, a few in a large catch-up. Start
   one `i18n-glossary` subagent per slice to propose the product terms its
   strings introduce, each with a definition and part of speech, following the
   candidate pass in `i18n/AGENTS.md`, and keeping any scratch file in
   `$RUN/scratch/terms-<slice>/`. Merge their proposals yourself: drop
   duplicates and terms already in the glossary, give a plural its singular's
   entry as an alias, and append the rest to `i18n/glossary/en.json`.
2. **Each locale's target.** `i18n-glossary` subagents write every new term to
   each locale's file: one locale per agent when the run adds ten terms or
   more, and three or four locales per agent when it adds fewer, since
   finding its way around the catalogs costs an agent more than a handful of
   terms do. Give each this brief:

   > Read `i18n/AGENTS.md`, section "Glossary candidates". For each term
   > `<new terms>` in `i18n/glossary/en.json`, choose the target in each of
   > `<locales>`, one locale at a time. A `doNotTranslate` term's target is
   > the term itself. For any other, search
   > `webapp/channels/src/i18n/<locale>.json` and `server/i18n/<locale>.json`
   > for every string whose English uses the term or its parts, and follow
   > how they render it. Append every new term to
   > `i18n/glossary/<locale>.json` in the order `en.json` lists them, each
   > with its `target` and a `note` that shows your evidence: the catalog
   > keys whose rendering the target follows, or "No precedent in the
   > catalogs". If you depart from the catalogs, name the keys you depart
   > from and say why. Keep any scratch file in
   > `$RUN/scratch/glossary-<locale>/`. Change no other file.

   `check_glossary.mjs` requires each locale's file to list the terms in
   `en.json`'s order, so one agent writes all of a locale's terms, in that
   order.

Once every agent has finished, check the files:

```bash
node i18n/scripts/check_glossary.mjs --upstream "origin/$TARGET"
```

Besides the files' shape, it checks each new term's targets against the
catalogs: a target that no translation of a string using the term contains,
even inflected, fails unless its note names those strings and says why. Read
the notes too: a note that cites no keys and does not say there is no
precedent is a target nobody checked, so send it back to an `i18n-glossary`
agent for that locale with the brief above. Then commit the additions on
their own (`Add the glossary terms the <month> translation run introduces`),
and list each new term in the PR.

A run never edits a term its base already has. The terms it added itself are
its own work, and it corrects them when they are wrong: the base's glossary is
what CI holds it to. Fix them here, before planning, wherever you can: edit the
locale's file, check again, and commit the fix on its own. A term found wrong
after finalizing costs more, because translations already use it:

1. Drop the translation commit, which is not pushed yet. `$RUN` keeps every
   answer.

   ```bash
   git reset HEAD~1
   git restore webapp/channels/src/i18n server/i18n i18n/baseline.json
   ```
2. Correct the terms in a commit of their own, and check again.
3. Plan again. Every item whose English uses a corrected term now carries the
   new target, so planning drops its answer and puts it back in `remaining/`.
4. Translate what remains, validate and finalize again.

Validation and CI still judge the run by the glossary as of its base, so a
term it adds cannot exempt its own translations from a check.

## 3. Plan

```bash
node i18n/scripts/plan_translations.mjs $RUN --upstream "origin/$TARGET"
```

Plan once, after the descriptions and glossary terms are committed: the
worklists carry both.

For each surface and locale, the plan compares `en.json` with the catalog, and
with `en.json` at the locale's entry in `i18n/baseline.json`. It prints one row
per locale:

- **new**: keys with nothing to start from.
- **changed**: keys with a translation to start from: their own, when the
  English changed; a renamed key's; or another key's with the identical
  English. Some are false alarms, where the translation still fits, and the
  translator says so by returning it unchanged.
- **repair**: existing translations that break a rule: a broken message, such
  as a dropped variable, which only another project's catalogs still have, an
  ICU plural missing a form, or the wrong form of address. The translator fixes each one,
  or returns it unchanged when it is right as it is; the report counts those as
  no action taken. The same ones come back each month until someone fixes
  them, which is expected.
- **carried**: renamed keys whose English and description are unchanged. The
  translation moves across with no translator involved.
- **pruned**: keys `en.json` no longer has.

A large plan is not a problem: a big feature can land hundreds of strings, and
the translate step scales with subagents. Planning stops only when something is
wrong: a worklist key with no description (step 1 was skipped), or a baseline
entry the base does not descend from. Unattended, stop and report either.

## 4. Translate, until nothing remains

The plan has already cut the work: `$RUN/remaining/<locale>/` holds every
item no answer covers yet, in slices, `01.json` onwards, each a complete
worklist of about 100 items that keeps every feature's strings together. On a
first plan that is everything; after planning again, only what changed. A
normal month is one slice per locale; a large catch-up is a dozen or so. Each
slice names, in its `answers` field, the file its translator writes.
`$RUN/worklists/` holds the whole plan, for reference; translators work only
from `remaining/`.

Start `i18n-translator` subagents over the slices in `remaining/`, as many at
once as you can; if you cannot start subagents at all, work through the slices
one by one. Give each translator up to three consecutive slices of one locale,
to work through in turn: what it learns of the locale's catalog in the first
carries to the next, and a large run then sends you a third as many reports.
Never give one translator two locales: quality drops when it switches between
languages, and a translator calibrates against its own locale's catalog. In
Claude Code a session runs at most 20 subagents at once; start the next as each
one finishes. Give each this brief:

> Read `i18n/AGENTS.md` first. Translate `<slice files>`, one after another;
> each carries the English, descriptions, glossary terms, plural forms, form of
> address and nearby translations. Write each slice's answers to the file its
> `answers` field names, under `$RUN`, in the shape `i18n/AGENTS.md` describes,
> and check each with `node i18n/scripts/validate_locale.mjs $RUN <that file>`
> until it reports no errors. Never check the whole locale: other translators
> may be working on it. Leave out any item you cannot get right, rather than
> answer it wrongly. Keep any scratch file in `$RUN/scratch/<locale>-<first
> slice>/`. Change no other file. Put everything a reviewer should know in each
> answer file's `notes`; report in at most three lines: per slice, how many
> items you answered, left out, acknowledged and noted, and any problem with
> the pipeline itself.

Then, for each locale, once every translator working on it has finished:

```bash
node i18n/scripts/validate_locale.mjs $RUN <locale>
```

It checks the locale's files together and rewrites `$RUN/remaining/<locale>/`
with whatever still has no answer, which is why no translator may still be
working on that locale, each slice naming a new answer file, or
removes it once every item has an answer. While it exists, start one
translator per slice in it with the same brief, and validate again. Give a
locale three rounds; if items still remain, drop the locale for this run by
deleting `$RUN/translations/<locale>/`, and name it in the PR. The next run
finds the same work again.

## 5. Validate

```bash
node i18n/scripts/validate_locale.mjs $RUN
```

Every error names the key and the rule. Read the `acknowledge` reasons too.
"Product name" for a string that is not one is a translator silencing a check:
send it back. An acknowledgment is a specific reason, such as "SAML stays in
English here, as in admin.saml.title", never a formula.

## 6. Finalize

```bash
node i18n/scripts/finalize.mjs $RUN
```

All or nothing, in order:

1. It refuses a plan the catalogs, `en.json` or the baseline have moved away
   from. Plan again: that keeps every answer whose item is unchanged.
2. It validates every locale's files together, and applies nothing if any has
   an error or leaves an item unanswered. Drop a locale that will not finish by
   deleting its `$RUN/translations/<locale>/`.
3. It writes every catalog: answers, carried renames, pruned keys. A rename
   still waiting on a translator keeps its old key, whose translation the next
   plan offers.
4. It runs both CI checkers, and restores every file if either fails.
5. It moves the baseline to the plan's base for each surface and locale with
   nothing left. A locale left out keeps its baseline, though its catalog is
   still pruned and its unchanged renames carried.

It writes `$RUN/report.md` for the PR, `$RUN/notes.md` with the translators'
follow-ups by kind, `$RUN/choices.md` with their choice notes, and
`$RUN/pruned.json` with the translations pruning removed. Commit the catalogs
and `i18n/baseline.json` together: `Translate the strings added and changed
since the last run`.

## 7. The pull request

Run what CI runs:

```bash
node i18n/scripts/check_changes.mjs --upstream "origin/$TARGET"
node i18n/scripts/check_glossary.mjs
```

`check_changes.mjs` works out the plan again from where the branch left
`$TARGET`,
and fails the run if it does anything else: any change to the English, to a key
outside its worklist, to an existing glossary term, or to a file other than the
catalogs, `en.json` descriptions, the glossary and the baseline. It also fails a
baseline entry moved anywhere but the base, or moved with worklist keys still
untranslated. On a project's first run, it fails a branch that translates
without adding `i18n/baseline.json`, or adds one with an entry anywhere but
the base.

Open the pull request against `$TARGET`, with `report.md` as its body, adding:

- the new glossary terms, for the reviewer to agree
- the English defects the describers found
- the locales dropped, if any

The report counts, per locale, what was translated, kept, repaired, left as it
was, acknowledged, carried and pruned. It stays short whatever the size of the
run.

Before the pull request, read `choices.md`, starting with the strings several
locales wrote a choice note on. A string many translators each had to decide
about usually has something wrong upstream of them: a product name with no
glossary term, rendered a different way in each locale, or an English
ambiguity. Raise that in `notes.md`, as a `glossary` or `english` entry under
its heading, naming the string and the locales. Do the same for any choice
note that is really another kind, such as a wrong translation elsewhere in the
catalogs (`catalog`). The rest are the translators' accounts of their work:
they stay in `$RUN`, and never go in the pull request.

Read `notes.md` too. A translator can be wrong about the pipeline, such as
saying a term has no glossary entry when its worklist carried one; check such
a claim and drop the entry if it is false.

`notes.md` is the run's follow-ups: work for pull requests of their own, which
the run does not file. Post it as comments on the pull request, headed
`### Follow-ups` as finalize wrote it, one entry per string with the locales
that raised it, for the reviewer to file. Split it to fit GitHub's 65,536
characters per comment, repeating the heading with "(continued)".

## Refreshing a run

The target moving on is not a problem in itself: the pull request stays valid
until it merges or conflicts. When the branch does need the target's changes,
to resolve a conflict or because the review needs them, merge the target into
it, then translate what the target added since the run planned.

Never rebase a run, or cherry-pick its commits onto another branch: merge, as
below. Either one gives the branch a new base, which the baseline does not
name, and a conflict in `i18n/baseline.json` along the way is easily resolved
by dropping it. On a project's first run that loses the baseline entirely, and
the next plan then cannot tell which translations' English changed.

A merge alone fails `check_changes.mjs`. The run moved every baseline to the
commit it planned against, and the merge gives the branch a newer base. A
second, smaller run on the merged branch moves them on. Each locale's baseline
on the branch still names the old base, since the target never changes
`i18n/baseline.json`. Planning from there offers only what the target added or
changed since, and starts from the branch's own catalogs, so nothing the run
already translated is offered again.

```bash
git fetch origin "$TARGET"
git switch <the run's branch>
OLD=$(git merge-base HEAD "origin/$TARGET")
git merge --no-edit "origin/$TARGET"
RUN=$(mktemp -d "${TMPDIR:-/tmp}/i18n-run.XXXXXX")
```

Start with an empty `$RUN`: nothing from the earlier run is needed. If the
merge conflicts in a catalog because the target changed it too, keep both
sides' entries. For a key both sides changed, keep the run's translation if
the key was on its worklist and the target's otherwise. `check_changes.mjs`
fails a resolution that undoes a target change outside the run's worklist,
but it cannot tell the run's translation from the target's older one, so
compare the result with the branch before the merge yourself:
`git diff ORIG_HEAD -- <catalog>` should show only the target's changes.

Then take every step from 1 on. Describe, glossary and plan find only what the
target added since `$OLD`. Commit each step as usual, naming what it covers:
`Describe the strings <target> added since <$OLD>`, and `Translate the strings
<target> added since <$OLD>`. Check as in step 7 and push without force. Leave
the pull request's report and notes as they are, and post the new run's
`report.md` and `notes.md` as new comments.

## Translating a release branch

A release branch ships master's translations wherever its English is the same
as master's, so a translation fixed on master is fixed in the release too, and
only what master has not translated yet costs a translator. Take every step
above, with `TARGET=release-X.Y`, and these differences:

- **Read this skill from the release branch**, not from master. CI checks the
  run with the release branch's own scripts, so follow the recipe they were
  written for. For another project's release branch, such as desktop's, the
  scripts and the CI that checks them come from this repository's master:
  follow this skill from master, run its `git` commands with `git -C "$P"`,
  and add `--project "$P"` to every script below, as "Translating another
  project" says. "Master" below means the project's default branch, `main`
  in some: the `upstream` its `i18n/config.json` names.
- **Fetch master too**, and plan with `--sync`, which syncs with the
  config's `upstream`:

  ```bash
  git fetch origin
  node i18n/scripts/plan_translations.mjs $RUN --upstream "origin/$TARGET" --sync
  ```

  Every key whose English is identical on master, and which master has
  translated with nothing pending, takes master's translation: it leaves the
  worklist and is counted as synced. Master's translation wins even over a
  translation this branch made itself, so one translated here before master
  had it is replaced once master has one. What is left in `remaining/` is
  English only this branch has, or that master has not translated yet:
  translate it as usual.
- **Describe and glossary** run on what remains; with most strings synced,
  they usually find little. A term this branch needs and master lacks is the
  only one a release run adds.
- **A plan with only synced translations is still a run.** Finalize and open
  the pull request: the synced translations are the fixes and catch-up from
  master. Only a plan with no worklist items and nothing synced is nothing to
  do.
- **Finalize** writes the synced translations to every locale's catalog, even
  one dropped for this run, and records the master commit in
  `i18n/sync.json`. Commit it with the catalogs and the baseline. The report's
  Synced column counts them.
- **Check** as in step 7. CI fetches the branch `i18n/sync.json` names and
  checks that every synced key holds exactly master's translation at that
  commit; run it locally the same way, with `origin/master` fetched.

## Translating another project

The desktop and mobile apps and the Calls and Playbooks plugins are translated
from here too: the same scripts, the same agents, run from this repository's
root, pointed at the project's checkout with `--project <path>`. The project's
`i18n/config.json` says where its catalogs are, and `i18n/README.md`'s "Other
projects" explains the rest. Take every step above, with these differences.

```bash
P=$(cd <the project's checkout> && pwd)   # e.g. ../desktop
TARGET=<its default branch>               # main or master, as its config's upstream says
(cd webapp && npm ci)                     # the ICU rules, here
git -C "$P" fetch origin "$TARGET"
git -C "$P" switch -c "translations/$TARGET/$(date -u +%F)" "origin/$TARGET"
RUN=$(mktemp -d "${TMPDIR:-/tmp}/i18n-run.XXXXXX")
node i18n/scripts/find_empty_descriptions.mjs --project "$P" $RUN
```

Every script takes `--project "$P"`, and `--upstream` defaults to the branch the
project's config names. A script given `$RUN` after planning finds the project
through the plan, so a translator's brief is the same as here: its
`node i18n/scripts/validate_locale.mjs $RUN <file>` checks the project's run.
Commit in `$P`, with `git -C "$P"`.

Until the projects work alike, each needs its own setup first:

| Project | Install before running | Notes |
|---|---|---|
| desktop (`mattermost/desktop`) | `npm ci` in `$P` | One surface, `app`, in `i18n/`. Its check, `npm run i18n-check`, needs the install. |
| mobile (`mattermost/mattermost-mobile`) | `npm ci` in `$P` | One surface, `app`, in `assets/base/i18n/`. Its checks re-extract `en.json` and fail an empty translation. Only the React Native app; Oxide is not translated here yet. |
| Calls (`mattermost/mattermost-plugin-calls`) | `npm ci` in `$P/webapp` and `$P/standalone`; Go | Surfaces `webapp`, `standalone` and `server`. Webapp ids are hashes: `locate` runs formatjs from `webapp/`. Its checks run `npm run i18n-check` in `webapp/` and `make i18n-verify`, which installs mmgotool into the project's `bin/`. |
| Playbooks (`mattermost/mattermost-plugin-playbooks`) | `npm ci` in `$P/webapp` | Surfaces `webapp` and `server` (in `assets/i18n/`). Webapp ids are hashes: `locate` runs formatjs from `webapp/`. Its server cannot load cs, da, fi, hr, lt, nb-NO and pt until it moves to `server/public` v0.5.0; translate them anyway. |

- **Describe.** Name `$P` in the describer's brief, as the repository whose code
  uses the keys. Where descriptions were written for the project before, such
  as by an earlier attempt, pass them to `find_empty_descriptions.mjs` with
  `--suggest <file>`, shaped `{"<surface>": {"<key>": {"english", "description"}}}`:
  a key whose English is unchanged carries one as `suggested`. On a surface
  whose ids are hashes, a description goes in `en.json` only: adding one to an
  existing message descriptor in source changes the id.
- **Glossary.** The core glossary, `i18n/glossary/` here, applies to the
  project, and the candidate pass drops its terms too. A term only the project
  uses goes in `$P/i18n/glossary/`; the glossary agents search the project's
  catalogs as well as this repository's. A run for a project never changes this
  repository: a term that belongs in the core goes in the pull request, for a
  pull request here.
- **Finalize** runs the project's `checks` instead of this repository's.
- **Every git command is the project's.** The commands in step 2, for a term
  found wrong after finalizing, and in "Refreshing a run" act on this
  repository as written. Run them in `$P` instead, with the catalog directories
  of the project's `i18n/config.json` in place of this repository's:

  ```bash
  git -C "$P" reset HEAD~1
  git -C "$P" restore <each surface's dir>
  if git -C "$P" ls-files --error-unmatch i18n/baseline.json >/dev/null 2>&1; then
      git -C "$P" restore i18n/baseline.json
  else
      rm -f "$P/i18n/baseline.json"   # the run wrote the project's first one
  fi
  ```

  ```bash
  git -C "$P" fetch origin "$TARGET"
  git -C "$P" switch <the run's branch>
  OLD=$(git -C "$P" merge-base HEAD "origin/$TARGET")
  git -C "$P" merge --no-edit "origin/$TARGET"
  ```
- **The pull request** is the project's, against `$TARGET`, and its CI runs
  `check_changes.mjs` and `check_glossary.mjs` through
  `.github/workflows/i18n-project-check.yml` here. Run them first, with
  `--project "$P"`.

A project's first run is large: every string no locale has, and every existing
translation that breaks a message, offered for repair. It also writes each ICU
catalog in code-point order, which may reorder one written otherwise. Finalize
writes the project's first `i18n/baseline.json`, which `git status` shows as a
new file: commit it with the catalogs. Later runs only advance its entries;
none creates the file again if this one is lost.

## Running unattended

A run with no person in the loop follows everything above, and also:

- **Stop rather than improvise.** A plan that stops, an `finalize.mjs` that
  restores the catalogs, or a `check_changes.mjs` failure ends the run with a
  report, not a workaround. Never pass `--no-verify` or `--base`, and never
  edit `plan.json`, a worklist, a remaining file or `i18n/baseline.json` by
  hand.
- **Never change the English, `i18n/style.json`, or a glossary term the base
  already has.** Report a defect in a note instead. CI enforces all three. A
  term the run added is its own: correct it as step 2 says, before or after
  finalizing, rather than ship translations that disagree with it.
- **Raise follow-ups on the pull request**, as step 7 says; the run files
  nothing elsewhere.
- **Partial is fine.** Drop a locale that will not validate and ship the rest.
- **On a release branch, always plan with `--sync`**, as
  "Translating a release branch" says.
- **Keep the commits apart**: descriptions, glossary terms, translations. Each
  is reviewed differently.
