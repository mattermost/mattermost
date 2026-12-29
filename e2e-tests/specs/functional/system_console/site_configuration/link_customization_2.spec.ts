// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {
    hrefTo,
    openCustomizationAsAdmin,
    resetSupportSettingsToDefault,
    saveConsoleSettings,
} from './customization_helpers';

const tosLink = 'https://github.com/mattermost/platform/blob/master/README.md';
const privacyLink = 'https://github.com/mattermost/platform/blob/master/README.md';
const fixedTermsOfService = 'https://mattermost.com/pl/terms-of-use/';
const fixedPrivacyPolicy = 'https://mattermost.com/pl/privacy-policy/';

restoreConfigSectionsAfterEach(['SupportSettings', 'NativeAppSettings', 'TeamSettings']);

test.beforeEach(async () => {
    await resetSupportSettingsToDefault();
});

/**
 * @objective Verify custom Terms and Privacy links do not change the About modal links
 */
test(
    'MM-T1032 - Customization: Custom Terms and Privacy links in the About modal',
    {tag: ['@system_console']},
    async ({pw}) => {
        const {page, channelsPage} = await openCustomizationAsAdmin(pw);

        // # Edit the TOS and Privacy links and save
        await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').fill(tosLink);
        await page.getByTestId('SupportSettings.PrivacyPolicyLinkinput').fill(privacyLink);
        await saveConsoleSettings(page);

        // # Go back to the team and open the About modal
        await channelsPage.goto();
        await channelsPage.toBeVisible();
        const aboutModal = await channelsPage.globalHeader.openAbout();

        // * Verify the links are unchanged and point to the default pages
        await expect(aboutModal.container.locator('#tosLink')).toHaveText(/Terms of Use/);
        await expect(aboutModal.container.locator('#tosLink')).toHaveAttribute('href', hrefTo(fixedTermsOfService));
        await expect(aboutModal.container.locator('#privacyLink')).toHaveText(/Privacy Policy/);
        await expect(aboutModal.container.locator('#privacyLink')).toHaveAttribute('href', hrefTo(fixedPrivacyPolicy));
    },
);

/**
 * @objective Verify a blank Terms of Service link leaves the default link in the About modal
 */
test('MM-T1034 - Customization: Blank TOS link field (About modal)', {tag: ['@system_console']}, async ({pw}) => {
    const {page, channelsPage} = await openCustomizationAsAdmin(pw);

    // # Empty the Terms of Service field and save
    await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').fill('any');
    await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').clear();
    await saveConsoleSettings(page);

    // # Go back to the team and open the About modal
    await channelsPage.goto();
    await channelsPage.toBeVisible();
    const aboutModal = await channelsPage.globalHeader.openAbout();

    // * Verify the TOS link is the default
    await expect(aboutModal.container.locator('#tosLink')).toHaveText(/Terms of Use/);
    await expect(aboutModal.container.locator('#tosLink')).toHaveAttribute('href', hrefTo(fixedTermsOfService));
});

/**
 * @objective Verify a blank Privacy Policy link hides the link in the login and signup pages while the About modal keeps the default
 */
test('MM-T1035 - Customization Blank Privacy hides the link', {tag: ['@system_console']}, async ({pw}) => {
    const {page, channelsPage, systemConsolePage} = await openCustomizationAsAdmin(pw);

    // # Clear the Privacy Policy field and save
    await page.getByTestId('SupportSettings.PrivacyPolicyLinkinput').clear();
    await saveConsoleSettings(page);

    // # Go back to the team and open the About modal
    await channelsPage.goto();
    await channelsPage.toBeVisible();
    const aboutModal = await channelsPage.globalHeader.openAbout();

    // * Verify the TOS and privacy links are there
    await expect(aboutModal.container.locator('#tosLink')).toBeVisible();
    await expect(aboutModal.container.locator('#tosLink')).toHaveText(/Terms of Use/);
    await expect(aboutModal.container.locator('#privacyLink')).toHaveText(/Privacy Policy/);
    await expect(aboutModal.container.locator('#privacyLink')).toHaveAttribute('href', hrefTo(fixedPrivacyPolicy));

    // # Log out
    await aboutModal.close();
    await channelsPage.logout();

    // * Verify the user was redirected to the login page and there is no privacy link
    await expect(page).toHaveURL(/\/login/);
    await systemConsolePage.loginPage.toBeVisible();
    const footer = page.getByTestId('hfroute-footer');
    await expect(footer.getByRole('link', {name: 'Terms', exact: true})).toBeVisible();
    await expect(footer.getByText('Privacy Policy')).toHaveCount(0);

    // # Visit the signup page
    await page.getByRole('link', {name: "Don't have an account?"}).click();

    // * Verify there is no privacy link
    await expect(footer).toBeVisible();
    await expect(footer.getByText('Privacy Policy')).toHaveCount(0);
});
