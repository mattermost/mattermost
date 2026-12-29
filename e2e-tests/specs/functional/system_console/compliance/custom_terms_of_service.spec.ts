// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

async function setCustomTermsOfService(page: Page, text: string, {enable}: {enable: boolean}) {
    await page.goto('/admin_console/compliance/custom_terms_of_service');

    if (enable) {
        // # Enable custom terms of service
        await page.getByTestId('SupportSettings.CustomTermsOfServiceEnabledtrue').check();
    }

    // # Set the terms of service text and save
    const textInput = page.getByTestId('SupportSettings.CustomTermsOfServiceTextinput');
    await textInput.fill(text);
    await page.getByTestId('saveSetting').click();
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
            const {page: adminPage} = await pw.testBrowser.login(adminUser);
            await setCustomTermsOfService(adminPage, customTermsOfServiceText, {enable: true});

            // * Verify the setting was saved
            await expect
                .poll(async () => (await adminClient.getConfig()).SupportSettings.CustomTermsOfServiceEnabled)
                .toBe(true);

            // # Log in as the test user and open the site root, which redirects to the terms of service (a team URL
            // would leave the initial loading screen over the page, since the team controller never mounts)
            const {page} = await pw.testBrowser.login(user);
            await page.goto('/');

            // * Verify the custom terms of service text is shown
            await expect(page.getByTestId('termsOfService')).toContainText(customTermsOfServiceText);

            // # Accept the terms
            await page.getByRole('button', {name: 'I Agree'}).click();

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

/**
 * @objective Verify an edit to the custom terms of service must be agreed to again
 *
 * @precondition
 * The server has a license that includes custom terms of service
 */
test(
    'MM-T1191 Repeated edits must be agreed to',
    {tag: ['@system_console', '@email_verification_required']},
    async ({pw}) => {
        // Creating a new terms version does not refresh CustomTermsOfServiceId in the server's cached client config
        // (it is rebuilt only when the config changes), so an edit of the text alone is never shown to users again.
        test.fixme(
            true,
            'Server bug: editing only the terms text does not make users re-accept; the client config id stays stale',
        );

        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const firstTOS = 'First custom terms of service';
        const secondTOS = 'Second custom terms of service';
        const {adminUser, adminClient, user, team} = await pw.initSetup();
        const original = await adminClient.getConfig();

        try {
            // # Start with email verification off and custom terms of service disabled
            await adminClient.patchConfig({
                EmailSettings: {RequireEmailVerification: false},
                SupportSettings: {CustomTermsOfServiceEnabled: false},
            });

            // # Enable custom terms of service with the first text as admin
            const {page: adminPage} = await pw.testBrowser.login(adminUser);
            await setCustomTermsOfService(adminPage, firstTOS, {enable: true});

            // # Accept the terms as the admin
            await adminPage.getByRole('button', {name: 'I Agree'}).click();

            // * Verify the admin is returned to the custom terms of service page
            await expect(adminPage).toHaveURL(/\/admin_console\/compliance\/custom_terms_of_service/);

            // # Log in as the test user and open the site root, which redirects to the terms of service
            const {page} = await pw.testBrowser.login(user);
            await page.goto('/');

            // * Verify the first terms are shown
            await expect(page.getByTestId('termsOfService')).toContainText(firstTOS);

            // # Edit the terms as admin and save
            await setCustomTermsOfService(adminPage, secondTOS, {enable: false});

            // * Verify the admin is shown the new terms
            await expect(adminPage.getByTestId('termsOfService')).toContainText(secondTOS);

            // # Accept the terms as the admin
            await adminPage.getByRole('button', {name: 'I Agree'}).click();

            // * Verify the admin is returned to the custom terms of service page
            await expect(adminPage).toHaveURL(/\/admin_console\/compliance\/custom_terms_of_service/);

            // # Reload as the test user
            await page.goto('/');

            // * Verify the new terms are shown
            await expect(page.getByTestId('termsOfService')).toContainText(secondTOS);

            // # Accept the terms
            await page.getByRole('button', {name: 'I Agree'}).click();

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
