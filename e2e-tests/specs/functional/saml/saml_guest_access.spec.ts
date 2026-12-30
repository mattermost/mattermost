// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

restoreConfigSectionsAfterEach(['GuestAccountsSettings', 'SamlSettings']);

/**
 * @objective Verify the SAML Guest Attribute setting is disabled once Guest Access is turned off.
 *
 * @precondition
 * A Keycloak realm reachable at SamlSettings.IdpURL, with a SAML client matching
 * ServiceProviderIdentifier.
 */
test(
    'MM-T1423_1 SAML Guest Setting disabled if Guest Access is turned off',
    {tag: ['@saml', '@enterprise']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureKeycloak();

        const {adminClient, adminUser} = await pw.initSetup();
        await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Visit the SAML settings and set a guest attribute filter
        await systemConsolePage.samlSettings.goto();
        await systemConsolePage.samlSettings.guestAttributeInput.fill('username=e2etest.one');

        // # Save the SAML settings
        await systemConsolePage.save();

        // # Visit the Guest Access settings and turn off Guest Access
        await systemConsolePage.gotoGuestAccess();
        await systemConsolePage.guestAccess.setEnabled(false);
        const {saveButton} = systemConsolePage;
        await saveButton.click();

        // # Confirm disabling Guest Access and wait for the save to finish
        await systemConsolePage.confirmModal.confirmButton.click();
        await expect(saveButton).toBeDisabled();
        await expect(saveButton).not.toHaveText(/saving/i);
        await systemConsolePage.page.waitForLoadState('networkidle');

        // # Visit the SAML settings again
        await systemConsolePage.samlSettings.goto();

        // * Verify the Guest Attribute setting is disabled
        await expect(systemConsolePage.samlSettings.guestAttributeInput).toBeDisabled();
    },
);

/**
 * @objective Verify a SAML user is provisioned as a regular member who can create channels while Guest Access is
 * disabled.
 *
 * @precondition
 * A Keycloak realm reachable at SamlSettings.IdpURL, with a SAML client matching
 * ServiceProviderIdentifier.
 */
test('MM-T1423_2 SAML User will login as member', {tag: ['@saml', '@enterprise']}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureKeycloak();

    const {adminClient, team} = await pw.initSetup();
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: false}});

    const keycloakUser = pw.generateKeycloakUser('samlmember');
    await pw.createKeycloakUser(keycloakUser);

    // # Log in via SAML
    await pw.hasSeenLandingPage();
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();
    await pw.loginPage.samlLoginButton.click();
    await pw.keycloakLoginPage.login(keycloakUser.username, keycloakUser.password);
    await pw.loginPage.expectNotOnLoginPage();

    // # Add the provisioned user to a team and open it
    const samlUser = await adminClient.getUserByUsername(keycloakUser.username);
    await adminClient.addToTeam(team.id, samlUser.id);
    await pw.channelsPage.goto(team.name, 'town-square');
    await pw.channelsPage.toBeVisible();

    // * Verify the user is a member, so can create a channel
    expect(samlUser.roles.split(' ')).not.toContain('system_guest');
    await pw.channelsPage.sidebarLeft.browseOrCreateChannelButton.click();
    await expect(pw.channelsPage.sidebarLeft.createChannelMenuItem).toBeVisible();
});
