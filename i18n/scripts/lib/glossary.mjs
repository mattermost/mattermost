// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// i18n/glossary/: en.json is the term inventory, and <locale>.json holds each
// term's target in that locale. See i18n/glossary/README.md. The core project's
// glossary applies to every project; another project's own i18n/glossary/, if
// it has one, adds the terms only it uses.
//
// i18n/style.json: how each locale's catalogs address the user, formally or
// informally (address), the pronouns that say so (use), and the pronouns that
// would mean the other (avoid). matchCase matches avoid only as written, for a
// formal pronoun that is an ordinary one capitalized: German "Sie" is "you",
// "sie" is "she" or "they". Only the core project has one, and it applies to
// every project.
import {catalogPath, flatten, GLOSSARY_DIR, isBlank, localesOf, parseCatalog, PROJECT, readSource, same, STYLE, SURFACES, TOOLKIT_ROOT} from './catalogs.mjs';
import {workingTree} from './repo.mjs';
import {mentions} from './words.mjs';

// Where the shared glossary and style.json are read: tree itself in the core
// project, so a run there is judged by them as of its base, and otherwise the
// monorepo these scripts are in, as it stands.
let toolkit;
export function coreTree(tree) {
    if (PROJECT.core) {
        return tree;
    }
    toolkit ||= workingTree(TOOLKIT_ROOT);
    return toolkit;
}

const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

export const wordPattern = (text, flags) => new RegExp(`(?<![\\p{L}\\p{N}])${escape(text)}(?![\\p{L}\\p{N}])`, `u${flags}`);

// An array or a number would read as an empty glossary or style, and turn their
// rules off rather than fail.
function parseObject(text, file) {
    let body;
    try {
        body = JSON.parse(text);
    } catch (e) {
        throw new Error(`${file}: ${e.message}`);
    }
    if (body === null || typeof body !== 'object' || Array.isArray(body)) {
        throw new Error(`${file}: not a JSON object`);
    }
    return body;
}

function readTerms(tree, locale) {
    const read = (name) => {
        const file = `${GLOSSARY_DIR}/${name}.json`;
        const text = tree.read(file);
        return text === null ? {} : parseObject(text, file);
    };
    const terms = read('en');
    const targets = read(locale);
    return Object.entries(terms).map(([term, entry]) => ({
        term,
        ...entry,
        aliases: entry.aliases || [],
        target: targets[term]?.target,
        note: targets[term]?.note,

        // A doNotTranslate name is matched exactly as written: "Mattermost", not
        // "mattermost.com". Everything else is ordinary vocabulary, which English
        // capitalizes at the start of a sentence and in title case.
        patterns: [term, ...(entry.aliases || [])].map((form) => ({form, re: wordPattern(form, entry.doNotTranslate ? '' : 'i')})),

        // Phrases in which a form is ordinary English rather than the term:
        // "the following" is not following a thread.
        excludes: (entry.excludes || []).map((phrase) => wordPattern(phrase, entry.doNotTranslate ? '' : 'i')),
    }));
}

const spansOfPattern = (re, text) => [...text.matchAll(new RegExp(re.source, `${re.flags}g`))].map((m) => [m.index, m.index + m[0].length]);
const within = ([start, end], [outerStart, outerEnd]) => outerStart <= start && end <= outerEnd;

/** Where a term's forms occur in text, as [start, end) spans, less any inside one of its excludes. */
export function spansOf(entry, text) {
    const excluded = (entry.excludes || []).flatMap((re) => spansOfPattern(re, text));
    return entry.patterns.flatMap(({re}) => spansOfPattern(re, text)).filter((span) => !excluded.some((outer) => within(span, outer)));
}

/** The core glossary's terms, then the project's own, with locale's targets. */
export function readGlossary(tree, locale) {
    const core = readTerms(coreTree(tree), locale);
    return PROJECT.core ? core : [...core, ...readTerms(tree, locale)];
}

/**
 * The glossary entries a source string uses, as hints for its translator. The
 * definition says which sense the target is for, since a form can match a
 * string that means something else: a message thread, not an operating-system
 * thread.
 *
 * Given prose, the spans of the string a reader sees (rules.mjs, proseSpans),
 * a match outside them is not the term: "scheme" in "{scheme, select, ...}"
 * names an argument.
 */
export function termsIn(glossary, english, prose = null) {
    const text = flatten(english);
    const inProse = (span) => !prose || prose.some((outer) => within(span, outer));
    const found = glossary.map((entry) => ({entry, spans: spansOf(entry, text).filter(inProse)})).filter(({spans}) => spans.length);

    // A form inside another term's longer match is that term's word, as
    // "notification" is in "notification area", and its hint would mislead.
    const longer = (span, other) => other.spans.some((outer) => within(span, outer) && outer[1] - outer[0] > span[1] - span[0]);
    const out = [];
    for (const {entry, spans} of found) {
        if (!spans.every((span) => found.some((other) => other.entry !== entry && longer(span, other)))) {
            out.push({
                term: entry.term,
                ...(entry.definition ? {definition: entry.definition} : {}),
                ...(entry.target === undefined ? {} : {target: entry.target}),
                ...(entry.note ? {note: entry.note} : {}),
                ...(entry.doNotTranslate ? {doNotTranslate: true} : {}),
                ...(entry.commonWord ? {commonWord: true} : {}),
            });
        }
    }
    return out;
}

