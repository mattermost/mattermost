// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {describe, test} from 'node:test';
import {fileURLToPath} from 'node:url';

import {readGlossary, readStyle} from './glossary.mjs';
import {checkTranslation, proseSpans} from './rules.mjs';
import {Labels} from './ui_paths.mjs';

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const files = (contents) => ({read: (rel) => (rel in contents ? JSON.stringify(contents[rel]) : null)});
const repoTree = {read: (rel) => (fs.existsSync(path.join(root, rel)) ? fs.readFileSync(path.join(root, rel), 'utf8') : null)};

const fixtureGlossary = (locale) => readGlossary(files({
    'i18n/glossary/en.json': {
        Mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true, aliases: ['MM']},
        Boards: {definition: 'A product.', partOfSpeech: 'noun', doNotTranslate: true, commonWord: true},
        channel: {definition: 'A place to talk.', partOfSpeech: 'noun', doNotTranslate: false},
    },
}), locale);

const check = (locale, english, value, surface = 'webapp', glossary = fixtureGlossary(locale)) => checkTranslation({
    item: {english, description: ''},
    value,
    locale,
    surface,
    glossary,
    style: readStyle(repoTree, locale),
}).map((f) => `${f.severity} ${f.rule}`);

describe('rules', () => {
    test('a translation is a non-empty string, or on the server a map of plural forms', () => {
        assert.deepEqual(check('de', 'Save', 5), ['error type']);
        assert.deepEqual(check('de', 'Save', {one: 'x'}), ['error type']);
        assert.deepEqual(check('de', 'Save', {one: 'x', other: 1}, 'server'), ['error type']);
        assert.deepEqual(check('de', 'Save', ' '), ['error empty']);
        assert.deepEqual(check('de', {one: '{{.Count}} item', other: '{{.Count}} items'}, {one: '{{.Count}} Element', other: ''}, 'server'), ['error empty']);
        assert.deepEqual(check('de', 'Save', 'Speichern'), []);
    });

    test('broken encoding is an error', () => {
        assert.deepEqual(check('de', 'Settings', 'Einstellun\uFFFDen'), ['error encoding']);
        assert.deepEqual(check('de', 'Settings', 'Einstellungen\u0007', 'server'), ['error encoding']);
    });

    test('webapp messages get the ICU rules, with what CI tolerates as a warning an error', () => {
        assert.deepEqual(check('de', 'Hello {name}', 'Hallo'), ['error missing-argument']);
        assert.deepEqual(check('ru', '{count} items', '{count, plural, one {# элемент} other {# элемента}}'), ['error plural-category']);
        assert.deepEqual(check('ja', '{count, plural, one {# item} other {# items}}', '{count, plural, one {# 件} other {# 件}}'), ['error plural-unused-category']);
        assert.deepEqual(check('ja', '{count, plural, one {# item} other {# items}}', '{count, plural, other {# 件}}'), []);
    });

    test('an arrow in a right-to-left locale is soft, since it can be the clearest way to write a sequence', () => {
        assert.deepEqual(check('fa', 'Next →', 'بعدی →'), ['soft rtl-arrow']);
        assert.deepEqual(check('fa', 'Next → {{.Name}}', 'بعدی → {{.Name}}', 'server'), ['soft rtl-arrow']);
    });

    test('an English message that does not parse is reported against en.json', () => {
        assert.deepEqual(check('de', 'Hello {name', 'Hallo {name}'), ['error source']);
    });

    test('server template tokens and actions survive translation', () => {
        assert.deepEqual(check('de', 'Hello {{.Name}}', 'Hallo {{.Nmae}}', 'server'), ['error unknown-token', 'error missing-token']);
        assert.deepEqual(check('de', 'Hello {{.Name}}', 'Hallo {{.Name}', 'server'), ['error template-syntax', 'error missing-token']);
        assert.deepEqual(check('de', '{{if .On}}On{{else}}Off{{end}}', '{{if .On}}An{{end}}', 'server'), ['error template-action']);
        assert.deepEqual(check('de', '{{if .On}}On{{else}}Off{{end}}', '{{if .On}}An{{else}}Aus{{end}}', 'server'), []);
    });

    test('server template actions keep their nesting', () => {
        // The shape of app.bot.get_disable_bot_sysadmin_message. The translation
        // has the same actions, nested so that disabled bots read as still enabled.
        const english = '{{if .disableBotsSetting}}{{if .printAllBots}}All disabled{{else}}Some disabled{{end}}{{else}}{{if .printAllBots}}All enabled{{else}}Some enabled{{end}}{{end}}';
        const renested = '{{if .printAllBots}}{{if .disableBotsSetting}}Alle deaktiviert{{else}}Alle aktiviert{{end}}{{else}}{{if .printAllBots}}Einige deaktiviert{{else}}Einige aktiviert{{end}}{{end}}';
        const faithful = '{{if .disableBotsSetting}}{{if .printAllBots}}Alle deaktiviert{{else}}Einige deaktiviert{{end}}{{else}}{{if .printAllBots}}Alle aktiviert{{else}}Einige aktiviert{{end}}{{end}}';
        assert.deepEqual(check('de', english, renested, 'server'), ['error template-action']);
        assert.deepEqual(check('de', english, faithful, 'server'), []);
    });

    test('server plural forms follow go-i18n, not CLDR', () => {
        const english = {one: '{{.Count}} item', other: '{{.Count}} items'};
        assert.deepEqual(check('es', english, {one: '{{.Count}} elemento', other: '{{.Count}} elementos'}, 'server'), []);
        assert.deepEqual(check('es', english, {one: '{{.Count}} elemento', many: '{{.Count}} elementos', other: '{{.Count}} elementos'}, 'server'), ['error plural-category']);
        assert.deepEqual(check('xx', english, {one: '{{.Count}} x', other: '{{.Count}} x'}, 'server'), ['error plural-category']);
        assert.deepEqual(check('ru', english, '{{.Count}} элементов', 'server'), ['error plural-demoted']);
    });

    test('English left as it is', () => {
        assert.deepEqual(check('ru', 'With CEL you can define conditions', 'With CEL you can define conditions'), ['error identical-to-english']);
        assert.deepEqual(check('pl', 'Confirm sending notifications to groups', 'Confirm sending notifications to groups'), ['error identical-to-english']);
        assert.deepEqual(check('ru', 'Azure Blob Storage', 'Azure Blob Storage'), ['soft identical-to-english']);
        assert.deepEqual(check('de', 'Save changes', 'Save changes'), ['soft identical-to-english']);
        assert.deepEqual(check('nl', 'Status is "Out of office".', 'Status is "Out of office".'), ['soft identical-to-english']);
        assert.deepEqual(check('nl', 'Status is "Out of office" for now', 'Status is "Out of office" for now'), ['error identical-to-english']);
        assert.deepEqual(check('de', 'Status', 'Status'), []);
        assert.deepEqual(check('fr', '[on|off|status] [@username]', '[on|off|status] [@username]', 'server'), []);
        assert.deepEqual(check('en-AU', 'Save your changes now', 'Save your changes now'), []);
    });

    test('a glossary name is not English left untranslated', () => {
        assert.deepEqual(check('ru', 'Mattermost', 'Mattermost'), []);
        assert.deepEqual(check('de', 'Mattermost Boards', 'Mattermost Boards'), []);
        assert.deepEqual(check('ja', 'Open Mattermost', 'Open Mattermost'), ['soft identical-to-english']);
    });

    test('English words left in a non-Latin script', () => {
        assert.deepEqual(check('ru', '{count, plural, one {team} other {teams}}', '{count, plural, one {team} few {teams} many {teams} other {teams}}'), ['soft english-words']);
        assert.deepEqual(check('ru', 'Open the {name} webhook settings', 'Откройте настройки вебхука {name}'), []);
        assert.deepEqual(check('ru', 'Upload a .png file from https://example.com', 'Загрузите файл .png с https://example.com'), []);
        assert.deepEqual(check('ru', 'Type /header to set it', 'Введите /header, чтобы задать его'), []);
        assert.deepEqual(check('ru', 'Type "yes" to confirm', 'Введите "yes" для подтверждения'), []);
    });

    test('form of address', () => {
        assert.deepEqual(check('de', 'Enter a number', 'Geben Sie eine Zahl ein'), ['soft address']);
        assert.deepEqual(check('de', 'They agreed', 'Sie stimmten zu'), []);
        assert.deepEqual(check('de', 'Enter a number', 'Gib eine Zahl ein'), []);
        assert.deepEqual(check('ru', 'Your license', 'Твоя лицензия', 'server'), ['soft address']);
        assert.deepEqual(check('fr', 'You can do it', 'Tu peux le faire'), ['soft address']);
        assert.deepEqual(check('fr', 'Type "tu" to continue', 'Saisissez "tu" pour continuer'), []);
        assert.deepEqual(check('ja', 'You can do it', 'できます'), []);
    });

    test('a letter after a placeholder or a shortcut separator is not a pronoun', () => {
        assert.deepEqual(check('nl', 'Your email', 'Uw e-mail'), ['soft address']);
        assert.deepEqual(check('nl', '{hours}h', '{hours}u'), []);
        assert.deepEqual(check('nl', 'Upload files:\tCtrl|U', 'Bestanden uploaden:\tCtrl|U'), []);
    });

    test('a glossary or style file that is not a JSON object is an error, not an empty one', () => {
        for (const text of ['[]', '5', 'null', '{"Mattermost":']) {
            const tree = {read: () => text};
            assert.throws(() => readGlossary(tree, 'de'), /^Error: i18n\/glossary\/en\.json: /);
            assert.throws(() => readStyle(tree, 'de'), /^Error: i18n\/style\.json: /);
        }
        assert.deepEqual(readGlossary(files({}), 'de'), []);
        assert.equal(readStyle(files({}), 'de'), null);
    });

    test('leaving out a doNotTranslate name is soft', () => {
        assert.deepEqual(check('de', 'Open Mattermost', 'Öffne die App'), ['soft do-not-translate']);
        assert.deepEqual(check('de', 'Open MM', 'Öffne die App', 'server'), ['soft do-not-translate']);
        assert.deepEqual(check('de', 'Open Mattermost', 'Mattermost öffnen'), []);
        assert.deepEqual(check('de', 'Visit mattermost.com', 'Besuche unsere Website'), []);
        assert.deepEqual(check('de', 'Open the channel', 'Öffne den Kanal'), []);
    });

    test('a doNotTranslate name that is also a common word may be left out', () => {
        assert.deepEqual(check('de', 'Boards are shared', 'Tafeln werden geteilt'), []);

        const real = readGlossary(repoTree, 'de');
        assert.deepEqual(check('de', 'Channels are listed here', 'Kanäle werden hier aufgelistet', 'webapp', real), []);
        assert.deepEqual(check('de', 'Ask Mattermost support', 'Frag den Support', 'webapp', real), ['soft do-not-translate']);
    });

    test('a path through the UI that uses none of a step\'s labels is soft', () => {
        const labels = new Labels(files({
            'webapp/channels/src/i18n/en.json': {'settings.title': {defaultMessage: 'Settings'}, 'settings.display': {defaultMessage: 'Display'}},
            'webapp/channels/src/i18n/lt.json': {'settings.title': 'Nustatymai', 'settings.display': 'Ekranas'},
        }), 'lt');
        const path = (value, surface = 'webapp') => checkTranslation({item: {english: 'Change it in Settings > Display.', description: ''}, value, locale: 'lt', surface, glossary: [], labels});
        assert.deepEqual(path('Pakeiskite tai: Nustatymai > Ekranas.'), []);
        const [f, ...rest] = path('Pakeiskite tai: Nustatymai > Rodinys.', 'server');
        assert.deepEqual(rest, []);
        assert.equal(`${f.severity} ${f.rule}`, 'soft ui-path');
        assert.match(f.message, /"Display" uses none of this locale's labels for it: "Ekranas" \(settings\.display\)/);
    });
});

describe('proseSpans', () => {
    const prose = (english, surface) => proseSpans(english, surface).map(([start, end]) => english.slice(start, end));

    test('an ICU message\'s prose leaves out argument names, select and plural keys, and tag names', () => {
        assert.deepEqual(prose('Choose a {scheme, select, dark {dark} other {light}} theme', 'webapp'), ['Choose a ', 'dark', 'light', ' theme']);
        assert.deepEqual(prose('{count, plural, one {# reply} other {# replies}}', 'webapp'), [' reply', ' replies']);
        assert.deepEqual(prose('Read the <link>docs</link>', 'webapp'), ['Read the ', 'docs']);
    });

    test('an ICU message that does not parse is all prose', () => {
        assert.equal(proseSpans('Choose a {scheme', 'webapp'), null);
    });

    test('a Go message\'s prose leaves out its actions', () => {
        assert.deepEqual(prose('{{.UserName}} was deactivated.', 'server'), ['', ' was deactivated.']);
        assert.deepEqual(prose('Status: {{if .On}}on{{else}}off{{end}}', 'server'), ['Status: ', 'on', 'off', '']);
    });
});
