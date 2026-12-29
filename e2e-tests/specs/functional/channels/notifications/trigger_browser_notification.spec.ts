// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {expectNoNotification} from './desktop_notification_support';

const TEST_NOTIFICATION_MESSAGE = 'If you received this test notification, it worked!';

/**
 * Logs in a new user, opens off-topic and opens the Notifications tab of the Settings modal.
 */
async function openNotificationsSettings(pw: PlaywrightExtended) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    return {channelsPage, page, team};
}

async function sendTestNotification(channelsPage: ChannelsPage) {
    const settingsModal = await channelsPage.globalHeader.openSettings();
    const notificationsSettings = await settingsModal.openNotificationsTab();

    await notificationsSettings.testNotificationButton.scrollIntoViewIfNeeded();
    await expect(settingsModal.container.getByText('Troubleshooting notifications')).toBeVisible();
    await expect(notificationsSettings.troubleshootingDocsButton).toBeVisible();
    await notificationsSettings.testNotificationButton.click();

    return settingsModal;
}

async function verifySystemBotMessageReceived(channelsPage: ChannelsPage) {
    const unreadMentions = channelsPage.sidebarLeft.unreadMentionsBadge('system-bot');
    await expect(unreadMentions).toHaveText('1');

    await channelsPage.sidebarLeft.goToItem('system-bot');
    await expect(unreadMentions).not.toBeVisible();

    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByTestId('post-message-text')).toHaveText(TEST_NOTIFICATION_MESSAGE);
}

/**
 * @objective Verify a browser notification is shown when the test notification is sent and browser notifications are allowed.
 */
test(
    'MM-T5631_1 should be able to receive notification when notifications are enabled on the browser',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page} = await openNotificationsSettings(pw);
        await pw.stubNotification(page, 'granted');

        // # Send a test notification from the Notifications settings
        const settingsModal = await sendTestNotification(channelsPage);

        // * A browser notification is received from the system bot
        const notifications = await pw.waitForNotification(page);
        expect(notifications).toHaveLength(1);
        expect(notifications[0].title).toBe('Direct Message');
        expect(notifications[0].body).toBe(`@@system-bot: ${TEST_NOTIFICATION_MESSAGE}`);
        // * The tag is an opaque post id, never the notification text
        expect(notifications[0].tag).toMatch(/^[a-z0-9]{26}$/);
        expect(notifications[0].requireInteraction).toBe(false);
        expect(notifications[0].silent).toBe(false);

        await settingsModal.close();

        // * The user still receives a message from the system bot
        await verifySystemBotMessageReceived(channelsPage);
    },
);

/**
 * @objective Verify no browser notification is shown for the test notification when browser notifications are denied, while the system bot message is still delivered.
 */
test(
    'MM-T5631_2 should not be able to receive notification when notifications are denied on the browser',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page} = await openNotificationsSettings(pw);
        await pw.stubNotification(page, 'denied');

        // # Send a test notification from the Notifications settings
        const settingsModal = await sendTestNotification(channelsPage);
        await settingsModal.close();

        // * The user still receives a message from the system bot
        await verifySystemBotMessageReceived(channelsPage);

        // * The Notification constructor was not called
        await expectNoNotification(pw, page);
    },
);

/**
 * @objective Verify no browser notification is shown for the test notification when the browser permission is still undecided, while the system bot message is still delivered.
 */
test(
    'MM-T5631_3 should not trigger notification when permission is default (no decision made)',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page} = await openNotificationsSettings(pw);
        await pw.stubNotification(page, 'default');

        // # Send a test notification from the Notifications settings
        const settingsModal = await sendTestNotification(channelsPage);
        await settingsModal.close();

        // * The user still receives a message from the system bot
        await verifySystemBotMessageReceived(channelsPage);

        // * The Notification constructor was not called
        await expectNoNotification(pw, page);
    },
);

/**
 * @objective Verify the test notification does not break when the operating system suppresses the notification pop-up (simulating macOS Focus Mode).
 */
test(
    'MM-T5631_4 should not show notification when Focus Mode is enabled (simulating no notification pop-up)',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page} = await openNotificationsSettings(pw);
        await pw.stubNotification(page, 'granted');

        // # Simulate Focus Mode by replacing the Notification constructor with one that shows nothing
        await page.evaluate(() => {
            const state = window as unknown as {suppressedNotificationCalls: number};
            state.suppressedNotificationCalls = 0;
            const suppressed = function SuppressedNotification() {
                // Count the request but create nothing, as the operating system does in Focus Mode
                state.suppressedNotificationCalls++;
            } as unknown as typeof Notification;
            Object.defineProperties(suppressed, {
                permission: {get: () => 'granted'},
                requestPermission: {value: () => Promise.resolve('granted')},
            });
            window.Notification = suppressed;
        });

        // # Send a test notification from the Notifications settings
        const settingsModal = await sendTestNotification(channelsPage);
        await settingsModal.close();

        // * The user still receives a message from the system bot
        await verifySystemBotMessageReceived(channelsPage);

        // * The app requested the notification but none was displayed
        await expect
            .poll(() =>
                page.evaluate(
                    () => (window as unknown as {suppressedNotificationCalls: number}).suppressedNotificationCalls,
                ),
            )
            .toBe(1);
        await expectNoNotification(pw, page);
    },
);

/**
 * @objective Verify the test notification message is still delivered when the user set both the global and channel notification preferences to nothing.
 */
test(
    'should still receive a test notification when user has set Global and Channel Notification preference to Nothing',
    {tag: '@notifications'},
    async ({pw}) => {
        const {channelsPage, page} = await openNotificationsSettings(pw);
        await pw.stubNotification(page, 'default');

        // # Mute the channel
        const channelMenu = await channelsPage.openChannelMenu();
        await expect(channelMenu.muteToggle).toHaveText(/Mute/);
        await channelMenu.muteToggle.click();

        // # Set the global desktop notification preference to Nothing
        const settingsModal = await channelsPage.globalHeader.openSettings();
        const notificationsSettings = await settingsModal.openNotificationsTab();
        await notificationsSettings.desktopAndMobileEditButton.click();
        await settingsModal.container
            .locator('#sendDesktopNotificationsSection')
            .getByRole('radio')
            .last()
            .check({force: true});
        await notificationsSettings.save();
        await settingsModal.close();

        // # Send a test notification from the Notifications settings
        const reopenedSettings = await sendTestNotification(channelsPage);
        await reopenedSettings.close();

        // * The Notification constructor was not called
        await expectNoNotification(pw, page);

        // * The user still receives a message from the system bot
        await verifySystemBotMessageReceived(channelsPage);
    },
);
