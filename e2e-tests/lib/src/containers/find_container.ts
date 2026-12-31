// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {execFile} from 'node:child_process';
import {promisify} from 'node:util';

import {TESTCONTAINERS_LABEL_KEY, TESTCONTAINERS_LABEL_VALUE} from './constants';

const execFileAsync = promisify(execFile);

/** Finds a Testcontainers-labeled container, including stopped ones, whose image matches `imagePattern`. */
export async function findLabeledContainerId(imagePattern: RegExp): Promise<string | undefined> {
    try {
        const {stdout} = await execFileAsync('docker', [
            'ps',
            '-aq',
            '--filter',
            `label=${TESTCONTAINERS_LABEL_KEY}=${TESTCONTAINERS_LABEL_VALUE}`,
        ]);
        const ids = stdout
            .split('\n')
            .map((id) => id.trim())
            .filter(Boolean);

        for (const id of ids) {
            const {stdout: image} = await execFileAsync('docker', ['inspect', '-f', '{{.Config.Image}}', id]);
            if (imagePattern.test(image.trim())) {
                return id;
            }
        }
    } catch {
        // Best-effort: callers decide what a missing container means for them.
    }
    return undefined;
}
