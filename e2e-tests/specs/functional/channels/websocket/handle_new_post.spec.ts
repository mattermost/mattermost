// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Websocket Channel');
    await adminClient.addToChannel(user.id, channel.id);

    // # Log in as the user and visit town square
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Explicitly click over to the test channel and back to town square to dismiss the unread
    // mention from being added to the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.sidebarLeft.assertItemRead(channel.name);
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).not.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('town-square');

    return {adminClient, adminUser, team, user, channel, channelsPage, page};
}

/**
 * @objective Verify a channel is marked unread without a mention badge when another user posts in it.
 */
test(
    'MM-T4609 - should mark channel as unread when a message is sent in another channel',
    {tag: '@websocket'},
    async ({pw}) => {
        const {adminClient, adminUser, channel, channelsPage} = await setup(pw);

        // # Have another user post in the test channel
        await adminClient.createPost({channel_id: channel.id, user_id: adminUser.id, message: 'post'});

        // * The channel is now unread without a mention badge
        await channelsPage.sidebarLeft.assertItemUnread(channel.name);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).not.toBeVisible();
    },
);

/**
 * @objective Verify the mention badge counts mentions posted by another user in a channel the user is not viewing.
 */
test(
    'MM-T4610 - should show the mention badge when a mention is sent in another channel',
    {tag: '@websocket'},
    async ({pw}) => {
        const {adminClient, adminUser, user, channel, channelsPage} = await setup(pw);

        // # Have another user mention the user in the test channel
        await adminClient.createPost({channel_id: channel.id, user_id: adminUser.id, message: `@${user.username}`});

        // * The channel is unread with one mention
        await channelsPage.sidebarLeft.assertItemUnread(channel.name);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');

        // # And have them mention the user again
        await adminClient.createPost({channel_id: channel.id, user_id: adminUser.id, message: `@${user.username}`});

        // * The channel is unread with two mentions
        await channelsPage.sidebarLeft.assertItemUnread(channel.name);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('2');
    },
);

/**
 * @objective Verify a channel created by another session and adding the user shows in the sidebar as unread with one mention.
 */
test('MM-T2015 - should show the mention badge when added to another channel', {tag: '@websocket'}, async ({pw}) => {
    const {adminClient, team, user, channelsPage} = await setup(pw);

    // # Another user creates a new channel
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel', displayName: 'Channel', unique: true}),
    );

    // # And then invites the current user
    await adminClient.addToChannel(user.id, channel.id);

    // * The channel is in the sidebar and is unread with one mention
    await channelsPage.sidebarLeft.assertItemUnread(channel.name);
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
});

/**
 * @objective Verify only one mention is counted when the user is added to a channel while the channel fetch is slow.
 */
test('should only show one mention added to another channel with network lag', {tag: '@websocket'}, async ({pw}) => {
    const {adminClient, team, user, channelsPage, page} = await setup(pw);

    // # Another user creates a new channel
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'channel', displayName: 'Channel', unique: true}),
    );

    // # Add a small delay to the request that fetches the channel
    await page.route(new RegExp(`/api/v4/channels/${channel.id}$`), async (route) => {
        await new Promise((resolve) => setTimeout(resolve, 100));
        await route.continue();
    });

    // # And then invite the current user
    await adminClient.addToChannel(user.id, channel.id);

    // * The channel is in the sidebar and is unread with exactly one mention
    await channelsPage.sidebarLeft.assertItemUnread(channel.name);
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
});
