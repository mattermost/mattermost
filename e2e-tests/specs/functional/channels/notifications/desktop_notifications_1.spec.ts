// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getRecentEmail, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {expectNoNotification, setDesktopNotificationLevel} from './desktop_notification_support';

async function setupReceiverAndSender(pw: PlaywrightExtended, desktop: 'all' | 'mention') {
    const {adminClient, team, user: sender, userClient: senderClient} = await pw.initSetup();
    const receiver = await pw.createNewUserProfile(adminClient, {prefix: 'receiver'});
    await adminClient.addToTeam(team.id, receiver.id);
    await setDesktopNotificationLevel(adminClient, receiver, desktop);
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

    return {adminClient, team, sender, senderClient, receiver, offTopic};
}

/**
 * @objective Verify an @here mention posted while the user is logged out does not produce a notification, mention badge or email for that user.
 */
test(
    'MM-T482 Desktop Notifications - (at) here not received when logged off',
    {tag: '@notifications'},
    async ({pw}) => {
        const {team, senderClient, receiver, offTopic} = await setupReceiverAndSender(pw, 'mention');

        // # The receiver logs in with desktop notifications for mentions, then logs out
        const {channelsPage: firstChannelsPage} = await pw.testBrowser.login(receiver);
        await firstChannelsPage.goto(team.name, 'town-square');
        await firstChannelsPage.toBeVisible();
        await firstChannelsPage.logout();

        // # Wait until the server sees the receiver as offline, since @here only notifies users who are online
        await expect
            .poll(async () => (await senderClient.getStatus(receiver.id)).status, {timeout: 60000})
            .toBe('offline');

        // # Another user posts @here
        await senderClient.createPost({channel_id: offTopic.id, message: '@here'});

        // # The receiver logs in again and visits town square
        const {channelsPage, page} = await pw.testBrowser.login(receiver);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await pw.stubNotification(page, 'granted');

        // * The off-topic channel is unread but has no unread mentions indicator
        await channelsPage.sidebarLeft.assertItemUnread('off-topic');
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge('off-topic')).not.toBeVisible();

        // * No desktop notification is received
        await expectNoNotification(pw, page);

        // # Open the unread off-topic channel
        await channelsPage.sidebarLeft.goToItem('off-topic');

        // * The message has an @here mention that is highlighted
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container.locator('[data-mention="here"]')).toBeVisible();

        // * No email notification was received for the mention, only the welcome email about joining
        const email = await getRecentEmail(receiver.email);
        expect(email.subject).toContain('You joined');
    },
);

/**
 * @objective Verify a desktop notification is shown for a post that renders as an empty message, and no mention badge is added.
 */
test('MM-T497 Desktop Notifications for empty string without mention badge', {tag: '@notifications'}, async ({pw}) => {
    const {team, sender, senderClient, receiver, offTopic} = await setupReceiverAndSender(pw, 'all');

    const {channelsPage, page} = await pw.testBrowser.login(receiver);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await pw.stubNotification(page, 'granted');

    // # Another user posts a message that renders as an empty message
    await senderClient.createPost({channel_id: offTopic.id, message: '---'});

    // * A desktop notification is received with the expected body
    const notifications = await pw.waitForNotification(page);
    expect(notifications).toHaveLength(1);
    expect(notifications[0].title).toBe('Off-Topic');
    expect(notifications[0].body).toBe(`@${sender.username} posted a message`);

    // * The channel is now unread without a mention badge
    await channelsPage.sidebarLeft.assertItemUnread('off-topic');
    await expect(channelsPage.sidebarLeft.unreadMentionsBadge('off-topic')).not.toBeVisible();
});

/**
 * @objective Verify a desktop notification is received without sound when message notification sounds are turned off.
 */
test('MM-T499 Channel notifications: Desktop Notification Sounds OFF', {tag: '@notifications'}, async ({pw}) => {
    const {team, senderClient, receiver, offTopic} = await setupReceiverAndSender(pw, 'all');

    const {channelsPage, page} = await pw.testBrowser.login(receiver);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await pw.stubNotification(page, 'granted');

    // # Turn off the message notification sound in "Desktop notification sounds"
    const settingsModal = await channelsPage.globalHeader.openSettings();
    const notificationsSettings = await settingsModal.openNotificationsTab();
    await notificationsSettings.desktopNotificationSoundEditButton.click();
    await settingsModal.container.getByRole('checkbox', {name: 'Message notification sound'}).uncheck();
    await notificationsSettings.save();
    await settingsModal.close();

    // # Another user posts a message with a mention
    await senderClient.createPost({
        channel_id: offTopic.id,
        message: `random message with mention @${receiver.username}`,
    });

    // * A desktop notification is received without sound
    const notifications = await pw.waitForNotification(page);
    expect(notifications).toHaveLength(1);
    expect(notifications[0].title).toBe('Off-Topic');
    expect(notifications[0].silent).toBe(true);
});
