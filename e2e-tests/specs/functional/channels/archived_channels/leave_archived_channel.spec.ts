// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user can leave an archived public channel and lands on Town Square.
 */
test('MM-T1685 User can leave archived public channel', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Leave Public ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel and leave it
    await channelsPage.archiveChannel();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // * Verify the user is switched to Town Square
    await expect(page).toHaveURL(/\/channels\/town-square/);
});

/**
 * @objective Verify a user can leave an archived private channel (after confirming) and lands on Town Square.
 */
test('MM-T1686 User can leave archived private channel', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'leave-private',
            displayName: 'Leave Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel and leave it, confirming the prompt
    await channelsPage.archiveChannel();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();
    await channelsPage.confirmModal.confirmButton.click();

    // * Verify the user is switched to Town Square
    await expect(page).toHaveURL(/\/channels\/town-square/);
});
