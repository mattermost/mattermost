// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsPage, expect, getRecentEmail, SignupPage, test} from '@mattermost/playwright-lib';

import {
    closeInvitationResult,
    inviteGuest,
    newLoggedOutPage,
    setupInviteTest,
    useGuestConfig,
    verifyGuestInvitationEmail,
    verifyInvitationResult,
} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * @objective Verify a new guest invited by email can join the team through the link in the invitation email.
 *
 * @precondition
 * A licensed server with an SMTP server (Inbucket) to read the invitation email from.
 */
test('MM-T1340 Invite Guests - New User not in the system - join via email', {tag: '@guest_account'}, async ({pw}) => {
    const {adminUser, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
    const username = `g${pw.random.id()}`; // username has to start with a letter
    const email = `${username}@sample.mattermost.com`;

    // # Search and add a new guest by email, who is not part of the team
    const modal = await inviteGuest(channelsPage, email, 1, email);

    // * The invitation was sent
    await verifyInvitationResult(modal, {
        user: email,
        team,
        kind: 'sent',
        reason: 'An invitation email has been sent.',
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);

    // # Open the invitation email and extract the join link
    const invitation = await getRecentEmail(email);

    // * The email is about joining the team as a guest
    const invitationLink = verifyGuestInvitationEmail(invitation, {inviter: adminUser.username, team});

    // # Open the join link as a logged out user
    const page = await newLoggedOutPage(pw);
    await page.goto(invitationLink);

    // # Create the guest account with a username and password (the email is pre-filled from the invite)
    const signupPage = new SignupPage(page);
    await signupPage.usernameInput.fill(username);
    await signupPage.passwordInput.fill(pw.newTestPassword());
    await signupPage.termsAndPrivacyCheckBox.check();
    await signupPage.createAccountButton.click();

    // * The guest is taken into the app
    await expect(page.locator('#SidebarContainer')).toBeVisible();

    // * A system message indicates the guest joined
    await new ChannelsPage(page).centerView.waitUntilLastPostContains(username);
});
