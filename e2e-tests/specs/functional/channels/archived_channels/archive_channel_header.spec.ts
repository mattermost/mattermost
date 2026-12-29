// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the channel header menu of an archived channel no longer offers editing options
 * (archive, channel settings, notification preferences) while still offering the member list.
 */
test('MM-T1717 Archived channel details cannot be edited', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Archive Header ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the channel header menu
    const channelMenu = await channelsPage.openChannelMenu();

    // * Verify the editing options are available for an active channel
    await expect(channelMenu.leaveChannel).toBeVisible();
    await expect(channelMenu.channelSettings).toBeVisible();
    await expect(channelMenu.item(/^Archive Channel$/)).toBeVisible();
    await expect(channelMenu.members).toBeVisible();
    await expect(channelMenu.notificationPreferences).toBeVisible();

    // # Close the menu and archive the channel
    await page.keyboard.press('Escape');
    await expect(channelMenu.container).not.toBeVisible();
    await channelsPage.archiveChannel();

    // # Open the channel header menu again
    const archivedMenu = await channelsPage.openChannelMenu();

    // * Verify the editing options are gone and the member list is still available
    await expect(archivedMenu.item(/^Archive Channel$/)).not.toBeVisible();
    await expect(archivedMenu.channelSettings).not.toBeVisible();
    await expect(archivedMenu.notificationPreferences).not.toBeVisible();
    await expect(archivedMenu.members).toBeVisible();
});
