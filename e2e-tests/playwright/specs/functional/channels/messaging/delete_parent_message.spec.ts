// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify deleting a root post that has a reply warns about the comment, closes the thread, and removes both messages.
 */
test('MM-T112 Delete a parent message that has a reply - reply thread', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const rootText = `test message deletion ${pw.random.id()}`;
    const replyText = `test message reply in RHS ${pw.random.id()}`;

    // # Post a root message and a reply
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(rootText);
    const root = await channelsPage.getLastPost();
    const rootId = await root.getId();
    await root.reply();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.postMessage(replyText);
    await root.threadFooter.toHaveNReplies(1);

    // # Delete the root from the channel
    await root.hover();
    await root.postMenu.openDotMenu();
    await channelsPage.postDotMenu.deleteMenuItem.click();

    // * The confirmation names the message and its one comment
    await channelsPage.deletePostModal.toBeVisible();
    await expect(channelsPage.deletePostModal.container).toContainText('Are you sure you want to delete this message?');
    await expect(channelsPage.deletePostModal.container).toContainText('This message has 1 comment on it.');

    // # Confirm
    await channelsPage.deletePostModal.confirm();

    // * The thread closes and neither message remains as written
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
    await expect(page.getByText(replyText, {exact: true})).toHaveCount(0);
    const rootPost = page.locator(`#post_${rootId}`);
    await expect
        .poll(async () => {
            if ((await rootPost.count()) === 0) {
                return 'gone';
            }
            const text = await rootPost.innerText();
            return text.includes('(message deleted)') && !text.includes(rootText) ? 'deleted' : 'pending';
        })
        .toMatch(/gone|deleted/);
});

/**
 * @objective Verify an admin permanent delete replaces the post in the channel with the deleted placeholder.
 */
test('Permanently delete a post and ensure it is reflected in the UI', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({
        ServiceSettings: {EnableAPIPostDeletion: true},
    });

    try {
        // # Post a message
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const message = `permanent delete ${pw.random.id()}`;
        await channelsPage.postMessage(message);
        const post = await channelsPage.getLastPost();
        const postId = await post.getId();

        // # Permanently delete it as an admin
        const response = await fetch(`${testConfig.baseURL}/api/v4/posts/${postId}?permanent=true`, {
            method: 'DELETE',
            headers: {Authorization: `Bearer ${adminClient.getToken()}`},
        });
        expect(response.ok).toBeTruthy();

        // * Verify the channel shows the deleted placeholder instead of the original text
        await expect(post.container).toContainText('(message deleted)');
        await expect(post.container).not.toContainText(message);
    } finally {
        await patched.restore();
    }
});
