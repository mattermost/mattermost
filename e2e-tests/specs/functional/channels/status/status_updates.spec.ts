// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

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
async function verifyStatus(page: Page, status: Status) {
    await expect(page.locator('#userAccountMenuButtonDescribedBy')).toHaveText(`Status is "${statusLabels[status]}".`);
}

/**
 * @objective Verify status changes made from the account menu are reflected in real time.
 */
test(
    'Changes to the current user status made from the profile/status dropdown should be shown in real time',
    {tag: '@status'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The user's status starts as online
        await verifyStatus(page, 'online');

        // # Change status to away
        let menu = await channelsPage.openUserAccountMenu();
        await menu.away.click();

        // * The status is updated to away
        await verifyStatus(page, 'away');

        // # Change status to offline
        menu = await channelsPage.openUserAccountMenu();
        await menu.offline.click();

        // * The status is updated to offline
        await verifyStatus(page, 'offline');

        // # Change status back to online
        menu = await channelsPage.openUserAccountMenu();
        await menu.online.click();

        // * The status is updated to online
        await verifyStatus(page, 'online');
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
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The user's status starts as online
        await verifyStatus(page, 'online');

        // # Change status to away
        await channelsPage.postMessage('/away ');

        // * The server responds and the status is updated to away
        await expect(page.getByText('You are now away', {exact: true})).toBeVisible();
        await verifyStatus(page, 'away');

        // # Change status to offline
        await channelsPage.postMessage('/offline ');

        // * The server responds and the status is updated to offline
        await expect(page.getByText('You are now offline', {exact: true})).toBeVisible();
        await verifyStatus(page, 'offline');

        // # Change status to do not disturb
        await channelsPage.postMessage('/dnd ');

        // * The server responds and the status is updated to do not disturb
        await expect(
            page.getByText(
                'Do Not Disturb is enabled. You will not receive desktop or mobile push notifications until Do Not Disturb is turned off.',
                {exact: true},
            ),
        ).toBeVisible();
        await verifyStatus(page, 'dnd');

        // # Change status back to online
        await channelsPage.postMessage('/online ');

        // * The server responds and the status is updated to online
        await expect(page.getByText('You are now online', {exact: true})).toBeVisible();
        await verifyStatus(page, 'online');
    },
);
