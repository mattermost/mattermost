// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginStatus} from './helpers';

/**
 * Creates a fresh system admin to work as (so the shared admin's password is never changed) and a user to manage,
 * then opens System Console > Users.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, user: testUser} = await pw.initSetup();
    const otherAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'admin'});
    await adminClient.updateUserRoles(otherAdmin.id, 'system_user system_admin');

    const {systemConsolePage, page} = await pw.testBrowser.login(otherAdmin);
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();
    await systemConsolePage.sidebar.users.click();
    await systemConsolePage.users.toBeVisible();

    return {systemConsolePage, page, testUser, otherAdmin};
}

/**
 * @objective Verify the profile image on the user configuration page is round
 */
test('MM-T925 Users - Profile image on User Configuration page is round', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, page, testUser} = await setup(pw);

    // # Find the created user by searching and click the user
    await systemConsolePage.users.searchUsers(testUser.email);
    await systemConsolePage.users.usersTable.getRowByIndex(0).userName.click();

    // * Verify we landed on the user configuration page
    await expect(page).toHaveURL(new RegExp(`/admin_console/user_management/user/${testUser.id}$`));

    // * Verify the user profile image is round
    const profileImage = page.getByAltText('user profile image');
    await expect(profileImage).toBeVisible();
    await expect(profileImage).toHaveCSS('border-radius', '50%');
});

/**
 * @objective Verify a system admin can change another user's password
 */
test('MM-T932 Users - Change a user password', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, testUser} = await setup(pw);
    const newPassword = 'new' + testUser.password;

    // # Search for the user and open Reset password
    const actionMenu = await systemConsolePage.users.openUserActions(testUser.username);
    await actionMenu.clickResetPassword();

    // # Type a new password and submit
    const modal = systemConsolePage.users.resetPasswordModal;
    await modal.toBeVisible();
    await modal.fillPassword(newPassword);
    await modal.reset();

    // * Verify logging in with the old password fails
    expect(await loginStatus(testUser.username, testUser.password)).toBe(401);

    // * Verify logging in with the updated password works
    expect(await loginStatus(testUser.username, newPassword)).toBe(200);
});

/**
 * @objective Verify cancelling the Reset password modal as the system admin keeps their current password
 */
test(
    'MM-T933 Users - System admin changes own password - Cancel out of changes',
    {tag: '@system_console'},
    async ({pw}) => {
        const {systemConsolePage, otherAdmin} = await setup(pw);
        const modal = systemConsolePage.users.resetPasswordModal;

        // # Open Reset password for the admin's own account
        const actionMenu = await systemConsolePage.users.openUserActions(otherAdmin.username);
        await actionMenu.clickResetPassword();
        await modal.toBeVisible();

        // # Type the current password and a new password, then cancel
        await modal.container.getByLabel('Current password').fill(otherAdmin.password);
        await modal.container.getByLabel('New password').fill('new' + otherAdmin.password);
        await modal.cancel();

        // * Verify logging in with the old password still works
        expect(await loginStatus(otherAdmin.username, otherAdmin.password)).toBe(200);
    },
);

/**
 * @objective Verify an incorrect current password is rejected when the system admin changes their own password
 */
test(
    'MM-T934 Users - System admin changes own password - Incorrect old password',
    {tag: '@system_console'},
    async ({pw}) => {
        const {systemConsolePage, otherAdmin} = await setup(pw);
        const modal = systemConsolePage.users.resetPasswordModal;

        // # Open Reset password for the admin's own account
        const actionMenu = await systemConsolePage.users.openUserActions(otherAdmin.username);
        await actionMenu.clickResetPassword();
        await modal.toBeVisible();

        // # Type a wrong current password and a new password, then Reset
        await modal.container.getByLabel('Current password').fill('wrong' + otherAdmin.password);
        await modal.container.getByLabel('New password').fill('new' + otherAdmin.password);
        await modal.resetButton.click();

        // * Verify the incorrect current password error is shown
        await expect(
            modal.container.getByText(
                'The "Current Password" you entered is incorrect. Please check that Caps Lock is off and try again.',
            ),
        ).toBeVisible();
    },
);

/**
 * @objective Verify a too short new password is rejected when the system admin changes their own password
 */
test(
    'MM-T935 Users - System admin changes own password - Invalid new password',
    {tag: '@system_console'},
    async ({pw}) => {
        const {systemConsolePage, otherAdmin} = await setup(pw);
        const modal = systemConsolePage.users.resetPasswordModal;

        // # Open Reset password for the admin's own account
        const actionMenu = await systemConsolePage.users.openUserActions(otherAdmin.username);
        await actionMenu.clickResetPassword();
        await modal.toBeVisible();

        // # Type the current password and a too short new password, then Reset
        await modal.container.getByLabel('Current password').fill(otherAdmin.password);
        await modal.container.getByLabel('New password').fill('new');
        await modal.resetButton.click();

        // * Verify the password length error is shown
        await expect(modal.container.getByText(/characters long/)).toBeVisible();
    },
);

/**
 * @objective Verify blank fields are rejected when the system admin changes their own password
 */
test('MM-T936 Users - System admin changes own password - Blank fields', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, otherAdmin} = await setup(pw);
    const modal = systemConsolePage.users.resetPasswordModal;

    // # Open Reset password for the admin's own account and click Reset with blank fields
    const actionMenu = await systemConsolePage.users.openUserActions(otherAdmin.username);
    await actionMenu.clickResetPassword();
    await modal.toBeVisible();
    await modal.resetButton.click();

    // * Verify the missing current password error is shown
    await expect(modal.container.getByText('Please enter your current password.')).toBeVisible();

    // # Type the current password, leave the new password blank, and Reset
    await modal.container.getByLabel('Current password').fill(otherAdmin.password);
    await modal.resetButton.click();

    // * Verify the password length error is shown under the new password input
    await expect(modal.container.getByText(/characters long/)).toBeVisible();
});

/**
 * @objective Verify a system admin can change their own password
 */
test(
    'MM-T937 Users - System admin changes own password - Successfully changed',
    {tag: '@system_console'},
    async ({pw}) => {
        const {systemConsolePage, otherAdmin} = await setup(pw);
        const modal = systemConsolePage.users.resetPasswordModal;
        const newPassword = 'new' + otherAdmin.password;

        // # Open Reset password for the admin's own account
        const actionMenu = await systemConsolePage.users.openUserActions(otherAdmin.username);
        await actionMenu.clickResetPassword();
        await modal.toBeVisible();

        // # Type the current and new passwords, then Reset
        await modal.container.getByLabel('Current password').fill(otherAdmin.password);
        await modal.container.getByLabel('New password').fill(newPassword);
        await modal.resetButton.click();
        await expect(modal.container).not.toBeVisible();

        // * Verify logging in with the old password fails
        expect(await loginStatus(otherAdmin.username, otherAdmin.password)).toBe(401);

        // * Verify logging in with the new password works
        expect(await loginStatus(otherAdmin.username, newPassword)).toBe(200);
    },
);
