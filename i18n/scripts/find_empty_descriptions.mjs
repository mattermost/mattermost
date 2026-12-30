// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// The first step of every translation run: list the keys in either en.json
// whose description is empty, for an agent to describe before planning.
//
//   node i18n/scripts/find_empty_descriptions.mjs <workdir> [--suggest <file>]
//
// Run from the repository root. Always writes <workdir>/undescribed.json, empty
// when there is nothing to describe:
//
//   {"webapp": {"<key>": {"english": "...", "suggested": {...}}}, "server": {...}}
//
// suggested is offered for a key whose English is identical to a key en.json
// had at a baseline and no longer has: probably a rename. A single word, such as
// "Cancel", is too common to say so, and gets no suggestion. Reusing that
// description lets plan_translations.mjs carry the translation over with no
// translator involved, so use it unless the string has moved somewhere it no
// longer fits.
//
// --suggest offers descriptions written elsewhere, such as by an earlier
// attempt, {"<surface>": {"<key>": {"english": "...", "description": "..."}}},
// for a key with none whose English is still what the description was written
// for. It is a suggestion like any other: check it against the code.
//
// It removes a <workdir>/descriptions.json left from an earlier listing.
//
// The answers go in <workdir>/descriptions.json, for fill_empty_descriptions.mjs.
import './lib/select_project.mjs';

import fs from 'fs';
import {parseArgs} from 'util';

import {bySurface, PROJECT, readBaseline, readSource, stableText, SURFACES} from './lib/catalogs.mjs';
import {commitTree, workingTree} from './lib/repo.mjs';
import {paths, writeJSON} from './lib/workdir.mjs';

const usage = 'usage: node i18n/scripts/find_empty_descriptions.mjs <workdir> [--suggest <file>]';
let options;
try {
    options = parseArgs({allowPositionals: true, options: {suggest: {type: 'string'}}});
} catch (e) {
    console.error(`${e.message}\n${usage}`);
    process.exit(2);
}
const [workdir, ...extra] = options.positionals;
if (!workdir || extra.length) {
    console.error(usage);
    process.exit(2);
}
let offered = {};
if (options.values.suggest) {
    try {
        offered = JSON.parse(fs.readFileSync(options.values.suggest, 'utf8'));
    } catch (e) {
        console.error(`cannot read ${options.values.suggest}: ${e.message}`);
        process.exit(2);
    }
}

const p = paths(workdir);
const file = p.undescribed;
const root = PROJECT.root;
const tree = workingTree(root);
const baseline = readBaseline(tree);
const out = bySurface();
let total = 0;
for (const surface of Object.keys(SURFACES)) {
    const en = readSource(tree, surface);
    const empty = [...en].filter(([, {description}]) => !description.trim());
    if (!empty.length) {
        continue;
    }

    // The descriptions of keys en.json has dropped since a baseline, by
    // their English, where the English names a single description.
    const dropped = new Map();
    for (const rev of new Set(Object.values(baseline[surface]))) {
        for (const [k, {english, description}] of readSource(commitTree(root, rev), surface)) {
            if (!en.has(k) && description.trim()) {
                const id = stableText(english);
                dropped.set(id, [...(dropped.get(id) || []), {description, from: k}]);
            }
        }
    }

    for (const [k, {english}] of empty) {
        const id = stableText(english);
        const candidates = id.trim().split(/\s+/).length > 1 ? dropped.get(id) || [] : [];
        const descriptions = new Set(candidates.map((c) => c.description));
        const earlier = offered[surface]?.[k];
        if (descriptions.size === 1) {
            out[surface][k] = {english, suggested: candidates[0]};
        } else if (earlier?.description?.trim() && stableText(earlier.english) === id) {
            out[surface][k] = {english, suggested: {description: earlier.description.trim(), from: k}};
        } else {
            out[surface][k] = {english};
        }
        total++;
    }
}
writeJSON(file, out);

// Answers to an earlier listing; this one is what the describer answers now.
fs.rmSync(p.descriptions, {force: true});
console.log(`${total} key(s) with no description: ${file}`);
