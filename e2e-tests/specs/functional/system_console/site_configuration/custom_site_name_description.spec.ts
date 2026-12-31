// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, restoreConfigSectionsAfterEach, test} from '@mattermost/playwright-lib';

restoreConfigSectionsAfterEach(['TeamSettings']);

/**
 * @objective Verify the login page title, og:description meta tag, header and login card reflect the default and the
 * custom site name and description
 */
test(
    'MM-T5379 Should match title and custom description in root html',
    {tag: '@system_console'},
    async ({pw, page}) => {
        const defaultTitle = 'Mattermost';
        const defaultDescription = 'Log in';
        const customTitle = 'Custom site name';
        const customDescription = 'Custom description';

        const {adminClient} = await pw.initSetup();
        const headerLogoLink = pw.loginPage.header.logo;
        const ogDescription = pw.loginPage.ogDescription;
        const cardTitle = pw.loginPage.cardTitle;

        // # Visit the login page while logged out
        await pw.loginPage.goto();

        // * Verify that the head tag contains the default title and no og:description
        await expect(page).toHaveTitle(`${defaultDescription} - ${defaultTitle}`);
        await expect(ogDescription).toHaveCount(0);

        // * Verify that the header contains the default logo
        await expect(headerLogoLink).toHaveText('');
        await expect(headerLogoLink).toHaveAttribute('href', '/');
        await expect(pw.loginPage.header.logoIcon).toBeVisible();

        // * Verify that the login card contains the default description
        await expect(cardTitle).toHaveText(defaultDescription);

        // # Update the site name and custom description
        await adminClient.patchConfig({
            TeamSettings: {SiteName: customTitle, CustomDescriptionText: customDescription},
        });

        // # Visit the login page again
        await pw.loginPage.goto();

        // * Verify that the head tag contains the custom title and description
        await expect(page).toHaveTitle(`${defaultDescription} - ${customTitle}`);
        await expect(ogDescription).toHaveAttribute('content', customDescription);

        // * Verify that the header contains the custom title
        await expect(headerLogoLink).toHaveText(customTitle);
        await expect(headerLogoLink).toHaveAttribute('href', '/');

        // * Verify that the login card contains the custom description
        await expect(cardTitle).toHaveText(customDescription);
    },
);
