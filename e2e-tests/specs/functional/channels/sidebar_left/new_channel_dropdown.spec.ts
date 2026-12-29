// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel can be created from the sidebar's new channel dropdown and becomes the active channel.
 */
test('should create a new channel when using the new channel dropdown', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify we are on the new team
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    // # Create a new channel
    const channelName = 'Test Channel';
    await channelsPage.newChannel(channelName, 'O');

    // * Verify the new channel is in the sidebar and is active
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/test-channel`));
    await channelsPage.centerView.header.toHaveTitle(channelName);
    await expect(
        channelsPage.sidebarLeft.container.locator('.SidebarChannel.active').filter({hasText: channelName}),
    ).toBeVisible();
});

/**
 * @objective Verify a public channel the user left can be joined again from the sidebar's browse channels dropdown.
 */
test(
    'should join a new public channel when using the new channel dropdown',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');

        // # Click on the channel menu and select Leave Channel
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();

        // * Verify we switched to Town Square
        await channelsPage.centerView.header.toHaveTitle('Town Square');
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));

        // # Click on the sidebar menu dropdown and select browse channels
        const browseModal = await channelsPage.openBrowseChannelsModal();

        // # Click the Off-Topic channel
        await browseModal.getChannelRow('Off-Topic').click();

        // * Verify the Off-Topic channel is in the sidebar and is active
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
        await expect(
            channelsPage.sidebarLeft.container.locator('.SidebarChannel.active').filter({hasText: 'Off-Topic'}),
        ).toBeVisible();
    },
);
