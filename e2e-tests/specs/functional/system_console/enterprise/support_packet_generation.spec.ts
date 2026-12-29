// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function openSupportPacketModal(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser, adminClient} = await pw.initSetup();
    await adminClient.patchConfig({LogSettings: {FileLevel: 'ERROR'}});

    const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();

    // # Open the system menu and click Commercial Support
    await systemConsolePage.sidebar.header.openMenu();
    await page.getByRole('menuitem', {name: 'Commercial Support'}).click();

    // * Verify the Download Support Packet button is shown
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('button', {name: 'Download Support Packet'})).toBeVisible();
    return dialog;
}

/**
 * @objective Verify the Commercial Support dialog tells admins to set the log output and level before downloading a Support Packet.
 */
test('MM-T3849 Commercial Support Dialog UI - Licensed Server', {tag: '@system_console'}, async ({pw}) => {
    // # Open the Support Packet modal
    const dialog = await openSupportPacketModal(pw);

    // * Verify the warning about the logging settings is shown
    await expect(dialog).toContainText(
        'Before downloading the Support Packet, set Output Logs to File to true and set File Log Level to DEBUG here.',
    );
});

/**
 * @objective Verify the Commercial Support dialog links to the support ticket page and the Logging settings.
 */
test('MM-T3818 Commercial Support Dialog UI - Links', {tag: '@system_console'}, async ({pw}) => {
    // # Open the Support Packet modal
    const dialog = await openSupportPacketModal(pw);

    // * Verify the support ticket link points to the Customer Support Request page
    await expect(dialog.getByRole('link', {name: 'submit a support ticket'})).toHaveAttribute(
        'href',
        /https:\/\/support\.mattermost\.com\/hc\/en-us\/requests\/new/,
    );

    // * Verify the "here" link points to the Logging admin page
    await expect(dialog.getByRole('link', {name: 'here', exact: true})).toHaveAttribute(
        'href',
        /\/admin_console\/environment\/logging/,
    );
});
