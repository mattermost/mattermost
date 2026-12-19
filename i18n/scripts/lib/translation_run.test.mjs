// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import {after, before, describe, test} from 'node:test';

import {makeRepo} from './fixture.mjs';
import {isTranslationRun} from './translation_run.mjs';

describe('isTranslationRun', () => {
    let repo;

    before(() => {
        repo = makeRepo();
        repo.write('README.md', 'x\n');
        repo.commit('A');
    });
    after(() => fs.rmSync(repo.root, {recursive: true, force: true}));

    test('goes by the branch name when I18N_TRANSLATION_RUN is unset', () => {
        repo.git('switch', '-q', 'master');
        assert.equal(isTranslationRun(repo.root, {}), false);
        assert.equal(isTranslationRun(repo.root, {I18N_TRANSLATION_RUN: ''}), false);

        repo.git('switch', '-q', '-c', 'translations/master/2026-12-01');
        assert.equal(isTranslationRun(repo.root, {}), true);

        repo.git('switch', '-q', '-c', 'fix-translations/master');
        assert.equal(isTranslationRun(repo.root, {}), false);

        repo.git('switch', '-q', '--detach');
        assert.equal(isTranslationRun(repo.root, {}), false);
    });

    test('takes I18N_TRANSLATION_RUN over the branch name', () => {
        repo.git('switch', '-q', 'master');
        assert.equal(isTranslationRun(repo.root, {I18N_TRANSLATION_RUN: 'true'}), true);

        repo.git('switch', '-q', 'translations/master/2026-12-01');
        assert.equal(isTranslationRun(repo.root, {I18N_TRANSLATION_RUN: 'false'}), false);
    });

    test('refuses any other value', () => {
        assert.throws(() => isTranslationRun(repo.root, {I18N_TRANSLATION_RUN: '1'}), /set it to true or false/);
    });
});
