// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import {describe, test} from 'node:test';

import {Labels, labelIndex, pathSteps} from './ui_paths.mjs';

const webapp = 'webapp/channels/src/i18n';
const tree = (catalogs) => ({
    read: (rel) => (rel in catalogs ? JSON.stringify(catalogs[rel]) : null),
});
const source = {
    'user.settings.modal.title': {defaultMessage: 'Settings'},
    'user.settings.modal.display': {defaultMessage: 'Display'},
    'user.settings.display.rich_text': {defaultMessage: 'Rich text editing'},
    'user.settings.modal.advanced': {defaultMessage: 'Advanced'},
    'user.settings.advance.sendTitle': {defaultMessage: 'Send Messages on CTRL+ENTER'},
    'admin.sidebar.display': {defaultMessage: 'Display'},
    'admin.sidebar.system_console': {defaultMessage: 'System Console'},
    'admin.sidebar.view': {defaultMessage: 'View'},
    'menu.profile': {defaultMessage: 'Profile'},
    'menu.security': {defaultMessage: 'Security:'},
    sentence: {defaultMessage: 'Display the channel. Then leave.'},
    with_argument: {defaultMessage: 'Display {name}'},
};
const repo = tree({
    [`${webapp}/en.json`]: source,
    [`${webapp}/lt.json`]: {
        'user.settings.modal.title': 'Nustatymai',
        'user.settings.modal.display': 'Ekranas',
        'admin.sidebar.display': 'Rodymas',
        'admin.sidebar.system_console': 'Sistemos konsolė',
        'menu.profile': 'Profilis',
        'menu.security': 'Saugumas:',
    },
    [`${webapp}/ru.json`]: {
        'admin.sidebar.system_console': 'Системная консоль',
    },
    [`${webapp}/ja.json`]: {
        'user.settings.modal.title': '設定',
        'user.settings.modal.display': '表示',
    },
});
const steps = (english) => pathSteps(english, labelIndex(repo)).map(({step, keys}) => `${step}=${keys.join('+')}`);

