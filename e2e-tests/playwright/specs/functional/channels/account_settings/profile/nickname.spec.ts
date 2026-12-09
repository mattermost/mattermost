// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

/**
 * @objective Verify cancelling a nickname edit restores the saved nickname.
 */
test('MM-T2061 Nickname resets when the edit is cancelled', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Type a new nickname and cancel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Nickname');
    await profile.getAttributeInput('Nickname').fill('nickname_edit');
    await profile.closeSection();

    // * Opening the field again shows the saved nickname
    await profile.editAttribute('Nickname');
    await expect(profile.getAttributeInput('Nickname')).toHaveValue(user.nickname);
    await profile.closeModal();
});

/**
 * @objective Verify clearing a nickname and saving shows the empty-nickname help text.
 */
test('MM-T2062 Clear nickname and save', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Clear the nickname and save
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Nickname');
    await profile.getAttributeInput('Nickname').fill('');
    await profile.saveButton.click();

    // * The setting asks the user to add a nickname
    await expect(profile.container.locator('#nicknameDesc')).toContainText("Click 'Edit' to add a nickname");
    await profile.closeModal();
});

/**
 * @objective Verify a user with no nickname is listed by username and full name.
 */
test('MM-T3848 No nickname is present', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Clear the nickname
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Nickname');
    await profile.getAttributeInput('Nickname').fill('');
    await profile.saveButton.click();
    await profile.closeModal();

    // * Team members lists the username and full name without a nickname
    const row = await memberRow(channelsPage, user.username);
    await expect(row.locator('.more-modal__name')).toHaveText(
        `@${user.username} - ${user.first_name} ${user.last_name}`,
    );
});

/**
 * @objective Verify a saved nickname is shown beside the full name in team members.
 */
test('MM-T268 Add a nickname', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const nickname = 'victor_nick';

    // # Save a nickname
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Nickname');
    await profile.getAttributeInput('Nickname').fill(nickname);
    await profile.saveButton.click();
    await profile.closeModal();

    // * Team members shows the nickname in parentheses
    const row = await memberRow(channelsPage, user.username);
    await expect(row.locator('.more-modal__name')).toHaveText(
        `@${user.username} - ${user.first_name} ${user.last_name} (${nickname})`,
    );
});

const usernameColor = 'rgb(63, 67, 80)';

/**
 * @objective Verify an @username stays visible in the center-channel color when names show as first and last.
 */
test('MM-T2060 username keeps the @ and center-channel color', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'styled'});
    await adminClient.addToTeam(team.id, other.id);
    const channel = await userClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'styled-names',
            displayName: 'Styled names',
            type: 'O',
            unique: true,
        }),
    );

    // # Show first and last names, then open Add people and search for the other member
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const settings = await channelsPage.openSettings();
    const display = await settings.openDisplayTab();
    await display.teammateNameDisplayEditButton.click();
    await display.container.getByRole('radio', {name: 'Show first and last name', exact: true}).check();
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await settings.close();
    await channelsPage.centerView.header.openChannelMenu();
    await page.locator('#channelMembers').click();
    await channelsPage.sidebarRight.addMembersButton.click();
    const addPeople = channelsPage.getAddPeopleToChannelModal();
    await addPeople.toBeVisible();
    await expect(addPeople.container).toContainText(`Add people to ${channel.display_name}`);
    await addPeople.container.getByRole('combobox', {name: 'Search for people or groups'}).fill(other.username);

    // * The @username is shown in the center-channel text color
    const inviteName = addPeople.container.locator('.channel-invite__username').filter({hasText: `@${other.username}`});
    await expect(inviteName).toBeVisible();
    await expect(inviteName).toHaveCSS('color', usernameColor);
    await page.keyboard.press('Escape');

    // # Open Direct Messages and search for the same member
    const direct = await channelsPage.openDirectChannelsModal();
    await direct.fillSearchInput(other.username);

    // * That row's @username uses the same color
    const directName = direct.container.locator(`#displayedUserName${other.username}`);
    await expect(directName).toContainText(`@${other.username}`);
    await expect(directName).toHaveCSS('color', usernameColor);
    await page.keyboard.press('Escape');
});

async function memberRow(channelsPage: ChannelsPage, username: string) {
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await channelsPage.teamMenu.container.getByRole('menuitem', {name: /View members|Manage members/i}).click();
    const modal = channelsPage.page.locator('#teamMembersModal');
    await expect(modal).toBeVisible();
    await modal.locator('#searchUsersInput').fill(username);
    const row = modal.getByTestId('userListItemDetails').filter({hasText: `@${username}`});
    await expect(row).toBeVisible();
    return row;
}
