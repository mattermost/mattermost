// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the forgot password flow resets the password of an existing account via the emailed link.
 */
test(
    'MM-T407 Sign In Forgot password - Email address has account on server',
    {tag: '@authentication'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const newPassword = pw.newTestPassword();

        // # Visit town-square while logged out
        await pw.hasSeenLandingPage();
        await pw.loginPage.expectLoginRedirectFrom(`/${team.name}/channels/town-square`);
        await pw.loginPage.toBeVisible();

        // # Click the forgot password link
        await pw.loginPage.forgotPasswordLink.click();

        // * It redirects to /reset_password with the email input focused
        await expect(pw.loginPage.page).toHaveURL(/\/reset_password/);
        await expect(pw.resetPasswordPage.emailInput).toBeFocused();

        // # Enter the user's email and click reset
        const started = new Date();
        await pw.resetPasswordPage.emailInput.fill(user.email);
        await pw.resetPasswordPage.resetButton.click();

        // * The page shows that the password reset email was sent
        const sent = pw.loginPage.page.locator('#passwordResetEmailSent');
        await expect(sent).toBeVisible();
        await expect(sent.getByText('If the account exists, a password reset email will be sent to:')).toBeVisible();
        await expect(sent.locator('div b').first()).toHaveText(user.email);
        await expect(sent.getByText('Please check your inbox.')).toBeVisible();

        // * The password reset email has the expected content and a 64 character token
        const mail = await getRecentEmail(user.email, {receivedAfter: started});
        expect(mail.body.text).toContain('Reset Your Password');
        expect(mail.body.text).toContain('The password reset link expires in 24 hours.');
        const resetLink = extractEmailLink(mail, '/reset_password_complete');
        expect(new URL(resetLink).searchParams.get('token')).toHaveLength(64);

        // # Visit the password reset link
        await pw.loginPage.page.goto(resetLink);
        await expect(pw.loginPage.page).toHaveURL(/\/reset_password_complete\?token=/);

        // * The new password input is focused
        const resetPasswordInput = pw.loginPage.page.locator('#resetPasswordInput');
        await expect(resetPasswordInput).toBeFocused();

        // # Type a new password and click reset
        await resetPasswordInput.fill(newPassword);
        await pw.loginPage.page.locator('#resetPasswordButton').click();

        // * It redirects to the login page with a success banner
        await expect(pw.loginPage.page).toHaveURL(/\/login\?extra=password_change/);
        await expect(pw.loginPage.page.locator('.AlertBanner.success')).toHaveText('Password updated successfully');

        // # Log in with the new password
        await pw.loginPage.login({...user, password: newPassword});

        // * Login succeeds and lands on town square
        await expect(pw.loginPage.page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
    },
);

/**
 * @objective Verify the login field is focused on the login page and resetting the password for an unknown address sends no email.
 */
test(
    'MM-T406 Sign In Forgot password - Email address not on server (but valid) Focus in login field on login page',
    {tag: '@authentication'},
    async ({pw}) => {
        const {user} = await pw.initSetup();
        const unknownEmail = `unknown.${pw.random.id()}@sample.mattermost.com`;

        // # Go to the login page
        await pw.hasSeenLandingPage();
        await pw.loginPage.goto();
        await pw.loginPage.toBeVisible();

        // * Focus is in the first login field
        await expect(pw.loginPage.loginInput).toBeFocused();

        // # Click "I forgot my password"
        await pw.loginPage.forgotPasswordLink.click();
        await expect(pw.loginPage.page).toHaveURL(/\/reset_password/);

        // # Enter an email that has no account on the server
        const started = new Date();
        await pw.resetPasswordPage.emailInput.fill(unknownEmail);
        await pw.loginPage.page.getByText('Reset my password').click();

        // * The page shows the generic confirmation message
        const sent = pw.loginPage.page.locator('#passwordResetEmailSent');
        await expect(sent).toBeVisible();
        await expect(sent.getByText('If the account exists, a password reset email will be sent to:')).toBeVisible();
        await expect(sent.locator('div b').first()).toHaveText(unknownEmail);
        await expect(sent.getByText('Please check your inbox.')).toBeVisible();

        // * No reset email is sent to the unknown address or to the existing user
        await expect(getRecentEmail(unknownEmail, {receivedAfter: started, timeout: 3000})).rejects.toThrow();
        await expect(getRecentEmail(user.email, {receivedAfter: started, timeout: 1000})).rejects.toThrow();
    },
);