// Stands where a placeholder was in the prose rules read, so a letter written
// straight after one is not taken for a word of its own.
export const PLACEHOLDER = '\uE000';

/**
 * A locale's style.json entry, with avoid compiled into one pattern, or null.
 * skipSentenceStart is for languages whose formal pronoun is also an ordinary
 * one at the start of a sentence: German "Sie" is "you" mid-sentence, but can be
 * "they" first.
 * A word straight after a placeholder or a shortcut's key separator is not a
 * pronoun: the Dutch "u" in "{hours}u" means hours, and "U" in "Ctrl|U" is a key.
 * The rules put PLACEHOLDER where a placeholder was.
 */
export function readStyle(tree, locale) {
    const text = coreTree(tree).read(STYLE);
    const entry = text === null ? null : parseObject(text, STYLE)[locale];
    if (!entry) {
        return null;
    }
    const start = entry.skipSentenceStart ? '(?<![.!?:\\n]\\s*|^\\s*|["“„«(*]\\s*)' : '';
    const words = entry.avoid.map(escape).join('|');
    return {...entry, avoidRe: new RegExp(`${start}(?<![\\p{L}\\p{N}'’|${PLACEHOLDER}])(${words})(?![\\p{L}\\p{N}])`, entry.matchCase ? 'gu' : 'giu')};
}

/**
 * The doNotTranslate names an English source uses that its translation leaves
 * out. A commonWord term is skipped: "Channels" is the product in one string and
 * the start of a sentence about channels in the next, and the English reads the
 * same either way.
 */
export function droppedNames(glossary, english, translation) {
    const source = flatten(english);
    const target = flatten(translation);
    const dropped = [];
    for (const entry of glossary) {
        if (!entry.doNotTranslate || entry.commonWord) {
            continue;
        }
        for (const {form, re} of entry.patterns) {
            if (re.test(source) && !target.includes(form)) {
                dropped.push(form);
            }
        }
    }
    return dropped;
}

/**
 * The terms added to the glossary since then whose target in some locale the
 * catalogs at then do not follow: strings that use the term are translated in
 * that locale, and not one of their translations uses the target, even
 * inflected. A target with no precedent, or a doNotTranslate one, is never
 * reported. Nor is one whose note names one of those strings' keys, which is
 * how a note says why the target departs from them. A base with no glossary
 * has no terms to tell new ones from, so nothing is reported.
 *
 * Returns [{locale, term, target, precedent: [{ref, translation}]}], ref being
 * "<surface>:<key>".
 */
export function departures(then, now) {
    const before = then.read(`${GLOSSARY_DIR}/en.json`);
    if (before === null) {
        return [];
    }
    const existing = new Set(readGlossary(then, 'en').map((e) => e.term));
    const added = readGlossary(now, 'en').filter((e) => !existing.has(e.term) && !e.doNotTranslate);
    if (!added.length) {
        return [];
    }

    const uses = new Map(added.map((e) => [e.term, []]));
    for (const surface of Object.keys(SURFACES)) {
        for (const [key, {english}] of readSource(then, surface)) {
            const text = flatten(english);
            for (const e of added) {
                if (spansOf(e, text).length) {
                    uses.get(e.term).push({surface, key, english});
                }
            }
        }
    }

    const out = [];
    const locales = new Set(Object.keys(SURFACES).flatMap((surface) => localesOf(then, surface)));
    for (const locale of [...locales].sort()) {
        const catalogs = Object.fromEntries(Object.keys(SURFACES).map((surface) => {
            const text = then.read(catalogPath(surface, locale));
            return [surface, text === null ? new Map() : parseCatalog(text, surface).map];
        }));
        for (const {term, target, note} of readGlossary(now, locale).filter((e) => uses.has(e.term))) {
            if (!target) {
                continue;
            }
            const precedent = uses.get(term).
                map(({surface, key, english}) => ({ref: `${surface}:${key}`, key, english, translation: catalogs[surface].get(key)})).
                filter(({english, translation}) => !isBlank(translation) && !same(translation, english));
            if (!precedent.length || precedent.some(({translation}) => mentions(translation, target))) {
                continue;
            }
            if (note && precedent.some(({key}) => note.includes(key))) {
                continue;
            }
            out.push({locale, term, target, precedent: precedent.map(({ref, translation}) => ({ref, translation}))});
        }
    }
    return out;
}

/** A departure as one line, for check_glossary.mjs and check_changes.mjs. */
export function describeDeparture({locale, term, target, precedent}) {
    const [first] = precedent;
    const example = flatten(first.translation).replace(/\s+/g, ' ');
    return `${GLOSSARY_DIR}/${locale}.json: "${term}": the target "${target}" is in none of the ${precedent.length} translation(s) of strings that use the term, such as ${first.ref}: ${JSON.stringify(example.length > 160 ? `${example.slice(0, 157)}...` : example)}. Follow the catalogs, or name one of those keys in the term's note and say why the target departs from them`;
}
