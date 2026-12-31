// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Team} from '@mattermost/types/teams';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

/**
 * Creates a team override scheme for the given team through the System Console and sets one permission of it.
 */
async function createTeamOverrideSchemeWithPermission(
    systemConsolePage: SystemConsolePage,
    name: string,
    team: Team,
    permissionId: string,
    permissionValue: boolean,
) {
    const schemes = systemConsolePage.permissionsSchemes;
    await schemes.goto();

    // # Click `New Team Override Scheme` and enter name and description
    await schemes.startTeamOverrideScheme(name, 'Description');

    // # Add the test team to the scheme
    await schemes.addTeam(team.display_name);

    // # Modify the permission of the scheme
    await schemes.setPermission(permissionId, permissionValue);

    // # Save the scheme
    await schemes.saveScheme();
    await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/user_management\/permissions$/);
}

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensurePhase2MigrationCompleted();

    const {adminUser, adminClient, team, user, userClient} = await pw.initSetup();

    const privateChannel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-permissions-test',
            displayName: 'Private Permissions Test',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, privateChannel.id);

    const otherUser = await adminClient.createUser(await pw.random.user(), '', '');
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Remove existing team override schemes
    const schemes = await adminClient.getSchemes('team');
    for (const scheme of schemes) {
        await adminClient.deleteScheme(scheme.id);
    }

    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);

    return {adminClient, systemConsolePage, team, user, userClient, otherUser, privateChannel};
}

/**
 * @objective Verify a member cannot invite people to the team when the team override scheme removes the permission.
 */
test('MM-T2871 Member cannot add members to the team', {tag: '@permissions'}, async ({pw}) => {
    const {systemConsolePage, team, user} = await setup(pw);

    // # Create a team override scheme without the invite permission for the team
    await createTeamOverrideSchemeWithPermission(
        systemConsolePage,
        `schemetest-${pw.random.id()}`,
        team,
        'all_users-teams_team_scope-send_invites-checkbox',
        false,
    );

    // # Log in as the member and open the team menu
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();

    // * `Invite people` is not present
    await expect(channelsPage.teamMenu.invitePeople).toHaveCount(0);

    // # Click `View members`
    await channelsPage.teamMenu.viewMembers.click();

    // * The team members modal opens without an `Invite People` button
    const teamMembersModal = channelsPage.teamMembersModal;
    await expect(teamMembersModal.container).toBeVisible();
    await expect(teamMembersModal.invitePeopleButton).toHaveCount(0);
});

/**
 * @objective Verify a member cannot add or remove members of a private channel when the team override scheme removes the permission.
 */
test('MM-T2876 Member cannot add or remove other members from private channel', {tag: '@permissions'}, async ({pw}) => {
    const {systemConsolePage, team, user, privateChannel} = await setup(pw);

    // # Create a team override scheme without the private channel member management permission
    await createTeamOverrideSchemeWithPermission(
        systemConsolePage,
        `schemetest-${pw.random.id()}`,
        team,
        'all_users-private_channel-manage_private_channel_members_and_read_groups-checkbox',
        false,
    );

    // # Log in as the member and open the private channel menu
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, privateChannel.name);
    await channelsPage.toBeVisible();
    const channelMenu = await channelsPage.openChannelMenu();

    // * The `Members` menu item is visible
    await expect(channelMenu.members).toBeVisible();

    // # Close the menu and open the members list
    await channelMenu.close();
    await channelsPage.centerView.header.membersButton.click();

    // * The members list has neither Add nor Manage buttons
    await expect(channelsPage.sidebarRight.membersHeading).toBeVisible();
    await expect(channelsPage.sidebarRight.manageMembersButton).toHaveCount(0);
    await expect(channelsPage.sidebarRight.addMembersButton).toHaveCount(0);
});

/**
 * @objective Verify a member cannot create a private channel when the team override scheme removes the permission.
 */
test('MM-T2878 Member cannot create a private channel', {tag: '@permissions'}, async ({pw}) => {
    const {systemConsolePage, team, user} = await setup(pw);

    // # Create a team override scheme without the create private channel permission
    await createTeamOverrideSchemeWithPermission(
        systemConsolePage,
        `schemetest-${pw.random.id()}`,
        team,
        'all_users-private_channel-create_private_channel-checkbox',
        false,
    );

    // # Log in as the member and open the create channel modal
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const newChannelModal = await channelsPage.openNewChannelModal();

    // * The private channel type is disabled
    await expect(newChannelModal.privateTypeButton).toHaveClass(/disabled/);
});

/**
 * @objective Verify a channel admin can add members to and remove members from a public channel they created.
 */
test(
    'MM-T2900 As a Channel Admin, the test user is now able to add or remove other users from public channel',
    {tag: '@permissions'},
    async ({pw}) => {
        const {team, user, userClient, otherUser} = await setup(pw);
        const {channelsPage} = await pw.testBrowser.login(user);

        // # Create a public channel as the user, making them its channel admin
        const channel = await userClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'public-permissions-test',
                displayName: 'Public Permissions Test',
                type: 'O',
                unique: true,
            }),
        );
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the members list and add the other user
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        await channelsPage.sidebarRight.addMembersButton.click();
        const addModal = channelsPage.getAddPeopleToChannelModal();
        await addModal.search(otherUser.username);
        await addModal.firstResult.click();
        await addModal.addButton.click();
        await expect(addModal.container).not.toBeVisible();

        // # Open the members list in manage mode
        await expect(channelsPage.sidebarRight.memberLine(otherUser.id)).toBeVisible();
        await channelsPage.sidebarRight.manageMembersButton.click();

        // # Open the role chooser of the added user
        const memberLine = channelsPage.sidebarRight.memberLine(otherUser.id);
        const roleChooser = channelsPage.sidebarRight.memberRoleChooser(otherUser.id);
        await expect(roleChooser).toContainText('Member');
        await roleChooser.click();

        // * The user can be removed from the channel
        const removeItem = channelsPage.sidebarRight.removeFromChannelItem;
        await expect(removeItem).toBeVisible();
        await removeItem.click();
        await expect(memberLine).toHaveCount(0);
    },
);

/**
 * @objective Verify a team admin can edit name, URL, purpose and header of a public channel in a team they created.
 */
test(
    'MM-T2908 As a Team Admin, the test user is able to update the public channel Name, Header and Purpose',
    {tag: '@permissions'},
    async ({pw}) => {
        const {user, userClient} = await setup(pw);
        const {channelsPage} = await pw.testBrowser.login(user);

        // # Create a new team as the user, making them its team admin
        const newTeam = await userClient.createTeam(
            await pw.random.team('test-team-permissions', 'Test Team Permissions'),
        );

        // # Open channel settings of the `Off-Topic` channel in the new team
        await channelsPage.goto(newTeam.name, 'off-topic');
        await channelsPage.toBeVisible();
        const modal = await channelsPage.openChannelSettings();

        // * The user can edit the name, URL, purpose and header
        await expect(modal.infoSettings.nameInput).toBeEnabled();
        await expect(modal.infoSettings.urlEditButton).toBeEnabled();
        await expect(modal.infoSettings.purposeInput).toBeEnabled();
        await expect(modal.infoSettings.headerInput).toBeEnabled();

        // # Close the modal
        await modal.close();

        // * The modal is closed
        await expect(modal.container).not.toBeVisible();
    },
);
