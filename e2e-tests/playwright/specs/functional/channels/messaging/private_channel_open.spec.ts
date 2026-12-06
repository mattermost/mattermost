// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Find Channels opens a private channel when it is highlighted with the arrow keys and confirmed with Enter.
 */
test('MM-T1225 CTRL/CMD+K - Open private channel using arrow keys and Enter', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-arrow',
            displayName: `Private Arrow ${pw.random.id()}`,
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // # Open Find Channels from Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await page.keyboard.press('Control+KeyK');
    await channelsPage.findChannelsModal.toBeVisible();

    // # Type the private channel name, move the highlight with the arrow key, and press Enter
    await channelsPage.findChannelsModal.input.fill(channel.display_name);
    await channelsPage.findChannelsModal.input.press('ArrowDown');
    await channelsPage.findChannelsModal.input.press('Enter');

    // * Verify the private channel opens and the message box is focused
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}`));
    await expect(channelsPage.centerView.postCreate.input).toBeFocused();
});
