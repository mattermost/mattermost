// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, permissionCheckboxIds, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, SystemConsolePage} from '@mattermost/playwright-lib';

import {
    enableDisableAllChannelModeratedPermissionsViaAPI,
    postChannelMentionsAndVerifySystemMessage,
    READ_ONLY_PLACEHOLDER,
    setupChannelModeration,
    viewManageChannelMembersRHS,
    visitChannel,
} from './helpers';

async function expectChannelType(adminConsole: SystemConsolePage, type: 'public' | 'private') {
    await expect(adminConsole.teamChannelConfiguration.allowAllToggleLabel).toBeVisible();
    await expect(adminConsole.teamChannelConfiguration.publicButton).toHaveAttribute(
        'aria-pressed',
        String(type === 'public'),
    );
    await expect(adminConsole.teamChannelConfiguration.privateButton).toHaveAttribute(
        'aria-pressed',
        String(type === 'private'),
    );
}

async function expectNoAddMembersButton(channelsPage: ChannelsPage) {
    await viewManageChannelMembersRHS(channelsPage);
    await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);
}

/**
 * @objective Verify a System Scheme change overrides a channel whose moderation settings were modified.
 */
test(
    'MM-T1559 Effect of changing System Schemes on a Channel for which Channel Moderation Settings was modified',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Modify the channel moderation settings and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
            await adminConsole.channelDetail.moderation.disablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Disable manage public channel members in the System Scheme
            await adminConsole.permissionsSchemes.gotoSystemScheme();
            await adminConsole.permissionsSchemes.checkboxes.disablePermission(
                permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
            );
            await adminConsole.permissionsSchemes.saveConfigForScheme();

            // * Manage members for members is disabled on the channel
            await adminConsole.channelDetail.visit(channel.name);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // * The member has no Add button
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await expectNoAddMembersButton(channelsPage);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a System Scheme change applies to a channel whose moderation settings were never modified.
 */
test(
    'MM-T1560 Effect of changing System Schemes on a Channel for which Channel Moderation Settings was never modified',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, adminUser, team, user, restore} = await setupChannelModeration(pw);

        try {
            const channel = await adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: 'never-modified',
                    displayName: 'Never Modified',
                    unique: true,
                }),
            );
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Disable manage public channel members in the System Scheme
            await adminConsole.permissionsSchemes.gotoSystemScheme();
            await adminConsole.permissionsSchemes.checkboxes
                .permission(permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS)
                .click();
            await adminConsole.permissionsSchemes.saveConfigForScheme();

            // * Manage members for members is disabled on the channel
            await adminConsole.channelDetail.visit(channel.name);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // * The member has no Add button
            await adminClient.addToChannel(user.id, channel.id);
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await expectNoAddMembersButton(channelsPage);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a Team Override Scheme change applies to a channel whose moderation settings were never modified.
 */
