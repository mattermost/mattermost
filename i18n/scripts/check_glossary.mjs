// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Check i18n/glossary/ and i18n/style.json. The translation rules read both, so
// a malformed entry would quietly change what a translation is held to.
//
//   node i18n/scripts/check_glossary.mjs [--upstream <ref> | --base <rev>]
//
// Run from the root of the repository being checked. In the monorepo, which
// holds the core glossary and style.json, it checks both. In another project,
// it checks the project's own glossary, if it has one, and that the project's
// catalogs are for exactly the locales the monorepo's are, since every project
// ships the same languages. Exits 1 on any problem:
//
//   - every file is canonical JSON: 2-space indent, trailing newline
//   - en.json entries hold definition, partOfSpeech and doNotTranslate, and
//     optionally aliases, commonWord and excludes, and nothing else
//   - partOfSpeech is noun, verb, adjective or noun/verb
//   - commonWord appears only on a doNotTranslate term
//   - each excludes phrase contains a form of its term, matched as the term is
//   - no form, term or alias, belongs to two terms
//   - every catalog is named by a locale, or mapped to one in i18n/config.json
//   - there is a <locale>.json for exactly the locales with catalogs, with the
//     same keys as en.json in the same order
//   - each holds a non-empty target, and optionally a note; a doNotTranslate
//     term's target is the term itself
//   - a project's own glossary has no form that is a form of a core term, in
//     any case
//   - style.json entries are for locales with catalogs, and hold address
//     (formal or informal), use and avoid, and optionally matchCase and
//     skipSentenceStart; no word is in both use and avoid
//
// Given --upstream or --base, also each term added since the base, where HEAD
// leaves --upstream: in each locale whose catalogs at the base translate
// strings that use the term, at least one of those translations uses the
// target, or the term's note names one of their keys and says why it departs
// (lib/glossary.mjs, departures). In a translation run a departure is a
// problem; anywhere else, a warning.
import './lib/select_project.mjs';

import {parseArgs} from 'util';

import {CONFIG, GLOSSARY_DIR, localesOf, PROJECT, STYLE, strayFiles, SURFACES} from './lib/catalogs.mjs';
import {coreTree, departures, describeDeparture, wordPattern} from './lib/glossary.mjs';
import {commitTree, mergeBase, revParse, workingTree} from './lib/repo.mjs';
import {isTranslationRun} from './lib/translation_run.mjs';

const usage = 'usage: node i18n/scripts/check_glossary.mjs [--upstream <ref> | --base <rev>]';
let options;
try {
    options = parseArgs({options: {upstream: {type: 'string'}, base: {type: 'string'}}});
} catch (e) {
    console.error(`${e.message}\n${usage}`);
    process.exit(2);
}

const EN_FIELDS = new Set(['definition', 'partOfSpeech', 'doNotTranslate', 'aliases', 'commonWord', 'excludes']);
const EN_REQUIRED = ['definition', 'partOfSpeech', 'doNotTranslate'];
const PARTS_OF_SPEECH = new Set(['noun', 'verb', 'adjective', 'noun/verb']);
const LOCALE_FIELDS = new Set(['target', 'note']);
const STYLE_FIELDS = new Set(['address', 'use', 'avoid', 'matchCase', 'skipSentenceStart']);

const root = PROJECT.root;
const tree = workingTree(root);
const problems = [];
const warnings = [];
const problem = (file, message) => problems.push(`${file}: ${message}`);
const isText = (v) => typeof v === 'string' && v.trim() !== '';
const isTextList = (v) => Array.isArray(v) && v.length > 0 && v.every(isText);

function load(file) {
    const text = tree.read(file);
    if (text === null) {
        return null;
    }
    let body;
    try {
        body = JSON.parse(text);
    } catch (e) {
        problem(file, `not JSON: ${e.message}`);
        return null;
    }
    if (!body || typeof body !== 'object' || Array.isArray(body)) {
        problem(file, 'not a JSON object');
        return null;
    }
    if (JSON.stringify(body, null, 2) + '\n' !== text) {
        problem(file, 'not in canonical form; rewrite it as JSON.stringify(body, null, 2) plus a newline');
    }
    return body;
}

const catalogLocales = new Set(Object.keys(SURFACES).flatMap((surface) => localesOf(tree, surface)));
const listLocales = (t) => new Set(t.list(GLOSSARY_DIR).filter((f) => f.endsWith('.json') && f !== 'en.json').map((f) => f.slice(0, -'.json'.length)));

