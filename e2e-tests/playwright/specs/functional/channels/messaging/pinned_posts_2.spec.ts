// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify unpinning a post from its reply sidebar removes the badge in the center channel and leaves pinned messages empty.
 */
test('MM-T2173 Un-pinning a post from reply RHS also removes badge in center', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage} = await openFreshChannel(pw, 'Unpin RHS');

    // # Pin a post and open it in the reply sidebar
    await channelsPage.postMessage('Hello');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await pin(channelsPage, post);
    await post.reply();
    const rhsPost = await channelsPage.sidebarRight.getPostById(postId);

    // * Verify the pinned badge is in the sidebar and the center channel
    await expect(rhsPost.container.locator('.post-pre-header')).toHaveText('Pinned');
    await expect(post.container.locator('.post-pre-header')).toHaveText('Pinned');

    // # Unpin from the reply sidebar
    await unpin(channelsPage, rhsPost);

    // * Verify both badges are gone and pinned messages is empty
    await expect(rhsPost.container.locator('.post-pre-header')).toHaveCount(0);
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
    await openPinned(channelsPage);
    await expect(channelsPage.searchResultsPanel.container.getByTestId('no-results-title')).toHaveText(
        'No pinned messages yet',
    );
});

/**
 * @objective Verify the pinned messages list follows the channel shown in the center.
 */
test('MM-T2174 Switching channels in center also changes pinned messages RHS', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage, channel} = await openFreshChannel(pw, 'Pin Switch');

    // # Pin a post and open pinned messages
    await channelsPage.postMessage(`pinned ${pw.random.id()}`);
    const post = await channelsPage.getLastPost();
    await pin(channelsPage, post);
    await channelsPage.centerView.header.openPinnedMessages();

    // * Verify this channel has one pinned message
    await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(1);

    // # Switch to Town Square
    await channelsPage.sidebarLeft.goToItem('town-square');
    await channelsPage.centerView.header.toHaveTitle('Town Square');

    // * Verify pinned messages is empty for Town Square
    await expect(channelsPage.searchResultsPanel.container.getByTestId('no-results-title')).toHaveText(
        'No pinned messages yet',
    );
    await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(0);

    // # Return to the channel and unpin the post
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await unpin(channelsPage, post);
    await expect(post.container.locator('.post-pre-header')).toHaveCount(0);
});

/**
 * @objective Verify a post pinned in a direct message appears in an already open, empty pinned list.
 */
test(
    'MM-T2175 Pin a post in a DM channel Pin a post while viewing empty pinned post RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const [otherUser] = await adminClient.createUsers(team.id, 1, 'pin-dm');
        await adminClient.createDirectChannel([user.id, otherUser.id]);

        // # Open the direct message and its empty pinned list
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${otherUser.username}`);
        await channelsPage.toBeVisible();
        await openPinned(channelsPage);
        await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(0);

        // # Post and pin
        await channelsPage.postMessage('Hello');
        const post = await channelsPage.getLastPost();
        await pin(channelsPage, post);

        // * Verify the pinned post appears in the open list and in the center channel
        await expect(channelsPage.page.locator(`#rhsPostMessageText_${await post.getId()}`)).toBeVisible();
        await expect(post.container.locator('.post-pre-header')).toHaveText('Pinned');
    },
);

/**
 * @objective Verify deleting a pinned post removes it from the open pinned list, including when another user deletes it.
 */
