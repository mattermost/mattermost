// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify About Mattermost in the System Console menu opens the About modal with notice links opening in new tabs, the server version and the licensee.
 */
test('MM-T913 About opens About modal', {tag: '@system_console'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser} = await pw.initSetup();
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // # Open the System Console menu and the About modal
    const aboutModal = await systemConsolePage.sidebar.header.openAbout();

    // * Verify each notice link has the right destination, label and opens in a new tab
    const links = [
        {text: 'server', href: 'https://github.com/mattermost/mattermost-server/blob/master/NOTICE.txt'},
        {text: 'desktop', href: 'https://github.com/mattermost/desktop/blob/master/NOTICE.txt'},
        {text: 'mobile', href: 'https://github.com/mattermost/mattermost-mobile/blob/master/NOTICE.txt'},
    ];
    for (const {text, href} of links) {
        const link = aboutModal.container.locator(`a[href="${href}"]`);
        await expect(link).toHaveAttribute('target', '_blank');
        await expect(link).toContainText(text);
    }

    // * Verify the server version and licensee are shown
    await expect(aboutModal.versionInfo).toContainText('Server Version:');
    await expect(aboutModal.container.getByText('Licensed to:')).toBeVisible();
});
