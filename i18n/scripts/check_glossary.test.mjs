// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {after, afterEach, before, beforeEach, describe, test} from 'node:test';
import {fileURLToPath} from 'node:url';

import {makeRepo, seed, writeConfig} from './lib/fixture.mjs';

const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'check_glossary.mjs');
const json = (body) => JSON.stringify(body, null, 2) + '\n';

describe('check_glossary.mjs', () => {
    let root;
    const write = (rel, text) => {
        fs.mkdirSync(path.dirname(path.join(root, rel)), {recursive: true});
        fs.writeFileSync(path.join(root, rel), text);
    };
    const run = () => spawnSync(process.execPath, [script], {cwd: root, encoding: 'utf8'});

    beforeEach(() => {
        root = fs.mkdtempSync(path.join(os.tmpdir(), 'check-glossary-'));
        writeConfig(root);
        for (const locale of ['en', 'de', 'ru']) {
            write(`webapp/channels/src/i18n/${locale}.json`, json({}));
        }
        write('server/i18n/en.json', json([]));
        write('server/i18n/ru.json', json([]));
        write('i18n/glossary/en.json', json({
            Mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true},
            channel: {definition: 'A place to talk.', partOfSpeech: 'noun', doNotTranslate: false},
        }));
        write('i18n/glossary/de.json', json({Mattermost: {target: 'Mattermost'}, channel: {target: 'Kanal'}}));
        write('i18n/glossary/ru.json', json({Mattermost: {target: 'Mattermost'}, channel: {target: 'канал', note: 'Masculine.'}}));
        write('i18n/style.json', json({de: {address: 'informal', use: ['du'], avoid: ['Sie'], matchCase: true}}));
    });
    afterEach(() => fs.rmSync(root, {recursive: true, force: true}));

    test('passes consistent files', () => {
        const r = run();
        assert.equal(r.status, 0, r.stderr);
        assert.match(r.stdout, /glossary: 2 terms, 2 locales; style: 1 locales/);
    });

    test('reports each kind of problem', () => {
        write('i18n/glossary/en.json', json({
            Mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true},
            Boards: {definition: 'A product.', partOfSpeech: 'thing', doNotTranslate: false, commonWord: true, aliases: ['Mattermost']},
        }));
        write('i18n/glossary/ru.json', json({Mattermost: {target: 'Маттермост'}}));
        write('i18n/glossary/de.json', '{"Boards": {"target": "Boards"}, "Mattermost": {"target": "Mattermost", "extra": 1}}');
        write('i18n/glossary/fr.json', json({}));
        write('i18n/style.json', json({ru: {address: 'polite', use: ['вы'], avoid: ['вы']}}));

        const r = run();
        assert.equal(r.status, 1);
        for (const expected of [
            /partOfSpeech is "thing"/,
            /commonWord is for doNotTranslate terms only/,
            /"Boards": "Mattermost" is also "Mattermost"/,
            /ru\.json: missing "Boards"/,
            /ru\.json: "Mattermost": a doNotTranslate term's target is the term itself/,
            /de\.json: not in canonical form/,
            /de\.json: terms are not in en\.json order/,
            /de\.json: "Mattermost": unknown field "extra"/,
            /fr\.json: no catalog has this locale/,
            /style\.json: ru: address is formal or informal/,
            /style\.json: ru: вы in both use and avoid/,
        ]) {
            assert.match(r.stderr, expected);
        }
    });

    test('reports an excludes phrase with no form of its term', () => {
        write('i18n/glossary/en.json', json({
            Mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true, excludes: ['mattermost.com']},
            channel: {definition: 'A place to talk.', partOfSpeech: 'noun', doNotTranslate: false, aliases: ['channels'], excludes: ['Channels page', 'TV channel', 'the team', []]},
        }));

        const r = run();
        assert.equal(r.status, 1);
        assert.match(r.stderr, /"channel": excludes is not a non-empty list of non-empty strings/);

        write('i18n/glossary/en.json', json({
            Mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true, excludes: ['mattermost.com']},
            channel: {definition: 'A place to talk.', partOfSpeech: 'noun', doNotTranslate: false, aliases: ['channels'], excludes: ['Channels page', 'TV channel', 'the team']},
        }));
        const again = run();
        assert.equal(again.status, 1);
        assert.match(again.stderr, /"Mattermost": excludes "mattermost\.com", which has no form of the term/);
        assert.match(again.stderr, /"channel": excludes "the team", which has no form of the term/);
        assert.doesNotMatch(again.stderr, /Channels page|TV channel/);
    });

    test('requires a glossary file for every locale with a catalog', () => {
        fs.rmSync(path.join(root, 'i18n/glossary/de.json'));

        const r = run();
        assert.equal(r.status, 1);
        assert.match(r.stderr, /i18n\/glossary\/de\.json: missing; every locale with a catalog has one/);
    });
});

