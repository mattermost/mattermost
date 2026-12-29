// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user with a single team has no Switch teams item in the System Console header menu
 * and returns to the team through the back button in the navbar
 */
test(
    'MM-T909 returns to team via BackstageNavbar when user has a single team',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Remove every other team the admin belongs to so the admin has a single team
        const teams = await adminClient.getMyTeams();
        await Promise.all(
            teams.filter((t) => t.id !== team.id).map((t) => adminClient.removeFromTeam(t.id, adminUser.id)),
        );

        // # Open the System Console and its header menu
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();
        const menu = await systemConsolePage.sidebar.header.openMenu();

        // * Verify Switch teams is not shown in the header menu
        await expect(menu.getByRole('menuitem', {name: 'Switch teams'})).toHaveCount(0);

        // # Close the header menu so its backdrop does not cover the navbar
        await systemConsolePage.page.keyboard.press('Escape');
        await expect(menu).not.toBeVisible();

        // # Return to the team via the navbar back button
        await systemConsolePage.navbar.backLink.click();

        // * Verify the user is back in the team
        await expect(systemConsolePage.page).toHaveURL(new RegExp(`/${team.name}`));
    },
);

test.describe('System Console header menu items', () => {
    /**
     * @objective Verify the Administrator's Guide item is shown in the System Console header menu
     */
    test("MM-T910 shows the Administrator's Guide item", {tag: '@system_console'}, async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // # Open the header menu
        const menu = await systemConsolePage.sidebar.header.openMenu();

        // * Verify the administrator's guide menu item is visible
        await expect(menu.getByRole('menuitem', {name: "Administrator's Guide"})).toBeVisible();
    });

    /**
     * @objective Verify the Troubleshooting Forum item is shown in the System Console header menu
     */
    test('MM-T911 shows the Troubleshooting Forum item', {tag: '@system_console'}, async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // # Open the header menu
        const menu = await systemConsolePage.sidebar.header.openMenu();

        // * Verify the troubleshooting forum menu item is visible
        await expect(menu.getByRole('menuitem', {name: 'Troubleshooting Forum'})).toBeVisible();
    });

    /**
     * @objective Verify the Log Out item is shown in the System Console header menu
     */
    test('MM-T914 shows the Log Out item', {tag: '@system_console'}, async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // # Open the header menu
        await systemConsolePage.sidebar.header.openMenu();

        // * Verify the log out menu item is visible
        await expect(systemConsolePage.sidebar.header.logOutMenuItem).toBeVisible();
    });

    /**
     * @objective Verify the Commercial Support item opens the Commercial Support modal
     */
    test('MM-T912 opens the Commercial Support modal', {tag: '@system_console'}, async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // # Open the header menu and click Commercial Support
        const menu = await systemConsolePage.sidebar.header.openMenu();
        await menu.getByRole('menuitem', {name: 'Commercial Support'}).click();

        // * Verify the commercial support modal is shown
        const modal = systemConsolePage.page.locator('#commercialSupportModal');
        await expect(modal).toBeVisible();

        // # Close the modal
        await modal.getByRole('button', {name: 'Close'}).first().click();
        await expect(modal).not.toBeVisible();
    });
});
