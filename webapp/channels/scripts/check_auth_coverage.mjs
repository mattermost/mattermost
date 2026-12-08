// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Fails when the authentication UI is under-tested. Reads a merged Istanbul
// coverage file and checks each authentication folder's statement coverage.
//
// Jest's own coverageThreshold can't do this: channels tests run in shards, and
// each shard would fail for the folders whose tests ran in another one.
//
// Usage: node scripts/check_auth_coverage.mjs <coverage.json> [min]

import fs from 'node:fs';
import path from 'node:path';

// Folders that don't exist yet are skipped, so a folder can be listed before
// the code lands.
const AUTH_DIRS = [
    'src/components/admin_console/authentication_policies',
    'src/components/admin_console/session_policies',
    'src/components/admin_console/sign_in_log',
    'src/components/admin_console/emergency_access',
    'src/components/login/second_step',
];

const [, , coverageFile, minArg = '90'] = process.argv;
if (!coverageFile) {
    console.error('usage: check_auth_coverage.mjs <coverage.json> [min]');
    process.exit(2);
}
const min = Number(minArg);
const root = process.cwd();
const coverage = JSON.parse(fs.readFileSync(coverageFile, 'utf8'));

const totals = new Map();
for (const [file, data] of Object.entries(coverage)) {
    const rel = path.relative(root, data.path || file);
    const dir = AUTH_DIRS.find((d) => rel.startsWith(d + '/'));
    if (!dir || (/\.test\.[jt]sx?$/).test(rel)) {
        continue;
    }
    const counts = Object.values(data.s || {});
    const t = totals.get(dir) || {covered: 0, total: 0};
    t.total += counts.length;
    t.covered += counts.filter((n) => n > 0).length;
    totals.set(dir, t);
}

let failed = false;
for (const dir of AUTH_DIRS) {
    if (!fs.existsSync(path.join(root, dir))) {
        continue;
    }
    const t = totals.get(dir);
    if (!t) {
        console.log(`FAIL ${dir}: no coverage data`);
        failed = true;
        continue;
    }
    const pct = t.total ? (100 * t.covered) / t.total : 100;
    const ok = pct >= min;
    failed = failed || !ok;
    console.log(`${ok ? 'ok  ' : 'FAIL'} ${pct.toFixed(1)}% (${t.covered}/${t.total}, min ${min}%) ${dir}`);
}
process.exit(failed ? 1 : 0);
