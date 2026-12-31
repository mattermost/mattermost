// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ErrorPage, expect, test, testConfig, withPatchedConfig} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {enableExpandedLinkPreviews, expectFileDownloadable} from './helpers';

const tag = ['@file_attachments'];

/**
 * Copies the public link of the file shown in the preview modal and returns it as a path of the current site.
 * The modal's button copies an absolute URL built from the server's site URL, which may not be the URL the
 * browser reaches the server on.
 */
async function copyPublicLink(channelsPage: ChannelsPage) {
    const page = channelsPage.page;
    const modal = channelsPage.filePreviewModal;

    // # Hover over the public link button and verify its tooltip is shown
    await modal.publicLinkButton.hover();
    await expect(modal.publicLinkTooltip).toBeVisible();

    // # Click to copy the public link
    await modal.publicLinkButton.click();
    await expect(modal.publicLinkCopiedButton).toBeVisible();

    // * Verify the clipboard holds the link
    const copied = await page.evaluate(() => navigator.clipboard.readText());
    expect(copied).toContain('/files/');
    const url = new URL(copied);

    return `${url.pathname}${url.search}`;
}

/**
 * @objective Verify a public file link stops working once the post with the file is deleted.
 */
test('MM-T346 Public link related to a deleted post should no longer open the file', {tag}, async ({pw}) => {
    const filename = 'jpg-image-file.jpg';
    const {adminClient, team, user} = await pw.initSetup();

    // # Enable the option for public file links
    await withPatchedConfig(adminClient, {FileSettings: {EnablePublicLink: true}}, async () => {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Make a post with a file attached
        await channelsPage.postMessage('Post with attachment to be deleted', [filename]);
        const post = await channelsPage.getLastPost();
        await post.toContainText('Post with attachment to be deleted');

        // # Open the file preview
        await post.fileThumbnail(filename).click();
        await channelsPage.filePreviewModal.toBeVisible();

        // # Copy the public link
        const publicLink = await copyPublicLink(channelsPage);

        // * Verify the link opens the file
        const response = await page.request.get(publicLink);
        expect(response.status()).toBe(200);

        // # Close the image preview modal
        await channelsPage.filePreviewModal.close();

        // # Delete the post with the attachment
        const postId = await post.getId();
        await post.hover();
        await post.postMenu.openDotMenu();
        await channelsPage.postDotMenu.deleteMenuItem.click();
        await channelsPage.deletePostModal.toBeVisible();
        await channelsPage.deletePostModal.confirm();

        // * The post is removed from the channel
        await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);

        // * Verify the link no longer exists in the system
        await expect.poll(async () => (await page.request.get(publicLink)).status()).toBe(404);

        // Behind a subpath the webapp answers a public file link with its "Team Not Found" page instead of the file
        // error page, so only the link status above is checked there.
        if (!testConfig.subpathMode) {
            // # Open the deleted link in the browser
            await channelsPage.gotoUrl(publicLink);
            const errorPage = new ErrorPage(page);

            // * Verify the attachment not found page is shown
            await expect(errorPage.errorText).toBeVisible();
            await expect(errorPage.fileInfoError).toBeVisible();
            const backLink = errorPage.backLink;
            await expect(backLink).toHaveAttribute('href', '/');
            await backLink.click();
        }
    });
});

/**
 * @objective Verify public links for common file types can be copied and open the file inline.
 */
test('MM-T345 Public links for common file types should open in a new browser tab', {tag}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await enableExpandedLinkPreviews(userClient, user);

    const commonTypeFiles = [
        'jpg-image-file.jpg',
        'gif-image-file.gif',
        'png-image-file.png',
        'tiff-image-file.tif',
        'mp3-audio-file.mp3',
        'mp4-video-file.mp4',
        'mpeg-video-file.mpg',
    ];

    // # Enable the option for public file links
    await withPatchedConfig(adminClient, {FileSettings: {EnablePublicLink: true}}, async () => {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        for (const filename of commonTypeFiles) {
            // # Make a post with a file attached
            await channelsPage.postMessage(filename, [filename]);
            const post = await channelsPage.getLastPost();
            await post.toContainText(filename);

            // # Open the file preview and copy the public link
            await post.fileThumbnail(filename).click();
            await channelsPage.filePreviewModal.toBeVisible();
            const publicLink = await copyPublicLink(channelsPage);

            // # Close the image preview modal
            await channelsPage.filePreviewModal.close();

            // * Verify the link opens the file inline, with the name of the file
            await expectFileDownloadable(page, publicLink, filename, 'inline');
        }
    });
});
