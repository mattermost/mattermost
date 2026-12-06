// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

/**
 * @objective Verify a markdown image with a file extension renders in the post and opens in the preview.
 */
test('MM-T1 - Image URL in markdown format opens correctly in preview modal', {tag: '@messaging'}, async ({pw}) => {
    const imageUrl = `${fileServerUrl}/image-small-height.png`;

    // # Post a markdown image and open its preview
    // * The preview shows that image
    await openMarkdownImage(pw, {
        lead: 'This is a test message with an image.',
        imageUrl,
        src: /image-small-height\.png/,
    });
});

/**
 * @objective Verify a markdown image whose URL has no file extension still renders and opens in the preview.
 */
test(
    'MM-T2 - Image URL without file extension in markdown format opens correctly in preview modal',
    {tag: '@messaging'},
    async ({pw}) => {
        // # Post a markdown image whose URL has no file extension and open its preview
        // * The preview shows that image
        await openMarkdownImage(pw, {
            lead: 'This is a test message with an image without extension.',
            imageUrl: `${fileServerUrl}/public`,
            src: /\/public(?:\?|$)/,
        });
    },
);

async function openMarkdownImage(
    pw: PlaywrightExtended,
    {lead, imageUrl, src}: {lead: string; imageUrl: string; src: RegExp},
) {
    const {adminClient, user, team} = await pw.initSetup();
    const previous = await adminClient.getConfig();
    const patched = await adminClient.patchConfig({
        ImageProxySettings: {...previous.ImageProxySettings, Enable: false},
    });

    try {
        // # Post text around a markdown image
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const trail = 'This text should appear after the image.';
        await channelsPage.postMessage(`${lead}![test image](${imageUrl}) ${trail}`);

        // * The post keeps the surrounding text and shows the image
        const post = await channelsPage.getLastPost();
        await post.toContainText(lead);
        await post.toContainText(trail);
        const image = post.getInlineImage('test image');
        await expect(image).toBeVisible();
        await expect(image).toHaveClass(/markdown-inline-img/);
        await expect(image).not.toHaveClass(/broken-image/);

        // # Open the preview. A hover bar can cover the image, so click the element itself.
        await image.evaluate((element: HTMLElement) => element.click());

        // * The preview shows that image, then closes
        await channelsPage.imagePreviewModal.toBeVisible();
        await expect(channelsPage.imagePreviewModal.image).toHaveAttribute('src', src);
        await channelsPage.imagePreviewModal.container.getByRole('button', {name: 'Close'}).click();
        await expect(channelsPage.imagePreviewModal.container).not.toBeVisible();
    } finally {
        await patched.restore();
    }
}
