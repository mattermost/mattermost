// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify an image shows in the composer preview, leaves the composer after send, and opens the file preview when clicked.
 */
test('opens image preview window when image is clicked', {tag: '@messaging'}, async ({pw}) => {
    // # Attach an image, post it, and open the preview
    // * The file preview opens
    await verifyImagePreview(pw, 'mattermost.png');
});

/**
 * @objective Verify a small image shows in the composer preview, leaves the composer after send, and opens the file preview when clicked.
 */
test('opens image preview window when small image is clicked', {tag: '@messaging'}, async ({pw}) => {
    // # Attach a small image, post it, and open the preview
    // * The file preview opens
    await verifyImagePreview(pw, 'small-image.png');
});

/**
 * @objective Verify a 24 by 24 image keeps a small thumbnail and a slightly larger container.
 */
test('Image smaller than 48px in both width and height', {tag: '@messaging'}, async ({pw}) => {
    // # Post a 24 by 24 image
    // * The thumbnail stays small inside a 48px box
    const box = await postedImageBox(pw, 'small-image.png');
    expect(Math.abs(box.image.height - 24)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.image.width - 24)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.height - 48)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.width - 48)).toBeLessThanOrEqual(2);
});

/**
 * @objective Verify a short wide image stays short and keeps its width.
 */
test('Image with height smaller than 48px', {tag: '@messaging'}, async ({pw}) => {
    // # Post a short wide image
    // * The thumbnail stays short and wide
    const box = await postedImageBox(pw, 'image-small-height.png');
    expect(Math.abs(box.image.height - 24)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.image.width - 340)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.height - 48)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.width - 342)).toBeLessThanOrEqual(2);
});

/**
 * @objective Verify a tall narrow image stays narrow and keeps its height.
 */
test('Image with width smaller than 48px', {tag: '@messaging'}, async ({pw}) => {
    // # Post a tall narrow image
    // * The thumbnail stays tall and narrow
    const box = await postedImageBox(pw, 'image-small-width.png');
    expect(Math.abs(box.image.height - 350)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.image.width - 21)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.height - 348)).toBeLessThanOrEqual(2);
    expect(Math.abs(box.container.width - 46)).toBeLessThanOrEqual(2);
});

/**
 * @objective Verify a wide image is scaled down to the column instead of showing its full 906px width.
 */
test('Image with width and height bigger than 48px', {tag: '@messaging'}, async ({pw}) => {
    // # Post a wide logo
    // * The thumbnail is scaled down to the column
    const box = await postedImageBox(pw, 'MM-logo-horizontal.png');
    expect(box.image.height).toBeGreaterThan(100);
    expect(box.image.height).toBeLessThan(144);
    expect(box.image.width).toBeGreaterThan(500);
    expect(box.image.width).toBeLessThan(750);
});

async function postedImageBox(pw: PlaywrightExtended, filename: string) {
    const {user, team} = await pw.initSetup();
    const message = `Image upload ${pw.random.id()}`;

    // # Attach the image and confirm the composer preview
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.container.locator('input[type="file"]').setInputFiles(path.join(assetPath, filename));
    await postCreate.toHaveFilePreview(filename);

    // # Post it
    await postCreate.writeMessage(message);
    await postCreate.sendMessage();

    // * The composer preview is gone and the sent image has a measurable thumbnail
    await expect(postCreate.filePreview).toHaveCount(0);
    const post = await channelsPage.getLastPost();
    const thumbnail = post.getFileAttachmentThumbnail(filename);
    await expect(thumbnail).toBeVisible();
    const image = await thumbnail.boundingBox();
    const container = await thumbnail.locator('xpath=..').boundingBox();
    if (!image || !container) {
        throw new Error(`No box for ${filename}`);
    }
    return {image, container};
}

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
    await expect(page.locator('.file-preview-modal.modal').first()).toBeVisible();
}
