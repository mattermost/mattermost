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
        const {page} = await pw.testBrowser.login(adminUser);

        // # Visit the SAML settings and set a guest attribute filter
        await page.goto('/admin_console/authentication/saml');
        await page.getByTestId('SamlSettings.GuestAttributeinput').fill('username=e2etest.one');

        // # Save the SAML settings
        const saveButton = page.getByTestId('saveSetting');
        await saveButton.click();
        await expect(saveButton).toHaveText('Save');

        // # Visit the Guest Access settings and turn off Guest Access
        await page.goto('/admin_console/authentication/guest_access');
        await page.getByTestId('GuestAccountsSettings.Enablefalse').check();
        await saveButton.click();

        // # Confirm disabling Guest Access
        await page.getByRole('button', {name: 'Save and Disable Guest Access'}).click();
        await expect(saveButton).toHaveText('Save');

        // # Visit the SAML settings again
        await page.goto('/admin_console/authentication/saml');

        // * Verify the Guest Attribute setting is disabled
        await expect(page.getByTestId('SamlSettings.GuestAttributeinput')).toBeDisabled();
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
    await expect(pw.loginPage.page.getByRole('menuitem', {name: 'Create new channel'})).toBeVisible();
});
