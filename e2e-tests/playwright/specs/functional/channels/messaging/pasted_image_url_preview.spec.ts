// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, testConfig} from '@mattermost/playwright-lib';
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

/**
 * @objective Verify a markdown image is loaded through the image proxy and opens in the preview.
 */
test(
    'MM-T3 - Proxied image URL in markdown format opens correctly in preview modal',
    {tag: '@messaging'},
    async ({pw}) => {
        const imageUrl = `${fileServerUrl}/image-small-height.png`;
        const {adminClient, user, team} = await pw.initSetup();
        const previous = await adminClient.getConfig();
        const allowed = new Set(
            (previous.ServiceSettings?.AllowedUntrustedInternalConnections ?? '').split(/[\s,]+/).filter(Boolean),
        );
        allowed.add(new URL(fileServerUrl).hostname);
        const patched = await adminClient.patchConfig({
            ServiceSettings: {AllowedUntrustedInternalConnections: [...allowed].join(' ')},
            ImageProxySettings: {...previous.ImageProxySettings, Enable: true, ImageProxyType: 'local'},
        });

        try {
            // # Post a markdown image while the image proxy is on.
            // The proxy address uses the container hostname. Catch it before DNS and load the host port.
            const {channelsPage, page} = await pw.testBrowser.login(user);
            // The server rewrites the image to its own site URL. The client wraps that again, and the
            // proxy then redirects to the container hostname. Serve the original file instead.
            const siteHost = new URL(testConfig.siteURL).hostname;
            const baseUrl = testConfig.baseURL.replace(/\/+$/, '');
            await page.route('**/*', async (route) => {
                const current = route.request().url();
                if (
                    !current.includes('/api/v4/image') ||
                    (!current.includes(siteHost) && !current.includes('server'))
                ) {
                    await route.fallback();
                    return;
                }
                const target = new URL(current).searchParams.get('url') ?? '';
                const file = target.includes('/api/v4/image')
                    ? (new URL(target).searchParams.get('url') ?? target)
                    : target;
                const next = `${baseUrl}/api/v4/image?url=${encodeURIComponent(file)}`;
                const response = await route.fetch({url: next});
                await route.fulfill({response});
            });
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();
            const lead = 'This is a test message with a proxied image URL.';
            const trail = 'This text should appear after the image.';
            await channelsPage.postMessage(`${lead}![test image](${imageUrl}) ${trail}`);

            // * The post shows the image through the proxy
            const post = await channelsPage.getLastPost();
            await post.toContainText(lead);
            await post.toContainText(trail);
            const image = post.getInlineImage('test image');
            await expect(image).toBeVisible();
            await expect(image).not.toHaveClass(/broken-image/);

            // # Open the preview
            // * The preview shows the proxied image
            await image.evaluate((element: HTMLElement) => element.click());
            await channelsPage.imagePreviewModal.toBeVisible();
            await expect(channelsPage.imagePreviewModal.image).toHaveAttribute('src', /\/api\/v4\/image\?url=/);
            await channelsPage.imagePreviewModal.container.getByRole('button', {name: 'Close'}).click();
            await expect(channelsPage.imagePreviewModal.container).not.toBeVisible();
        } finally {
            await patched.restore();
        }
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
