// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, SystemConsolePage, test} from '@mattermost/playwright-lib';

import {
    closeInvitationResult,
    createGuestUser,
    inviteGuest,
    setupInviteTest,
    useGuestConfig,
    verifyInvitationResult,
} from './guest_helpers';

const setGuestConfig = useGuestConfig();

const alreadyMemberReason =
    'This person is already a member of the workspace. Invite them as a member instead of a guest.';

/**
 * @objective Verify an existing team member cannot be invited as a guest.
 */
test('MM-T1336 Invite Guests - Existing Team Member', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
    const newUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, newUser.id);

    // # Search and add an existing member of the team by username
    const modal = await inviteGuest(channelsPage, newUser.username, 1, newUser.username);

    // * The invitation is not sent, asking to invite them as a member instead
    await verifyInvitationResult(modal, {
        user: newUser.username,
        team,
        kind: 'not-sent',
        reason: alreadyMemberReason,
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify an existing guest of the team can be added to a channel they are not in, but not twice.
 */
test('MM-T1337 Invite Guests - Existing Team Guest', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
    const guest = await createGuestUser(pw, adminClient);
    await adminClient.addToTeam(team.id, guest.id);

    // # Search an existing guest of the team (not in the channel) by first name, and invite to Off-Topic
    let modal = await inviteGuest(channelsPage, guest.first_name, 1, guest.username, 'Off-Topic');

    // * The guest is added to the channel
    await verifyInvitationResult(modal, {
        user: guest.username,
        team,
        kind: 'sent',
        reason: 'This guest has been added to the team and channel.',
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);

    // # Search the same guest by last name and invite to Off-Topic again
    modal = await inviteGuest(channelsPage, guest.last_name, 1, guest.username, 'Off-Topic');

    // * The invitation is not sent since the guest is already in the channel
    await verifyInvitationResult(modal, {
        user: guest.username,
        team,
        kind: 'not-sent',
        reason: 'This person is already a member of all the channels.',
        inviteType: 'Guests',
        guestBadge: true,
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify an existing member who is not on the team cannot be invited as a guest.
 */
test('MM-T1338 Invite Guests - Existing Member not on the team', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
    const regularUser = await pw.createNewUserProfile(adminClient);

    // # Search and add an existing member who is not on the team by email
    const modal = await inviteGuest(channelsPage, regularUser.email, 1, regularUser.username);

    // * The invitation is not sent, asking to invite them as a member instead
    await verifyInvitationResult(modal, {
        user: regularUser.username,
        team,
        kind: 'not-sent',
        reason: alreadyMemberReason,
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify an existing guest who is not on the team can be invited to the team and channel.
 */
test('MM-T1339 Invite Guests - Existing Guest not on the team', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
    const guest = await createGuestUser(pw, adminClient);

    // # Search and add an existing guest who is not on the team by email
    const modal = await inviteGuest(channelsPage, guest.email, 1, guest.username);

    // * The guest is added to the team and channel
    await verifyInvitationResult(modal, {
        user: guest.username,
        team,
        kind: 'sent',
        reason: 'This guest has been added to the team and channel.',
        inviteType: 'Guests',
        guestBadge: true,
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify a new user who is not in the system can be invited as a guest by email.
 */
test('MM-T1340 Invite Guests - New User not in the system', {tag: '@guest_account'}, async ({pw}) => {
    const {team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Search and add a new guest by email
    const email = `temp-${pw.random.id()}@mattermost.com`;
    const modal = await inviteGuest(channelsPage, email, 1, email);

    // * The invitation email is sent
    await verifyInvitationResult(modal, {
        user: email,
        team,
        kind: 'sent',
        reason: 'An invitation email has been sent.',
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);
});

/**
 * @objective Verify guests cannot be invited, nor have their email changed, to an email outside the whitelisted guest domains.
 */
test('MM-T1394 Change Email not whitelisted for Guest user', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage, page} = await setupInviteTest(pw, setGuestConfig);

    // # Configure a whitelisted domain and reload the team
    await setGuestConfig(adminClient, {enable: true, emailInvitations: true, domains: 'example.com'});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Invite a guest by an email outside the whitelisted domain
    const email = `temp-${pw.random.id()}@mattermost.com`;
    const modal = await inviteGuest(channelsPage, email, 1, email);

    // * The invitation is not sent because of the domain
    await verifyInvitationResult(modal, {
        user: email,
        team,
        kind: 'not-sent',
        reason: `The following email addresses do not belong to an accepted domain: ${email}. Please contact your System Administrator for details.`,
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);

    // # In the System Console, try to update the email of a guest to the same email
    const guest = await createGuestUser(pw, adminClient);
    const systemConsolePage = new SystemConsolePage(page);
    await systemConsolePage.gotoUsers();
    await systemConsolePage.users.toBeVisible();
    const actions = await systemConsolePage.users.openUserActions(guest.username);
    await actions.clickUpdateEmail();
    const updateEmailModal = systemConsolePage.users.updateEmailModal;
    await updateEmailModal.fillEmail(email);
    await updateEmailModal.updateButton.click();

    // * The email is rejected for guest accounts
    await expect(updateEmailModal.container).toContainText(
        'The email you provided does not belong to an accepted domain for guest accounts. Please contact your administrator or sign up with a different email.',
    );

    // # Close the modal
    await updateEmailModal.closeButton.click();
    await expect(updateEmailModal.container).not.toBeVisible();
});
