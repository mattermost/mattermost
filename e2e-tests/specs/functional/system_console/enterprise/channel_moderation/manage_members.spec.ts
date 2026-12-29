// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    checkboxesTitleToIdMap,
    deleteOrEditTeamScheme,
    disablePermission,
    enablePermission,
    goToPermissionsAndCreateTeamOverrideScheme,
    goToSystemScheme,
    saveConfigForChannel,
    saveConfigForScheme,
    setupChannelModeration,
    viewManageChannelMembersRHS,
    visitChannel,
    visitChannelConfigPage,
} from './helpers';

const DISABLED_MEMBER = 'admin-channel_settings-channel_moderation-manageMembers-disabledMember';

/**
 * @objective Verify there is no Manage Members option for Guests and guests cannot add members.
 */
test(
    'MM-T1547 No option to Manage Members for Guests',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, guest, restore} = await setupChannelModeration(pw);

        try {
            const {page: adminPage} = await pw.testBrowser.login(adminUser);
            await visitChannelConfigPage(adminPage, channel);

            // * There is no Manage Members checkbox for guests
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_GUESTS)).toHaveCount(0);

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
        const {page: adminPage} = await pw.testBrowser.login(adminUser);

        // # Turn off Manage Members for Members and save
        await visitChannelConfigPage(adminPage, channel);
        await disablePermission(adminPage, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
        await saveConfigForChannel(adminPage);

        const {channelsPage} = await visitChannel(pw, user, channel, team);
        await viewManageChannelMembersRHS(channelsPage);

        // * There is no Add button
        await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

        // # Turn Manage Members for Members back on and save
        await visitChannelConfigPage(adminPage, channel);
        await enablePermission(adminPage, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
        await saveConfigForChannel(adminPage);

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
            const {page: adminPage} = await pw.testBrowser.login(adminUser);

            // # Disable Manage Members for Members in the System Scheme and save
            await goToSystemScheme(adminPage);
            await disablePermission(adminPage, checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS);
            await saveConfigForScheme(adminPage);

            // # Visit the channel configuration page
            await visitChannelConfigPage(adminPage, channel);

            // * Manage Members is disabled for members with a message and absent for guests
            await expect(adminPage.getByTestId(DISABLED_MEMBER)).toHaveText(
                'Manage members for members are disabled in System Scheme.',
            );
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_GUESTS)).toHaveCount(0);

            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(channelsPage);

            // * There is no Add button
            await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

            // # Enable Manage Members for Members in the System Scheme and save
            await goToSystemScheme(adminPage);
            await enablePermission(adminPage, checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS);
            await saveConfigForScheme(adminPage);

            await visitChannelConfigPage(adminPage, channel);

            // * The disabled message is gone
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeVisible();
            await expect(adminPage.getByTestId(DISABLED_MEMBER)).toHaveCount(0);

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
            const {page: adminPage} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and disable manage channel members
            await goToPermissionsAndCreateTeamOverrideScheme(adminPage, schemeName, team);
            await deleteOrEditTeamScheme(adminPage, schemeName, 'edit');
            await disablePermission(adminPage, checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS);
            await saveConfigForScheme(adminPage, false);

            await visitChannelConfigPage(adminPage, channel);

            // * Manage Members is disabled for members with a message and absent for guests
            await expect(adminPage.getByTestId(DISABLED_MEMBER)).toHaveText(
                `Manage members for members are disabled in ${schemeName} Team Scheme.`,
            );
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_GUESTS)).toHaveCount(0);

            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(channelsPage);

            // * There is no Add button
            await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);

            // # Enable manage channel members again
            await deleteOrEditTeamScheme(adminPage, schemeName, 'edit');
            await enablePermission(adminPage, checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS);
            await saveConfigForScheme(adminPage, false);

            await visitChannelConfigPage(adminPage, channel);

            // * The disabled message is gone and the option is checked
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeChecked();
            await expect(adminPage.getByTestId(DISABLED_MEMBER)).toHaveCount(0);
            await expect(adminPage.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_GUESTS)).toHaveCount(0);

            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            await viewManageChannelMembersRHS(memberPage);

            // * The Add button is shown
            await expect(memberPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await restore();
        }
    },
);
