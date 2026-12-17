// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {afterEach, beforeEach, describe, test} from 'node:test';
import {fileURLToPath} from 'node:url';

import {makeRepo, serverSource, webappSource} from './lib/fixture.mjs';

const toolkitWebapp = path.join(path.dirname(fileURLToPath(import.meta.url)), '../../webapp');
const formatjs = path.join(toolkitWebapp, 'node_modules/.bin/formatjs');

describe('find_stale_descriptions.mjs', () => {
    let repo;
    let workdir;
    let base;
    const review = () => JSON.parse(fs.readFileSync(path.join(workdir, 'review.json'), 'utf8'));
    const find = () => repo.run('find_stale_descriptions.mjs', workdir, '--base', base);

    beforeEach(() => {
        repo = makeRepo();
        workdir = path.join(repo.root, '..', `${path.basename(repo.root)}-work`);
        repo.write('webapp/channels/src/i18n/en.json', webappSource({
            'admin.elasticsearch.caTitle': ['CA path:', 'Field label on the Elasticsearch admin page for the CA file path'],
            'admin.elasticsearch.title': ['Elasticsearch', 'Page title of System Console > Environment > Elasticsearch'],
            'admin.elasticsearch.gone': ['Old toggle', 'Toggle on the Elasticsearch admin page'],
            'admin.ldap.title': ['AD/LDAP', 'Page title of System Console > Authentication > AD/LDAP'],
        }));
        repo.write('server/i18n/en.json', serverSource({
            'api.post.error': ['Could not post', 'Error when a post fails'],
        }));
        repo.write('webapp/channels/src/elasticsearch_settings.tsx', 'export const title = "Elasticsearch";\n');
        base = repo.commit('base');
    });
    afterEach(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('lists every key in a feature the branch changed, how each changed, and what it removed', () => {
        repo.write('webapp/channels/src/i18n/en.json', webappSource({
            'admin.elasticsearch.caTitle': ['CA path:', 'Field label on the Elasticsearch admin page for the CA file path'],
            'admin.elasticsearch.title': ['Search', 'Page title of System Console > Environment > Elasticsearch'],
            'admin.ldap.title': ['AD/LDAP', 'Page title of System Console > Authentication > AD/LDAP'],
            'admin.search.title': ['Search', ''],
        }));
        repo.write('webapp/channels/src/elasticsearch_settings.tsx', 'export const title = "Search";\n');
        repo.commit('rename the page');

        const r = find();
        assert.equal(r.status, 0, r.stderr);
        const {webapp, server} = review();
        assert.deepEqual(Object.keys(webapp.keys), ['admin.elasticsearch.caTitle', 'admin.elasticsearch.title', 'admin.search.title']);
        assert.equal(webapp.keys['admin.elasticsearch.caTitle'].change, undefined);
        assert.deepEqual(webapp.keys['admin.elasticsearch.title'], {
            english: 'Search',
            description: 'Page title of System Console > Environment > Elasticsearch',
            change: 'english',
            before: {english: 'Elasticsearch', description: 'Page title of System Console > Environment > Elasticsearch'},
        });
        assert.deepEqual(webapp.keys['admin.search.title'], {english: 'Search', description: '', change: 'added'});
        assert.deepEqual(webapp.removed, {'admin.elasticsearch.gone': {english: 'Old toggle', description: 'Toggle on the Elasticsearch admin page'}});
        assert.deepEqual(server, {keys: {}, removed: {}, omitted: 0});

        const diff = fs.readFileSync(path.join(workdir, 'code.diff'), 'utf8');
        assert.match(diff, /\+export const title = "Search";/);
        assert.doesNotMatch(diff, /i18n\/en\.json/);
    });

    test('lists nothing when the branch changes no key', () => {
        repo.write('webapp/channels/src/elasticsearch_settings.tsx', 'export const title = "Search";\n');
        repo.commit('code only');

        const r = find();
        assert.equal(r.status, 0, r.stderr);
        assert.deepEqual(review().webapp, {keys: {}, removed: {}, omitted: 0});
    });

    test('leaves out a whole feature too big to list, but never a changed key', () => {
        const many = Object.fromEntries(Array.from({length: 1600}, (_, i) => [`big.feature.k${String(i).padStart(4, '0')}`, [`String ${i}`, `Label ${i}`]]));
        repo.write('webapp/channels/src/i18n/en.json', webappSource({...many, 'admin.elasticsearch.title': ['Elasticsearch', 'Page title']}));
        base = repo.commit('many');
        repo.write('webapp/channels/src/i18n/en.json', webappSource({
            ...many,
            'big.feature.k0000': ['Reworded', 'Label 0'],
            'admin.elasticsearch.title': ['Search', 'Page title'],
        }));
        repo.commit('reword');

        const r = find();
        assert.equal(r.status, 0, r.stderr);
        const {keys, omitted} = review().webapp;
        assert.deepEqual(Object.keys(keys), ['admin.elasticsearch.title', 'big.feature.k0000']);
        assert.equal(omitted, 1599);
    });

    test('marks a webapp key whose message descriptor in source holds its description', {skip: !fs.existsSync(formatjs) && 'webapp/node_modules is not installed'}, () => {
        repo.write('webapp/channels/package.json', '{}\n');
        fs.symlinkSync(path.join(toolkitWebapp, 'node_modules'), path.join(repo.root, 'webapp/node_modules'));
        repo.write('webapp/channels/src/elasticsearch_settings.tsx', [
            "import {defineMessages} from 'react-intl';",
            'export const messages = defineMessages({',
            "    title: {id: 'admin.elasticsearch.title', defaultMessage: 'Search', description: 'Page title of System Console > Environment > Search'},",
            "    caTitle: {id: 'admin.elasticsearch.caTitle', defaultMessage: 'CA path:'},",
            '});',
            '',
        ].join('\n'));
        repo.write('webapp/channels/src/i18n/en.json', webappSource({
            'admin.elasticsearch.caTitle': ['CA path:', 'Field label on the Elasticsearch admin page for the CA file path'],
            'admin.elasticsearch.title': ['Search', 'Page title of System Console > Environment > Search'],
            'admin.ldap.title': ['AD/LDAP', 'Page title of System Console > Authentication > AD/LDAP'],
        }));
        repo.commit('describe in source');

        const r = find();
        assert.equal(r.status, 0, r.stderr);
        const {keys} = review().webapp;
        assert.equal(keys['admin.elasticsearch.title'].source, 'webapp/channels/src/elasticsearch_settings.tsx');
        assert.equal(keys['admin.elasticsearch.caTitle'].source, undefined);
    });
});
