// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {expect, LoginPage, SignupPage, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    addInvitee,
    closeInvitationResult,
    newLoggedOutPage,
    openInviteModal,
    setupInviteTest,
    useGuestConfig,
    usersInput,
    verifyInvitationResult,
} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * Opens the invite modal (as members), picks the first suggestion for the typed text and optionally clicks Invite.
 */
async function inviteMember(channelsPage: ChannelsPage, typeText: string, verifyText: string, clickInvite = true) {
    const modal = await openInviteModal(channelsPage, {guest: false});
    await addInvitee(modal, typeText, 1, verifyText);

    if (clickInvite) {
        await modal.getByTestId('inviteButton').click();
    }

    return modal;
}

/**
 * Creates a new team and a new user in it, then logs in as that user on the team.
 */
async function loginAsNewUser(pw: PlaywrightExtended, adminClient: Client4, team?: Team) {
    const newTeam = team ?? (await adminClient.createTeam(await pw.random.team('team', 'Team')));
    const user = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(newTeam.id, user.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(newTeam.name, 'town-square');
    await channelsPage.toBeVisible();

    return {team: newTeam, channelsPage, page};
}

/**
 * @objective Verify the UI elements of the member invitation flow, including copying the team invite link.
 */
test(
    'MM-T1323 Verify UI Elements of Members Invitation Flow - Accessing Invite People',
    {tag: '@guest_account'},
    async ({pw}) => {
        const {team, channelsPage, context, page} = await setupInviteTest(pw, setGuestConfig);
        await context.grantPermissions(['clipboard-read', 'clipboard-write']);
        const email = `temp-${pw.random.id()}@mattermost.com`;

        // # Open the invite modal
        const modal = await openInviteModal(channelsPage, {guest: false});

        // * The header is the members one
        await expect(modal.getByRole('heading', {level: 1})).toHaveText(`Invite people to ${team.display_name}`);

        // # Click the copy invite link button
        const copyLink = modal.getByTestId('InviteView__copyInviteLink');
        await expect(copyLink).toContainText('Copy invite link');
        await copyLink.click();

        // * The team invite link is copied
        const clipboard = await page.evaluate(() => navigator.clipboard.readText());
        expect(clipboard.endsWith(`/signup_user_complete/?id=${team.invite_id}`)).toBe(true);

        // * The Invite button is disabled and the input has the expected placeholder
        await expect(modal.getByTestId('inviteButton')).toBeDisabled();
        await expect(modal.getByText('Enter a name or email address')).toBeVisible();

        // # Type the email of a new user
        await addInvitee(modal, email, 1, `Invite ${email} as a team member`);

        // # Click the close icon
        await modal.getByRole('button', {name: 'Close'}).click();

        // * The modal is closed
        await expect(modal).toHaveCount(0);
    },
);

/**
 * @objective Verify a new user can sign up through the team invite link and lands in the team with the default channels.
 */
test('MM-T1324 Invite Members - Team Link - New User', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team} = await setupInviteTest(pw, setGuestConfig);

    // # Visit the team invite link as a logged out user
    const page = await newLoggedOutPage(pw);
    await page.goto(`/signup_user_complete/?id=${team.invite_id}`);

    // * The sign up options are shown
    const signupPage = new SignupPage(page);
    await expect(signupPage.emailAddressLabel).toBeVisible();
    await expect(signupPage.choosePasswordPlaceholder).toBeVisible();
    if ((await adminClient.getConfig()).LdapSettings.Enable) {
        await expect(page.getByText('AD/LDAP Credentials')).toBeVisible();
    }

    // # Sign up via email
    const username = `temp-${pw.random.id()}`;
    await signupPage.emailInput.fill(`${username}@mattermost.com`);
    await signupPage.usernameInput.fill(username);
    await signupPage.passwordInput.fill(pw.newTestPassword());
    await signupPage.termsAndPrivacyCheckBox.check();
    await signupPage.createAccountButton.click();

    // * The user is added to the invited team
    await expect(page.locator('#sidebarTeamMenuButton')).toContainText(team.display_name);

    // * The user has access to the default channels
    await expect(page.locator('#sidebarItem_off-topic')).toBeVisible();
    await expect(page.locator('#sidebarItem_town-square')).toBeVisible();
});

/**
 * @objective Verify an existing user logging in through a team invite link is added to that team.
 */
