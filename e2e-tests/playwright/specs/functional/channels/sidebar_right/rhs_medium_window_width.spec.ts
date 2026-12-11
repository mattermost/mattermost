// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify that at a window width between 901 and 1200px the open RHS does not cover the
 * center channel, so the post menu of a center channel post can be clicked to edit the post.
 */
test(
    'MM-61205 RHS does not cover center channel post actions at a medium window width',
    {tag: '@channels'},
    async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        const townSquare = await userClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createPost({channel_id: townSquare.id, message: 'Post to edit'});
        await userClient.createPost({channel_id: townSquare.id, root_id: root.id, message: 'Reply'});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1100, height: 800});
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the thread in the RHS
        const post = await channelsPage.centerView.getPostById(root.id);
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the RHS is 304px wide and starts where the center channel ends
        const rhsBox = await channelsPage.sidebarRight.container.boundingBox();
        const centerBox = await channelsPage.centerView.container.boundingBox();
        expect(rhsBox?.width).toBe(304);
        expect(rhsBox!.x).toBeGreaterThanOrEqual(centerBox!.x + centerBox!.width);

        // # Click the post menu of the center channel post and choose Edit
        await post.hover();
        await post.postMenu.clickOnDotMenu();
        await channelsPage.postDotMenu.editMenuItem.click();

        // * Verify the post opens for editing in the center channel
        await expect(channelsPage.centerView.postEdit.input).toHaveValue('Post to edit');
    },
);
