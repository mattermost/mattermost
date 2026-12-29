// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a new user can create an account from the login page link of a public team,
 * verify their email through the welcome email and land in the team's Town Square.
 *
 * @precondition
 * Email is configured on the server.
 */
test(
    'MM-T400 Create account from login page link using email-password',
    {tag: ['@authentication', '@onboarding', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, team} = await pw.initSetup();
        const page = pw.loginPage.page;

        // # Require email verification, enable onboarding and disable LDAP
        const {restore} = await adminClient.patchConfig({
            LdapSettings: {Enable: false},
            EmailSettings: {RequireEmailVerification: true},
            ServiceSettings: {EnableOnboardingFlow: true},
        });

        try {
            const config = await adminClient.getConfig();
            const user = await pw.random.user();

            // # Allow any user to join the team
            await adminClient.patchTeam({id: team.id, allow_open_invite: true});

            // # Visit the team URL while logged out
            await pw.hasSeenLandingPage();
            await page.goto(`/${team.name}`);
            await expect(pw.loginPage.bodyCard).toBeVisible();

            // # Attempt to create a new account from the login page link
            await pw.loginPage.createAccountLink.click();
            await pw.signupPage.toBeVisible();
            await expect(pw.signupPage.emailInput).toBeFocused();
            const started = new Date();
            await pw.signupPage.emailInput.fill(user.email);
            await pw.signupPage.usernameInput.fill(user.username);
            await pw.signupPage.passwordInput.fill(user.password);
            await pw.signupPage.termsAndPrivacyCheckBox.check();
            await pw.signupPage.createAccountButton.click();

            // * The user is told to verify their email
            await expect(page.getByText('You’re almost done!')).toBeVisible();

            // # Read the welcome email
            const mail = await getRecentEmail(user.email, {receivedAfter: started});

            // * The email subject and body are correct
            expect(mail.subject).toContain(`[${config.TeamSettings.SiteName}] You joined`);
            expect(mail.body.text).toContain('Welcome to the team');
            expect(mail.body.text).toContain('Click below to verify your email address.');
            expect(mail.body.text).toContain(
                `This email address was used to create an account with ${config.TeamSettings.SiteName}.`,
            );

            // # Follow the verification link
            await page.goto(extractEmailLink(mail, '/do_verify_email'));

            // * The email is pre-filled and the password input is focused
            await expect(pw.loginPage.loginInput).toHaveValue(user.email);
            await expect(pw.loginPage.passwordInput).toBeFocused();
            await pw.loginPage.passwordInput.fill(user.password);

            // # Click on the login button
            await pw.loginPage.signInButton.click();

            // # Close the onboarding task list
            const taskListButton = page.locator('[data-cy=onboarding-task-list-action-button]');
            await expect(taskListButton).toBeVisible();
            if ((await taskListButton.locator('i.icon-close').count()) > 0) {
                await taskListButton.click();
            }

            // * The display name of the team the user was invited to is shown
            await expect(pw.channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

            // * Town Square is the selected channel
            await expect(page.locator('.SidebarChannel.active #sidebarItem_town-square')).toBeVisible();
            await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
        } finally {
            await restore();
        }
    },
);