for (const surface of Object.keys(SURFACES)) {
    for (const file of strayFiles(tree, surface)) {
        problem(file, `not a locale; name it a locale tag, or map the tag to it in ${CONFIG} "files"`);
    }
}

// Every project ships the monorepo's languages: the core glossary has a file
// for each of them.
if (!PROJECT.core) {
    const core = listLocales(coreTree(tree));
    for (const surface of Object.keys(SURFACES)) {
        const have = new Set(localesOf(tree, surface));
        const missing = [...core].filter((l) => !have.has(l));
        const extra = [...have].filter((l) => !core.has(l));
        if (missing.length || extra.length) {
            problems.push(`${SURFACES[surface].dir}: the monorepo ships ${[...core].sort().join(', ')}${missing.length ? `; missing ${missing.join(', ')}` : ''}${extra.length ? `; not shipped by the monorepo: ${extra.join(', ')}` : ''}`);
        }
    }
}

const enFile = `${GLOSSARY_DIR}/en.json`;
const en = load(enFile);
if (!en) {
    if (PROJECT.core || problems.length) {
        console.error(PROJECT.core ? `${enFile} is missing or unreadable` : problems.join('\n'));
        process.exit(1);
    }
    console.log('no glossary of its own; the core glossary applies');
    process.exit(0);
}

// A project's terms are read after the core's, so one that shares a form with
// a core term would quietly give a string two targets.
const coreForms = new Map();
if (!PROJECT.core) {
    const text = coreTree(tree).read(enFile);
    for (const [term, entry] of Object.entries(text ? JSON.parse(text) : {})) {
        for (const form of [term, ...(entry.aliases || [])]) {
            coreForms.set(form.toLowerCase(), term);
        }
    }
}

const owner = new Map();
for (const [term, entry] of Object.entries(en)) {
    const where = `${enFile}: "${term}"`;
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) {
        problems.push(`${where}: not an object`);
        continue;
    }
    for (const field of Object.keys(entry)) {
        if (!EN_FIELDS.has(field)) {
            problems.push(`${where}: unknown field "${field}"`);
        }
    }
    for (const field of EN_REQUIRED) {
        if (!(field in entry)) {
            problems.push(`${where}: no ${field}`);
        }
    }
    if ('definition' in entry && !isText(entry.definition)) {
        problems.push(`${where}: definition is empty`);
    }
    if ('partOfSpeech' in entry && !PARTS_OF_SPEECH.has(entry.partOfSpeech)) {
        problems.push(`${where}: partOfSpeech is ${JSON.stringify(entry.partOfSpeech)}, not one of ${[...PARTS_OF_SPEECH].join(', ')}`);
    }
    if ('doNotTranslate' in entry && typeof entry.doNotTranslate !== 'boolean') {
        problems.push(`${where}: doNotTranslate is not true or false`);
    }
    if ('commonWord' in entry && entry.commonWord !== true) {
        problems.push(`${where}: commonWord is only ever true; leave it out otherwise`);
    }
    if (entry.commonWord && !entry.doNotTranslate) {
        problems.push(`${where}: commonWord is for doNotTranslate terms only`);
    }
    if ('aliases' in entry && !isTextList(entry.aliases)) {
        problems.push(`${where}: aliases is not a non-empty list of non-empty strings`);
    }
    if ('excludes' in entry && !isTextList(entry.excludes)) {
        problems.push(`${where}: excludes is not a non-empty list of non-empty strings`);
    } else if ('excludes' in entry) {
        const forms = [term, ...(isTextList(entry.aliases) ? entry.aliases : [])];
        const contains = (phrase, form) => wordPattern(form, entry.doNotTranslate ? '' : 'i').test(phrase);
        for (const phrase of entry.excludes.filter((p) => !forms.some((form) => contains(p, form)))) {
            problems.push(`${where}: excludes "${phrase}", which has no form of the term, so it excludes nothing`);
        }
    }
    for (const form of [term, ...(isTextList(entry.aliases) ? entry.aliases : [])]) {
        if (coreForms.has(form.toLowerCase())) {
            problems.push(`${where}: "${form}" is a form of the core glossary's "${coreForms.get(form.toLowerCase())}"`);
        }
        if (owner.has(form) && owner.get(form) !== term) {
            problems.push(`${where}: "${form}" is also "${owner.get(form)}"`);
        } else if (owner.has(form)) {
            problems.push(`${where}: "${form}" is listed twice`);
        }
        owner.set(form, term);
    }
}