test('MM-T1325 Invite Members - Team Link - Existing User', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team} = await setupInviteTest(pw, setGuestConfig);
    const existingUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, existingUser.id);

    // # The sysadmin creates another team
    const otherTeam = await adminClient.createTeam(await pw.random.team('team', 'Team'));

    // # Visit the invite link of the other team as a logged out user and choose to log in
    const page = await newLoggedOutPage(pw);
    await page.goto(`/signup_user_complete/?id=${otherTeam.invite_id}`);
    await new SignupPage(page).loginLink.click();

    // # Log in as the existing user
    await new LoginPage(page).submitCredentials(existingUser.username, existingUser.password);

    // * The user is added to the invited team and has access to its default channels
    await expect(page).toHaveURL(new RegExp(`/${otherTeam.name}/`));
    await expect(page.locator('#sidebarItem_off-topic')).toBeVisible();
    await expect(page.locator('#sidebarItem_town-square')).toBeVisible();

    // * The user still belongs to the original team
    await expect(page.locator(`#${team.name}TeamButton`)).toBeVisible();
});

/**
 * @objective Verify an existing team member cannot be invited again.
 */
test('MM-T1326 Verify Invite Members - Existing Team Member', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, adminUser} = await setupInviteTest(pw, setGuestConfig);
    const {team, channelsPage} = await loginAsNewUser(pw, adminClient);

    // # Search and add the sysadmin, who is already a member of the team
    const modal = await inviteMember(channelsPage, adminUser.username, adminUser.username);

    // * The invitation is not sent
    await verifyInvitationResult(modal, {
        user: adminUser.username,
        team,
        kind: 'not-sent',
        reason: 'This person is already a team member.',
        inviteType: 'Members',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify an existing member who is not on the team can be added to it.
 */
test('MM-T1328 Invite Members - Existing Member not on the team', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient} = await setupInviteTest(pw, setGuestConfig);
    const outsider = await pw.createNewUserProfile(adminClient);
    const {team, channelsPage} = await loginAsNewUser(pw, adminClient);

    // # Search and add an existing member by email who is not on the team
    const modal = await inviteMember(channelsPage, outsider.email, outsider.username);

    // * The member is added to the team
    await verifyInvitationResult(modal, {
        user: outsider.username,
        team,
        kind: 'sent',
        reason: 'This member has been added to the team.',
        inviteType: 'Members',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify a new email address can be invited as a team member.
 */
test(
    'MM-T1329 Invite Members - Invite People - Existing Guest not on the team',
    {tag: '@guest_account'},
    async ({pw}) => {
        const {adminClient} = await setupInviteTest(pw, setGuestConfig);
        const {team, channelsPage} = await loginAsNewUser(pw, adminClient);

        // # Search and add a new member by email
        const email = `temp-${pw.random.id()}@mattermost.com`;
        const modal = await inviteMember(channelsPage, email, email);

        // * The invitation email is sent
        await verifyInvitationResult(modal, {
            user: email,
            team,
            kind: 'sent',
            reason: 'An invitation email has been sent.',
            inviteType: 'Members',
        });
        await closeInvitationResult(modal);
    },
);

/**
 * @objective Verify a team member can be invited via an email containing upper case letters.
 */
test('MM-T4450 Invite Member via Email containing upper case letters', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team} = await setupInviteTest(pw, setGuestConfig);
    const {channelsPage} = await loginAsNewUser(pw, adminClient, team);

    // # Invite an email containing upper case letters
    const email = `tEMp-${pw.random.id()}@mattermost.com`;
    const modal = await inviteMember(channelsPage, email, email);

    // * The invitation email is sent
    await verifyInvitationResult(modal, {
        user: email,
        team,
        kind: 'sent',
        reason: 'An invitation email has been sent.',
        inviteType: 'Members',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify an invalid entry is reported as not sent while a valid member is added in the same invitation.
 */
test('MM-T1330 Invite Members - New User not in the system', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient} = await setupInviteTest(pw, setGuestConfig);
    const testUser = await pw.createNewUserProfile(adminClient);
    const {team, channelsPage} = await loginAsNewUser(pw, adminClient);

    // # Add an existing member by email
    const modal = await inviteMember(channelsPage, testUser.email, testUser.username, false);

    // # Add a random username without a proper email address format
    const username = `temp-${pw.random.id()}`;
    const input = usersInput(modal);
    await input.pressSequentially(username);
    await input.press('Tab');

    // # Click Invite
    await modal.getByTestId('inviteButton').click();

    // * The invalid entry is not sent
    await verifyInvitationResult(modal, {
        user: username,
        team,
        kind: 'not-sent',
        reason: 'Does not match a valid user or email.',
        inviteType: 'Members',
        exclusive: false,
    });

    // * The valid member is added to the team
    await verifyInvitationResult(modal, {
        user: testUser.username,
        team,
        kind: 'sent',
        reason: 'This member has been added to the team.',
        inviteType: 'Members',
        exclusive: false,
    });
    await closeInvitationResult(modal);
});
