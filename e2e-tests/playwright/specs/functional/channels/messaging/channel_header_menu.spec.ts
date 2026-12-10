// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a guest loses channel-menu actions a member has, and gets them back when promoted.
 */
test('MM-14490 channel menu hides member actions from a guest', {tag: '@messaging'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, team, user} = await pw.initSetup();
    const patched = await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    try {
        const channel = await adminClient.createPublicChannel(team.id, 'Menu Dividers');
        await adminClient.addToChannel(user.id, channel.id);

        // # Open the channel menu as a member
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        let menu = await channelsPage.openChannelMenu();

        // * Verify a member can leave the channel
        await expect(menu.leaveChannel).toBeVisible();
        await page.keyboard.press('Escape');

        // # Demote the user to a guest and reopen the menu
        await adminClient.demoteUserToGuest(user.id);
        await page.reload();
        await channelsPage.toBeVisible();
        menu = await channelsPage.openChannelMenu();

        // * Verify the guest no longer sees Leave Channel
        await expect(menu.leaveChannel).toHaveCount(0);
        await page.keyboard.press('Escape');

        // # Promote the guest back to a member and reopen the menu
        await adminClient.promoteGuestToUser(user.id);
        await page.reload();
        await channelsPage.toBeVisible();
        menu = await channelsPage.openChannelMenu();

        // * Verify Leave Channel is back
        await expect(menu.leaveChannel).toBeVisible();
    } finally {
        await patched.restore();
    }
});

/**
 * @objective Verify leaving a channel from the header menu returns the user to Town Square.
 */
test('MM-24590 leaves a channel from the header menu', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Channel Test Leave');
    await adminClient.addToChannel(user.id, channel.id);

    // # Open the channel and its header menu
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    const menu = await channelsPage.openChannelMenu();

    // # Leave the channel
    await menu.leaveChannel.click();

    // * Verify Town Square is now open
    await channelsPage.centerView.header.toHaveTitle('Town Square');
});