const glossaryLocales = listLocales(tree);
for (const locale of catalogLocales) {
    if (!glossaryLocales.has(locale)) {
        problem(`${GLOSSARY_DIR}/${locale}.json`, 'missing; every locale with a catalog has one');
    }
}

const terms = Object.keys(en);
for (const locale of [...glossaryLocales].sort()) {
    const file = `${GLOSSARY_DIR}/${locale}.json`;
    if (!catalogLocales.has(locale)) {
        problem(file, 'no catalog has this locale');
    }
    const body = load(file);
    if (!body) {
        continue;
    }
    const keys = Object.keys(body);
    const missing = terms.filter((t) => !(t in body));
    const extra = keys.filter((t) => !(t in en));
    if (missing.length) {
        problem(file, `missing ${missing.map((t) => `"${t}"`).join(', ')}`);
    }
    if (extra.length) {
        problem(file, `not in en.json: ${extra.map((t) => `"${t}"`).join(', ')}`);
    }
    if (!missing.length && !extra.length && keys.join('\n') !== terms.join('\n')) {
        problem(file, 'terms are not in en.json order');
    }
    for (const [term, entry] of Object.entries(body)) {
        const where = `${file}: "${term}"`;
        if (!entry || typeof entry !== 'object' || Array.isArray(entry)) {
            problems.push(`${where}: not an object`);
            continue;
        }
        for (const field of Object.keys(entry)) {
            if (!LOCALE_FIELDS.has(field)) {
                problems.push(`${where}: unknown field "${field}"`);
            }
        }
        if (!isText(entry.target)) {
            problems.push(`${where}: no target`);
        } else if (en[term]?.doNotTranslate && entry.target !== term) {
            problems.push(`${where}: a doNotTranslate term's target is the term itself, not "${entry.target}"`);
        }
        if ('note' in entry && !isText(entry.note)) {
            problems.push(`${where}: note is empty; leave it out instead`);
        }
    }
}

const style = (PROJECT.core && load(STYLE)) || {};
for (const [locale, entry] of Object.entries(style)) {
    const where = `${STYLE}: ${locale}`;
    if (!catalogLocales.has(locale)) {
        problems.push(`${where}: no catalog has this locale`);
    }
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) {
        problems.push(`${where}: not an object`);
        continue;
    }
    for (const field of Object.keys(entry)) {
        if (!STYLE_FIELDS.has(field)) {
            problems.push(`${where}: unknown field "${field}"`);
        }
    }
    if (entry.address !== 'formal' && entry.address !== 'informal') {
        problems.push(`${where}: address is formal or informal`);
    }
    for (const field of ['use', 'avoid']) {
        if (!isTextList(entry[field])) {
            problems.push(`${where}: ${field} is not a non-empty list of words`);
        }
    }
    for (const field of ['matchCase', 'skipSentenceStart']) {
        if (field in entry && entry[field] !== true) {
            problems.push(`${where}: ${field} is only ever true; leave it out otherwise`);
        }
    }
    if (isTextList(entry.use) && isTextList(entry.avoid)) {
        const fold = (w) => (entry.matchCase ? w : w.toLowerCase());
        const use = new Set(entry.use.map(fold));
        const both = entry.avoid.filter((w) => use.has(fold(w)));
        if (both.length) {
            problems.push(`${where}: ${both.join(', ')} in both use and avoid`);
        }
    }
}

const {upstream, base: baseRev} = options.values;
if (upstream || baseRev) {
    let translationRun;
    try {
        translationRun = isTranslationRun(root);
    } catch (e) {
        console.error(e.message);
        process.exit(2);
    }
    const base = baseRev ? revParse(root, baseRev) : mergeBase(root, 'HEAD', upstream);
    if (!base) {
        console.error(baseRev ? `cannot resolve --base ${baseRev}` : `cannot find where HEAD leaves ${upstream}; fetch it, with history`);
        process.exit(2);
    }
    if (!problems.length) {
        (translationRun ? problems : warnings).push(...departures(commitTree(root, base), tree).map(describeDeparture));
    }
}

if (warnings.length) {
    console.warn(warnings.map((w) => `warning: ${w}`).join('\n'));
}
if (problems.length) {
    console.error(problems.join('\n'));
    console.error(`\n${problems.length} problem(s)`);
    process.exit(1);
}
console.log(`glossary: ${terms.length} terms, ${glossaryLocales.size} locales; style: ${Object.keys(style).length} locales`);
