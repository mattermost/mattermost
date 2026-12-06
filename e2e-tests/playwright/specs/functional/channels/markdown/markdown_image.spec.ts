// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const iconUrl =
    'https://raw.githubusercontent.com/mattermost/mattermost/master/e2e-tests/cypress/tests/fixtures/mattermost-icon_128x128.png';
const faviconUrl = 'https://github.githubassets.com/favicon.ico';
const wideImageUrl =
    'https://raw.githubusercontent.com/mattermost/mattermost/master/e2e-tests/cypress/tests/fixtures/image-small-height.png';
const smallImageUrl =
    'https://raw.githubusercontent.com/mattermost/mattermost/master/e2e-tests/cypress/tests/fixtures/small-image.png';

/**
 * @objective Verify a linked inline Markdown image renders through the image proxy at its natural size.
 */
test('with in-line images 1', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage}) => {
        // # Post a linked inline image
        await channelsPage.postMessage(`Mattermost/platform build status:  [![Build Status](${iconUrl})](${iconUrl})`);

        // * Verify the image, its link, and its loaded size
        const post = await channelsPage.getLastPost();
        await expect(post.body).toContainText('Mattermost/platform build status:');
        const image = post.getInlineImage('Build Status');
        await expect(image).toBeVisible();
        await expect(image).toHaveClass(/markdown-inline-img/);
        await expect(image).toHaveClass(/markdown-inline-img--hover/);
        await expect(image).toHaveAttribute('src', new RegExp(`/api/v4/image\\?url=${encodeURIComponent(iconUrl)}`));
        await expectLoaded(image);
        await expect(image).toHaveCSS('width', '128px');
        const box = await image.boundingBox();
        expect(box).not.toBeNull();
        expect(Math.abs(box!.height - 128)).toBeLessThanOrEqual(2);
    });
});

/**
 * @objective Verify a small inline Markdown image renders through the image proxy and can be clicked.
 */
test('with in-line images 2', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage}) => {
        // # Post an inline icon image
        await channelsPage.postMessage(`GitHub favicon:  ![Github](${faviconUrl})`);

        // * Verify the icon image, its classes, and its loaded size
        const post = await channelsPage.getLastPost();
        await expect(post.body).toContainText('GitHub favicon:');
        const image = post.getInlineImage('Github');
        await expect(image).toBeVisible();
        await expect(image).toHaveClass(/markdown-inline-img/);
        await expect(image).toHaveClass(/markdown-inline-img--hover/);
        await expect(image).toHaveClass(/cursor--pointer/);
        await expect(image).toHaveClass(/a11y--active/);
        await expect(image).toHaveAttribute('src', new RegExp(`/api/v4/image\\?url=${encodeURIComponent(faviconUrl)}`));
        await expect(image).toHaveCSS('height', '32px');
        await expect(image).toHaveCSS('width', '32px');
    });
});

/**
 * @objective Verify clicking an inline Markdown image opens the file preview.
 */
test('opens image preview window when image is clicked', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage, page}) => {
        // # Post an inline image and click it
        await channelsPage.postMessage(`![test image](${wideImageUrl})`);
        const post = await channelsPage.getLastPost();
        const image = post.getInlineImage('test image');
        await expectLoaded(image);
        const box = await image.boundingBox();
        expect(box).not.toBeNull();
        expect(Math.abs(box!.height - 25)).toBeLessThanOrEqual(2);
        expect(Math.abs(box!.width - 340)).toBeLessThanOrEqual(2);
        await image.click();

        // * Verify the file preview opens, then close it
        const modal = page.locator('.file-preview-modal');
        await expect(modal).toBeVisible();
        await modal.getByRole('button', {name: 'Close'}).click();
        await expect(modal).not.toBeVisible();
    });
});

/**
 * @objective Verify clicking an inline icon image opens the file preview.
 */
test('opens file preview window when icon image is clicked', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage, page}) => {
        // # Post an inline icon and click it
        await channelsPage.postMessage(`![Github](${faviconUrl})`);
        const post = await channelsPage.getLastPost();
        const image = post.getInlineImage('Github');
        await expect(image).toBeVisible();
        await expect(image).toHaveCSS('height', '32px');
        await expect(image).toHaveCSS('width', '32px');
        await image.click();

        // * Verify the file preview opens, then close it
        const modal = page.locator('.file-preview-modal');
        await expect(modal).toBeVisible();
        await modal.getByRole('button', {name: 'Close'}).click();
        await expect(modal).not.toBeVisible();
    });
});

