// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Whether a translation uses a word or phrase of its own language, such as a
// UI label or a glossary target, allowing for the inflection the sentence
// around it needs.
import {flatten} from './catalogs.mjs';

export const normal = (text) => text.toLowerCase().replace(/[’‘ʼ]/gu, "'").replace(/\s+/g, ' ').trim();

const wordsOf = (text) => normal(text).match(/[\p{L}\p{M}\p{N}']+/gu) || [];

// A phrase inflected for the sentence around it is still the phrase: Russian
// "Системной консоли" is "Системная консоль". Each of its words need only share
// most of its stem with a word of the text, in the same order. A language
// written without spaces is matched as written.
export const stem = (word) => word.slice(0, Math.max(Math.min(word.length, 3), Math.ceil(word.length * 0.6)));
const startsAt = (words, stems, i) => stems.every((s, j) => words[i + j]?.startsWith(s));

export function mentions(value, phrase) {
    const text = normal(flatten(value));
    if (text.includes(normal(phrase))) {
        return true;
    }
    const words = wordsOf(text);
    const stems = wordsOf(phrase).map(stem);
    return stems.length > 0 && words.some((_, i) => startsAt(words, stems, i));
}
