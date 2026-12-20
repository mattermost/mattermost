// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Check the translation changes a branch makes since it left its target branch,
// by default master: in CI on every pull request, at the end of a translation
// run, and by anyone editing a catalog by hand.
//
//   node i18n/scripts/check_changes.mjs [--upstream <ref> | --base <rev>]
//
// Run from the root of the repository being checked, the monorepo or a project
// with an i18n/config.json, with enough history to find the base, by default
// where HEAD leaves --upstream, which defaults to the config's upstream. The working tree is compared with the
// base, so uncommitted changes count.
//
// Every branch: each key it adds to either en.json, or whose English it
// changes, has a description, which every translator of it reads. Each
// glossary term it adds follows how the catalogs at the base render it, or its
// note says why not, as
// check_glossary.mjs --upstream checks: an error in a translation run, and a
// warning anywhere else.
//
// Only a translations/* branch changes a non-English catalog or
// i18n/baseline.json (lib/translation_run.mjs says how that is decided). Any
// other branch that does fails, even to remove keys en.json dropped or to fix
// a translation its English change broke: the next run does both, and an edit
// here conflicts with it.
//
// A translations/* branch: each translation it adds or changes passes the
// rules a translation run's answers do (lib/rules.mjs), as errors; what a run
// would have to acknowledge is printed as a warning. The catalogs as they
// stand are not checked here, so a branch is answerable only for what it
// changes.
//
// A translations/* branch that moves i18n/baseline.json is a translation run,
// since only finalize.mjs moves it, and is held to what plan_translations.mjs
// would have given it from the base:
//
//   - it changes only catalogs, baseline.json and the glossary; in en.json,
//     only descriptions that were empty; in the glossary, only new terms
//   - it removes only keys en.json no longer has, adds only worklist keys and
//     carried renames, and changes only worklist keys, repairs among them; a
//     carried rename holds the old key's translation as it is, or one held to
//     the rules for new work
//   - each baseline entry it moves, it moves to the base, and only once every
//     worklist key for that surface and locale has a translation
//
// A translations/* branch off a base with no i18n/baseline.json is a project's
// first run. One that adds or changes a translation adds the baseline, every
// entry at the base. It does not sync: with no baseline, there is no plan to
// check a sync against.
//
// A translations/* branch that moves i18n/sync.json is a run that took the
// translations another branch ships, as plan_translations.mjs --sync-from
// does, and is held to that too: the commit it names is on that branch, as
// <remote>/<from> has it, descends from the one it replaces, and every key it
// syncs holds exactly that commit's translation. A synced translation passed
// the other branch's checks, so it is not held to the rules for new work here.
import './lib/select_project.mjs';

import {parseArgs} from 'util';

import {BASELINE, catalogPath, CONFIG, formatOf, GLOSSARY_DIR, isBlank, localesOf, NOT_CATALOGS, parseCatalog, PROJECT, readBaseline, readSource, readSync, same, serializeBaseline, SOURCE, SURFACES, SYNC} from './lib/catalogs.mjs';
import {departures, describeDeparture, readGlossary, readStyle} from './lib/glossary.mjs';
import {computePlan} from './lib/plan.mjs';
import {changedFiles, commitTree, commitTrees, isAncestor, mergeBase, revParse, workingTree} from './lib/repo.mjs';
import {checkTranslation} from './lib/rules.mjs';
import {isTranslationRun, TRANSLATION_BRANCH_PREFIX} from './lib/translation_run.mjs';
import {Labels} from './lib/ui_paths.mjs';

const usage = 'usage: node i18n/scripts/check_changes.mjs [--upstream <ref> | --base <rev>]';
let options;
try {
    options = parseArgs({options: {upstream: {type: 'string', default: PROJECT.upstream}, base: {type: 'string'}}});
} catch (e) {
    console.error(`${e.message}\n${usage}`);
    process.exit(2);
}

const root = PROJECT.root;
let translationRun;
try {
    translationRun = isTranslationRun(root);
} catch (e) {
    console.error(e.message);
    process.exit(2);
}
const base = options.values.base ? revParse(root, options.values.base) : mergeBase(root, 'HEAD', options.values.upstream);
if (!base) {
    console.error(options.values.base ?
        `cannot resolve --base ${options.values.base}` :
        `cannot find where HEAD leaves ${options.values.upstream}; fetch it, with history (fetch-depth: 0)`);
    process.exit(2);
}

