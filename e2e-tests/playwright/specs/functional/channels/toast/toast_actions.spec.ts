// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    expectSeparatorAbove,
    expectSeparatorBetween,
    markPostUnread,
    scrollPostListAwayFromBottom,
    scrollPostListSlightlyUp,
    scrollPostListToBottom,
    scrollUntilChannelIntro,
    seedPosts,
    setupToastChannel,
    toastCount,
    useWideViewport,
    waitForPostsInClient,
} from './toast_helpers';

/**
 * @objective Verify the unread toast closes after the reader scrolls to the latest post.
 */
test('Unread messages toast disappears when scrolled to the bottom', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Read the channel, leave it, then receive a page of messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.toBeVisible();
    // Tall bodies so 30 unreads cannot all fit; otherwise atBottom stays true and no toast mounts.
    const posts = await seedPosts(otherClient, channel.id, 30, token, 'unread line '.repeat(6));
    await waitForPostsInClient(page, posts);

    // # Open the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    // * Verify the unread toast is shown
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/30 new messages/);

    // # Scroll to the latest post
    await scrollPostListToBottom(page);

    // * Verify the toast closes
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify Jump on the new-messages toast scrolls to the new-messages line.
 */
test('New message toast jumps to the new messages line', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Fill the channel, then leave the bottom before more messages arrive
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await seedPosts(otherClient, channel.id, 30, `${token}-old`);
    await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();
    await scrollPostListAwayFromBottom(page);
    await seedPosts(otherClient, channel.id, 4, `${token}-new`);

    // * Verify the new-messages line is not on screen yet
    await channelsPage.centerView.toast.toBeVisible();
    await expect(channelsPage.centerView.notificationSeparator).not.toBeInViewport();

    // # Jump from the toast
    await channelsPage.centerView.toast.clickJump();

    // * Verify the new-messages line is in the viewport
    await channelsPage.centerView.toHaveNewMessagesSeparator();
    await expect(channelsPage.centerView.notificationSeparator).toBeInViewport();
});

/**
 * @objective Verify the toast dismiss control removes the new-messages toast.
 */
test('New message toast is removed when the dismiss button is clicked', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Scroll up, then receive a message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await seedPosts(otherClient, channel.id, 30, `${token}-old`);
    await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();
    await scrollPostListAwayFromBottom(page);
    await otherClient.createPost({channel_id: channel.id, message: `${token}-live`});

    // * Verify the toast is shown
    await channelsPage.centerView.toast.toBeVisible();

    // # Dismiss it
    await channelsPage.centerView.container.getByTestId('dismissToast').click();

    // * Verify the toast is gone
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify dismissing the toast starts the next new-message count at one.
 */
test('New message count resets when the toast is dismissed', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Scroll up and receive one message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await seedPosts(otherClient, channel.id, 30, `${token}-old`);
    await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();
    await scrollPostListAwayFromBottom(page);
    await otherClient.createPost({channel_id: channel.id, message: `${token}-first`});

    // * Verify the toast counts that message
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/1 new message/);

    // # Dismiss the toast, then receive another message
    await channelsPage.centerView.container.getByTestId('dismissToast').click();
    await channelsPage.centerView.toast.notToBeVisible();
    await otherClient.createPost({channel_id: channel.id, message: `${token}-second`});

    // * Verify the next toast starts again at one
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/1 new message/);
});

/**
 * @objective Verify leaving and returning to a channel with unread posts shows the toast until it is dismissed.
 */
test('Returning to a channel with unreads shows the unread toast', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Visit the channel, leave it, then let another user post a page of messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    const posts = await seedPosts(otherClient, channel.id, 30, token, 'unread line '.repeat(6));
    await waitForPostsInClient(page, posts);

    // # Return to the channel, which opens above the latest post
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    // * Verify the unread toast is shown
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/30 new messages/);

    // # Dismiss the toast
    await channelsPage.centerView.container.getByTestId('dismissToast').click();

    // * Verify the toast is gone
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify the new-messages line stays above the latest post when more messages arrive while scrolled up.
 */
