// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, pasteAssetFile, test, withPatchedConfig} from '@mattermost/playwright-lib';

import {expectCloseTo} from './helpers';

async function expectSquareImage(image: Locator) {
    await expect(image).toBeVisible();
    const box = await image.boundingBox();

    // * Verify the image aspect ratio is maintained
    expectCloseTo((box?.width ?? 0) / (box?.height ?? 1), 1, 0.01);
}

/**
 * @objective Verify an image pasted in the message box is previewed, can be posted, and keeps its aspect ratio in
 * the center channel and the RHS.
 */
test('MM-T2263 - Paste image in message box and post', {tag: '@file_attachments'}, async ({pw}) => {
    const filename = 'mattermost-icon.png';
    const {adminClient, team, user} = await pw.initSetup();

    await withPatchedConfig(adminClient, {ServiceSettings: {EnableLinkPreviews: true}}, async () => {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Paste the image in the message box
        const postCreate = channelsPage.centerView.postCreate;
        await pasteAssetFile(postCreate.input, filename, 'image/png');

        // * Verify the file preview is shown with the right type and size and a thumbnail
        await expect(postCreate.filePreview).toBeVisible();
        await expect(postCreate.filePreview.locator('.post-image__type')).toContainText('PNG');
        await expect(postCreate.filePreview.locator('.post-image__size')).toContainText('13KB');
        await expect(postCreate.filePreview.locator('.post-image__thumbnail > .post-image')).toBeAttached();

        // # Post the message
        await channelsPage.postMessage('hello');
        const post = await channelsPage.getLastPost();

        // * Verify the image of the post keeps its aspect ratio
        await expectSquareImage(post.body.locator('.file-view--single img'));

        // # Open the post in the RHS
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();
        const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());

        // * Verify the image of the post keeps its aspect ratio in the RHS
        await expectSquareImage(rhsPost.container.locator('.file-view--single img'));
    });
});
