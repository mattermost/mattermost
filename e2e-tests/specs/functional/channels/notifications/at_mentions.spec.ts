// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {expectNoNotification} from './desktop_notification_support';

type TriggerSettings = {
    first: boolean;
    username: boolean;
    shouts: boolean;
    customKeys?: string;
};

/**
 * Creates a receiver, a sender and two channels, applies the receiver's keyword-trigger notification
 * settings, then logs the receiver in on off-topic with the Notification API stubbed.
 */
async function setup(pw: PlaywrightExtended, settings: TriggerSettings) {
    const {adminClient, team, user: receiver, userClient: receiverClient} = await pw.initSetup();
    const sender = await pw.createNewUserProfile(adminClient, {prefix: 'sender'});
    await adminClient.addToTeam(team.id, sender.id);
    const {client: senderClient} = await pw.makeClient(sender);

    const testChannel = await adminClient.createPublicChannel(team.id, 'Test Channel');
    const otherChannel = await adminClient.createPublicChannel(team.id, 'Test');
    for (const channel of [testChannel, otherChannel]) {
        await adminClient.addToChannel(receiver.id, channel.id);
        await adminClient.addToChannel(sender.id, channel.id);

        // Clear the unread mention the receiver got for being added to the channel
        await receiverClient.viewMyChannel(channel.id);
    }

    // # Set the keyword trigger notification settings
    const mentionKeys = [settings.username ? receiver.username : '', settings.customKeys ?? '']
        .filter(Boolean)
        .join(',');
    await adminClient.patchUser({
        id: receiver.id,
        notify_props: {
            ...receiver.notify_props,
            first_name: settings.first ? 'true' : 'false',
            channel: settings.shouts ? 'true' : 'false',
            mention_keys: mentionKeys,
        },
    });

    // # Log in as the receiver and visit off-topic
    const {channelsPage, page} = await pw.testBrowser.login(receiver);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await pw.stubNotification(page, 'granted');

    // * Unread mention badges are cleared
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(otherChannel.name)).not.toBeVisible();
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(testChannel.name)).not.toBeVisible();

    return {channelsPage, page, receiver, sender, senderClient, testChannel, otherChannel};
}

/**
 * @objective Verify an explicit @username mention still triggers a desktop notification and mention badge when the username trigger is not selected.
 */
test(
    'MM-T547 still triggers notification if username is not listed in words that trigger mentions',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page, receiver, sender, senderClient, otherChannel} = await setup(pw, {
            first: false,
            username: true,
            shouts: true,
        });

        // # Another user posts a message @-mentioning the receiver
        const message = `@${receiver.username} I'm messaging you! ${Date.now()}`;
        const post = await senderClient.createPost({channel_id: otherChannel.id, message});

        // * A desktop notification is received for the post
        const notifications = await pw.waitForNotification(page);
        expect(notifications).toHaveLength(1);
        expect(notifications[0].title).toBe(otherChannel.display_name);
        expect(notifications[0].body).toBe(`@${sender.username}: ${message}`);
        expect(notifications[0].tag).toBe(post.id);
        expect(notifications[0].tag).not.toBe(notifications[0].body);
        expect(notifications[0].requireInteraction).toBe(false);
        expect(notifications[0].silent).toBe(false);

        // * The unread mentions badge shows 1
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(otherChannel.name)).toHaveText('1');

        // # Go to that channel
        await channelsPage.sidebarLeft.goToItem(otherChannel.name);

        // * The entire message is shown and the username is highlighted
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(message);
        await expect(lastPost.container.locator(`[data-mention="${receiver.username}"]`)).toHaveText(
            `@${receiver.username}`,
        );
    },
);

/**
 * @objective Verify a message containing the username does not notify or highlight when "Your non case-sensitive username" is unchecked.
 */
test(
    'MM-T545 does not trigger notifications with "Your non case-sensitive username" unchecked',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page, receiver, senderClient, otherChannel} = await setup(pw, {
            first: false,
            username: false,
            shouts: true,
        });

        // # Another user posts a message containing the receiver's username without an @
        const message = `Hey ${receiver.username}! I'm messaging you! ${Date.now()}`;
        await senderClient.createPost({channel_id: otherChannel.id, message});

        // * The channel is unread, no desktop notification is received and there is no mention badge
        await channelsPage.sidebarLeft.assertItemUnread(otherChannel.name);
        await expectNoNotification(pw, page);
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(otherChannel.name)).not.toBeVisible();

        // # Go to the channel where the user was messaged
        await channelsPage.sidebarLeft.goToItem(otherChannel.name);

        // * The message is shown and the username is not highlighted
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(message);
        await expect(lastPost.container.locator(`[data-mention="${receiver.username}"]`)).toHaveCount(0);
    },
);

/**
 * @objective Verify @here, @all and @channel do not notify or highlight when "Channel-wide mentions" is unchecked.
 */
test(
    'MM-T548 does not trigger notifications with "channel-wide mentions" unchecked',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page, receiver, senderClient, otherChannel} = await setup(pw, {
            first: false,
            username: false,
            shouts: false,
        });

        for (const mention of ['@here', '@all', '@channel']) {
            // # Make sure the user is viewing another channel
            await channelsPage.sidebarLeft.goToItem('off-topic');

            // # Another user posts a channel-wide mention
            const message = `Hey ${mention} I'm message you all! ${Date.now()}`;
            await senderClient.createPost({channel_id: otherChannel.id, message});

            // * The channel is unread, no desktop notification is received and there is no mention badge
            await channelsPage.sidebarLeft.assertItemUnread(otherChannel.name);
            await expectNoNotification(pw, page);
            await expect(channelsPage.sidebarLeft.unreadMentionsBadge(otherChannel.name)).not.toBeVisible();

            // # Go to the channel where the user was messaged
            await channelsPage.sidebarLeft.goToItem(otherChannel.name);

            // * The message is shown and the username is not highlighted
            const lastPost = await channelsPage.getLastPost();
            await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(message);
            await expect(lastPost.container.locator(`[data-mention="${receiver.username}"]`)).toHaveCount(0);
        }
    },
);

/**
 * @objective Verify custom keywords that trigger mentions support Chinese characters.
 */
test('MM-T184 Words that trigger mentions support Chinese', {tag: '@notifications'}, async ({pw}) => {
    const customText = '番茄';
    const {channelsPage, senderClient, testChannel, otherChannel} = await setup(pw, {
        first: false,
        username: false,
        shouts: false,
        customKeys: customText,
    });

    // # Another user posts a message containing the keyword in the other channel
    const message = "番茄 I'm messaging you!";
    await senderClient.createPost({channel_id: otherChannel.id, message});

    // * The unread mentions badge shows 1
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(otherChannel.name)).toHaveText('1');

    // # Go to that channel
    await channelsPage.sidebarLeft.goToItem(otherChannel.name);

    // * The entire message is shown and the keyword is highlighted
    let lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(message);
    await expect(lastPost.container.locator('.mention--highlight')).toHaveText(customText);

    // # Another user posts a message containing the keyword in the test channel
    const message2 = "我爱吃番茄炒饭 I'm messaging you!";
    await senderClient.createPost({channel_id: testChannel.id, message: message2});

    // * The unread mentions badge shows 1
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge(testChannel.name)).toHaveText('1');

    // # Go to that channel
    await channelsPage.sidebarLeft.goToItem(testChannel.name);

    // * The entire message is shown and the keyword is highlighted
    lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(message2);
    await expect(lastPost.container.locator('.mention--highlight')).toHaveText(customText);
});
