// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test} from '@mattermost/playwright-lib';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

/**
 * @objective Verify two inline images in the composer preview sit below the post list, do not overlap, and make the composer taller.
 */
test('MM-T186 Markdown preview: inline image', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const image = `![make it so](${fileServerUrl}/mattermost-icon_128x128.png)`;

    // # Record the composer height, then preview two inline images
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');
    const postCreate = channelsPage.centerView.postCreate;
    await postCreate.writeMessage('');
    const initialHeight = (await postCreate.container.boundingBox())?.height ?? 0;
    await postCreate.writeMessage(`${image}\n${image}`);
    await postCreate.togglePreview();

    const images = postCreate.previewArea.locator('img.markdown-inline-img');
    await expect(images).toHaveCount(2);
    await expect.poll(async () => (await images.nth(0).boundingBox())?.height ?? 0).toBeGreaterThan(0);
    await expect.poll(async () => (await images.nth(1).boundingBox())?.height ?? 0).toBeGreaterThan(0);

    const postList = page.locator('#post-list');
    const postListBox = await postList.boundingBox();
    const first = await images.nth(0).boundingBox();
    const second = await images.nth(1).boundingBox();
    expect(postListBox).not.toBeNull();
    expect(first).not.toBeNull();
    expect(second).not.toBeNull();

    // * The images sit below the post list and do not cover each other
    expect(postListBox!.y + postListBox!.height).toBeLessThanOrEqual(first!.y);
    expect(postListBox!.y + postListBox!.height).toBeLessThanOrEqual(second!.y);
    expect(first!.y + first!.height).toBeLessThanOrEqual(second!.y);

    // * The composer is taller than it was before the preview
    const previewHeight = (await postCreate.container.boundingBox())?.height ?? 0;
    expect(previewHeight).toBeGreaterThan(initialHeight);
});
