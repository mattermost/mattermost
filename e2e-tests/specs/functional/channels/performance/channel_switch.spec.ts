// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {measurePerformance} from './utils';

/**
 * @objective Verify switching between two channels from the sidebar stays within the performance budget on average.
 */
test(
    'measures switching between two channels from LHS',
    {tag: ['@channels', '@channel', '@performance']},
    async ({pw}, testInfo) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Go to town square
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await expect(channelsPage.sidebarLeft.itemBySlug('off-topic')).toBeVisible();

        await measurePerformance(
            page,
            testInfo,
            'channelLoad',
            800,
            async () => {
                // # Switch channel to Off-topic
                await channelsPage.sidebarLeft.itemBySlug('off-topic').click();

                // * The user is now in Off-Topic and the channel has loaded
                await expect(channelsPage.centerView.header.title).toContainText('Off-Topic');
                await expect(channelsPage.appContent).toBeVisible();
                await expect(page).toHaveURL(/\/off-topic/);
            },
            async () => {
                // # Reset so the next run starts on the initial channel
                await channelsPage.goto(team.name, 'town-square');
                await expect(channelsPage.sidebarLeft.itemBySlug('off-topic')).toBeVisible();
            },
        );
    },
);
