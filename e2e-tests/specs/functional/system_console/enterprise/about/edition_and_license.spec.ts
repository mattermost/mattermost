// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser} = await pw.initSetup();

    return {adminUser};
}

/**
 * @objective Verify the Edition and License page offers Upgrade to Enterprise Advanced for Enterprise licenses and no Compare Plans link.
 */
test(
    'License page shows upgrade to Enterprise Advanced for Enterprise licenses',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminUser} = await setup(pw);
        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Report an Enterprise license whatever tier the server is running, since the panel depends on the tier
        await page.route('**/api/v4/license/client*', async (route) => {
            const response = await route.fetch();
            const license = await response.json();
            await route.fulfill({
                response,
                json: {...license, SkuName: 'Enterprise', SkuShortName: 'enterprise'},
            });
        });

        // # Open Edition and License
        await page.goto('/admin_console/about/license');
        await systemConsolePage.header.toHaveTitle('Edition and License');

        // * Verify the Enterprise to Enterprise Advanced upgrade content
        const panel = page.locator('.EnterpriseEditionRightPannel');
        await expect(panel).toBeVisible();
        await expect(panel.locator('.upgrade-title')).toHaveText('Upgrade to Enterprise Advanced');
        for (const advantage of [
            'Dynamic attribute-based access controls',
            'Data spillage handling',
            'Burn-on-read messages',
            'Mobile biometrics & advanced security',
            'Automatic channel translations',
            'Channel banners',
            'And more...',
        ]) {
            await expect(panel.getByText(advantage)).toBeVisible();
        }
        await expect(panel.getByRole('button', {name: 'Contact Sales'})).toBeVisible();

        // * Verify the Compare Plans link is not shown for Enterprise licenses
        await expect(page.getByRole('link', {name: 'Compare Plans'})).toHaveCount(0);
    },
);
