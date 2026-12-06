// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify posted GIF links render as images at the size of the source GIF.
 */
test('MM-T3318 Posting GIFs', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({ServiceSettings: {EnableLinkPreviews: true}});

    try {
        // # Open Off-Topic
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post a Tenor GIF
        await channelsPage.postMessage('https://media.tenor.com/yCFHzEvKa9MAAAAi/hello.gif');
        const tenor = await channelsPage.getLastPost();
        const tenorImage = tenor.container.locator('.attachment__image').first();

        // * Verify the Tenor image width
        await expect(tenorImage).toBeVisible();
        await expect(tenorImage).toHaveCSS('width', '189px');

        // # Post a Giphy GIF
        await channelsPage.postMessage('https://media.giphy.com/media/XIqCQx02E1U9W/giphy.gif');
        const giphy = await channelsPage.getLastPost();
        const giphyImage = giphy.container.locator('.attachment__image').first();
        await expect(giphyImage).toBeVisible();
        const width = await giphyImage.evaluate((el: HTMLElement) => el.getBoundingClientRect().width);

        // * Verify the Giphy image width
        expect(Math.abs(width - 480)).toBeLessThanOrEqual(2);
    } finally {
        await patched.restore();
    }
});
