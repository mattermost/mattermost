// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a new user can sign up with a team invite link copied from the Invite people modal,
 * verify their email and land in the team's Town Square.
 *
 * @precondition
 * Email is configured on the server.
 */
test(
    'MM-T398 Use team invite link to sign up using email and password',
    {tag: ['@authentication', '@onboarding', '@email_verification_required']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const page = pw.loginPage.page;

        // # Require email verification and enable onboarding
        const {restore} = await adminClient.patchConfig({
            ServiceSettings: {EnableOnboardingFlow: true},
            EmailSettings: {RequireEmailVerification: true},
        });

        try {
            const config = await adminClient.getConfig();
            const user = await pw.random.user();

            // # As an admin, open the Invite people modal and copy the invite link
            const {channelsPage, page: adminPage} = await pw.testBrowser.login(adminUser);
            await adminPage.context().grantPermissions(['clipboard-read', 'clipboard-write']);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            await channelsPage.sidebarLeft.teamMenuButton.click();
            await channelsPage.teamMenu.clickInvitePeople();
            const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
            await inviteModal.toBeVisible();
            await inviteModal.copyInviteLinkButton.click();
            await expect
                .poll(() => adminPage.evaluate(() => navigator.clipboard.readText()))
                .toContain('/signup_user_complete');
            const inviteLink = new URL(await adminPage.evaluate(() => navigator.clipboard.readText()));

            // # Visit the invite link while logged out
            await pw.hasSeenLandingPage();
            await pw.signupPage.goto(`${inviteLink.pathname}${inviteLink.search}`);

            // * The email signup page is shown
            await expect(pw.signupPage.emailAddressLabel).toBeVisible();
            await expect(pw.signupPage.choosePasswordPlaceholder).toBeVisible();

            // # Type email, username and password, accept the terms and create the account
            const started = new Date();
            await pw.signupPage.emailInput.fill(user.email);
            await pw.signupPage.usernameInput.fill(user.username);
            await pw.signupPage.passwordInput.fill(user.password);
            await pw.signupPage.termsAndPrivacyCheckBox.check();
            await pw.signupPage.createAccountButton.click();

            // * The user is told to verify their email
            await expect(pw.verifyEmailPage.title).toBeVisible();

            // # Read the welcome email
            const mail = await getRecentEmail(user.email, {receivedAfter: started});

            // * The email body is correct
            expect(mail.body.text).toContain('Welcome to the team');
            expect(mail.body.text).toContain(
                `This email address was used to create an account with ${config.TeamSettings.SiteName}.`,
            );
            const verifyLink = extractEmailLink(mail, '/do_verify_email');

            // * The URL in the address bar does not have an `undefined` team name appended
            await pw.signupPage.expectUrlWithoutUndefined();

            // # Visit the verification link
            await pw.verifyEmailPage.gotoVerificationLink(verifyLink);

            // * The email is pre-filled; log in
            await expect(pw.loginPage.loginInput).toHaveValue(user.email);
            await pw.loginPage.passwordInput.fill(user.password);
            await pw.loginPage.signInButton.click();
            await expect(pw.loginPage.invalidCredentialsError).toHaveCount(0);

            // # Close the onboarding task list
            await pw.channelsPage.onboardingTaskList.closeIfOpen();

            // * The display name of the team the user joined is correct
            await expect(pw.channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

            // * Town Square is the selected channel
            await expect(pw.channelsPage.sidebarLeft.activeItemWithText('Town Square')).toBeVisible();
            await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
        } finally {
            await restore();
        }
    },
);
