// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {inviteGuest, openInviteModal, setupInviteTest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * @objective Verify a guest can be invited to a public and a private channel at the same time.
 */
test('MM-T1335 Invite Guests - Add Public and Private channels', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Create a private channel in the team
    const privateChannel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'private', displayName: 'Private', type: 'P', unique: true}),
    );

    // # Invite a new guest by email, adding both a public and a private channel
    const email = `temp-${pw.random.id()}@mattermost.com`;
    const modal = await inviteGuest(channelsPage, email, 1, email, ['Town Square', privateChannel.display_name], false);

    // * Both channels are added to the list of channels the guest will be added to
    await expect(modal.channelChips).toHaveCount(2);

    // * The public channel is added with the public channel icon
    await expect(modal.channelChip('Town Square')).toBeVisible();
    await expect(modal.publicChannelIcon).toBeVisible();

    // * The private channel is added with the private channel icon
    await expect(modal.channelChip(privateChannel.display_name)).toBeVisible();
    await expect(modal.privateChannelIcon).toBeVisible();
});

/**
 * @objective Verify the UI elements of the guest invitation flow.
 */
test('MM-T4451 Verify UI Elements of Guest User Invitation Flow', {tag: '@guest_account'}, async ({pw}) => {
    const {team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Open the invite modal and choose to invite a guest
    const modal = await openInviteModal(channelsPage);

    // * The "Add to channels" section is shown and the header changed
    await expect(modal.addToChannelsLabel).toBeVisible();
    await expect(modal.heading).toHaveText(`Invite guests to ${team.display_name}`);

    // * The Invite button is disabled by default
    await expect(modal.inviteButton).toBeVisible();
    await expect(modal.inviteButton).toBeDisabled();

    // * The people input has the expected placeholder
    await expect(modal.usersPlaceholder).toBeVisible();

    // # Type the email of a new user
    const email = `temp-${pw.random.id()}@mattermost.com`;
    await modal.addInvitee(email, 1, `Invite ${email} as a guest`);

    // * The channels input has the expected placeholder
    await expect(modal.channelsPlaceholder).toBeVisible();

    // # Type the channel name
    await modal.addChannel('Town Square', 'town sq');

    // * The custom message is not shown before clicking the link
    await expect(modal.customMessageTextarea).toHaveCount(0);

    // # Click the "Set a custom message" link
    await modal.setCustomMessageLink.click();

    // * The custom message input is shown instead of the link
    await expect(modal.customMessageLinks).toHaveCount(0);
    await expect(modal.customMessageLabel).toBeVisible();
    await expect(modal.customMessageTextarea).toBeVisible();
});

/**
 * @objective Verify the invitation modal adapts when guest accounts or email invitations are disabled.
 */
test('MM-T1386 Verify when different feature settings are disabled', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Disable guest accounts and enable email invitations, then reload
    await setGuestConfig(adminClient, {enable: false, emailInvitations: true});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the invite modal
    let modal = await openInviteModal(channelsPage, {guest: false});

    // * The members invitation modal is displayed
    await expect(modal.heading).toHaveText(`Invite people to ${team.display_name}`);

    // * The copy link button is displayed
    await expect(modal.copyInviteLink).toBeVisible();
    await expect(modal.copyInviteLink).toContainText('Copy invite link');

    // # Close the modal
    await modal.close();
    await expect(modal.container).not.toBeVisible();

    // # Enable guest accounts and disable email invitations, then reload
    await setGuestConfig(adminClient, {enable: true, emailInvitations: false});
    await channelsPage.reload();
    await channelsPage.toBeVisible();

    // # Type an email in the guest invite input
    const email = `temp-${pw.random.id()}@mattermost.com`;
    modal = await openInviteModal(channelsPage);
    await modal.typeInvitee(email);

    // * No email invitation is offered, only a "no one found" message
    await expect(modal.options).toHaveCount(0);
    await expect(modal.container).toContainText(`No one found matching ${email}`);

    // * The Invite button is disabled
    await expect(modal.inviteButton).toBeDisabled();
});

/**
 * @objective Verify a guest can be invited by an email containing upper case letters.
 */
test('MM-T4449 Invite Guest via Email containing upper case letters', {tag: '@guest_account'}, async ({pw}) => {
    const {team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Invite a guest with an email containing upper case letters
    const email = `tEMp-${pw.random.id()}@mattermost.com`;
    const modal = await inviteGuest(channelsPage, email, 1, email);

    // * The invitation was sent to the lower-cased email
    await modal.verifyResult({
        user: email.toLowerCase(),
        team,
        kind: 'sent',
        reason: 'An invitation email has been sent.',
        inviteType: 'Guests',
    });
    await modal.closeResult();
});

/**
 * @objective Verify a guest cannot be invited as a member from the Add New Members dialog.
 */
test('MM-T1414 Add Guest from Add New Members dialog', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Create a user in the team and demote it to a guest
    const newUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, newUser.id);
    await adminClient.demoteUserToGuest(newUser.id);

    // # Open the invite modal and invite as a member
    const modal = await openInviteModal(channelsPage, {guest: false});
    await modal.selectMembersInvite();

    // # Search and add the guest user, then invite
    await modal.addInvitee(newUser.username, 1, newUser.username);
    await modal.invite();

    // * The invitation is not sent, asking to contact the admin to make the guest a full member
    await modal.verifyResult({
        user: newUser.username,
        team,
        kind: 'not-sent',
        reason: 'Contact your admin to make this guest a full member.',
        guestBadge: true,
    });
});

/**
 * @objective Verify the Invite More button is available after both successful and failed invites.
 */
test(
    'MM-T1415 Check invite more button available on both successful and failed invites',
    {tag: '@guest_account'},
    async ({pw}) => {
        const {adminClient, team, channelsPage} = await setupInviteTest(pw, setGuestConfig);
        const newUser = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(team.id, newUser.id);

        // # Invite an existing member of the team as a guest
        const modal = await inviteGuest(channelsPage, newUser.username, 1, newUser.username);

        // * The failure message is shown
        await expect(
            modal.getText(
                'This person is already a member of the workspace. Invite them as a member instead of a guest.',
            ),
        ).toBeVisible();

        // # Click Invite More
        await modal.inviteMoreButton.click();

        // * The channel is preselected
        await expect(modal.channelChip('Town Square')).toBeVisible();
        await expect(modal.publicChannelIcon).toBeVisible();

        // * The email field is empty
        await expect(modal.userChips).toHaveCount(0);

        // # Invite a new guest by email
        const email = `temp-${pw.random.id()}@mattermost.com`;
        await modal.addInvitee(email, 1, email);
        await modal.invite();

        // * The Invite More button is present
        await expect(modal.inviteMoreButton).toBeVisible();
    },
);

/**
 * @objective Verify the copy invite link button is hidden when inviting guests.
 */
test('hides the copy link button when inviting guests', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Open the invite modal and select Guest
    const modal = await openInviteModal(channelsPage);

    // * The "Copy invite link" button is not present
    await expect(channelsPage.invitationModal.container).toBeVisible();
    await expect(modal.usersInput).toBeVisible();
    await expect(modal.copyInviteLink).toHaveCount(0);
});
