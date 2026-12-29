// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    await setGuestConfig(adminClient);
    await adminClient.patchConfig({ServiceSettings: {EnableMultifactorAuthentication: false}});

    const {page, channelsPage} = await pw.testBrowser.login(adminUser!);

    return {adminClient, team, page, channelsPage};
}

/**
 * @objective Verify the labels and help texts of the Guest Access settings screen.
 */
test('Verify Guest Access Screen', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, page} = await setup(pw);
    await page.goto('/admin_console/authentication/guest_access');

    // * The Enable Guest Access field
    await expect(page.getByTestId('GuestAccountsSettings.Enable').locator('.control-label')).toHaveText(
        'Enable Guest Access: ',
    );
    await expect(page.getByTestId('GuestAccountsSettings.Enablehelp-text')).toHaveText(
        'When true, external guests can be invited to channels within teams. Please see Permissions Schemes for which roles can invite guests.',
    );

    // * The Whitelisted Guest Domains field
    await expect(
        page.getByTestId('GuestAccountsSettings.RestrictCreationToDomains').locator('.control-label'),
    ).toHaveText('Whitelisted Guest Domains:');
    await expect(page.getByTestId('GuestAccountsSettings.RestrictCreationToDomainshelp-text')).toHaveText(
        '(Optional) Guest accounts can be created at the system level from this list of allowed guest domains.',
    );

    // * The Guest MFA field when system MFA is not enabled
    await expect(
        page.getByTestId('GuestAccountsSettings.EnforceMultifactorAuthentication').locator('.control-label'),
    ).toHaveText('Enforce Multi-factor Authentication: ');
    await expect(page.getByTestId('GuestAccountsSettings.EnforceMultifactorAuthenticationhelp-text')).toHaveText(
        'Multi-factor authentication is currently not enabled.',
    );

    // # Enable MFA on the system and reload
    await adminClient.patchConfig({ServiceSettings: {EnableMultifactorAuthentication: true}});
    await page.goto('/admin_console/authentication/guest_access');

    // * The Guest MFA field when system MFA is enabled
    await expect(page.getByTestId('GuestAccountsSettings.EnforceMultifactorAuthenticationhelp-text')).toHaveText(
        'Multi-factor authentication is currently not enforced.',
    );
});

/**
 * @objective Verify the confirmation modal shown when disabling Guest Access and that guests can no longer be invited afterwards.
 */
test('MM-T1410 Confirmation Modal when Guest Access is disabled', {tag: '@guest_account'}, async ({pw}) => {
    const {team, page, channelsPage} = await setup(pw);

    // # Visit the team first so the back button of the System Console returns to it
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await page.goto('/admin_console/authentication/guest_access');

    // # Disable Guest Access
    await page.getByTestId('GuestAccountsSettings.Enablefalse').click();

    // * The warning message is displayed
    await expect(page.locator('.error-message')).toContainText(
        'All current guest account sessions will be revoked, and marked as inactive',
    );

    // # Click Save
    const saveButton = page.locator('#saveSetting');
    await saveButton.click();

    // * The confirmation modal is displayed
    const confirmModal = page.locator('#confirmModal');
    await expect(confirmModal).toBeVisible();
    await expect(confirmModal.locator('#genericModalLabel')).toHaveText('Save and Disable Guest Access?');
    await expect(confirmModal.locator('.ConfirmModal__body')).toHaveText(
        'Disabling guest access will revoke all current Guest Account sessions. Guests will no longer be able to login and new guests cannot be invited into Mattermost. Guest users will be marked as inactive in user lists. Enabling this feature will not reinstate previous guest accounts. Are you sure you wish to remove these users?',
    );
    await expect(confirmModal.locator('#confirmModalButton')).toHaveText('Save and Disable Guest Access');

    // # Cancel
    await confirmModal.locator('#cancelModalButton').click();

    // * The modal is closed and the warning message stays
    await expect(confirmModal).toHaveCount(0);
    await expect(page.locator('.error-message')).toBeVisible();

    // # Save again and confirm
    await saveButton.click();
    await page.locator('#confirmModalButton').click();
    await expect(saveButton).toBeDisabled();

    // # Return to the chat-facing application and open the invite modal
    await page.getByTestId('backstage-navbar-back').click();
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickInvitePeople();

    // * The option to invite guests is not available, only the members input is
    const modal = page.getByTestId('invitationModal');
    await expect(modal.getByRole('combobox', {name: 'Invite People'})).toBeVisible();
    await expect(modal.getByTestId('inviteGuestLink')).toHaveCount(0);
});
