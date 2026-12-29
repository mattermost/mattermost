// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Cmd/Ctrl+K opens the channel switcher and selecting a channel navigates to it.
 */
test('MM-T266 Using CTRL/CMD+K to show Channel Switcher', {tag: '@account_setting'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Create more test channels
    let target = await adminClient.getChannelByName(team.id, 'off-topic');
    for (let i = 0; i < 14; i++) {
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'channel-switcher',
                displayName: `Channel Switcher ${i}`,
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        target = channel;
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the channel switcher
    await channelsPage.centerView.postCreate.input.press('ControlOrMeta+k');

    // * The hint is visible
    await expect(
        page.getByText('Type to find a channel. Use UP/DOWN to browse, ENTER to select, ESC to dismiss.'),
    ).toBeVisible();

    // # Type the channel display name
    const modal = channelsPage.findChannelsModal;
    await modal.input.fill(target.display_name);

    // * The suggestion list is visible
    await expect(modal.searchList.first()).toBeVisible();

    // # Select the channel
    await modal.input.press('Enter');

    // * The app navigates to the channel
    await channelsPage.expectOnTeamChannel(team.name, target.name);
    await expect(channelsPage.centerView.header.title).toContainText(target.display_name);

    // * The channel is visible in the sidebar
    await expect(channelsPage.sidebarLeft.item(target.name)).toBeVisible();
});
