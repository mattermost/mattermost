// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

const images = [
    {file: 'image-small-height.png', width: 340, height: 25},
    {file: 'image-small-width.png', width: 22, height: 352},
];

/**
 * @objective Verify an uploaded image keeps its aspect ratio in the center channel and in the right-hand sidebar.
 */
test('MM-T2369 Aspect Ratio is preserved in RHS', {tag: '@scroll'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open a channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    for (const image of images) {
        const postCreate = channelsPage.centerView.postCreate;

        // # Upload the image and post it
        await postCreate.writeMessage(image.file);
        await postCreate.selectFiles(fixtureFile(image.file));
        await postCreate.toHaveFilePreview(image.file);
        await postCreate.sendMessage();

        // * Verify the center image kept its aspect ratio
        const post = await channelsPage.centerView.getPostByText(image.file);
        await expect(post.container.locator('.file-view--single')).toBeVisible();
        await expectAspectRatio(post.container, image.width / image.height);

        // # Open the same post in the right-hand sidebar
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the sidebar image kept its aspect ratio
        await expectAspectRatio(channelsPage.sidebarRight.container, image.width / image.height);

        // # Close the sidebar before the next image
        await channelsPage.sidebarRight.close();
    }
});

function fixtureFile(name: string) {
    const filePath = path.resolve(process.cwd(), '../cypress/tests/fixtures', name);
    const bytes = fs.readFileSync(filePath);
    return new File([bytes], name, {type: 'image/png'});
}

async function expectAspectRatio(scope: Locator, expectedRatio: number) {
    const toggle = scope.locator('.single-image-view__toggle');
    if ((await toggle.count()) > 0 && (await toggle.getAttribute('data-expanded')) === 'false') {
        await toggle.click();
    }

    const image = scope.locator('.file-view--single .image-loaded img');
    await expect(image).toBeVisible();
    await expect
        .poll(async () => image.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0))
        .toBe(true);

    const ratio = await image.evaluate((img: HTMLImageElement) => {
        const box = img.getBoundingClientRect();
        return box.width / box.height;
    });
    expect(Math.abs(ratio - expectedRatio)).toBeLessThan(0.02);
}
