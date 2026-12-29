// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Privacy Policy and Enterprise Edition Terms of Use links on Edition and License point to the public URLs.
 */
test(
    'MM-T899 Edition and License: Verify Privacy Policy link points to correct URL',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser} = await pw.initSetup();

        // # Open the System Console
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.goto();
        await systemConsolePage.toBeVisible();

        // * Verify each link is visible and has the expected public URL
        const links = [
            {text: 'Privacy Policy', link: 'https://mattermost.com/pl/privacy-policy/'},
            {text: 'Enterprise Edition Terms of Use', link: 'https://mattermost.com/pl/terms-of-use/'},
        ];
        for (const {text, link} of links) {
            const anchor = systemConsolePage.page.getByRole('link', {name: text});
            await anchor.scrollIntoViewIfNeeded();
            await expect(anchor).toBeVisible();
            await expect.poll(() => anchor.getAttribute('href')).toContain(link);
        }
    },
);
