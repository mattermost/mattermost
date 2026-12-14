// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, ChannelsPost} from '@mattermost/playwright-lib';

/**
 * @objective Verify the post dot-menu keyboard shortcuts for reply, unread, pin, copy, edit, delete, and save.
 */
test(
    'MM-T4801 runs post dot menu actions from keyboard shortcuts',
    {tag: '@keyboard_shortcuts'},
    async ({pw, browserName}) => {
        const postMessage = 'test for saved post';
        const postEditMessage = ' POST EDITED';
        const {user, team} = await pw.initSetup();

        // # Post a message in Off-Topic
        const {channelsPage, page, context} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(postMessage);
        const post = await channelsPage.getLastPost();
        const postId = await post.getId();

        if (browserName !== 'firefox') {
            await context.grantPermissions(['clipboard-read', 'clipboard-write']);
        }

        // # Reply
        await pressShortcut(post, channelsPage, 'r', channelsPage.postDotMenu.replyMenuItem);

        // * Verify the reply box is focused
        await expect(channelsPage.sidebarRight.postCreate.input).toBeFocused();
        await channelsPage.sidebarRight.close();

        // # Mark as unread
        await pressShortcut(post, channelsPage, 'u', channelsPage.postDotMenu.markAsUnreadMenuItem);

        // * Verify Off-Topic is unread
        await channelsPage.sidebarLeft.assertItemUnread('off-topic');

        // # Pin, then unpin
        await pressShortcut(post, channelsPage, 'p', channelsPage.postDotMenu.pinToChannelMenuItem);
        await expect(post.container.getByText('Pinned', {exact: true})).toBeVisible();
        await pressShortcut(post, channelsPage, 'p', channelsPage.postDotMenu.unpinFromChannelMenuItem);
        await expect(post.container.getByText('Pinned', {exact: true})).toHaveCount(0);

        // # Copy the permalink
        await pressShortcut(post, channelsPage, 'k', channelsPage.postDotMenu.copyLinkMenuItem);
        if (browserName !== 'firefox') {
            await channelsPage.centerView.postCreate.input.focus();
            await page.keyboard.press('Control+V');
            await expect(channelsPage.centerView.postCreate.input).toHaveValue(new RegExp(`/pl/${postId}`));
            await channelsPage.centerView.postCreate.input.fill('');
        }

        // # Edit
        await pressShortcut(post, channelsPage, 'e', channelsPage.postDotMenu.editMenuItem);
        await channelsPage.centerView.postEdit.toBeVisible();
        await channelsPage.centerView.postEdit.input.pressSequentially(postEditMessage);
        await channelsPage.centerView.postEdit.sendMessage();

        // * Verify the edited post
        await channelsPage.centerView.waitUntilPostWithIdContains(postId, postMessage + postEditMessage);
        await expect(post.container.getByText('Edited', {exact: true})).toBeVisible();

        // # Copy the edited text
        await pressShortcut(post, channelsPage, 'c', channelsPage.postDotMenu.copyTextMenuItem);
        if (browserName !== 'firefox') {
            await channelsPage.centerView.postCreate.input.focus();
            await page.keyboard.press('Control+V');
            await expect(channelsPage.centerView.postCreate.input).toHaveValue(postMessage + postEditMessage);
            await channelsPage.centerView.postCreate.input.fill('');
        }

        // # Delete another message
        await channelsPage.postMessage('message to delete');
        const doomed = await channelsPage.getLastPost();
        await pressShortcut(doomed, channelsPage, 'Delete', channelsPage.postDotMenu.deleteMenuItem);
        await channelsPage.deletePostModal.toBeVisible();
        await channelsPage.page.getByRole('button', {name: 'Delete', exact: true}).click();
        await expect(channelsPage.centerView.container.getByText('message to delete')).toHaveCount(0);

        // # Save and unsave the edited post from the thread
        const edited = await channelsPage.centerView.getPostById(postId);
        await edited.reply();
        const rhsPost = await channelsPage.sidebarRight.getPostById(postId);
        await pressShortcut(rhsPost, channelsPage, 's', channelsPage.postDotMenu.saveMenuItem);
        await expect(edited.container.getByText('Saved', {exact: true})).toBeVisible();
        await pressShortcut(rhsPost, channelsPage, 's', channelsPage.postDotMenu.removeFromSavedMenuItem);
        await expect(edited.container.getByText('Saved', {exact: true})).toHaveCount(0);
    },
);

async function pressShortcut(post: ChannelsPost, channelsPage: ChannelsPage, key: string, menuItem: Locator) {
    await post.hover();
    await post.postMenu.toBeVisible();
    await post.postMenu.openDotMenu();
    await menuItem.waitFor();
    await channelsPage.postDotMenu.container.press(key);
}
