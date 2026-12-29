// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify posts of a channel that was archived and then unarchived are searchable as before.
 */
test(
    'MM-T1707 Unarchived channels can be searched the same as before they where archived',
    {tag: '@channels'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Pineapple ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);

        // Unarchiving a channel requires the manage_team permission, so make the user a team admin
        await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
        const message = `pineapple ${pw.random.id()}`;
        await adminClient.createPost({channel_id: channel.id, user_id: user.id, message});

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Archive the channel and then unarchive it
        await channelsPage.archiveChannel();
        await expect(channelsPage.archivedChannelMessage).toBeVisible();
        const unarchiveModal = await channelsPage.openUnarchiveChannelModal();
        await unarchiveModal.confirm();
        await expect(channelsPage.archivedChannelMessage).not.toBeVisible();

        // # Move to Off-Topic and post a message
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');
        await channelsPage.postMessage(pw.random.id());

        // # Search for the post
        await channelsPage.searchFor(message);

        // * Verify the post is returned by the search
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
    },
);

/**
 * @objective Verify a post from an archived channel can be found through search as archived channels remain viewable.
 */
test(
    'MM-T1708 An archived channel can be searched since archived channels are always viewable',
    {tag: '@channels'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Archived Search ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);
        const message = `this is an archived post ${pw.random.id()}`;

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the channel and post distinctive text in it
        await channelsPage.sidebarLeft.goToItem(channel.name);
        await channelsPage.centerView.header.toHaveTitle(channel.display_name);
        await channelsPage.postMessage(message);

        // # Archive the channel and search for the message
        await channelsPage.archiveChannel();
        await channelsPage.searchFor(message);

        // * Verify the post is returned since archived channels are always viewable
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
    },
);

/**
 * @objective Verify search results stay visible in the RHS when the channel of the result is archived meanwhile.
 */
test('MM-T1709 Archive a channel while search results are displayed in RHS', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Archive While Searching ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const message = `search ${pw.random.id()} pineapples`;

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Post a unique string of text and search for it
    await channelsPage.postMessage(message);
    await channelsPage.searchFor(message);

    // * Verify the post is displayed in the RHS results
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();

    // # Archive the channel while the search results are still open
    await channelsPage.archiveChannel();

    // * Verify the search results remain visible
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
});

/**
 * @objective Verify archived channels are not listed in the "in:" search autocomplete.
 */
test('MM-T1710 archived channels are not listed on the "in:" autocomplete', {tag: '@channels'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Archived In ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Archive the channel
    await channelsPage.archiveChannel();

    // # Type "in:" followed by the archived channel name in the search box
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.toBeVisible();
    await channelsPage.searchBox.searchInput.fill('in:off-topic');

    // * Verify the control channel is suggested, which means the suggestion list has loaded
    await expect(page.getByRole('option').filter({hasText: '~off-topic'})).toBeVisible();

    await channelsPage.searchBox.searchInput.fill(`in:${channel.name}`);

    // * Verify the archived channel is not listed
    await expect(page.getByRole('option').filter({hasText: `~${channel.name}`})).toHaveCount(0);
});
