// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a direct message can be muted and unmuted from the channel menu.
 */
test('MM-T1536 Mute and unmute a direct message', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'dm'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const {client: otherClient} = await pw.makeClient(otherUser);
    const dm = await otherClient.createDirectChannel([user.id, otherUser.id]);
    await otherClient.createPost({channel_id: dm.id, message: 'Hello'});

    // # Open the direct message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();

    // # Mute it
    const muteMenu = await channelsPage.openChannelMenu();
    await muteMenu.muteToggle.click();

    // * Verify the sidebar item is muted
    const item = channelsPage.sidebarLeft.container.locator(`#sidebarItem_${otherUser.username}`);
    await expect(item).toHaveClass(/muted/);

    // # Unmute it
    const unmuteMenu = await channelsPage.openChannelMenu();
    await unmuteMenu.muteToggle.click();

    // * Verify the sidebar item is not muted
    await expect(item).not.toHaveClass(/muted/);
});
