// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify cancelling a Full Name edit reverts the entered values.
 */
test('MM-T2044 Clear fields, values revert', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open Profile and edit Full Name
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('name');

    // # Enter new first and last names then cancel
    await profileModal.firstNameInput.fill('newFirstName');
    await profileModal.lastNameInput.fill('newLastName');
    await profileModal.closeSection();

    // * The full name was not updated
    await expect(profileModal.container.locator('#nameDesc')).toContainText(`${user.first_name} ${user.last_name}`);
});
