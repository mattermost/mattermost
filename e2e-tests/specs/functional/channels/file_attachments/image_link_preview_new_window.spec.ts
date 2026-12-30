// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, testConfig, withPatchedConfig} from '@mattermost/playwright-lib';

import {enableExpandedLinkPreviews, expectNaturalOrScaledDown, getFilePreviewModal, proxiedImageSrc} from './helpers';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

/**
 * @objective Verify an image link is previewed in the post, opens in the image preview modal without a public link
 * option, and the link itself is reachable.
 */
test('MM-T329 Image link preview', {tag: '@file_attachments'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await enableExpandedLinkPreviews(userClient, user);

    // The in-repo asset is served by the file server instead of a third-party host
    const link = `${fileServerUrl}/image-small-height.png`;
    const expectedSrc = proxiedImageSrc(link);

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
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Post a link to an externally hosted image
            await channelsPage.postMessage(link);
            const post = await channelsPage.getLastPost();

            // # Open the file preview
            const embeddedImage = post.container.locator('.post__embed-container img').first();
            await expect(embeddedImage).toHaveAttribute('src', expectedSrc);
            await embeddedImage.click();

            // * Verify the preview modal opens with the correct image
            const modal = getFilePreviewModal(page);
            await modal.toBeVisible();
            const previewImage = modal.container.getByTestId('imagePreview');
            await expect(previewImage).toHaveAttribute('src', expectedSrc);

            // * Verify the image is rendered with its original proportions, at its natural 340x25 size or scaled down to fit
            const box = await modal.content.locator('img').first().boundingBox();
            expectNaturalOrScaledDown(box, {width: 340, height: 25});

            // * Verify the "Get Public Link" icon does not exist
            await expect(modal.publicLinkButton).toHaveCount(0);

            // # Close the modal
            await modal.close();

            // * Verify the link in the post is the one that was posted and that it can be reached
            const markdownLink = post.container.locator('.markdown__link');
            await expect(markdownLink).toHaveAttribute('href', link);
            const reachableUrl = testConfig.useTestContainers
                ? link.replace(new URL(link).hostname, 'localhost')
                : link;
            const response = await page.request.get(reachableUrl);
            expect(response.status()).toBe(200);
        },
    );
});
