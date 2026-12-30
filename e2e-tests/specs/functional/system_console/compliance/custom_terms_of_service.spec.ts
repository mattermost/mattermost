// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {SystemConsolePage} from '@mattermost/playwright-lib';

async function setCustomTermsOfService(
    systemConsolePage: SystemConsolePage,
    text: string,
    {enable}: {enable: boolean},
) {
    // # Enable custom terms of service when asked, and set the terms of service text
    await systemConsolePage.customTermsOfService.setTerms(text, {enable});

    // # Save
    await systemConsolePage.saveButton.click();
}

/**
 * @objective Verify a new user who verified their email is asked to accept the custom terms of service
 *
 * @precondition
 * The server has a license that includes custom terms of service
 */
test(
    'MM-T1190 Appears after creating new account and verifying email address',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const customTermsOfServiceText = 'Test custom terms of service';
        const {adminUser, adminClient, user, team} = await pw.initSetup();
        const original = await adminClient.getConfig();

        try {
            // # Verify the new user's email and require email verification
            await adminClient.verifyUserEmailById(user.id);
            await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});

            // # Enable custom terms of service as admin
            const {systemConsolePage: adminConsole} = await pw.testBrowser.login(adminUser);
            await setCustomTermsOfService(adminConsole, customTermsOfServiceText, {enable: true});

            // * Verify the setting was saved
            await expect
                .poll(async () => (await adminClient.getConfig()).SupportSettings.CustomTermsOfServiceEnabled)
                .toBe(true);

            // # Log in as the test user and open the site root, which redirects to the terms of service (a team URL
            // would leave the initial loading screen over the page, since the team controller never mounts)
            const {page, channelsPage, termsOfServicePage} = await pw.testBrowser.login(user);
            await channelsPage.goto();

            // * Verify the custom terms of service text is shown
            await expect(termsOfServicePage.terms).toContainText(customTermsOfServiceText);

            // # Accept the terms
            await termsOfServicePage.agree();

            // * Verify the user lands in the team's town square
            await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
        } finally {
            await adminClient.patchConfig({
                EmailSettings: {RequireEmailVerification: original.EmailSettings.RequireEmailVerification},
                SupportSettings: {
                    CustomTermsOfServiceEnabled: original.SupportSettings.CustomTermsOfServiceEnabled,
                },
            });
        }
    },
);
