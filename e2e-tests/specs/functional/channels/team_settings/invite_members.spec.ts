// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {openInvitePeopleModal} from './email_invite_helpers';

async function verifyInviteMembersModal(channelsPage: ChannelsPage, team: Team) {
    const inviteModal = channelsPage.invitePeopleModal!;

    // * The header and the 'Copy invite link' button are shown
    await expect(
        inviteModal.container.getByRole('heading', {name: `Invite people to ${team.display_name}`}),
    ).toBeVisible();
    await expect(channelsPage.page.getByTestId('InviteView__copyInviteLink')).toHaveText('Copy invite link');
}

async function inviteUser(channelsPage: ChannelsPage, user: UserProfile) {
    const inviteModal = channelsPage.invitePeopleModal!;

    // # Type the email and select the matching member
    await inviteModal.inviteInput.click();
    await inviteModal.inviteInput.pressSequentially(user.email);
    const option = inviteModal.container.getByRole('option').first();
    await expect(option).toContainText(user.username);
    await option.click();

    // # Click Invite
    await inviteModal.submitInvites();
}

async function verifyMembersInvitedResult(
    channelsPage: ChannelsPage,
    team: Team,
    user: UserProfile,
    reason: string,
    isInvitationSent: boolean,
) {
    const membersInvitedModal = await channelsPage.getMembersInvitedModal(team.display_name);

    // * The result dialog is for this team
    await membersInvitedModal.toBeVisible();
    await expect(
        membersInvitedModal.container.getByRole('heading', {name: `Members invited to ${team.display_name}`}),
    ).toBeVisible();

    const shown = isInvitationSent ? membersInvitedModal.sentSection : membersInvitedModal.notSentSection;
    const hidden = isInvitationSent ? membersInvitedModal.notSentSection : membersInvitedModal.sentSection;

    // * Only the expected section is shown, with the user and the reason
    await expect(hidden).toHaveCount(0);
    await expect(shown).toBeVisible();
    await expect(shown).toContainText(isInvitationSent ? 'Successful Invites' : 'Invitations Not Sent');
    await expect(shown).toContainText(`@${user.username} - ${user.first_name} ${user.last_name} (${user.nickname})`);
    await expect(shown.getByTestId('invitation-result-reason')).toHaveText(reason);

    // * Both buttons are available, and 'Invite More People' returns to the invite form
    await expect(membersInvitedModal.doneButton).toBeVisible();
    await expect(membersInvitedModal.inviteMoreButton).toBeEnabled();
    await membersInvitedModal.clickInviteMore();
}

async function closeInviteModal(channelsPage: ChannelsPage) {
    const inviteModal = channelsPage.invitePeopleModal!;
    await inviteModal.close();
    await expect(inviteModal.container).not.toBeVisible();
}

test.describe('Invite members - user to be invited not added to existing team', () => {
    // By default, members don't have the "InviteGuest" permission, so they go directly to the "InviteMembers" modal
    /**
     * @objective Verify a regular member can invite an existing user who is not on the team.
     */
    test('Invite members to Team as Member - invitation sent', {tag: '@team_settings'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const userToBeInvited = await adminClient.createUser(await pw.random.user(), '', '');
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Invite people and invite the user
        await openInvitePeopleModal(channelsPage, team);
        await verifyInviteMembersModal(channelsPage, team);
        await inviteUser(channelsPage, userToBeInvited);

        // * The invitation was created successfully and the dialog returns to the invite form
        await verifyMembersInvitedResult(
            channelsPage,
            team,
            userToBeInvited,
            'This member has been added to the team.',
            true,
        );
        await verifyInviteMembersModal(channelsPage, team);
        await closeInviteModal(channelsPage);
    });

    // By default, sysadmin can invite guests, so they go to the "InvitePeople" modal
    /**
     * @objective Verify a system admin can invite an existing user who is not on the team.
     */
    test('Invite members to Team as SysAdmin - invitation sent', {tag: '@team_settings'}, async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const userToBeInvited = await adminClient.createUser(await pw.random.user(), '', '');
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open Invite people and invite the user
        await openInvitePeopleModal(channelsPage, team);
        await verifyInviteMembersModal(channelsPage, team);
        await inviteUser(channelsPage, userToBeInvited);

        // * The invitation was created successfully
        await verifyMembersInvitedResult(
            channelsPage,
            team,
            userToBeInvited,
            'This member has been added to the team.',
            true,
        );
        await closeInviteModal(channelsPage);
    });
});

test.describe('Invite members - user to be invited already member of existing team', () => {
    /**
     * @objective Verify a regular member inviting someone who is already on the team gets a 'not sent' result.
     */
    test('Invite members to Team as Member - invitation not sent', {tag: '@team_settings'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const userToBeInvited = await adminClient.createUser(await pw.random.user(), '', '');
        await adminClient.addToTeam(team.id, userToBeInvited.id);
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Invite people and invite the existing member
        await openInvitePeopleModal(channelsPage, team);
        await verifyInviteMembersModal(channelsPage, team);
        await inviteUser(channelsPage, userToBeInvited);

        // * The invitation was not sent and the dialog returns to the invite form
        await verifyMembersInvitedResult(
            channelsPage,
            team,
            userToBeInvited,
            'This person is already a team member.',
            false,
        );
        await verifyInviteMembersModal(channelsPage, team);
        await closeInviteModal(channelsPage);
    });

    /**
     * @objective Verify a system admin inviting someone who is already on the team gets a 'not sent' result.
     */
    test('Invite members to Team as SysAdmin - invitation not sent', {tag: '@team_settings'}, async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const userToBeInvited = await adminClient.createUser(await pw.random.user(), '', '');
        await adminClient.addToTeam(team.id, userToBeInvited.id);
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open Invite people and invite the existing member
        await openInvitePeopleModal(channelsPage, team);
        await verifyInviteMembersModal(channelsPage, team);
        await inviteUser(channelsPage, userToBeInvited);

        // * The invitation was not sent
        await verifyMembersInvitedResult(
            channelsPage,
            team,
            userToBeInvited,
            'This person is already a team member.',
            false,
        );
        await closeInviteModal(channelsPage);
    });
});

test.describe('Invite members - default interface', () => {
    /**
     * @objective Verify the invite input is focused when the Invite people modal opens.
     */
    test('focuses user email input by default', {tag: '@team_settings'}, async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Invite people
        const inviteModal = await openInvitePeopleModal(channelsPage, team);

        // * The users/emails input is focused
        await expect(inviteModal.inviteInput).toBeFocused();
        await closeInviteModal(channelsPage);
    });
});
