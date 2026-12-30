// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {MfaSetupPage, expect, generateTotp, test} from '@mattermost/playwright-lib';

// The server rejects a TOTP code that was already used, so wait for the next 30s window and return a fresh code
async function freshTotp(secret: string, usedCode: string) {
    let code = generateTotp(secret);
    while (code === usedCode) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
        code = generateTotp(secret);
    }
    return code;
}

/**
 * @objective Verify a user can add MFA to their account from Profile > Security and must then enter a valid MFA token to log in.
 *
 * @precondition
 * A licensed server with MFA available.
 */
test(
    'MM-T404 Set up Multi-factor Authentication (Email login) - Enabled but not enforced',
    {tag: ['@authentication', '@mfa']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminClient, team, user} = await pw.initSetup();

        // # Enable MFA without enforcing it
        const {restore} = await adminClient.patchConfig({
            ServiceSettings: {EnableMultifactorAuthentication: true, EnforceMultifactorAuthentication: false},
        });

        try {
            // # Go to Profile > Security > Multi-factor Authentication > Edit > Add MFA to Account
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const profileModal = await channelsPage.openProfileModal();
            const securityTab = await profileModal.openSecurityTab();
            await securityTab.clickAddMfa();

            // # Read the MFA secret and complete the setup with a valid code
            await expect(page).toHaveURL(/mfa\/setup/);
            const mfaSetupPage = new MfaSetupPage(page);
            await expect(mfaSetupPage.secretText).toHaveText(/^Secret: [A-Z2-7]+$/);
            const secret = await mfaSetupPage.getSecret();
            expect(secret).toBeTruthy();
            const setupCode = generateTotp(secret);
            await mfaSetupPage.confirmWithCode(setupCode);

            // # Log out and log in again with the credentials
            await adminClient.revokeAllSessionsForUser(user.id);
            await pw.hasSeenLandingPage();
            await pw.loginPage.goto();
            await pw.loginPage.toBeVisible();
            await pw.loginPage.submitCredentials(user.username, user.password);

            // # Enter an incorrect MFA token
            await pw.loginPage.submitMfaToken('123456');

            // * The login is rejected
            await expect(pw.loginPage.invalidMfaTokenError).toBeVisible();

            // # Re-enter credentials and the correct MFA token
            await pw.loginPage.goto();
            await pw.loginPage.toBeVisible();
            await pw.loginPage.submitCredentials(user.username, user.password);
            await pw.loginPage.submitMfaToken(await freshTotp(secret, setupCode));

            // * Login is successful only after entering the MFA code
            await expect(pw.loginPage.page).toHaveURL(/town-square/);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a user can remove MFA from their account and then log in without an MFA code.
 *
 * @precondition
 * A licensed server with MFA available.
 */
test('MM-T405 MFA - Remove', {tag: ['@authentication', '@mfa']}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, team, user} = await pw.initSetup();

    // # Ensure MFA is enabled but not enforced and the user has MFA enrolled
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {EnableMultifactorAuthentication: true, EnforceMultifactorAuthentication: false},
    });

    try {
        const {secret} = await adminClient.generateMfaSecret(user.id);
        const enrollCode = generateTotp(secret);
        await adminClient.updateUserMfa(user.id, true, enrollCode);

        // # Sign in with an account using Email authentication and MFA
        await pw.hasSeenLandingPage();
        await pw.loginPage.goto();
        await pw.loginPage.toBeVisible();
        await pw.loginPage.submitCredentials(user.username, user.password);
        await pw.loginPage.submitMfaToken(await freshTotp(secret, enrollCode));
        await expect(pw.loginPage.page).toHaveURL(/\/channels\/|\/select_team/);
        await pw.channelsPage.goto(team.name, 'town-square');
        await pw.channelsPage.toBeVisible();

        // # Go to Profile > Security > Multi-factor Authentication > Edit and remove MFA
        const profileModal = await pw.channelsPage.openProfileModal();
        const securityTab = await profileModal.openSecurityTab();
        await securityTab.clickRemoveMfa();

        // # Log out and log in again
        await adminClient.revokeAllSessionsForUser(user.id);
        await pw.loginPage.goto();
        await pw.loginPage.toBeVisible();
        await pw.loginPage.login(user);

        // * Login is successful without having to enter an MFA code
        await expect(pw.loginPage.page).toHaveURL(/town-square/);
    } finally {
        await restore();
    }
});
