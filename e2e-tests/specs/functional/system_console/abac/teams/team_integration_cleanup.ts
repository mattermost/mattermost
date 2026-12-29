// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {test} from '@mattermost/playwright-lib';

/**
 * Registers an `afterEach` that cleans up the policies, teams, and users a test
 * created, even on failure. initSetup's team/users are owned by the framework and
 * left alone. Call at describe scope; tests set `client` and push created ids.
 */
export function registerTeamIntegrationCleanup() {
    const cleanup = {
        client: undefined as Client4 | undefined,
        policyIds: [] as string[],
        teamIds: [] as string[],
        userIds: [] as string[],
    };

    test.afterEach(async () => {
        const client = cleanup.client;
        cleanup.client = undefined;
        const policyIds = cleanup.policyIds.splice(0);
        const teamIds = cleanup.teamIds.splice(0);
        const userIds = cleanup.userIds.splice(0);
        if (!client) {
            return;
        }
        for (const id of policyIds) {
            await client.deleteAccessControlPolicy(id).catch(() => {});
        }
        for (const id of teamIds) {
            await client.deleteTeam(id).catch(() => {});
        }
        for (const id of userIds) {
            await client.updateUserActive(id, false).catch(() => {});
        }
    });

    return cleanup;
}
