// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

async function setupTwoTeams(pw: PlaywrightExtended) {
    const {adminClient, team: team1, user: user1} = await pw.initSetup();
    const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;

    const user2 = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    const team2 = await pw.createNewTeam(adminClient, {
        name: 'team-b',
        displayName: 'Team B',
        type: 'O',
        unique: true,
    });
    await adminClient.addToTeam(team1.id, user2.id);
    await adminClient.addToTeam(team2.id, user1.id);
    await adminClient.addToTeam(team2.id, user2.id);
    const {client: user2Client} = await pw.makeClient(user2);

    return {adminClient, siteName, team1, team2, user1, user2, user2Client};
}

/**
 * @objective Verify a mention in another team updates the browser tab title, the other team's badge and the favicon.
 */
test(
    'MM-T560_1 Browser tab and team sidebar unreads and mentions - Mention in different team',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, siteName, team1, team2, user1, user2Client} = await setupTwoTeams(pw);

        // # User 1 views team A
        const {channelsPage, page} = await pw.testBrowser.login(user1);
        await channelsPage.goto(team1.name, 'town-square');
        await channelsPage.toBeVisible();

        // * No unreads or mentions: the title has no prefix and the favicon is the default one
        await expect(page).toHaveTitle(`Town Square - ${team1.display_name} ${siteName}`);
        await expectDefaultFavicon(page);

        // # Another user posts an at-mention of user 1 in a channel of team B
        const offTopic = await adminClient.getChannelByName(team2.id, 'off-topic');
        await user2Client.createPost({channel_id: offTopic.id, message: `@${user1.username}`});

        // * The browser tab shows one mention
        await expect(page).toHaveTitle(`(1) Town Square - ${team1.display_name} ${siteName}`);

        // * The team B button in the team sidebar shows a mention badge with the number 1
        await channelsPage.toHaveTeamMentionCount(team2.display_name, 1);

        // * The favicon turns to the mentions variant
        await expectMentionsFavicon(page);
    },
);

/**
 * @objective Verify the team sidebar badge and browser tab count increment when the user is added to a channel in another team.
 */
test(
    'MM-T560_2 Team sidebar icon - Badge with mention count increments when added to channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, siteName, team1, team2, user1, user2Client} = await setupTwoTeams(pw);

        // # Another user mentions user 1 in team B
        const offTopic = await adminClient.getChannelByName(team2.id, 'off-topic');
        await user2Client.createPost({channel_id: offTopic.id, message: `@${user1.username}`});

        // # Another user creates a new channel in team B and invites user 1
        const newChannel = await user2Client.createChannel(
            pw.random.channel({teamId: team2.id, name: 'new-channel', displayName: 'New Channel', unique: true}),
        );
        await user2Client.addToChannel(user1.id, newChannel.id);

        // # User 1 views the town square of team A
        const {channelsPage, page} = await pw.testBrowser.login(user1);
        await channelsPage.goto(team1.name, 'town-square');
        await channelsPage.toBeVisible();

        // * The browser tab count includes the mention and the added-to-channel mention
        await expect(page).toHaveTitle(`(2) Town Square - ${team1.display_name} ${siteName}`);

        // * The team B button shows a mention badge with the number 2
        await channelsPage.toHaveTeamMentionCount(team2.display_name, 2);
    },
);

/**
 * Asserts the page favicon (first `link[rel=icon]`) is the default one. The server serves it by name from the
 * static images and optimizes it, so it is matched by name instead of by bytes.
 */
async function expectDefaultFavicon(page: Page) {
    await expect(page.locator('link[rel=icon]').first()).toHaveAttribute('href', /\/favicon-default-16x16\.png$/);
}

/**
 * Asserts the page favicon (first `link[rel=icon]`) is the mentions one. The webapp bundles it under a hashed file
 * name, and the server optimizes it, so it is compared with the copy the server serves by name.
 */
async function expectMentionsFavicon(page: Page) {
    const reference = await page.request.get(
        new URL('/static/images/favicon/favicon-mentions-16x16.png', page.url()).toString(),
    );
    expect(reference.ok()).toBe(true);
    const expected = await reference.body();

    await expect
        .poll(async () => {
            const href = await page.locator('link[rel=icon]').first().getAttribute('href');
            if (!href) {
                return false;
            }
            const response = await page.request.get(new URL(href, page.url()).toString());
            return response.ok() && expected.equals(await response.body());
        })
        .toBe(true);
}
