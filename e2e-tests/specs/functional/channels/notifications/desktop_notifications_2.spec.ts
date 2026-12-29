// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {expectNoNotification, setDesktopNotificationLevel} from './desktop_notification_support';

/**
 * @objective Verify a channel-level desktop notification preference of "mentions only" overrides the global "all activity" setting.
 */
test('MM-T885 Channel notifications: Desktop notifications mentions only', {tag: '@notifications'}, async ({pw}) => {
    const {adminClient, team, user: testUser} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const {client: otherClient} = await pw.makeClient(otherUser);
    const testChannel = await adminClient.createPublicChannel(team.id, 'Notification Channel');
    await adminClient.addToChannel(testUser.id, testChannel.id);
    await adminClient.addToChannel(otherUser.id, testChannel.id);

    // # Ensure global desktop notifications are set for all activity
    await setDesktopNotificationLevel(adminClient, testUser, 'all');

    const {channelsPage, page} = await pw.testBrowser.login(testUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Go to the test channel and set its desktop notifications to mentions only
    await channelsPage.sidebarLeft.goToItem(testChannel.name);
    const notificationPreferences = await channelsPage.openChannelNotificationPreferences();
    await notificationPreferences.container.getByTestId('desktopNotification-mention').check();
    await notificationPreferences.save();
    await expect(notificationPreferences.container).not.toBeVisible();

    // # Visit off-topic and capture desktop notifications
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await pw.stubNotification(page, 'granted');

    // # Another user posts a message with no mention
    await otherClient.createPost({channel_id: testChannel.id, message: 'random message no mention'});

    // * No desktop notification is received
    await channelsPage.sidebarLeft.assertItemUnread(testChannel.name);
    await expectNoNotification(pw, page);

    // # Another user posts a message with a mention
    const message = `random message with mention @${testUser.username}`;
    await otherClient.createPost({channel_id: testChannel.id, message});

    // * A desktop notification is received
    const notifications = await pw.waitForNotification(page);
    expect(notifications).toHaveLength(1);
    expect(notifications[0].title).toBe(testChannel.display_name);
    expect(notifications[0].body).toBe(`@${otherUser.username}: ${message}`);

    // * The notification badge is aligned to the right of the sidebar
    await expect(channelsPage.sidebarLeft.item(testChannel.name).locator('.badge')).toHaveCSS('margin', '0px 4px');
});
