// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a new first name is saved on the Full Name setting.
 */
test('MM-T2043 Enter first name', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const newFirstName = `${user.first_name}_new`;

    // # Open Full Name, replace the first name, and save
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('name');
    await profile.firstNameInput.fill(newFirstName);
    await profile.saveButton.click();

    // * The saved full name includes the new first name
    await expect(profile.container.locator('#nameDesc')).toContainText(`${newFirstName} ${user.last_name}`);
    await profile.closeModal();
});

/**
 * @objective Verify a cleared full name stays blank after saving again.
 */
test('MM-T2042 Full Name starting blank stays blank', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Clear both names and save twice
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('name');
    await profile.firstNameInput.fill('');
    await profile.lastNameInput.fill('');
    await profile.saveButton.click();
    await expect(profile.getSectionEditButton('name')).toBeVisible();
    await profile.openSection('name');
    await profile.saveButton.click();

    // * The setting stays empty, and both fields are blank when opened again
    await expect(profile.container.getByText("Click 'Edit' to add your full name")).toBeVisible();
    await profile.openSection('name');
    await expect(profile.firstNameInput).toHaveValue('');
    await expect(profile.lastNameInput).toHaveValue('');
    await profile.closeModal();
});

/**
 * @objective Verify the Full Name help text opens Notification settings.
 */
test('MM-T2045 Full Name help text opens Notifications', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Full Name and follow the Notifications link in the help text
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await expect(profile.container.locator('#generalSettingsTitle')).toContainText('Profile');
    await profile.openSection('name');
    await profile.container.locator('#extraInfo').getByText('Notifications').click();

    // * Account Settings stays open on the Notifications tab
    await expect(channelsPage.page.getByRole('dialog', {name: 'Profile'})).toBeVisible();
    await expect(profile.container.locator('#notificationSettingsTitle')).toContainText('Notifications');
});
