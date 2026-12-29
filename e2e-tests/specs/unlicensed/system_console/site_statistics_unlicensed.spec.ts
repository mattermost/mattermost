// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {STATISTICS_URL, readCount} from '../../functional/system_console/reporting/statistics_helpers';

/**
 * @objective Verify Site Statistics on Team Edition shows the expected statistic cards with positive values
 */
test(
    'MM-T3804 Site Statistics displays expected content categories',
    {tag: ['@system_console', '@te_only']},
    async ({pw}) => {
        await pw.requireUnlicensedServer();
        const {adminUser} = await pw.initSetup();

        // # Visit the site statistics page
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const page = systemConsolePage.page;
        await page.goto(STATISTICS_URL);

        // * Verify the header has loaded
        await expect(systemConsolePage.header.title).toContainText('System Statistics');

        // * Verify each statistic is shown with the expected title and value; Total Posts is read from the
        // posts_by_team_day materialized view, which the server refreshes on a schedule, so a post created now is not
        // counted yet
        const stats: Array<[string, string, number]> = [
            ['totalActiveUsers', 'Total Activated Users', 1],
            ['totalTeams', 'Total Teams', 1],
            ['totalChannels', 'Total Channels', 1],
            ['totalPosts', 'Total Posts', 0],
            ['dailyActiveUsers', 'Daily Active Users', 1],
            ['monthlyActiveUsers', 'Monthly Active Users', 1],
        ];
        for (const [id, title, minimum] of stats) {
            await expect(page.getByTestId(`${id}Title`)).toContainText(title);
            await expect
                .poll(() => readCount(page, id), {message: `${title} should be at least ${minimum}`})
                .toBeGreaterThanOrEqual(minimum);
        }
    },
);
