// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// A run over a project other than the monorepo: one ICU surface whose catalogs
// sit in i18n/ beside the pipeline's own files, a locale whose file is named
// otherwise (nb_NO), hashed keys located by source file, and a glossary of the
// project's own on top of the monorepo's.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {after, before, describe, test} from 'node:test';
import {fileURLToPath} from 'node:url';

import {json, makeRepo, writeConfig} from './lib/fixture.mjs';

const source = (entries) => json(Object.fromEntries(Object.entries(entries).map(([k, [defaultMessage, description]]) => [k, {defaultMessage, description}])));

describe('a project other than the monorepo', () => {
    let repo;
    let workdir;
    let base;

    before(() => {
        repo = makeRepo();
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-project-'));
        writeConfig(repo.root, {
            upstream: 'origin/main',
            surfaces: {
                app: {dir: 'i18n', format: 'icu', files: {'nb-NO': 'nb_NO'}, locate: {command: ['node', 'locate.mjs'], cwd: '.'}},
            },
            checks: [],
        });
        repo.write('locate.mjs', `console.log(JSON.stringify(${JSON.stringify({Ab12Cd: 'src/call.tsx', Ef34Gh: 'src/call.tsx', Ij56Kl: 'src/settings.tsx'})}));\n`);
        repo.write('i18n/en.json', source({
            Ab12Cd: ['Join call', 'Button in the call banner that joins the call in progress'],
            Ef34Gh: ['Leave call', 'Button in the call controls that leaves the call'],
            Ij56Kl: ['Noise suppression', 'Setting that filters background noise from the microphone'],
        }));
        repo.write('i18n/de.json', json({}));
        repo.write('i18n/nb_NO.json', json({Ab12Cd: 'Bli med i samtalen'}));
        repo.write('i18n/baseline.json', '{}\n');
        repo.write('i18n/glossary/en.json', json({'noise suppression': {definition: 'Filtering background noise from the microphone during a call.', partOfSpeech: 'noun', doNotTranslate: false}}));
        repo.write('i18n/glossary/de.json', json({'noise suppression': {target: 'Rauschunterdrückung'}}));
        repo.write('i18n/glossary/nb-NO.json', json({'noise suppression': {target: 'støydemping'}}));
        base = repo.commit('project');
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('runs from anywhere with --project', () => {
        const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'find_new_strings.mjs');
        const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-project-strings-'));
        const r = spawnSync(process.execPath, [script, '--project', repo.root, scratch], {cwd: os.tmpdir(), encoding: 'utf8'});
        assert.equal(r.status, 0, r.stderr);
        assert.deepEqual(Object.keys(JSON.parse(fs.readFileSync(path.join(scratch, 'strings.json'), 'utf8')).app).sort(), ['Ab12Cd', 'Ef34Gh', 'Ij56Kl']);
        fs.rmSync(scratch, {recursive: true, force: true});
    });

    test('plans by locale tag, cuts by source file, and hints with the project glossary', () => {
        const r = repo.run('plan_translations.mjs', workdir, '--base', base);
        assert.equal(r.status, 0, r.stderr);

        const plan = JSON.parse(fs.readFileSync(path.join(workdir, 'plan.json'), 'utf8'));
        assert.deepEqual(Object.keys(plan.surfaces.app.locales).sort(), ['de', 'nb-NO']);

        const slice = JSON.parse(fs.readFileSync(path.join(workdir, 'remaining/nb-NO/01.json'), 'utf8'));
        assert.equal(slice.catalogs.app, path.join(fs.realpathSync(repo.root), 'i18n/nb_NO.json'));
        assert.deepEqual(slice.language.pluralForms.app.required, ['one', 'other']);
        assert.deepEqual(Object.keys(slice.app).sort(), ['Ef34Gh', 'Ij56Kl']);
        assert.equal(slice.app.Ef34Gh.source, 'src/call.tsx');
        assert.deepEqual(slice.app.Ef34Gh.siblings, {Ab12Cd: {english: 'Join call', translation: 'Bli med i samtalen'}});
        assert.equal(slice.app.Ij56Kl.siblings, undefined);
        assert.ok(slice.app.Ij56Kl.terms.some((t) => t.term === 'noise suppression' && t.target === 'støydemping'));
    });

    test('finds the run from its work directory whatever order the options come in', () => {
        const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'find_empty_descriptions.mjs');
        const earlier = path.join(workdir, 'earlier.json');
        fs.writeFileSync(earlier, JSON.stringify({app: {}}));
        const r = spawnSync(process.execPath, [script, '--suggest', earlier, workdir], {cwd: os.tmpdir(), encoding: 'utf8'});
        assert.equal(r.status, 0, r.stderr);
        assert.ok(JSON.parse(fs.readFileSync(path.join(workdir, 'undescribed.json'), 'utf8')).app);
        fs.rmSync(earlier);
    });

    test('validates from anywhere, and finalizes into the file the locale is named by', () => {
        const answer = (locale, body) => {
            const file = path.join(workdir, 'translations', locale, 'all.json');
            fs.mkdirSync(path.dirname(file), {recursive: true});
            fs.writeFileSync(file, JSON.stringify({app: body}));
            return file;
        };
        answer('de', {Ab12Cd: 'Anruf beitreten', Ef34Gh: 'Anruf verlassen', Ij56Kl: 'Rauschunterdrückung'});
        const nb = answer('nb-NO', {Ef34Gh: 'Forlat samtalen', Ij56Kl: 'Støydemping'});

        const v = repo.run('validate_locale.mjs', workdir, nb);
        assert.equal(v.status, 0, v.stdout + v.stderr);

        const r = repo.run('finalize.mjs', workdir, '--no-verify');
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.deepEqual(JSON.parse(repo.read('i18n/nb_NO.json')), {Ab12Cd: 'Bli med i samtalen', Ef34Gh: 'Forlat samtalen', Ij56Kl: 'Støydemping'});
        assert.equal(fs.existsSync(path.join(repo.root, 'i18n/nb-NO.json')), false);
        assert.deepEqual(JSON.parse(repo.read('i18n/baseline.json')), {app: {de: base, 'nb-NO': base}});
    });

    test('reads a path\'s labels from the project\'s catalogs and the monorepo webapp\'s', () => {
        const paths = makeRepo();
        const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-project-paths-'));
        writeConfig(paths.root, {upstream: 'origin/main', surfaces: {app: {dir: 'i18n', format: 'icu'}}, checks: []});
        paths.write('i18n/en.json', source({
            Qr12St: ['Settings', 'Title of the settings window'],
            Uv34Wx: ['Noise suppression', 'Setting that filters background noise from the microphone'],
            Yz56Ab: ['Turn it on in Settings > Noise suppression, or ask an admin to enable it in System Console > Plugins.', 'Hint shown when noise suppression is off'],
        }));
        paths.write('i18n/de.json', json({Qr12St: 'Einstellungen', Uv34Wx: 'Rauschunterdrückung'}));
        paths.write('i18n/baseline.json', '{}\n');
        const start = paths.commit('project');

        const r = paths.run('plan_translations.mjs', dir, '--base', start);
        assert.equal(r.status, 0, r.stderr);
        const {labels} = JSON.parse(fs.readFileSync(path.join(dir, 'remaining/de/01.json'), 'utf8')).app.Yz56Ab;
        assert.deepEqual(labels.Settings, {Qr12St: 'Einstellungen'});
        assert.deepEqual(labels['Noise suppression'], {Uv34Wx: 'Rauschunterdrückung'});
        assert.ok(Object.keys(labels['System Console']).every((k) => k.startsWith('mattermost:')));
        assert.ok(Object.values(labels['System Console']).includes('Systemkonsole'));

        const answer = (value) => {
            const file = path.join(dir, 'translations', 'de', 'all.json');
            fs.mkdirSync(path.dirname(file), {recursive: true});
            fs.writeFileSync(file, JSON.stringify({app: {Yz56Ab: value}}));
            return file;
        };
        const good = paths.run('validate_locale.mjs', dir, answer('Aktiviere sie unter Einstellungen > Rauschunterdrückung, oder bitte einen Admin, sie unter Systemkonsole > Plugins zu aktivieren.'));
        assert.equal(good.status, 0, good.stdout + good.stderr);
        const bad = paths.run('validate_locale.mjs', dir, answer('Aktiviere sie unter Optionen > Geräuschfilter, oder bitte einen Admin, sie unter Systemkonsole > Plugins zu aktivieren.'));
        assert.notEqual(bad.status, 0);
        assert.match(bad.stdout + bad.stderr, /"Settings" uses none of this locale's labels/);

        fs.rmSync(paths.root, {recursive: true, force: true});
        fs.rmSync(dir, {recursive: true, force: true});
    });

    test('hints a path with the project\'s own label first, and keeps each surface\'s translation of a shared key', () => {
        const paths = makeRepo();
        const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-project-paths-'));
        writeConfig(paths.root, {upstream: 'origin/main', surfaces: {app: {dir: 'i18n', format: 'icu'}, standalone: {dir: 'standalone/i18n', format: 'icu'}}, checks: []});
        const english = {
            Qr12St: ['Settings', 'Title of the settings window'],
            Uv34Wx: ['Noise suppression', 'Setting that filters background noise from the microphone'],
            Yz56Ab: ['Turn it on in Settings > Noise suppression.', 'Hint shown when noise suppression is off'],
        };
        paths.write('i18n/en.json', source(english));
        paths.write('i18n/de.json', json({Qr12St: 'Optionen', Uv34Wx: 'Rauschunterdrückung'}));
        paths.write('standalone/i18n/en.json', source({Qr12St: english.Qr12St}));
        paths.write('standalone/i18n/de.json', json({Qr12St: 'Konfiguration'}));
        paths.write('i18n/baseline.json', '{}\n');
        const start = paths.commit('project');

        const r = paths.run('plan_translations.mjs', dir, '--base', start);
        assert.equal(r.status, 0, r.stderr);
        const {labels} = JSON.parse(fs.readFileSync(path.join(dir, 'remaining/de/01.json'), 'utf8')).app.Yz56Ab;
        const [first, second, ...rest] = Object.entries(labels.Settings);
        assert.deepEqual([first, second].sort(), [['app:Qr12St', 'Optionen'], ['standalone:Qr12St', 'Konfiguration']]);
        assert.ok(rest.length && rest.every(([k]) => k.startsWith('mattermost:')));

        const file = path.join(dir, 'translations', 'de', 'all.json');
        fs.mkdirSync(path.dirname(file), {recursive: true});
        fs.writeFileSync(file, JSON.stringify({app: {Yz56Ab: 'Aktiviere sie unter Optionen > Rauschunterdrückung.'}}));
        const v = paths.run('validate_locale.mjs', dir, file);
        assert.equal(v.status, 0, v.stdout + v.stderr);

        fs.rmSync(paths.root, {recursive: true, force: true});
        fs.rmSync(dir, {recursive: true, force: true});
    });

    test('finalizes a project\'s first run, which writes its first baseline', () => {
        const first = makeRepo();
        const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-project-first-'));
        writeConfig(first.root, {upstream: 'origin/main', surfaces: {app: {dir: 'i18n', format: 'icu'}}, checks: []});
        first.write('i18n/en.json', source({Ab12Cd: ['Join call', 'Button in the call banner that joins the call in progress']}));
        first.write('i18n/de.json', json({}));
        const start = first.commit('project');

        const r = first.run('plan_translations.mjs', dir, '--base', start);
        assert.equal(r.status, 0, r.stderr);
        const file = path.join(dir, 'translations', 'de', 'all.json');
        fs.mkdirSync(path.dirname(file), {recursive: true});
        fs.writeFileSync(file, JSON.stringify({app: {Ab12Cd: 'Anruf beitreten'}}));
        const f = first.run('finalize.mjs', dir, '--no-verify');
        assert.equal(f.status, 0, f.stdout + f.stderr);
        assert.deepEqual(JSON.parse(first.read('i18n/baseline.json')), {app: {de: start}});

        first.git('checkout', '-q', '-b', 'translations/first');
        first.commit('Translate');
        const passed = first.run('check_changes.mjs', '--base', start);
        assert.equal(passed.status, 0, passed.stdout + passed.stderr);

        fs.rmSync(first.root, {recursive: true, force: true});
        fs.rmSync(dir, {recursive: true, force: true});
    });

    describe('check_changes on a project\'s first run', () => {
        let first;
        let start;

        before(() => {
            first = makeRepo();
            writeConfig(first.root, {upstream: 'origin/main', surfaces: {app: {dir: 'i18n', format: 'icu'}}, checks: []});
            first.write('i18n/en.json', source({Ab12Cd: ['Join call', 'Button in the call banner that joins the call in progress']}));
            first.write('i18n/de.json', json({}));
            start = first.commit('project');
            first.git('checkout', '-q', '-b', 'translations/first');
            first.write('i18n/de.json', json({Ab12Cd: 'Anruf beitreten'}));
        });
        after(() => {
            fs.rmSync(first.root, {recursive: true, force: true});
        });

        test('fails translations with no baseline', () => {
            fs.rmSync(path.join(first.root, 'i18n/baseline.json'), {force: true});
            const r = first.run('check_changes.mjs', '--base', start);
            assert.equal(r.status, 1, r.stdout + r.stderr);
            assert.match(r.stderr, /i18n\/baseline\.json: missing\. A project's first run writes it/);
        });

        test('fails a first run that syncs', () => {
            first.write('i18n/sync.json', json({from: 'main', commit: start}));
            try {
                const r = first.run('check_changes.mjs', '--base', start);
                assert.equal(r.status, 1, r.stdout + r.stderr);
                assert.match(r.stderr, /i18n\/sync\.json: a project's first run cannot sync/);

                const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
                const plan = first.run('plan_translations.mjs', scratch, '--base', start, '--sync-from', start);
                fs.rmSync(scratch, {recursive: true, force: true});
                assert.equal(plan.status, 2, plan.stdout + plan.stderr);
                assert.match(plan.stderr, /a project's first run, which cannot sync/);
            } finally {
                fs.rmSync(path.join(first.root, 'i18n/sync.json'), {force: true});
            }
        });

        test('fails a first baseline anywhere but the base', () => {
            const elsewhere = first.git('commit-tree', '-m', 'elsewhere', `${start}^{tree}`);
            first.write('i18n/baseline.json', json({app: {de: elsewhere}}));
            const r = first.run('check_changes.mjs', '--base', start);
            assert.equal(r.status, 1, r.stdout + r.stderr);
            assert.match(r.stderr, new RegExp(`app/de is ${elsewhere}, but a project's first baseline is at the run's base, ${start}`));
        });

        test('passes a first baseline at the base', () => {
            first.write('i18n/baseline.json', json({app: {de: start}}));
            const r = first.run('check_changes.mjs', '--base', start);
            assert.equal(r.status, 0, r.stdout + r.stderr);
        });

        test('passes a branch that only removes translations, with no baseline', () => {
            fs.rmSync(path.join(first.root, 'i18n/baseline.json'), {force: true});
            const removed = first.commit('translated by hand before the pipeline');
            first.write('i18n/de.json', json({}));
            const r = first.run('check_changes.mjs', '--base', removed);
            assert.equal(r.status, 0, r.stdout + r.stderr);
        });
    });

    test('outside a translation run, holds back the catalogs beside the config but not the config', () => {
        const own = makeRepo();
        const config = {upstream: 'origin/main', surfaces: {app: {dir: 'i18n', format: 'icu'}}, checks: []};
        writeConfig(own.root, config);
        own.write('i18n/en.json', source({Ab12Cd: ['Join call', 'Button in the call banner that joins the call in progress']}));
        own.write('i18n/de.json', json({Ab12Cd: 'Anruf beitreten'}));
        const start = own.commit('project');

        writeConfig(own.root, {...config, checks: [{name: 'catalogs', command: ['true']}]});
        const ok = own.run('check_changes.mjs', '--base', start);
        assert.equal(ok.status, 0, ok.stdout + ok.stderr);

        own.write('i18n/de.json', json({Ab12Cd: 'Dem Anruf beitreten'}));
        const held = own.run('check_changes.mjs', '--base', start);
        assert.notEqual(held.status, 0);
        assert.match(held.stdout + held.stderr, /i18n\/de\.json: changed outside a translation run/);
        assert.doesNotMatch(held.stdout + held.stderr, /config\.json/);

        fs.rmSync(own.root, {recursive: true, force: true});
    });

    test('check_glossary holds the project to the monorepo\'s locales, and its terms apart from the core\'s', () => {
        repo.write('i18n/glossary/en.json', json({
            'noise suppression': {definition: 'Filtering background noise from the microphone during a call.', partOfSpeech: 'noun', doNotTranslate: false},
            mattermost: {definition: 'The product.', partOfSpeech: 'noun', doNotTranslate: true},
        }));
        const r = repo.run('check_glossary.mjs');
        assert.equal(r.status, 1);
        assert.match(r.stderr, /i18n: the monorepo ships .*; missing .*\bfr\b/);
        assert.match(r.stderr, /"mattermost" is a form of the core glossary's "Mattermost"/);
    });
});
