// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getAdminClient} from '@/server';
import {test} from '@/test_fixture';
import type {PlaywrightExtended} from '@/test_fixture';

/**
 * Registers an `afterEach` that deletes the teams it tracked, so specs that create teams on the shared admin
 * account do not inflate the team list of every later spec. Call it at file scope.
 *
 * - `initSetupTracked(pw)` runs `pw.initSetup()` and tracks the created team.
 * - `trackTeam(teamId)` tracks a team the spec created itself.
 */
export function trackCreatedTeams() {
    const createdTeamIds: string[] = [];

    test.afterEach(async () => {
        if (createdTeamIds.length === 0) {
            return;
        }
        const ids = createdTeamIds.splice(0);
        try {
            const {adminClient} = await getAdminClient({skipLog: true});
            await Promise.allSettled(ids.map((id) => adminClient.deleteTeam(id)));
        } catch {
            // Best-effort cleanup
        }
    });

    return {
        async initSetupTracked(pw: PlaywrightExtended) {
            const setup = await pw.initSetup();
            createdTeamIds.push(setup.team.id);
            return setup;
        },
        trackTeam(teamId: string) {
            createdTeamIds.push(teamId);
        },
    };
}
