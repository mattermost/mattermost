# AGENTS.md

These are the shipped webapp translation catalogs, one JSON file per locale.
[`i18n/README.md`](../../../../i18n/README.md) at the repository root explains
how they are translated. **Read [`i18n/AGENTS.md`](../../../../i18n/AGENTS.md)
before editing any of them**: it covers the traps the checkers do not explain.

The short version:

- A feature or bug fix touches only `en.json`. Never edit a non-English
  catalog unless you are doing a translation run on a `translations/*` branch:
  not to remove keys `en.json` dropped, not to fix a translation your English
  change broke. The next run prunes, retranslates and repairs them, and an edit
  anywhere else conflicts with it. CI fails any other branch that changes one.
- A native speaker's correction goes through a `translations/*` branch too,
  ideally with the corrected term added to
  [`i18n/glossary/`](../../../../i18n/glossary/). Prefer the `translate-i18n`
  skill to fill translations.
- On a `translations/*` branch, CI holds every translation a PR adds or
  changes to the rules in `i18n/AGENTS.md`, which are stricter than the
  checkers: a plural missing a form the locale uses fails, for example. Run
  `node i18n/scripts/check_changes.mjs` from the repository root to see what it
  will say, on any branch.
- `en.json` is generated from source, except for each key's `description`.
  Keys and English come from the `defaultMessage` at each call site: change the
  source string and run `npm run i18n-extract` from `webapp/channels`, never
  edit them in `en.json`.
- The `description` says where the string appears, and it is the one field you
  write by hand: in the message descriptor in source, which wins, or directly
  in `en.json`. Re-extracting keeps it. Write one for every key you add, as CI
  fails a key added without one, and read it before translating.
- Only locale catalogs belong in this directory. `gen_lang_imports.mjs` turns
  every `.json` here into a shipped language.
