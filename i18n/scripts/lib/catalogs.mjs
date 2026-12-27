// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// A project's catalog surfaces, read and written the way their checkers
// require. Every script runs from the root of the repository it translates,
// whose i18n/config.json names them (see i18n/README.md):
//
//   {
//     "core": true,
//     "upstream": "origin/master",
//     "surfaces": {
//       "<name>": {"dir": "<catalog directory>", "format": "icu" | "go",
//                  "files": {"<locale>": "<file name>"}, "locate": {"command": [...], "cwd": "..."}}
//     },
//     "checks": [{"name": "...", "command": [...], "cwd": "..."}]
//   }
//
// icu  <dir>/<locale>.json  {"<key>": "<ICU message>"}, keys in code-point
//      order. en.json is {"<key>": {defaultMessage, description}}.
// go   <dir>/<locale>.json  [{"id", "translation"}], in no particular order; a
//      translation is a string or a map of plural forms. en.json entries also
//      carry a description.
//
// Locales are named as BCP 47 tags, pt-BR and zh-CN, everywhere but on disk:
// files maps a locale to the name of its catalog where a project names it
// otherwise, zh_Hans for zh-CN. locate, for a surface whose keys are hashes
// rather than names, prints {"<key>": "<source file>"}, so the work is cut by
// source file instead of by key prefix.
//
// The core project, the monorepo, holds the glossary every project shares and
// i18n/style.json. Another project may add terms of its own in its
// i18n/glossary/, which are read after the core's.
//
// Both formats are written with a 2-space indent and a trailing newline, and
// neither escapes HTML, which is what both checkers compare a file against.
import fs from 'fs';
import path from 'path';
import {fileURLToPath} from 'url';

export const CONFIG = 'i18n/config.json';
export const SOURCE = 'en.json';
export const BASELINE = 'i18n/baseline.json';
export const SYNC = 'i18n/sync.json';
export const GLOSSARY_DIR = 'i18n/glossary';
export const STYLE = 'i18n/style.json';
const FORMATS = new Set(['icu', 'go']);
const RESERVED = new Set(['acknowledge', 'notes']);

// The monorepo these scripts belong to, which holds the core glossary and style.
export const TOOLKIT_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

/**
 * A project's i18n/config.json, checked. root is the repository the scripts
 * run against: I18N_ROOT if set, otherwise the current directory.
 */
export function readConfig(root) {
    const file = path.join(root, CONFIG);
    let raw;
    try {
        raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    } catch (e) {
        throw new Error(e.code === 'ENOENT' ?
            `no ${CONFIG} in ${root}: run from the root of a repository the translation pipeline knows` :
            `${file}: ${e.message}`);
    }
    const problems = [];
    const surfaces = {};
    for (const [name, s] of Object.entries(raw.surfaces || {})) {
        if (RESERVED.has(name)) {
            problems.push(`surface "${name}" is a reserved name`);
        }
        if (!s || typeof s.dir !== 'string' || !FORMATS.has(s.format)) {
            problems.push(`surface "${name}" needs a dir and a format, icu or go`);
            continue;
        }
        const files = s.files || {};
        for (const locale of Object.keys(files)) {
            try {
                Intl.getCanonicalLocales(locale);
            } catch {
                problems.push(`surface "${name}": "${locale}" is not a locale tag, such as pt-BR`);
            }
        }
        surfaces[name] = {dir: s.dir.replace(/\/+$/, ''), format: s.format, list: s.format === 'go', files, byFile: Object.fromEntries(Object.entries(files).map(([l, f]) => [f, l])), locate: s.locate || null};
    }
    if (!Object.keys(surfaces).length) {
        problems.push('no surfaces');
    }
    for (const c of raw.checks || []) {
        if (!c || typeof c.name !== 'string' || !Array.isArray(c.command) || !c.command.length) {
            problems.push(`check ${JSON.stringify(c)} needs a name and a command`);
        }
    }
    if (problems.length) {
        throw new Error(`${file}:\n  ${problems.join('\n  ')}`);
    }
    return {root, core: raw.core === true, upstream: raw.upstream || 'origin/master', surfaces, checks: raw.checks || []};
}

// eslint-disable-next-line no-process-env
const PROJECT_ROOT = path.resolve(process.env.I18N_ROOT || process.cwd());
let config;
try {
    config = readConfig(PROJECT_ROOT);
} catch (e) {
    console.error(e.message);
    process.exit(2);
}

export const PROJECT = config;
export const SURFACES = config.surfaces;

/** Which of icu and go a surface's messages are written in. */
export const formatOf = (surface) => SURFACES[surface]?.format;

// Files beside the catalogs that are not catalogs, for a project whose catalogs
// live in i18n/ itself.
export const NOT_CATALOGS = new Set([SOURCE, 'config.json', 'baseline.json', 'style.json', 'sync.json']);

const localeOf = (surface, file) => {
    const name = file.slice(0, -'.json'.length);
    const locale = SURFACES[surface].byFile[name] || name;
    try {
        Intl.getCanonicalLocales(locale);
        return locale;
    } catch {
        return null;
    }
};

const catalogFiles = (tree, surface) => tree.list(SURFACES[surface].dir).filter((f) => f.endsWith('.json') && !NOT_CATALOGS.has(f));

/**
 * The locales a surface has catalogs for, by locale tag. A file whose name is
 * not a locale is left out, since an older commit can hold one, such as
 * ar_SA.json before a project mapped or removed it; strayFiles lists them.
 */
