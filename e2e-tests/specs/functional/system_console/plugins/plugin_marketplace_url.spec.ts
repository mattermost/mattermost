// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Plugin Marketplace URL setting is disabled when plugin uploads are disabled and enabled when they are enabled
 */
test(
    'MM-T4742 Plugin Marketplace URL should be disabled if EnableUploads are disabled',
    {tag: ['@system_console', '@plugin']},
    async ({pw}) => {
        // # Boot the server with plugin uploads disabled. EnableUploads can't be changed through the config API.
        await pw.ensureServerEnv('MM_PLUGINSETTINGS_ENABLEUPLOADS', 'false');

        const {adminClient, adminUser} = await pw.initSetup();
        const restore = await patchConfigWithRestore(adminClient, {PluginSettings: {Enable: true}});

        try {
            // # Open Plugin Management
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoPluginManagement();
            const marketplaceUrl = systemConsolePage.pluginManagement.marketplaceUrlInput;

            // * Verify the marketplace URL is disabled
            await expect(marketplaceUrl).toBeDisabled();

            // # Enable plugin uploads and reload
            await pw.ensureServerEnv('MM_PLUGINSETTINGS_ENABLEUPLOADS', 'true');
            await systemConsolePage.reload();

            // * Verify the marketplace URL is enabled
            await expect(marketplaceUrl).toBeEnabled();
        } finally {
            await restore();
        }
    },
);
