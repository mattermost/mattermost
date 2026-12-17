// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, setupFileServer, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

const firstMessage = 'This is the first post';
const lastMessage = 'This is the last post';

/**
 * @objective Verify fixed-width, centered channel display does not change the height of posts or their attachments.
 */
test('MM-T2368 Fixed width', {tag: '@scroll'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const previous = await adminClient.getConfig();
    const previewHost = new URL(fileServerUrl).hostname;

    try {
        // # Allow link previews of the local OpenGraph fixture
        await adminClient.patchConfig({
            ServiceSettings: {
                EnableLinkPreviews: true,
                AllowedUntrustedInternalConnections: previewHost,
            },
        });
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'link_previews', value: 'true'},
            {user_id: user.id, category: 'display_settings', name: 'collapse_previews', value: 'false'},
        ]);

        const channel = await userClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'fixed-width',
                displayName: 'Fixed width',
                type: 'O',
                unique: true,
            }),
        );

        // # Post text, a link preview, an inline image, and file attachments
        await userClient.createPost({channel_id: channel.id, message: firstMessage});
        await userClient.createPost({channel_id: channel.id, message: `${fileServerUrl}/opengraph.html`});
        await userClient.createPost({
            channel_id: channel.id,
            message: `before ![small image](${fileServerUrl}/small-image.png) after`,
        });
        await userClient.createTestPost(
            {channel_id: channel.id, message: 'Attached with mattermost-icon_128x128.png'},
            ['mattermost-icon_128x128.png'],
        );
        await userClient.createTestPost({channel_id: channel.id, message: 'Attached with gif-image-file.gif'}, [
            'gif-image-file.gif',
        ]);
        await userClient.createTestPost({channel_id: channel.id, message: 'Attached with sample_text_file.txt'}, [
            'sample_text_file.txt',
        ]);
        await userClient.createTestPost({channel_id: channel.id, message: 'Attached with pdf-cmap-canary.pdf'}, [
            'pdf-cmap-canary.pdf',
        ]);
        await userClient.createPost({channel_id: channel.id, message: lastMessage});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify full-width display, then record component heights
        await expect(channelsPage.page.getByTestId('postContent').first()).not.toHaveClass(/\bcenter\b/);
        const before = await componentHeights(channelsPage);

        // # Switch channel display to fixed width, centered
        const settings = await channelsPage.globalHeader.openSettings();
        const display = await settings.openDisplayTab();
        await display.expandSection('channelDisplayMode');
        await display.container.getByLabel('Fixed width, centered').click();
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();
        await settings.close();
        await page.reload();
        await channelsPage.toBeVisible();

        // * Verify every post is centered and none of the recorded heights changed
        const contents = channelsPage.page.getByTestId('postContent');
        const count = await contents.count();
        expect(count).toBeGreaterThan(0);
        for (let i = 0; i < count; i++) {
            await expect(contents.nth(i)).toHaveClass(/\bcenter\b/);
        }
        expect(await componentHeights(channelsPage)).toEqual(before);
    } finally {
        await adminClient.patchConfig({
            ServiceSettings: {
                EnableLinkPreviews: previous.ServiceSettings.EnableLinkPreviews,
                AllowedUntrustedInternalConnections: previous.ServiceSettings.AllowedUntrustedInternalConnections,
            },
        });
    }
});

async function componentHeights(channelsPage: ChannelsPage) {
    const firstPost = await revealPost(channelsPage, firstMessage);
    const linkPost = await revealPost(channelsPage, 'opengraph.html');
    const inlinePost = await revealPost(channelsPage, 'before');
    const iconPost = await revealPost(channelsPage, 'mattermost-icon_128x128.png');
    const gifPost = await revealPost(channelsPage, 'gif-image-file.gif');
    const textPost = await revealPost(channelsPage, 'sample_text_file.txt');
    const pdfPost = await revealPost(channelsPage, 'pdf-cmap-canary.pdf');
    const lastPost = await revealPost(channelsPage, lastMessage);

    const inlineImage = inlinePost.getInlineImage('small image');
    await expect
        .poll(async () => inlineImage.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0))
        .toBe(true);
    const previewImage = linkPost.getLinkPreview().image;
    await expect(previewImage).toBeVisible();

    return {
        username: await boxHeight(channelsPage.page.locator('button.user-popover').first()),
        firstPost: await boxHeight(firstPost.messageText),
        lastPost: await boxHeight(lastPost.messageText),
        icon: await boxHeight(iconPost.getFileAttachmentThumbnail('mattermost-icon_128x128.png')),
        gif: await boxHeight(gifPost.getFileAttachmentThumbnail('gif-image-file.gif')),
        textFile: await boxHeight(textPost.fileAttachmentList),
        pdfFile: await boxHeight(pdfPost.fileAttachmentList),
        inlineImage: await boxHeight(inlineImage),
        linkPreview: await boxHeight(previewImage),
    };
}

async function revealPost(channelsPage: ChannelsPage, text: string) {
    const container = channelsPage.page.locator('#postListScrollContainer').last();
    const needle = channelsPage.centerView.container.getByText(text).last();
    for (let step = 0; step <= 8; step++) {
        if ((await needle.count()) > 0) {
            await needle.scrollIntoViewIfNeeded();
            return channelsPage.centerView.getPostByText(text);
        }
        await container.evaluate((element, index) => {
            const maxScroll = element.scrollHeight - element.clientHeight;
            element.scrollTop = maxScroll * (index / 8);
        }, step);
    }
    return channelsPage.centerView.getPostByText(text);
}

async function boxHeight(locator: Locator) {
    await locator.scrollIntoViewIfNeeded();
    await expect(locator).toBeVisible();
    const box = await locator.boundingBox();
    expect(box).not.toBeNull();
    return Math.round(box!.height);
}
