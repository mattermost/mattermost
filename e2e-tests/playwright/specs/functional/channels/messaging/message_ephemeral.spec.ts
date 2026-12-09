// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an ephemeral status message is shown immediately and is gone after a refresh.
 */
test('MM-T2197 Ephemeral message disappears in center after refresh', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Off-Topic and post the offline slash command
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('/offline ');

    // * Verify the ephemeral status message is shown
    const post = await channelsPage.getLastPost();
    await post.toContainText('You are now offline');
    const postId = await post.getId();

    // # Refresh the channel
    await page.reload();
    await channelsPage.toBeVisible();

    // * Verify the ephemeral message is gone
    await expect(channelsPage.centerView.postById(postId)).toHaveCount(0);
    await expect(channelsPage.centerView.container).not.toContainText('You are now offline');
});
