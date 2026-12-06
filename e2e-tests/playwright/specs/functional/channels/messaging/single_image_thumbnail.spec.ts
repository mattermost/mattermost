// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a single image in standard message display shows a thumbnail without the file name, and is capped at 350px.
 */
test('MM-T4861 Show single image thumbnails in standard mode', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'off-topic');
    const filename = 'huge-image.jpg';
    const message = `image in standard display ${pw.random.id()}`;

    // # Use standard (clean) message display
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'clean'},
    ]);

    // # Post an image with a message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.postMessage(message, [filename]);

    const post = await channelsPage.getLastPost();

    // * The message is shown, the file name is not, and the thumbnail is capped at 350px.
    // The collapse control is display:none until the image is hovered.
    await post.toContainText(message);
    await expect(post.container.getByText(filename)).toHaveCount(0);
    await expect(post.getFileAttachmentThumbnail(filename)).toBeVisible();
    const image = post.container.locator('.file__image').last();
    await image.hover();
    await expect(image.locator('button.single-image-view__toggle')).toBeVisible();
    await expect(image.locator('.image-loaded img').first()).toHaveCSS('max-height', '350px');
});

/**
 * @objective Verify a single image attachment shows its preview without the filename in standard message display, and the preview can be collapsed.
 */
test('MM-T1796 Standard view: Show single image thumbnail', {tag: '@messaging'}, async ({pw}) => {
    // # Post one image in standard message display
    // * Verify its preview hides the filename and can be collapsed
    await verifySingleImageThumbnail(pw, 'clean');
});

/**
 * @objective Verify a single image attachment shows its preview without the filename in compact message display, and the preview can be collapsed.
 */
test('MM-T1797 Compact view: Show single image thumbnail', {tag: '@messaging'}, async ({pw}) => {
    // # Post one image in compact message display
    // * Verify its preview hides the filename and can be collapsed
    await verifySingleImageThumbnail(pw, 'compact');
});

async function verifySingleImageThumbnail(pw: PlaywrightExtended, messageDisplay: 'clean' | 'compact') {
    const filename = 'image-100x20.jpg';
    const {team, user, userClient} = await pw.initSetup();
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: messageDisplay},
    ]);

    // # Post one small image with some text
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`image ${pw.random.id()}`, [filename]);
    const image = (await channelsPage.getLastPost()).container.locator('.file__image').last();

    // * Verify the expanded preview hides the filename and can be collapsed.
    // The collapse control is display:none until the image is hovered.
    await image.hover();
    await expect(image.getByTestId('image-name')).toHaveCount(0);
    const toggle = image.locator('button.single-image-view__toggle');
    await expect(toggle).toHaveAttribute('data-expanded', 'true');
    await expect(image.locator('img[src*="preview"]')).toBeVisible();
    await toggle.click();
    await expect(toggle).toHaveAttribute('data-expanded', 'false');
    await expect(image.locator('img[src*="preview"]')).toHaveCount(0);
}
