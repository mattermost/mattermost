// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

import {createChannelWithGuest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    await setGuestConfig(adminClient, {emailInvitations: false});
    const {guest} = await createChannelWithGuest(pw, adminClient, team);

    const {systemConsolePage, page} = await pw.testBrowser.login(adminUser!);
    await systemConsolePage.gotoUsers();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);

    return {adminClient, guest, systemConsolePage, page};
}

async function expectGuestStatus(systemConsolePage: SystemConsolePage, username: string, status: string) {
    const row = await systemConsolePage.users.usersTable.getRowByUsername(username);
    await expect(row.actionMenuButton).toHaveText(status);
}

/**
 * @objective Verify a guest can be deactivated from the System Console, after confirmation, and stays deactivated.
 */
test('Deactivate Guest User and Verify', {tag: '@guest_account'}, async ({pw}) => {
    const {guest, systemConsolePage, page} = await setup(pw);

    // # Click on the Deactivate option
    let actions = await (await systemConsolePage.users.usersTable.getRowByUsername(guest.username)).openActionMenu();
    await actions.clickDeactivate();

    // * The confirmation modal is displayed
    const confirmModal = page.locator('#confirmModal');
    await expect(confirmModal.locator('#genericModalLabel')).toHaveText(`Deactivate ${guest.username}`);
    await expect(confirmModal.locator('.modal-body .ConfirmModal__body')).toHaveText(
        `This action deactivates ${guest.username}. They will be logged out and not have access to any teams or channels on this system.\nAre you sure you want to deactivate ${guest.username}?`,
    );

    // # Cancel
    await confirmModal.locator('#cancelModalButton').click();

    // * The modal is closed and the guest is still active
    await expect(confirmModal).toHaveCount(0);
    await expectGuestStatus(systemConsolePage, guest.username, 'Guest');

    // # Deactivate and confirm
    actions = await (await systemConsolePage.users.usersTable.getRowByUsername(guest.username)).openActionMenu();
    await actions.clickDeactivate();
    await confirmModal.locator('#confirmModalButton').click();
    await expect(confirmModal).toHaveCount(0);

    // * The guest is deactivated
    await expectGuestStatus(systemConsolePage, guest.username, 'Deactivated');

    // # Reload and search for the guest again
    await page.reload();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);

    // * The guest is still deactivated
    await expectGuestStatus(systemConsolePage, guest.username, 'Deactivated');
});

/**
 * @objective Verify a deactivated guest can be activated again from the System Console.
 */
test('Activate Guest User and Verify', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, guest, systemConsolePage, page} = await setup(pw);

    // # The guest is deactivated, then reload the list
    await adminClient.updateUserActive(guest.id, false);
    await page.reload();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);
    await expectGuestStatus(systemConsolePage, guest.username, 'Deactivated');

    // # Click on the Activate option
    const actions = await (await systemConsolePage.users.usersTable.getRowByUsername(guest.username)).openActionMenu();
    await actions.clickActivate();

    // * The guest is active again
    await expectGuestStatus(systemConsolePage, guest.username, 'Guest');

    // # Reload and search for the guest again
    await page.reload();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);

    // * The guest is still active
    await expectGuestStatus(systemConsolePage, guest.username, 'Guest');
});
