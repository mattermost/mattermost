// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {execFile} from 'node:child_process';
import {promisify} from 'node:util';

import {test} from '@playwright/test';

import {POSTGRES_DB, POSTGRES_USER} from '../containers/constants';
import {findLabeledContainerId} from '../containers/find_container';

const execFileAsync = promisify(execFile);

/**
 * Refreshes the post statistics materialized views (posts_by_team_day and bot_posts_by_team_day).
 * The server only refreshes them on a schedule, so the System Statistics line charts and the
 * Total Posts count do not include posts created during a test until this runs.
 *
 * Needs the Testcontainers Postgres container; skips the test when there is none.
 */
export async function refreshPostStats(): Promise<void> {
    const postgresId = await findLabeledContainerId(/postgres/i);
    if (!postgresId) {
        test.skip(true, 'Skipping test - no Testcontainers Postgres container to refresh post statistics in');
        return;
    }

    await execFileAsync('docker', [
        'exec',
        postgresId,
        'psql',
        '-U',
        POSTGRES_USER,
        '-d',
        POSTGRES_DB,
        '-c',
        'REFRESH MATERIALIZED VIEW posts_by_team_day; REFRESH MATERIALIZED VIEW bot_posts_by_team_day;',
    ]);
}
