// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';

import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';
import {disableCollapsedThreads, expect, test} from '@mattermost/playwright-lib';

async function setupLicensed(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
}

async function verifyManageUserSettingModal(
    systemConsolePage: SystemConsolePage,
    user: UserProfile,
    writeAccess: boolean,
) {
    const {manageUserSettings} = systemConsolePage;
    const {manageButton} = manageUserSettings;
    if (!writeAccess) {
        await expect(manageButton).toHaveCount(0);
        return;
    }

    await expect(manageButton).toHaveText('Manage User Settings');
    await manageButton.click();
    await expect(manageUserSettings.confirmTitle).toHaveText(`Manage ${user.nickname}'s Settings`);
    await expect(manageUserSettings.cancelButton).toHaveText('Cancel');
    await expect(manageUserSettings.confirmButton).toHaveText('Manage User Settings');
    await manageUserSettings.confirmButton.click();
    await expect(manageUserSettings.settingsModalTitle).toHaveText(`Manage ${user.nickname}'s Settings`);
    await expect(manageUserSettings.adminModeBadge).toHaveText('Admin Mode');
}

const READ_PERMISSION = 'sysconsole_read_user_management_users';
const WRITE_PERMISSION = 'sysconsole_write_user_management_users';

/**
 * Gives the user a delegated system role with the Users permission set like the role editor does:
 * "Can edit" grants read and write, "Read only" grants read. Roles are reset before every test.
 */
async function makeUserASystemRole(adminClient: Client4, user: UserProfile, roleName: string, writeAccess: boolean) {
    await adminClient.updateUserRoles(user.id, `system_user ${roleName}`);
    const role = await adminClient.getRoleByName(roleName);
    const others = role.permissions.filter((permission) => ![READ_PERMISSION, WRITE_PERMISSION].includes(permission));
    await adminClient.patchRole(role.id, {
        permissions: [...others, READ_PERMISSION, ...(writeAccess ? [WRITE_PERMISSION] : [])],
    });
}

test.describe('User Management', () => {
    /**
     * @objective Verify an admin can change a user's settings from the user management page of the System Console.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        "MM-T5596 Verify Admin can change user's settings from the user management in admin console",
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            await setupLicensed(pw);
            const {adminClient, adminUser, user, team} = await pw.initSetup();

            // # Show replies in the channel, since Reply notifications is not a setting with collapsed reply threads
            await disableCollapsedThreads(adminClient);

            // # Open the user's configuration page as admin
            const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
            const {manageUserSettings} = systemConsolePage;
            await manageUserSettings.openUserConfiguration(user);
            await verifyManageUserSettingModal(systemConsolePage, user, true);

            // # Change the reply notifications setting
            await manageUserSettings.replyNotificationsHeading.click();
            await expect(manageUserSettings.replyNotificationsNever).toBeChecked();
            await manageUserSettings.replyNotificationsAny.check();
            await manageUserSettings.saveButton.click();

            // # Log in as the user and open Settings
            const {channelsPage: userChannelsPage, systemConsolePage: userConsolePage} =
                await pw.testBrowser.login(user);
            await userChannelsPage.goto(team.name, 'town-square');
            await userChannelsPage.globalHeader.openSettings();
            await userConsolePage.manageUserSettings.replyNotificationsHeading.click();

            // * The setting changed by the admin is applied
            await expect(userConsolePage.manageUserSettings.replyNotificationsAny).toBeChecked();
        },
    );

    for (const role of ['system_manager', 'system_user_manager', 'system_read_only_admin']) {
        for (const writeAccess of [true, false]) {
            const title = writeAccess
                ? `MM-T5597 Verify manage user's settings option is visible for role: ${role} with Can Edit access`
                : `MM-T5597 Verify manage user's settings option is Not visible for role: ${role} with Read only access`;

            /**
             * @objective Verify the Manage User Settings option is visible only for roles with edit access to Users.
             *
             * @precondition
             * Server has an enterprise license
             */
            test(title, {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
                await setupLicensed(pw);
                const {adminClient, user: target, team} = await pw.initSetup();
                const roleUser = await pw.createNewUserProfile(adminClient);
                await adminClient.addToTeam(team.id, roleUser.id);

                // # Give the user the system role with the Users permission set to Can edit or Read only
                await makeUserASystemRole(adminClient, roleUser, role, writeAccess);

                // # Log in as that user and open the target user's configuration page
                const {systemConsolePage} = await pw.testBrowser.login(roleUser);
                await systemConsolePage.manageUserSettings.openUserConfiguration(target);

                // * The Manage User Settings option matches the access level
                await verifyManageUserSettingModal(systemConsolePage, target, writeAccess);
            });
        }
    }
});
