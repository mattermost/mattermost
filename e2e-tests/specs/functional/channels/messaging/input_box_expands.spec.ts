// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {growUntilMax, reveal, roundedHeight} from './helpers';

/**
 * @objective Verify the main composer grows as lines are added, stops at a maximum, and leaves the post in view.
 */
test('MM-T207 Input box on main thread can expand with RHS closed', {tag: '@messaging'}, async ({pw}) => {
    test.setTimeout(120000);
    const {channelsPage, page, oldest} = await openChannelWithHistory(pw);

    // * The right-hand side is closed
    await expect(channelsPage.sidebarRight.closeButton).not.toBeVisible();

    const input = channelsPage.centerView.postCreate.input;
    await input.fill('');

    // # Grow the composer until it stops, while the latest post stays in view
    await page.getByText('marker 29', {exact: true}).scrollIntoViewIfNeeded();
    const maxHeight = await growUntilMax(input);
    await input.press('Shift+Enter');
    expect(roundedHeight(await input.boundingBox())).toBe(maxHeight);
    await expect(page.getByText('marker 29', {exact: true})).toBeVisible();

    // # Clear the composer, scroll to an older post, and grow it again
    await input.fill('');
    await reveal(channelsPage, oldest);
    await growUntilMax(input);

    // * The older post is still visible
    await expect(oldest).toBeVisible();
});

async function openChannelWithHistory(pw: PlaywrightExtended) {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Expand ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    for (let i = 0; i < 30; i++) {
        await userClient.createPost({channel_id: channel.id, message: `marker ${i}`});
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();
    return {channelsPage, page, oldest: page.getByText('marker 0', {exact: true})};
}
