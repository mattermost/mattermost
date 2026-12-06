// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify an image shows in the composer preview, leaves the composer after send, and opens the file preview when clicked.
 */
test('opens image preview window when image is clicked', {tag: '@messaging'}, async ({pw}) => {
    await verifyImagePreview(pw, 'mattermost.png');
});

/**
 * @objective Verify a small image shows in the composer preview, leaves the composer after send, and opens the file preview when clicked.
 */
test('opens image preview window when small image is clicked', {tag: '@messaging'}, async ({pw}) => {
    await verifyImagePreview(pw, 'small-image.png');
});

async function verifyImagePreview(pw: PlaywrightExtended, filename: string) {
    const {user, team} = await pw.initSetup();
    const message = `Image upload ${pw.random.id()}`;

    // # Attach the image in the composer
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.container.locator('input[type="file"]').setInputFiles(path.join(assetPath, filename));

    // * The composer shows the image preview
    await postCreate.toHaveFilePreview(filename);

    // # Post it
    await postCreate.writeMessage(message);
    await postCreate.sendMessage();

    // * The composer preview is gone and the sent thumbnail opens the file preview
    await expect(postCreate.filePreview).toHaveCount(0);
    const post = await channelsPage.getLastPost();
    await post.toContainText(message);
    const thumbnail = post.getFileAttachmentThumbnail(filename);
    await expect(thumbnail).toBeVisible();

    // The image header sits on top of the thumbnail and intercepts a normal click.
    await thumbnail.evaluate((element: HTMLElement) => element.click());
    await expect(page.locator('.file-preview-modal').first()).toBeVisible();
}
