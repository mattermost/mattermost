// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Team Statistics shows the expected cards, charts and tables, with positive values
 * for a team that has users, channels and posts
 */
test(
    'MM-T906 Team Statistics displays expected content categories',
    {tag: ['@system_console', '@team_statistics']},
    async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();

        // # Create a team with a private channel and a post
        const team = await adminClient.createTeam(await pw.random.team('mmt906-team', 'mmt906-team'));
        await adminClient.addToTeam(team.id, adminUser.id);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'mmt906-ch', displayName: 'mmt906-ch', type: 'P', unique: true}),
        );
        await adminClient.createPost({channel_id: channel.id, message: 'Team statistics post'});

        // # Visit the team statistics page and select the team
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.page.goto('/admin_console/reporting/team_statistics');
        const stats = systemConsolePage.teamStatistics;
        await stats.toBeVisible();
        await stats.selectTeamById(team.id);

        // * Verify the header names the selected team
        await stats.toHaveTeamHeader(team.display_name);

        // * Verify the cards have the expected titles and positive values; Total Posts is read from the posts_by_team_day
        // materialized view, which the server refreshes on a schedule, so a post created now is not counted yet
        const cards: Array<[typeof stats.totalActivatedUsers, string, number]> = [
            [stats.totalActivatedUsers, 'Total Activated Users', 1],
            [stats.publicChannels, 'Public Channels', 1],
            [stats.privateChannels, 'Private Channels', 1],
            [stats.totalPosts, 'Total Posts', 0],
        ];
        for (const [card, title, minimum] of cards) {
            await expect(card.title).toContainText(title);
            await expect
                .poll(async () => Number.parseFloat((await card.getValue()).replace(/,/g, '')), {
                    message: `${title} should be at least ${minimum}`,
                })
                .toBeGreaterThanOrEqual(minimum);
        }

        // * Verify the chart and table sections have the expected titles
        await expect(stats.totalPostsChart.title).toContainText('Total Posts');
        await expect(stats.activeUsersWithPostsChart.title).toContainText('Active Users With Posts');
        await expect(stats.recentActiveUsers.title).toContainText('Recent Active Users');
        await expect(stats.newlyCreatedUsers.title).toContainText('Newly Created Users');

        // * Verify the tables are not empty
        await expect(stats.recentActiveUsers.table.locator('tbody tr').first()).toBeVisible();
        await expect(stats.newlyCreatedUsers.table.locator('tbody tr').first()).toBeVisible();
    },
);

/**
 * @objective Verify the Team Statistics team filter lists teams in alphabetical order regardless of who created them
 */
test(
    'MM-T907 Team Statistics lists teams in alphabetical order',
    {tag: ['@system_console', '@team_statistics']},
    async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();

        // # Create a few teams whose creation order differs from their alphabetical order
        for (const name of ['zeta', 'alpha', 'mike']) {
            await adminClient.createTeam(await pw.random.team(name, name));
        }

        // # Open Reporting > Team Statistics from the sidebar
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();
        await systemConsolePage.sidebar.reporting.teamStatistics.click();
        await systemConsolePage.teamStatistics.toBeVisible();

        // * Verify the team options are in alphabetical order
        const filter = systemConsolePage.teamStatistics.teamFilterDropdown;
        await expect(filter).toBeEnabled();
        const options = await filter.locator('option').allTextContents();
        const sorted = [...options].sort((a, b) => a.localeCompare(b, undefined, {sensitivity: 'base'}));
        expect(options.length).toBeGreaterThan(1);
        expect(options).toEqual(sorted);
    },
);
