// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Revoke All Sessions button asks for confirmation, does nothing when cancelled, and
 * logs the admin out when confirmed
 */
test('MM-T940 Users - Revoke all sessions from a button in admin console', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser} = await pw.initSetup();

    // # Go to the Users page as the system admin
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.gotoUsers();
    await systemConsolePage.toBeVisible();
    const users = systemConsolePage.users;

    // # Click Revoke All Sessions
    await expect(users.revokeAllSessionsButton).toBeVisible();
    await users.revokeAllSessionsButton.click();

    // * Verify the confirmation modal and its content
    const modal = users.revokeAllSessionsModal;
    await expect(modal.container).toBeVisible();
    await expect(modal.titleText).toBeVisible();
    await expect(modal.messageText).toBeVisible();
    await expect(modal.cancelButton).toBeVisible();
    await expect(modal.revokeButton).toBeVisible();

    // # Cancel
    await modal.cancelButton.click();

    // * Verify the modal closed and the admin is still on the Users page
    await expect(modal.container).not.toBeVisible();
    await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/user_management\/users/);

    // # Open the modal again and confirm
    await users.revokeAllSessionsButton.click();
    await modal.revokeButton.click();

    // * Verify the admin's session is revoked and they land on the login page
    await expect(systemConsolePage.page).toHaveURL(/\/login/);
    await expect(systemConsolePage.loginPage.title).toBeVisible();
});

/**
 * @objective Verify revoking all sessions through the API logs a regular user out on their next navigation
 */
test('MM-T940-1 Users - Revoke all sessions with an API call', {tag: '@system_console'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();

    // # Log in as the test user and visit a channel
    const {page, channelsPage, systemConsolePage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Revoke all sessions as the system admin through the API
    await adminClient.revokeSessionsForAllUsers();

    // # Initiate browser activity by visiting town-square again
    await channelsPage.goto(team.name, 'town-square');

    // * Verify the user is logged out and redirected to the login page
    await expect(page).toHaveURL(/\/login/);
    await expect(systemConsolePage.loginPage.title).toBeVisible();
});
