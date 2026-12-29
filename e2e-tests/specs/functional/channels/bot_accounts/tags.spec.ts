// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {createBot, createBotToken, postAsBot} from './bot_helpers2';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const bot = await createBot(adminClient, pw.random.id());
    await adminClient.addToTeam(team.id, bot.user_id);
    await adminClient.addToChannel(bot.user_id, channel.id);

    // # Post a message mentioning the user as the bot, then pin and flag it
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableUserAccessTokens: true}});
    try {
        const {token} = await createBotToken(adminClient, bot.user_id);
        const message = `Message for @${user.username}. Signed, @${bot.username}.`;
        const props = {attachments: [{pretext: 'Some Pretext', text: 'Some Text'}]};
        const {data} = await postAsBot(token, channel.id, message, props);
        await adminClient.pinPost(data.id);
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'flagged_post', name: data.id, value: 'true'},
        ]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        return {channelsPage, user, postId: data.id as string};
    } finally {
        await patched.restore();
    }
}

async function expectBotBadgeInRhs(channelsPage: ChannelsPage, heading: string, postId: string) {
    // * Verify the RHS title and the BOT tag on the post
    await expect(channelsPage.page.locator('.sidebar--right__title')).toContainText(heading);
    const result = channelsPage.page.locator(`.post#searchResult_${postId}`);
    await expect(result.getByText('BOT', {exact: true})).toBeVisible();
}

/**
 * @objective Verify the BOT tag is shown on a bot post in search results.
 */
test('MM-T1831 BOT tag is visible in search results', {tag: '@bot_accounts'}, async ({pw}) => {
    const {channelsPage, user, postId} = await setup(pw);

    // # Search for the bot post
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.search(`Message for @${user.username}`);

    // * Verify bot badge
    await expectBotBadgeInRhs(channelsPage, 'Search Results', postId);
});

/**
 * @objective Verify the BOT tag is shown on a bot post in Recent Mentions.
 */
test('MM-T1832 BOT tag is visible in Recent Mentions', {tag: '@bot_accounts'}, async ({pw}) => {
    const {channelsPage, postId} = await setup(pw);

    // # Open recent mentions
    await channelsPage.globalHeader.openRecentMentions();

    // * Verify bot badge
    await expectBotBadgeInRhs(channelsPage, 'Recent Mentions', postId);
});

/**
 * @objective Verify the BOT tag is shown on a bot post in Pinned Messages.
 */
test('MM-T1833 BOT tag is visible in Pinned Messages', {tag: '@bot_accounts'}, async ({pw}) => {
    const {channelsPage, postId} = await setup(pw);

    // # Open pinned messages
    await channelsPage.centerView.header.openPinnedMessages();

    // * Verify bot badge
    await expectBotBadgeInRhs(channelsPage, 'Pinned messages', postId);
});

/**
 * @objective Verify the BOT tag is shown on a bot post in Saved Messages.
 */
test('MM-T3659 BOT tag is visible in Saved Messages', {tag: '@bot_accounts'}, async ({pw}) => {
    const {channelsPage, postId} = await setup(pw);

    // # Open saved messages
    await channelsPage.globalHeader.openSavedMessages();

    // * Verify bot badge
    await expectBotBadgeInRhs(channelsPage, 'Saved messages', postId);
});
