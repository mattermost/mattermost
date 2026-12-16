// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the System Console uses the user's global theme, not Denim and not the current team's theme.
 */
test('System Console follows the global theme and ignores team themes', {tag: '@system_console'}, async ({pw}) => {
    const {adminClient, user: admin, team} = await pw.initSetup();

    // # Make the user a system admin whose global theme is Onyx and whose theme for the team is Indigo
    await adminClient.updateUserRoles(admin.id, 'system_user system_admin');
    await adminClient.savePreferences(admin.id, [
        {user_id: admin.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
        {user_id: admin.id, category: 'theme', name: '', value: JSON.stringify({type: 'Onyx'})},
        {user_id: admin.id, category: 'theme', name: team.id, value: JSON.stringify({type: 'Indigo'})},
    ]);

    // # Open the team, which uses its own theme
    const {page, channelsPage, systemConsolePage} = await pw.testBrowser.login(admin);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const root = page.locator(':root');
    await expect(root).toHaveCSS('--center-channel-bg', '#111827');

    // # Open the System Console
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // * The console uses the global Onyx theme
    await expect(root).toHaveCSS('--center-channel-bg', '#191b1f');
    await expect(page.locator('.admin-console__header').first()).toHaveCSS('background-color', 'rgb(25, 27, 31)');

    // * The sidebar takes a neutral colour from the theme's center channel colours, not the theme's sidebar colour
    await expect(page.locator('.admin-sidebar')).toHaveCSS('background-color', 'rgb(29, 31, 35)');
});
