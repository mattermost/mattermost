// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {withoutRolePermissions} from './support';

const removedPermissions = [
    'manage_public_channel_properties',
    'manage_private_channel_properties',
    'manage_public_channel_banner',
    'manage_private_channel_banner',
    'delete_public_channel',
    'delete_private_channel',
];

/**
 * @objective Verify Channel Settings is shown to a user who still has permission to manage the channel.
 */
test('MM-T1001: Channel Settings menu is visible for users with permissions', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'settings-allowed',
            displayName: 'Settings Allowed',
            type: 'O',
            unique: true,
        }),
    );
    const restore = await withoutRolePermissions(adminClient, 'channel_user', removedPermissions);

    try {
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the channel menu
        const channelMenu = await channelsPage.openChannelMenu();

        // * Channel Settings is available
        await expect(channelMenu.channelSettings).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify Channel Settings is hidden after channel-management permissions are removed from channel members.
 */
test('MM-T1002: Channel Settings menu is hidden for users without permissions', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'settings-hidden',
            displayName: 'Settings Hidden',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const restore = await withoutRolePermissions(adminClient, 'channel_user', removedPermissions);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the channel menu
        const channelMenu = await channelsPage.openChannelMenu();

        // * Channel Settings is not offered
        await expect(channelMenu.channelSettings).not.toBeVisible();
    } finally {
        await restore();
    }
});
