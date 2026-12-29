// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify choosing 'No' in the leave team dialog keeps the user in the team.
 */
test('MM-T393 Cancel out of leaving team', {tag: '@team_settings'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The team name and URL are correct
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));

    // # Open the team menu and click 'Leave team'
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickLeaveTeam();

    // * The leave team modal opens
    await channelsPage.leaveTeamModal.toBeVisible();

    // # Click 'No'
    await channelsPage.leaveTeamModal.container.getByRole('button', {name: 'No'}).click();

    // * The modal closes and the user stays in the team
    await expect(channelsPage.leaveTeamModal.container).not.toBeVisible();
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
});

/**
 * @objective Verify a system admin can search for an existing user, add them to the team from the Invite people
 * modal, and that the correct system messages show for both the admin and the added user.
 */
test('MM-T2340 Team or System Admin searches and adds new team member', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: false}});

    // # Create a user that is not in the team
    const otherUserData = await pw.random.user();
    const otherUser = await adminClient.createUser(otherUserData, '', '');
    otherUser.password = otherUserData.password;
    await pw.setDefaultOnboardingPreferences(adminClient, otherUser.id);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the team menu and click 'Invite people'
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await expect(channelsPage.teamMenu.invitePeople).toContainText('Add or invite people to the team');
    await channelsPage.teamMenu.clickInvitePeople();

    // * The invitation modal opens
    const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
    await inviteModal.toBeVisible();

    // # Type the first name of the user
    await inviteModal.inviteInput.click();
    await inviteModal.inviteInput.pressSequentially(otherUser.first_name);

    // * Only the user is listed, with username and full name
    const options = inviteModal.container.getByRole('option');
    await expect(options).toHaveCount(1);
    await expect(options.first()).toContainText(`@${otherUser.username}`);
    await expect(options.first()).toContainText(`${otherUser.first_name} ${otherUser.last_name}`);

    // # Select the user, invite and close the result dialog
    await options.first().click();
    await inviteModal.submitInvites();
    const membersInvitedModal = await channelsPage.getMembersInvitedModal(team.display_name);
    await membersInvitedModal.toBeVisible();
    await membersInvitedModal.close();

    // * As the admin, the system message in Town Square lists the added members
    let lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('System');
    await expect(lastPost.container).toContainText(`You and @${user.username} joined the team.`);
    await expect(lastPost.container).toContainText(`@${otherUser.username} added to the team by you.`);

    // * And in Off-Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');
    lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(`You and @${user.username} joined the channel.`);
    await expect(lastPost.container).toContainText(`@${otherUser.username} added to the channel by you.`);

    // # Log in as the added user
    const {channelsPage: otherChannelsPage} = await pw.testBrowser.login(otherUser);
    await otherChannelsPage.goto(team.name, 'town-square');
    await otherChannelsPage.toBeVisible();
    await expect(otherChannelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    // * As the added user, the Town Square system message is correct
    lastPost = await otherChannelsPage.getLastPost();
    await expect(lastPost.container).toContainText('System');
    await expect(lastPost.container).toContainText(`@${adminUser.username} and @${user.username} joined the team.`);
    await expect(lastPost.container).toContainText(`You were added to the team by @${adminUser.username}.`);

    // * And the Off-Topic system message is correct
    await otherChannelsPage.sidebarLeft.goToItem('off-topic');
    lastPost = await otherChannelsPage.getLastPost();
    await expect(lastPost.container).toContainText(`@${adminUser.username} and @${user.username} joined the channel.`);
    await expect(lastPost.container).toContainText(`You were added to the channel by @${adminUser.username}.`);
});

/**
 * @objective Verify a user can leave every team, ends on the team selection page, and can then log out.
 */
test('MM-T394 Leave team by clicking Yes, leave all teams', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: false}});

    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);

        // # Leave all teams
        const teams = await userClient.getMyTeams();
        expect(teams.map((t) => t.id)).toContain(team.id);
        for (const myTeam of teams) {
            await channelsPage.goto(myTeam.name, 'town-square');
            await channelsPage.toBeVisible();
            await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(myTeam.display_name);
            await channelsPage.sidebarLeft.teamMenuButton.click();
            await channelsPage.teamMenu.clickLeaveTeam();
            await channelsPage.leaveTeamModal.confirm();
        }

        // * The user is redirected to team selection
        await expect(page).toHaveURL(/\/select_team/);

        // # Log out
        const logout = page.locator('#logout');
        await expect(logout).toBeVisible();
        await logout.click();

        // * The user is logged out
        await expect(page).toHaveURL(/login/);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the Invite Code help text is shown in Team Settings > Access.
 */
test('MM-T1535 Team setting / Invite code text', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open Team Settings > Access
    const teamSettings = await channelsPage.openTeamSettings();
    await teamSettings.openAccessTab();

    // * The Invite Code section and its help text are visible
    await expect(teamSettings.container.getByText('Invite Code', {exact: true})).toBeVisible();
    await expect(
        teamSettings.container.getByText(
            'The Invite Code is part of the unique team invitation link which is sent to members you’re inviting to this team. Regenerating the code creates a new invitation link and invalidates the previous link.',
        ),
    ).toBeVisible();

    // # Close the team settings with Escape
    await channelsPage.page.keyboard.press('Escape');
    await expect(teamSettings.container).not.toBeVisible();
});

/**
 * @objective Verify a team admin can change the team name without changing the team URL.
 */
