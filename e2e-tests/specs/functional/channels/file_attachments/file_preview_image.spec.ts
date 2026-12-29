// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    attachFiles,
    expectCloseTo,
    expectPreviewDownloadAndClose,
    getFilePreviewModal,
    getFileThumbnail,
    postAttachedFiles,
    postFileAndOpenPreview,
} from './helpers';
import type {FileToPreview} from './helpers';

async function openChannel(pw: PlaywrightExtended) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page};
}

async function testImage(pw: PlaywrightExtended, file: FileToPreview, originalWidth: number, originalHeight: number) {
    const {channelsPage, page} = await openChannel(pw);

    await postFileAndOpenPreview(channelsPage, file);

    // * Verify the image aspect ratio is maintained
    const modal = getFilePreviewModal(page);
    await expect(modal.content.locator('img').first()).toBeVisible();
    const box = await modal.content.locator('img').first().boundingBox();
    expectCloseTo((box?.width ?? 0) / (box?.height ?? 1), originalWidth / originalHeight, 0.01);

    await expectPreviewDownloadAndClose(channelsPage, file.name);
}

/**
 * @objective Verify a JPG image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_1 - JPG', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(pw, {file: 'mm_file_testing/Images/JPG.jpg', name: 'JPG.jpg', mimeType: 'image/jpg'}, 400, 479);
});

/**
 * @objective Verify a PNG image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_2 - PNG', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(pw, {file: 'mm_file_testing/Images/PNG.png', name: 'PNG.png', mimeType: 'image/png'}, 400, 479);
});

/**
 * @objective Verify a BMP image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_3 - BMP', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(pw, {file: 'mm_file_testing/Images/BMP.bmp', name: 'BMP.bmp', mimeType: 'image/bmp'}, 400, 479);
});

/**
 * @objective Verify a GIF image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_4 - GIF', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(pw, {file: 'mm_file_testing/Images/GIF.gif', name: 'GIF.gif', mimeType: 'image/gif'}, 500, 500);
});

/**
 * @objective Verify a TIFF image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_5 - TIFF', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(pw, {file: 'mm_file_testing/Images/TIFF.tif', name: 'TIFF.tif', mimeType: 'image/tiff'}, 400, 479);
});

/**
 * @objective Verify a WEBP image can be posted, previewed with its aspect ratio maintained and downloaded.
 */
test('MM-T2264_7 - WEBP', {tag: '@file_attachments'}, async ({pw}) => {
    // # Log in, post the image file and open its preview, then download it and close the preview
    // * Verify the image preview keeps its aspect ratio and the file can be downloaded
    await testImage(
        pw,
        {file: 'mm_file_testing/Images/WEBP.webp', name: 'WEBP.webp', mimeType: 'image/webp'},
        640,
        426,
    );
});

/**
 * @objective Verify the image preview supports zoom controls and the keyboard shortcut to reset the zoom.
 */
test('Image preview supports zoom controls and keyboard shortcut', {tag: '@file_attachments'}, async ({pw}) => {
    const {channelsPage, page} = await openChannel(pw);
    const name = 'mm-69026-zoom.png';

    // # Post any message and an image in the center channel
    await channelsPage.postMessage(name);
    await attachFiles(channelsPage, [{file: 'mm_file_testing/Images/PNG.png', name, mimeType: 'image/png'}]);
    await postAttachedFiles(channelsPage);

    // # Open the file preview
    const post = await channelsPage.getLastPost();
    await getFileThumbnail(post.container, name).click();
    const modal = getFilePreviewModal(page);
    await modal.toBeVisible();

    // * Verify the zoom controls are visible for images
    await expect(modal.container.locator('.file-preview-modal__zoom-bar .modal-zoom-btn').first()).toBeVisible();

    // # Click zoom-in
    await modal.container.locator('.modal-zoom-btn .icon-plus').click();

    // * Verify the image is scaled up, matching only scale values strictly greater than 1
    const image = modal.container.getByTestId('imagePreview');
    await expect(image).toHaveAttribute('style', /scale\((?:1\.\d+|[2-9]\d*(?:\.\d+)?)\)/);

    // # Press '0' to reset
    await page.keyboard.press('0');

    // * Verify the image transform is cleared, with no scale applied at the default 1.0
    await expect(image).not.toHaveAttribute('style', /scale\([0-9.]+\)/);

    // # Close the modal
    await modal.close();
});
