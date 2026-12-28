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

    // # Send a first message with Enter, retrying until the composer takes it: it ignores Enter for 500 ms after a channel opens
    const box = channelsPage.centerView.postCreate.input;
    await expect(async () => {
        await box.fill('hello');
        await box.press('Enter');
        await expect(box).toHaveValue('', {timeout: 1000});
    }).toPass();

    // # Send 9 down through 0 as fast as the composer will take them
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