/**
 * @objective Verify a Markdown image in the channel header also renders in the header-change system message.
 */
test('channel header is markdown image', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage}) => {
        // # Set the channel header to a Markdown image
        await setChannelHeader(channelsPage, `![MM Logo](${smallImageUrl})`);

        // * Verify the header image is scaled down
        const headerImage = channelsPage.centerView.header.container.locator(
            '#channelHeaderDescription img.markdown-inline-img',
        );
        await expectLoaded(headerImage);
        await expect(headerImage).toHaveClass(/markdown-inline-img--hover/);
        await expect(headerImage).toHaveClass(/cursor--pointer/);
        await expect(headerImage).toHaveClass(/a11y--active/);
        await expect(headerImage).toHaveCSS('height', '18px');

        // * Verify the system message shows the same scaled image
        const systemImage = (await channelsPage.getLastPost()).container.locator('img.markdown-inline-img');
        await expect(systemImage).toBeVisible();
        await expect(systemImage).toHaveClass(/markdown-inline-img--hover/);
        await expect(systemImage).toHaveClass(/markdown-inline-img--scaled-down/);
        await expect(systemImage).toHaveClass(/cursor--pointer/);
        await expect(systemImage).toHaveClass(/a11y--active/);
        await expect(systemImage).toHaveCSS('height', '18px');
    });
});

/**
 * @objective Verify a linked Markdown image in the channel header renders in the header and the system message.
 */
test('channel header is markdown image that is also a link', {tag: '@markdown'}, async ({pw}) => {
    await withImageProxy(pw, async ({channelsPage}) => {
        // # Set the channel header to a linked Markdown image
        await setChannelHeader(channelsPage, `[![Build Status](${smallImageUrl})](${smallImageUrl})`);

        // * Verify the header image is scaled down
        const headerImage = channelsPage.centerView.header.container.locator(
            '#channelHeaderDescription img.markdown-inline-img',
        );
        await expectLoaded(headerImage);
        await expect(headerImage).toHaveClass(/markdown-inline-img--hover/);
        await expect(headerImage).toHaveCSS('height', '18px');

        // * Verify the system message shows the scaled image
        const systemImage = (await channelsPage.getLastPost()).container.locator('img.markdown-inline-img');
        await expect(systemImage).toBeVisible();
        await expect(systemImage).toHaveClass(/markdown-inline-img--hover/);
        await expect(systemImage).toHaveClass(/markdown-inline-img--scaled-down/);
        await expect(systemImage).toHaveCSS('height', '18px');
    });
});

async function withImageProxy(
    pw: PlaywrightExtended,
    run: (session: {
        channelsPage: Awaited<ReturnType<PlaywrightExtended['testBrowser']['login']>>['channelsPage'];
        page: Awaited<ReturnType<PlaywrightExtended['testBrowser']['login']>>['page'];
    }) => Promise<void>,
) {
    const {adminClient, user, team} = await pw.initSetup();
    const previous = await adminClient.getConfig();
    await adminClient.patchConfig({
        ImageProxySettings: {
            ...previous.ImageProxySettings,
            Enable: true,
            ImageProxyType: 'local',
        },
    });

    try {
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
        await adminClient.updateChannelMemberSchemeRoles(offTopic.id, user.id, true, true);
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await run({channelsPage, page});
    } finally {
        await adminClient.patchConfig({ImageProxySettings: previous.ImageProxySettings});
    }
}

async function setChannelHeader(
    channelsPage: Awaited<ReturnType<PlaywrightExtended['testBrowser']['login']>>['channelsPage'],
    header: string,
) {
    const settings = await channelsPage.openChannelSettings();
    const info = await settings.openInfoTab();
    await info.updateHeader(header);
    await info.save();
    await expect(info.saveChangesPanel).toContainText('Settings saved');
    await settings.close();
}

async function expectLoaded(image: Locator) {
    await expect(image).toBeVisible();
    await expect
        .poll(async () => image.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0))
        .toBe(true);
}