export function localesOf(tree, surface) {
    return catalogFiles(tree, surface).map((f) => localeOf(surface, f)).filter(Boolean).sort();
}

/** The files beside a surface's catalogs that name no locale. */
export function strayFiles(tree, surface) {
    return catalogFiles(tree, surface).filter((f) => !localeOf(surface, f)).map((f) => `${SURFACES[surface].dir}/${f}`);
}

export function flatten(value) {
    return value && typeof value === 'object' ? Object.values(value).join('\n') : String(value ?? '');
}

// A stable string for comparing two translations, either of which may be a
// server plural map whose forms are in any order.
export function stableText(value) {
    if (value && typeof value === 'object') {
        return JSON.stringify(Object.fromEntries(Object.keys(value).sort().map((k) => [k, value[k]])));
    }
    return JSON.stringify(value);
}

export const same = (a, b) => stableText(a) === stableText(b);

// Empty or whitespace-only, where both checkers draw the line. A plural map is
// blank only if every form is; one blank form is the server checker's own error.
export function isBlank(value) {
    if (value === undefined || value === null) {
        return true;
    }
    if (typeof value === 'string') {
        return value.trim() === '';
    }
    if (typeof value === 'object') {
        return Object.values(value).every((form) => typeof form !== 'string' || form.trim() === '');
    }
    return false;
}

export const catalogPath = (surface, locale) => `${SURFACES[surface].dir}/${SURFACES[surface].files[locale] || locale}.json`;

/**
 * en.json as a Map of key -> {english, description}. english is a string, or on
 * the server possibly a plural map. Older webapp catalogs held bare strings and
 * no description.
 */
export function readSource(tree, surface) {
    const file = `${SURFACES[surface].dir}/${SOURCE}`;
    const text = tree.read(file);
    if (text === null) {
        throw new Error(`${file} is missing${tree.rev ? ` at ${tree.rev}` : ''}`);
    }
    const raw = JSON.parse(text);
    if (SURFACES[surface].list) {
        return new Map(raw.map((e) => [e.id, {english: e.translation, description: e.description || ''}]));
    }
    return new Map(Object.entries(raw).map(([k, v]) => [k, typeof v === 'string' ?
        {english: v, description: ''} :
        {english: v.defaultMessage, description: v.description || ''}]));
}

/** A locale catalog as {map: key -> translation, order: [key...]}. */
export function parseCatalog(text, surface) {
    const raw = JSON.parse(text);
    if (SURFACES[surface].list) {
        return {map: new Map(raw.map((e) => [e.id, e.translation])), order: raw.map((e) => e.id)};
    }
    return {map: new Map(Object.entries(raw)), order: Object.keys(raw)};
}

/**
 * Serialize a catalog. The webapp's keys go in code-point order, which its
 * checker enforces. The server's keep every existing id where it is and append
 * new ones in sorted order, so a run's diff is only what it adds or removes.
 */
export function serializeCatalog(map, originalOrder, surface) {
    if (SURFACES[surface].list) {
        const had = new Set(originalOrder);
        const keys = [...originalOrder.filter((k) => map.has(k)), ...[...map.keys()].filter((k) => !had.has(k)).sort()];
        return JSON.stringify(keys.map((id) => ({id, translation: map.get(id)})), null, 2) + '\n';
    }

    // UTF-8 byte order is code-point order; a bare sort() compares UTF-16 code
    // units, which puts a key past U+FFFF before one in U+E000 to U+FFFF.
    const keys = [...map.keys()].map((k) => [Buffer.from(k), k]).sort(([a], [b]) => Buffer.compare(a, b)).map(([, k]) => k);
    return JSON.stringify(Object.fromEntries(keys.map((k) => [k, map.get(k)])), null, 2) + '\n';
}

/**
 * i18n/baseline.json: for each surface and locale, the commit whose en.json that
 * catalog was last brought fully up to date against. A locale with no entry has
 * no history to compare with, so nothing in it can be found stale.
 */
export function readBaseline(tree) {
    const text = tree.read(BASELINE);
    const raw = text === null ? {} : JSON.parse(text);
    return Object.fromEntries(Object.keys(SURFACES).map((surface) => [surface, raw[surface] || {}]));
}

export function serializeBaseline(baseline) {
    const sorted = (o) => Object.fromEntries(Object.keys(o).sort().map((k) => [k, o[k]]));
    return JSON.stringify(sorted(Object.fromEntries(Object.entries(baseline).map(([surface, locales]) => [surface, sorted(locales)]))), null, 2) + '\n';
}

/**
 * i18n/sync.json, on a branch whose catalogs follow another's, such as a release
 * branch following master: {"from": "<branch>", "commit": "<sha>"}, the commit
 * of that branch whose translations the catalogs last took. null if it has none.
 */
export function readSync(tree) {
    const text = tree.read(SYNC);
    if (text === null) {
        return null;
    }
    const raw = JSON.parse(text);
    if (typeof raw?.from !== 'string' || typeof raw?.commit !== 'string') {
        throw new Error(`${SYNC}: expected {"from": "<branch>", "commit": "<sha>"}`);
    }
    return {from: raw.from, commit: raw.commit};
}

export const serializeSync = ({from, commit}) => JSON.stringify({from, commit}, null, 2) + '\n';

/** {surface: {}} for every surface, for output keyed by surface. */
export const bySurface = () => Object.fromEntries(Object.keys(SURFACES).map((surface) => [surface, {}]));
