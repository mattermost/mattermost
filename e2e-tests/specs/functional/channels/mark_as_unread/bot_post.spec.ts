// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectSeparatorAbove, markAsUnreadWithAltClick} from './helpers';

/**
 * @objective Verify a post created by a bot can be marked as unread and the channel is unread afterwards.
 */
test('MM-T252 bot post unread', {tag: '@mark_as_unread'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'bot-channel', displayName: 'Bot Channel', type: 'O'}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Create a bot, add it to the team and have it post in the channel
    const bot = await adminClient.createBot({username: `bot${pw.random.id()}`, display_name: 'Test Bot'});
    await adminClient.addToTeam(team.id, bot.user_id);
    await adminClient.addToChannel(bot.user_id, channel.id);
    const botPost = await adminClient.createPost({
        channel_id: channel.id,
        user_id: bot.user_id,
        message: 'this is bot message',
    });

    // # Log in and view the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Mark the bot post as unread
    await markAsUnreadWithAltClick(channelsPage, botPost.id);

    // * Verify the channel is unread in LHS after viewing another channel
    await channelsPage.sidebarLeft.goToItem('town-square');
    await channelsPage.sidebarLeft.assertItemUnread(channel.name);

    // # Go back to the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);

    // * Verify the notification separator line exists and is present before the unread message
    await expectSeparatorAbove(channelsPage, 'this is bot message');
    await expect(channelsPage.centerView.notificationSeparator).toHaveCount(1);
});
