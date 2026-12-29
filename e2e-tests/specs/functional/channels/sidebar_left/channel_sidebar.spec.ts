// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clicking a channel in the sidebar switches to that channel.
 */
test('should switch channels when clicking on a channel in the sidebar', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify we are on the new team
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    // # Click on Off-Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * Verify the channel changed
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    // # Click on Town Square
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * Verify the channel changed
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
    await channelsPage.centerView.header.toHaveTitle('Town Square');
});

/**
 * @objective Verify a channel is shown as unread in the sidebar when another user posts in it.
 */
test('should mark channel as read and unread in sidebar', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify both Off-Topic and Town Square are read
    await channelsPage.sidebarLeft.assertItemRead('off-topic');
    await channelsPage.sidebarLeft.assertItemRead('town-square');

    // # Have another user post in the Off-Topic channel
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.createPost({channel_id: offTopic.id, message: 'Test'});

    // * Verify Off-Topic is unread and Town Square is read
    await channelsPage.sidebarLeft.assertItemUnread('off-topic');
    await channelsPage.sidebarLeft.assertItemRead('town-square');
});

/**
 * @objective Verify a channel is removed from the sidebar after leaving it.
 */
test('should remove channel from sidebar after leaving it', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    // # Click on the channel menu and select Leave Channel
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.leaveChannel.click();

    // * Verify we switched to Town Square
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));

    // * Verify Off-Topic has disappeared from the sidebar
    await expect(channelsPage.sidebarLeft.item('off-topic')).not.toBeVisible();
});

/**
 * @objective Verify an archived channel stays in the sidebar while it is viewed and is removed after navigating away.
 */
test(
    'MM-T1684 should remove channel from sidebar after deleting it and navigate away',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');

        // # Archive the channel from the channel menu
        await channelsPage.archiveChannel();

        // * Verify we stay in the archived channel (no redirect)
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));

        // * Verify the archived channel message is displayed
        await expect(page.getByText('You are viewing an archived channel')).toBeVisible();

        // * Verify the channel is still visible in the sidebar while viewing it
        await expect(channelsPage.sidebarLeft.item('off-topic')).toBeVisible();

        // # Navigate to a different channel
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the archived channel disappears from the sidebar after navigating away
        await expect(channelsPage.sidebarLeft.item('off-topic')).not.toBeVisible();
    },
);

/**
 * @objective Verify channels created elsewhere immediately appear in the sidebar once the user is added to them.
 */
test(
    'MM-T3351 Channels created from another instance should immediately appear in the sidebar',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify we are on the test team
        await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

        // # Create a new channel and add the user to it from another session
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `channel-${pw.random.id()}`,
                displayName: 'New Test Channel',
                type: 'O',
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        // * Verify the new channel appears in the sidebar
        await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
    },
);
