// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a long post with four images can be expanded and its attachments cycled in the file preview.
 */
test('MM-T105 Long post with multiple attachments', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(120000);
    const {user, team} = await pw.initSetup();
    const filename = 'small-image.png';
    const filePath = path.join(assetPath, filename);
    const longText = Array.from({length: 80}, () => 'The quick brown fox jumps over the lazy dog.').join('\n');

    // # Attach four images and post a long message
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.container.locator('input[type="file"]').setInputFiles([filePath, filePath, filePath, filePath]);
    await expect(postCreate.filePreviewItems).toHaveCount(4, {timeout: 30000});
    await postCreate.writeMessage(longText);
    await postCreate.sendMessage();

    const post = await channelsPage.getLastPost();
    const showMore = post.container.locator('#showMoreButton');
    const tiles = post.container.getByTestId('media-gallery-tile');

    // * The post is collapsed and shows four image tiles
    await showMore.scrollIntoViewIfNeeded();
    await expect(showMore).toBeVisible();
    await expect(showMore).toHaveText('Show more');
    await expect(tiles).toHaveCount(4);
    for (let i = 0; i < 4; i++) {
        await expect(tiles.nth(i)).toHaveAttribute('data-file-name', filename);
    }

    // # Open the first image and step through the rest
    await tiles.first().click();
    const modals = page.locator('.file-preview-modal');
    await expect(modals.first()).toBeVisible();
    await expect(modals.first()).toContainText('1 of 4');
    for (let index = 2; index <= 4; index++) {
        await page.locator('#previewArrowRight').click();
        await expect(modals.first()).toContainText(`${index} of 4`);
    }

    // # Close the preview
    await page.keyboard.press('Escape');
    await expect(modals).toHaveCount(0);
});
