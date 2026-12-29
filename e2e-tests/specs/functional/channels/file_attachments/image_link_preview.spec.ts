// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, withPatchedConfig} from '@mattermost/playwright-lib';

import {
    enableExpandedLinkPreviews,
    expectCloseTo,
    getFilePreviewModal,
    getFileThumbnail,
    proxiedImageSrc,
} from './helpers';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

/**
 * @objective Verify an image link preview can be collapsed and expanded in the center channel and the RHS, and
 * through the /collapse and /expand slash commands.
 */
test('MM-T331 Image link preview - Collapse and expand', {tag: '@file_attachments'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await enableExpandedLinkPreviews(userClient, user);
    const link = `${fileServerUrl}/small-image.png`;

    await withPatchedConfig(
        adminClient,
        {
            ServiceSettings: {
                EnableLinkPreviews: true,
                AllowedUntrustedInternalConnections: new URL(fileServerUrl).hostname,
            },
        },
        async () => {
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Post a link to an externally hosted image
            await channelsPage.postMessage(link);

            // # Reply to that post with the same link, so it is displayed in both the center channel and the RHS
            const rootPost = await channelsPage.getLastPost();
            await rootPost.reply();
            await channelsPage.sidebarRight.toBeVisible();
            await channelsPage.sidebarRight.postMessage(link);

            const centerPost = await channelsPage.getLastPost();
            const postId = await centerPost.getId();
            const rhsPost = await channelsPage.sidebarRight.getPostById(postId);
            const centerToggle = centerPost.container.getByLabel('Toggle Embed Visibility');
            const rhsToggle = rhsPost.container.getByLabel('Toggle Embed Visibility');
            const centerThumbnail = centerPost.container.getByLabel('file thumbnail');
            const rhsThumbnail = rhsPost.container.getByLabel('file thumbnail');

            // * Verify it renders correctly in both the center channel and the RHS
            await expect(centerToggle).toBeVisible();
            await expect(centerToggle).toHaveAttribute('data-expanded', 'true');
            await expect(centerThumbnail).toBeVisible();
            await expect(rhsToggle).toBeVisible();
            await expect(rhsToggle).toHaveAttribute('data-expanded', 'true');
            await expect(rhsThumbnail).toBeVisible();

            // # In the center channel, click the collapse arrows to collapse the image preview
            await centerToggle.click();
            await expect(centerToggle).toHaveAttribute('data-expanded', 'false');

            // * Verify it collapses in both the center channel and the RHS
            await expect(centerThumbnail).toHaveCount(0);
            await expect(rhsThumbnail).toHaveCount(0);

            // # In the RHS, click the expand arrows to expand the image preview again
            await rhsToggle.click();
            await expect(rhsToggle).toHaveAttribute('data-expanded', 'true');

            // * Verify it expands in both the center channel and the RHS
            await expect(centerThumbnail).toBeVisible();
            await expect(rhsThumbnail).toBeVisible();

            // # In the center message box, post the slash command /collapse
            const centerInput = channelsPage.centerView.postCreate.input;
            await centerInput.fill('/collapse ');
            await centerInput.press('Enter');

            // * Verify all image previews collapse
            await expect(page.getByLabel('file thumbnail')).toHaveCount(0);

            // # In the RHS reply box, post the slash command /expand
            const rhsInput = channelsPage.sidebarRight.postCreate.input;
            await rhsInput.fill('/expand ');
            await rhsInput.press('Enter');

            // * Verify all image previews expand back open: the root post in the center channel, and the root post and the reply in the RHS (collapsed reply threads keeps the reply out of the center channel)
            await expect(page.getByLabel('file thumbnail')).toHaveCount(3);
        },
    );
});

/**
 * @objective Verify an inline markdown image is clickable and opens in the image preview modal.
 */
test('MM-T2389 Inline markdown image links open with preview modal', {tag: '@file_attachments'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await enableExpandedLinkPreviews(userClient, user);

    const markdownImageText = 'exampleImage';
    const markdownImageSrc = `${fileServerUrl}/mattermost-icon_128x128.png`;
    const message = `![${markdownImageText}](${markdownImageSrc}) an image plus some text that has [a link](https://example.com/)`;

    await withPatchedConfig(
        adminClient,
        {
            ServiceSettings: {
                EnableLinkPreviews: true,
                AllowedUntrustedInternalConnections: new URL(fileServerUrl).hostname,
            },
        },
        async () => {
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Post a message with a markdown image and a link
            await channelsPage.postMessage(message);
            const post = await channelsPage.getLastPost();

            // * Verify the inline image is visible and clickable
            const inlineImage = post.getInlineImage(markdownImageText);
            await expect(inlineImage).toBeVisible();
            await expect(inlineImage).toHaveCSS('cursor', 'pointer');
            await expect(inlineImage).toHaveAttribute('src', proxiedImageSrc(markdownImageSrc));

            // # Click on the image
            await inlineImage.click();

            // * Verify the preview modal opens with the image
            const modal = getFilePreviewModal(page);
            await modal.toBeVisible();
            const previewImage = modal.content.locator('img');
            await expect(previewImage).toBeVisible();
            await expect(previewImage).toHaveAttribute('alt', 'preview url image');
            await expect(previewImage).toHaveAttribute('src', proxiedImageSrc(markdownImageSrc));

            // # Close the image preview modal
            await modal.close();
        },
    );
});

