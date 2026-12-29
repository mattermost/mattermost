// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Maximum Login Attempts setting is hidden when ExperimentalSettings.RestrictSystemAdmin is true
 */
test(
    'MM-T4679 does not show Maximum Login Attempts when RestrictSystemAdmin is true',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Open Authentication > Password with the setting visible first
        await systemConsolePage.gotoPasswordSettings();

        // * Verify Maximum Login Attempts is shown while RestrictSystemAdmin is off
        await expect(systemConsolePage.passwordSettings.maximumLoginAttempts).toBeVisible();

        const originalConfig = await adminClient.getConfig();
        const original = originalConfig.ExperimentalSettings.RestrictSystemAdmin;

        try {
            // # Restrict the system admin through the API
            await adminClient.patchConfig({ExperimentalSettings: {RestrictSystemAdmin: true}});

            // # Reload the Password settings page
            await systemConsolePage.gotoPasswordSettings();

            // * Verify Maximum Login Attempts is no longer rendered
            await expect(systemConsolePage.passwordSettings.minimumLength).toBeVisible();
            await expect(systemConsolePage.passwordSettings.maximumLoginAttempts).toHaveCount(0);
        } finally {
            await adminClient.patchConfig({ExperimentalSettings: {RestrictSystemAdmin: original}});
        }
    },
);
