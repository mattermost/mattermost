// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// List the en.json descriptions a branch may have made untrue, for an agent to
// check against the branch's diff, before fix_stale_descriptions.mjs writes
// its corrections. CI runs it on every pull request that changes either
// en.json (.github/workflows/i18n-descriptions.yml).
//
//   node i18n/scripts/find_stale_descriptions.mjs <workdir> [--upstream <ref> | --base <rev>]
//
// Run from the repository root, with enough history to find the base, by
// default where HEAD leaves --upstream. The working tree is compared with the
// base. Writes <workdir>/review.json:
//
//   {"base": "<commit>", "webapp": {"keys": {...}, "removed": {...}, "omitted": 0}, "server": {...}}
//
// keys holds every key en.json now has in a feature the branch changed, the
// keys that share their first two name segments, since a change to a screen
// can make untrue the description of a string on it the branch never touched.
// Each is {english, description}, with change ("added", "english",
// "description" or "english+description") and before for a key the branch
// changed, and source, the file whose message descriptor holds the
// description, for a webapp key described in source, where a description in
// en.json is overwritten at the next extract. removed holds the keys the branch
// removed, often renamed. omitted counts the keys left out of a feature too big
// to list; a changed key is never left out.
//
// Also writes <workdir>/code.diff, the branch's diff outside the catalogs.
//
// The answers go in <workdir>/redescribed.json, for fix_stale_descriptions.mjs.
import './lib/select_project.mjs';

import {execFileSync} from 'child_process';
import fs from 'fs';
import path from 'path';
import {parseArgs} from 'util';

import {PROJECT, readSource, same, SURFACES} from './lib/catalogs.mjs';
import {commitTree, mergeBase, revParse, workingTree} from './lib/repo.mjs';
import {paths, writeJSON} from './lib/workdir.mjs';

// About what one model request can read alongside the diff.
const MAX_KEYS = 1500;

const usage = 'usage: node i18n/scripts/find_stale_descriptions.mjs <workdir> [--upstream <ref> | --base <rev>]';
let options;
try {
    options = parseArgs({allowPositionals: true, options: {upstream: {type: 'string', default: PROJECT.upstream}, base: {type: 'string'}}});
} catch (e) {
    console.error(`${e.message}\n${usage}`);
    process.exit(2);
}
const [workdir, ...extra] = options.positionals;
if (!workdir || extra.length) {
    console.error(usage);
    process.exit(2);
}

const root = PROJECT.root;
const base = options.values.base ? revParse(root, options.values.base) : mergeBase(root, 'HEAD', options.values.upstream);
if (!base) {
    console.error(options.values.base ?
        `cannot resolve --base ${options.values.base}` :
        `cannot find where HEAD leaves ${options.values.upstream}; fetch it, with history (fetch-depth: 0)`);
    process.exit(2);
}

const featureOf = (k) => k.split('.').slice(0, 2).join('.');
const changeOf = (before, after) => {
    if (!before) {
        return 'added';
    }
    const english = !same(before.english, after.english);
    const description = before.description !== after.description;
    if (english && description) {
        return 'english+description';
    }
    if (english) {
        return 'english';
    }
    return description ? 'description' : null;
};

