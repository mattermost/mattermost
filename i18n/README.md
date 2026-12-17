# Translations

Mattermost's webapp and server ship in every language with a catalog in
[`webapp/channels/src/i18n/`](../webapp/channels/src/i18n/) and
[`server/i18n/`](../server/i18n/). English is the source, in each directory's
`en.json`. The other catalogs are translated by AI agents, not by hand: once a
month, a translation run brings every catalog up to date with the English and
opens one pull request for a person to review.

This page explains how that works. [`AGENTS.md`](./AGENTS.md) is the brief for
the agents that do the translating, and the
[`translate-i18n` skill](../.claude/skills/translate-i18n/SKILL.md) is the
recipe they follow for a run.

## What a contributor does

- **Change only `en.json`.** A feature or bug fix adds and rewords English
  strings and leaves every other catalog alone, with no exceptions: not to
  remove keys `en.json` dropped, not to fix a translation the English change
  broke. The next automated run prunes, translates and repairs them, and an
  edit anywhere else conflicts with it, so CI fails any branch but a
  `translations/*` one that changes a non-English catalog or `baseline.json`. On the webapp, `en.json` is generated: change the
  `defaultMessage` in source and run `npm run i18n-extract` from
  `webapp/channels`. On the server, use the id in code and run
  `make i18n-extract` from `server`, which adds it to `en.json` with an empty
  English translation and removes ids the code no longer uses; then write the
  new entry's English and description in `en.json`.
- **Describe every string you add.** Each `en.json` entry has a `description`:
  where the string appears and what its variables refer to. Every translator,
  in every language, reads it, and it is usually the difference between a
  correct translation and a plausible one. CI fails a pull request that adds a
  key without one. On the webapp it can go in the message descriptor in source,
  which wins, or in `en.json`; on the server, in `en.json`.
- **Remove a wrong translation rather than rewriting it.** Delete its key from
  that locale's catalog, in a pull request of its own from a `translations/*`
  branch of this repository, such as `translations/master/fix-ru-archive`. The product shows the
  English until the next automated run translates the string again, with the
  same context and checks as any other. Don't blank the value instead: an
  empty translation fails CI. If the fault is a product term, add it to the
  [glossary](./glossary/) so later runs use it too.
- **Adding or removing a language** is a deliberate change across several
  files: `TestSupportedLocalesAreInSync` fails if the catalogs, the Go
  `supportedLocales` list and the webapp `languages` map disagree.
- **Renaming a language**, such as `pt` to `pt-PT`, is a pull request of its
  own on a `translations/*` branch: move each catalog and glossary file to the
  new name as it is, and its entries in `baseline.json` and, if it has one, in
  `style.json` with it.
  `check_changes.mjs` recognizes the move and keeps the language's history.

## Contributing translations

If you speak one of these languages natively, we'd welcome your help, but
generally not as edits to the catalogs: a pull request that rewrites existing
translations will be closed.

- **Review your language's glossary.** `glossary/<locale>.json` gives each
  product term in [`glossary/en.json`](./glossary/en.json) its translation in
  that language, and every run uses it, so one wrong term shows up wherever
  that term appears. A pull request that corrects a term is welcome when it
  explains why, for each term it changes: which strings read wrongly with the
  current term, or where it is inconsistent with what the catalog already
  says. A change that replaces one correct word with another you prefer will
  be closed, since later runs would use the new word while the catalog keeps
  the old one.
- **Report a wrong translation.** Open an issue naming the language, where the
  string appears in the product, and what is wrong with it. A maintainer
  removes the translation, as described above, so the next run translates it
  again. If the fault is a glossary term, say so: a run translates only
  strings that are new or changed, so a term fixed in the glossary also needs
  the translations that use it removed.

## How a run works

A run brings one branch's catalogs, `master`'s or a release branch's, up to
date with that branch's English, and produces one pull request. Every run
takes the same steps in the same order, and a step with nothing to do does
nothing. Scripts do everything that can be decided mechanically and checked;
agents do the writing, and the two hand files to each other:

| Step | Script | Writes | Then an agent |
|---|---|---|---|
| 1 | `find_empty_descriptions.mjs` | the keys with no description | writes one for each |
| 2 | `fill_empty_descriptions.mjs` | those descriptions into `en.json`, and nothing else | |
| 3 | `find_new_strings.mjs` | every English string the run will translate | adds new product terms to the glossary, with a target per language |
| 4 | `plan_translations.mjs` | each language's work, cut into slices | one translator per slice writes its answers |
| 5 | `validate_locale.mjs` | whatever no answer covers yet, as new slices | more translators take what remains, until nothing does |
| 6 | `finalize.mjs` | the catalogs and the baseline, all or nothing, a report and the translators' notes | opens the pull request |

