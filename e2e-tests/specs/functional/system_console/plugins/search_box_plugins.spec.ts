// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

const plugins = [
    {
        id: 'antivirus',
        url: 'https://github.com/mattermost/mattermost-plugin-antivirus/releases/download/v0.1.2/antivirus-0.1.2.tar.gz',
        search: 'Anti',
        sidebarId: 'plugins/plugin_antivirus',
    },
    {
        id: 'mattermost-autolink',
        url: 'https://github.com/mattermost/mattermost-plugin-autolink/releases/download/v1.2.1/mattermost-autolink-1.2.1.tar.gz',
        search: 'Auto',
        sidebarId: 'plugins/plugin_mattermost-autolink',
    },
    {
        id: 'com.mattermost.aws-sns',
        url: 'https://github.com/mattermost/mattermost-plugin-aws-SNS/releases/download/v1.1.0/com.mattermost.aws-sns-1.1.0.tar.gz',
        search: 'AWS SN',
        sidebarId: 'plugins/plugin_com.mattermost.aws-sns',
    },
];

/**
 * @objective Verify individual plugins can be found and highlighted through the System Console search box
 */
test(
    'MM-T898 Individual plugins can be searched for via the System Console search box',
    {tag: ['@system_console', '@plugins_uninstall']},
    async ({pw}) => {
        const {adminClient, adminUser} = await pw.initSetup();

        // # Enable the plugin marketplace and install three plugins
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: true,
                EnableMarketplace: true,
                EnableRemoteMarketplace: true,
                MarketplaceURL: 'https://api.integrations.mattermost.com',
            },
        });

        try {
            for (const plugin of plugins) {
                await adminClient.installPluginFromUrl(plugin.url, true);
            }

            // # Open the System Console
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.goto();
            await systemConsolePage.toBeVisible();

            for (const plugin of plugins) {
                // # Search for the plugin name
                await systemConsolePage.sidebar.search(plugin.search);

                // * Verify the plugin's sidebar entry is highlighted
                await expect(systemConsolePage.sidebar.searchMatch(plugin.sidebarId)).toBeVisible();

                await systemConsolePage.sidebar.clearSearch();
            }
        } finally {
            await restore();
            const {active, inactive} = await adminClient.getPlugins();
            await Promise.allSettled(
                [...active, ...inactive]
                    .filter((p) => plugins.some((plugin) => plugin.id === p.id))
                    .map((p) => adminClient.removePlugin(p.id)),
            );
        }
    },
);
