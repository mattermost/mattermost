// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openUsersPage} from '../../functional/system_console/system_users/helpers';

/**
 * @objective Verify Manage User Settings is not available, and is disabled on the user page, on an unlicensed instance
 *
 * @precondition
 * The server has no license
 */
test(
    'Admin cannot access Manage User Settings option on a unlicensed instance',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        await pw.requireUnlicensedServer();
        const {testUser, systemConsolePage, page} = await openUsersPage(pw);

        // # Search for the user
        const {users} = systemConsolePage;
        await users.searchUsers(testUser.id);
        const row = users.usersTable.getRowByIndex(0);
        await expect(row.emailCell).toHaveText(testUser.email);

        // * Verify the actions menu does not offer Manage User Settings
        const actionMenu = await row.openActionMenu();
        await expect(actionMenu.getMenuItem('Manage User Settings')).toHaveCount(0);
        await page.keyboard.press('Escape');

        // # Open the user's page
        await row.userName.click();

        // * Verify the Manage User Settings button is visible but disabled
        const manageButton = page.getByRole('button', {name: /Manage User Settings/});
        await expect(manageButton).toBeVisible();
        await expect(manageButton).toHaveClass(/disabled/);
    },
);