describe('check_glossary.mjs --base', () => {
    let repo;
    let base;
    const check = (...args) => repo.run('check_glossary.mjs', '--base', base, ...args);
    const addTerm = (ru, de = {target: 'Kanaleinstellungen'}) => {
        const add = (rel, entry) => repo.write(rel, json({...JSON.parse(repo.read(rel)), 'channel settings': entry}));
        add('i18n/glossary/en.json', {definition: 'The modal for one channel.', partOfSpeech: 'noun', doNotTranslate: false});
        add('i18n/glossary/ru.json', ru);
        add('i18n/glossary/de.json', de);
    };

    before(() => {
        repo = makeRepo();
        base = seed(repo).C;
    });
    after(() => fs.rmSync(repo.root, {recursive: true, force: true}));
    beforeEach(() => repo.git('checkout', '-q', '-B', 'translations/test', base));
    afterEach(() => repo.git('checkout', '-q', '--', 'i18n/glossary'));

    test('fails a new term whose target the catalogs never use, in a translation run', () => {
        addTerm({target: 'параметры канала'});
        const r = check();
        assert.equal(r.status, 1, r.stdout + r.stderr);
        assert.match(r.stderr, /ru\.json: "channel settings": the target "параметры канала" is in none of the 1 translation\(s\) of strings that use the term, such as webapp:app\.title: "Настройки канала"/);
        assert.doesNotMatch(r.stderr, /de\.json/);
        assert.equal(repo.run('check_glossary.mjs').status, 0);
    });

    test('only warns outside a translation run', () => {
        repo.git('checkout', '-q', 'master');
        addTerm({target: 'параметры канала'});
        const r = check();
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stderr, /warning: .*ru\.json: "channel settings": the target "параметры канала"/);
    });

    test('passes a target the catalogs use, inflected or not', () => {
        addTerm({target: 'настройки канала'});
        assert.equal(check().status, 0);
        repo.git('checkout', '-q', '--', 'i18n/glossary');
        addTerm({target: 'настройка канала'});
        assert.equal(check().status, 0);
    });

    test('passes a departure whose note names the strings it departs from', () => {
        addTerm({target: 'параметры канала', note: 'Not "Настройки канала" (app.title): the modal is titled Параметры.'});
        const r = check();
        assert.equal(r.status, 0, r.stdout + r.stderr);

        repo.git('checkout', '-q', '--', 'i18n/glossary');
        addTerm({target: 'параметры канала', note: 'Chosen for clarity.'});
        assert.equal(check().status, 1);
    });

    test('passes a term no translated string uses, and a doNotTranslate term', () => {
        const add = (rel, term, entry) => repo.write(rel, json({...JSON.parse(repo.read(rel)), [term]: entry}));
        add('i18n/glossary/en.json', 'exposure report', {definition: 'A report.', partOfSpeech: 'noun', doNotTranslate: false});
        add('i18n/glossary/ru.json', 'exposure report', {target: 'отчёт о доступе'});
        add('i18n/glossary/de.json', 'exposure report', {target: 'Zugriffsbericht'});
        add('i18n/glossary/en.json', 'Archive', {definition: 'A product.', partOfSpeech: 'noun', doNotTranslate: true});
        add('i18n/glossary/ru.json', 'Archive', {target: 'Archive'});
        add('i18n/glossary/de.json', 'Archive', {target: 'Archive'});
        const r = check();
        assert.equal(r.status, 0, r.stdout + r.stderr);
    });
});
