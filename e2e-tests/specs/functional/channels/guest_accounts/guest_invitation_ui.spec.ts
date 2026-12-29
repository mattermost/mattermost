// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    addInvitee,
    closeInvitationResult,
    inviteGuest,
    invitationModal,
    openInviteModal,
    channelsInput,
    setupInviteTest,
    useGuestConfig,
    usersInput,
    verifyInvitationResult,
} from './guest_helpers';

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
    const chips = modal.locator('.channels-input__multi-value');
    await expect(chips).toHaveCount(2);

    // * The public channel is added with the public channel icon
    await expect(chips.filter({hasText: 'Town Square'})).toBeVisible();
    await expect(modal.locator('.public-channel-icon')).toBeVisible();

    // * The private channel is added with the private channel icon
    await expect(chips.filter({hasText: privateChannel.display_name})).toBeVisible();
    await expect(modal.locator('.private-channel-icon')).toBeVisible();
});

/**
 * @objective Verify the UI elements of the guest invitation flow.
 */
test('MM-T4451 Verify UI Elements of Guest User Invitation Flow', {tag: '@guest_account'}, async ({pw}) => {
    const {team, channelsPage} = await setupInviteTest(pw, setGuestConfig);

    // # Open the invite modal and choose to invite a guest
    const modal = await openInviteModal(channelsPage);

    // * The "Add to channels" section is shown and the header changed
    await expect(modal.getByText('Add to channels')).toBeVisible();
    await expect(modal.getByRole('heading', {level: 1})).toHaveText(`Invite guests to ${team.display_name}`);

    // * The Invite button is disabled by default
    const inviteButton = modal.getByTestId('inviteButton');
    await expect(inviteButton).toBeVisible();
    await expect(inviteButton).toBeDisabled();

    // * The people input has the expected placeholder
    await expect(modal.getByText('Enter a name or email address')).toBeVisible();

    // # Type the email of a new user
    const email = `temp-${pw.random.id()}@mattermost.com`;
    await addInvitee(modal, email, 1, `Invite ${email} as a guest`);

    // * The channels input has the expected placeholder
    await expect(modal.getByText('e.g. Town Square')).toBeVisible();

    // # Type the channel name
    const channels = channelsInput(modal);
    await channels.click();
    await channels.pressSequentially('town sq');
    const options = modal.getByRole('listbox').getByRole('option');
    await expect(options).toHaveCount(1);
    await expect(options.first()).toContainText('Town Square');
    await options.first().click();

    // * The custom message is not shown before clicking the link
    const customMessage = modal.getByTestId('customMessage');
    await expect(customMessage.locator('textarea')).toHaveCount(0);

    // # Click the "Set a custom message" link
    await customMessage.getByRole('link', {name: 'Set a custom message'}).click();

    // * The custom message input is shown instead of the link
    await expect(customMessage.getByRole('link')).toHaveCount(0);
    await expect(customMessage.getByText('Custom message')).toBeVisible();
    await expect(customMessage.locator('textarea')).toBeVisible();
});

/**
 * @objective Verify the invitation modal adapts when guest accounts or email invitations are disabled.
 */
test('MM-T1386 Verify when different feature settings are disabled', {tag: '@guest_account'}, async ({pw}) => {
    const {adminClient, team, channelsPage, page} = await setupInviteTest(pw, setGuestConfig);

    // # Disable guest accounts and enable email invitations, then reload
    await setGuestConfig(adminClient, {enable: false, emailInvitations: true});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the invite modal
    let modal = await openInviteModal(channelsPage, {guest: false});

    // * The members invitation modal is displayed
    await expect(modal.getByRole('heading', {level: 1})).toHaveText(`Invite people to ${team.display_name}`);

    // * The copy link button is displayed
    await expect(modal.getByTestId('InviteView__copyInviteLink')).toBeVisible();
    await expect(modal.getByTestId('InviteView__copyInviteLink')).toContainText('Copy invite link');

    // # Close the modal
    await modal.getByRole('button', {name: 'Close'}).click();
    await expect(modal).not.toBeVisible();

    // # Enable guest accounts and disable email invitations, then reload
    await setGuestConfig(adminClient, {enable: true, emailInvitations: false});
    await page.reload();
    await channelsPage.toBeVisible();

    // # Type an email in the guest invite input
    const email = `temp-${pw.random.id()}@mattermost.com`;
    modal = await openInviteModal(channelsPage);
    await usersInput(modal).click();
    await usersInput(modal).pressSequentially(email, {delay: 20});

    // * No email invitation is offered, only a "no one found" message
    await expect(modal.getByRole('option')).toHaveCount(0);
    await expect(modal).toContainText(`No one found matching ${email}`);

    // * The Invite button is disabled
    await expect(modal.getByTestId('inviteButton')).toBeDisabled();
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
    await verifyInvitationResult(modal, {
        user: email.toLowerCase(),
        team,
        kind: 'sent',
        reason: 'An invitation email has been sent.',
        inviteType: 'Guests',
    });
    await closeInvitationResult(modal);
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
    await modal.getByTestId('inviteMembersLink').click();

    // # Search and add the guest user, then invite
    await addInvitee(modal, newUser.username, 1, newUser.username);
    await modal.getByTestId('inviteButton').click();

    // * The invitation is not sent, asking to contact the admin to make the guest a full member
    await verifyInvitationResult(modal, {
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
            modal.getByText(
                'This person is already a member of the workspace. Invite them as a member instead of a guest.',
            ),
        ).toBeVisible();

        // # Click Invite More
        await modal.getByTestId('invite-more').click();

        // * The channel is preselected
        const chips = modal.locator('.channels-input__multi-value');
        await expect(chips.filter({hasText: 'Town Square'})).toBeVisible();
        await expect(modal.locator('.public-channel-icon')).toBeVisible();

        // * The email field is empty
        await expect(modal.locator('.users-emails-input__multi-value')).toHaveCount(0);

        // # Invite a new guest by email
        const email = `temp-${pw.random.id()}@mattermost.com`;
        await addInvitee(modal, email, 1, email);
        await modal.getByTestId('inviteButton').click();

        // * The Invite More button is present
        await expect(modal.getByTestId('invite-more')).toBeVisible();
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
    await expect(invitationModal(channelsPage.page)).toBeVisible();
    await expect(usersInput(modal)).toBeVisible();
    await expect(modal.getByTestId('InviteView__copyInviteLink')).toHaveCount(0);
});
