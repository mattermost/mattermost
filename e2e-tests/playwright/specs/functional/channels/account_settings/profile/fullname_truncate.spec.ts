// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getRandomId, test} from '@mattermost/playwright-lib';

const firstName = 'This Is a Long Name';
const lastName = 'That Should Truncate';

/**
 * @objective Verify a long full name is saved on the Full Name setting.
 */
test('MM-T2046 long full name is saved', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Save a long first and last name
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('name');
    await profile.firstNameInput.fill(firstName);
    await profile.lastNameInput.fill(lastName);
    await profile.saveButton.click();

    // * The setting shows both names
    await expect(profile.container.locator('#nameDesc')).toContainText(`${firstName} ${lastName}`);
    await profile.closeModal();
});

/**
 * @objective Verify a long full name is ellipsized in the profile popover.
 */
test('MM-T2047 long full name is ellipsized in the popover', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    await adminClient.patchUser({id: user.id, first_name: firstName, last_name: lastName});

    // # Post, then open this user's profile popover
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postMessage(`name ${getRandomId()}`);
    const post = await channelsPage.getLastPost();
    await channelsPage.openProfilePopover(post);

    // * The heading keeps the full name and clips it with an ellipsis
    const heading = channelsPage.page.getByTestId(`popover-fullname-${user.username}`).locator('p');
    await expect(heading).toHaveAttribute('title', `${firstName} ${lastName}`);
    await expect(heading).toHaveCSS('text-overflow', 'ellipsis');
});

/**
 * @objective Verify a user with no full name is still prefixed with @ in View members.
 */
test('MM-T2048 empty full name still shows @username', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'noname'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.patchUser({id: other.id, first_name: '', last_name: ''});

    // # Open View members and search for the user who has no full name
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await channelsPage.teamMenu.container.getByRole('menuitem', {name: /View members|Manage members/i}).click();
    const modal = channelsPage.page.locator('#teamMembersModal');
    await expect(modal).toBeVisible();
    await modal.locator('#searchUsersInput').fill(other.nickname);

    // * The row shows @username
    await expect(modal.getByTestId('userListItemDetails').filter({hasText: `@${other.username}`})).toBeVisible();
});
