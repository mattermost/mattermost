// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Notifications link in the Full Name help text switches to the notifications settings.
 */
test('MM-T2045 Full Name - Link in help text', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open Profile and edit Full Name
    const profileModal = await channelsPage.openProfileModal();
    await expect(profileModal.container.locator('#generalSettingsTitle')).toContainText('Profile');
    await profileModal.openSection('name');

    // # Click the Notifications link in the help text
    await profileModal.container.locator('#extraInfo').getByText('Notifications').click();

    // * The settings dialog switches to the notifications tab
    await expect(page.getByRole('dialog', {name: 'Profile'})).toBeVisible();
    await expect(page.locator('#notificationSettingsTitle')).toContainText('Notifications');
});
