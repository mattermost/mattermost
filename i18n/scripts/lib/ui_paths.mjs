// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Paths through the UI, such as "Settings > Display > Rich text editing", and
// the webapp labels their steps name. A path only works if each step reads as
// the label the product shows in that locale, so a translator is given the
// locale's labels, and a translated path that uses none of them is reported.
//
// A step is matched to a label by its English, ignoring case: "Display" to
// user.settings.modal.display, and to every other key whose English is
// "Display". Any of their translations will do; where none appears, either the
// path or the label is wrong. Server strings name webapp screens too, so labels
// always come from the webapp's catalogs.
import {catalogPath, flatten, isBlank, parseCatalog, readSource} from './catalogs.mjs';

// " > " is how the English writes a path; "→", "->" and "›" turn up too.
const SEPARATOR = /\s+(?:>|→|->|›)\s+/u;

// Where a step can start or end: markup, a placeholder, a quote or bracket, or
// the end of a clause.
const BOUNDARY = /<\/?[A-Za-z][^<>]*>|\{\{[^}]*\}\}|\{[^{}]*\}|\*\*|[`"“”«»„()[\]\n.,;:!?]/gu;

// A label is a few words, with no markup or placeholder.
const MAX_WORDS = 6;

// Enough of a step's labels to show which the product uses, where several keys
// share its English.
const LIMIT = 5;

const normal = (text) => text.toLowerCase().replace(/[’‘ʼ]/gu, "'").replace(/\s+/g, ' ').trim();
const labelText = (text) => normal(text.trim().replace(/(?:\.\.\.|…|:|：)$/u, ''));

const indexes = new WeakMap();

/**
 * The webapp's labels: normalized English -> [key, ...], for every message that
 * is only a few words of plain text.
 */
export function labelIndex(tree) {
    if (indexes.has(tree)) {
        return indexes.get(tree);
    }
    const index = new Map();
    for (const [k, {english}] of readSource(tree, 'webapp')) {
        if (typeof english !== 'string' || (/[{}<>]/).test(english) || (/[.!?]\s/).test(english)) {
            continue;
        }
        const text = labelText(english);
        if (!text || text.split(' ').length > MAX_WORDS) {
            continue;
        }
        index.set(text, [...(index.get(text) || []), k]);
    }
    indexes.set(tree, index);
    return index;
}

const words = (text) => text.trim().split(/\s+/).filter(Boolean);

// Markup and quotes mark out a path, so the step inside one is all of a label
// or none: "**Settings > Advanced > Send Messages on CTRL+ENTER**". Asterisks,
// backticks and straight quotes open and close in turn.
const OPENING = /^(?:<[A-Za-z]|[“«„([])/u;
const CLOSING = /^(?:<\/|[”»)\]])/u;
const TOGGLING = /^(?:\*\*|[`"])$/u;

/** text cut at its boundaries, as {chunk, opened, closed}: whether markup encloses it on either side. */
function chunksOf(text) {
    const out = [];
    const open = new Map();
    let start = 0;
    let opened = false;
    for (const m of text.matchAll(BOUNDARY)) {
        let opens = OPENING.test(m[0]);
        let closes = CLOSING.test(m[0]);
        if (TOGGLING.test(m[0])) {
            opens = !open.get(m[0]);
            closes = !opens;
            open.set(m[0], opens);
        }
        out.push({chunk: text.slice(start, m.index), opened, closed: closes});
        start = m.index + m[0].length;
        opened = opens;
    }
    out.push({chunk: text.slice(start), opened, closed: false});
    return out;
}

/**
 * The steps of every path english contains that name a label in index, in
 * order, once each, as {step, keys}. Markup or quotes around a path mark where
 * it starts and ends. Otherwise its first and last steps run into the sentence
 * around them, "go to Settings > Display > Rich text editing to", so they are
 * taken as the longest run of words next to the separator that is a label.
 */
export function pathSteps(english, index) {
    const out = new Map();
    const add = (step) => {
        const keys = index.get(labelText(step));
        if (keys && !out.has(step)) {
            out.set(step, keys);
        }
        return Boolean(keys);
    };
    for (const {chunk, opened, closed} of chunksOf(flatten(english))) {
        const parts = chunk.split(SEPARATOR);
        if (parts.length < 2) {
            continue;
        }
        parts.forEach((part, i) => {
            const w = words(part);
            const first = i === 0;
            const last = i === parts.length - 1;
            if ((!first && !last) || (first && opened) || (last && closed)) {
                add(w.join(' '));
                return;
            }
            for (let n = Math.min(w.length, MAX_WORDS); n > 0; n--) {
                // A capitalized word beyond the match means it is part of a
                // longer name, "View" in "View Statistics", unless it starts
                // the clause: "Open Settings".
                const next = first ? w[w.length - n - 1] : w[n];
                const starts = first && n === w.length - 1;
                if (next && !starts && (/^\p{Lu}/u).test(next)) {
                    continue;
                }
                if (add((first ? w.slice(-n) : w.slice(0, n)).join(' '))) {
                    break;
                }
            }
        });
    }
    return [...out].map(([step, keys]) => ({step, keys}));
}

const wordsOf = (text) => normal(text).match(/[\p{L}\p{M}\p{N}']+/gu) || [];

// A label inflected for the sentence around it is still the label: Russian
// "Системной консоли" is "Системная консоль". Each of its words need only share
// most of its stem with a word of the text, in the same order. A language
// written without spaces is matched as written.
const stem = (word) => word.slice(0, Math.max(Math.min(word.length, 3), Math.ceil(word.length * 0.6)));
const startsAt = (words, stems, i) => stems.every((s, j) => words[i + j]?.startsWith(s));
function contains(value, label) {
    const text = normal(flatten(value));
    if (text.includes(labelText(label))) {
        return true;
    }
    const words = wordsOf(text);
    const stems = wordsOf(labelText(label)).map(stem);
    return stems.length > 0 && words.some((_, i) => startsAt(words, stems, i));
}

// A translated path's steps sit against its separators, so the text either
// side of each is read from the separator only: the start of the text after
// one, the end of the text before. One short word may come between, an article
// or preposition, "l'Affichage". The sentence around the path is no step.
const MARKUP = /<\/?[A-Za-z][^<>]*>|\{\{[^}]*\}\}|\{[^{}]*\}/gu;
const EDGES = /^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu;
const SHORT = 4;
const letters = (text) => text.match(/[\p{L}\p{M}\p{N}]+/gu) || [];

function sides(value) {
    const parts = flatten(value).replace(MARKUP, ' ').split(SEPARATOR).map((part) => normal(part).replace(EDGES, ''));
    return parts.flatMap((text, i) => [
        ...(i > 0 ? [{text, end: false}] : []),
        ...(i < parts.length - 1 ? [{text, end: true}] : []),
    ]);
}

function borders({text, end}, label) {
    const plain = labelText(label);
    if (end ? text.endsWith(plain) : text.startsWith(plain)) {
        return true;
    }
    const words = letters(text);
    const stems = letters(plain).map(stem);
    if (end) {
        words.reverse();
        stems.reverse();
    }
    const at = (i) => stems.every((s, j) => words[i + j]?.startsWith(s));
    return stems.length > 0 && (at(0) || (words[0]?.length <= SHORT && at(1)));
}

/**
 * A locale's webapp labels, read from tree's catalog, with answers, {key:
 * translation}, in place of the catalog's own: a run that corrects a label
 * checks its paths against the correction.
 */
export class Labels {
    constructor(tree, locale, answers = {}) {
        this.index = labelIndex(tree);
        const text = tree.read(catalogPath('webapp', locale));
        this.catalog = text === null ? new Map() : parseCatalog(text, 'webapp').map;
        for (const [k, v] of Object.entries(answers && typeof answers === 'object' ? answers : {})) {
            this.catalog.set(k, v);
        }
    }

    // [[translation, [key, ...]], ...] for keys, the most used first.
    translations(keys) {
        const byText = new Map();
        for (const k of keys) {
            const value = this.catalog.get(k);
            if (typeof value === 'string' && !isBlank(value)) {
                byText.set(value.trim(), [...(byText.get(value.trim()) || []), k]);
            }
        }
        return [...byText].sort((a, b) => b[1].length - a[1].length);
    }

    /**
     * The steps of english's paths the locale has labels for, as {step,
     * labels: {key: translation}}: one key for each distinct translation, the
     * most used first.
     */
    of(english) {
        return pathSteps(english, this.index).
            map(({step, keys}) => ({step, found: this.translations(keys)})).
            filter(({found}) => found.length).
            map(({step, found}) => ({step, found, labels: Object.fromEntries(found.slice(0, LIMIT).map(([label, ks]) => [ks[0], label]))}));
    }

    /**
     * The steps of english's paths, as of() gives them, whose labels value uses
     * none of. Where value writes a path too, only the path's steps are read.
     */
    missing(english, value) {
        const around = sides(value);
        const uses = around.length ? (label) => around.some((side) => borders(side, label)) : (label) => contains(value, label);
        return this.of(english).filter(({found}) => !found.some(([label]) => uses(label)));
    }
}
