// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Starter edition License page shows a View plans button that opens the pricing page in a new tab.
 */
test('MM-T5132 License page shows View plans button', {tag: '@system_console'}, async ({pw}) => {
    await pw.requireUnlicensedServer();
    const {adminUser} = await pw.initSetup();

    // # Open Edition and License
    const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.gotoEditionAndLicense();

    // * Verify the View plans button exists
    const viewPlans = systemConsolePage.editionAndLicense.starterViewPlansButton;
    await expect(viewPlans).toContainText('View plans');

    // # Click View plans
    const [pricingPage] = await Promise.all([page.context().waitForEvent('page'), viewPlans.click()]);

    // * Verify the pricing page opens in a new tab
    expect(pricingPage.url()).toContain('pricing');
    await pricingPage.close();
});
