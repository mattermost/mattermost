// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify long full names, the popover truncation style and the @ prefix for users without a full name.
 */
test.describe('Profile Settings > Full Name', {tag: '@account_setting'}, () => {
    const firstName = 'This Is a Long Name';
    const lastName = 'That Should Truncate';

    test('MM-T2046 Full Name - Truncated in popover', async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open Profile > Full Name and enter a long name
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.openSection('name');
        await profileModal.firstNameInput.fill(firstName);
        await profileModal.lastNameInput.fill(lastName);
        await profileModal.saveButton.click();

        // * The full name field shows first and last name
        await expect(profileModal.container.locator('#nameDesc')).toContainText(`${firstName} ${lastName}`);
    });

    test('MM-T2047 Truncated in popover (visual verification)', async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        await adminClient.patchUser({id: user.id, first_name: firstName, last_name: lastName});
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post a message and open the author's profile popover
        await channelsPage.postMessage(`this is a test message ${pw.random.id()}`);
        const lastPost = await channelsPage.getLastPost();
        await channelsPage.openProfilePopover(lastPost);

        // * The popover full name is clipped rather than wrapped
        await expect(channelsPage.page.getByTestId(`popover-fullname-${user.username}`)).toHaveCSS(
            'text-overflow',
            'clip',
        );
    });

    test('MM-T2048 Empty full name: @ still displays before username', async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const secondUser = await adminClient.createUser(await pw.random.user('second'), '', '');
        await adminClient.addToTeam(team.id, secondUser.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the team members list (a regular member only sees "View members")
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.container.getByRole('menuitem', {name: 'View members'}).click();
        const modal = page.locator('#teamMembersModal');
        await expect(modal).toBeVisible();

        // # Search for a user without a full name
        await modal.locator('#searchUsersInput').fill(secondUser.username);

        // * The username is preceded by @
        await expect(modal.getByText(`@${secondUser.username}`)).toBeVisible();
    });
});
