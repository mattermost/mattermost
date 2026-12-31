// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';

import {allowOnlyUsersFromDomain, getVerifiedInviteLink, inviteUserByEmail} from './email_invite_helpers';

/**
 * @objective Verify a user whose email matches the team's single allowed domain (sample.mattermost.com) can be invited by
 * email, follow the emailed link, sign up and land in the team's Town Square.
 */
test(
    "MM-T386 Invite new user to closed team with 'Allow only users with a specific email domain to join this team' set to 'sample.mattermost.com'",
    {tag: '@team_settings'},
    async ({pw, page}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();

        const {restore} = await adminClient.patchConfig({
            LdapSettings: {Enable: false},
            ServiceSettings: {EnableOnboardingFlow: true, EnableEmailInvitations: true},
        });

        try {
            const config = await adminClient.getConfig();
            const siteName = config.TeamSettings.SiteName;

            const id = pw.random.id();
            const username = `user${id}`;
            const email = `user${id}@sample.mattermost.com`;

            const {channelsPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Allow only users from the 'sample.mattermost.com' domain
            await allowOnlyUsersFromDomain(channelsPage, 'sample.mattermost.com');

            // # Invite the user by email
            const invitationStarted = new Date(Date.now() - 5_000);
            await inviteUserByEmail(channelsPage, team, email);

            // * Verify the invitation email and follow its link
            const signupLink = await getVerifiedInviteLink({
                sender: adminUser.username,
                email,
                team,
                siteName,
                receivedAfter: invitationStarted,
            });
            await pw.hasSeenLandingPage();
            await pw.signupPage.goto(signupLink);
            await pw.signupPage.toBeVisible();

            // # Sign up with a username and password
            await pw.signupPage.usernameInput.fill(username);
            await pw.signupPage.createInvitedUser(pw.newTestPassword());

            // * The new user lands in the team's Town Square
            const memberChannelsPage = new ChannelsPage(page);
            await expect(memberChannelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);
            await expect(memberChannelsPage.centerView.channelIntroHeading('Town Square')).toBeVisible();
        } finally {
            await restore();
        }
    },
);
