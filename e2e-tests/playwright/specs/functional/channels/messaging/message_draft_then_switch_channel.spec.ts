// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel draft shows a pencil in the sidebar and in Find Channels, and is restored on return.
 */
test('MM-T131 Message Draft Pencil Icon - CTRL/CMD+K and Jump to', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Qx${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const message = 'message draft test';

    // # Open Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * Verify the test channel has no draft pencil yet
    await expect(channelsPage.sidebarLeft.draftIcon(channel.name)).toHaveCount(0);

    // # Open the test channel and type a draft without sending it
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await channelsPage.centerView.postCreate.writeMessage(message);

    // # Switch back to Off-Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    // * Verify the test channel shows a draft pencil
    await channelsPage.centerView.postCreate.input.hover();
    await expect(channelsPage.sidebarLeft.draftIcon(channel.name)).toBeVisible();

    // # Open Find Channels and filter to the channel that holds the draft
    await page.keyboard.press('ControlOrMeta+K');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(channel.display_name.slice(0, 3));
    const result = channelsPage.findChannelsModal.getResult(channel.name);

    // * Verify the filtered result shows a pencil, then return to the channel
    await expect(result.locator('.icon-pencil-outline')).toBeVisible();
    await result.click();

    // * Verify the draft text was restored in the channel composer
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    expect(await channelsPage.centerView.postCreate.getInputValue()).toBe(message);
});
