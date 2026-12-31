// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify typing +:+1: in a reply adds a thumbs-up reaction to the root post.
 */
test('MM-T2189 Emoji reaction - type +:+1:', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Reply with the thumbs-up reaction shortcut
    await channelsPage.postMessage('Hello');
    const post = await channelsPage.getLastPost();
    await post.reply();
    await channelsPage.sidebarRight.postMessage('+:+1:');

    // * Verify the thumbs-up reaction is on the post
    await expect(post.container.getByLabel('reactions')).toBeVisible();
    await expect(post.container.getByRole('button', {name: 'You reacted with :+1:. Click to remove.'})).toBeVisible();
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify another emoji can be added from the plus button beside an existing center-channel reaction, and it becomes the most recent emoji.
 */
test('MM-T2190 Emoji reaction - click `+` next to existing reaction (center)', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Add a smiley reaction from the picker
    await channelsPage.postMessage('Hello to yourself');
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.clickEmoji('smiley');

    // # Add a second reaction from the plus button beside the first
    await post.hover();
    await post.hover();
    await post.container.locator(`#addReaction-${postId}`).click();
    await channelsPage.reactionEmojiPicker.clickEmoji('upside down face');

    // * Verify the new reaction is on the post
    await expect(post.container.getByLabel('reactions')).toBeVisible();
    await expect(
        post.container.getByRole('button', {name: 'You reacted with :upside_down_face:. Click to remove.'}),
    ).toBeVisible();

    // * Verify that emoji is first in the recently used section of the composer picker
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();
    await expect(picker.emojiItems.first().locator('[data-testid="upside_down_face"]')).toBeVisible();
});

/**
 * @objective Verify the expanded reply sidebar can add two reactions from the root post's picker and plus button.
 */
test(
    'MM-T2192 RHS (reply) shows emoji picker for reactions - Reply box and plus icon',
    {tag: '@messaging'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the thread and expand the right sidebar
        await channelsPage.postMessage('Hello to you all');
        const post = await channelsPage.getLastPost();
        const postId = await post.getId();
        await post.reply();
        await channelsPage.sidebarRight.expand();
        const rhsPost = await channelsPage.sidebarRight.getPostById(postId);

        // # React from the root post in the sidebar, then from the plus button
        await rhsPost.hover();
        await rhsPost.postMenu.addReactionButton.click();
        await channelsPage.reactionEmojiPicker.clickEmoji('smiley');
        await rhsPost.hover();
        await rhsPost.hover();
        await rhsPost.container.locator(`#addReaction-${postId}`).click();
        await channelsPage.reactionEmojiPicker.clickEmoji('upside down face');

        // * Verify both reactions are on the expanded sidebar post
        await expect(rhsPost.container.getByLabel('reactions')).toBeVisible();
        await expect(
            rhsPost.container.getByRole('button', {name: 'You reacted with :smiley:. Click to remove.'}),
        ).toBeVisible();
        await expect(
            rhsPost.container.getByRole('button', {name: 'You reacted with :upside_down_face:. Click to remove.'}),
        ).toBeVisible();
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify a system message cannot be reacted to, saved, or pinned, and its author can delete it.
 */
test(
    'MM-T2195 Emoji reaction - not available on system message Save - not available on system message Pin - not available on system message Can delete your own system message',
    {tag: '@messaging'},
    async ({pw}) => {
        const header = `This is a channel description ${pw.random.id()}`;
        const {adminClient, team, user} = await pw.initSetup();
        await pw.ensureChannelIntroActions(adminClient);
        const channel = await adminClient.createPublicChannel(team.id, 'System Reactions');
        await adminClient.addToChannel(user.id, channel.id);

        // # Set a channel header from the intro so a system message is posted
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.channelIntro.getByRole('button', {name: 'Set header'}).click();
        await channelsPage.editChannelHeaderModal.toBeVisible();
        await channelsPage.editChannelHeaderModal.setHeader(header);
        await channelsPage.centerView.waitUntilLastPostContains(header);
        const post = await channelsPage.getLastPost();
        const postId = await post.getId();

        // * Verify reaction, save, and pin are not offered on the system message
        await post.hover();
        await expect(post.postMenu.addReactionButton).toHaveCount(0);
        await expect(post.postMenu.saveButton).toHaveCount(0);
        await expect(post.postMenu.container).not.toContainText('Pin to Channel');

        // # Delete the system message
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.deleteMenuItem.click();
        await channelsPage.deletePostModal.toBeVisible();
        await channelsPage.deletePostModal.confirm();

        // * Verify the system message is gone
        await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);
    },
);

/**
 * @objective Verify an ephemeral message cannot be reacted to, saved, or pinned, its timestamp is not a permalink, and it can be dismissed.
 */
test(
    'MM-T2196 Emoji reaction - not available on ephemeral message Save - not available on ephemeral message Pin - not available on ephemeral message Timestamp - not a link on ephemeral message Can close ephemeral message',
    {tag: '@messaging'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post /away to create an ephemeral message
        const url = page.url();
        await channelsPage.postMessage('/away');
        const post = await channelsPage.getLastPost();
        const postId = await post.getId();

        // * Verify the ephemeral label is shown
        await expect(post.container).toContainText('(Only visible to you)');

        // * Verify reaction, save, and pin are not offered
        await post.hover();
        await expect(post.postMenu.addReactionButton).toHaveCount(0);
        await expect(post.postMenu.saveButton).toHaveCount(0);
        await expect(post.postMenu.container).toHaveCount(0);

        // * Verify the timestamp is not a working permalink for an ephemeral post
        await post.container.locator('time').click();
        await expect(page.getByRole('heading', {name: 'Message Not Found'})).toBeVisible();
        await page.goBack();
        await channelsPage.toBeVisible();
        await expect(page).toHaveURL(url);
        const confirm = page.locator('#confirmModal');
        if (await confirm.isVisible()) {
            await confirm.locator('#cancelModalButton').click();
            await expect(confirm).not.toBeVisible();
        }

        // # Dismiss the ephemeral message. The remove control shows on hover.
        const ephemeral = await channelsPage.centerView.getPostById(postId);
        await ephemeral.hover();
        await ephemeral.container.getByTestId('post-remove-button').click();

        // * Verify it is gone
        await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);
    },
);
