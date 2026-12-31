// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {logTestcontainers} from '../containers/log';

import {getAdminClient} from './init';

import {testConfig} from '@/test_config';

// A server without a license refuses to create users once 250 are active (maxUsersHardLimit in
// server/channels/app/limits.go; deactivated users do not count). Every initSetup() adds a user, so the unlicensed
// project deactivates the users earlier tests left behind before it gets close.
const SWEEP_AT = 150;
const WARN_AT = 200;
const PAGE_SIZE = 200;

/**
 * Deactivates the active users of an unlicensed server, the harness admin excepted, once there are too many, and warns
 * when that still leaves it close to the limit. A no-op on a licensed server. Never fails a test: it is housekeeping.
 */
export async function keepActiveUsersBelowLimit(): Promise<void> {
    if (!testConfig.unlicensedMode) {
        return;
    }

    try {
        const {adminClient} = await getAdminClient({skipLog: true});
        const {data: limits} = await adminClient.getServerLimits();
        if (limits.activeUserCount < SWEEP_AT) {
            return;
        }

        // Deactivating a user removes it from the active list, so the first page is the next batch. Users the server
        // will not deactivate (managed by LDAP, for one) stay on it: skip them and stop when a pass removes nobody.
        const kept = new Set<string>([]);
        let deactivated = 0;
        for (;;) {
            const users = await adminClient.getProfiles(0, PAGE_SIZE, {active: true});
            const candidates = users.filter((user) => user.username !== testConfig.adminUsername && !kept.has(user.id));
            if (candidates.length === 0) {
                break;
            }
            const results = await Promise.allSettled(
                candidates.map((user) => adminClient.updateUserActive(user.id, false)),
            );
            results.forEach((result, index) => {
                if (result.status === 'fulfilled') {
                    deactivated++;
                } else {
                    kept.add(candidates[index].id);
                }
            });
        }

        const remaining = limits.activeUserCount - deactivated;
        logTestcontainers(`unlicensed server had ${limits.activeUserCount} active users; deactivated ${deactivated}.`);
        if (remaining >= WARN_AT) {
            // eslint-disable-next-line no-console
            console.warn(
                `[user limit] ${remaining} active users remain on an unlicensed server that stops creating users at ` +
                    `${limits.maxUsersHardLimit ?? 250}: the sweep could not deactivate them.`,
            );
        }
    } catch (error) {
        // eslint-disable-next-line no-console
        console.warn(`[user limit] could not sweep the active users: ${String(error)}`);
    }
}
