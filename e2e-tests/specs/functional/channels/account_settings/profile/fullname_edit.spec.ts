// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user can change their first name from Profile Settings.
 */
test('MM-T2043 Enter first name', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open Profile and edit Full Name
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('name');

    // # Type a new first name and save
    await profileModal.firstNameInput.fill(`${user.first_name}_new`);
    await profileModal.saveButton.click();

    // * The full name shows the updated first name
    await expect(profileModal.container.locator('#nameDesc')).toContainText(`${user.first_name}_new ${user.last_name}`);
});

/**
 * @objective Verify clearing first and last name leaves the full name blank.
 */
test('MM-T2042 Full Name starting blank stays blank', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const profileModal = await channelsPage.openProfileModal();

    // # Clear first and last name and save
    await profileModal.openSection('name');
    await profileModal.firstNameInput.clear();
    await profileModal.lastNameInput.clear();
    await profileModal.saveButton.click();

    // # Edit again and save without changes
    await profileModal.openSection('name');
    await profileModal.saveButton.click();

    // * The full name remains blank
    await expect(profileModal.container.getByText("Click 'Edit' to add your full name")).toBeVisible();

    // * Both name inputs are empty
    await profileModal.openSection('name');
    await expect(profileModal.firstNameInput).toHaveValue('');
    await expect(profileModal.lastNameInput).toHaveValue('');
});