The scripts are in [`scripts/`](./scripts/), and each one's header states what
it does. They keep their working files in a directory outside the repository,
so nothing but the result is committed. They check messages with the
webapp's ICU rules, and finalizing also runs the Go checker, so a run needs Go
and `webapp/node_modules` (`npm ci` in `webapp/`). The agents that write
descriptions, glossary terms and translations are defined in
[`.claude/agents/`](../.claude/agents/), which runs them on the most capable
model available, whatever model runs the orchestration.

**Only what changed is translated.** [`baseline.json`](./baseline.json) records,
for each surface and language, the commit whose English that catalog was last
brought fully up to date with. A run compares the English now with the English
then, and the plan lists only what is new or reworded since, plus keys to
remove. A language a run could not finish keeps its baseline, so the next run
finds the same work again.

**A release branch ships master's translations.** A run on a release branch
takes, from master as merged, the translation of every string whose English is
the same on both branches and that master has translated and has nothing
pending on, with no translator involved. That includes a fix master made to an
existing translation. Only what master has not translated yet, or English the
release branch alone has, goes to a translator, and master's translation
replaces it once master has one. `sync.json`, on the release
branch, records the master commit its catalogs last took.

**Existing translations are reused wherever they still fit.** A reworded
string goes to the translator with its old translation, which it may keep. A
renamed key keeps its translation, untouched if its English and description
are unchanged. A new key whose English another key already translates starts
from that translation. The translator sees each one's context, and decides.

**Old defects are offered for repair.** Some existing translations break a
rule new work is held to: a plural missing a form the language uses, or the
wrong form of address. Every run lists them, and the translator fixes them, or
leaves one as it is when it is right in context. The report counts those left
as no action taken.

**Terms stay consistent.** The [glossary](./glossary/) holds the product's
vocabulary, its translation in each language, and the names that stay in
English. Before anything is translated, a run adds the new terms its strings
introduce, so every language and every translator uses one agreed word.
[`style.json`](./style.json) records how each language addresses the user,
formally or informally.

**The work is split so one translator holds a whole feature.** Each slice is
about 100 strings and never splits a feature's strings, the keys that share
the first two parts of their name, unless the feature alone is too big. A
normal month is one slice per language; a large backlog is a dozen or so.

## How it is kept safe

