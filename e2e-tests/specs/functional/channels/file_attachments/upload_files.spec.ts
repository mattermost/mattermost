// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, withPatchedConfig} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    attachFiles,
    expectCloseTo,
    expectFileDownloadable,
    getFilePreviewModal,
    getFileThumbnail,
    postAttachedFiles,
    setMessageDisplay,
} from './helpers';

const tag = '@file_attachments';

const attachmentFilesList = [
    {filename: 'word-file.doc', extension: 'DOC', type: 'document'},
    {filename: 'wordx-file.docx', extension: 'DOCX', type: 'document'},
    {filename: 'powerpoint-file.ppt', extension: 'PPT', type: 'document'},
    {filename: 'powerpointx-file.pptx', extension: 'PPTX', type: 'document'},
    {filename: 'jpg-image-file.jpg', extension: 'JPG', type: 'image'},
];

/**
 * Creates a user with standard message display, and opens the off-topic channel of its team.
 */
async function openOffTopic(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await setMessageDisplay(userClient, user, 'clean');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    return {adminClient, team, user, userClient, channelsPage, page};
}

/**
 * Verifies the download link of the open file preview modal has the file name and can be downloaded.
 */
async function expectModalDownloadLink(channelsPage: ChannelsPage, fileName: string) {
    const modal = getFilePreviewModal(channelsPage.page);
    await expect(modal.downloadLink).toHaveAttribute('download', fileName);
    const href = await modal.downloadLink.getAttribute('href');
    await expectFileDownloadable(channelsPage.page, href as string, fileName, 'attachment');
}

/**
 * @objective Verify the image thumbnail keeps its aspect ratio in the RHS, also when the RHS is expanded.
 */
