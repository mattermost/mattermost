// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a long post can be expanded and collapsed, including when the post contains markdown.
 */
test('MM-T104 Show more and Show less on a long post', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const paragraph = 'This is a long post with **bold markdown** and a [link](https://example.com). ';
    const message = paragraph.repeat(120);

    // # Post a long markdown message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const post = await channelsPage.getLastPost();
    const showMore = post.container.locator('#showMoreButton');

    // * Verify the post is collapsed
    await expect(showMore).toBeVisible();
    await expect(showMore).toHaveText('Show more');

    // # Expand the post
    await showMore.click();

    // * Verify the post is expanded
    await expect(showMore).toHaveText('Show less');
    await expect(post.container.locator('strong', {hasText: 'bold markdown'}).first()).toBeVisible();

    // # Collapse the post
    await showMore.click();

    // * Verify the post is collapsed again
    await expect(showMore).toHaveText('Show more');
});