- **Every translation is checked before it lands.** Errors, such as a broken
  or missing variable, a plural missing a form, an empty value, damaged
  characters, or a sentence left in English, never land. Softer findings that
  are usually mistakes but sometimes right, such as a product name left out,
  the wrong form of address, or a path like "Settings > Display" that names a
  step differently from the label the product shows, land only with a written
  reason, which goes in the pull request. [`AGENTS.md`](./AGENTS.md#the-rules) lists them all.
- **Only a `translations/*` branch changes a non-English catalog.** CI tells
  `scripts/check_changes.mjs` and `make i18n-verify-all` which kind of pull
  request it is, in `I18N_TRANSLATION_RUN`: `true` for a `translations/*`
  branch of this repository, `false` for anything else, a fork's included.
  Run locally, unset, they go by the current branch's name. Anywhere else, a
  change to a non-English catalog, `baseline.json` or `sync.json` fails, and
  only `en.json` is checked, since a change to the English may leave the
  translations behind until the next run.
- **CI checks every pull request** that touches the catalogs with
  `scripts/check_changes.mjs`: each `en.json` key it adds has a description,
  and on a `translations/*` branch, each translation it adds or changes passes
  the same rules. A `translations/*` pull request that moves `baseline.json`
  is a translation run, and CI works out the plan
  again from where it branched and fails it if it does anything else: changes
  the English, touches a key outside its plan, edits an existing glossary term,
  or changes any file but the catalogs, the empty descriptions, new glossary
  terms and the baseline. On a project with no `baseline.json` yet, a
  `translations/*` pull request that translates is its first run, and fails
  unless it adds the baseline with every entry at its base. A run that moves
  `sync.json` must name a commit on the branch it syncs with, newer than the
  last, and every string it syncs must hold exactly that commit's
  translation. A new term's translation must follow how the catalogs already
  render it, or its note must name the strings it departs from and say why:
  an error in a translation run, a warning anywhere else.
- **A description a pull request makes untrue is corrected before it lands.**
  A run never rewrites a description, so one that still names a page, setting
  or variable a pull request renamed would stay wrong for good, and most such
  descriptions belong to strings the pull request never touched. On a pull
  request that changes either `en.json`,
  [`i18n-descriptions.yml`](../.github/workflows/i18n-descriptions.yml) has an
  agent read the diff against the keys it changed and every key in the same
  features, and correct the descriptions it made untrue, or empty one it
  cannot correct with confidence. It commits them to an agent's branch, and
  suggests them, with a patch, in a comment on anyone else's. It changes only
  descriptions, and its result passes `check_changes.mjs`.
  `scripts/find_stale_descriptions.mjs` lists what it reviews and
  `scripts/fix_stale_descriptions.mjs` writes its answers.
- **Finalizing is all or nothing.** It refuses a plan the repository has moved
  away from, applies nothing if any answer has an error, runs both catalog
  checkers on the result, and restores every file if either fails.

## Reviewing a translation pull request

The reviewer reads few of these languages, so the pull request is built to be
judged without reading every translation. Its description is the run's report:

- per language, how many strings were translated, reworded but kept,
  repaired, left as they were, acknowledged as a soft finding that is right,
  carried over from renamed keys, and removed
- the new glossary terms, for someone to agree, since they bind every later
  run
- any language left for the next run

The follow-ups follow in comments, grouped by kind, once per string with the
languages that raised them: defects in the English, in the descriptions and in
the glossary, and wrong translations found elsewhere in the catalogs. Each is
for a pull request of its own, for the reviewer to file; a run fixes none of
them. The translators' accounts of their own choices stay in the run's work
directory. The run reads them for what several languages noticed, such as a
product name with no glossary term, and raises that as a follow-up instead.

The changes to `en.json` in a run are only descriptions that were empty. A
translation run never changes the English; a defect it finds is reported, for
a pull request of its own.

When a run's pull request needs its target branch's changes, the target is
merged into it, and a second run on the merged branch translates only what the
target added since. A merge alone fails CI, since every baseline the run moved
names the commit it planned against. The skill's "Refreshing a run" says how.

## Other projects

The same pipeline translates the desktop app
([mattermost/desktop](https://github.com/mattermost/desktop)), the mobile app
([mattermost/mattermost-mobile](https://github.com/mattermost/mattermost-mobile)),
and the Calls and Playbooks plugins. The scripts stay here, and run from this
repository's root against the other one's checkout, named with
`--project <path>`. What differs
from project to project is in that project's `i18n/`:

- **`config.json`** names its catalog directories, its surfaces, each with the
  format of its messages: `icu`, like the webapp's, or `go`, like the server's.
  It maps a locale to its file where the project names it otherwise, such as
  `zh_Hans.json` for `zh-CN`. For a surface whose keys are hashes of the
  English rather than names, it gives a command that prints each key's source
  file, so a translator gets the strings of one file together. It also lists the
  commands that check the project's catalogs, which finalizing runs, and the
  branch a run targets.
- **`baseline.json`**, as here.
- **`glossary/`**, optionally: terms only that project uses, such as "system
  tray" on desktop, read after the [core glossary](./glossary/), which applies
  to every project. A project term never repeats a core one.

Every project ships exactly the languages this one does, under the same names,
and [`style.json`](./style.json) applies to all of them. Each project's `en.json`
carries a description for every string, as this one's does, and its extraction
keeps them. A project's CI runs `check_glossary.mjs` and `check_changes.mjs`
through [`i18n-project-check.yml`](../.github/workflows/i18n-project-check.yml),
and its own catalog checks itself.

A project's first run translates every string no locale has yet, and offers
for repair every existing translation that breaks a message, such as a dropped
variable, as well as the plural and address defects every run offers. The
monorepo's checkers keep its own catalogs free of broken messages, so here a
repair is only ever one of the other two.

## Where things live

| | Webapp | Server |
|---|---|---|
| Catalogs | `webapp/channels/src/i18n/<locale>.json` | `server/i18n/<locale>.json` |
| Message syntax | ICU MessageFormat (react-intl) | Go `text/template` and plural maps |
| Checker | `npm run i18n-verify-translations -- --warn-missing-keys` | `make i18n-verify` |

| | |
|---|---|
| [`config.json`](./config.json) | The catalogs' surfaces, their formats, and the checks finalizing runs |
| [`glossary/`](./glossary/) | Product terms, their target in each language, and the names that stay in English |
| [`style.json`](./style.json) | How each language addresses the user, and the pronouns that would mean the other form |
| [`baseline.json`](./baseline.json) | For each surface and language, the commit whose English its catalog was last brought up to date with |
| `sync.json` | On a release branch, the master commit whose translations its catalogs last took |
| [`scripts/`](./scripts/) | The translation pipeline, and the checks CI runs |

`make i18n-verify-all`, from `server`, runs every check CI runs on the
catalogs, the glossary and the pipeline; outside a translation run, it checks
only each `en.json` of the catalogs. `node i18n/scripts/check_changes.mjs`,
from the repository root, shows what CI will say about a branch's
translations.
