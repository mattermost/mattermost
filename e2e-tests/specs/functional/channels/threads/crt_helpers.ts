// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a team with a test user and a public channel the user belongs to, plus the requested number of other users
 * who are members of the team and the channel. Collapsed Reply Threads are always on in the default test config.
 */
export async function setupCrt(pw: PlaywrightExtended, {otherUsers = 1, prefix = 'other'} = {}) {
    const {adminClient, userClient, adminUser, team, user} = await pw.initSetup();

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'crt-channel', displayName: 'CRT Channel', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const others = [];
    for (let i = 0; i < otherUsers; i++) {
        const other = await pw.createNewUserProfile(adminClient, {prefix});
        await adminClient.addToTeam(team.id, other.id);
        await adminClient.addToChannel(other.id, channel.id);
        others.push(other);
    }

    return {adminClient, userClient, adminUser, team, user, channel, others};
}

/**
 * Locates the thread items of the global threads list.
 */
export function threadItems(page: Page) {
    return page.locator('#threads-list').getByRole('link', {name: /^Thread by/});
}
