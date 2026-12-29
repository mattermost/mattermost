// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {STATISTICS_URL, readCount} from './statistics_helpers';

/**
 * @objective Verify deactivating an active user decrements the Total, Daily and Monthly Active Users counts
 */
test(
    'MM-T903 Site Statistics > Deactivating a user decrements the Daily and Monthly Active Users counts',
    {tag: ['@system_console']},
    async ({pw}) => {
        const {adminClient, adminUser, user, team} = await pw.initSetup();

        // # Post a message as the test user to make them a daily/monthly active user
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('New Daily Message');

        // # Open the System Statistics page as an admin
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const page = systemConsolePage.page;
        await page.goto(STATISTICS_URL);
        await expect(page.getByTestId('totalActiveUsers')).toHaveText(/\d/);
        await expect(page.getByTestId('dailyActiveUsers')).toHaveText(/\d/);
        await expect(page.getByTestId('monthlyActiveUsers')).toHaveText(/\d/);

        // # Read the initial counts
        const total = await readCount(page, 'totalActiveUsers');
        const daily = await readCount(page, 'dailyActiveUsers');
        const monthly = await readCount(page, 'monthlyActiveUsers');

        // # Deactivate the user and reload the page
        await adminClient.updateUserActive(user.id, false);
        await page.reload();

        // * Verify each count decreased by one
        await expect.poll(() => readCount(page, 'totalActiveUsers')).toBe(total - 1);
        await expect.poll(() => readCount(page, 'dailyActiveUsers')).toBe(daily - 1);
        await expect.poll(() => readCount(page, 'monthlyActiveUsers')).toBe(monthly - 1);
    },
);
