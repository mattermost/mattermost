// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {postAs} from '../mark_as_unread/helpers';

import {setupCrt, threadItems} from './crt_helpers';

const messages = {
    ROOT: 'ROOT POST',
    REPLY1: 'REPLY 1',
    REPLY2: 'REPLY 2',
};

/**
 * Creates a team with an admin user (user1) and two other users in a channel, posts a root message as user1 and logs
 * user1 in on the channel.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, userClient, team, user, channel, others} = await setupCrt(pw, {otherUsers: 2, prefix: 'user'});
    const [user2, user3] = others;
    await adminClient.updateUserRoles(user.id, 'system_user system_admin');

    const rootPost = await postAs(pw, user, channel, messages.ROOT);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    return {adminClient, userClient, team, user1: user, user2, user3, channel, rootPost, channelsPage, page};
}

function markAllAsReadModal(page: Page) {
    return page.locator('#mark-all-threads-as-read-modal');
}

async function expectThreadItemUnread(page: Page, unread: boolean, activity: string) {
    const item = threadItems(page);
    await expect(item).toHaveCount(1);
    await expect(item.locator('.dot-unreads')).toHaveCount(unread ? 1 : 0);
    await expect(item.locator('.activity')).toHaveText(activity);
}

async function openThreadsWithFollowedUnreadThread(pw: PlaywrightExtended) {
    const data = await setup(pw);
    const {channelsPage, user2, channel, rootPost} = data;

    // * Verify the thread footer does not exist
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Post a reply as the other user
    await postAs(pw, user2, channel, messages.REPLY1, rootPost.id);
    await post.threadFooter.toHaveNReplies(1);

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    return {...data, post};
}

/**
 * @objective Verify clicking a post opens the thread in the RHS by default and no longer does once "Click to open
 * threads" is turned off in Display settings.
 */
test('MM-T4379 Display: Click to open threads', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, channel, rootPost, channelsPage, page} = await setup(pw);

    // # Click the root post
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await post.container.click();

    // * Verify the post is opened in the RHS
    await expect(page.locator(`#rhsPost_${rootPost.id}`)).toBeVisible();

    // # Close the RHS
    await channelsPage.sidebarRight.close();

    // # Open Settings > Display and turn off opening the thread in the RHS when clicked
    const settingsModal = await channelsPage.openSettings();
    const displaySettings = await settingsModal.openDisplayTab();
    await displaySettings.clickToReplyEditButton.click();
    await displaySettings.container.getByRole('radio', {name: 'Off', exact: true}).check();
    await displaySettings.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(displaySettings.container.locator('#click_to_replyDesc')).toHaveText('Off');
    await settingsModal.closeButton.click();

    // # Revisit the channel and click the root post
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const revisitedPost = await channelsPage.centerView.getPostById(rootPost.id);
    await revisitedPost.container.click();

    // * Verify the post is not opened in the RHS
    await expect(page.locator(`#rhsPost_${rootPost.id}`)).toHaveCount(0);
});

/**
 * @objective Verify deleting the root post of a followed thread removes the thread from the threads list.
 */
test('MM-T4445 CRT - Delete root post', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    // Cypress expected the thread to linger as "(message deleted)" until a reload; the webapp now drops it right away.
    const {userClient, rootPost, user2, channel, channelsPage, page} = await setup(pw);

    // * Verify the thread footer does not exist
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Post a reply as another user
    await postAs(pw, user2, channel, messages.REPLY1, rootPost.id);

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify there is a single thread item
    await expect(threadItems(page)).toHaveCount(1);

    // # Delete the thread root post
    await userClient.deletePost(rootPost.id);

    // * Verify the thread is removed from the list
    await expect(page.getByTestId('no-results-title')).toBeVisible();
    await expect(threadItems(page)).toHaveCount(0);

    // # Refresh the page
    await page.reload();

    // * Verify there is still no thread item
    await expect(page.getByTestId('no-results-title')).toBeVisible();
    await expect(threadItems(page)).toHaveCount(0);
});

/**
 * @objective Verify deleting the only reply of a followed thread removes the thread from the threads list.
 */
