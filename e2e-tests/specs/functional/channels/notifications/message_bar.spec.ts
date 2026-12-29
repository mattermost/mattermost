// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {duration, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the new message bar (toast) does not appear when another user reacts to a post at the bottom of a scrolled-up channel.
 */
test('MM-T565 New message bar - Doesnt display for emoji reaction', {tag: '@notifications'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'reactor');
    const {client: otherClient} = await pw.makeClient(otherUser);
    const channel = await adminClient.createPublicChannel(team.id, 'Reaction Channel');
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(otherUser.id, channel.id);

    // # Create enough posts for the channel to be scrollable, ending with a post by the current user
    await userClient.createPost({channel_id: channel.id, message: 'Starting post'});
    for (let i = 0; i < 30; i++) {
        await otherClient.createPost({channel_id: channel.id, message: `P${i}`});
    }
    const reactionPost = await userClient.createPost({
        channel_id: channel.id,
        message: 'This post will have a reaction',
    });

    // # Open the channel and scroll to the first post
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.waitUntilLastPostContains('This post will have a reaction');
    const firstPost = await channelsPage.centerView.getFirstPost();
    await firstPost.container.scrollIntoViewIfNeeded();

    // # Another user adds a reaction to the last post
    await otherClient.addReaction(otherUser.id, reactionPost.id, 'smile');
    await expect(channelsPage.page.getByRole('button', {name: /smile/})).toHaveCount(1);

    // * The new message bar is not visible
    await channelsPage.centerView.toast.notToBeVisible();
});

/**
 * @objective Verify the new message separator appears in the permalink view when another user posts after the user jumps to a search result.
 */
test('MM-T566 New message bar - Displays in permalink view', {tag: '@notifications'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'poster');
    const {client: otherClient} = await pw.makeClient(otherUser);
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

    // # Post messages in town square
    for (let i = 0; i < 15; i++) {
        await otherClient.createPost({channel_id: townSquare.id, message: `P${i}`});
    }

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Search for posts in town square and jump to the oldest one
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.searchInput.fill('in:town-square ');
    await channelsPage.searchBox.searchInput.press('Enter');
    await channelsPage.searchResultsPanel.toBeVisible();
    await channelsPage.searchResultsPanel.jumpToResultWithText('P0');

    // * The permalink post is highlighted
    const permalinkPost = channelsPage.centerView.postViews.filter({hasText: 'P0'}).first();
    await expect(permalinkPost).toHaveClass(/post--highlight/);

    // * The highlight fades out after 6 seconds
    await expect(permalinkPost).not.toHaveClass(/post--highlight/, {timeout: duration.half_min});

    // # Another user posts a message in town square
    await otherClient.createPost({channel_id: townSquare.id, message: 'message from user B'});

    // * The new message separator appears
    await expect(channelsPage.centerView.notificationSeparator).toBeVisible();
});
