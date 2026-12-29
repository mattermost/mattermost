// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {markAsUnreadFromMenu, postAs} from '../mark_as_unread/helpers';

import {setupCrt, threadItems} from './crt_helpers';

/**
 * @objective Verify a thread is followed after replying to it, and the follow state is shown in the footer, the RHS
 * header and the Threads view.
 */
test('MM-T4141_1 should follow a thread after replying', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {team, user, channel, others} = await setupCrt(pw);

    // # Post a message as the other user
    const root = await postAs(pw, others[0], channel, 'Root post,');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Verify the thread footer is not visible
    const post = await channelsPage.centerView.getPostById(root.id);
    await expect(post.threadFooter.container).toHaveCount(0);

    // # Click on the post to open the RHS
    await post.container.click();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify the RHS header button says Follow as the current user is not following
    const rhsFollowButton = channelsPage.sidebarRight.container.locator('.FollowButton');
    await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Follow');

    // # Post a reply as the current user
    await channelsPage.sidebarRight.postMessage('Reply!');

    // * Verify the thread footer exists now and its button says Following
    await expect(post.threadFooter.container).toBeVisible();
    await expect(post.threadFooter.container.locator('.FollowButton')).toHaveText('Following');

    // * Verify the RHS header button now says Following
    await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Following');

    // # Visit global threads
    await channelsPage.sidebarLeft.goToItem('threads');

    // * Verify there is a thread
    await expect(threadItems(page)).toHaveCount(1);
});

/**
 * @objective Verify a thread is followed after marking one of its replies as unread.
 */
test(
    'MM-T4141_2 should follow a thread after marking it as unread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post and a self reply as the other user
        const root = await postAs(pw, others[0], channel, 'Another interesting post,');
        const reply = await postAs(pw, others[0], channel, 'Self reply!', root.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the thread footer is visible and its button says Follow
        const post = await channelsPage.centerView.getPostById(root.id);
        await expect(post.threadFooter.container).toBeVisible();
        await expect(post.threadFooter.container.locator('.FollowButton')).toHaveText('Follow');

        // # Click on the root post to open the thread
        await post.container.click();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the RHS header button says Follow
        const rhsFollowButton = channelsPage.sidebarRight.container.locator('.FollowButton');
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Follow');

        // # Mark the reply as unread from its menu in the RHS
        await markAsUnreadFromMenu(channelsPage, reply.id, true);

        // * Verify the RHS header button says Following
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Following');

        // * Verify the thread footer button says Following
        await expect(post.threadFooter.container.locator('.FollowButton')).toHaveText('Following');

        // # Visit global threads
        await channelsPage.sidebarLeft.goToItem('threads');

        // * Verify the thread is in the list (each test has its own user, so it is the only one)
        await expect(threadItems(page)).toHaveCount(1);
    },
);

/**
 * @objective Verify clicking "Following" in the thread footer unfollows the thread.
 */
test(
    'MM-T4141_3 clicking "Following" button in the footer should unfollow the thread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post as the other user and reply as the current user, who follows the thread
        const root = await postAs(pw, others[0], channel, 'Another interesting post,');
        await postAs(pw, user, channel, 'Self reply!', root.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the thread
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the RHS header button says Following
        const rhsFollowButton = channelsPage.sidebarRight.container.locator('.FollowButton');
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Following');

        // * Verify the thread footer exists and its button says Following
        const footerFollowButton = post.threadFooter.container.locator('.FollowButton');
        await expect(post.threadFooter.container).toBeVisible();
        await expect(footerFollowButton).toHaveText('Following');

        // # Click the thread footer Following button
        await footerFollowButton.click();

        // * Verify the thread footer button says Follow
        await expect(footerFollowButton).toHaveText('Follow');

        // * Verify the RHS header button says Follow
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Follow');

        // # Close the RHS
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify clicking "Follow" in the thread footer follows the thread.
 */
test(
    'MM-T4141_4 clicking "Follow" button in the footer should follow the thread',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        const {team, user, channel, others} = await setupCrt(pw);

        // # Post a root post and a self reply as the other user
        const root = await postAs(pw, others[0], channel, 'Another interesting post,');
        await postAs(pw, others[0], channel, 'Self reply!', root.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the thread
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.container.click();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the RHS header button says Follow
        const rhsFollowButton = channelsPage.sidebarRight.container.locator('.FollowButton');
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Follow');

        // * Verify the thread footer exists and its button says Follow
        const footerFollowButton = post.threadFooter.container.locator('.FollowButton');
        await expect(post.threadFooter.container).toBeVisible();
        await expect(footerFollowButton).toHaveText('Follow');

        // # Click the thread footer Follow button
        await footerFollowButton.click();

        // * Verify the thread footer button says Following
        await expect(footerFollowButton).toHaveText('Following');

        // * Verify the RHS header button says Following
        await expect(rhsFollowButton).toHaveAttribute('aria-label', 'Following');

        // # Close the RHS
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify search guidance is shown at the end of the threads list after scroll loading, and not in the
 * Unreads list.
 */
test(
    'MM-T4682 should show search guidance at the end of the list after scroll loading',
    {tag: '@collapsed_reply_threads'},
    async ({pw}) => {
        test.slow();

        const {team, user, channel, others} = await setupCrt(pw);

        // # Create more than 25 threads so scroll loading is used in the Threads list
        let lastRootId = '';
        for (let i = 1; i <= 30; i++) {
            const root = await postAs(pw, others[0], channel, `Another interesting post ${i}`);
            await postAs(pw, user, channel, `Another reply ${i}!`, root.id);
            lastRootId = root.id;
        }

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the last thread and mark it as unread
        const lastRoot = await channelsPage.centerView.getPostById(lastRootId);
        await lastRoot.container.click();
        await channelsPage.sidebarRight.toBeVisible();
        await markAsUnreadFromMenu(channelsPage, lastRootId, true);

        // # Go to the threads list
        await channelsPage.sidebarLeft.goToItem('threads');
        const threadList = page.locator('.ThreadList');
        const guidance = threadList.locator('.no-results__wrapper');

        // # Scroll load the threads list to reach the end
        await expect(async () => {
            await threadList.locator('.virtualized-thread-list').evaluate((el) => el.scrollTo(0, el.scrollHeight));
            await expect(guidance).toBeVisible({timeout: 2000});
        }).toPass({timeout: 30000});

        // * Verify the search guidance, with its title, subtitle and shortcut keys, is shown at the end of the list
        await expect(guidance.getByText('That’s the end of the list')).toBeVisible();
        const subtitle = guidance.getByText('If you’re looking for older conversations, try searching with ');
        await expect(subtitle).toBeVisible();
        await expect(subtitle.getByText(/^(⌘|Ctrl)$/)).toBeVisible();
        await expect(subtitle.getByText('Shift', {exact: true})).toBeVisible();
        await expect(subtitle.getByText('F', {exact: true})).toBeVisible();

        // # Click the Unreads tab
        await threadList.getByRole('tab', {name: /Unreads/}).click();

        // * Verify the search guidance is not shown at the end of the Unreads list
        await expect(guidance).toHaveCount(0);
    },
);
