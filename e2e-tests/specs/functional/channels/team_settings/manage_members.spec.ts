// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a system admin can promote a team member to team admin from Manage Members.
 */
test('MM-T2331 System Admin can promote Member to Team Admin', {tag: '@team_settings'}, async ({pw}) => {
    const {adminUser, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open Manage members and the member's dropdown
    const modal = await channelsPage.openTeamMembersModal();
    await modal.memberDropdown(user.username).click();

    // # Click 'Make Team Admin'
    await modal.memberMenuItem('Make Team Admin').click();

    // * The dropdown shows the user is now a Team Admin
    await expect(modal.memberDropdown(user.username)).toContainText('Team Admin');
});

/**
 * @objective Verify a team admin can promote a team member to team admin from Manage Members.
 */
test('MM-T2334 Team Admin can promote Member to Team Admin', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Make the test user a team admin and add another regular member
    await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
    const member = await adminClient.createUser(await pw.random.user('nonAdminUser'), '', '');
    await adminClient.addToTeam(team.id, member.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open Manage members and the member's dropdown
    const modal = await channelsPage.openTeamMembersModal();
    await modal.memberDropdown(member.username).click();

    // # Click 'Make Team Admin'
    await modal.memberMenuItem('Make Team Admin').click();

    // * The dropdown shows the member is now a Team Admin
    await expect(modal.memberDropdown(member.username)).toContainText('Team Admin');
});

/**
 * @objective Verify a team admin can remove a member, who then cannot access the team but stays in their other team.
 */
test(
    'MM-T2335 Remove a team member and ensure they cannot rejoin if the team is not joinable',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup({
            teamsOptions: {name: 'team', displayName: 'Team', type: 'I', unique: true},
        });
        await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);

        // # Create a member of both the team and a second team
        const memberData = await pw.random.user('nonAdminUser');
        const member = await adminClient.createUser(memberData, '', '');
        member.password = memberData.password;
        await pw.setDefaultOnboardingPreferences(adminClient, member.id);
        await adminClient.addToTeam(team.id, member.id);
        const otherTeam = await adminClient.createTeam(await pw.random.team('other-team', 'Other Team'));
        await adminClient.addToTeam(otherTeam.id, member.id);

        // # As the team admin, open Manage members and remove the member
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const modal = await channelsPage.openTeamMembersModal();
        await modal.memberDropdown(member.username).click();
        await modal.memberMenuItem('Remove from Team').click();

        // * The member no longer appears in the list
        await expect(modal.memberDropdown(member.username)).toHaveCount(0);

        // # Log in as the removed member and visit the other team
        const {channelsPage: memberPage, page: memberBrowserPage} = await pw.testBrowser.login(member);
        await memberPage.goto(otherTeam.name, 'town-square');
        await memberPage.toBeVisible();

        // * They are still a member of that team
        await expect(memberPage.sidebarLeft.teamMenuButton).toContainText(otherTeam.display_name);

        // # Visit the team they were removed from
        await memberPage.goto(team.name, 'town-square');

        // * They land on the 'Team not found' error screen
        await expect(memberBrowserPage).toHaveURL(/\/error\?type=team_not_found/);
    },
);

/**
 * @objective Verify a removed team member can rejoin using the team invite link.
 */
test(
    'MM-T2338 Remove a team member and ensure they can rejoin with invite link',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);

        const memberData = await pw.random.user('nonAdminUser');
        const member = await adminClient.createUser(memberData, '', '');
        member.password = memberData.password;
        await pw.setDefaultOnboardingPreferences(adminClient, member.id);
        await adminClient.addToTeam(team.id, member.id);

        // # As the team admin, remove the member through Manage members
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const modal = await channelsPage.openTeamMembersModal();
        await modal.memberDropdown(member.username).click();
        await modal.memberMenuItem('Remove from Team').click();
        await expect(modal.memberDropdown(member.username)).toHaveCount(0);

        // # Close the modal
        await modal.close();

        // # Log in as the removed member and visit the team
        const {channelsPage: memberChannelsPage, page: memberPage} = await pw.testBrowser.login(member);
        await memberChannelsPage.goto(team.name, 'town-square');

        // * They land on the 'Team not found' error screen
        await expect(memberPage).toHaveURL(/\/error\?type=team_not_found/);

        // # Follow the team invite link
        const currentTeam = await adminClient.getTeam(team.id);
        await memberPage.goto(`/signup_user_complete/?id=${currentTeam.invite_id}`);

        // * The member has rejoined the team
        const rejoined = new ChannelsPage(memberPage);
        await rejoined.toBeVisible();
        await expect(rejoined.sidebarLeft.teamMenuButton).toContainText(team.display_name);
    },
);