test(
    'MM-T1561 Effect of changing Team Override Schemes on a Channel for which Channel Moderation Settings was never modified',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, adminUser, team, user, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            const channel = await adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: 'never-modified',
                    displayName: 'Never Modified',
                    unique: true,
                }),
            );
            await adminClient.addToChannel(user.id, channel.id);
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme without manage public channel members
            await adminConsole.permissionsSchemes.createTeamOverrideScheme(channel.name, team.display_name);
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(channel.name, 'edit');
            await adminConsole.permissionsSchemes.checkboxes
                .permission(permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS)
                .click();
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            // * Manage members for members is disabled with a message
            await adminConsole.channelDetail.visit(channel.name);
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(
                `Manage members for members are disabled in ${channel.name} Team Scheme.`,
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // * The member has no Add button
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await expectNoAddMembersButton(channelsPage);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a Team Override Scheme change overrides a channel whose moderation settings were modified.
 */
test(
    'MM-T1562 Effect of changing Team Override Schemes on a Channel for which Channel Moderation Settings was modified',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            const schemeName = channel.name + pw.random.id();
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Modify the channel moderation settings and save
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
            await adminConsole.channelDetail.moderation.disablePermission(
                permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
            );
            await adminConsole.channelDetail.saveConfigForChannel();

            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.enablePermission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS);
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Create a team override scheme without manage public channel members
            await adminConsole.permissionsSchemes.createTeamOverrideScheme(schemeName, team.display_name);
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(schemeName, 'edit');
            await adminConsole.permissionsSchemes.checkboxes
                .permission(permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS)
                .click();
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            // * Manage members for members is disabled with a message
            await adminConsole.channelDetail.visit(channel.name);
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(
                `Manage members for members are disabled in ${schemeName} Team Scheme.`,
            );
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // * The member has no Add button
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            await expectNoAddMembersButton(channelsPage);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify removing manage public channel members from a Team Override Scheme disables Manage Members
 * on a public channel only, and not once it is converted to private.
 */
test(
    'MM-T1578 Manage Members removed for Public Channels',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            const schemeName = channel.name + pw.random.id();
            const disabledMessage = `Manage members for members are disabled in ${schemeName} Team Scheme.`;
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and remove manage public channel members
            await adminConsole.permissionsSchemes.createTeamOverrideScheme(schemeName, team.display_name);
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(schemeName, 'edit');
            await adminConsole.permissionsSchemes.checkboxes
                .permission(permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS)
                .click();

            // * Manage private channel members stays checked
            await expect(
                adminConsole.permissionsSchemes.checkboxes.permission(
                    permissionCheckboxIds.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS,
                ),
            ).toHaveClass(/checked/);
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            // * The public channel shows the message and Manage Members is disabled
            await adminConsole.channelDetail.visit(channel.name);
            await expectChannelType(adminConsole, 'public');
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(disabledMessage);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // # Convert the channel to private
            await adminConsole.teamChannelConfiguration.privateButton.click({force: true});
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name, true);

            // * The channel is private, no message is shown and Manage Members is enabled
            await expectChannelType(adminConsole, 'private');
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveCount(0);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeEnabled();

            // # Convert the channel back to public
            await adminConsole.teamChannelConfiguration.publicButton.click({force: true});
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name, true);

            // * The channel is public again
            await expectChannelType(adminConsole, 'public');
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify removing manage private channel members from a Team Override Scheme disables Manage Members
 * once a public channel is converted to private, and not while it is public.
 */
test(
    'MM-T1579 Manage Members removed for Private Channels / Permissions inherited when channel converted from Public to Private',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, restore} = await setupChannelModeration(pw);

        try {
            await pw.ensurePhase2MigrationCompleted();
            const schemeName = channel.name + pw.random.id();
            const disabledMessage = `Manage members for members are disabled in ${schemeName} Team Scheme.`;
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and remove manage private channel members
            await adminConsole.permissionsSchemes.createTeamOverrideScheme(schemeName, team.display_name);
            await adminConsole.permissionsSchemes.editOrDeleteTeamScheme(schemeName, 'edit');
            await adminConsole.permissionsSchemes.checkboxes
                .permission(permissionCheckboxIds.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS)
                .click();

            // * Manage public channel members stays checked
            await expect(
                adminConsole.permissionsSchemes.checkboxes.permission(
                    permissionCheckboxIds.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS,
                ),
            ).toHaveClass(/checked/);
            await adminConsole.permissionsSchemes.saveConfigForScheme(false);

            // * The public channel shows no message and Manage Members is enabled
            await adminConsole.channelDetail.visit(channel.name);
            await expectChannelType(adminConsole, 'public');
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveCount(0);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeEnabled();

            // # Convert the channel to private
            await adminConsole.teamChannelConfiguration.privateButton.click({force: true});
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name, true);

            // * The channel is private, the message is shown and Manage Members is disabled
            await expectChannelType(adminConsole, 'private');
            await expect(adminConsole.channelDetail.disabledMemberNote).toHaveText(disabledMessage);
            await expect(
                adminConsole.channelDetail.moderation.permission(permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS),
            ).toBeDisabled();

            // # Convert the channel back to public
            await adminConsole.teamChannelConfiguration.publicButton.click({force: true});
            await adminConsole.channelDetail.saveConfigForChannel(channel.display_name, true);

            // * The channel is public again
            await expectChannelType(adminConsole, 'public');
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a member can still edit and delete their own posts on a read-only channel.
 */
