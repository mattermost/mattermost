// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify auto-translation shows the feature discovery block, not its settings, on a server without a license.
 */
test(
    'without a license, auto-translation shows feature discovery block',
    {tag: ['@autotranslation', '@system_console']},
    async ({pw}) => {
        await pw.requireUnlicensedServer();
        const {adminUser} = await pw.initSetup();

        // # Open Site Configuration > Localization
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.page.goto('/admin_console/site_config/localization');

        // * The feature discovery block is shown and the auto-translation settings are not
        await expect(systemConsolePage.localization.featureDiscoveryBlock).toBeVisible();
        await expect(systemConsolePage.localization.autoTranslationSection).not.toBeVisible();
    },
);
