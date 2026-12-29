// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {LoginPage, expect, test} from '@mattermost/playwright-lib';
import type {SystemConsolePage} from '@mattermost/playwright-lib';

/**
 * Deactivates the user from System Console > Users, the way an admin would.
 */
async function deactivateUserInConsole(systemConsolePage: SystemConsolePage, user: UserProfile) {
    const {users} = systemConsolePage;

    await systemConsolePage.gotoUsers();
    await users.toBeVisible();
    await users.searchUsers(user.email);
    const row = users.usersTable.getRowByIndex(0);
    await expect(row.emailCell).toContainText(user.email);

    const actionMenu = await row.openActionMenu();
    await actionMenu.clickDeactivate();
    await users.confirmModal.confirm();
    await expect(row.container.getByText('Deactivated')).toBeVisible();
}

/**
 * @objective Verify a user deactivated in the System Console cannot log in, and no longer shows in team members,
 * channel members or the sidebar
 *
 * @precondition
 * Not applicable to Cloud
 */
test('MM-T942 Users - Deactivated user not in drop-down, auto-logged out', {tag: '@system_console'}, async ({pw}) => {
    const {adminUser, adminClient, user: testUser, userClient, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Create a direct channel between the two users and post a message in it
    const dm = await userClient.createDirectChannel([testUser.id, otherUser.id]);
    await userClient.createPost({channel_id: dm.id, message: 'hello'});

    // # Deactivate the other user in the System Console
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await deactivateUserInConsole(systemConsolePage, otherUser);

    // # Try to log in as the deactivated user
    const {page: otherUserPage} = await pw.testBrowser.newPage();
    const otherLoginPage = new LoginPage(otherUserPage);
    await otherLoginPage.goto();
    await otherLoginPage.submitCredentials(otherUser.username, otherUser.password);

    // * Verify the deactivated account error is shown
    await expect(
        otherUserPage.getByText(
            'Login failed because your account has been deactivated. Please contact an administrator.',
        ),
    ).toBeVisible();

    // # Log in as the test user and open the team's View members
    const {page, channelsPage} = await pw.testBrowser.login(testUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await page.getByRole('menuitem', {name: 'View members'}).click();

    // # Search the team members for the deactivated user
    const teamMembersModal = page.locator('#teamMembersModal');
    await expect(teamMembersModal).toBeVisible();
    await teamMembersModal.locator('#searchUsersInput').fill(otherUser.email);

    // * Verify the deactivated user does not show up in View members for the team
    await expect(teamMembersModal.getByTestId('noUsersFound')).toBeVisible();
    await teamMembersModal.getByRole('button', {name: 'Close'}).click();
    await expect(teamMembersModal).not.toBeVisible();

    // # Open the channel members
    await page.locator('.member-rhs__trigger').click();

    // * Verify the deactivated user does not show up in the channel members
    const rhs = channelsPage.sidebarRight.container;
    await expect(rhs.getByText(testUser.username).first()).toBeVisible();
    await expect(rhs.getByText(otherUser.username)).toHaveCount(0);

    // * Verify the DM with the deactivated user is not in the sidebar
    await expect(channelsPage.sidebarLeft.container.getByText(otherUser.username, {exact: true})).toHaveCount(0);

    // # Open the direct messages modal and search for the deactivated user
    const dmModal = await channelsPage.openDirectChannelsModal();
    await dmModal.searchInput.fill(otherUser.email);
    await dmModal.searchInput.press('Enter');

    // * Verify new messages cannot be posted
    await expect(dmModal.container.getByTestId('post_textbox')).toHaveCount(0);
});

/**
 * @objective Verify that when a user is deactivated the DM with them leaves the sidebar while a group message that
 * includes them stays and remains writable
 *
 * @precondition
 * Not applicable to Cloud
 */
test(
    'MM-T943 Users - Deactivate a user - DM, GM in LHS (not actively viewing DM in another window)',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminUser, adminClient, user: testUser, userClient, team} = await pw.initSetup();
        const otherUser = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(team.id, otherUser.id);

        // # Open a DM with the user to deactivate and post a message
        const dm = await userClient.createDirectChannel([testUser.id, otherUser.id]);
        await userClient.createPost({channel_id: dm.id, message: ':)'});

        // # Also open a GM with that user and a third user and post a message
        const gm = await userClient.createGroupChannel([adminUser.id, otherUser.id, testUser.id]);
        await userClient.createPost({channel_id: gm.id, message: 'hello'});

        // # Make both conversations visible in the sidebar
        await userClient.savePreferences(testUser.id, [
            {user_id: testUser.id, category: 'direct_channel_show', name: otherUser.id, value: 'true'},
            {user_id: testUser.id, category: 'group_channel_show', name: gm.id, value: 'true'},
        ]);

        const displayName = [adminUser, otherUser]
            .map((member) => member.username)
            .sort((a, b) => a.localeCompare(b, 'en', {numeric: true}))
            .join(', ');

        // # Log in as the test user
        const {page, channelsPage} = await pw.testBrowser.login(testUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the DM and the GM are in the sidebar
        const {sidebarLeft} = channelsPage;
        await expect(sidebarLeft.container.getByText(displayName, {exact: true})).toBeVisible();
        await expect(sidebarLeft.container.getByText(otherUser.username, {exact: true})).toBeVisible();

        // # Deactivate the user in the System Console
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await deactivateUserInConsole(systemConsolePage, otherUser);

        // # Go back to the team as the test user
        await page.reload();
        await channelsPage.toBeVisible();

        // * Verify the DM was removed from the sidebar
        await expect(sidebarLeft.container.getByText(otherUser.username, {exact: true})).toHaveCount(0);

        // * Verify the GM stays in the sidebar
        await expect(sidebarLeft.container.getByText(displayName, {exact: true})).toBeVisible();

        // # Open the GM
        await sidebarLeft.container.getByText(displayName, {exact: true}).click();

        // * Verify the GM still has a message box, so it is not archived
        await expect(channelsPage.centerView.postCreate.input).toBeVisible();
    },
);
