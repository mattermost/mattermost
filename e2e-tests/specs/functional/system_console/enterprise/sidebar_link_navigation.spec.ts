// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {adminConsoleNavigation, urlPattern, verifyCanNavigate, verifyCannotNavigate} from './admin_console_navigation';

const SERVER_TYPE = 'enterprise';
const LICENSE_URL = '/admin_console/about/license';

test.describe('System Console - Enterprise', () => {
    /**
     * @objective Verify each System Console sidebar link navigates to its page on an Enterprise server, and links
     * not available for the edition are hidden and redirect to Edition and License.
     */
    adminConsoleNavigation.forEach((testCase, index) => {
        const canNavigate = testCase.type.includes(SERVER_TYPE);
        const title = `MM-T4262_${index + 1} ${canNavigate ? 'can' : 'cannot'} navigate to ${testCase.header}`;

        test(title, {tag: '@system_console'}, async ({pw}) => {
            await pw.ensureLicense();
            await pw.skipIfNoLicense();

            const {adminUser} = await pw.initSetup();

            // # Open the Edition and License page
            const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoPath(LICENSE_URL);
            await expect(page).toHaveURL(urlPattern(LICENSE_URL));
            await expect(systemConsolePage.sectionHeader()).toHaveText('Edition and License');

            if (canNavigate) {
                await verifyCanNavigate(systemConsolePage, testCase);
            } else {
                await verifyCannotNavigate(systemConsolePage, testCase, LICENSE_URL);
            }
        });
    });
});