const head = workingTree(root);
const then = commitTree(root, base);
const errors = [];
const warnings = [];

const sourceDir = (surface) => `${SURFACES[surface].dir}/${SOURCE}`;
const catalogOf = (tree, surface, locale) => {
    const text = tree.read(catalogPath(surface, locale));
    return text === null ? new Map() : parseCatalog(text, surface).map;
};

// The locales the branch renamed, such as pt to pt-PT, each to its old name:
// on every surface, its catalog is the old name's as it was.
const renamedFrom = findLocaleRenames();

// What the branch did to each catalog: keys it added, changed and removed. A
// renamed locale's catalog is compared with its old name's.
const changes = {};
for (const surface of Object.keys(SURFACES)) {
    changes[surface] = {};
    const renamed = new Set(renamedFrom.values());
    for (const locale of new Set([...localesOf(then, surface), ...localesOf(head, surface)])) {
        if (renamed.has(locale)) {
            continue;
        }
        const before = catalogOf(then, surface, renamedFrom.get(locale) ?? locale);
        const after = catalogOf(head, surface, locale);
        const c = {added: [], changed: [], removed: []};
        for (const [k, v] of after) {
            if (!before.has(k)) {
                c.added.push(k);
            } else if (!same(before.get(k), v)) {
                c.changed.push(k);
            }
        }
        c.removed = [...before.keys()].filter((k) => !after.has(k));
        changes[surface][locale] = {...c, before, after};
    }
}

// A base with no baseline is before the project's first run: there is no plan
// to hold the run to, but the run writes the first baseline, at its base.
// Outside a translation run, moving it is an error of its own, below.
const firstRun = translationRun && then.read(BASELINE) === null;
const syncMoved = translationRun && head.read(SYNC) !== then.read(SYNC);
const baselineMoved = translationRun && !firstRun && (serializeBaseline(readBaseline(head)) !== serializeBaseline(renameBaseline(readBaseline(then))) || syncMoved);

// What a run was given to do: the plan from the base, as the run made it.
let plan = null;
let planError = null;
if (baselineMoved) {
    try {
        const sync = syncMoved ? syncedWith() : null;
        plan = computePlan({tree: describedBy(then, head), history: commitTrees(root), base, sync});
    } catch (e) {
        planError = e.message;
    }
}

/** The commit the branch's i18n/sync.json names, once it is shown to be one the run could sync with. */
function syncedWith() {
    const sync = readSync(head);
    if (!sync) {
        throw new Error(`${SYNC} removed; a run only moves it on`);
    }
    const remote = options.values.upstream.split('/')[0];
    const branch = revParse(root, `${remote}/${sync.from}`);
    if (!branch) {
        throw new Error(`${SYNC} names ${sync.from}, but ${remote}/${sync.from} is not here; fetch it, with history`);
    }
    if (!revParse(root, sync.commit) || !isAncestor(root, sync.commit, branch)) {
        throw new Error(`${SYNC}: ${sync.commit} is not on ${remote}/${sync.from}`);
    }
    const was = readSync(then);
    if (was && !isAncestor(root, was.commit, sync.commit)) {
        throw new Error(`${SYNC}: moved from ${was.commit} to ${sync.commit}, which does not descend from it; a sync never goes back`);
    }
    return sync;
}

// Outside a translation run: no change to a non-English catalog or the baseline.
// The catalogs are where the base's config or the branch's says, so a branch
// cannot drop a surface from the config to edit its catalogs.
const catalogDirs = new Set(Object.values(SURFACES).map(({dir}) => dir));
try {
    for (const s of Object.values(JSON.parse(then.read(CONFIG) ?? '{}').surfaces || {})) {
        if (typeof s?.dir === 'string') {
            catalogDirs.add(s.dir.replace(/\/+$/, ''));
        }
    }
} catch {
    // A base config that does not parse names no catalogs.
}
const isLocaleCatalog = (file) => [...catalogDirs].some((dir) => {
    const name = file.slice(dir.length + 1);
    return file.startsWith(`${dir}/`) && name.endsWith('.json') && !name.includes('/') && !NOT_CATALOGS.has(name);
});
if (!translationRun) {
    for (const file of changedFiles(root, base).filter((f) => isLocaleCatalog(f) || f === BASELINE || f === SYNC)) {
        errors.push(`${file}: changed outside a translation run. Only a ${TRANSLATION_BRANCH_PREFIX}* branch changes a non-English catalog, ${BASELINE} or ${SYNC}, even to remove keys en.json dropped or to fix a translation the English change broke; revert it, and the next translation run does both`);
    }
}

