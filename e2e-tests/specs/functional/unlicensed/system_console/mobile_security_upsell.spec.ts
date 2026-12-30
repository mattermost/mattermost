// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Mobile Security page shows the Enterprise upsell on a server without a license
 */
test('should show mobile security upsell when not licensed', {tag: '@system_console'}, async ({pw}) => {
    await pw.requireUnlicensedServer();
    const {adminUser} = await pw.initSetup();

    // # Log in as admin and go to the Mobile Security section (its sidebar link carries a lock icon without a license)
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.page.goto('/admin_console/environment/mobile_security_feature_discovery');

    // * Verify the feature discovery page is shown with the Enterprise title
    await systemConsolePage.featureDiscovery.toBeVisible();
    await systemConsolePage.featureDiscovery.toHaveTitle('Enhance mobile app security with Mattermost Enterprise');
});
