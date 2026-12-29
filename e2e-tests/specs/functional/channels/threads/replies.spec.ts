// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {postAs} from '../mark_as_unread/helpers';

import {setupCrt, threadItems} from './crt_helpers';

/**
 * @objective Verify the number of replies and participants shown in the thread footer and in the threads list as
 * different users reply to a thread.
 */
test('MM-T4142 should show number of replies in thread', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, user, channel, others} = await setupCrt(pw);
    const otherUser = others[0];
    const rootPost = await postAs(pw, otherUser, channel, 'Root post');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Verify the thread footer does not exist
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Post a reply as the current user
    await postAs(pw, user, channel, 'reply to root post', rootPost.id);

    // * Verify the footer says '1 reply' and shows 1 participant
    await post.threadFooter.toHaveNReplies(1);
    await expect(post.threadFooter.avatarImages).toHaveCount(1);

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify the sole thread item says '1 reply'
    await expect(threadItems(page)).toHaveCount(1);
    await expect(threadItems(page).locator('.activity')).toHaveText('1 reply');

    // # Visit the channel and post another reply as the current user
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await postAs(pw, user, channel, 'another reply!', rootPost.id);

    // * Verify the footer says '2 replies' and still shows 1 participant
    await post.threadFooter.toHaveNReplies(2);
    await expect(post.threadFooter.avatarImages).toHaveCount(1);

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify the sole thread item says '2 replies'
    await expect(threadItems(page).locator('.activity')).toHaveText('2 replies');

    // # Visit the channel and post another reply as the other user
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await postAs(pw, otherUser, channel, 'other reply!', rootPost.id);

    // * Verify the footer says '3 replies' and shows 2 participants
    await post.threadFooter.toHaveNReplies(3);
    await expect(post.threadFooter.avatarImages).toHaveCount(2);

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify the sole thread item says '1 new reply'
    await expect(threadItems(page).locator('.activity')).toHaveText('1 new reply');
});

/**
 * @objective Verify the profile popover opens when clicking a participant avatar in the thread footer and in the
 * threads list.
 */
test('MM-T4646 should open popover when avatar is clicked', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, user, channel, others} = await setupCrt(pw);
    const otherUser = others[0];
    const rootPost = await postAs(pw, otherUser, channel, 'Root post for clicking avatar');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a reply as the current user and another as the other user
    await postAs(pw, user, channel, 'reply!', rootPost.id);
    await postAs(pw, otherUser, channel, 'another reply!', rootPost.id);

    // # Click the first avatar in the thread footer
    const post = await channelsPage.centerView.getPostById(rootPost.id);
    await post.threadFooter.toHaveNReplies(2);
    await post.threadFooter.container.locator('.Avatars button').first().click();

    // * Verify the profile popover is visible and closes on Escape
    await expect(channelsPage.userProfilePopover.container).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(channelsPage.userProfilePopover.container).not.toBeVisible();

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // # Click the first avatar of the thread item
    await threadItems(page).locator('.activity .Avatars button').first().click();

    // * Verify the profile popover is visible
    await expect(channelsPage.userProfilePopover.container).toBeVisible();
});

/**
 * @objective Verify reacting with "+:+1:" in a reply box reacts to the root post without creating a thread.
 */
test('MM-T4143 Emoji reaction - type +:+1:', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, user, channel} = await setupCrt(pw, {otherUsers: 0});

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Create a root post
    await channelsPage.postMessage('Hello!');
    const post = await channelsPage.getLastPost();

    // # Click on the post to open the thread in the RHS
    await post.container.click();
    await channelsPage.sidebarRight.toBeVisible();

    // # Type "+:+1:" in the comment box to react to the post with a thumbs-up and post
    await channelsPage.sidebarRight.postMessage('+:+1:');

    // * Verify the thumbs-up reaction is displayed on the post
    await expect(post.container.getByLabel('reactions')).toBeVisible();
    await expect(post.container.getByRole('button', {name: /reacted with :\+1:/i})).toBeVisible();

    // * Verify reacting to a root post does not create a thread (no thread footer)
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Close the RHS
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify the reply box stays visible and scrolled into view after pasting a long text in a thread with an
 * unread new messages line.
 */
test(
    'MM-T5413 should auto-scroll to bottom upon pasting long text in reply',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post as the current user and many replies as the other user so the new messages line is pushed up
        const root = await postAs(pw, user, channel, 'Another interesting post,');
        for (let i = 0; i < 20; i++) {
            await postAs(pw, others[0], channel, `Reply ${i}`, root.id);
        }

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Click the root post
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();

        // * Verify the RHS opens and the editor's actions are visible
        const sendButton = channelsPage.sidebarRight.container.getByTestId('SendMessageButton');
        await expect(sendButton).toBeVisible();

        // # Close the RHS and open the thread again
        await channelsPage.sidebarRight.close();
        await post.container.click();

        // # Paste a long text into the RHS textbox
        const text = 'word '.repeat(2000);
        await channelsPage.sidebarRight.container.getByTestId('reply_textbox').fill(text);

        // * Verify the editor's actions are still visible
        await expect(sendButton).toBeVisible();
        await expect(sendButton).toBeInViewport();
    },
);
