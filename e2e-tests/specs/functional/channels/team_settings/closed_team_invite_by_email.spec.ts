// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';

import {getVerifiedInviteLink, inviteUserByEmail} from './email_invite_helpers';

/**
 * @objective Verify a new user can be invited by email to a closed team, follow the emailed link, sign up
 * and land in the team's Town Square.
 */
test('MM-T385 Invite new user to closed team using email invite', {tag: '@team_settings'}, async ({pw, page}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Disable open server so the team is closed, and make sure email invitations are on
    const {restore} = await adminClient.patchConfig({
        LdapSettings: {Enable: false},
        ServiceSettings: {EnableOnboardingFlow: true, EnableEmailInvitations: true},
        TeamSettings: {EnableOpenServer: false},
    });

    try {
        const config = await adminClient.getConfig();
        const siteName = config.TeamSettings.SiteName;

        const randomId = pw.random.id();
        const username = `user${randomId}`;
        const email = `user${randomId}@sample.mattermost.com`;

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Team Settings > Access and tick 'Allow only users with a specific email domain'
        const teamSettings = await channelsPage.openTeamSettings();
        const accessSettings = await teamSettings.openAccessTab();
        await expect(accessSettings.allowedDomainsCheckbox).not.toBeChecked();
        await accessSettings.enableAllowedDomains();

        // * The allowed domains checkbox is checked
        await expect(accessSettings.allowedDomainsCheckbox).toBeChecked();

        // # Close the modal (ticking the checkbox alone does not create a pending change)
        await teamSettings.close();
        await expect(teamSettings.container).not.toBeVisible();

        // # Invite a new user by email
        const invitationStarted = new Date(Date.now() - 5_000);
        await inviteUserByEmail(channelsPage, team, email);

        // # Log out of the admin account so the invitation is followed as a new visitor
        await channelsPage.logout();

        // # Read the invitation email and follow the join link as the invited user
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
});