// A translation run: what it writes is held to the rules for new work. A run
// is judged by the glossary it started from, so a term it adds cannot exempt
// its own translations. The UI paths it writes are checked against the labels
// as the branch leaves them, so one that corrects a label and the paths that
// name it together passes. A rename that carries the base's translation as it
// is is not new work: it is the catalog's own translation under a new key,
// checked as the old key was. One that carries any other translation, such as
// one an earlier run on the branch repaired before the target renamed its key,
// is new work.
const guidance = baselineMoved ? then : head;
for (const surface of translationRun ? Object.keys(SURFACES) : []) {
    const en = readSource(head, surface);
    for (const [locale, {added, changed, after}] of Object.entries(changes[surface])) {
        const glossary = readGlossary(guidance, locale);
        const style = readStyle(guidance, locale);
        const carry = plan?.surfaces[surface].locales[locale]?.carry || {};
        const synced = plan?.surfaces[surface].locales[locale]?.sync || {};
        const labels = new Labels(head, locale);
        for (const k of [...added, ...changed]) {
            const value = after.get(k);
            if (!en.has(k) || isBlank(value) || (carry[k] && same(value, changes[surface][locale].before.get(carry[k]))) || (k in synced && same(value, synced[k]))) {
                continue;
            }
            for (const f of checkTranslation({item: en.get(k), value, locale, surface, glossary, style, labels})) {
                (f.severity === 'error' ? errors : warnings).push(`${catalogPath(surface, locale)}: ${k}: ${f.message}`);
            }
        }
    }
}

// Every branch: a key it adds to en.json, or whose English it changes, says
// where it appears. Extraction empties the description of a reworded key, so
// the author, who has the string's code in front of them, writes it again.
for (const surface of Object.keys(SURFACES)) {
    const before = readSource(then, surface);
    const where = formatOf(surface) === 'icu' ? 'in its message descriptor or in en.json' : 'in en.json';
    for (const [k, {english, description}] of readSource(head, surface)) {
        if (description.trim()) {
            continue;
        }
        if (!before.has(k)) {
            errors.push(`${sourceDir(surface)}: ${k}: added with no description. Say where the string appears and what its variables are, ${where}; i18n/README.md says how`);
        } else if (!same(before.get(k).english, english)) {
            errors.push(`${sourceDir(surface)}: ${k}: English changed with no description. Write it again for the new English, ${where}, reusing the old text only if it still fits; i18n/README.md says how`);
        }
    }
}

if (baselineMoved) {
    checkRun();
}
if (firstRun) {
    checkFirstBaseline();
}

/**
 * The locales the branch renamed, each to its old name: a locale the base did
 * not have whose catalog on every surface is, as it was, the catalog of one the
 * branch no longer has.
 */
function findLocaleRenames() {
    const all = (tree) => new Set(Object.keys(SURFACES).flatMap((surface) => localesOf(tree, surface)));
    const was = all(then);
    const now = all(head);
    const gone = [...was].filter((locale) => !now.has(locale));
    const renamed = new Map();
    for (const locale of [...now].filter((l) => !was.has(l))) {
        const from = gone.find((old) => ![...renamed.values()].includes(old) &&
            Object.keys(SURFACES).every((surface) => then.read(catalogPath(surface, old)) === head.read(catalogPath(surface, locale))));
        if (from) {
            renamed.set(locale, from);
        }
    }
    return renamed;
}

/** baseline, with each renamed locale's entries under its new name. */
function renameBaseline(baseline) {
    for (const [locale, from] of renamedFrom) {
        for (const entries of Object.values(baseline)) {
            if (from in entries) {
                entries[locale] = entries[from];
                delete entries[from];
            }
        }
    }
    return baseline;
}

