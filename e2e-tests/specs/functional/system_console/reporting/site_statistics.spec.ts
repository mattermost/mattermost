// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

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
        const {siteStatistics} = systemConsolePage;
        await siteStatistics.goto();
        await expect(siteStatistics.stat('totalActiveUsers')).toHaveText(/\d/);
        await expect(siteStatistics.stat('dailyActiveUsers')).toHaveText(/\d/);
        await expect(siteStatistics.stat('monthlyActiveUsers')).toHaveText(/\d/);

        // # Read the initial counts
        const total = await siteStatistics.readCount('totalActiveUsers');
        const daily = await siteStatistics.readCount('dailyActiveUsers');
        const monthly = await siteStatistics.readCount('monthlyActiveUsers');

        // # Deactivate the user and reload the page
        await adminClient.updateUserActive(user.id, false);
        await systemConsolePage.reload();

        // * Verify each count decreased by one
        await expect.poll(() => siteStatistics.readCount('totalActiveUsers')).toBe(total - 1);
        await expect.poll(() => siteStatistics.readCount('dailyActiveUsers')).toBe(daily - 1);
        await expect.poll(() => siteStatistics.readCount('monthlyActiveUsers')).toBe(monthly - 1);
    },
);
