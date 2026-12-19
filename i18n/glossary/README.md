# Translation glossary

Key terminology for AI-assisted translation: core product terminology shared by webapp and server, and by every other project the pipeline translates: the desktop and mobile apps and the plugins. A project can add terms only it uses in a glossary of its own, in its `i18n/glossary/`, in this same format; they are read after these, and never repeat one of them.

- `en.json` — term inventory: `term -> {definition, partOfSpeech, doNotTranslate, aliases?, commonWord?, excludes?}`.
- `<locale>.json` — one file per officially supported locale: `term -> {target, note?}`. Key set and order match `en.json` exactly. `target` is the term to propagate and holds nothing but the translated term itself. `note` carries inflection/usage guidance and records known inconsistencies or mistranslations in existing locale files that future passes must not propagate.

A term belongs here only if it is one of:

- a product, brand, edition, plan or protocol name, such as `Mattermost Professional`, `Playbooks` or `SAML`;
- a named feature, UI surface, role or setting, such as `System Console`, `collapsed reply threads` or `system admin`;
- an ordinary word that Mattermost uses in a narrower sense of its own, which every string must render the same way, such as `channel`, `post` or `pin`.

An ordinary English word used in its everyday sense does not belong, even if the catalogs render it inconsistently: `search`, `join`, `member` or `user` is translated from context. Every term is attached to each string whose English uses it, so a plain word only adds noise to the prompt and pins one rendering where context should decide. The one exception is a common word whose note names a concrete mistranslation that context alone does not prevent, such as `revoke`, which Korean once rendered as the Cancel that dismisses a dialog. Terms a translation run proposes are held to the same rule.

Targets were derived from the majority rendering in existing locale files and the community translation rules for German, French, and Dutch. Where the majority rendering is wrong, `target` carries the correct term and `note` records what the catalogs ship today — the glossary is a correction, not a mirror. `doNotTranslate` terms keep their English form in every context, including fully translated sentences, and their `target` is the term itself.

`commonWord` marks a `doNotTranslate` name that is also an ordinary English word, such as `Channels` or `Calls`. The English reads the same whether a string names the product or just starts a sentence with the word, so the translation rules do not flag a translation that leaves such a name out. The translator decides from the description.

`excludes` lists phrases in which a form of the term is ordinary English rather than the term, such as `the following` for `follow` or `React/Redux` for `reaction`. A worklist doesn't offer the term for a match inside one of them, so a translator isn't told to use its target there. Each phrase must contain a form of the term, and is matched as the term is: in any case, or for a `doNotTranslate` term as written. A term is also not offered where every match is part of a longer term's, as `notification` is in `notification area`, nor for a word that is only message syntax, as `scheme` is in `{scheme, select, dark {dark} other {light}}` and `Username` in `{{.Username}}`.

This file set is the authority for these terms. Notes state guidance directly rather than deferring to an external source, so a translation prompt needs nothing beyond the glossary itself.

The translation pipeline in [`i18n/scripts/`](../scripts/) uses it: each worklist item lists the terms its English uses, with this locale's target and note, and a translation that leaves out a `doNotTranslate` name lands only with a stated reason. `node i18n/scripts/check_glossary.mjs` checks these files in CI.
