// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

async function checkUserListStatus(page: Page, user: UserProfile, status: string) {
    // # Go to System Console > Users and search for the guest
    await page.goto('/admin_console/user_management/users');
    await page.locator('#input_searchTerm').fill(user.username);

    // * The user is listed with the expected status
    await expect(page.locator('#actionMenuButton-systemUsersTable-0')).toHaveText(status);
    await expect(page.locator('#systemUsersTable-cell-0_emailColumn')).toHaveText(user.email);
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
        const {page} = await pw.testBrowser.login(adminUser!);
        const saveButton = page.locator('#saveSetting');

        // * The guest is listed as an active guest
        await checkUserListStatus(page, guestUser, 'Guest');

        // # Disable guest access and confirm
        await page.goto('/admin_console/authentication/guest_access');
        await page.getByTestId('GuestAccountsSettings.Enablefalse').check();
        await saveButton.click();
        const confirmModal = page.locator('#confirmModal');
        await expect(confirmModal).toBeVisible();
        await expect(confirmModal.locator('#confirmModalButton')).toHaveText('Save and Disable Guest Access');
        await confirmModal.locator('#confirmModalButton').click();
        await expect(confirmModal).not.toBeVisible();

        // * The guest is shown as deactivated
        await checkUserListStatus(page, guestUser, 'Deactivated');

        // # Enable guest accounts again
        await page.goto('/admin_console/authentication/guest_access');
        await page.getByTestId('GuestAccountsSettings.Enabletrue').check();
        await saveButton.click();
        await expect(saveButton).toBeDisabled();

        // * The guest is still shown as deactivated
        await checkUserListStatus(page, guestUser, 'Deactivated');
    },
);
