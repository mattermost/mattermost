// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// A release branch cut before master's translation run, then synced with
// master: plan_translations.mjs --sync takes what master translated, and
// a fix master made since, with no translator; finalize.mjs records the commit;
// check_changes.mjs holds the branch to exactly that.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {after, before, describe, test} from 'node:test';

import {json, makeRepo, ruPayload, seed} from './lib/fixture.mjs';

describe('a release branch synced with master', () => {
    let repo;
    let master;
    let release;
    let workdir;
    const step = (script, ...args) => {
        const r = repo.run(script, ...args);
        assert.equal(r.status, 0, `${script}: ${r.stdout}${r.stderr}`);
        return r;
    };
    const check = () => repo.run('check_changes.mjs', '--upstream', 'origin/release-1.0');
    const tamper = (rel, fn) => {
        const original = repo.read(rel);
        repo.write(rel, json(fn(JSON.parse(original))));
        try {
            return check();
        } finally {
            repo.write(rel, original);
        }
    };
    let planned;

    before(() => {
        repo = makeRepo();
        release = seed(repo).C;
        repo.git('branch', 'release-1.0', release);

        // Master's run translates ru, and a later fix there rewrites a
        // translation the release branch's own plan has no reason to touch.
        const run = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        step('plan_translations.mjs', run, '--base', release);
        fs.mkdirSync(path.join(run, 'translations', 'ru'), {recursive: true});
        fs.writeFileSync(path.join(run, 'translations', 'ru', 'all.json'), JSON.stringify(ruPayload));
        step('finalize.mjs', run, '--no-verify');
        fs.rmSync(run, {recursive: true, force: true});
        repo.commit('Translate');
        const ru = JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'));
        ru['app.title'] = 'Параметры канала';
        repo.write('webapp/channels/src/i18n/ru.json', json(ru));
        master = repo.commit('Fix a translation');
        repo.git('update-ref', 'refs/remotes/origin/master', master);
        repo.git('update-ref', 'refs/remotes/origin/release-1.0', release);

        repo.git('checkout', '-q', '-b', 'translations/release-1.0/test', release);
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        planned = step('plan_translations.mjs', workdir, '--upstream', 'origin/release-1.0', '--sync');
        step('finalize.mjs', workdir, '--no-verify');
        repo.commit('Sync');
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('plans no translator work for what master translated', () => {
        assert.match(planned.stdout, new RegExp(`synced with master at ${master}`));
        const plan = JSON.parse(fs.readFileSync(path.join(workdir, 'plan.json'), 'utf8'));
        assert.deepEqual(plan.surfaces.webapp.locales.ru.items, {});
        assert.deepEqual(plan.surfaces.server.locales.ru.items, {});

        // de is not up to date on master either, so its work stays here.
        assert.ok(Object.keys(plan.surfaces.webapp.locales.de.items).length);
    });

    test('takes master\'s translations, its later fix included, and records the commit', () => {
        const ru = JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'));
        assert.equal(ru['app.title'], 'Параметры канала');
        assert.equal(ru['app.new'], ruPayload.webapp['app.new']);
        const server = JSON.parse(repo.read('server/i18n/ru.json'));
        assert.equal(server.find((e) => e.id === 'api.retry').translation, ruPayload.server['api.retry']);
        assert.deepEqual(JSON.parse(repo.read('i18n/sync.json')), {from: 'master', commit: master});

        const baseline = JSON.parse(repo.read('i18n/baseline.json'));
        assert.equal(baseline.webapp.ru, release);
        assert.notEqual(baseline.webapp.de, release);

        const report = fs.readFileSync(path.join(workdir, 'report.md'), 'utf8');
        assert.match(report, /\| Synced \|/);
        assert.match(report, /\| ru \| 0 \| 0 \| 0 \| 0 \| 0 \| 0 \| 7 \| 0 \| 3 \|/);
    });

    test('passes check_changes as finalize wrote it', () => {
        const r = check();
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stdout, /checked as a translation run/);
    });

    test('rejects a synced key that does not hold master\'s translation', () => {
        const r = tamper('webapp/channels/src/i18n/ru.json', (ru) => ({...ru, 'app.title': 'Настройки канала!'}));
        assert.equal(r.status, 1);
        assert.match(r.stderr, /app\.title does not hold the translation master has at /);
    });

    test('rejects a sync commit that is not on master', () => {
        const other = repo.git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'commit-tree', '-p', master, '-m', 'elsewhere', `${master}^{tree}`);
        const r = tamper('i18n/sync.json', (s) => ({...s, commit: other}));
        assert.equal(r.status, 1);
        assert.match(r.stderr, /is not on origin\/master/);
    });

    test('syncs only a branch that follows another, from one ref', () => {
        const again = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        try {
            let r = repo.run('plan_translations.mjs', again, '--sync');
            assert.equal(r.status, 2);
            assert.match(r.stderr, /this branch follows origin\/master, the branch it would sync with/);
            r = repo.run('plan_translations.mjs', again, '--upstream', 'refs/remotes/origin/master', '--sync');
            assert.equal(r.status, 2);
            assert.match(r.stderr, /the branch it would sync with/);
            r = repo.run('plan_translations.mjs', again, '--upstream', 'origin/release-1.0', '--sync', '--sync-from', 'origin/master');
            assert.equal(r.status, 2);
            assert.match(r.stderr, /usage:/);
        } finally {
            fs.rmSync(again, {recursive: true, force: true});
        }
    });

    test('never syncs back to an older commit', () => {
        const older = repo.git('rev-parse', `${master}^`);
        repo.git('update-ref', 'refs/remotes/origin/master', older);
        try {
            const again = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
            const r = repo.run('plan_translations.mjs', again, '--upstream', 'origin/release-1.0', '--sync-from', 'origin/master');
            fs.rmSync(again, {recursive: true, force: true});
            assert.equal(r.status, 2);
            assert.match(r.stderr, /a sync never goes back/);
        } finally {
            repo.git('update-ref', 'refs/remotes/origin/master', master);
        }
    });

    test('finds nothing to sync once the branch has taken it', () => {
        const again = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        try {
            step('plan_translations.mjs', again, '--upstream', 'origin/release-1.0', '--sync-from', 'origin/master');
            const plan = JSON.parse(fs.readFileSync(path.join(again, 'plan.json'), 'utf8'));
            for (const {locales} of Object.values(plan.surfaces)) {
                for (const l of Object.values(locales)) {
                    assert.deepEqual(l.sync, {});
                }
            }
        } finally {
            fs.rmSync(again, {recursive: true, force: true});
        }
    });

    test('outside a translation run, a change to i18n/sync.json fails', () => {
        repo.git('checkout', '-q', '-b', 'not-a-run');
        try {
            const r = tamper('i18n/sync.json', (s) => ({...s, commit: release}));
            assert.equal(r.status, 1);
            assert.match(r.stderr, /i18n\/sync\.json: changed outside a translation run/);
        } finally {
            repo.git('checkout', '-q', 'translations/release-1.0/test');
        }
    });
});
