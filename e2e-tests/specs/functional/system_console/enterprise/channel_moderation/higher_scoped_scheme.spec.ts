// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {
    checkboxesTitleToIdMap,
    deleteOrEditTeamScheme,
    disablePermission,
    enablePermission,
    enableDisableAllChannelModeratedPermissionsViaAPI,
    goToPermissionsAndCreateTeamOverrideScheme,
    goToSystemScheme,
    postChannelMentionsAndVerifySystemMessage,
    READ_ONLY_PLACEHOLDER,
    saveConfigForChannel,
    saveConfigForScheme,
    setupChannelModeration,
    viewManageChannelMembersRHS,
    visitChannel,
    visitChannelConfigPage,
} from './helpers';

const DISABLED_MEMBER = 'admin-channel_settings-channel_moderation-manageMembers-disabledMember';

async function expectChannelType(page: Page, type: 'public' | 'private') {
    await expect(page.getByTestId('allow-all-toggle').getByText('Public channel or private channel')).toBeVisible();
    await expect(page.getByTestId('allow-all-toggle-public')).toHaveAttribute(
        'aria-pressed',
        String(type === 'public'),
    );
    await expect(page.getByTestId('allow-all-toggle-private')).toHaveAttribute(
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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Modify the channel moderation settings and save
            await visitChannelConfigPage(page, channel);
            await disablePermission(page, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
            await disablePermission(page, checkboxesTitleToIdMap.CHANNEL_MENTIONS_MEMBERS);
            await enablePermission(page, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
            await saveConfigForChannel(page);

            // # Disable manage public channel members in the System Scheme
            await goToSystemScheme(page);
            await disablePermission(page, checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS);
            await saveConfigForScheme(page);

            // * Manage members for members is disabled on the channel
            await visitChannelConfigPage(page, channel);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Disable manage public channel members in the System Scheme
            await goToSystemScheme(page);
            await page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS).click();
            await saveConfigForScheme(page);

            // * Manage members for members is disabled on the channel
            await visitChannelConfigPage(page, channel);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme without manage public channel members
            await goToPermissionsAndCreateTeamOverrideScheme(page, channel.name, team);
            await deleteOrEditTeamScheme(page, channel.name, 'edit');
            await page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS).click();
            await saveConfigForScheme(page, false);

            // * Manage members for members is disabled with a message
            await visitChannelConfigPage(page, channel);
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveText(
                `Manage members for members are disabled in ${channel.name} Team Scheme.`,
            );
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Modify the channel moderation settings and save
            await visitChannelConfigPage(page, channel);
            await disablePermission(page, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
            await disablePermission(page, checkboxesTitleToIdMap.CHANNEL_MENTIONS_MEMBERS);
            await saveConfigForChannel(page);

            await visitChannelConfigPage(page, channel);
            await enablePermission(page, checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS);
            await saveConfigForChannel(page);

            // # Create a team override scheme without manage public channel members
            await goToPermissionsAndCreateTeamOverrideScheme(page, schemeName, team);
            await deleteOrEditTeamScheme(page, schemeName, 'edit');
            await page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS).click();
            await saveConfigForScheme(page, false);

            // * Manage members for members is disabled with a message
            await visitChannelConfigPage(page, channel);
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveText(
                `Manage members for members are disabled in ${schemeName} Team Scheme.`,
            );
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and remove manage public channel members
            await goToPermissionsAndCreateTeamOverrideScheme(page, schemeName, team);
            await deleteOrEditTeamScheme(page, schemeName, 'edit');
            await page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS).click();

            // * Manage private channel members stays checked
            await expect(page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS)).toHaveClass(
                /checked/,
            );
            await saveConfigForScheme(page, false);

            // * The public channel shows the message and Manage Members is disabled
            await visitChannelConfigPage(page, channel);
            await expectChannelType(page, 'public');
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveText(disabledMessage);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

            // # Convert the channel to private
            await page.getByTestId('allow-all-toggle-private').click({force: true});
            await saveConfigForChannel(page, channel.display_name, true);

            // * The channel is private, no message is shown and Manage Members is enabled
            await expectChannelType(page, 'private');
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveCount(0);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeEnabled();

            // # Convert the channel back to public
            await page.getByTestId('allow-all-toggle-public').click({force: true});
            await saveConfigForChannel(page, channel.display_name, true);

            // * The channel is public again
            await expectChannelType(page, 'public');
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
            const {page} = await pw.testBrowser.login(adminUser);

            // # Create a team override scheme and remove manage private channel members
            await goToPermissionsAndCreateTeamOverrideScheme(page, schemeName, team);
            await deleteOrEditTeamScheme(page, schemeName, 'edit');
            await page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS).click();

            // * Manage public channel members stays checked
            await expect(page.getByTestId(checkboxesTitleToIdMap.ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS)).toHaveClass(
                /checked/,
            );
            await saveConfigForScheme(page, false);

            // * The public channel shows no message and Manage Members is enabled
            await visitChannelConfigPage(page, channel);
            await expectChannelType(page, 'public');
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveCount(0);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeEnabled();

            // # Convert the channel to private
            await page.getByTestId('allow-all-toggle-private').click({force: true});
            await saveConfigForChannel(page, channel.display_name, true);

            // * The channel is private, the message is shown and Manage Members is disabled
            await expectChannelType(page, 'private');
            await expect(page.getByTestId(DISABLED_MEMBER)).toHaveText(disabledMessage);
            await expect(page.getByTestId(checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS)).toBeDisabled();

            // # Convert the channel back to public
            await page.getByTestId('allow-all-toggle-public').click({force: true});
            await saveConfigForChannel(page, channel.display_name, true);

            // * The channel is public again
            await expectChannelType(page, 'public');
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
            const {page: adminPage} = await pw.testBrowser.login(adminUser);
            await visitChannelConfigPage(adminPage, channel);
            await disablePermission(adminPage, checkboxesTitleToIdMap.CREATE_POSTS_MEMBERS);
            await saveConfigForChannel(adminPage);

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
            await expect(lastPost.container.getByTestId('post-reaction-emoji-icon')).toBeVisible();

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
            await expect(lastPost.container.getByTestId('post-reaction-emoji-icon')).toBeVisible();

            // * The team admin can add members
            await viewManageChannelMembersRHS(channelsPage);
            await expect(channelsPage.sidebarRight.addMembersButton).toBeVisible();
        } finally {
            await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, false);
            await restore();
        }
    },
);