test('MM-T336 Image thumbnail - expanded RHS', {tag}, async ({pw}) => {
    const filename = 'huge-image.jpg';
    const aspectRatio = 1920 / 1280;
    const {channelsPage} = await openOffTopic(pw);

    // # Post an image in the center channel
    await attachFiles(channelsPage, [filename]);
    await postAttachedFiles(channelsPage);

    // # Click the reply arrow to open the reply thread in the RHS
    const post = await channelsPage.getLastPost();
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify the image thumbnail has the same aspect ratio
    const thumbnail = getFileThumbnail(channelsPage.sidebarRight.container, filename);
    await expect(thumbnail).toBeVisible();
    let box = await thumbnail.boundingBox();
    expectCloseTo((box?.width ?? 0) / (box?.height ?? 1), aspectRatio, 0.05);

    // # Expand the RHS
    await channelsPage.sidebarRight.expand();

    // * Verify the image thumbnail has the same aspect ratio
    await expect(thumbnail).toBeVisible();
    box = await thumbnail.boundingBox();
    expectCloseTo((box?.width ?? 0) / (box?.height ?? 1), aspectRatio, 0.05);

    // # Close the RHS
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify the file name link on the thumbnail of documents and images can be downloaded, from the post and
 * from the preview modal.
 */
test('MM-T340 Download - File name link on thumbnail', {tag}, async ({pw}) => {
    const {channelsPage, page} = await openOffTopic(pw);

    for (const file of attachmentFilesList) {
        // # Attach the file and post a message
        await channelsPage.postMessage('hello', [file.filename]);
        const post = await channelsPage.getLastPost();
        await post.toContainText('hello');

        if (file.type === 'document') {
            // * Verify the download link allows downloading instead of navigating
            const downloadLink = post.container.getByLabel('download').first();
            await expect(downloadLink).toHaveAttribute('download', file.filename);
            const href = await downloadLink.getAttribute('href');
            await expectFileDownloadable(page, href as string, file.filename, 'attachment');

            // * Verify the file name and the extension are shown in the attachment
            await expect(post.container.getByText(file.filename).first()).toBeVisible();

            // # Click the extension to open the preview
            await post.container.getByText(file.extension, {exact: true}).click();
        } else {
            // # Click the image thumbnail to open the preview
            await getFileThumbnail(post.container, file.filename).click();
        }

        // * Verify the preview modal is opened and its download button has the right file name
        await getFilePreviewModal(page).toBeVisible();
        await expectModalDownloadLink(channelsPage, file.filename);

        // # Close the modal
        await getFilePreviewModal(page).close();
    }
});

/**
 * @objective Verify the preview of non-SVG image files has a download link with the right file name.
 */
test('MM-T341 Download link on preview - Image file (non SVG)', {tag}, async ({pw}) => {
    const {channelsPage, page} = await openOffTopic(pw);
    const imageFilenames = [
        'bmp-image-file.bmp',
        'png-image-file.png',
        'jpg-image-file.jpg',
        'gif-image-file.gif',
        'tiff-image-file.tif',
    ];

    for (const filename of imageFilenames) {
        // # Post the image and open its preview
        await channelsPage.postMessage('hello', [filename]);
        const post = await channelsPage.getLastPost();
        await post.toContainText('hello');
        await getFileThumbnail(post.container, filename).click();

        // * Verify the preview modal is opened and its download button has the right file name
        await getFilePreviewModal(page).toBeVisible();
        await expectModalDownloadLink(channelsPage, filename);

        // # Close the modal
        await getFilePreviewModal(page).close();
    }
});

/**
 * @objective Verify a posted image is not shown in a loading state while new posts arrive in the channel.
 */
test('MM-T12 Loading indicator when posting images', {tag}, async ({pw}) => {
    const {channelsPage, page, team, user, userClient, adminClient} = await openOffTopic(pw);
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');

    // # Post an image in the center channel
    await attachFiles(channelsPage, ['huge-image.jpg']);
    await postAttachedFiles(channelsPage);

    // # Reload the page
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the image container is visible
    const imageContainer = page.locator('.image-container').first();
    await expect(imageContainer).toBeVisible();

    for (let i = 0; i < 5; i++) {
        // # The user creates posts in the channel
        const message = `message ${i}`;
        await userClient.createPost({channel_id: channel.id, user_id: user.id, message});
        await channelsPage.centerView.waitUntilLastPostContains(message);

        // * Verify the image is not loading for each post
        await expect(imageContainer).toBeVisible();
        await expect(imageContainer.locator('.image-loading__container')).toHaveCount(0);
    }
});

/**
 * @objective Verify five files attached to one message are previewed as thumbnails while uploading, in a scrollable
 * list, and are all posted.
 */
test('MM-T337 CTRL/CMD+U - Five files on one message, thumbnails while uploading', {tag}, async ({pw}) => {
    const {channelsPage} = await openOffTopic(pw);
    const postCreate = channelsPage.centerView.postCreate;

    // # Attach the same image five times
    await attachFiles(channelsPage, Array(5).fill('huge-image.jpg'));
    const thumbnails = postCreate.filePreviewItems.locator('.post-image__thumbnail .post-image');
    await expect(thumbnails).toHaveCount(5);

    // * Verify the first thumbnails are visible and the last one is out of the visible area of the list
    for (let i = 0; i < 3; i++) {
        await expect(thumbnails.nth(i)).toBeInViewport();
    }
    await expect(thumbnails.nth(4)).not.toBeInViewport();

    // # Scroll the list to the right
    await postCreate.container.locator('.file-preview__container').evaluate((element: HTMLElement) => {
        element.scrollLeft = element.scrollWidth;
    });

    // * Verify the first thumbnails are now out of the visible area and the last one is visible
    for (let i = 0; i < 2; i++) {
        await expect(thumbnails.nth(i)).not.toBeInViewport();
    }
    await expect(thumbnails.nth(4)).toBeInViewport();

    // # Post the message
    await postCreate.postMessage('test');

    // * Verify the five files are posted
    const post = await channelsPage.getLastPost();
    await expect(post.fileAttachmentList.locator('[data-testid="media-gallery-tile"]')).toHaveCount(5);
});

/**
 * @objective Verify an image can be attached and posted in the mobile view, with valid download links in the
 * composer and in the post.
 */
test('MM-T338 Image Attachment Upload in Mobile View', {tag}, async ({pw}) => {
    const {channelsPage, page} = await openOffTopic(pw);
    const imageFilename = 'jpg-image-file.jpg';

    // # Set the viewport to mobile
    await page.setViewportSize({width: 375, height: 667});

    // * Verify the + menu, which holds attach, is present
    await expect(page.getByRole('button', {name: 'Message options'})).toBeVisible();

    // # Attach an image but do not post it yet
    await attachFiles(channelsPage, [imageFilename]);

    // * Verify the file name and type are shown in the composer
    const postCreate = channelsPage.centerView.postCreate;
    await expect(postCreate.container.getByText(imageFilename)).toBeVisible();
    await expect(postCreate.container.getByText('JPG', {exact: true})).toBeVisible();

    // * Verify the image of the preview has a valid source link
    const backgroundImage = await postCreate.container
        .locator('.post-image.normal')
        .evaluate((element: HTMLElement) => getComputedStyle(element).backgroundImage);
    const imageUrl = backgroundImage.match(/url\(["']?([^"')]+)["']?\)/)?.[1];
    expect(imageUrl, `unexpected background-image: ${backgroundImage}`).toBeDefined();
    await expectFileDownloadable(page, imageUrl as string, imageFilename, 'inline');

    // # Post the image
    await postAttachedFiles(channelsPage);
    const post = await channelsPage.getLastPost();

    // # Wait for the posted image to finish loading. While loading, a data URI placeholder shares the same
    // 'file thumbnail' label as the real image, which has no content disposition header.
    await expect(post.body.locator('.image-loading__container')).toHaveCount(0);

    // * Verify the image in the post has a valid source link
    const thumbnail = getFileThumbnail(post.container, imageFilename);
    await expect(thumbnail).toHaveAttribute('src', /^(?!data:)/);
    const src = await thumbnail.getAttribute('src');
    await expectFileDownloadable(page, src as string, imageFilename, 'inline');
});

/**
 * @objective Verify five files of different types can be uploaded in one message, are spaced apart in the post, and
 * can be navigated in the preview modal.
 */
test('MM-T2265 Multiple File Upload - 5 is successful (image, video, code, pdf, audio, other)', {tag}, async ({pw}) => {
    const minimumSeparation = 5;
    const {channelsPage, page} = await openOffTopic(pw);

    // # Upload the files
    await attachFiles(
        channelsPage,
        attachmentFilesList.map(({filename}) => filename),
    );

    // # Post the message
    await channelsPage.centerView.postCreate.postMessage('test');
    const post = await channelsPage.getLastPost();
    await expect(post.fileAttachmentList).toBeVisible();

    // * Verify the attachments have space between them
    const attachments = post.fileAttachmentList.locator(':scope > *');
    await expect(attachments).toHaveCount(5);
    for (let i = 0; i < 4; i++) {
        const first = await attachments.nth(i).locator('.post-image__details').boundingBox();
        const second = await attachments
            .nth(i + 1)
            .locator('.post-image__thumbnail')
            .boundingBox();
        expect(first).not.toBeNull();
        expect(second).not.toBeNull();

        const apart =
            (first?.x ?? 0) + (first?.width ?? 0) + minimumSeparation < (second?.x ?? 0) ||
            (first?.y ?? 0) + (first?.height ?? 0) + minimumSeparation < (second?.y ?? 0);
        expect(apart, `attachment ${i + 1} and ${i + 2} should be apart`).toBe(true);
    }

    // # Open the file preview. The webapp lists the attachments sorted by file name
    const displayedFiles = attachmentFilesList.map(({filename}) => filename).sort();
    const tiles = post.fileAttachmentList.locator('[data-testid="media-gallery-tile"]');
    await ((await tiles.count()) > 0 ? tiles.first() : attachments.first()).click();
    const modal = getFilePreviewModal(page);
    await modal.toBeVisible();

    // * Verify the first file is shown
    await expect(modal.header).toContainText(displayedFiles[0]);

    // # Move to the next file using the right arrow
    await modal.nextButton.click();

    // * Verify the second file is shown
    await expect(modal.header).toContainText(displayedFiles[1]);

    // # Move back to the previous file using the left arrow
    await modal.previousButton.click();

    // * Verify the first file is shown again
    await expect(modal.header).toContainText(displayedFiles[0]);
});

/**
 * @objective Verify an SVG file can be uploaded and posted, showing its details in the composer and in the preview.
 */
test('MM-T2261 Upload SVG and post', {tag}, async ({pw}) => {
    const filename = 'svg.svg';
    const {adminClient, channelsPage, page} = await openOffTopic(pw);

    await withPatchedConfig(adminClient, {ServiceSettings: {EnableSVGs: true}}, async () => {
        // # Attach the file
        await page.reload();
        await channelsPage.toBeVisible();
        await attachFiles(channelsPage, [filename]);

        // * Verify the details of the file preview in the composer
        const filePreview = channelsPage.centerView.postCreate.filePreview;
        await expect(filePreview.locator('.post-image__name')).toContainText(filename);
        await expect(filePreview.locator('.post-image__type')).toContainText('SVG');
        await expect(filePreview.locator('.post-image__size')).toContainText('6KB');
        await expect(filePreview.locator('.post-image__thumbnail > img')).toBeAttached();

        // # Post the message
        await channelsPage.postMessage('hello');
        const post = await channelsPage.getLastPost();
        await post.toContainText('hello');

        // # Open the file preview
        await getFileThumbnail(post.container, filename).click();
        const modal = getFilePreviewModal(page);
        await modal.toBeVisible();

        // * Verify the aspect ratio of the image is maintained
        const box = await modal.content.locator('img').first().boundingBox();
        expectCloseTo((box?.width ?? 0) / (box?.height ?? 1), 1, 1);

        // * Verify the download button has the right file name
        await expectModalDownloadLink(channelsPage, filename);

        // # Close the modal
        await modal.close();
    });
});