/**
 * A project's first run: finalize.mjs writes i18n/baseline.json, every entry at
 * the run's base. Without it the next plan cannot tell which translations'
 * English changed. An entry anywhere else names English the catalogs were not
 * translated against, as when a run's commits are rebased or cherry-picked
 * onto a new base.
 */
function checkFirstBaseline() {
    if (syncMoved) {
        errors.push(`translation run: ${SYNC}: a project's first run cannot sync, since it has no baseline to plan the sync against. Finish the first run without syncing, and sync in the next`);
    }
    if (head.read(BASELINE) === null) {
        const translated = Object.values(changes).flatMap((byLocale) => Object.values(byLocale)).some((c) => c.added.length || c.changed.length);
        if (translated) {
            errors.push(`translation run: ${BASELINE}: missing. A project's first run writes it, and finalize.mjs did; commit it with the catalogs. If it was lost moving the run's commits to a new base, run the translate-i18n skill again on this branch rather than write one by hand`);
        }
        return;
    }
    const now = readBaseline(head);
    for (const surface of Object.keys(SURFACES)) {
        for (const [locale, to] of Object.entries(now[surface])) {
            if (to !== base) {
                errors.push(`translation run: ${BASELINE}: ${surface}/${locale} is ${to}, but a project's first baseline is at the run's base, ${base}. A run moved to a new base by rebase or cherry-pick needs a second run there; the translate-i18n skill's "Refreshing a run" says how`);
            }
        }
    }
}

/**
 * tree, with the empty descriptions in its en.json files filled from from's. A
 * run fills descriptions before it plans, and that is the one change to en.json
 * it may make, so the base described by the head is the tree the run planned
 * from. A description decides whether a rename carries its translation.
 */
function describedBy(tree, from) {
    return {
        ...tree,
        read(rel) {
            const text = tree.read(rel);
            const surface = Object.keys(SURFACES).find((s) => rel === sourceDir(s));
            if (!surface || text === null) {
                return text;
            }
            const described = readSource(from, surface);
            const fill = (k, entry) => {
                const description = described.get(k)?.description;
                if (description && !(entry.description || '').trim()) {
                    entry.description = description;
                }
            };
            const raw = JSON.parse(text);
            if (SURFACES[surface].list) {
                raw.forEach((entry) => fill(entry.id, entry));
            } else {
                Object.entries(raw).filter(([, v]) => typeof v === 'object').forEach(([k, v]) => fill(k, v));
            }
            return JSON.stringify(raw);
        },
    };
}