test('MM-T4446 CRT - Delete single reply post on a thread', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    // Cypress expected the thread to stay in the list until a reload; the webapp now drops a thread left with no replies.
    const {userClient, user1, rootPost, channel, channelsPage, page} = await setup(pw);

    // * Verify the thread footer does not exist
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Post a reply as the current user
    const replyPost1 = await postAs(pw, user1, channel, messages.REPLY1, rootPost.id);

    // # Visit global threads and open the thread
    await channelsPage.sidebarLeft.goToItem('threads');
    await expect(threadItems(page)).toHaveCount(1);
    await threadItems(page).first().click();

    // * Verify the reply is in the RHS
    await expect(page.locator(`#rhsPostMessageText_${replyPost1.id}`)).toContainText(messages.REPLY1);

    // # Delete the thread reply post
    await userClient.deletePost(replyPost1.id);

    // * Verify the thread is removed from the list
    await expect(page.getByTestId('no-results-title')).toBeVisible();
    await expect(threadItems(page)).toHaveCount(0);

    // * Verify the reply post is no longer shown
    await expect(page.locator(`#rhsPost_${replyPost1.id}`)).toHaveCount(0);

    // # Reload to re-render the UI
    await page.reload();

    // * Verify there is still no thread item
    await expect(page.getByTestId('no-results-title')).toBeVisible();
    await expect(threadItems(page)).toHaveCount(0);
});

/**
 * @objective Verify deleting a single reply of a thread with several replies updates the reply count and participants.
 */
test(
    'MM-T4447 CRT - Delete single reply post on a multi-reply thread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {adminClient, team, rootPost, user2, user3, channel, channelsPage, page} = await setup(pw);

        // * Verify the thread footer does not exist
        const post = await channelsPage.centerView.getPostById(rootPost.id);
        await expect(post.threadFooter.container).toHaveCount(0);

        // # Post two replies as two other users
        await postAs(pw, user2, channel, messages.REPLY1, rootPost.id);
        const replyPost2 = await postAs(pw, user3, channel, messages.REPLY2, rootPost.id);

        // * Verify the footer says '2 replies' and shows 2 participants
        await post.threadFooter.toHaveNReplies(2);
        await expect(post.threadFooter.avatarImages).toHaveCount(2);

        // # Visit global threads
        await channelsPage.sidebarLeft.goToItem('threads');

        // * Verify there is a single thread item with '2 replies' and 3 participants
        await expect(threadItems(page)).toHaveCount(1);
        await threadItems(page).first().click();
        await expect(threadItems(page).locator('.activity')).toHaveText('2 replies');
        await expect(threadItems(page).locator('.Avatar')).toHaveCount(3);

        // * Verify the second reply is in the RHS
        await expect(page.locator(`#rhsPost_${replyPost2.id}`)).toContainText(messages.REPLY2);

        // # Delete the second reply and reload to re-render the UI
        await adminClient.deletePost(replyPost2.id);
        await page.reload();

        // * Verify there is a single thread item with '1 reply' and 2 participants
        await expect(threadItems(page)).toHaveCount(1);
        await threadItems(page).first().click();
        await expect(threadItems(page).locator('.activity')).toHaveText('1 reply');
        await expect(threadItems(page).locator('.Avatar')).toHaveCount(2);

        // # Visit the channel
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the footer says '1 reply' and shows 1 participant
        const rootInChannel = await channelsPage.centerView.getPostById(rootPost.id);
        await rootInChannel.threadFooter.toHaveNReplies(1);
        await expect(rootInChannel.threadFooter.avatarImages).toHaveCount(1);
    },
);

/**
 * @objective Verify the "Mark all as read" button marks all threads as read after confirming the modal.
 */
test('MM-T4448_1 CRT - L16 - Use “Mark all as read” button', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {page} = await openThreadsWithFollowedUnreadThread(pw);

    // * Verify the unreads tab button has a blue dot (unread indicator)
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(1);

    // * Verify the single thread item is unread
    await expectThreadItemUnread(page, true, '1 new reply');

    // # Click the "Mark all as read" button
    await page.locator('#threads-list__mark-all-as-read').click();

    // * Verify the modal is open
    await expect(markAllAsReadModal(page)).toBeVisible();

    // # Click the confirm button
    await markAllAsReadModal(page).getByRole('button', {name: 'Mark all as read'}).click();

    // * Verify the modal is closed
    await expect(markAllAsReadModal(page)).toHaveCount(0);

    // * Verify the unreads tab button does NOT have a blue dot
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(0);

    // * Verify the single thread item is read
    await expectThreadItemUnread(page, false, '1 reply');

    // * Verify the RHS shows the correct view
    await expect(page.locator('.no-results__holder')).toContainText('Looks like you’re all caught up');
});

/**
 * @objective Verify cancelling, closing or dismissing with Escape the "Mark all as read" modal keeps the threads unread.
 */