const head = workingTree(root);
const then = commitTree(root, base);
const review = {base};
let total = 0;
for (const surface of Object.keys(SURFACES)) {
    const before = readSource(then, surface);
    const after = readSource(head, surface);
    const keys = {};
    const removed = {};
    const changed = new Map();
    for (const [k, entry] of after) {
        const change = changeOf(before.get(k), entry);
        if (change) {
            changed.set(featureOf(k), (changed.get(featureOf(k)) || 0) + 1);
            keys[k] = {...entry, change, ...(before.has(k) && {before: before.get(k)})};
        }
    }
    for (const [k, entry] of before) {
        if (!after.has(k)) {
            removed[k] = entry;
            changed.set(featureOf(k), (changed.get(featureOf(k)) || 0) + 1);
        }
    }

    // The features with the most changes first, each whole or not at all.
    const members = new Map();
    for (const k of after.keys()) {
        if (changed.has(featureOf(k)) && !keys[k]) {
            members.set(featureOf(k), [...(members.get(featureOf(k)) || []), k]);
        }
    }
    let budget = Math.max(0, MAX_KEYS - total - Object.keys(keys).length);
    let omitted = 0;
    for (const [feature] of [...changed].sort(([a, x], [b, y]) => y - x || a.localeCompare(b))) {
        const ks = members.get(feature) || [];
        if (ks.length > budget) {
            omitted += ks.length;
            continue;
        }
        budget -= ks.length;
        for (const k of ks) {
            keys[k] = after.get(k);
        }
    }

    if (SURFACES[surface].format === 'icu' && PROJECT.core) {
        for (const [k, file] of describedInSource(Object.keys(keys))) {
            keys[k].source = file;
        }
    }
    const sorted = Object.fromEntries(Object.keys(keys).sort().map((k) => [k, keys[k]]));
    review[surface] = {keys: sorted, removed, omitted};
    total += Object.keys(keys).length;
    console.log(`${surface}: ${changed.size} feature(s) changed, ${Object.keys(keys).length} key(s) to review${omitted ? `, ${omitted} omitted` : ''}`);
}

const p = paths(workdir);
writeJSON(p.review, review);
const catalogs = Object.values(SURFACES).map(({dir}) => `:(exclude)${dir}/*.json`);
fs.writeFileSync(p.codeDiff, execFileSync('git', ['diff', base, '--', '.', ...catalogs], {cwd: root, encoding: 'utf8', maxBuffer: 1 << 30}));
fs.rmSync(p.redescribed, {force: true});
console.log(`${total} key(s): ${p.review}`);

/**
 * The webapp keys whose message descriptor in source has a description, each
 * to its file. That description wins at the next extract, so one written in
 * en.json alone would be lost. Reads the descriptors the way i18n-extract does.
 */
function describedInSource(keys) {
    const webapp = path.join(root, 'webapp');
    if (!keys.length || !fs.existsSync(path.join(webapp, 'channels/package.json'))) {
        return new Map();
    }
    const formatjs = path.join(webapp, 'node_modules/.bin/formatjs');
    if (!fs.existsSync(formatjs)) {
        console.error(`${formatjs} is missing; run npm ci in webapp`);
        process.exit(2);
    }
    const patterns = path.join(workdir, 'keys.txt');
    fs.mkdirSync(workdir, {recursive: true});
    fs.writeFileSync(patterns, keys.join('\n') + '\n');
    let files;
    try {
        files = execFileSync('git', ['grep', '-l', '-F', '-f', patterns, '--',
            'webapp/channels/src', 'webapp/platform/shared/src', 'webapp/platform/components/src',
            ':(exclude,glob)**/*.test.*', ':(exclude,glob)**/*.d.ts', ':(exclude,glob)**/*.json'],
        {cwd: root, encoding: 'utf8', maxBuffer: 1 << 30}).split('\n').filter(Boolean);
    } catch (e) {
        if (e.status === 1) {
            return new Map();
        }
        throw e;
    } finally {
        fs.rmSync(patterns, {force: true});
    }
    const wanted = new Set(keys);
    const found = new Map();
    for (let i = 0; i < files.length; i += 200) {
        const out = execFileSync(formatjs, ['extract', ...files.slice(i, i + 200), '--additional-function-names', 'localizeMessage', '--preserve-whitespace', '--extract-source-location'],
            {cwd: root, encoding: 'utf8', maxBuffer: 1 << 30});
        for (const [k, m] of Object.entries(JSON.parse(out || '{}'))) {
            if (wanted.has(k) && m.description) {
                found.set(k, m.file);
            }
        }
    }
    return found;
}
