// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';

const defaultBotAvatar = path.resolve(__dirname, '../../../../asset/bot-default-avatar.png');

/**
 * @objective Verify a bot direct message shows the bot username and default bot avatar in the sidebar and that bot and
 * human DMs are listed together.
 */
test('MM-T1836 Bot accounts display', {tag: '@bot_accounts'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'bot-display', displayName: 'Bot Display', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Create a bot and a regular user and add both to the team and channel
    const bot = await adminClient.createBot({username: `bot-${pw.random.id()}`, display_name: 'Display Bot'});
    const otherUser = (await adminClient.createUsers(team.id, 1, 'dmuser'))[0];
    await adminClient.addToTeam(team.id, bot.user_id);
    await adminClient.addToChannel(bot.user_id, channel.id);
    await adminClient.addToChannel(otherUser.id, channel.id);

    // # Login as a regular user and open a DM with the bot
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.goto(`/${team.name}/messages/@${bot.username}`);
    await channelsPage.toBeVisible();

    // * Verify the DM label is the bot username
    const activeLink = page.locator('.SidebarChannel.active .SidebarLink');
    await expect(activeLink.locator('.SidebarChannelLinkLabel')).toHaveText(bot.username);

    // * Verify the bot icon is the default bot avatar
    const avatarSrc = await activeLink.locator('.Avatar').getAttribute('src');
    expect(avatarSrc).toBeTruthy();
    const avatarResponse = await page.request.get(avatarSrc!);
    expect(avatarResponse.ok()).toBe(true);
    expect((await avatarResponse.body()).equals(fs.readFileSync(defaultBotAvatar))).toBe(true);

    // # Post in the bot DM so it counts as recently active, then open a DM with a regular user
    await channelsPage.postMessage('Bump bot chat recency');
    await page.goto(`/${team.name}/messages/@${otherUser.username}`);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello, regular user');

    // * Verify the bot and the regular user are siblings in the Direct Messages category
    await expect(page.locator('.SidebarChannel.active .SidebarChannelLinkLabel')).toHaveText(otherUser.username);
    await expect(
        page.locator('.SidebarChannel:not(.active) .SidebarChannelLinkLabel', {hasText: bot.username}),
    ).toBeVisible();
});
