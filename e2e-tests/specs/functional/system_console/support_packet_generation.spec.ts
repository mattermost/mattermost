// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Commercial Support menu item is available in the System Console menu on an unlicensed server
 */
test(
    'MM-T3817 - Commercial Support Dialog UI - No License',
    {tag: ['@system_console', '@te_only', '@license_removal']},
    async ({pw}) => {
        const {adminUser} = await pw.initSetup();

        // # Remove the license (skips unless it can be restored afterwards)
        await pw.removeLicense();

        try {
            // # Go to System Console and open the System Console menu
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.goto();
            await systemConsolePage.toBeVisible();
            await systemConsolePage.sidebar.header.openMenu();

            // * Verify the commercial support menu item is available for unlicensed installs
            await expect(systemConsolePage.page.getByRole('menuitem', {name: 'Commercial Support'})).toBeVisible();
        } finally {
            // # Put the license back for the specs that follow
            await pw.restoreLicense();
        }
    },
);
