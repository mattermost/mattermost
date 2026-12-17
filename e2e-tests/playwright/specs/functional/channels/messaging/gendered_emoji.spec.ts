// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify gendered emoji characters render with the matching gendered short name.
 */
test('MM-T1539 Gendered emojis render with the correct gender', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Post a man-gesturing-ok emoji
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('🙆‍♂️');

    // * Verify it rendered as the man emoji
    let post = await channelsPage.getLastPost();
    await expect(post.emoticon.first()).toHaveAttribute('aria-label', ':man-gesturing-ok:');

    // # Post a woman-gesturing-ok emoji
    await channelsPage.postMessage('🙆‍♀️');

    // * Verify it rendered as the woman emoji
    post = await channelsPage.getLastPost();
    await expect(post.emoticon.first()).toHaveAttribute('aria-label', ':woman-gesturing-ok:');
});
