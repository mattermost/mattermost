// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Site URL cannot be cleared from System Console > Environment > Web Server
 */
test('MM-T3279 - Does not allow clearing site URL in System Console', {tag: ['@system_console']}, async ({pw}) => {
    // # Boot without MM_SERVICESETTINGS_SITEURL, which would make the Site URL read-only in the System Console
    await pw.ensureServerEnvUnset('MM_SERVICESETTINGS_SITEURL');

    const {adminUser, adminClient} = await pw.initSetup();
    const originalConfigSiteURL = (await adminClient.getConfig()).ServiceSettings.SiteURL;
    await adminClient.patchConfig({ServiceSettings: {SiteURL: testConfig.baseURL}});

    try {
        const {page} = await pw.testBrowser.login(adminUser);

        // # Navigate to System Console > Environment > Web Server and note the site URL value
        await page.goto('/admin_console/environment/web_server');
        const siteUrlInput = page.getByTestId('ServiceSettings.SiteURLinput');
        await expect(siteUrlInput).toBeVisible();
        const originalSiteURL = await siteUrlInput.inputValue();

        // * Verify the field is editable
        await expect(siteUrlInput).toBeEnabled();

        // # Clear the Site URL and save
        await siteUrlInput.clear();
        const saveButton = page.getByTestId('saveSetting');
        await saveButton.click();
        await expect(saveButton).toHaveText('Save');

        // * Verify the error message is shown
        await expect(page.getByTestId('errorMessage')).toContainText('Site URL cannot be cleared.');

        // # Reload the page
        await page.goto('/admin_console/environment/web_server');

        // * Verify the setting still has the original value
        await expect(page.getByTestId('ServiceSettings.SiteURLinput')).toHaveValue(originalSiteURL);
    } finally {
        // # Put the Site URL back to the value it had (the server refuses an empty one, so an unset value stays)
        if (originalConfigSiteURL) {
            await adminClient.patchConfig({ServiceSettings: {SiteURL: originalConfigSiteURL}});
        }
    }
});
