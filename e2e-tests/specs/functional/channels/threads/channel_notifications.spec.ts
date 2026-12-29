// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {setupCrt} from './crt_helpers';

type CapturedNotification = {title: string; body?: string};

async function getNotifications(page: Page): Promise<CapturedNotification[]> {
    return page.evaluate(() => window.getNotifications());
}

async function openPreferences(channelsPage: ChannelsPage) {
    const modal = await channelsPage.openChannelNotificationPreferences();
    return {modal, container: modal.container};
}

/**
 * @objective Verify channel notification preferences notify on all replies (including to threads that are not followed)
 * only as configured and that reply notifications use the expected title and body.
 */
test(
    'MM-T4417_1 Trigger notifications on all replies when channel setting is checked',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);
        const [sender] = others;
        const {client: senderClient} = await pw.makeClient(sender);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await pw.stubNotification(page, 'granted');
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Mute the channel from the notification preferences
        let {modal, container} = await openPreferences(channelsPage);
        await modal.muteChannelCheckbox.check();

        // * Verify the channel is muted alert is visible
        await expect(container.getByText('This channel is muted')).toBeVisible();

        // # Save the changes
        await modal.save();
        await expect(container).not.toBeVisible();

        // # Unmute the channel and set the desktop notification settings
        ({modal, container} = await openPreferences(channelsPage));
        await modal.muteChannelCheckbox.uncheck();
        await expect(container.getByText('Desktop Notifications')).toBeVisible();

        await container.getByTestId('desktopNotification-all').check();
        await expect(container.getByTestId('desktopNotification-all')).toBeChecked();

        await container.getByTestId('desktopNotification-mention').check();
        await expect(container.getByTestId('desktopReplyThreads')).toBeChecked();
        await container.getByTestId('desktopReplyThreads').uncheck();
        await expect(container.getByTestId('desktopReplyThreads')).not.toBeChecked();
        await expect(container.getByTestId('desktopNotification-mention')).toBeChecked();

        await container.getByTestId('desktopNotification-none').check();
        await expect(container.getByTestId('desktopNotification-none')).toBeChecked();

        // # Save the changes
        await modal.save();
        await expect(container).not.toBeVisible();

        // # Reopen the preferences and select "all"
        ({modal, container} = await openPreferences(channelsPage));
        await expect(container.getByTestId('desktopNotification-none')).toBeChecked();
        await container.getByTestId('desktopNotification-all').check();
        await modal.save();
        await expect(container).not.toBeVisible();

        // # Switch to Town Square, post a root message as the other user and reply in the unfollowed thread
        await channelsPage.sidebarLeft.goToItem('town-square');
        const unfollowedRoot = await senderClient.createPost({
            channel_id: channel.id,
            message: 'This is a not followed root message',
        });
        await channelsPage.sidebarLeft.assertItemUnread(channel.name);
        const unfollowedReply = 'This is a reply to the unfollowed thread';
        await senderClient.createPost({channel_id: channel.id, root_id: unfollowedRoot.id, message: unfollowedReply});

        // # Post a marker root message afterwards: notifications arrive in order, so once the marker's
        // notification is shown, a notification for the earlier reply would have been shown already
        const marker = 'This is a marker root message';
        await senderClient.createPost({channel_id: channel.id, message: marker});
        await expect
            .poll(async () => (await getNotifications(page)).some((n) => n.body === `@${sender.username}: ${marker}`))
            .toBe(true);

        // * Verify no notification was shown for the reply in the unfollowed thread
        expect((await getNotifications(page)).some((n) => n.body?.includes(unfollowedReply))).toBe(false);

        // # Visit the channel and post a root message
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('Hi there, this is a root message');
        const rootPostId = await channelsPage.centerView.getLastPostID();

        // # Switch to Town Square and reply in the thread as the other user
        await channelsPage.sidebarLeft.goToItem('town-square');
        const message = 'This is a reply to the root post';
        await senderClient.createPost({channel_id: channel.id, root_id: rootPostId, message});

        // * Verify a notification was shown with the correct title and body
        await expect
            .poll(async () =>
                (await getNotifications(page)).find((n) => n.title === `Reply in ${channel.display_name}`),
            )
            .toMatchObject({body: `@${sender.username}: ${message}`});
    },
);

/**
 * @objective Verify the mobile notification settings only show additional options after unchecking "Use the same
 * notification settings as desktop".
 */
test(
    'MM-T4417_2 Click on sameMobileSettingsDesktop and check if additional settings still appears',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel} = await setupCrt(pw);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the channel's notification preferences
        const {container} = await openPreferences(channelsPage);

        // * Verify the mobile and desktop settings are the same
        const sameSettings = container.getByTestId('sameMobileSettingsDesktop');
        await sameSettings.scrollIntoViewIfNeeded();
        await expect(sameSettings).toBeChecked();

        // * Verify the "Notify me about" section of the mobile settings is not visible
        await expect(container.getByTestId('mobile-notify-me-radio-section')).toHaveCount(0);

        // # Uncheck "same as desktop" so that mobile and desktop settings are different
        await sameSettings.uncheck();

        // * Verify the "Notify me about" section of the mobile settings is visible
        const notifyMeSection = container.getByTestId('mobile-notify-me-radio-section');
        await expect(notifyMeSection).toBeVisible();
        await expect(
            notifyMeSection.getByTestId('mm-modal-generic-section-item__title').getByText('Notify me about…'),
        ).toBeVisible();

        // # Select the mentions option
        await notifyMeSection.getByTestId('MobileNotification-mention').check();

        // * Verify the thread reply notifications section of the mobile settings is visible
        const repliesSection = container.getByTestId('mobile-reply-threads-checkbox-section');
        await expect(repliesSection).toBeVisible();
        await expect(repliesSection.getByText('Notify me about replies to threads I’m following')).toBeVisible();

        // # Close the modal
        await channelsPage.page.keyboard.press('Escape');
        await expect(container).not.toBeVisible();
    },
);

