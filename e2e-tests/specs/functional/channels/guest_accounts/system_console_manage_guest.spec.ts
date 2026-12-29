// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createChannelWithGuest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * Creates a team and a channel with a guest, logs in as the sysadmin and searches the guest in the System Console users list.
 */
async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    await setGuestConfig(adminClient, {emailInvitations: false});
    const {channel, guest} = await createChannelWithGuest(pw, adminClient, team);

    const {systemConsolePage, page} = await pw.testBrowser.login(adminUser!);
    await systemConsolePage.gotoUsers();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);

    return {adminClient, team, channel, guest, systemConsolePage, page};
}

/**
 * @objective Verify the manage options displayed for a guest user in the System Console.
 */
test('MM-T1391 Verify the manage options displayed for Guest User', {tag: '@guest_account'}, async ({pw}) => {
    const {guest, systemConsolePage} = await setup(pw);

    // * The user is listed as a guest
    const row = await systemConsolePage.users.usersTable.getRowByUsername(guest.username);
    await expect(row.actionMenuButton).toHaveText('Guest');

    // # Open the manage user menu
    const actions = await row.openActionMenu();

    // * The expected options are displayed for a guest
    for (const option of [
        'Deactivate',
        'Manage teams',
        'Reset password',
        'Update email',
        'Promote to member',
        'Revoke sessions',
    ]) {
        await expect(actions.getMenuItem(option)).toBeVisible();
    }

    // * The options that don't apply to a guest are missing
    for (const option of ['Manage roles', 'Demote to guest']) {
        await expect(actions.getMenuItem(option)).toHaveCount(0);
    }
});

/**
 * @objective Verify the email of a guest can be changed from the System Console.
 */
test('Change Email of a Guest User and Verify', {tag: '@guest_account'}, async ({pw}) => {
    const {guest, systemConsolePage, page} = await setup(pw);

    // # Click on the Update email option
    const row = await systemConsolePage.users.usersTable.getRowByUsername(guest.username);
    const actions = await row.openActionMenu();
    await actions.clickUpdateEmail();

    // # Update the email of the guest
    const email = `temp-${pw.random.id()}@mattermost.com`;
    await systemConsolePage.users.updateEmailModal.fillEmail(email);
    await systemConsolePage.users.updateEmailModal.update();

    // * The email of the guest is updated
    await expect(page.getByText(email)).toBeVisible();

    // # Reload and search for the guest again
    await page.reload();
    await systemConsolePage.users.toBeVisible();
    await systemConsolePage.users.searchUsers(guest.username);

    // * The updated email is still displayed
    await expect(page.getByText(email)).toBeVisible();
});

/**
 * @objective Verify the sessions of a guest can be revoked from the System Console and the guest is logged out.
 */
test('Revoke Session of a Guest User and Verify', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channel, guest, systemConsolePage, page} = await setup(pw);

    // # Click on the Revoke sessions option
    const row = await systemConsolePage.users.usersTable.getRowByUsername(guest.username);
    const actions = await row.openActionMenu();
    await actions.clickRevokeSessions();

    // * The confirmation modal is displayed
    const confirmModal = page.locator('#confirmModal');
    await expect(confirmModal.locator('#genericModalLabel')).toHaveText(`Revoke Sessions for ${guest.username}`);
    await expect(confirmModal.locator('.ConfirmModal__body')).toHaveText(
        `This action revokes all sessions for ${guest.username}. They will be logged out from all devices. Are you sure you want to revoke all sessions for ${guest.username}?`,
    );

    // # Cancel
    await confirmModal.locator('#cancelModalButton').click();

    // * The modal is closed
    await expect(confirmModal).toHaveCount(0);

    // # Log in as the guest and visit the channel
    const {channelsPage: guestChannelsPage, page: guestPage} = await pw.testBrowser.login(guest);
    await guestChannelsPage.goto(team.name, channel.name);
    await guestChannelsPage.toBeVisible();

    // # A sysadmin revokes all sessions of the guest
    await adminClient.revokeAllSessionsForUser(guest.id);

    // # Initiate browser activity by visiting the channel again
    await guestPage.goto(`/${team.name}/channels/${channel.name}`);

    // * The guest is logged out and redirected to the login page
    await expect(guestPage).toHaveURL(/\/login/);
    await expect(guestPage.getByTestId('login-body-card')).toBeVisible();
});
