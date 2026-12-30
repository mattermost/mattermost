// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {SystemConsolePage} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

async function checkUserListStatus(systemConsolePage: SystemConsolePage, user: UserProfile, status: string) {
    // # Go to System Console > Users and search for the guest
    await systemConsolePage.gotoUsers();
    await systemConsolePage.users.searchUsers(user.username);

    // * The user is listed with the expected status
    const row = systemConsolePage.users.usersTable.getRowByIndex(0);
    await expect(row.actionMenuButton).toHaveText(status);
    await expect(row.emailCell).toHaveText(user.email);
}

/**
 * @objective Verify guest users are shown as deactivated in User Management after the Guest feature is disabled and stay so after it is enabled again.
 */
test(
    'MM-T1411 Update Guest Users in User Management when Guest feature is disabled',
    {tag: '@guest_account'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminClient, adminUser} = await pw.initSetup();
        await setGuestConfig(adminClient);
        const guestUser = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
        await adminClient.demoteUserToGuest(guestUser.id);

        // # Log in as the sysadmin (guest accounts are enabled, so the guest is active)
        const {systemConsolePage} = await pw.testBrowser.login(adminUser!);

        // * The guest is listed as an active guest
        await checkUserListStatus(systemConsolePage, guestUser, 'Guest');

        // # Disable guest access and confirm
        await systemConsolePage.gotoGuestAccess();
        await systemConsolePage.guestAccess.enableFalse.check();
        await systemConsolePage.saveButton.click();
        const confirmModal = systemConsolePage.confirmModal;
        await confirmModal.toBeVisible();
        await expect(confirmModal.confirmButton).toHaveText('Save and Disable Guest Access');
        await confirmModal.confirmButton.click();
        await expect(confirmModal.container).not.toBeVisible();

        // * The guest is shown as deactivated
        await checkUserListStatus(systemConsolePage, guestUser, 'Deactivated');

        // # Enable guest accounts again
        await systemConsolePage.gotoGuestAccess();
        await systemConsolePage.guestAccess.enableTrue.check();
        await systemConsolePage.saveButton.click();
        await expect(systemConsolePage.saveButton).toBeDisabled();

        // * The guest is still shown as deactivated
        await checkUserListStatus(systemConsolePage, guestUser, 'Deactivated');
    },
);
