// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {chooseChannelTypeFilter} from './support';

/**
 * @objective Verify jumping to an archived-channel post from search opens its thread in the RHS
 * and marks the thread as archived, even when a permalink from another channel was open first.
 */
test(
    'MM-T1680 Open archived channel from search results with permalink view in another channel is open',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'archived-search',
                displayName: 'Archived Search',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        const archivedMessage = `archived ${pw.random.id()}`;
        const archivedPost = await userClient.createPost({channel_id: channel.id, message: archivedMessage});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Archive the channel, then post in another channel and open that post from search
        await channelsPage.archiveChannel();
        await channelsPage.sidebarLeft.goToItem('off-topic');
        const otherMessage = `post ${pw.random.id()}`;
        await channelsPage.postMessage(otherMessage);
        await channelsPage.searchFor(otherMessage);
        await channelsPage.searchResultsPanel.jumpToResultWithText(otherMessage);

        // # Search for the archived post and open its thread from the results
        await channelsPage.searchFor(archivedMessage);
        await channelsPage.searchResultsPanel.replyToResultWithText(archivedMessage);

        // * The RHS switches from search results to the archived thread
        await expect(page.locator('#searchContainer')).not.toBeVisible();
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator(`#rhsPost_${archivedPost.id}`)).toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator('.channel-archived-warning__content')).toBeVisible();
    },
);

/**
 * @objective Verify Browse Channels offers an archived-channels filter that lists an archived public channel.
 */
test('MM-T1697 - Browse Public channels shows archived channels option', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'archived-public',
            displayName: 'Archived Public',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel and open Browse Channels
    await channelsPage.archiveChannel();
    const modal = await channelsPage.openBrowseChannelsModal();

    // # Filter to archived channels
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');

    // * The archived channel is listed
    await expect(modal.container.locator('#moreChannelsList')).toContainText(channel.display_name);
    await page.keyboard.press('Escape');
});

/**
 * @objective Verify the archived filter lists both an archived public channel and an archived private channel
 * the user still belongs to.
 */
test(
    'MM-T1699 - Browse Channels for all channel types shows archived channels option',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const archivedPrivate = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'archived-private',
                displayName: 'Archived Private',
                type: 'P',
                unique: true,
            }),
        );
        const archivedPublic = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'archived-open',
                displayName: 'Archived Open',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, archivedPrivate.id);
        await adminClient.addToChannel(user.id, archivedPublic.id);
        await adminClient.updateChannelMemberSchemeRoles(archivedPrivate.id, user.id, true, true);
        await adminClient.updateChannelMemberSchemeRoles(archivedPublic.id, user.id, true, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Archive the private channel, then the public channel
        await channelsPage.goto(team.name, archivedPrivate.name);
        await channelsPage.toBeVisible();
        await channelsPage.archiveChannel();
        await channelsPage.goto(team.name, archivedPublic.name);
        await channelsPage.toBeVisible();
        await channelsPage.archiveChannel();

        // # Open Browse Channels and filter to archived channels
        const modal = await channelsPage.openBrowseChannelsModal();
        await chooseChannelTypeFilter(channelsPage, 'Archived channels');

        // * Both archived channels are listed
        const list = modal.container.locator('#moreChannelsList');
        await expect(list).toContainText(archivedPrivate.display_name);
        await expect(list).toContainText(archivedPublic.display_name);
        await page.keyboard.press('Escape');
    },
);

/**
 * @objective Verify every archived public channel is listed, including one the user has left.
 */
test('MM-T1700 - All archived public channels are shown Important', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const first = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'archived-one',
            displayName: 'Archived One',
            type: 'O',
            unique: true,
        }),
    );
    const second = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'archived-two',
            displayName: 'Archived Two',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, first.id);
    await adminClient.addToChannel(user.id, second.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);

    // # Archive the first channel, then archive and leave the second
    await channelsPage.goto(team.name, first.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    await channelsPage.goto(team.name, second.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // * Leaving returns to the previously viewed archived channel
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${first.name}`));

    // # Open the archived filter
    const modal = await channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');

    // * Both archived public channels are listed
    const list = modal.container.locator('#moreChannelsList');
    await expect(list).toContainText(first.display_name);
    await expect(list).toContainText(second.display_name);
    await page.keyboard.press('Escape');
});

/**
 * @objective Verify the archived filter shows a private channel the user still belongs to and hides one they left.
 */
test('MM-T1701 - Only Private channels you are a member of are displayed', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const stayed = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-stay',
            displayName: 'Private Stay',
            type: 'P',
            unique: true,
        }),
    );
    const left = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-left',
            displayName: 'Private Left',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, stayed.id);
    await adminClient.addToChannel(user.id, left.id);
    await adminClient.updateChannelMemberSchemeRoles(stayed.id, user.id, true, true);
    await adminClient.updateChannelMemberSchemeRoles(left.id, user.id, true, true);

    const {channelsPage, page} = await pw.testBrowser.login(user);

    // # Archive the channel the user keeps, then archive and leave the other
    await channelsPage.goto(team.name, stayed.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    await channelsPage.goto(team.name, left.name);
    await channelsPage.toBeVisible();
    await channelsPage.archiveChannel();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();
    await page.locator('#confirmModalButton').click();

    // # Open the archived filter
    const modal = await channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');

    // * Only the private channel the user still belongs to is listed
    const list = modal.container.locator('#moreChannelsList');
    await expect(list).toContainText(stayed.display_name);
    await expect(list).not.toContainText(left.display_name);
    await page.keyboard.press('Escape');
});

/**
 * @objective Verify a user can find an archived channel in Browse Channels.
 */
test('MM-T1703 - User can open archived channels', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'open-archived',
            displayName: 'Open Archived',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel and open the archived filter
    await channelsPage.archiveChannel();
    const modal = await channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(channelsPage, 'Archived channels');

    // * The archived channel is listed
    await expect(modal.container.locator('#moreChannelsList')).toContainText(channel.display_name);
    await page.keyboard.press('Escape');
});