test('New message line moves down when newer messages arrive while scrolled up', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
    const first = `${token}-post1`;
    const second = `${token}-post2`;

    // # Read to the bottom, then receive one message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    // Tall bodies so 30 posts overflow; scrollPostListSlightlyUp needs distance-from-bottom > 100.
    await seedPosts(otherClient, channel.id, 30, `${token}-old`, 'unread line '.repeat(6));
    await expect(channelsPage.centerView.postViews.getByText(`${token}-old-29`)).toBeVisible();
    await scrollPostListToBottom(page);
    await scrollPostListSlightlyUp(page);
    await otherClient.createPost({channel_id: channel.id, message: first});

    // * Verify the new-messages line sits above that post
    await expectSeparatorAbove(page, first);

    // # Scroll up a little and receive another message
    await scrollPostListSlightlyUp(page);
    await otherClient.createPost({channel_id: channel.id, message: second});

    // * Verify the line moved below the first post and above the newer one
    await expectSeparatorBetween(page, first, second);
});

/**
 * @objective Verify marking an older post unread shows the toast, and marking a post at the bottom does not.
 */
test('MM-T1785 Toast when marking a post as unread', {tag: '@toast'}, async ({pw}) => {
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Fill the channel and read to the bottom
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const posts = await seedPosts(otherClient, channel.id, 30, token);
    await expect(channelsPage.centerView.postViews.getByText(`${token}-29`)).toBeVisible();
    await scrollPostListToBottom(page);
    await channelsPage.centerView.toast.notToBeVisible();

    // # Leave the bottom and mark an early post unread
    await scrollPostListAwayFromBottom(page);
    await markPostUnread(channelsPage, posts[0].id);

    // * Verify the toast appears
    await channelsPage.centerView.toast.toBeVisible();
    await channelsPage.centerView.toast.toContainText(/new messages/);

    // # Return to the bottom and mark a post that is already in view unread
    await scrollPostListToBottom(page);
    await channelsPage.centerView.toast.notToBeVisible();
    await markPostUnread(channelsPage, posts[posts.length - 2].id);

    // * Verify no toast appears while the bottom stays in view
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify a couple of new messages that already fit on screen do not show a toast, including after scrolling to the top.
 */
test(
    'MM-T1787 Toast does not appear when all new messages are visible without scrolling',
    {tag: '@toast'},
    async ({pw}) => {
        const {user, team, channel, otherClient, token} = await setupToastChannel(pw);
        await seedPosts(otherClient, channel.id, 30, `${token}-old`);

        // # Read every message, leave, and receive two short messages
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await scrollPostListToBottom(page);
        await channelsPage.centerView.toast.notToBeVisible();
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.toBeVisible();
        await seedPosts(otherClient, channel.id, 2, `${token}-new`);

        // # Return to the channel
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.toBeVisible();

        // * Verify the two new messages are on screen and no toast is shown
        await expect(channelsPage.centerView.postViews.getByText(`${token}-new-01`)).toBeVisible();
        await channelsPage.centerView.toast.notToBeVisible();

        // # Scroll to the beginning of the channel
        await scrollUntilChannelIntro(page);

        // * Verify the channel loaded from the beginning and the toast stays hidden
        await expect(page.locator('#channelIntro')).toContainText('This is the start of');
        await channelsPage.centerView.toast.notToBeVisible();
    },
);

/**
 * @objective Verify the unread toast count rises as more messages arrive while the reader is not at the bottom.
 */
test('MM-T1788 Toast count', {tag: '@toast'}, async ({pw}) => {
    const initialCount = 30;
    const {user, team, channel, otherClient, token} = await setupToastChannel(pw);

    // # Read the channel, leave it, then receive the unread messages
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await useWideViewport(page);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');
    await page.setViewportSize({width: 1280, height: 640});
    const posts = await seedPosts(otherClient, channel.id, initialCount, token, 'unread line '.repeat(6));
    await waitForPostsInClient(page, posts);

    // # Open the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();

    // * Verify the toast starts at that count
    await channelsPage.centerView.toast.toBeVisible();
    await expect.poll(() => toastCount(channelsPage.centerView.toast.container)).toBe(initialCount);

    // # Add ten messages one at a time
    for (let i = 0; i < 10; i++) {
        await otherClient.createPost({
            channel_id: channel.id,
            message: `${token}-more-${String(i).padStart(2, '0')}`,
        });

        // * Verify the toast count includes each new message
        await expect.poll(() => toastCount(channelsPage.centerView.toast.container)).toBe(initialCount + i + 1);
    }
});
