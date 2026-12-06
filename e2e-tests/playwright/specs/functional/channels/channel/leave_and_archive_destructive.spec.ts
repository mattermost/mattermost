// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Leave Channel and Archive Channel are the destructive items in the channel header menu.
 */
test(
    'MM-T4943_1 Leave and Archive channel actions display as destructive in the channel dropdown menu',
    {tag: '@channel'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the channel menu and the Move to submenu
        const channelMenu = await channelsPage.openChannelMenu();
        await expect(channelMenu.viewInfo).toBeVisible();
        await channelMenu.moveTo.hover();
        await expect(channelsPage.page.getByRole('menuitem', {name: 'Favorites'})).toBeVisible();
        await expect(channelsPage.page.getByRole('menuitem', {name: 'New Category'})).toBeVisible();
        await channelMenu.viewInfo.hover();
        await expect(channelMenu.moveTo).toHaveAttribute('aria-expanded', 'false');

        // * The other menu items are present and are not destructive
        await expect(channelMenu.notificationPreferences).toBeVisible();
        await expect(channelMenu.muteToggle).toBeVisible();
        await expect(channelMenu.members).toBeVisible();
        await expect(channelMenu.channelSettings).toBeVisible();
        await expect(channelMenu.viewInfo).not.toHaveClass(/menu-item--destructive/);

        // * Archive and Leave are marked destructive
        await expect(channelMenu.archiveToggle).toBeVisible();
        await expect(channelMenu.archiveToggle).toHaveClass(/menu-item--destructive/);
        await expect(channelMenu.leaveChannel).toBeVisible();
        await expect(channelMenu.leaveChannel).toHaveClass(/menu-item--destructive/);
    },
);

/**
 * @objective Verify Leave Channel is the destructive item in the sidebar channel menu.
 */
test(
    'MM-T4943_2 Leave channel actions display as destructive in the Edit Channel Menu',
    {tag: '@channel'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the sidebar menu for Off-Topic
        await channelsPage.sidebarLeft.openChannelMenu('off-topic');
        const menu = page.getByRole('menu', {name: /channel menu/i});
        await expect(menu).toBeVisible();

        const favorite = menu.getByRole('menuitem', {name: 'Favorite'});
        const mute = menu.getByRole('menuitem', {name: 'Mute Channel'});
        const copyLink = menu.getByRole('menuitem', {name: 'Copy Link'});
        const addMembers = menu.getByRole('menuitem', {name: 'Add Members'});
        const moveTo = menu.getByRole('menuitem', {name: 'Move to...'});
        const leave = menu.getByRole('menuitem', {name: 'Leave Channel'});

        // * The ordinary actions are present and Leave Channel is the destructive one
        await expect(favorite).toBeVisible();
        await expect(favorite).not.toHaveClass(/menu-item--destructive/);
        await expect(mute).toBeVisible();
        await expect(mute).not.toHaveClass(/menu-item--destructive/);
        await expect(copyLink).toBeVisible();
        await expect(copyLink).not.toHaveClass(/menu-item--destructive/);
        await expect(addMembers).toBeVisible();
        await expect(addMembers).not.toHaveClass(/menu-item--destructive/);
        await expect(moveTo).toBeVisible();
        await expect(moveTo).not.toHaveClass(/menu-item--destructive/);
        await expect(leave).toBeVisible();
        await expect(leave).toHaveClass(/menu-item--destructive/);
    },
);
