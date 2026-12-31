// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a channel URL that duplicates town-square is rejected, and a new URL can then be saved.
 */
test('MM-T882 Channel URL validation works properly', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'url-validation',
            displayName: 'URL Validation',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const nextUrl = `another-town-square-${pw.random.id()}`;

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Set the display name, then set the URL to town-square
    const settings = await channelsPage.openChannelSettings();
    const info = await settings.openInfoTab();
    await info.updateName('town-square');
    await info.updateUrl('town-square');
    await settings.container.getByRole('button', {name: 'Done'}).click();
    await info.save();

    // * The duplicate URL is rejected and the browser URL is unchanged
    await expect(info.saveChanges.container).toContainText('There are errors in the form above');
    await expect(info.container.locator('.url-input-error')).toContainText(
        'A channel with that name already exists on the same team.',
    );
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}`));

    // # Save a different URL
    await info.urlInput.fill(nextUrl);
    await settings.container.getByRole('button', {name: 'Done'}).click();
    await info.save();

    // * The browser URL updates
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${nextUrl}`));
});

/**
 * @objective Verify Mute Channel and Unmute Channel update the sidebar mute state.
 */
test('MM-T887 Channel dropdown menu - Mute / Unmute', {tag: '@channel'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Mute Off-Topic
    let channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.muteToggle.click();

    // * The sidebar item is muted, the bell is shown, and Off-Topic is last in Channels
    const offTopic = channelsPage.sidebarLeft.container.locator('#sidebarItem_off-topic');
    await expect(offTopic).toHaveClass(/muted/);
    await expect(page.locator('#toggleMute')).toBeVisible();
    const channelsGroup = page.locator('.SidebarChannelGroup').filter({hasText: 'CHANNELS'}).first();
    await expect(channelsGroup.locator('.SidebarLink').last()).toContainText('Off-Topic');
    await expect(channelsGroup.locator('.SidebarLink').last()).toHaveClass(/muted/);

    // # Unmute Off-Topic
    channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.muteToggle.click();

    // * The mute state is cleared and Off-Topic is no longer last
    await expect(offTopic).not.toHaveClass(/muted/);
    await expect(page.locator('#toggleMute')).not.toBeVisible();
    await expect(channelsGroup.locator('.SidebarLink').last()).not.toContainText('Off-Topic');
});
