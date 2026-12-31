// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user can sign in with email and with username, and log out between the two.
 */
test('MM-T3080 Sign in email/pwd account', {tag: ['@authentication', '@smoke']}, async ({pw}) => {
    const {user} = await pw.initSetup();
    const loginInput = pw.loginPage.loginInput;

    await pw.hasSeenLandingPage();
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();

    // # Sign in with the user's email
    await pw.loginPage.title.click();
    await loginInput.fill(user.email);
    await pw.loginPage.passwordInput.fill(user.password);
    await expect(pw.loginPage.signInButton).toBeEnabled();
    await pw.loginPage.signInButton.click();

    // * Login succeeds and redirects into the main channel page
    await expect(pw.loginPage.page).toHaveURL(/\/channels\/town-square/);

    // # Log out via the user menu
    await pw.channelsPage.logout();

    // * Logout succeeds and redirects into the login page
    await expect(pw.loginPage.page).toHaveURL(/\/login/);

    // # Sign in with the user's username
    await pw.loginPage.title.click();
    await loginInput.fill(user.username);
    await pw.loginPage.passwordInput.fill(user.password);
    await expect(pw.loginPage.signInButton).toBeEnabled();
    await pw.loginPage.signInButton.click();

    // * Login succeeds and redirects into the main channel page
    await expect(pw.loginPage.page).toHaveURL(/\/channels\/town-square/);
});
