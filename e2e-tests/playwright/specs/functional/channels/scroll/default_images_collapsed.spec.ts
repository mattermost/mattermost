// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const filename = 'huge-image.jpg';

/**
 * @objective Verify image previews stay collapsed across reload when that display preference is on.
 */
test('MM-T2370 Default images to collapsed', {tag: '@scroll'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();

    // # Collapse image previews and leave a few messages in the channel
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'collapse_previews', value: 'true'},
    ]);
    const offTopic = await userClient.getChannelByName(team.id, 'off-topic');
    for (let i = 0; i < 10; i++) {
        await userClient.createPost({channel_id: offTopic.id, message: `message ${i}`});
    }

    // # Post an image from the center channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.writeMessage('collapsed image');
    await postCreate.selectFiles(pw.getFileFromAsset(filename));
    await postCreate.toHaveFilePreview(filename);
    await postCreate.sendMessage();

    // * Verify the posted image preview is collapsed
    const posted = await channelsPage.getLastPost();
    await expect(posted.container.getByText(filename)).toBeVisible();
    await expect(posted.getFileAttachmentThumbnail(filename)).toHaveCount(0);
    await expect(posted.container.locator('.single-image-view__toggle')).toHaveAttribute('data-expanded', 'false');
    const collapsedHeight = await posted.container.evaluate((element: HTMLElement) => element.clientHeight);

    // # Reload the channel
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the preview is still collapsed and the post is the same height
    const reloaded = await channelsPage.getLastPost();
    await expect(reloaded.getFileAttachmentThumbnail(filename)).toHaveCount(0);
    expect(await reloaded.container.evaluate((element: HTMLElement) => element.clientHeight)).toBe(collapsedHeight);

    // # Turn collapsed previews off and reload
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'collapse_previews', value: 'false'},
    ]);
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the image preview is shown
    const expanded = await channelsPage.getLastPost();
    await expect(expanded.getFileAttachmentThumbnail(filename)).toBeVisible();
});