describe('ui paths', () => {
    test('a label is a few words of plain text, matched by its English in any case', () => {
        const index = labelIndex(repo);
        assert.deepEqual(index.get('display'), ['user.settings.modal.display', 'admin.sidebar.display']);
        assert.deepEqual(index.get('security'), ['menu.security']);
        assert.equal(index.has('display the channel. then leave.'), false);
        assert.equal(index.has('display {name}'), false);
    });

    test('each step of a path is matched to the labels with its English', () => {
        assert.deepEqual(steps('You can switch back anytime in Settings > Display > Rich text editing.'), [
            'Settings=user.settings.modal.title',
            'Display=user.settings.modal.display+admin.sidebar.display',
            'Rich text editing=user.settings.display.rich_text',
        ]);
        assert.deepEqual(steps('Open **Profile → Security** to create a new token.'), ['Profile=menu.profile', 'Security=menu.security']);
        assert.deepEqual(steps('Go to <strong>System Console > Display</strong>, then {name} > Display.'), [
            'System Console=admin.sidebar.system_console',
            'Display=user.settings.modal.display+admin.sidebar.display',
        ]);
        assert.deepEqual(steps({one: 'Open Profile > Security in {{.Days}} day', other: 'Open Profile > Security in {{.Days}} days'}), ['Profile=menu.profile', 'Security=menu.security']);
    });

    test('a step is not a label that is only part of a longer name, and a sentence without a path has none', () => {
        assert.deepEqual(steps('You can see it under Site Reports -> View Statistics.'), []);
        assert.deepEqual(steps('Display the Settings, then Security.'), []);
        assert.deepEqual(steps('Create block quotes using <code>></code>.'), []);
    });

    test('markup around a path marks where it starts and ends', () => {
        assert.deepEqual(steps('Go to <b>Settings > Display on mobile</b> to change it.'), ['Settings=user.settings.modal.title']);
        assert.deepEqual(steps('Go to Settings > Display on mobile to change it.'), [
            'Settings=user.settings.modal.title',
            'Display=user.settings.modal.display+admin.sidebar.display',
        ]);
        assert.deepEqual(steps('Use **Sync** in Settings > Display, or **Profile > Security**.'), [
            'Settings=user.settings.modal.title',
            'Display=user.settings.modal.display+admin.sidebar.display',
            'Profile=menu.profile',
            'Security=menu.security',
        ]);
        assert.deepEqual(steps('To send messages by pressing <b>CTRL+ENTER</b>, go to **Settings > Advanced > Send Messages on CTRL+ENTER**.'), [
            'Settings=user.settings.modal.title',
            'Advanced=user.settings.modal.advanced',
            'Send Messages on CTRL+ENTER=user.settings.advance.sendTitle',
        ]);
    });

    test('markup around each step of a path marks it out as markup around the whole path does', () => {
        const both = ['Settings=user.settings.modal.title', 'Display=user.settings.modal.display+admin.sidebar.display'];
        assert.deepEqual(steps('Go to <b>Settings</b> > <b>Display</b>.'), both);
        assert.deepEqual(steps('Go to **Settings** > **Display** to change it.'), both);
        assert.deepEqual(steps('Go to "Settings" > "Display" to change it.'), both);
        assert.deepEqual(steps('Go to “Settings” → “Display” to change it.'), both);
        assert.deepEqual(steps('Go to `Settings` > `Display` to change it.'), both);
        assert.deepEqual(steps('Go to <b>Settings</b> > <b>Display on mobile</b> to change it.'), ['Settings=user.settings.modal.title']);
        assert.deepEqual(steps('Use **Sync** in **Settings** > **Display**, or **Profile > Security**.'), [...both, 'Profile=menu.profile', 'Security=menu.security']);
    });

    test('a locale\'s labels for a path, one key for each translation', () => {
        const labels = new Labels(repo, 'lt');
        assert.deepEqual(labels.of('In Settings > Display > Rich text editing').map(({step, labels: l}) => [step, l]), [
            ['Settings', {'user.settings.modal.title': 'Nustatymai'}],
            ['Display', {'user.settings.modal.display': 'Ekranas', 'admin.sidebar.display': 'Rodymas'}],
        ]);
        assert.deepEqual(new Labels(repo, 'xx').of('In Settings > Display'), []);
    });

    test('a path is missing a step when it uses none of the step\'s labels', () => {
        const missing = (locale, english, value, answers) => new Labels(repo, locale, answers).missing(english, value).map(({step}) => step);
        const english = 'Go to Settings > Display > Rich text editing.';
        assert.deepEqual(missing('lt', english, 'Eikite į Nustatymai > Rodymas > Raiškiojo teksto redagavimas.'), []);
        assert.deepEqual(missing('lt', english, 'Eikite į Nustatymai > Ekranas.'), []);
        assert.deepEqual(missing('lt', english, 'Eikite į Parametrai > Vaizdas.'), ['Settings', 'Display']);
        assert.deepEqual(missing('lt', 'Open **Profile > Security**', 'Atidarykite **Profilis > Saugumas**'), []);
        assert.deepEqual(missing('ja', english, '設定 > 表示 からどうぞ'), []);
        assert.deepEqual(missing('ja', english, '設定 > 外観 からどうぞ'), ['Display']);
        assert.deepEqual(missing('lt', english, 'Ekranas rodo tekstą. Eikite į Nustatymai > Vaizdas.'), ['Display']);
    });

    test('only the words against a separator are a translated path\'s steps', () => {
        const missing = (value) => new Labels(repo, 'lt').missing('Go to Settings > Display.', value).map(({step}) => step);
        assert.deepEqual(missing('Ekranas rodo tekstą ir Nustatymai > Vaizdas.'), ['Display']);
        assert.deepEqual(missing('Eikite į Nustatymai paskyros > Ekranas.'), ['Settings']);
        assert.deepEqual(missing('Eikite į „Nustatymai“ > „Ekranas“.'), []);
        assert.deepEqual(missing('Eikite į <b>Nustatymai</b> > <b>Ekranas</b>.'), []);
        assert.deepEqual(missing('Eikite į Nustatymai > į Ekranas.'), []);
    });

    test('a label inflected for the sentence is still the label', () => {
        const missing = (value) => new Labels(repo, 'ru').missing('in System Console > Users', value).map(({step}) => step);
        assert.deepEqual(missing('в Системной консоли > Пользователи'), []);
        assert.deepEqual(missing('в Консоли администратора > Пользователи'), ['System Console']);
    });

    test('a run\'s own answer for a label is the label its paths are checked against', () => {
        const labels = new Labels(repo, 'lt', {'user.settings.modal.display': 'Vaizdas', 'admin.sidebar.display': 'Vaizdas'});
        assert.deepEqual(labels.missing('Settings > Display', 'Nustatymai > Vaizdas'), []);
    });
});
