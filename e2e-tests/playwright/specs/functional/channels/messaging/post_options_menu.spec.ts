// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a reply in the right sidebar shows the post options menu in a narrow mobile viewport.
 */
test(
    'MM-T74 Mobile view: Post options menu (3-dots) is present on a reply post in RHS',
    {tag: '@messaging'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Use a phone-sized viewport, post, and reply
        await page.setViewportSize({width: 375, height: 667});
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`Hello ${pw.random.id()}`);
        await (await channelsPage.getLastPost()).reply();
        await channelsPage.sidebarRight.toBeVisible();
        const reply = `Hi ${pw.random.id()}`;
        await channelsPage.sidebarRight.postMessage(reply);

        // # Open the options menu on the reply
        const replyPost = await channelsPage.sidebarRight.getLastPost();
        await replyPost.toContainText(reply);
        await replyPost.hover();
        await replyPost.postMenu.openDotMenu();

        // * Verify the reply menu offers the standard message actions
        const menu = channelsPage.postDotMenu;
        await menu.toBeVisible();
        await expect(menu.container.getByRole('menuitem', {name: 'Add Reaction'})).toBeVisible();
        await expect(menu.markAsUnreadMenuItem).toBeVisible();
        await expect(menu.copyLinkMenuItem).toBeVisible();
        await expect(menu.saveMenuItem).toBeVisible();
        await expect(menu.pinToChannelMenuItem).toBeVisible();
        await expect(menu.editMenuItem).toBeVisible();
        await expect(menu.deleteMenuItem).toBeVisible();
    },
);
