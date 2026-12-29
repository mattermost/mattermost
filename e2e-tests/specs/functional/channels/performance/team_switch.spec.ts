// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {measurePerformance} from './utils';

/**
 * @objective Verify switching between two teams from the team sidebar stays within the performance budget on average.
 */
test(
    'measures switching between two teams from LHS',
    {tag: ['@channels', '@team', '@performance']},
    async ({pw}, testInfo) => {
        const {adminClient, team, user} = await pw.initSetup();
        const team2 = await adminClient.createTeam(await pw.random.team('team-b', 'Team B', 'O', true));
        await adminClient.addToTeam(team2.id, user.id);
        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Go to town square
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await expect(page.locator('#teamSidebarWrapper')).toBeVisible();
        await expect(page.locator(`#${team2.name}TeamButton`)).toBeVisible();

        await measurePerformance(
            page,
            testInfo,
            'teamLoad',
            1900,
            async () => {
                // # Switch to Team 2
                await page.locator('#teamSidebarWrapper').locator(`#${team2.name}TeamButton`).click();

                // * The user has switched teams and the team has loaded
                await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team2.display_name);
                await expect(page.locator('#app-content')).toBeVisible();
                await expect(page).toHaveURL(new RegExp(`/${team2.name}/`));
            },
            async () => {
                // # Reset so the next run starts on the initial team
                await channelsPage.goto(team.name, 'town-square');
                await expect(page.locator('#teamSidebarWrapper')).toBeVisible();
                await expect(page.locator(`#${team2.name}TeamButton`)).toBeVisible();
            },
        );
    },
);
