// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @jest-environment node
 */

const {spawnSync} = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const SCRIPT = path.join(__dirname, 'check_auth_coverage.mjs');
const DIR = 'src/components/admin_console/sign_in_log';

function run(files, {dirs = [DIR], min} = {}) {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'auth-cov-'));
    for (const d of dirs) {
        fs.mkdirSync(path.join(root, d), {recursive: true});
    }
    const coverage = Object.fromEntries(Object.entries(files).map(([rel, s]) => {
        const abs = path.join(root, rel);
        return [abs, {path: abs, s}];
    }));
    const coverageFile = path.join(root, 'coverage.json');
    fs.writeFileSync(coverageFile, JSON.stringify(coverage));
    const args = [SCRIPT, coverageFile];
    if (min !== undefined) {
        args.push(String(min));
    }
    const result = spawnSync(process.execPath, args, {cwd: root, encoding: 'utf8'});
    fs.rmSync(root, {recursive: true, force: true});
    return {status: result.status, out: result.stdout + result.stderr};
}

describe('check_auth_coverage', () => {
    test('passes when a folder meets the minimum', () => {
        const {status, out} = run({[`${DIR}/index.tsx`]: {0: 1, 1: 1, 2: 1, 3: 1, 4: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 0}});
        expect(status).toBe(0);
        expect(out).toContain('ok   90.0%');
    });

    test('fails when a folder falls short', () => {
        const {status, out} = run({[`${DIR}/index.tsx`]: {0: 1, 1: 0}});
        expect(status).toBe(1);
        expect(out).toContain(`FAIL 50.0% (1/2, min 90%) ${DIR}`);
    });

    test('honours a custom minimum and ignores tests and other folders', () => {
        const {status} = run({
            [`${DIR}/index.tsx`]: {0: 1, 1: 0},
            [`${DIR}/index.test.tsx`]: {0: 0, 1: 0, 2: 0},
            'src/components/other/x.tsx': {0: 0},
        }, {min: 50});
        expect(status).toBe(0);
    });

    test('fails an existing folder with no coverage data', () => {
        const {status, out} = run({});
        expect(status).toBe(1);
        expect(out).toContain(`FAIL ${DIR}: no coverage data`);
    });

    test('skips folders that do not exist yet', () => {
        const {status, out} = run({}, {dirs: []});
        expect(status).toBe(0);
        expect(out).toBe('');
    });

    test('requires a coverage file', () => {
        const result = spawnSync(process.execPath, [SCRIPT], {encoding: 'utf8'});
        expect(result.status).toBe(2);
    });
});
