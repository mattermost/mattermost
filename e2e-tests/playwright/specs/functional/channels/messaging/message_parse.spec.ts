// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a run of slashes that starts an emoticon still renders the emoji and leaves the channel usable.
 */
test('MM-T196 Markdown correctly parses :///// and does not break the channel', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const message = '://///';

    // # Open Off-Topic and post the slash run
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);

    // * Verify it renders as the confused emoji followed by the remaining slashes
    const post = await channelsPage.getLastPost();
    const postId = await post.getId();
    await expect(post.container.locator('.post-message__text')).toContainText(`:confused:${message.slice(2)}`);
    await expect(post.emoticon).toBeVisible();
    await expect(post.emoticon).toHaveAttribute('alt', ':confused:');
    await expect(post.emoticon).toHaveText(':confused:');

    // # Reload the channel
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the same parsed message is still shown
    const reloaded = await channelsPage.centerView.getPostById(postId);
    await expect(reloaded.container.locator('.post-message__text')).toContainText(`:confused:${message.slice(2)}`);
    await expect(reloaded.emoticon).toHaveAttribute('alt', ':confused:');
});