test(
    'MM-T1581 Check if user is allowed to Edit or Delete their own posts on a Read-Only channel',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminUser, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            // # Post a message as the member
            const {channelsPage} = await visitChannel(pw, user, channel, team);
            const textbox = channelsPage.centerView.postCreate.input;
            await channelsPage.postMessage(`test message ${pw.random.id()}`);

            // * The channel is writable
            await expect(textbox).not.toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
            await expect(textbox).toBeEnabled();

            // # Disable Create Posts for Members
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);
            await adminConsole.channelDetail.visit(channel.name);
            await adminConsole.channelDetail.moderation.disablePermission(permissionCheckboxIds.CREATE_POSTS_MEMBERS);
            await adminConsole.channelDetail.saveConfigForChannel();

            // # Visit the channel as the member
            const {channelsPage: memberPage} = await visitChannel(pw, user, channel, team);
            const readOnlyTextbox = memberPage.centerView.postCreate.input;

            // * The channel is read-only and the textbox is disabled
            await expect(readOnlyTextbox).toHaveAttribute('placeholder', READ_ONLY_PLACEHOLDER);
            await expect(readOnlyTextbox).toBeDisabled();

            // # Open the dot menu of the member's own post
            const lastPost = await memberPage.getLastPost();
            await lastPost.hover();
            await lastPost.postMenu.openDotMenu();

            // * Edit and Delete are still offered
            await expect(memberPage.postDotMenu.editMenuItem).toBeVisible();
            await expect(memberPage.postDotMenu.deleteMenuItem).toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify channel moderation settings are not applied to Channel Admins.
 */
test(
    'MM-T1582 Channel Moderation Settings should not be applied for Channel Admins',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            // # Turn off every moderated permission and make the member a channel admin
            await enableDisableAllChannelModeratedPermissionsViaAPI(adminClient, channel, false);
            await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);
            const {channelsPage} = await visitChannel(pw, user, channel, team);

            // * The channel admin can post and use channel mentions
            await postChannelMentionsAndVerifySystemMessage(channelsPage, channel.name, false);

            // * The channel admin can react to posts
            const lastPost = await channelsPage.getLastPost();
            await lastPost.hover();
            await expect(lastPost.reactionEmojiIcon).toBeVisible();

            // * The channel admin can add members
            await viewManageChannelMembersRHS(channelsPage);
            await expect(channelsPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, false);
            await restore();
        }
    },
);

/**
 * @objective Verify channel moderation settings are not applied to Team Admins.
 */
test(
    'MM-T1583 Channel Moderation Settings should not be applied for Team Admins',
    {tag: ['@system_console', '@channel_moderation']},
    async ({pw}) => {
        const {adminClient, channel, team, user, restore} = await setupChannelModeration(pw);

        try {
            // # Turn off every moderated permission and make the member a team admin
            await enableDisableAllChannelModeratedPermissionsViaAPI(adminClient, channel, false);
            await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
            const {channelsPage} = await visitChannel(pw, user, channel, team);

            // * The team admin can post and use channel mentions
            await postChannelMentionsAndVerifySystemMessage(channelsPage, channel.name, false);

            // * The team admin can react to posts
            const lastPost = await channelsPage.getLastPost();
            await lastPost.hover();
            await expect(lastPost.reactionEmojiIcon).toBeVisible();

            // * The team admin can add members
            await viewManageChannelMembersRHS(channelsPage);
            await expect(channelsPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, false);
            await restore();
        }
    },
);
