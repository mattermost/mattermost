// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify bots are listed in the channel members panel in the member sort order, with no presence status.
 *
 * The members panel lists channel admins first, then everyone else alphabetically by display name; bots are sorted
 * like any other member and show no status badge. The panel has no BOT tag.
 */
test('MM-T1835 Channel Members list for BOTs', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'bots-members',
            displayName: 'Bots Members',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Create bots and regular users and add them to the team and channel
    const bots = await Promise.all(
        [1, 2, 3].map((i) => adminClient.createBot({username: `bot-${pw.random.id()}-${i}`, display_name: `Bot ${i}`})),
    );
    const users = await adminClient.createUsers(team.id, 2, 'member');
    for (const bot of bots) {
        await adminClient.addToTeam(team.id, bot.user_id);
        await adminClient.addToChannel(bot.user_id, channel.id);
    }
    for (const member of users) {
        await adminClient.addToChannel(member.id, channel.id);
    }

    // # Login as a regular user, visit the channel and open the channel members
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.members.click();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify every user and bot is listed
    const rhs = channelsPage.sidebarRight.container;
    const memberLines = rhs.locator('[data-testid^="memberline-"]');
    for (const member of users) {
        await expect(rhs.getByTestId(`memberline-${member.id}`)).toBeVisible();
    }
    for (const bot of bots) {
        const row = rhs.getByTestId(`memberline-${bot.user_id}`);
        await row.scrollIntoViewIfNeeded();
        await expect(row).toBeVisible();

        // * Verify no status on bots
        await expect(row.locator('.status-wrapper .user-status-badge')).toHaveCount(0);
    }

    // * Verify the members are ordered like the API data sorted by channel admin first, then by username
    const [profiles, memberships] = await Promise.all([
        adminClient.getProfilesInChannel(channel.id),
        adminClient.getChannelMembers(channel.id),
    ]);
    const isAdmin = new Map(memberships.map((membership) => [membership.user_id, membership.scheme_admin]));
    const expectedIds = [...profiles]
        .sort((a, b) => Number(isAdmin.get(b.id)) - Number(isAdmin.get(a.id)) || a.username.localeCompare(b.username))
        .map((profile) => profile.id);
    const renderedIds = await Promise.all(
        (await memberLines.all()).map(async (row: Locator) =>
            (await row.getAttribute('data-testid'))?.replace('memberline-', ''),
        ),
    );
    expect(renderedIds).toEqual(expectedIds);
});
