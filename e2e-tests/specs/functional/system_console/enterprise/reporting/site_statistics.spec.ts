// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4} from '@mattermost/client';

import {expect, test, testConfig} from '@mattermost/playwright-lib';

const STAT_TITLES: Array<[string, string]> = [
    ['totalTeamsTitle', 'Total Teams'],
    ['totalChannelsTitle', 'Total Channels'],
    ['totalPostsTitle', 'Total Posts'],
    ['totalSessionsTitle', 'Total Sessions'],
    ['totalCommandsTitle', 'Total Commands'],
    ['incomingWebhooksTitle', 'Incoming Webhooks'],
    ['outgoingWebhooksTitle', 'Outgoing Webhooks'],
    ['dailyActiveUsersTitle', 'Daily Active Users'],
    ['monthlyActiveUsersTitle', 'Monthly Active Users'],
    ['websocketConnsTitle', 'WebSocket Conns'],
    ['masterDbConnsTitle', 'Master DB Conns'],
    ['replicaDbConnsTitle', 'Replica DB Conns'],
];

const STAT_DATA_IDS = [
    'totalActiveUsers',
    'totalTeams',
    'totalChannels',
    'totalPosts',
    'totalSessions',
    'totalCommands',
    'incomingWebhooks',
    'outgoingWebhooks',
    'dailyActiveUsers',
    'monthlyActiveUsers',
    'websocketConns',
    'masterDbConns',
    'replicaDbConns',
];

/**
 * @objective Verify System Statistics shows all stat cards with the expected titles and non-negative values.
 */
test('MM-T904 Site Statistics displays expected content categories', {tag: '@system_console'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser} = await pw.initSetup();
    const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);

    // # Visit System Statistics
    await page.goto('/admin_console/reporting/system_analytics');

    // * Verify the header loaded
    await expect(systemConsolePage.header.title).toContainText('System Statistics');
    await expect(page.getByText('Loading')).toHaveCount(0);

    // * Verify the stat rows were generated; installed plugins can contribute more rows than the 4 built in ones
    await expect.poll(() => page.locator('.admin-console__content .row').count()).toBeGreaterThanOrEqual(4);

    // * Verify the card titles
    await expect(page.getByTestId('totalActiveUsersTitle')).toHaveText('Total Activated Users');
    for (const [testId, title] of STAT_TITLES) {
        await expect(page.getByTestId(testId)).toContainText(title);
    }

    // * Verify each stat is a non-negative number
    for (const testId of STAT_DATA_IDS) {
        const value = page.getByTestId(testId);
        await expect(value).toBeVisible();
        expect(parseFloat((await value.innerText()).replace(/,/g, ''))).toBeGreaterThanOrEqual(0);
    }
});

/**
 * @objective Verify the Total Posts, Posts From Bots and Active Users With Posts line graphs use the same dates.
 */
test('MM-T902 Reporting Site statistics line graphs show same date', {tag: '@system_console'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');

    // # Create a bot with a post-all token and post a bot message dated yesterday
    const bot = await adminClient.createBot({
        username: `bot${pw.random.id()}`.toLowerCase(),
        display_name: 'Stats Bot',
        description: 'Posts for site statistics',
    });
    await adminClient.updateUserRoles(bot.user_id, 'system_user system_post_all system_admin');
    const token = await adminClient.createUserAccessToken(bot.user_id, 'Create token');
    await adminClient.addToTeam(team.id, bot.user_id);
    await adminClient.addToChannel(bot.user_id, channel.id);

    const botClient = new Client4();
    botClient.setUrl(testConfig.baseURL);
    botClient.setToken(token.token ?? '');
    const yesterday = new Date();
    yesterday.setDate(yesterday.getDate() - 1);
    await botClient.createPost({
        channel_id: channel.id,
        message: 'this is bot message',
        create_at: yesterday.getTime(),
    } as Parameters<Client4['createPost']>[0]);

    // # Refresh the post statistics, which the server otherwise only refreshes on a schedule
    await pw.refreshPostStats();

    const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // # Open System Statistics and expand the details
    await systemConsolePage.sidebar.reporting.siteStatistics.click();
    await page.getByTestId('details-expander').click();

    // * Verify the three charts have the same date labels
    const labelsOf = (testId: string) => page.getByTestId(testId).getAttribute('data-labels');
    await expect(page.getByTestId('totalPostsLineChart')).toBeVisible();
    const totalPosts = await labelsOf('totalPostsLineChart');
    const botPosts = await labelsOf('totalPostsFromBotsLineChart');
    const activeUsers = await labelsOf('activeUsersWithPostsLineChart');
    expect(totalPosts).toBeTruthy();
    expect(totalPosts).toBe(botPosts);
    expect(totalPosts).toBe(activeUsers);
});

/**
 * @objective Verify System Statistics card titles are not truncated in French, apart from the long ones (Total Activated Users, Total Commands, Master DB Conns and Replica DB Conns), which may be.
 */
test('MM-T905 Site Statistics card labels in different languages', {tag: '@system_console'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser} = await pw.initSetup();
    const originalLocale = (await adminClient.getMe()).locale;

    try {
        // # Set the admin's language to French
        await adminClient.patchMe({locale: 'fr'});
        const {page} = await pw.testBrowser.login(adminUser);

        // # Visit System Statistics
        await page.goto('/admin_console/reporting/system_analytics');

        // * The French translations are applied before measuring, since the cards render in English first
        await expect(page.locator('html')).toHaveAttribute('lang', 'fr');
        await expect(page.getByTestId('totalTeamsTitle')).not.toHaveText('Total Teams');

        // These French titles are long enough to be cut at some widths ("Total des utilisateurs activés"). Whether they
        // are depends on the fonts and viewport of the machine, so they are not asserted either way.
        const mayTruncate = new Set([
            'totalActiveUsersTitle',
            'totalCommandsTitle',
            'masterDbConnsTitle',
            'replicaDbConnsTitle',
        ]);
        const titleIds = ['totalActiveUsersTitle', ...STAT_TITLES.map(([id]) => id)];

        // * Verify every other title fits on one line
        for (const id of titleIds.filter((titleId) => !mayTruncate.has(titleId))) {
            const title = page.getByTestId(id);
            await expect(title).toBeVisible();
            const isTruncated = await title.evaluate((el) => {
                const span = el.childNodes[0] as HTMLElement;
                return span.scrollWidth > span.clientWidth;
            });
            expect(isTruncated, `${id} truncation`).toBe(false);
        }
    } finally {
        await adminClient.patchMe({locale: originalLocale});
    }
});
