// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify members of an archived channel cannot be managed from the member list, even by a channel admin.
 */
test('MM-T1719 Archived channel members cannot be managed', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateUserRoles(user.id, 'system_user system_admin');
    const channel = await adminClient.createPublicChannel(team.id, `Archive Members ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * Verify the Members option is available for the active channel
    const channelMenu = await channelsPage.openChannelMenu();
    await expect(channelMenu.members).toBeVisible();

    // # Close the menu and archive the channel
    await page.keyboard.press('Escape');
    await channelsPage.archiveChannel();

    // # Open the member list from the channel header menu
    const archivedMenu = await channelsPage.openChannelMenu();
    await archivedMenu.members.click();
    await channelsPage.sidebarRight.toBeVisible();

    // * Verify there are no options to change channel roles or membership
    await expect(channelsPage.sidebarRight.container.getByText('Manage', {exact: true})).not.toBeVisible();
    await expect(channelsPage.sidebarRight.manageMembersButton).not.toBeVisible();
});
