// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Write an agent's corrections to the descriptions a branch made untrue into
// en.json, after find_stale_descriptions.mjs.
//
//   node i18n/scripts/fix_stale_descriptions.mjs <workdir>
//
// Run from the repository root. Reads <workdir>/review.json and
// <workdir>/redescribed.json, each key mapped to its corrected description and
// to what the branch made untrue in the old one:
//
//   {"webapp": {"<key>": {"description": "...", "reason": "..."}}, "server": {...}}
//
// An empty description empties it, for a key the agent cannot describe with
// confidence: the next translation run describes it again. A key the branch
// adds cannot be emptied, since check_changes.mjs fails a key added with no
// description.
//
// Only descriptions change; never the English, a key, or another catalog. An
// answer for a key not under review, one that restates the English, or one for
// a key whose English or description changed since the listing is refused and
// the rest are written. A webapp key described in its message descriptor is
// not written either, since the next extract would overwrite it: the answer is
// reported against the source file, for someone to make there.
//
// Writes <workdir>/redescribed-report.json:
//
//   {"written": {"<surface>": {"<key>": {english, before, after, reason}}},
//    "inSource": {"<surface>": {"<key>": {english, before, after, reason, source}}},
//    "refused": ["<surface>:<key>: <why>"]}
import './lib/select_project.mjs';

import fs from 'fs';
import path from 'path';

import {bySurface, PROJECT, SOURCE, SURFACES} from './lib/catalogs.mjs';
import {paths, readJSON, writeJSON} from './lib/workdir.mjs';

const [workdir, ...extra] = process.argv.slice(2);
if (!workdir || extra.length) {
    console.error('usage: node i18n/scripts/fix_stale_descriptions.mjs <workdir>');
    process.exit(2);
}

const p = paths(workdir);
let review;
let answers;
try {
    review = readJSON(p.review);
    answers = readJSON(p.redescribed);
} catch (e) {
    console.error(`cannot read the review or its answers in ${workdir}: ${e.message}`);
    process.exit(2);
}

const report = {written: bySurface(), inSource: bySurface(), refused: []};
for (const k of Object.keys(answers)) {
    if (!SURFACES[k]) {
        report.refused.push(`unknown top-level field "${k}"; expected ${Object.keys(SURFACES).join(', ')}`);
    }
}

const english = (entry, list) => (list ? entry.translation : entry.defaultMessage);
const text = (value) => (typeof value === 'string' ? value : JSON.stringify(value));
for (const [surface, {dir, list}] of Object.entries(SURFACES)) {
    const wanted = answers[surface] || {};
    if (!Object.keys(wanted).length) {
        continue;
    }
    const listed = review[surface]?.keys || {};
    const file = path.join(PROJECT.root, dir, SOURCE);
    const en = JSON.parse(fs.readFileSync(file, 'utf8'));
    const entries = list ? new Map(en.map((e) => [e.id, e])) : new Map(Object.entries(en));
    let n = 0;
    for (const [k, answer] of Object.entries(wanted)) {
        const refuse = (why) => report.refused.push(`${surface}:${k}: ${why}`);
        const item = listed[k];
        const entry = entries.get(k);
        const description = typeof answer?.description === 'string' ? answer.description.trim() : null;
        const reason = typeof answer?.reason === 'string' ? answer.reason.trim() : '';
        if (!item) {
            refuse('not under review');
        } else if (!entry || typeof entry !== 'object') {
            refuse(`not in ${dir}/${SOURCE}`);
        } else if (text(english(entry, list)) !== text(item.english) || (entry.description || '') !== item.description) {
            refuse('changed since the review was listed');
        } else if (description === null || !reason) {
            refuse('expected {"description": "...", "reason": "..."}');
        } else if (description === item.description) {
            refuse('unchanged');
        } else if (!description && item.change === 'added') {
            refuse('the branch adds this key, so it needs a description, not an empty one');
        } else if (description && description === text(item.english).trim()) {
            refuse('restates the English; say where it appears and what its variables are');
        } else {
            const change = {english: item.english, before: item.description, after: description, reason};
            if (item.source) {
                report.inSource[surface][k] = {...change, source: item.source};
            } else {
                entry.description = description;
                report.written[surface][k] = change;
                n++;
            }
        }
    }
    if (n) {
        fs.writeFileSync(file, JSON.stringify(en, null, 2) + '\n');
        console.log(`${dir}/${SOURCE}: ${n} description(s)`);
    }
}

writeJSON(p.redescribedReport, report);
for (const line of report.refused) {
    console.error(`refused ${line}`);
}
for (const [surface, ks] of Object.entries(report.inSource)) {
    for (const [k, {source}] of Object.entries(ks)) {
        console.error(`${surface}:${k}: described in ${source}; correct it there`);
    }
}
