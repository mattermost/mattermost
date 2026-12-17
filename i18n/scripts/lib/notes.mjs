// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {NOTE_KINDS} from './validate.mjs';

const NOTE_HEADINGS = {
    english: 'Defects in the English',
    description: 'Defects in the descriptions',
    glossary: 'Glossary terms that are wrong or missing for the context',
    catalog: 'Wrong translations elsewhere in the catalogs, outside this run',
    choice: 'Translation choices to check',
};

// The kinds that are work for pull requests of their own, which the run's pull
// request lists for the reviewer to file. A choice note is the translator's
// account of a decision, for the orchestrator to read: it stays in the work
// directory.
export const FOLLOW_UP_KINDS = NOTE_KINDS.filter((kind) => kind !== 'choice');

// A string this many locales wrote a choice note on usually has a missing
// glossary term or a defect in the English behind it.
export const SEVERAL_LOCALES = 3;

/**
 * The translators' notes of the given kinds, {locale: {ref: {kind, text}}}, as
 * markdown: a section per kind and an entry per string. Locales that wrote the
 * same text share a line, so a defect in the English that every locale reports
 * is listed once. Returns {text, counts}, counts being how many strings each
 * kind has notes on.
 */
export function formatNotes(notesByLocale, kinds = NOTE_KINDS) {
    const byKind = Object.fromEntries(NOTE_KINDS.map((kind) => [kind, new Map()]));
    for (const [locale, notes] of Object.entries(notesByLocale).sort()) {
        for (const [ref, {kind, text}] of Object.entries(notes)) {
            byKind[kind].set(ref, [...(byKind[kind].get(ref) || []), {locale, text}]);
        }
    }
    const lines = [];
    const counts = {};
    for (const kind of kinds) {
        const notes = [...byKind[kind]].sort(([a], [b]) => a.localeCompare(b));
        if (!notes.length) {
            continue;
        }
        counts[kind] = notes.length;
        lines.push(`#### ${NOTE_HEADINGS[kind]}`, '');
        for (const [ref, by] of notes) {
            const byText = [...Map.groupBy(by, (n) => n.text)].map(([text, ns]) => [ns.map((n) => n.locale).join(', '), text]);
            if (byText.length === 1) {
                lines.push(`- \`${ref}\` (${byText[0][0]}): ${byText[0][1]}`);
            } else {
                lines.push(`- \`${ref}\``, ...byText.map(([locales, text]) => `  - ${locales}: ${text}`));
            }
        }
        lines.push('');
    }
    return {text: lines.join('\n'), counts};
}

/**
 * notes.md, for the pull request: the follow-up notes under one heading, for
 * the reviewer to file. Empty when there are none.
 */
export function formatFollowUps(notesByLocale) {
    const {text, counts} = formatNotes(notesByLocale, FOLLOW_UP_KINDS);
    if (!text) {
        return {text, counts};
    }
    return {text: ['### Follow-ups', '', 'For the reviewer to file: each string, with the locales that raised it.', '', text].join('\n'), counts};
}

/**
 * choices.md, for the orchestrator: first the strings several locales wrote a
 * choice note on, most locales first, then every choice note. Returns {text,
 * several}, several being those strings' refs.
 */
export function formatChoices(notesByLocale) {
    const byRef = new Map();
    for (const [locale, notes] of Object.entries(notesByLocale)) {
        for (const [ref, {kind}] of Object.entries(notes)) {
            if (kind === 'choice') {
                byRef.set(ref, [...(byRef.get(ref) || []), locale]);
            }
        }
    }
    const several = [...byRef].
        filter(([, locales]) => locales.length >= SEVERAL_LOCALES).
        sort(([a, x], [b, y]) => y.length - x.length || a.localeCompare(b));
    const lines = [];
    if (several.length) {
        lines.push(`#### Strings ${SEVERAL_LOCALES} or more locales wrote a choice note on`, '');
        lines.push(...several.map(([ref, locales]) => `- \`${ref}\` (${locales.length}: ${locales.sort().join(', ')})`), '');
    }
    lines.push(formatNotes(notesByLocale, ['choice']).text);
    return {text: lines.join('\n'), several: several.map(([ref]) => ref)};
}
