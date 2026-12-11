// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    markPostUnread,
    scrollPostListAwayFromBottom,
    scrollPostListToBottom,
    seedPosts,
    setupToastChannel,
    toastCount,
    useWideViewport,
    waitForUnreadPosts,
} from './toast_helpers';

/**
 * @objective Verify a new-messages toast appears when posts arrive while the latest post is scrolled out of view.
 */
test(
    'MM-T1784_2 new messages toast shows the unread count when the bottom is not in view',
    {tag: '@toast'},
    async ({pw}) => {
        const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

        // # Open the channel and fill it so it can scroll, while staying at the bottom
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await seedPosts(otherClient, channel.id, 30, `${token}-old`);
        await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();

        // # Scroll up, then receive two more messages
        await scrollPostListAwayFromBottom(page);
        await seedPosts(otherClient, channel.id, 2, `${token}-new`);

        // * Verify the toast counts only the messages that arrived off-screen
        await channelsPage.centerView.toast.toBeVisible();
        await channelsPage.centerView.toast.toContainText(/(?:^|[^0-9])2 new messages/);
    },
);

/**
 * @objective Verify the new-messages toast keeps the jump icon on a phone and hides the desktop label and date.
 */
test('MM-T1784_3 new messages toast switches to the mobile layout', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Fill a channel, scroll up, and receive two messages on a wide viewport
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await seedPosts(otherClient, channel.id, 30, `${token}-old`);
    await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();
    await scrollPostListAwayFromBottom(page);
    await seedPosts(otherClient, channel.id, 2, `${token}-new`);

    // * Verify the desktop toast shows the jump label, the date, and dismiss
    const toast = channelsPage.centerView.toast;
    await toast.toBeVisible();
    await expect(toast.jump.getByRole('img', {name: 'Down Arrow Icon'})).toBeVisible();
    await expect(toast.container.getByText('Jump to new messages')).toBeVisible();
    await toast.toContainText(/(?:^|[^0-9])2 new messages/);
    await expect(toast.container.locator('time')).toBeVisible();
    await expect(channelsPage.centerView.container.getByTestId('dismissToast')).toBeVisible();

    // # Shrink to a phone width
    await page.setViewportSize({width: 375, height: 667});

    // * Verify the phone toast keeps the icon and dismiss, and drops the label and date
    await toast.toBeVisible();
    await expect(toast.jump.getByRole('img', {name: 'Down Arrow Icon'})).toBeVisible();
    await expect(toast.container.getByText('Jump to new messages')).toHaveCount(0);
    await toast.toContainText(/(?:^|[^0-9])2 new messages/);
    await expect(toast.container.locator('time')).toHaveCount(0);
    await expect(channelsPage.centerView.container.getByTestId('dismissToast')).toBeVisible();
});

/**
 * @objective Verify marking a post unread brings the new-messages toast back and later posts raise its count.
 */
test('MM-T1784_4 marking a channel as unread should reappear new message toast', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
    const posts = await seedPosts(otherClient, channel.id, 30, token);

    // # Read the channel on a short viewport, then leave the bottom
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await scrollPostListToBottom(page);
    await channelsPage.centerView.toast.notToBeVisible();
    await scrollPostListAwayFromBottom(page);

    // # Mark an older post unread, then leave and return
    await markPostUnread(channelsPage, posts[0].id);
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();
    await scrollPostListAwayFromBottom(page);

    // * Verify the toast is back with the same count
    await channelsPage.centerView.toast.toBeVisible();
    await expect.poll(() => toastCount(channelsPage.centerView.toast.container)).toBe(30);

    // # Post two more messages while the bottom stays out of view
    await otherClient.createPost({channel_id: channel.id, message: `${token}-extra-00`});

    // * Verify the count increments for each new message
    await expect.poll(() => toastCount(channelsPage.centerView.toast.container)).toBe(31);
    await otherClient.createPost({channel_id: channel.id, message: `${token}-extra-01`});
    await expect.poll(() => toastCount(channelsPage.centerView.toast.container)).toBe(32);
});

/**
 * @objective Verify Jump to recents dismisses the unread toast, and Jump to new messages yields once the bottom is read.
 */
test('MM-T1786 Dismissing the toast using Jump to', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, userClient, otherClient, token} = await setupToastChannel(pw);

    // # Read the channel, leave it, then receive a page of messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    await seedPosts(otherClient, channel.id, 30, token, 'unread line '.repeat(6));
    await waitForUnreadPosts(userClient, channel.id, user.id, 30);

    // # Open the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    // * Verify the unread toast offers Jump to recents, then follow it
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText('Jump to recents');
    await channelsPage.centerView.toast.toContainText(/(?:^|[^0-9])30 new messages/);
    await channelsPage.centerView.toast.clickJump();

    // * Verify the toast closes at the latest post
    await channelsPage.centerView.toast.notToBeVisible();
    await expect(channelsPage.centerView.postViews.getByText(`${token}-29`)).toBeVisible();

    // # Scroll up and receive two more messages
    await scrollPostListAwayFromBottom(page);
    await seedPosts(otherClient, channel.id, 2, `${token}-live`);

    // * Verify the toast now offers Jump to new messages
    await channelsPage.centerView.toast.toBeVisible();
    await expect(channelsPage.centerView.toast.container.getByText('Jump to new messages')).toBeVisible();

    // # Read to the bottom
    await scrollPostListToBottom(page);

    // * Verify the toast closes again
    await channelsPage.centerView.toast.notToBeVisible();
});
