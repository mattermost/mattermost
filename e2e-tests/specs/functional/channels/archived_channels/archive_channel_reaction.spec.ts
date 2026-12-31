// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the reaction icon is shown on post hover in an active channel but not for posts of an archived
 * channel in the center channel, the RHS or search results.
 */
test('MM-T1718 Reaction icon should not be visible for archived channel posts', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Archive Icon ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const message = `Test archive reaction ${pw.random.id()}`;

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a message in the channel and hover over it
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await post.hover();

    // * Verify the reaction icon is visible as the channel is not archived
    await expect(post.postMenu.addReactionButton).toBeVisible();

    // # Archive the channel
    await channelsPage.archiveChannel();

    // * Verify the reaction icon is no longer shown on the center channel post
    const archivedPost = await channelsPage.centerView.getPostById(postId);
    await archivedPost.hover();
    await expect(archivedPost.postMenu.dotMenuButton).toBeVisible();
    await expect(archivedPost.postMenu.addReactionButton).not.toBeVisible();

    // # Open the post in the RHS
    await archivedPost.reply();
    await channelsPage.sidebarRight.toBeVisible();
    const rhsPost = await channelsPage.sidebarRight.getPostById(postId);
    await rhsPost.hover();

    // * Verify the reaction icon is no longer shown on the RHS post
    await expect(rhsPost.postMenu.dotMenuButton).toBeVisible();
    await expect(rhsPost.postMenu.addReactionButton).not.toBeVisible();

    // # Search for the message
    await channelsPage.searchFor(message);
    const result = channelsPage.searchResultsPanel.getResultByText(message);
    await result.hover();

    // * Verify the reaction icon is no longer shown on the search result
    await expect(channelsPage.searchResultsPanel.getResultPostMenu(message)).toBeVisible();
    await expect(channelsPage.searchResultsPanel.getResultAddReactionButton(message)).not.toBeVisible();
});
