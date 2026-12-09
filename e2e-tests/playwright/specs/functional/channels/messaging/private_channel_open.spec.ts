// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Find Channels opens a private channel when it is highlighted with the arrow keys and confirmed with Enter.
 */
test('MM-T1225 CTRL/CMD+K - Open private channel using arrow keys and Enter', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const prefix = `parrow${pw.random.id()}`;
    const channelA = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `${prefix}-a`,
            displayName: `${prefix} A`,
            type: 'P',
            unique: false,
        }),
    );
    const channelB = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `${prefix}-b`,
            displayName: `${prefix} B`,
            type: 'P',
            unique: false,
        }),
    );
    await adminClient.addToChannel(user.id, channelA.id);
    await adminClient.addToChannel(user.id, channelB.id);

    // # Open Find Channels from Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await page.keyboard.press('Control+k');
    await channelsPage.findChannelsModal.toBeVisible();

    // # Type the shared prefix, move the highlight to the second private channel, and press Enter
    await channelsPage.findChannelsModal.input.fill(prefix);
    const optionA = channelsPage.findChannelsModal.container.getByRole('option', {name: channelA.display_name});
    const optionB = channelsPage.findChannelsModal.container.getByRole('option', {name: channelB.display_name});
    await expect(optionA).toBeVisible();
    await expect(optionB).toBeVisible();
    await expect(optionA).toHaveClass(/suggestion--selected/);
    await channelsPage.findChannelsModal.input.press('ArrowDown');
    await expect(optionB).toHaveClass(/suggestion--selected/);
    await channelsPage.findChannelsModal.input.press('Enter');

    // * Verify the highlighted private channel opens and the message box is focused
    await channelsPage.centerView.header.toHaveTitle(channelB.display_name);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channelB.name}`));
    await expect(channelsPage.centerView.postCreate.input).toBeFocused();
});