function checkRun() {
    const fail = (message) => errors.push(`translation run: ${message}`);

    const allowed = (file) => file === BASELINE || file === SYNC ||
        (file !== CONFIG && Object.values(SURFACES).some(({dir}) => file.startsWith(`${dir}/`) && file.endsWith('.json') && !file.slice(dir.length + 1).includes('/'))) ||
        (file.startsWith(`${GLOSSARY_DIR}/`) && file.endsWith('.json'));
    for (const file of changedFiles(root, base)) {
        if (!allowed(file)) {
            fail(`${file}: a run changes only the catalogs, ${BASELINE} and ${GLOSSARY_DIR}/`);
        }
    }

    for (const surface of Object.keys(SURFACES)) {
        const before = readSource(then, surface);
        const after = readSource(head, surface);
        for (const k of new Set([...before.keys(), ...after.keys()])) {
            const b = before.get(k);
            const a = after.get(k);
            if (!a || !b) {
                fail(`${sourceDir(surface)}: ${k}: ${a ? 'added' : 'removed'}; a run never changes the English`);
            } else if (!same(a.english, b.english)) {
                fail(`${sourceDir(surface)}: ${k}: the English changed; a run never changes the English`);
            } else if (a.description !== b.description && b.description.trim()) {
                fail(`${sourceDir(surface)}: ${k}: a run writes only descriptions that were empty, and this one was not`);
            }
        }
    }

    const files = new Set([...then.list(GLOSSARY_DIR), ...head.list(GLOSSARY_DIR)].filter((f) => f.endsWith('.json')));
    for (const f of files) {
        const file = `${GLOSSARY_DIR}/${f}`;
        const b = JSON.parse(then.read(file) ?? '{}');
        const a = JSON.parse(head.read(file) ?? '{}');
        for (const [term, entry] of Object.entries(b)) {
            if (!(term in a)) {
                fail(`${file}: "${term}" removed; a run only adds terms`);
            } else if (JSON.stringify(a[term]) !== JSON.stringify(entry)) {
                fail(`${file}: "${term}" changed; a run only adds terms, and a correction is a pull request of its own`);
            }
        }
    }

    if (planError) {
        fail(planError);
        return;
    }

    const was = readBaseline(then);
    const now = readBaseline(head);
    for (const surface of Object.keys(SURFACES)) {
        for (const locale of new Set([...Object.keys(was[surface]), ...Object.keys(now[surface])])) {
            const from = was[surface][locale];
            const to = now[surface][locale];
            if (from === to) {
                continue;
            }
            if (!to) {
                fail(`${BASELINE}: ${surface}/${locale} removed`);
                continue;
            }
            if (to !== base && isAncestor(root, to, base)) {
                fail(`${BASELINE}: ${surface}/${locale} moved to ${to}, but a run moves it to its base, ${base}. If its target branch has moved on since the run planned, run the translate-i18n skill again on the merged branch to translate what the target added; its "Refreshing a run" says how`);
                continue;
            }
            if (to !== base) {
                fail(`${BASELINE}: ${surface}/${locale} moved to ${to}, but a run moves it to its base, ${base}`);
                continue;
            }
            const after = changes[surface][locale]?.after || new Map();
            const unanswered = Object.keys(plan.surfaces[surface].locales[locale]?.items || {}).filter((k) => isBlank(after.get(k)));
            if (unanswered.length) {
                fail(`${BASELINE}: ${surface}/${locale} moved, but ${unanswered.length} worklist key(s) have no translation, such as ${unanswered.slice(0, 3).join(', ')}`);
            }
        }
    }

    for (const [surface, byLocale] of Object.entries(changes)) {
        for (const [locale, {added, changed, removed, after}] of Object.entries(byLocale)) {
            const l = plan.surfaces[surface].locales[locale];
            const where = catalogPath(surface, locale);
            if (!l) {
                if (added.length || changed.length || removed.length) {
                    fail(`${where}: a catalog the base does not have; adding a locale is a pull request of its own`);
                }
                continue;
            }
            if (head.read(where) === null) {
                fail(`${where}: removed; removing a locale is a pull request of its own`);
                continue;
            }
            for (const k of removed) {
                if (!(k in l.prune)) {
                    fail(`${where}: ${k} removed, but en.json still has it`);
                }
            }
            const synced = l.sync || {};
            for (const [k, value] of Object.entries(synced)) {
                if (!same(after.get(k), value)) {
                    fail(`${where}: ${k} does not hold the translation ${plan.sync.from} has at ${plan.sync.commit}, which a sync takes`);
                }
            }
            for (const k of [...added, ...changed]) {
                if (k in synced) {
                    continue;
                }
                if (l.carry[k]) {
                    if (isBlank(after.get(k))) {
                        fail(`${where}: ${k} is a rename of ${l.carry[k]}, but has no translation`);
                    }
                } else if (!l.items[k]) {
                    fail(`${where}: ${k} changed, but it is not in this locale's worklist`);
                }
            }
        }
    }
}

// A glossary that does not parse is check_glossary.mjs's to report.
let departed = [];
try {
    departed = departures(then, head).map(describeDeparture);
} catch {
    departed = [];
}
(translationRun ? errors : warnings).push(...departed);

for (const w of warnings) {
    console.log(`warning: ${w}`);
}
for (const e of errors) {
    console.error(`error: ${e}`);
}
const touched = Object.values(changes).flatMap((byLocale) => Object.values(byLocale)).reduce((n, c) => n + c.added.length + c.changed.length + c.removed.length, 0);
let mode = baselineMoved ? ', checked as a translation run' : '';
if (!translationRun) {
    mode = ', outside a translation run, so only en.json is checked';
}
console.log(`\n${touched} catalog entries changed since ${base}${mode}: ${errors.length} error(s), ${warnings.length} warning(s)`);
process.exit(errors.length ? 1 : 0);