test('MM-T4448_2 CRT - Cancel “Mark all as unread” modal', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {page} = await openThreadsWithFollowedUnreadThread(pw);
    const modal = markAllAsReadModal(page);

    // * Verify the unreads tab button has a blue dot and the thread item is unread
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(1);
    await expectThreadItemUnread(page, true, '1 new reply');

    // # Open the modal and click cancel
    await page.locator('#threads-list__mark-all-as-read').click();
    await expect(modal).toBeVisible();
    await modal.getByRole('button', {name: 'Cancel'}).click();

    // * Verify the modal is closed and the unreads tab button still has a blue dot
    await expect(modal).toHaveCount(0);
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(1);

    // # Open the modal again and click the close button
    await page.locator('#threads-list__mark-all-as-read').click();
    await expect(modal).toBeVisible();
    await modal.getByRole('button', {name: 'Close'}).click();

    // * Verify the modal is closed and the unreads tab button still has a blue dot
    await expect(modal).toHaveCount(0);
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(1);

    // # Open the modal again and press Escape
    await page.locator('#threads-list__mark-all-as-read').click();
    await expect(modal).toBeVisible();
    await page.keyboard.press('Escape');

    // * Verify the modal is closed and the unreads tab button still has a blue dot
    await expect(modal).toHaveCount(0);
    await expect(page.locator('#threads-list-unread-button .dot')).toHaveCount(1);

    // * Verify the thread item is still unread
    await expectThreadItemUnread(page, true, '1 new reply');

    // * Verify the RHS does not show the "all caught up" view
    await expect(page.locator('.no-results__holder')).not.toContainText('Looks like you’re all caught up');
});

/**
 * @objective Verify the threads list can be navigated with the arrow keys and typing moves focus to the reply box.
 */
test('CRT - Threads list keyboard navigation', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {user1, user2, channel, channelsPage, page} = await setup(pw);

    // # Post a few messages as the current user and reply to each one as another user to create followed threads
    const roots = [];
    const replies = [];
    for (let i = 1; i <= 3; i++) {
        const root = await postAs(pw, user1, channel, `${messages.ROOT}${i}`);
        roots.push(root);
        replies.push(await postAs(pw, user2, channel, `${messages.REPLY1}${i}`, root.id));
    }
    const [firstRoot, secondRoot, thirdRoot] = roots;
    const [firstReply, secondReply, thirdReply] = replies;

    // # Click on the Threads item in the sidebar
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify there are three threads in the list and no thread is selected
    await expect(threadItems(page)).toHaveCount(3);
    await expect(page.getByText('Catch up on your threads')).toBeVisible();

    const replyBox = page.locator('#reply_textbox');
    await expectThreadVisible(page, thirdRoot.id, thirdReply.id, false);

    // # Press the down arrow
    await page.keyboard.press('ArrowDown');

    // * Verify the third thread is visible since it is the most recent one and the reply box is not focused
    await expect(page.getByText('Catch up on your threads')).toHaveCount(0);
    await expectThreadVisible(page, thirdRoot.id, thirdReply.id);
    await expect(replyBox).not.toBeFocused();

    // # Press the down arrow again
    await page.keyboard.press('ArrowDown');

    // * Verify the second thread is visible and the reply box is not focused
    await expectThreadVisible(page, secondRoot.id, secondReply.id);
    await expect(replyBox).not.toBeFocused();

    // # Press the down arrow again
    await page.keyboard.press('ArrowDown');

    // * Verify the first thread is visible and the reply box is not focused
    await expectThreadVisible(page, firstRoot.id, firstReply.id);
    await expect(replyBox).not.toBeFocused();

    // # Press the up arrow
    await page.keyboard.press('ArrowUp');

    // * Verify the second thread is visible and the reply box is not focused
    await expectThreadVisible(page, secondRoot.id, secondReply.id);
    await expect(replyBox).not.toBeFocused();

    // # Type something
    await page.keyboard.type('something');

    // * Verify the reply box is focused and received the input
    await expect(replyBox).toBeFocused();
    await expect(replyBox).toContainText('something');

    // # Press the up arrow again
    await page.keyboard.press('ArrowUp');

    // * Verify the second thread is still visible because focus is now in the reply box
    await expectThreadVisible(page, secondRoot.id, secondReply.id);
});

async function expectThreadVisible(page: Page, rootId: string, replyId: string, visible = true) {
    if (visible) {
        await expect(page.locator(`#rhsPost_${rootId}`)).toBeVisible();
        await expect(page.locator(`#rhsPost_${replyId}`)).toBeVisible();
    } else {
        await expect(page.locator(`#rhsPost_${rootId}`)).toHaveCount(0);
    }
}
