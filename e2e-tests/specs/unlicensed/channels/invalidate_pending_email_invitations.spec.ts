// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, extractEmailLink, getRecentEmail, test} from '@mattermost/playwright-lib';

import {getVerifiedInviteLink, inviteUserByEmail} from '../../functional/channels/team_settings/email_invite_helpers';

/**
 * @objective Verify an admin can invalidate pending email invitations in the System Console,
 * after which the invitation links no longer work.
 *
 * @precondition
 * A Team Edition server with email configured.
 */
test(
    'MM-T399 Invalidate Pending Email Invitations',
    {tag: ['@authentication', '@onboarding', '@te_only']},
    async ({pw}) => {
        await pw.requireUnlicensedServer();
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Disable LDAP, and enable onboarding and email invitations
        const {restore} = await adminClient.patchConfig({
            LdapSettings: {Enable: false},
            ServiceSettings: {EnableOnboardingFlow: true, EnableEmailInvitations: true},
        });

        try {
            const siteName = (await adminClient.getConfig()).TeamSettings.SiteName;
            const randomId = pw.random.id();
            const usernameOne = `user${randomId}a`;
            const usernameTwo = `user${randomId}b`;
            const emailOne = `${usernameOne}@sample.mattermost.com`;
            const emailTwo = `${usernameTwo}@sample.mattermost.com`;
            const emailThree = `user${randomId}c@sample.mattermost.com`;
            const password = pw.newTestPassword();

            // # As the sysadmin, invite the first user
            const {channelsPage, page: adminPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const firstInviteStarted = new Date(Date.now() - 5_000);
            await inviteUserByEmail(channelsPage, team, emailOne);

            // # Follow the invitation email link as the first user and sign up
            const signupLinkOne = await getVerifiedInviteLink({
                sender: adminUser.username,
                email: emailOne,
                team,
                siteName,
                receivedAfter: firstInviteStarted,
            });
            await pw.hasSeenLandingPage();
            const page = pw.signupPage.page;
            await pw.signupPage.goto(signupLinkOne);
            await pw.signupPage.toBeVisible();
            await pw.signupPage.usernameInput.fill(usernameOne);
            await pw.signupPage.createInvitedUser(password);

            // * The signup was successful and the user is in the team
            await expect(pw.channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

            // # As the sysadmin, invite two more users and close the modal
            await adminPage.reload();
            await channelsPage.toBeVisible();
            const laterInvitesStarted = new Date(Date.now() - 5_000);
            await channelsPage.sidebarLeft.teamMenuButton.click();
            await channelsPage.teamMenu.clickInvitePeople();
            const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
            await inviteModal.toBeVisible();
            await inviteModal.addEmail(emailTwo);
            await inviteModal.addEmail(emailThree);
            await inviteModal.submitInvites();
            const invitedModal = await channelsPage.getMembersInvitedModal(team.display_name);
            await invitedModal.toBeVisible();
            await invitedModal.close();

            // # Go to the System Console and invalidate the pending email invites
            await adminPage.goto('/admin_console/authentication/signup');
            await adminPage
                .locator('#InvalidateEmailInvitesButton')
                .getByText('Invalidate pending email invites')
                .click();

            // * The invitations are reported as invalidated before the invite link is followed
            await expect(adminPage.getByText('Pending email invitations invalidated successfully')).toBeVisible();

            // # Follow the invitation email link of the second user and try to create an account
            const mailTwo = await getRecentEmail(emailTwo, {receivedAfter: laterInvitesStarted});
            await page.context().clearCookies();
            await pw.signupPage.goto(extractEmailLink(mailTwo, '/signup_user_complete/'));

            // # Attempt to create an account with the invalidated invite
            await pw.signupPage.toBeVisible();
            await pw.signupPage.usernameInput.fill(usernameTwo);
            await pw.signupPage.passwordInput.fill(password);
            await pw.signupPage.termsAndPrivacyCheckBox.check();
            await pw.signupPage.createAccountButton.click();

            // * The invite was invalidated, so the signup is rejected as not valid and the user stays on the signup page
            await expect(page.getByText('The signup link does not appear to be valid.')).toBeVisible();
            await expect(pw.signupPage.createAccountButton).toBeVisible();
        } finally {
            await restore();
        }
    },
);