test(
    'MM-T2177 Deleting pinned post while viewing RHS pinned messages removes post from RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, channelsPage, channel} = await openFreshChannel(pw, 'Pin Delete');

        // # Open the empty pinned list
        await openPinned(channelsPage);
        await expect(channelsPage.searchResultsPanel.container.getByTestId('no-results-title')).toHaveText(
            'No pinned messages yet',
        );

        // # Pin a post, then delete it
        await channelsPage.postMessage('Hello again');
        let post = await channelsPage.getLastPost();
        let postId = await post.getId();
        await pin(channelsPage, post);
        await expect(channelsPage.page.locator(`#rhsPostMessageText_${postId}`)).toBeVisible();
        await expect(post.container.locator('.post-pre-header')).toHaveText('Pinned');
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.deleteMenuItem.click();
        await channelsPage.deletePostModal.confirm();

        // * Verify the pinned list is empty and the post is gone
        await expect(channelsPage.searchResultsPanel.container.getByTestId('no-results-title')).toHaveText(
            'No pinned messages yet',
        );
        await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);

        // # Pin another post and have the admin delete it
        await channelsPage.postMessage('To be deleted by another user');
        post = await channelsPage.getLastPost();
        postId = await post.getId();
        await pin(channelsPage, post);
        await expect(channelsPage.page.locator(`#rhsPostMessageText_${postId}`)).toBeVisible();
        await adminClient.deletePost(postId);

        // * Verify the deleted text stays pinned until reload
        await expect(channelsPage.searchResultsPanel.container.locator('.post__body')).toHaveText('(message deleted)');
        await expect(post.container.locator('.post-pre-header')).toHaveText('Pinned');
        await expect(post.container).toContainText('(message deleted)');

        // # Reload and open pinned messages again
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await openPinned(channelsPage);

        // * Verify the deleted post is no longer pinned or present
        await expect(channelsPage.searchResultsPanel.container.getByTestId('no-results-title')).toHaveText(
            'No pinned messages yet',
        );
        await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);
    },
);

/**
 * @objective Verify the channel header pin count matches the pinned messages in the channel being viewed.
 */
test(
    'MM-T2922 Pinned post count indicates the number of pinned messages in currently viewed channel',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage, channel} = await openFreshChannel(pw, 'Pin Count');
        const count = channelsPage.page.locator('#channelPinnedPostCountText');

        // # View Town Square, which has no pins
        await channelsPage.sidebarLeft.goToItem('town-square');
        await channelsPage.toBeVisible();

        // * Verify there is no pin count
        await expect(count).toHaveCount(0);

        // # Pin one Town Square post
        await channelsPage.postMessage(`Town-square post ${pw.random.id()}`);
        await pin(channelsPage, await channelsPage.getLastPost());

        // * Verify the count is 1
        await expect(count).toHaveText('1');

        // # Switch to a channel with no pins
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);

        // * Verify the count is absent
        await expect(count).toHaveCount(0);

        // # Pin one post, unpin it, then pin two
        await channelsPage.postMessage('Hello pinned post');
        const first = await channelsPage.getLastPost();
        await pin(channelsPage, first);
        await expect(count).toHaveText('1');
        await unpin(channelsPage, first);
        await expect(count).toHaveCount(0);
        await pin(channelsPage, first);
        await channelsPage.postMessage('Hello second post');
        await pin(channelsPage, await channelsPage.getLastPost());

        // * Verify the count is 2
        await expect(count).toHaveText('2');

        // # Open pinned messages and return to Town Square
        await channelsPage.centerView.header.openPinnedMessages();
        await channelsPage.sidebarLeft.goToItem('town-square');

        // * Verify Town Square's count and pinned list are both 1
        await expect(count).toHaveText('1');
        await expect(channelsPage.searchResultsPanel.getResultItems()).toHaveCount(1);
    },
);

async function openFreshChannel(pw: PlaywrightExtended, name: string) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `${name} ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {adminClient, channelsPage, channel};
}

async function pin(channelsPage: ChannelsPage, post: ChannelsPost) {
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.pinToChannelMenuItem.click();
}

async function unpin(channelsPage: ChannelsPage, post: ChannelsPost) {
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.unpinFromChannelMenuItem.click();
}

// The header pin control renders only after the channel has a pinned post, so an empty list is opened from channel info.
async function openPinned(channelsPage: ChannelsPage) {
    if (await channelsPage.centerView.header.pinnedMessagesButton.isVisible()) {
        await channelsPage.centerView.header.openPinnedMessages();
    } else {
        await channelsPage.openChannelInfo();
        await channelsPage.sidebarRight.container.getByRole('button', {name: /Pinned messages/}).click();
    }
    await channelsPage.searchResultsPanel.toBeVisible();
}
