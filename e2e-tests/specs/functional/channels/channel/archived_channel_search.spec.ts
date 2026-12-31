// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the app stays up when another user archives a private channel the current user belongs to,
 * and that the channel drops out of the sidebar.
 */
test('MM-T1687 App does not crash when another user archives a channel', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Another user creates a private channel and invites the current user
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'other-archives',
            displayName: 'Other Archives',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    // * The new channel appears in the sidebar
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();

    // # The other user archives it
    await adminClient.deleteChannel(channel.id);

    // * The channel leaves the sidebar and the app is still showing the channel view
    await expect(channelsPage.sidebarLeft.item(channel.name)).not.toBeVisible();
    await channelsPage.toBeVisible();
});

/**
 * @objective Verify a post from an archived channel stays searchable until the user leaves that channel.
 */
test(
    'MM-T1688 archived channels only appear in search results as long as the user does not leave them',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'search-until-leave',
                displayName: 'Search Until Leave',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        const message = `archived ${pw.random.id()}`;
        await userClient.createPost({channel_id: channel.id, message});

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Archive the channel and leave it via the sidebar for off-topic
        await channelsPage.archiveChannel();
        await channelsPage.sidebarLeft.goToItem('off-topic');

        // * The archived channel is no longer in the sidebar
        await expect(channelsPage.sidebarLeft.item(channel.name)).not.toBeVisible();

        // # Search for the archived post and jump back to it
        await channelsPage.searchFor(message);
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
        await channelsPage.searchResultsPanel.jumpToResultWithText(message);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel.name}`));

        // # Leave the archived channel
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.leaveChannel.click();
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
        await channelsPage.postMessage('hello');

        // # Search for the same post again
        await channelsPage.searchFor(message);

        // * The post is no longer in the results
        await expect(channelsPage.searchResultsPanel.getResultByText(message)).toHaveCount(0);
        await expect(page.getByTestId('no-results-title')).toBeVisible();
    },
);
