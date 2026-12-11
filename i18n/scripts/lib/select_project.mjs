// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Imported first by every script, to choose the repository it works on before
// lib/catalogs.mjs reads that repository's i18n/config.json:
//
//   --project <path>  another project the pipeline translates, such as a
//                     checkout of the desktop app. The option is taken out of
//                     the arguments, so the script never sees it.
//   I18N_ROOT         the same, from the environment
//   <workdir>         a script given a run's work directory works on the
//                     project that run planned, so a translator can check its
//                     answers from anywhere
//
// With none of these, the current directory: the monorepo, run from its root.
import fs from 'fs';
import path from 'path';

/* eslint-disable no-process-env */

const args = process.argv;
for (let i = 2; i < args.length; i++) {
    let value = null;
    let count = 0;
    if (args[i] === '--project') {
        value = args[i + 1];
        count = 2;
    } else if (args[i].startsWith('--project=')) {
        value = args[i].slice('--project='.length);
        count = 1;
    }
    if (count) {
        if (!value) {
            console.error('--project needs the path of a repository with an i18n/config.json');
            process.exit(2);
        }
        process.env.I18N_ROOT = path.resolve(value);
        args.splice(i, count);
        break;
    }
}

// The run's work directory is the argument holding a plan, wherever the
// script's options put it: never an option's value, such as --suggest's file.
const workdir = args.slice(2).find((arg) => !arg.startsWith('-') && fs.existsSync(path.join(arg, 'plan.json')));
if (workdir && !process.env.I18N_ROOT) {
    try {
        const {root} = JSON.parse(fs.readFileSync(path.join(workdir, 'plan.json'), 'utf8'));
        if (typeof root === 'string') {
            process.env.I18N_ROOT = root;
        }
    } catch {
        // An unreadable plan: the project is the current directory.
    }
}
