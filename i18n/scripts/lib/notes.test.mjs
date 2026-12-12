// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import {test} from 'node:test';

import {formatChoices, formatFollowUps, formatNotes} from './notes.mjs';

test('locales share a line for the same note, and keep their own for a different one', () => {
    const {text, counts} = formatNotes({
        ru: {'webapp:a': {kind: 'english', text: 'Typo: "teh"'}, 'webapp:b': {kind: 'english', text: 'Ambiguous: save what?'}},
        de: {'webapp:a': {kind: 'english', text: 'Typo: "teh"'}, 'webapp:b': {kind: 'english', text: 'No plural for the count'}},
        ja: {'server:c': {kind: 'choice', text: 'Kept the katakana loanword'}},
    });
    assert.deepEqual(counts, {english: 2, choice: 1});
    assert.equal(text, [
        '#### Defects in the English',
        '',
        '- `webapp:a` (de, ru): Typo: "teh"',
        '- `webapp:b`',
        '  - de: No plural for the count',
        '  - ru: Ambiguous: save what?',
        '',
        '#### Translation choices to check',
        '',
        '- `server:c` (ja): Kept the katakana loanword',
        '',
    ].join('\n'));
});

test('the follow-ups leave the choice notes out, and choices.md leads with what several locales noted', () => {
    const skills = (text) => ({'webapp:tour': {kind: 'choice', text}});
    const notes = {
        de: {...skills('Kept "Skills" in English'), 'webapp:a': {kind: 'english', text: 'Typo: "teh"'}},
        fr: skills('Rendered "Skills" as "Compétences"'),
        ja: {...skills('Rendered "Skills" as スキル'), 'server:c': {kind: 'choice', text: 'Kept the katakana loanword'}},
    };

    const followUps = formatFollowUps(notes);
    assert.deepEqual(followUps.counts, {english: 1});
    assert.match(followUps.text, /^### Follow-ups\n/);
    assert.doesNotMatch(followUps.text, /Skills|katakana/);
    assert.deepEqual(formatFollowUps({ja: notes.ja}), {text: '', counts: {}});

    const choices = formatChoices(notes);
    assert.deepEqual(choices.several, ['webapp:tour']);
    assert.match(choices.text, /^#### Strings 3 or more locales wrote a choice note on\n\n- `webapp:tour` \(3: de, fr, ja\)\n\n#### Translation choices to check\n/);
    assert.match(choices.text, /- `server:c` \(ja\): Kept the katakana loanword/);
});
