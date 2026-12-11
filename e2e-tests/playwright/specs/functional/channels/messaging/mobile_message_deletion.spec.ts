// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

async function elementPostId(container: {getAttribute: (name: string) => Promise<string | null>}) {
    let id = '';
    await expect
        .poll(async () => {
            const raw = (await container.getAttribute('id')) ?? '';
            id = raw.slice(raw.indexOf('_') + 1);
            return /^[a-z0-9]{26}$/.test(id);
        })
        .toBe(true);
    return id;
}

/**
 * @objective Verify deleting a root message from the mobile center channel also removes its replies.
 */
test('MM-T110 Delete a parent message that has a reply: Reply RHS', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const reply = `mobile-reply-${pw.random.id()}`;

    // # Use a phone-sized window, post a parent message, and add two replies
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.setViewportSize({width: 375, height: 667});
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.input.click();
    await channelsPage.postMessage('Parent Message');
    const parent = await channelsPage.getLastPost();
    const parentId = await parent.getId();
    await parent.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postMessage(reply);
    await channelsPage.sidebarRight.postMessage(reply);
    const rhsReply = await channelsPage.sidebarRight.getLastPost();
    const replyId = await elementPostId(rhsReply.container);

    // * Verify the delete confirmation is not open yet
    await expect(channelsPage.deletePostModal.container).not.toBeVisible();

    // # Close the RHS and delete the parent from the center
    await channelsPage.sidebarRight.closeMobile();
    const centerParent = await channelsPage.centerView.getPostById(parentId);
    await centerParent.hover();
    await centerParent.postMenu.openDotMenu();
    await channelsPage.postDotMenu.deleteMenuItem.click();

    // * Verify the confirmation names both replies
    await channelsPage.deletePostModal.toBeVisible();
    await expect(channelsPage.deletePostModal.container).toContainText('This message has 2 comments on it.');

    // # Confirm deletion
    await channelsPage.deletePostModal.confirm();

    // * Verify the RHS is closed and the parent and reply are gone
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    await expect(page.locator(`#post_${parentId}`)).toHaveCount(0);
    await expect(page.locator(`#post_${replyId}, #rhsPost_${replyId}`)).toHaveCount(0);
});
