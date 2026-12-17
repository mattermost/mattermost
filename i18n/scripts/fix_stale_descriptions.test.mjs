// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {afterEach, beforeEach, describe, test} from 'node:test';

import {makeRepo, serverSource, webappSource} from './lib/fixture.mjs';

describe('fix_stale_descriptions.mjs', () => {
    let repo;
    let workdir;
    let base;
    const webapp = 'webapp/channels/src/i18n/en.json';
    const server = 'server/i18n/en.json';
    const answer = (body) => fs.writeFileSync(path.join(workdir, 'redescribed.json'), JSON.stringify(body));
    const report = () => JSON.parse(fs.readFileSync(path.join(workdir, 'redescribed-report.json'), 'utf8'));
    const fix = () => repo.run('fix_stale_descriptions.mjs', workdir);
    const prepare = () => {
        const r = repo.run('find_stale_descriptions.mjs', workdir, '--base', base);
        assert.equal(r.status, 0, r.stderr);
    };

    beforeEach(() => {
        repo = makeRepo();
        workdir = path.join(repo.root, '..', `${path.basename(repo.root)}-work`);
        repo.write(webapp, webappSource({
            'admin.elasticsearch.caTitle': ['CA path:', 'Field label on the Elasticsearch admin page for the CA file path; ends with a colon.'],
            'admin.elasticsearch.title': ['Elasticsearch', 'Page title of System Console > Environment > Elasticsearch'],
            'admin.ldap.title': ['AD/LDAP', 'Page title of System Console > Authentication > AD/LDAP'],
        }));
        repo.write(server, serverSource({
            'api.elasticsearch.test.error': ['Elasticsearch test failed', 'Error on the Elasticsearch admin page when the connection test fails'],
            'api.post.error': ['Could not post', 'Error when a post fails'],
        }));
        base = repo.commit('base');

        repo.write(webapp, webappSource({
            'admin.elasticsearch.caTitle': ['CA path:', 'Field label on the Elasticsearch admin page for the CA file path; ends with a colon.'],
            'admin.elasticsearch.title': ['Search', 'Page title of System Console > Environment > Elasticsearch'],
            'admin.elasticsearch.type': ['Backend type:', 'Dropdown label on the Search page choosing Elasticsearch or OpenSearch'],
            'admin.ldap.title': ['AD/LDAP', 'Page title of System Console > Authentication > AD/LDAP'],
        }));
        repo.write(server, serverSource({
            'api.elasticsearch.test.error': ['Search server test failed', 'Error on the Elasticsearch admin page when the connection test fails'],
            'api.post.error': ['Could not post', 'Error when a post fails'],
        }));
        repo.commit('rename the page');
        prepare();
    });
    afterEach(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('writes the corrected descriptions, untouched keys among them, and nothing else, and check_changes.mjs passes', () => {
        const before = {webapp: JSON.parse(repo.read(webapp)), server: JSON.parse(repo.read(server))};
        answer({
            webapp: {
                'admin.elasticsearch.caTitle': {description: 'Field label on the System Console Search page for the CA file path; ends with a colon.', reason: 'The page is now Search.'},
                'admin.elasticsearch.title': {description: 'Page title of System Console > Environment > Search', reason: 'The page was renamed.'},
            },
            server: {
                'api.elasticsearch.test.error': {description: '', reason: 'Cannot tell which page shows it now.'},
            },
        });

        const r = fix();
        assert.equal(r.status, 0, r.stderr);
        const after = {webapp: JSON.parse(repo.read(webapp)), server: JSON.parse(repo.read(server))};
        assert.equal(after.webapp['admin.elasticsearch.caTitle'].description, 'Field label on the System Console Search page for the CA file path; ends with a colon.');
        assert.equal(after.webapp['admin.elasticsearch.title'].description, 'Page title of System Console > Environment > Search');
        assert.equal(after.server[0].description, '');

        // Only those three descriptions differ: every key, every English and every other description is as it was.
        const strip = (body) => JSON.stringify(body, (k, v) => (k === 'description' ? undefined : v));
        assert.equal(strip(after.webapp), strip(before.webapp));
        assert.equal(strip(after.server), strip(before.server));
        assert.equal(after.webapp['admin.elasticsearch.type'].description, before.webapp['admin.elasticsearch.type'].description);
        assert.equal(after.server[1].description, before.server[1].description);

        assert.deepEqual(report().written.webapp['admin.elasticsearch.title'], {
            english: 'Search',
            before: 'Page title of System Console > Environment > Elasticsearch',
            after: 'Page title of System Console > Environment > Search',
            reason: 'The page was renamed.',
        });
        assert.deepEqual(report().refused, []);

        const check = repo.run('check_changes.mjs', '--base', base);
        assert.equal(check.status, 0, check.stdout + check.stderr);
    });

    test('changes nothing when the answer has no corrections', () => {
        const before = [repo.read(webapp), repo.read(server)];
        answer({webapp: {}, server: {}});

        const r = fix();
        assert.equal(r.status, 0, r.stderr);
        assert.deepEqual([repo.read(webapp), repo.read(server)], before);
        assert.deepEqual(report(), {written: {webapp: {}, server: {}}, inSource: {webapp: {}, server: {}}, refused: []});

        answer({webapp: {'admin.elasticsearch.title': {description: 'Page title of System Console > Environment > Elasticsearch', reason: 'Same.'}}});
        assert.equal(fix().status, 0);
        assert.deepEqual([repo.read(webapp), repo.read(server)], before);
        assert.deepEqual(report().refused, ['webapp:admin.elasticsearch.title: unchanged']);
    });

    test('refuses what is not a correction to a description under review, and writes the rest', () => {
        answer({
            webapp: {
                'admin.ldap.title': {description: 'Something else', reason: 'Not under review.'},
                'admin.elasticsearch.type': {description: '', reason: 'Unsure.'},
                'admin.elasticsearch.caTitle': {description: 'CA path:', reason: 'Restated.'},
                'admin.elasticsearch.title': {description: 'Page title of System Console > Environment > Search'},
            },
            server: {
                'api.elasticsearch.test.error': {description: 'Error on the System Console Search page when the connection test fails', reason: 'The page is now Search.'},
            },
            other: {},
        });

        const r = fix();
        assert.equal(r.status, 0, r.stderr);
        assert.deepEqual(report().refused, [
            'unknown top-level field "other"; expected webapp, server',
            'webapp:admin.ldap.title: not under review',
            'webapp:admin.elasticsearch.type: the branch adds this key, so it needs a description, not an empty one',
            'webapp:admin.elasticsearch.caTitle: restates the English; say where it appears and what its variables are',
            'webapp:admin.elasticsearch.title: expected {"description": "...", "reason": "..."}',
        ]);
        assert.equal(repo.git('status', '--porcelain'), `M ${server}`);
        assert.equal(JSON.parse(repo.read(server))[0].description, 'Error on the System Console Search page when the connection test fails');
    });

    test('refuses a key whose description changed since the review was listed', () => {
        const en = JSON.parse(repo.read(webapp));
        en['admin.elasticsearch.title'].description = 'Edited by hand since';
        repo.write(webapp, JSON.stringify(en, null, 2) + '\n');
        answer({webapp: {'admin.elasticsearch.title': {description: 'Page title of System Console > Environment > Search', reason: 'Renamed.'}}});

        assert.equal(fix().status, 0);
        assert.deepEqual(report().refused, ['webapp:admin.elasticsearch.title: changed since the review was listed']);
        assert.equal(JSON.parse(repo.read(webapp))['admin.elasticsearch.title'].description, 'Edited by hand since');
    });

    test('reports, but does not write, a correction to a description held in a message descriptor', () => {
        const file = path.join(workdir, 'review.json');
        const listed = JSON.parse(fs.readFileSync(file, 'utf8'));
        listed.webapp.keys['admin.elasticsearch.title'].source = 'webapp/channels/src/elasticsearch_settings.tsx';
        fs.writeFileSync(file, JSON.stringify(listed));
        const before = repo.read(webapp);
        answer({webapp: {'admin.elasticsearch.title': {description: 'Page title of System Console > Environment > Search', reason: 'Renamed.'}}});

        assert.equal(fix().status, 0);
        assert.equal(repo.read(webapp), before);
        assert.equal(report().inSource.webapp['admin.elasticsearch.title'].source, 'webapp/channels/src/elasticsearch_settings.tsx');
        assert.deepEqual(report().written.webapp, {});
    });
});
