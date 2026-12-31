// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {escapeRegExp, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setupOpenServerLogin(pw: PlaywrightExtended) {
    const {adminClient, user} = await pw.initSetup();

    // # Disable other auth options
    const {restore} = await adminClient.patchConfig({
        Office365Settings: {Enable: false},
        LdapSettings: {Enable: false},
    });
    try {
        const config = await adminClient.getConfig();

        // # Visit the login page logged out
        await pw.hasSeenLandingPage();
        await pw.loginPage.goto();
        await pw.loginPage.toBeVisible();

        return {config, restore, user};
    } catch (error) {
        await restore();
        throw error;
    }
}

test.describe('Login page with open server', () => {
    /**
     * @objective Verify the login field is focused when the login page loads.
     */
    test('MM-T3306_2 Should autofocus on email field on page load', {tag: '@authentication'}, async ({pw}) => {
        // # Load the login page
        const {restore} = await setupOpenServerLogin(pw);

        try {
            // * The email/username field is focused
            await expect(pw.loginPage.loginInput).toBeFocused();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify all elements of the login page render, including links, footer and copyright.
     */
    test('MM-T3306_1 Should render all elements of the page', {tag: '@authentication'}, async ({pw}) => {
        const {config, restore} = await setupOpenServerLogin(pw);

        try {
            // * The URL and title are correct
            await expect(pw.loginPage.page).toHaveURL(/\/login/);
            await expect(pw.loginPage.page).toHaveTitle(new RegExp(config.TeamSettings.SiteName));

            // # Remove autofocus from the login input
            await pw.loginPage.title.click();

            // * The login inputs and sign in button are visible
            await expect(pw.loginPage.loginPlaceholder).toBeVisible();
            await expect(pw.loginPage.passwordPlaceholder).toBeVisible();
            await expect(pw.loginPage.signInButton).toBeVisible();

            // * The forgot password and create account links are visible
            await expect(pw.loginPage.forgotPasswordLink).toBeVisible();
            await expect(pw.loginPage.forgotPasswordLink).toHaveAttribute('href', '/reset_password');
            await expect(pw.loginPage.createAccountLink).toBeVisible();
            await expect(pw.loginPage.createAccountLink).toHaveAttribute('href', /\/signup_user_complete/);

            // * The footer links point at the configured support links
            const footer = pw.loginPage.footer;
            await expect(footer.container).toBeVisible();
            const links: Array<[typeof footer.aboutLink, string]> = [
                [footer.aboutLink, config.SupportSettings.AboutLink],
                [footer.privacyPolicyLink, config.SupportSettings.PrivacyPolicyLink],
                [footer.termsLink, config.SupportSettings.TermsOfServiceLink],
                [footer.helpLink, config.SupportSettings.HelpLink],
            ];
            for (const [link, configured] of links) {
                await expect(link).toBeVisible();
                await expect(link).toHaveAttribute('href', configured ? new RegExp(escapeRegExp(configured)) : /.+/);
            }

            // * The copyright is shown
            await expect(footer.copyright).toContainText(`© ${new Date().getFullYear()} Mattermost Inc.`);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Log in button stays enabled when both fields are empty.
     */
    test(
        'MM-T3306_3 Should keep enable Log in button when empty email/username and password field',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore} = await setupOpenServerLogin(pw);

            try {
                // # Clear both fields
                await pw.loginPage.loginPlaceholder.clear();
                await pw.loginPage.passwordPlaceholder.clear();

                // * The Log in button is enabled
                await expect(pw.loginPage.signInButton).toBeEnabled();
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the Log in button stays enabled when only the password is entered.
     */
    test(
        'MM-T3306_4 Should keep enable Log in button when empty email/username field',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore} = await setupOpenServerLogin(pw);

            try {
                // # Clear the email/username field and enter a password
                await pw.loginPage.loginPlaceholder.clear();
                await pw.loginPage.passwordPlaceholder.fill('samplepassword');

                // * The Log in button is enabled
                await expect(pw.loginPage.signInButton).toBeEnabled();
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the Log in button stays enabled when only the username is entered.
     */
    test(
        'MM-T3306_5 Should keep enable Log in button when empty password field',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore} = await setupOpenServerLogin(pw);

            try {
                // # Enter a username and clear the password
                await pw.loginPage.loginPlaceholder.fill('sampleusername');
                await pw.loginPage.passwordPlaceholder.clear();

                // * The Log in button is enabled
                await expect(pw.loginPage.signInButton).toBeEnabled();
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify an invalid username and password show an error.
     */
    test(
        'MM-T3306_6 Should show error with invalid email/username and password',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore, user} = await setupOpenServerLogin(pw);

            try {
                const invalidEmail = `${pw.random.id()}-user`;
                const invalidPassword = `${pw.random.id()}-password`;
                expect(invalidEmail).not.toEqual(user.username);
                expect(invalidPassword).not.toEqual(user.password);

                // # Enter an invalid email/username and password and submit
                await pw.loginPage.submitCredentials(invalidEmail, invalidPassword);

                // * The invalid credentials error is shown
                await expect(pw.loginPage.invalidCredentialsError).toBeVisible();
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify a valid username with an invalid password shows an error.
     */
    test('MM-T3306_7 Should show error with invalid password', {tag: '@authentication'}, async ({pw}) => {
        const {restore, user} = await setupOpenServerLogin(pw);

        try {
            const invalidPassword = `${pw.random.id()}-password`;
            expect(invalidPassword).not.toEqual(user.password);

            // # Enter the real username with an invalid password and submit
            await pw.loginPage.submitCredentials(user.username, invalidPassword);

            // * The invalid credentials error is shown
            await expect(pw.loginPage.invalidCredentialsError).toBeVisible();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify a valid email/username and password logs in and the user can log out.
     */
    test(
        'MM-T3306_8 Should login with a valid email and password and logout',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore, user} = await setupOpenServerLogin(pw);

            try {
                // # Log in with valid credentials
                await pw.loginPage.login(user);

                // * It redirects into the main channel page
                await expect(pw.loginPage.page).toHaveURL(/\/channels\/town-square/);

                // # Log out via the user menu
                await pw.channelsPage.logout();

                // * It redirects into the login page
                await expect(pw.loginPage.page).toHaveURL(/\/login/);
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify a valid email/username and password logs in with the Enter key and the user can log out.
     */
    test(
        'Should login with a valid email and password using enter key and logout',
        {tag: '@authentication'},
        async ({pw}) => {
            const {restore, user} = await setupOpenServerLogin(pw);

            try {
                // # Enter valid credentials and press Enter in the password field
                await pw.loginPage.loginPlaceholder.fill(user.username);
                await pw.loginPage.passwordInput.fill(user.password);
                await pw.loginPage.passwordInput.press('Enter');

                // * It redirects into the main channel page
                await expect(pw.loginPage.page).toHaveURL(/\/channels\/town-square/);

                // # Log out via the user menu
                await pw.channelsPage.logout();

                // * It redirects into the login page
                await expect(pw.loginPage.page).toHaveURL(/\/login/);
            } finally {
                await restore();
            }
        },
    );
});
