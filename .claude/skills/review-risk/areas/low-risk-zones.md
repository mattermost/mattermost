# Docs, tests, translations

Owners: @marianunez, @lieut-data, @nickmisasi
Why it matters: these files do not ship as server or webapp code, so most changes
here need only an acknowledgement. The exceptions are changes that hide a
regression elsewhere, leak a secret, or break something people run.
Reference: `i18n/README.md` for the translation pipeline,
`e2e-tests/playwright/AGENTS.md` for end-to-end test conventions.

## High

- `secret-committed`: adds a credential, token, private key, license key or real
  customer data to any file.

## Medium

- `tests-weakened`: deletes or skips tests, adds a focused test (`.only`) that
  stops others from running, or loosens assertions, in a PR that also changes
  the production code those tests cover.
- `i18n-placeholder-changed`: changes or removes a placeholder such as `{count}`,
  or the plural or select structure, of an existing message in `en.json`, which
  can break every locale's rendering.
- `admin-procedure-docs`: changes steps admins follow for upgrades, backups,
  migrations, security settings or data retention.
- `test-infrastructure`: changes end-to-end CI scripts, runners, Dockerfiles or
  Makefiles under `e2e-tests/`, or the docs site's build scripts, which other
  pipelines run.

## Low

- `docs-content`: documentation text, images and examples.
- `tests-added-or-updated`: tests added, or updated to match a production
  change, without weakening what they check.
- `translations`: new or edited translation strings that keep their
  placeholders, including catalog updates from the translation pipeline.

## Focus hints

Anchor `tests-weakened` on the removed or loosened assertion and name the
production change it covered in `relatedLocation`. Anchor
`i18n-placeholder-changed` on the changed message and say which placeholder
moved. For `secret-committed`, anchor on the line and never repeat the value.
