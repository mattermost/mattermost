// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function signupWithEmail(pw: PlaywrightExtended, email: string, username: string, password: string) {
    // # Go to /login and click on the sign up link
    await pw.loginPage.goto();
    await expect(pw.loginPage.createAccountLink).toBeVisible();
    await pw.loginPage.createAccountLink.click();

    // # Fill the signup form, accept the terms and create the account
    await pw.signupPage.toBeVisible();
    await pw.signupPage.emailInput.fill(email);
    await pw.signupPage.usernameInput.fill(username);
    await pw.signupPage.passwordInput.fill(password);
    await pw.signupPage.termsAndPrivacyCheckBox.check();
    await pw.signupPage.createAccountButton.click();
}

/**
 * @objective Verify signing up with an email address that already has an account shows an error.
 */
test('MM-T403 Email address already exists', {tag: ['@authentication', '@onboarding']}, async ({pw}) => {
    const {adminClient} = await pw.initSetup();

    // # Disable other auth options and make sure there is a team the new user can join
    const {restore} = await adminClient.patchConfig({
        Office365Settings: {Enable: false},
        LdapSettings: {Enable: false},
    });
    await adminClient.createTeam({...(await pw.random.team('open-team', 'Open Team')), allow_open_invite: true});

    try {
        const uniqueId = pw.random.id();
        const email = `unique.${uniqueId}@sample.mattermost.com`;

        // # Sign up a new user with an email address
        await pw.hasSeenLandingPage();
        await signupWithEmail(pw, email, `unique.${uniqueId}`, pw.newTestPassword());

        // * The Logout button, the teams the user can join and the create team link are shown
        await expect(pw.selectTeamPage.logoutLink).toBeVisible();
        await expect(pw.selectTeamPage.content).toBeVisible();
        await expect(pw.selectTeamPage.createNewTeamLink).toHaveAttribute('href', '/create_team');
        await expect(pw.selectTeamPage.createNewTeamLink).toBeVisible();

        // # Log out and sign up another user with the same email but a different username and password
        await pw.selectTeamPage.logoutLink.click();
        await signupWithEmail(pw, email, 'unique-2', pw.newTestPassword());

        // * An error is shown below the Create account button
        await expect(pw.signupPage.emailAlreadyExistsError).toBeVisible();
    } finally {
        await restore();
    }
});
