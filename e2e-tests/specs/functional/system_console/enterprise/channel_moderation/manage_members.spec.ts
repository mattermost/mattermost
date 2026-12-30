// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, permissionCheckboxIds, test} from '@mattermost/playwright-lib';

import {setupChannelModeration, viewManageChannelMembersRHS, visitChannel} from './helpers';

/**
 * @objective Verify there is no Manage Members option for Guests and guests cannot add members.
 */
test(
    'MM-T1547 No option to Manage Members for Guests',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, guest, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);
            await adminConsole.channelDetail.visit(channel.name);

            // * There is no Manage Members checkbox for guests
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_GUESTS),
            ).toHaveCount(0);

            // # Open the members RHS as the guest
            const {channelsPage} = await visitChannel(pw, guest, channel, team);
            await viewManageChannelMembersRHS(channelsPage);

            // * There is no Add button
            await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify turning Manage Members for Members off and on hides and shows the Add button in the members RHS.
 */
test('MM-T1548 Manage Members option for Members', {tag: ['@system_console', '@channel_moderation']}, async ({pw}) => {
    const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

    try {
        const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

        // # Turn off Manage Members for Members and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
        await adminConsole.channelDetail.saveConfigForChannel();

        const {channelsPage} = await visitChannel(pw, user, channel, team);
        await viewManageChannelMembersRHS(channelsPage);

        // * There is no Add button
        await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

        // # Turn Manage Members for Members back on and save
        await adminConsole.channelDetail.visit(channel.name);
        await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
        await adminConsole.channelDetail.saveConfigForChannel();

        const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
        await viewManageChannelMembersRHS(memberPage);

        // * The Add button is shown
        await expect(memberPage.sidebarRight.addMembersButton).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify removing Manage Members for Members in the System Scheme disables the channel option with a
 * message and removes the Add button, and that restoring it reverses this.
 */
test(
    'MM-T1549 Manage Members option removed for Members in System Scheme',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Disable Manage Members for Members in the System Scheme and save
            await adminConsole.permissionsSchemes.gotoSystemScheme();
            await adminConsole.permissionsSchemes.checkboxes.disablePermission(
                permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
            );
            await adminConsole.permissionsSchemes.saveConfigForScheme();

            // # Visit the channel configuration page
            await adminConsole.channelDetail.visit(channel.name);

            // * Manage Members is disabled for members with a message and absent for guests
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(
                'Manage members for members are disabled in System Scheme.',
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_GUESTS),
            ).toHaveCount(0);

            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(channelsPage);

            // * There is no Add button
            await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

            // # Enable Manage Members for Members in the System Scheme and save
            await adminConsole.permissionsSchemes.gotoSystemScheme();
            await adminConsole.permissionsSchemes.checkboxes.enablePermission(
                permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
            );
            await adminConsole.permissionsSchemes.saveConfigForScheme();

            await adminConsole.channelDetail.visit(channel.name);

            // * The disabled message is gone
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeVisible();
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveCount(0);

            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(memberPage);

            // * The Add button is shown
            await expect(memberPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify removing Manage Members for Members in a Team Override Scheme disables the channel option with a
 * message and removes the Add button, and that restoring it reverses this.
 */
test(
    'MM-T1550 Manage Members option removed for Members in Team Override Scheme',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            const schemeName = `manage_members_${pw.random.id()}`;
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and disable manage channel members
            await adminConsole.permissionsSchemes.createTeamOverrideScheme(schemeName, team.display_name);
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(schemeName, 'edit');
            await adminConsole.permissionsSchemes.checkboxes.disablePermission(
                permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
            );
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            await adminConsole.channelDetail.visit(channel.name);

            // * Manage Members is disabled for members with a message and absent for guests
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(
                `Manage members for members are disabled in ${schemeName} Team Scheme.`,
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_GUESTS),
            ).toHaveCount(0);

            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(channelsPage);

            // * There is no Add button
            await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

            // # Enable manage channel members again
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(schemeName, 'edit');
            await adminConsole.permissionsSchemes.checkboxes.enablePermission(
                permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
            );
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            await adminConsole.channelDetail.visit(channel.name);

            // * The disabled message is gone and the option is checked
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeChecked();
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveCount(0);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_GUESTS),
            ).toHaveCount(0);

            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(memberPage);

            // * The Add button is shown
            await expect(memberPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await restore();
        }
    },
);
