// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {chooseChannelTypeFilter, expectChannelTypeFilter} from './support';

/**
 * @objective Verify Browse Channels opens on the All channel types filter for a system admin.
 */
test(
    'MM-19337 Verify UI of Browse channels modal with archived selection as admin',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Browse Channels
        await channelsPage.openBrowseChannelsModal();

        // * The type filter defaults to all channel types
        await expectChannelTypeFilter(channelsPage, 'Channel Type: All');
        await page.keyboard.press('Escape');
    },
);

/**
 * @objective Verify Browse Channels opens on the All channel types filter for a regular user.
 */
test(
    'MM-19337 Verify UI of Browse channels modal with archived selection as regular user',
    {tag: '@channel'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Browse Channels
        await channelsPage.openBrowseChannelsModal();

        // * The type filter defaults to all channel types
        await expectChannelTypeFilter(channelsPage, 'Channel Type: All');
        await page.keyboard.press('Escape');
    },
);

/**
 * @objective Verify a user can join a public channel from Browse Channels, and that after it is archived
 * it is found under the archived filter and opens read-only, then disappears from the sidebar.
 */
test('MM-19337 Enable users to view archived channels', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('browser'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'browse-archive',
            displayName: 'Browse Archive',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

    // # The other user finds the channel in Browse Channels and joins it
    const otherSession = await pw.testBrowser.login(other);
    await otherSession.channelsPage.goto(team.name, 'town-square');
    await otherSession.channelsPage.toBeVisible();
    let modal = await otherSession.channelsPage.openBrowseChannelsModal();
    await modal.fillSearchInput(channel.display_name);
    await expect(modal.container.locator('#moreChannelsList').locator('.more-modal__row')).toHaveCount(1);
    await modal.getChannelRow(channel.display_name).click();

    // * The modal stays open and the channel URL is loaded
    await modal.toBeVisible();
    await expect(otherSession.page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}`));
    await otherSession.page.keyboard.press('Escape');

    // # The channel admin archives it
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();

    // # Find it under the archived filter and open it
    modal = await channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');
    await expectChannelTypeFilter(channelsPage, 'Channel Type: Archived');
    await modal.fillSearchInput(channel.display_name);
    await expect(modal.container.locator('#moreChannelsList').locator('.more-modal__row')).toHaveCount(1);
    await modal.getChannelRow(channel.display_name).click();

    // * The archived channel is read-only
    await expect(channelsPage.archivedChannelMessage).toContainText('You are viewing an archived channel');
    await expect(channelsPage.archivedChannelMessage).toContainText('New messages cannot be posted.');
    await expect(channelsPage.centerView.postCreate.input).not.toBeVisible();

    // # Switch to Town Square
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * The archived channel is gone from the sidebar
    await expect(page.locator('#sidebar-left')).not.toContainText(channel.display_name);
});

/**
 * @objective Verify Browse Channels shows a channel's member count increase when a user joins it.
 */
test('MM-19337 Increase channel member count when user joins a channel', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('joiner'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'member-count',
            displayName: 'Member Count',
            type: 'O',
            unique: true,
        }),
    );

    // # The creator leaves so the channel starts with no members
    const adminSession = await pw.testBrowser.login(adminUser);
    await adminSession.channelsPage.goto(team.name, channel.name);
    await adminSession.channelsPage.toBeVisible();
    const adminMenu = await adminSession.channelsPage.openChannelMenu();
    await adminMenu.leaveChannel.click();
    await expect(adminSession.page).toHaveURL(/\/channels\/town-square/);

    // # The other user opens Browse Channels
    const {channelsPage} = await pw.testBrowser.login(other);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const modal = await channelsPage.openBrowseChannelsModal();
    const memberCount = modal.container.getByTestId(`channelMemberCount-${channel.name}`);

    // * The channel has no members, then one after the row is clicked
    await expect(memberCount).toHaveText('0');
    await modal.container.getByTestId(`ChannelRow-${channel.name}`).click();
    await expect(memberCount).toHaveText('1');
});

/**
 * @objective Verify Browse Channels search respects the Hide Archived toggle and the archived type filter.
 */
test('MM-T1702 Search works when changing public/all options in the dropdown', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, adminUser} = await pw.initSetup();
    const team = await adminClient.createTeam(await pw.random.team('search-team', 'Search Team', 'O', true));
    await adminClient.addToTeam(team.id, adminUser.id);

    const active = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'not-archived',
            displayName: 'Not Archived Channel',
            type: 'O',
            unique: false,
        }),
    );
    const archivedPublic = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'archived-public',
            displayName: 'Archived Channel',
            type: 'O',
            unique: false,
        }),
    );
    const archivedPrivate = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'locked-room', displayName: 'Locked Room', type: 'P', unique: false}),
    );

    const {channelsPage} = await pw.testBrowser.login(adminUser);

    // # Leave the active channel and archive the public one, then leave it
    await channelsPage.goto(team.name, active.name);
    await channelsPage.toBeVisible();
    let channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();
    await expect(channelsPage.page).toHaveURL(/\/channels\/town-square/);

    await channelsPage.goto(team.name, archivedPublic.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // # Archive the private channel and return to Town Square
    await channelsPage.goto(team.name, archivedPrivate.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    await channelsPage.sidebarLeft.goToItem('town-square');

    // # Search while Hide Archived is on
    const modal = await channelsPage.openBrowseChannelsModal();
    await expectChannelTypeFilter(channelsPage, 'Channel Type: All');
    await expect(modal.hideArchivedCheckbox).toBeChecked();
    await modal.fillSearchInput('iv');

    // * Only the active channel matches. "Archived" contains "iv" too, but it stays hidden.
    const rows = modal.container.locator('#moreChannelsList').locator('.more-modal__row');
    await expect(rows).toHaveCount(1);
    await expect(modal.container.locator('#moreChannelsList')).toContainText(active.display_name);
    await expect(modal.container.locator('#moreChannelsList')).not.toContainText(archivedPublic.display_name);

    // # Show archived channels in the All filter
    await modal.hideArchivedCheckbox.click();
    await expect(rows).toHaveCount(2);
    await expect(modal.container.locator('#moreChannelsList')).toContainText(archivedPublic.display_name);

    // # Switch to the archived filter and clear the search
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');
    await expectChannelTypeFilter(channelsPage, 'Channel Type: Archived');
    await modal.searchInput.clear();

    // * Both archived channels are listed
    await expect(rows).toHaveCount(2);
    await expect(modal.container.locator('#moreChannelsList')).toContainText(archivedPublic.display_name);
    await expect(modal.container.locator('#moreChannelsList')).toContainText(archivedPrivate.display_name);
});
