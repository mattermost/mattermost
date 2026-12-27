// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify messages sent in quick succession stay in the order they were sent.
 */
test('MM-T3309 Posts do not change order when being sent quickly', {tag: '@messaging'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # Send 9 down through 0 as fast as the composer will take them
    const box = channelsPage.centerView.postCreate.input;
    for (let i = 9; i >= 0; i--) {
        await box.pressSequentially(String(i), {delay: 0});
        await box.press('Enter');
        await expect(box).toHaveValue('');
    }

    // * Verify the ten posts read 9 through 0 from oldest to newest
    const posts = channelsPage.centerView.postViews;
    const total = await posts.count();
    for (let i = 0; i < 10; i++) {
        await expect(posts.nth(total - 10 + i).locator('.post-message__text p')).toHaveText(String(9 - i));
    }
});
