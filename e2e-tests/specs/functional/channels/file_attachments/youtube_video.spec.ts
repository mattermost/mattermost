// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, withPatchedConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify a YouTube link can be played in the post, collapsed and expanded.
 *
 * @precondition
 * The embedded YouTube player is stubbed in the browser, so the test does not depend on internet access.
 */
test('MM-T2258 YouTube Video play, collapse', {tag: '@file_attachments'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const youtubeUrl = 'https://www.youtube.com/watch?v=gLNmtUEvI5A';

    await withPatchedConfig(adminClient, {ServiceSettings: {EnableLinkPreviews: true}}, async () => {
        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Stub the embedded YouTube player
        await page.route(/youtube(-nocookie)?\.com\/embed\//, (route) =>
            route.fulfill({contentType: 'text/html', body: '<html><body>video</body></html>'}),
        );

        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post the YouTube link
        await channelsPage.postMessage(youtubeUrl);
        const post = await channelsPage.getLastPost();
        await post.toContainText(youtubeUrl);

        // # Click the play button
        await post.container.locator('.play-button').click();

        // * Verify the video is loaded in an iframe
        await expect(post.container.locator('.video-playing iframe')).toBeAttached();

        // # Collapse the video
        await post.container.locator('.post__embed-visibility').click();

        // * Verify the embed container does not exist
        await expect(post.container.locator('.post__embed-container')).toHaveCount(0);

        // # Expand the video
        await post.container.locator('.post__embed-visibility').click();

        // * Verify the play button exists and the video is not played in an iframe
        await expect(post.container.locator('.play-button')).toBeAttached();
        await expect(post.container.locator('.video-playing iframe')).toHaveCount(0);
    });
});
