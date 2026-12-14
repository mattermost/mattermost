// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightClient4} from '@mattermost/playwright-lib';

import {
    markPostUnread,
    postList,
    scrollPostListAwayFromBottom,
    scrollUntilNotificationSeparator,
    seedPosts,
    setupToastChannel,
    waitForPostsInClient,
} from './toast_helpers';

async function preferNewestUnread(userId: string, userClient: PlaywrightClient4) {
    await userClient.savePreferences(userId, [
        {
            user_id: userId,
            category: 'advanced_settings',
            name: 'unread_scroll_position',
            value: 'start_from_newest',
        },
    ]);
}

/**
 * @objective Verify the bottom-start unread toast hides once the new-messages line is scrolled into view.
 */
test(
    'MM-T4873_1 Unread with bottom start toast disappears at the new messages indicator',
    {tag: '@toast'},
    async ({pw}) => {
        const {user, team, userClient, channel, otherClient, token} = await setupToastChannel(pw, 'bottom');
        await preferNewestUnread(user.id, userClient);

        // # Load the channel once, leave it, then receive a page of messages
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await expect(postList(channelsPage.page)).toBeVisible();
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
        await channelsPage.page.setViewportSize({width: 1280, height: 640});
        const posts = await seedPosts(otherClient, channel.id, 30, token, 'unread line '.repeat(8));
        await waitForPostsInClient(channelsPage.page, posts);

        // # Return, starting from the newest post
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.toBeVisible();

        // * Verify the newest message and the unread toast are shown
        await expect(channelsPage.centerView.postViews.getByText(`${token}-29`)).toBeVisible();
        await channelsPage.centerView.toast.toBeVisible();
        await channelsPage.centerView.toast.toContainText('Jump to unreads');
        await channelsPage.centerView.toast.toContainText(/new messages/);

        // # Scroll to the new-messages line
        await scrollUntilNotificationSeparator(channelsPage.page);

        // * Verify the toast closes
        await channelsPage.centerView.toast.notToBeVisible();
    },
);

/**
 * @objective Verify the bottom-start unread toast jumps to the new-messages line.
 */
test('MM-T4873_2 Unread with bottom start toast jumps to the new messages indicator', {tag: '@toast'}, async ({pw}) => {
    const {user, team, userClient, channel, otherClient, token} = await setupToastChannel(pw, 'bottom');
    await preferNewestUnread(user.id, userClient);

    // # Load the channel once, leave it, then receive a page of messages
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await expect(postList(channelsPage.page)).toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    await channelsPage.page.setViewportSize({width: 1280, height: 640});
    const posts = await seedPosts(otherClient, channel.id, 30, token, 'unread line '.repeat(8));
    await waitForPostsInClient(channelsPage.page, posts);

    // # Return
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    // * Verify the unread toast is shown
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText('Jump to unreads');
    await channelsPage.centerView.toast.toContainText(/new messages/);

    // # Jump from the toast
    await channelsPage.centerView.toast.clickJump();

    // * Verify the toast closes on the new-messages line
    await channelsPage.centerView.toast.notToBeVisible();
    await channelsPage.centerView.toHaveNewMessagesSeparator();
    await expect(channelsPage.centerView.notificationSeparator).toBeInViewport();
});

/**
 * @objective Verify marking a post unread shows the bottom-start toast, and jumping from it reveals that post.
 */
test(
    'MM-T4873_3 Unread with bottom start toast is shown when a post is marked unread',
    {tag: '@toast'},
    async ({pw}) => {
        const {user, team, userClient, channel, otherClient, token} = await setupToastChannel(pw, 'bottom');
        await preferNewestUnread(user.id, userClient);

        // # Read a page of messages, then scroll to the oldest one
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const posts = await seedPosts(otherClient, channel.id, 30, token);
        await expect(channelsPage.centerView.postViews.getByText(`${token}-29`)).toBeVisible();
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.toBeVisible();
        await scrollPostListAwayFromBottom(page);

        // # Mark the oldest post unread
        await markPostUnread(channelsPage, posts[0].id);

        // * Verify the toast appears immediately
        await channelsPage.centerView.toast.toBeVisible();
        await channelsPage.centerView.toast.toContainText(/30 new messages/);

        // # Leave and return
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.toBeVisible();

        // * Verify the toast is still shown
        await channelsPage.centerView.toast.toBeVisible();
        await channelsPage.centerView.toast.toContainText(/30 new messages/);

        // # Jump from the toast
        await channelsPage.centerView.toast.clickJump();

        // * Verify the marked post and the new-messages line are on screen
        await expect(channelsPage.centerView.postViews.getByText(`${token}-00`)).toBeVisible();
        await channelsPage.centerView.toHaveNewMessagesSeparator();
        await expect(channelsPage.centerView.notificationSeparator).toBeInViewport();
    },
);
