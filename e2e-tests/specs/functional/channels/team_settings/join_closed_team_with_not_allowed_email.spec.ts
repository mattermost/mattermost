// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';

const emailDomain = 'sample.mattermost.com';

/**
 * @objective Verify a person cannot sign up through the team invite link with an email address outside the
 * team's single allowed domain.
 */
test(
    'MM-T387 Try to join a closed team from a NON-mattermost email address via "Get Team Invite Link"',
    {tag: '@team_settings'},
    async ({pw, page}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const {restore} = await adminClient.patchConfig({
            GuestAccountsSettings: {Enable: false},
            LdapSettings: {Enable: false},
        });

        try {
            const {context, page: adminPage} = await pw.testBrowser.login(adminUser);
            await context.grantPermissions(['clipboard-read', 'clipboard-write']);
            const channelsPage = new ChannelsPage(adminPage);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Allow only users from 'sample.mattermost.com'
            const teamSettings = await channelsPage.openTeamSettings();
            const accessSettings = await teamSettings.openAccessTab();
            await accessSettings.enableAllowedDomains();
            await accessSettings.addDomain(emailDomain);
            await teamSettings.save();
            await teamSettings.verifySavedMessage();
            await teamSettings.close();
            await expect(teamSettings.container).not.toBeVisible();

            // # Copy the team invite link from the Invite people modal
            await channelsPage.sidebarLeft.teamMenuButton.click();
            await channelsPage.teamMenu.clickInvitePeople();
            const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
            await inviteModal.toBeVisible();
            await inviteModal.copyInviteLinkButton.click();
            const inviteLink = await adminPage.evaluate(() => navigator.clipboard.readText());
            expect(inviteLink).toContain('/signup_user_complete/');

            // # Visit the invite link as a logged out user and try to sign up with a non-allowed email
            const username = `user${pw.random.id()}`;
            await pw.hasSeenLandingPage();
            await pw.signupPage.goto(inviteLink);
            await pw.signupPage.toBeVisible();
            await pw.signupPage.emailInput.fill(`${username}@sample.gmail.com`);
            await pw.signupPage.usernameInput.fill(username);
            await pw.signupPage.passwordInput.fill(pw.newTestPassword());
            await pw.signupPage.termsAndPrivacyCheckBox.check();
            await pw.signupPage.createAccountButton.click();

            // * The domain restriction error is shown
            await expect(
                page.getByText(
                    `The following email addresses do not belong to an accepted domain: ${emailDomain}. Please contact your System Administrator for details.`,
                ),
            ).toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a user whose email is outside the team's allowed domain cannot join the team from the
 * 'Join another team' page.
 */
test(
    "MM-T2341 Cannot add a user to a team if the user's email is not from the correct domain",
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const {restore} = await adminClient.patchConfig({
            GuestAccountsSettings: {Enable: false},
            LdapSettings: {Enable: false},
        });

        try {
            const {channelsPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Make the team public and allow only users from 'sample.mattermost.com'
            const teamSettings = await channelsPage.openTeamSettings();
            const accessSettings = await teamSettings.openAccessTab();
            await accessSettings.setPublicTeam(true);
            await accessSettings.enableAllowedDomains();
            await accessSettings.addDomain(emailDomain);
            await teamSettings.save();
            await teamSettings.verifySavedMessage();
            await teamSettings.close();
            await expect(teamSettings.container).not.toBeVisible();

            // # Create a user with a different email domain, who is a member of another team
            const randomUser = await pw.random.user();
            const outsider = await adminClient.createUser(
                {...randomUser, email: `${randomUser.username}@sample.gmail.com`},
                '',
                '',
            );
            outsider.password = randomUser.password;
            await pw.setDefaultOnboardingPreferences(adminClient, outsider.id);
            const otherTeam = await adminClient.createTeam(await pw.random.team('other-team', 'Other Team'));
            await adminClient.addToTeam(otherTeam.id, outsider.id);

            // # Log in as that user and open 'Join another team'
            const {channelsPage: outsiderPage, page: outsiderBrowserPage} = await pw.testBrowser.login(outsider);
            await outsiderPage.goto(otherTeam.name, 'town-square');
            await outsiderPage.toBeVisible();
            await outsiderPage.sidebarLeft.teamMenuButton.click();
            await outsiderPage.teamMenu.joinAnotherTeam.click();

            // # Try to join the restricted team
            await outsiderBrowserPage.getByRole('link', {name: team.display_name}).click();

            // * The user cannot join because of the domain restriction
            await expect(
                outsiderBrowserPage.getByText(
                    'The user cannot be added as the domain associated with the account is not permitted.',
                ),
            ).toBeVisible();
        } finally {
            await restore();
        }
    },
);
