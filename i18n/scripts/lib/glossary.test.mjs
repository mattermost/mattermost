// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {describe, test} from 'node:test';
import {fileURLToPath} from 'node:url';

import {readGlossary, termsIn} from './glossary.mjs';

const files = (contents) => ({read: (rel) => (rel in contents ? JSON.stringify(contents[rel]) : null)});

const glossary = readGlossary(files({
    'i18n/glossary/en.json': {
        leave: {definition: 'To remove oneself from a channel.', partOfSpeech: 'verb', doNotTranslate: false, aliases: ['left'], excludes: ['left empty', 'leave {appName} running']},
        follow: {definition: 'To subscribe to a thread.', partOfSpeech: 'verb', doNotTranslate: false, aliases: ['following'], excludes: ['the following']},
        notification: {definition: 'An alert.', partOfSpeech: 'noun', doNotTranslate: false, aliases: ['notifications']},
        'notification area': {definition: 'Where the tray icon is.', partOfSpeech: 'noun', doNotTranslate: false},
        Boards: {definition: 'A product.', partOfSpeech: 'noun', doNotTranslate: true, excludes: ['Boards and Cards']},
    },
}), 'de');

const terms = (english) => termsIn(glossary, english).map((t) => t.term);

describe('termsIn', () => {
    test('matches a term by any of its forms', () => {
        assert.deepEqual(terms('Leave the channel'), ['leave']);
        assert.deepEqual(terms('You left the team'), ['leave']);
        assert.deepEqual(terms('Following this thread'), ['follow']);
    });

    test('skips a form inside one of its term\'s excludes, in any case', () => {
        assert.deepEqual(terms('If left empty, the default is used.'), []);
        assert.deepEqual(terms('Left Empty'), []);
        assert.deepEqual(terms('Try the following steps:'), []);
        assert.deepEqual(terms('If you want to leave {appName} running, enable it in Settings.'), []);
    });

    test('still matches the term elsewhere in a string with an excluded phrase', () => {
        assert.deepEqual(terms('The following users left the channel'), ['leave']);
        assert.deepEqual(terms('Follow the thread to get the following replies'), ['follow']);
    });

    test('skips a term whose every match is inside a longer term\'s', () => {
        assert.deepEqual(terms('Show icon in the notification area'), ['notification area']);
        assert.deepEqual(terms('Notifications appear in the notification area'), ['notification', 'notification area']);
    });

    test('skips a match outside the prose it is given', () => {
        const english = 'Leave {leave, select, team {the team} other {the channel}}';
        const span = (text) => [english.indexOf(text), english.indexOf(text) + text.length];
        assert.deepEqual(termsIn(glossary, english, [span('Leave '), span('the team'), span('the channel')]).map((t) => t.term), ['leave']);
        assert.deepEqual(termsIn(glossary, english, [span('the team'), span('the channel')]).map((t) => t.term), []);
    });

    test('matches a doNotTranslate term\'s excludes as written', () => {
        assert.deepEqual(terms('Boards and Cards'), []);
        assert.deepEqual(terms('Boards and cards'), ['Boards']);
    });
});

describe('the glossary', () => {
    const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../..');
    const real = readGlossary({read: (rel) => (fs.existsSync(path.join(root, rel)) ? fs.readFileSync(path.join(root, rel), 'utf8') : null)}, 'de');
    const realTerms = (english) => termsIn(real, english).map((t) => t.term);

    test('offers no product term for an ordinary use of its word', () => {
        for (const [english, term] of [
            ['Could not save your theme settings. Try again.', 'saved messages'],
            ['When enabled, mobile clients will follow the server-configured ephemeral data policies.', 'follow'],
            ['Add channels that will follow this retention policy.', 'follow'],
            ['Would you like to switch your status to "Online" and disable automatic replies?', 'reply'],
            ['See the table below for status of each synchronization.', 'status'],
            ['We received an unexpected status code from the server.', 'status'],
            ['Link at least one group to the channel before enabling group_constrained.', 'user group'],
            ['Unable to remove a user from a group-constrained channel.', 'user group'],
        ]) {
            assert.ok(!realTerms(english).includes(term), `${term} in ${english}`);
        }
    });

    test('offers a product term for the sense it names', () => {
        for (const [english, term] of [
            ['Save Message', 'saved messages'],
            ['Follow thread', 'follow'],
            ['Would you like to switch your status to "Online"?', 'status'],
            ['Reply to this thread', 'reply'],
            ['View full group info', 'user group'],
            ['This request is outside the scope of the session.', 'session scope'],
            ['Download exposure report', 'exposure report'],
            ['Exposure reports are not supported for direct and group messages.', 'exposure report'],
            ['Failed to obtain metadata from Identity Provider URL.', 'Identity Provider'],
            ['Some identity providers are beginning to reject SHA-1 signatures.', 'Identity Provider'],
        ]) {
            assert.ok(realTerms(english).includes(term), `${term} in ${english}`);
        }
    });
});
