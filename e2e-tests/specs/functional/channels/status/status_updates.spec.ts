// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

const statusLabels = {
    online: 'Online',
    away: 'Away',
    offline: 'Offline',
    dnd: 'Do not disturb',
} as const;

type Status = keyof typeof statusLabels;

/**
 * Verifies the account menu button describes the given status.
 */
async function verifyStatus(channelsPage: ChannelsPage, status: Status) {
    await expect(channelsPage.globalHeader.accountStatusDescription).toHaveText(`Status is "${statusLabels[status]}".`);
}

/**
 * @objective Verify status changes made from the account menu are reflected in real time.
 */
test(
    'Changes to the current user status made from the profile/status dropdown should be shown in real time',
    {tag: '@status'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The user's status starts as online
        await verifyStatus(channelsPage, 'online');

        // # Change status to away
        let menu = await channelsPage.openUserAccountMenu();
        await menu.away.click();

        // * The status is updated to away
        await verifyStatus(channelsPage, 'away');

        // # Change status to offline
        menu = await channelsPage.openUserAccountMenu();
        await menu.offline.click();

        // * The status is updated to offline
        await verifyStatus(channelsPage, 'offline');

        // # Change status back to online
        menu = await channelsPage.openUserAccountMenu();
        await menu.online.click();

        // * The status is updated to online
        await verifyStatus(channelsPage, 'online');
    },
);

/**
 * @objective Verify status changes made with slash commands are reflected in real time.
 */
test(
    'Changes to the current user status made using slash commands should be shown in real time',
    {tag: '@status'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The user's status starts as online
        await verifyStatus(channelsPage, 'online');

        // # Change status to away
        await channelsPage.postMessage('/away ');

        // * The server responds and the status is updated to away
        await expect(channelsPage.messageWithText('You are now away')).toBeVisible();
        await verifyStatus(channelsPage, 'away');

        // # Change status to offline
        await channelsPage.postMessage('/offline ');

        // * The server responds and the status is updated to offline
        await expect(channelsPage.messageWithText('You are now offline')).toBeVisible();
        await verifyStatus(channelsPage, 'offline');

        // # Change status to do not disturb
        await channelsPage.postMessage('/dnd ');

        // * The server responds and the status is updated to do not disturb
        await expect(
            channelsPage.messageWithText(
                'Do Not Disturb is enabled. You will not receive desktop or mobile push notifications until Do Not Disturb is turned off.',
            ),
        ).toBeVisible();
        await verifyStatus(channelsPage, 'dnd');

        // # Change status back to online
        await channelsPage.postMessage('/online ');

        // * The server responds and the status is updated to online
        await expect(channelsPage.messageWithText('You are now online')).toBeVisible();
        await verifyStatus(channelsPage, 'online');
    },
);
