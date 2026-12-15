// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel-header system message offers its author only delete, and offers another member no post actions.
 */
test('MM-T213 System message limited options', {tag: '@messaging'}, async ({pw}) => {
    const header = `header ${pw.random.id()}`;
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

    // # Update the channel header as the admin, which posts a system message
    await adminClient.patchChannel(townSquare.id, {header});

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.waitUntilLastPostContains(header);
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();

    // * Verify the author cannot reply or react, and the menu contains only delete
    await post.hover();
    await expect(post.postMenu.replyButton).toHaveCount(0);
    await expect(post.postMenu.addReactionButton).toHaveCount(0);
    await post.postMenu.openDotMenu();
    await expect(channelsPage.postDotMenu.container.getByRole('menuitem')).toHaveCount(1);
    await expect(channelsPage.postDotMenu.deleteMenuItem).toBeVisible();
    await page.keyboard.press('Escape');

    // # View the same system message as a member who did not write it
    const {channelsPage: memberChannels} = await pw.testBrowser.login(user);
    await memberChannels.goto(team.name, 'town-square');
    await memberChannels.toBeVisible();
    const memberPost = await memberChannels.centerView.getPostById(postId);
    await memberPost.hover();

    // * Verify no reply, reaction, or post menu is offered
    await expect(memberPost.postMenu.replyButton).toHaveCount(0);
    await expect(memberPost.postMenu.addReactionButton).toHaveCount(0);
    await expect(memberPost.postMenu.dotMenuButton).toHaveCount(0);
});
