// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Whether this checkout is a translation run, the only kind of branch that may
// change a non-English catalog. Anything else leaves them to the next run, even
// to remove keys en.json dropped, so that it never conflicts with one.
//
// I18N_TRANSLATION_RUN says so when it is set, to true or false: CI sets it,
// since it checks out a detached head and alone knows where a pull request
// comes from. Unset, a branch named translations/* is a translation run.
// server/Makefile reads the same variable, the same way.
import {currentBranch} from './repo.mjs';

export const TRANSLATION_BRANCH_PREFIX = 'translations/';
const TRANSLATION_RUN_ENV = 'I18N_TRANSLATION_RUN';

// eslint-disable-next-line no-process-env
export function isTranslationRun(root, env = process.env) {
    const flag = env[TRANSLATION_RUN_ENV];
    if (flag === 'true') {
        return true;
    }
    if (flag === 'false') {
        return false;
    }
    if (flag) {
        throw new Error(`${TRANSLATION_RUN_ENV} is ${JSON.stringify(flag)}; set it to true or false, or leave it unset to go by the branch name`);
    }
    return (currentBranch(root) ?? '').startsWith(TRANSLATION_BRANCH_PREFIX);
}
