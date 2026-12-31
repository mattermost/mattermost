// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function openConsole(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser} = await pw.initSetup();

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();
    return systemConsolePage;
}

/**
 * @objective Verify focus is in the System Console search box on opening and reloading console pages, and lost on navigating to a page.
 */
test(
    'MM-T897_1 Focus should be in System Console search box on opening System Console or refreshing pages in System Console',
    {tag: '@system_console'},
    async ({pw}) => {
        const systemConsolePage = await openConsole(pw);
        const {sidebar} = systemConsolePage;

        // * Verify the search box is focused on opening the console
        await expect(sidebar.searchInput).toBeFocused();

        const sections = [
            sidebar.reporting.siteStatistics,
            sidebar.reporting.teamStatistics,
            sidebar.reporting.serverLogs,
            sidebar.userManagement.users,
            sidebar.userManagement.teams,
        ];

        for (const section of sections) {
            // # Go to another page
            await section.click();

            // * Verify the search box lost focus
            await expect(sidebar.searchInput).not.toBeFocused();

            // # Reload the page
            await systemConsolePage.reload();

            // * Verify focus is back on the search box
            await expect(sidebar.searchInput).toBeFocused();
        }
    },
);

/**
 * @objective Verify the last sidebar item can be scrolled to and clicked, so the menu footer is not cut off.
 */
test(
    'MM-T897_2 System Console menu footer should not cut off at the bottom',
    {tag: '@system_console'},
    async ({pw}) => {
        const systemConsolePage = await openConsole(pw);

        // # Scroll to the last item of the sidebar and click it
        await systemConsolePage.sidebar.experimental.featureFlags.click();

        // * Verify it navigates to the item
        await expect(systemConsolePage.page).toHaveURL(/\/admin_console\/experimental\/feature_flags/);
    },
);

/**
 * @objective Verify the search box stays visible and clickable after scrolling to the bottom of the sidebar.
 */
test(
    'MM-T1634 Search box should remain visible / in the header as you scroll down the settings list in the left-hand-side',
    {tag: '@system_console'},
    async ({pw}) => {
        const systemConsolePage = await openConsole(pw);
        const {sidebar} = systemConsolePage;

        // # Scroll to the bottom of the sidebar
        await sidebar.experimental.featureFlags.click();

        // * Verify the search box is still visible and clickable
        await expect(sidebar.searchInput).toBeVisible();
        await sidebar.searchInput.click();
        await expect(sidebar.searchInput).toBeFocused();
    },
);
