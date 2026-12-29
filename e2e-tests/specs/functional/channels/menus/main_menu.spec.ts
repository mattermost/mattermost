// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clicking a user menu item closes the menu.
 */
test('MM-T711_1 Click on menu item should toggle the menu', {tag: '@menu'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the user menu and click Profile
    await channelsPage.openProfileModal();

    // * The user menu is closed
    await expect(channelsPage.userAccountMenu.container).not.toBeVisible();
});

/**
 * @objective Verify clicking a divider in the user menu does not close the menu.
 */
test("MM-T711_2 Click on menu divider shouldn't toggle the menu", {tag: '@menu'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the user menu and click its last separator
    const menu = await channelsPage.openUserAccountMenu();
    await menu.container.getByRole('separator').last().click();

    // * The menu stays open
    await expect(menu.container).toBeVisible();
});

/**
 * @objective Verify the product menu shows Integrations to a system administrator.
 */
test('should show integrations option for system administrator', {tag: '@menu'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(adminUser!);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the product menu
    const menu = await channelsPage.globalHeader.openSwitchProductMenu();

    // * Integrations is listed
    await expect(menu.integrationsMenuItem).toBeVisible();
});

/**
 * @objective Verify the product menu hides Integrations from a team member without permission.
 */
test('should not show integrations option for team member without permissions', {tag: '@menu'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the product menu
    const menu = await channelsPage.globalHeader.openSwitchProductMenu();

    // * Integrations is not listed
    await expect(menu.channelsMenuItem).toBeVisible();
    await expect(menu.integrationsMenuItem).not.toBeVisible();
});