const minWidthHeightImages = [
    {
        filename: 'image-20x20.jpg',
        originalSize: {width: 20, height: 20},
        thumbnailSize: {width: 20, height: 20},
        containerSize: {height: 48},
    },
    {
        filename: 'image-50x50.jpg',
        originalSize: {width: 50, height: 50},
        thumbnailSize: {width: 50, height: 50},
    },
    {
        filename: 'image-60x60.jpg',
        originalSize: {width: 60, height: 60},
        thumbnailSize: {width: 60, height: 60},
    },
    {
        filename: 'image-400x400.jpg',
        originalSize: {width: 400, height: 400},
        thumbnailSize: {width: 350, height: 350},
    },
    {
        filename: 'image-40x400.jpg',
        originalSize: {width: 40, height: 400},
        thumbnailSize: {width: 35, height: 350},
        containerSize: {width: 48},
    },
    {
        filename: 'image-400x40.jpg',
        originalSize: {width: 400, height: 40},
        thumbnailSize: {width: 400, height: 40},
        containerSize: {height: 48},
    },
    {
        // The thumbnail is scaled down to the width of the center channel, so only its aspect ratio is fixed
        filename: 'image-1000x40.jpg',
        originalSize: {width: 1000, height: 40},
        scaledToFit: true,
        containerSize: {height: 48},
    },
    {
        // The thumbnail and the preview are scaled down to the viewport, so only the aspect ratio is fixed
        filename: 'image-1600x40.jpg',
        originalSize: {width: 1600, height: 40},
        scaledToFit: true,
        containerSize: {height: 48},
    },
];

/**
 * @objective Verify images below a minimum width and height are posted in a container that is clickable, with the
 * expected thumbnail and preview dimensions.
 */
test(
    'MM-T1447 Images below a min-width and min-height are posted in a container that is clickable',
    {tag: '@file_attachments'},
    async ({pw}) => {
        const {team, user, userClient} = await pw.initSetup();
        await enableExpandedLinkPreviews(userClient, user);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        for (const image of minWidthHeightImages) {
            const {filename, originalSize, containerSize} = image;

            // # Upload the image as an attachment and post it
            await channelsPage.postMessage(`file uploaded-${filename}`, [filename]);
            const post = await channelsPage.getLastPost();
            const thumbnail = getFileThumbnail(post.container, filename);
            await expect(thumbnail).toBeVisible();

            // * Verify the container of small images has the expected size
            if (containerSize) {
                const smallContainer = post.container.locator('.small-image__container').first();
                await expect(smallContainer).toBeVisible();
                const container = await smallContainer.boundingBox();
                if (containerSize.width === undefined) {
                    expectCloseTo(container?.height, containerSize.height);
                } else {
                    expectCloseTo(container?.width, containerSize.width);
                }
            }

            // * Verify the dimensions of the thumbnail
            const thumbnailBox = await thumbnail.boundingBox();
            if ('thumbnailSize' in image && image.thumbnailSize) {
                // The thumbnail of a small image is drawn with a 1px border on each side
                expectCloseTo(thumbnailBox?.height, image.thumbnailSize.height, 2);
                expectCloseTo(thumbnailBox?.width, image.thumbnailSize.width, 2);
            } else {
                expect(thumbnailBox?.width).toBeLessThanOrEqual(originalSize.width);
                expectCloseTo(
                    (thumbnailBox?.width ?? 0) / (thumbnailBox?.height ?? 1),
                    originalSize.width / originalSize.height,
                    1,
                );
            }

            // # Open the file preview from the keyboard, as the hover toolbar re-renders over small images and blocks clicks
            await thumbnail.focus();
            await thumbnail.press('Enter');
            const modal = getFilePreviewModal(page);
            await modal.toBeVisible();

            // * Verify the preview shows the image with the expected alt text and dimensions
            const previewImage = modal.content.locator('img').first();
            await expect(previewImage).toHaveAttribute('alt', 'preview url image');
            await expect(previewImage).toBeVisible();
            const previewBox = await previewImage.boundingBox();
            if ('scaledToFit' in image && image.scaledToFit) {
                expect(previewBox?.width).toBeLessThanOrEqual(originalSize.width);
                expectCloseTo(
                    (previewBox?.width ?? 0) / (previewBox?.height ?? 1),
                    originalSize.width / originalSize.height,
                    1,
                );
            } else {
                // The preview animates open, so wait for it to settle at the original size
                await expect
                    .poll(async () => {
                        const box = await previewImage.boundingBox();
                        return Math.max(
                            Math.abs((box?.height ?? 0) - originalSize.height),
                            Math.abs((box?.width ?? 0) - originalSize.width),
                        );
                    })
                    .toBeLessThanOrEqual(1);
            }

            // # Close the modal
            await modal.close();
        }
    },
);