test('MM-T2312 Team setting / Team name: Change name', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();
    const teamName = 'Test Team';

    // # Make sure the admin belongs to more than one team so the team sidebar is shown
    await adminClient.createTeam(await pw.random.team('extra-team', 'Extra Team'));

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Change the team name in Team Settings > Info, save and close
    const teamSettings = await channelsPage.openTeamSettings();
    const infoSettings = await teamSettings.openInfoTab();
    await infoSettings.updateName(teamName);
    await teamSettings.save();
    await teamSettings.verifySavedMessage();
    await teamSettings.close();

    // * The new display name is shown at the top of the team menu
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(teamName);

    // * The team initials are shown in the team icon in the sidebar
    await expect(page.locator(`#${team.name}TeamButton`)).toHaveAttribute('aria-label', 'test team team');

    // * The URL still has the original team name
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
});

/**
 * @objective Verify a team admin can update the team description and that it persists.
 */
test('MM-T2317 Team setting / Update team description', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const teamDescription = 'This is the best team';

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Change the team description, save and close
    let teamSettings = await channelsPage.openTeamSettings();
    let infoSettings = await teamSettings.openInfoTab();
    await infoSettings.updateDescription(teamDescription);
    await expect(infoSettings.descriptionInput).toHaveValue(teamDescription);
    await teamSettings.save();
    await teamSettings.verifySavedMessage();
    await teamSettings.close();
    await expect(teamSettings.container).not.toBeVisible();

    // # Reopen Team Settings
    teamSettings = await channelsPage.openTeamSettings();
    infoSettings = await teamSettings.openInfoTab();

    // * The team description is updated
    await expect(infoSettings.descriptionInput).toHaveValue(teamDescription);
});

/**
 * @objective Verify making a team public lets any user with an account join it from the team selection page.
 */
test('MM-T2318 Allow anyone to join this team', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup({
        teamsOptions: {name: 'team', displayName: 'Team', type: 'I', unique: true},
    });
    const newUserData = await pw.random.user();
    const newUser = await adminClient.createUser(newUserData, '', '');
    newUser.password = newUserData.password;
    await pw.setDefaultOnboardingPreferences(adminClient, newUser.id);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Select the 'Public Team' card in Team Settings > Access, save and close
    const teamSettings = await channelsPage.openTeamSettings();
    const accessSettings = await teamSettings.openAccessTab();
    await expect(accessSettings.publicTeamButton).not.toHaveClass(/selected/);
    await accessSettings.setPublicTeam(true);
    await teamSettings.save();
    await teamSettings.verifySavedMessage();
    await teamSettings.close();

    // # Log in as a user that is not in the team
    const {page: newUserPage} = await pw.testBrowser.login(newUser);
    await newUserPage.goto('/');

    // * The user lands on the team selection page and can see the team
    await expect(newUserPage).toHaveURL(/\/select_team/);
    await expect(newUserPage.locator('#teamsYouCanJoinContent')).toBeVisible();

    // # Join the team
    await newUserPage.getByRole('link', {name: team.display_name}).click();

    // * The user lands in the team's Town Square
    await expect(newUserPage).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
    await expect(newUserPage.locator('#channelIntro').getByRole('heading', {name: 'Town Square'})).toBeVisible();
});

/**
 * @objective Verify a team that does not allow open joining is shown as private and is not listed under
 * 'Join another team' for its own members.
 */
test('MM-T2322 Do not allow anyone to join this team', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup({
        teamsOptions: {name: 'team', displayName: 'Team', type: 'I', unique: true},
    });

    // # Create another team that anyone can join
    const joinableTeam = await adminClient.createTeam(await pw.random.team('joinable', 'Joinable'));
    await adminClient.patchTeam({id: joinableTeam.id, allow_open_invite: true});

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open Team Settings > Access
    const teamSettings = await channelsPage.openTeamSettings();
    const accessSettings = await teamSettings.openAccessTab();

    // * The Private Team card is selected
    await expect(accessSettings.privateTeamButton).toHaveClass(/selected/);

    // # Close the modal
    await teamSettings.close();

    // # Log in as the team member and open 'Join another team'
    const {channelsPage: userChannelsPage, page: userPage} = await pw.testBrowser.login(user);
    await userChannelsPage.goto(team.name, 'town-square');
    await userChannelsPage.toBeVisible();
    await userChannelsPage.sidebarLeft.teamMenuButton.click();
    await userChannelsPage.teamMenu.joinAnotherTeam.click();

    // * The joinable team is listed but the original team is not
    await expect(userPage.getByRole('link', {name: joinableTeam.display_name})).toBeVisible();
    await expect(userPage.getByRole('link', {name: team.display_name, exact: true})).not.toBeVisible();
});

/**
 * @objective Verify a regular member can view and search the team's members.
 */
test('MM-T2328 Member can view and search for members', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, team, user} = await pw.initSetup();

    // # Add the admin to the team so the search has a known match, then log in as the member
    const {adminClient} = await pw.getAdminClient();
    await adminClient.addToTeam(team.id, adminUser.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the team menu and click 'View members'
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.container.getByRole('menuitem', {name: 'View members'}).click();

    // # Search for the admin
    const modal = page.locator('#teamMembersModal');
    await expect(modal).toBeVisible();
    await modal.locator('#searchUsersInput').fill(adminUser.username);

    // * Exactly one member matches
    await expect(modal.getByText(`@${adminUser.username}`)).toHaveCount(1);
    await expect(modal.locator('.more-modal__row')).toHaveCount(1);
});
