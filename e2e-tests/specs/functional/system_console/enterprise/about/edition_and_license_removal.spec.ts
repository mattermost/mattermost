// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';
import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

type PermissionUser = {user: UserProfile; label: string};

async function verifyCreatePublicChannel(
    pw: PlaywrightExtended,
    teamName: string,
    users: Array<PermissionUser & {canCreate: boolean}>,
) {
    for (const {user, canCreate, label} of users) {
        // # Log in as the user and open the new channel dialog
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(teamName, 'town-square');
        await channelsPage.toBeVisible();
        const modal = await channelsPage.openNewChannelModal();

        // * Verify creating a public channel is enabled or disabled as expected
        if (canCreate) {
            await expect(modal.publicTypeButton, `${label} can create public channels`).not.toHaveClass(/disabled/);
        } else {
            await expect(modal.publicTypeButton, `${label} cannot create public channels`).toHaveClass(/disabled/);
        }

        // * Verify creating a private channel is never disabled
        await expect(modal.privateTypeButton).not.toHaveClass(/disabled/);
    }
}

async function verifyRenamePrivateChannel(
    pw: PlaywrightExtended,
    teamName: string,
    channelName: string,
    users: Array<PermissionUser & {canRename: boolean}>,
) {
    for (const {user, canRename, label} of users) {
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(teamName, channelName);
        await channelsPage.toBeVisible();

        // # Open the channel menu
        await openChannelMenu(page);

        // * Verify the channel name can be edited (the Info tab of Channel Settings) or not, as expected
        const settingsItem = page.getByRole('menuitem', {name: 'Channel Settings'});
        const {channelSettingsModal} = channelsPage;
        if (canRename) {
            await expect(settingsItem, `${label} can open channel settings`).toBeVisible();
            await settingsItem.click();
            await expect(channelSettingsModal.infoTab, `${label} can rename the channel`).toBeVisible();
        } else if (await settingsItem.isVisible()) {
            await settingsItem.click();
            await expect(channelSettingsModal.container).toBeVisible();
            await expect(channelSettingsModal.infoTab, `${label} cannot rename the channel`).toHaveCount(0);
        }
    }
}

async function openChannelMenu(page: Page) {
    const menuButton = page.locator('#channelHeaderTitle');
    await expect(menuButton).toBeVisible();
    await menuButton.click();
    await expect(page.getByRole('menu')).toBeVisible();
}

/**
 * @objective Verify channel permissions set while licensed stay in place after the license is removed and re-added.
 */
test(
    'MM-T1201 Remove and re-add license - Permissions freeze in place when license is removed (and then re-added)',
    {tag: ['@system_console', '@license_removal']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        const {adminClient, adminUser, team, user: regularUser} = await pw.initSetup();

        // # Set channel permissions: members cannot create public channels or rename private ones, team admins can rename
        const teamUserRole = await adminClient.getRoleByName('team_user');
        await adminClient.patchRole(teamUserRole.id, {
            permissions: teamUserRole.permissions.filter((p) => p !== 'create_public_channel'),
        });
        const channelUserRole = await adminClient.getRoleByName('channel_user');
        await adminClient.patchRole(channelUserRole.id, {
            permissions: channelUserRole.permissions.filter((p) => p !== 'manage_private_channel_properties'),
        });
        const teamAdminRole = await adminClient.getRoleByName('team_admin');
        if (!teamAdminRole.permissions.includes('manage_private_channel_properties')) {
            await adminClient.patchRole(teamAdminRole.id, {
                permissions: [...teamAdminRole.permissions, 'manage_private_channel_properties'],
            });
        }

        // # Create a team admin and a private channel with both users in it
        const teamAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'team-admin'});
        await adminClient.addToTeam(team.id, teamAdmin.id);
        await adminClient.updateTeamMemberSchemeRoles(team.id, teamAdmin.id, true, true);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'private', displayName: 'Private', type: 'P', unique: true}),
        );
        await adminClient.addToChannel(teamAdmin.id, channel.id);
        await adminClient.addToChannel(regularUser.id, channel.id);

        const verifyAll = async () => {
            // * Verify only the system admin can create public channels
            await verifyCreatePublicChannel(pw, team.name, [
                {user: adminUser, canCreate: true, label: 'sysadmin'},
                {user: teamAdmin, canCreate: false, label: 'team admin'},
                {user: regularUser, canCreate: false, label: 'regular user'},
            ]);

            // * Verify system admin and team admin can rename the private channel, the member cannot
            await verifyRenamePrivateChannel(pw, team.name, channel.name, [
                {user: adminUser, canRename: true, label: 'sysadmin'},
                {user: teamAdmin, canRename: true, label: 'team admin'},
                {user: regularUser, canRename: false, label: 'regular user'},
            ]);
        };

        // * Verify user access per permissions changed while licensed
        await verifyAll();

        // # Remove the license (skips the test when it cannot be restored)
        await pw.removeLicense();

        let licenseRestored = false;
        try {
            // * Verify access when downgraded to Team edition
            await verifyAll();

            // # Re-add the license and verify access when licensed again
            await pw.restoreLicense();
            licenseRestored = true;
            await verifyAll();
        } finally {
            if (!licenseRestored) {
                await pw.restoreLicense();
            }
        }
    },
);
