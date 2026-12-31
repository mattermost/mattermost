// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an admin can lock Teammate Name Display for all users, so users can change it while
 * it is unlocked and cannot once it is locked
 */
test('MM-T1100 Lock Teammate Name Display for all users', {tag: '@system_console'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, user, team} = await pw.initSetup();

    // Restore the display settings changed below to what the server had
    const original = (await adminClient.getConfig()).TeamSettings;

    try {
        // # Unlock Teammate Name Display and set the default to nickname, then full name
        await adminClient.patchConfig({
            TeamSettings: {TeammateNameDisplay: 'nickname_full_name', LockTeammateNameDisplay: false},
        });

        // # Open Site Configuration > Users and Teams as the admin
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const usersAndTeams = systemConsolePage.usersAndTeams;
        await systemConsolePage.gotoUsersAndTeams();

        // * Verify the lock setting has its help text
        await expect(usersAndTeams.lockTeammateNameDisplayHelpText).toContainText(
            "When true, disables users' ability to change settings under Settings > Display > Teammate Name Display.",
        );

        // # Select the nickname/full name option, unlock, and save
        await usersAndTeams.teammateNameDisplayDropdown.selectOption('nickname_full_name');
        await usersAndTeams.lockTeammateNameDisplayFalse.check();
        await usersAndTeams.saveButton.click();
        await expect(usersAndTeams.saveButton).toBeDisabled();

        // # As a regular user, open Settings > Display and change Teammate Name Display to first and last name
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name);
        await channelsPage.toBeVisible();
        const settings = await channelsPage.openSettings();
        const display = await settings.openDisplayTab();
        await display.teammateNameDisplayEditButton.click();
        await display.teammateNameDisplayOption('Show first and last name').check();
        await display.saveButton.click();

        // * Verify the description changed to first and last name
        await expect(display.teammateNameDisplayDescription).toContainText('Show first and last name');

        // # Lock Teammate Name Display with the username format as an admin
        await systemConsolePage.reload();
        await usersAndTeams.teammateNameDisplayDropdown.selectOption('username');
        await usersAndTeams.lockTeammateNameDisplayTrue.check();
        await usersAndTeams.saveButton.click();
        await expect(usersAndTeams.saveButton).toBeDisabled();

        // # As the regular user, reload and open Settings > Display
        await channelsPage.reload();
        await channelsPage.toBeVisible();
        const lockedSettings = await channelsPage.openSettings();
        const lockedDisplay = await lockedSettings.openDisplayTab();

        // * Verify the description shows the username format
        await expect(lockedDisplay.teammateNameDisplayDescription).toContainText('Show username');

        // # Click edit for Teammate Name Display
        await lockedDisplay.teammateNameDisplayEditButton.click();

        // * Verify the field is reported as locked to the system administrator
        await expect(lockedDisplay.extraInfo).toContainText(
            'This field is handled through your System Administrator. If you want to change it, you need to do so through your System Administrator.',
        );
    } finally {
        await adminClient.patchConfig({
            TeamSettings: {
                TeammateNameDisplay: original.TeammateNameDisplay,
                LockTeammateNameDisplay: original.LockTeammateNameDisplay,
            },
        });
    }
});