/**
 * @objective Verify only replies with an at-mention trigger notifications when the channel is set to mentions only and
 * replies to followed threads are unchecked.
 */
test(
    'MM-T4417_3 Trigger notifications only on mention replies when channel setting is unchecked',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);
        const [sender] = others;
        const {client: senderClient} = await pw.makeClient(sender);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await pw.stubNotification(page, 'granted');
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the channel's notification preferences
        const {modal, container} = await openPreferences(channelsPage);

        // # Select "Mentions, direct messages, and keywords only"
        await container.getByTestId('desktopNotification-mention').check();

        // # Unselect "Notify me about replies to threads I’m following"
        await container.getByTestId('desktopReplyThreads').uncheck();

        // # Make sure the notification sound checkbox is checked
        await container.getByTestId('desktopNotificationSoundsCheckbox').check();

        // # Select a notification sound from the dropdown
        await container.locator('#desktopNotificationSoundsSelect').click();
        await page.getByText('Crackle', {exact: true}).click();

        // # Save the changes
        await modal.save();
        await expect(container).not.toBeVisible();

        // # Go to Town Square
        await channelsPage.sidebarLeft.goToItem('town-square');
        await channelsPage.centerView.header.toHaveTitle('Town Square');

        // # Post a root message and a reply without an at-mention as the other user
        const firstRoot = await senderClient.createPost({
            channel_id: channel.id,
            message: 'This is the root message which will not have a at-mention in thread',
        });
        await senderClient.createPost({
            channel_id: channel.id,
            root_id: firstRoot.id,
            message: 'Reply without at-mention',
        });

        // * Verify no notification was shown for the reply without an at-mention
        await channelsPage.sidebarLeft.assertItemUnread(channel.name);
        expect(await getNotifications(page)).toHaveLength(0);

        // # Post another root message and a reply with an at-mention
        const secondRoot = await senderClient.createPost({
            channel_id: channel.id,
            message: 'This is another root message which will have a at-mention in thread',
        });
        const message = `Reply with at-mention @${user.username}`;
        await senderClient.createPost({channel_id: channel.id, root_id: secondRoot.id, message});

        // * Verify a notification was shown with the correct title and body
        await expect
            .poll(async () =>
                (await getNotifications(page)).find((n) => n.title === `Reply in ${channel.display_name}`),
            )
            .toMatchObject({body: `@${sender.username}: ${message}`});
    },
);

/**
 * @objective Verify the Threads unread mention badge is cleared when the replies that caused it are deleted in a
 * channel.
 */
test(
    'When a reply is deleted in open channel, the notification should be cleared',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {adminClient, team, user, userClient, channel, others} = await setupCrt(pw);
        const [sender] = others;
        const {client: senderClient} = await pw.makeClient(sender);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Post a root message as the other user
        const root = await senderClient.createPost({channel_id: channel.id, message: 'a thread'});

        // # Reply as the current user, which makes them follow the thread
        await userClient.createPost({channel_id: channel.id, root_id: root.id, message: 'following the thread'});

        // # Post a reply and a mention reply as the other user
        const reply = await senderClient.createPost({channel_id: channel.id, root_id: root.id, message: 'a reply'});
        const mentionReply = await senderClient.createPost({
            channel_id: channel.id,
            root_id: root.id,
            message: `@${user.username} mention reply`,
        });

        // * Verify there is a notification
        const threadsMentions = channelsPage.sidebarLeft.item('threads').locator('#unreadMentions');
        await expect(threadsMentions).toHaveText('1');

        // # Delete the replies
        await adminClient.deletePost(reply.id);
        await adminClient.deletePost(mentionReply.id);

        // * Verify there is no notification
        await expect(threadsMentions).toHaveCount(0);
    },
);

/**
 * @objective Verify the Threads unread mention badge is cleared when the replies that caused it are deleted in a direct
 * message channel.
 */
test(
    'When a reply is deleted in DM channel, the notification should be cleared',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {adminClient, team, user, userClient, others} = await setupCrt(pw);
        const [sender] = others;
        const {client: senderClient} = await pw.makeClient(sender);
        const dmChannel = await adminClient.createDirectChannel([user.id, sender.id]);

        // # Visit the DM channel
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${sender.username}`);
        await channelsPage.toBeVisible();

        // # Post a root message as the other user
        const root = await senderClient.createPost({channel_id: dmChannel.id, message: 'a thread'});

        // # Reply as the current user, which makes them follow the thread
        await userClient.createPost({channel_id: dmChannel.id, root_id: root.id, message: 'following the thread'});

        // # Post a reply and a mention reply as the other user
        const reply = await senderClient.createPost({channel_id: dmChannel.id, root_id: root.id, message: 'a reply'});
        const mentionReply = await senderClient.createPost({
            channel_id: dmChannel.id,
            root_id: root.id,
            message: `@${user.username} mention reply`,
        });

        // * Verify there is a notification
        const threadsMentions = channelsPage.sidebarLeft.item('threads').locator('#unreadMentions');
        await expect(threadsMentions).toBeVisible();

        // # Delete the replies
        await adminClient.deletePost(reply.id);
        await adminClient.deletePost(mentionReply.id);

        // * Verify there is no notification
        await expect(threadsMentions).toHaveCount(0);
    },
);
