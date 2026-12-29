// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {escapeRegExp, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function openSignupPage(pw: PlaywrightExtended) {
    const {adminClient} = await pw.initSetup();

    // # Disable other auth options
    const {restore} = await adminClient.patchConfig({
        Office365Settings: {Enable: false},
        LdapSettings: {Enable: false},
    });
    const config = await adminClient.getConfig();

    // # Go to the signup email page while logged out
    await pw.hasSeenLandingPage();
    await pw.signupPage.goto();
    await pw.signupPage.toBeVisible();

    return {config, restore};
}

test.describe('Signup Email page', () => {
    /**
     * @objective Verify the signup email page renders with the site name in the title.
     */
    test('should render', {tag: '@authentication'}, async ({pw}) => {
        // # Open the signup page
        const {config, restore} = await openSignupPage(pw);

        try {
            const page = pw.signupPage.page;

            // * The URL is the signup page and the body is loaded
            await expect(page).toHaveURL(/\/signup_user_complete/);
            await expect(pw.signupPage.bodyCard).toBeVisible();

            // * The title includes the site name
            await expect(page).toHaveTitle(new RegExp(escapeRegExp(config.TeamSettings.SiteName)));
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the header shows a Back button with an icon.
     */
    test('should match elements, back button', {tag: '@authentication'}, async ({pw}) => {
        // # Open the signup page
        const {restore} = await openSignupPage(pw);

        try {
            const page = pw.signupPage.page;

            // * The Back button and its icon are shown
            await expect(page.getByTestId('back_button')).toBeVisible();
            await expect(page.getByTestId('back_button')).toHaveText('Back');
            await expect(page.locator('#back_button_icon')).toBeVisible();
            await expect(page.locator('#back_button_icon')).toHaveAttribute('title', 'Back Icon');
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the body of the signup page shows the form fields, hints, terms checkbox and disabled submit button.
     */
    test('should match elements, body', {tag: '@authentication'}, async ({pw}) => {
        // # Open the signup page
        const {config, restore} = await openSignupPage(pw);

        try {
            const signup = pw.signupPage;
            const page = signup.page;

            // * The headings and the log in link are shown
            await expect(page.locator('.header-logo-link')).toBeVisible();
            await expect(page.locator('.signup-body-card-title')).toContainText(
                config.TeamSettings.CustomDescriptionText,
            );
            await expect(page.locator('.signup-body-message-title')).toContainText('Let’s get started');
            await expect(page.locator('.alternate-link__message')).toContainText('Already have an account?');
            await expect(page.locator('.alternate-link__link')).toContainText('Log in');
            await expect(page.locator('.alternate-link__link')).toHaveAttribute('href', '/login');

            // * The email field is visible and focused
            await expect(signup.emailInput).toBeVisible();
            await expect(signup.emailInput).toBeFocused();

            // * The username field and its hint are shown
            await expect(signup.usernameInput).toBeVisible();
            await expect(signup.usernameInput).toHaveAttribute('placeholder', 'Choose a Username');
            await expect(
                page.getByText('You can use lowercase letters, numbers, periods, dashes, and underscores.'),
            ).toBeVisible();

            // * The password field and its hint are shown
            await expect(signup.passwordInput).toBeVisible();
            await expect(signup.passwordInput).toHaveAttribute('placeholder', 'Choose a Password');
            await expect(page.getByText(/Your password must be \d+-72 characters long\./)).toBeVisible();

            // * The terms and privacy checkbox is unchecked
            await expect(signup.termsAndPrivacyCheckBox).toBeVisible();
            await expect(signup.termsAndPrivacyCheckBox).not.toBeChecked();
            await expect(page.getByText(/I agree to the/i)).toBeVisible();

            // * The submit button is disabled without accepting the terms
            await signup.createAccountButton.scrollIntoViewIfNeeded();
            await expect(signup.createAccountButton).toBeVisible();
            await expect(signup.createAccountButton).toContainText('Create account');
            await expect(signup.createAccountButton).toBeDisabled();

            // * The terms and privacy links point at the configured links
            const label = page.locator('label[for="signup-body-card-form-check-terms-and-privacy"]');
            const termsLink = label.getByText('Acceptable Use Policy');
            const privacyLink = label.getByText('Privacy Policy');
            await expect(termsLink).toBeVisible();
            await expect(termsLink).toHaveAttribute(
                'href',
                config.SupportSettings.TermsOfServiceLink
                    ? new RegExp(escapeRegExp(config.SupportSettings.TermsOfServiceLink))
                    : /.+/,
            );
            await expect(privacyLink).toBeVisible();
            await expect(privacyLink).toHaveAttribute(
                'href',
                config.SupportSettings.PrivacyPolicyLink
                    ? new RegExp(escapeRegExp(config.SupportSettings.PrivacyPolicyLink))
                    : /.+/,
            );
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the footer shows About, Privacy Policy, Terms and Help links and the copyright.
     */
    test('should match elements, footer', {tag: '@authentication'}, async ({pw}) => {
        // # Open the signup page and scroll to the footer
        const {config, restore} = await openSignupPage(pw);

        try {
            const footer = pw.signupPage.footer;
            await footer.container.scrollIntoViewIfNeeded();
            await expect(footer.container).toBeVisible();

            // * Each footer link points at the configured support link
            const links = [
                {link: footer.aboutLink, configured: config.SupportSettings.AboutLink},
                {link: footer.privacyPolicyLink, configured: config.SupportSettings.PrivacyPolicyLink},
                {link: footer.termsLink, configured: config.SupportSettings.TermsOfServiceLink},
                {link: footer.helpLink, configured: config.SupportSettings.HelpLink},
            ];
            for (const {link, configured} of links) {
                await expect(link).toBeVisible();
                await expect(link).toHaveAttribute(
                    'href',
                    configured ? new RegExp(`${escapeRegExp(configured)}/*`) : /.+/,
                );
            }

            // * The copyright is shown
            await expect(footer.copyright).toContainText(`© ${new Date().getFullYear()} Mattermost Inc.`);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the submit button is enabled only after the terms and privacy checkbox is checked.
     */
    test('should enable submit button when terms checkbox is checked', {tag: '@authentication'}, async ({pw}) => {
        const {restore} = await openSignupPage(pw);

        try {
            const signup = pw.signupPage;

            // # Fill in valid form data
            await signup.emailInput.fill('test@example.com');
            await signup.usernameInput.fill('testuser');
            await signup.passwordInput.fill('validPassword123');

            // * The submit button is disabled
            await expect(signup.createAccountButton).toBeDisabled();

            // # Check the terms and privacy checkbox
            await signup.termsAndPrivacyCheckBox.check();

            // * The checkbox is checked and the submit button is enabled
            await expect(signup.termsAndPrivacyCheckBox).toBeChecked();
            await expect(signup.createAccountButton).toBeEnabled();
        } finally {
            await restore();
        }
    });
});
