// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

const marketplaceUrl = 'https://api.integrations.mattermost.com';

test.describe('Plugin Marketplace menu visibility', () => {
    /**
     * @objective Verify the Plugin Marketplace is not available to normal users.
     */
    test('MM-T1952 Plugin Marketplace is not available to normal users', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: true,
                EnableMarketplace: true,
                MarketplaceURL: marketplaceUrl,
            },
        });

        try {
            // # Log in as a non admin user
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify Plugin Marketplace does not exist in the product menu
            const menu = await channelsPage.globalHeader.openSwitchProductMenu();
            await expect(menu.marketplaceMenuItem).toHaveCount(0);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace is hidden when "Enable Marketplace" is false.
     */
    test(
        'MM-T1957 Marketplace is not available when "Enable Marketplace" is set to false',
        {tag: '@marketplace'},
        async ({pw}) => {
            const {adminClient, adminUser, team} = await pw.initSetup();
            const restore = await patchConfigWithRestore(adminClient, {
                PluginSettings: {
                    Enable: true,
                    EnableMarketplace: false,
                    MarketplaceURL: marketplaceUrl,
                },
            });

            try {
                const {channelsPage} = await pw.testBrowser.login(adminUser);
                await channelsPage.goto(team.name, 'town-square');
                await channelsPage.toBeVisible();

                // * Verify Plugin Marketplace does not exist in the product menu
                const menu = await channelsPage.globalHeader.openSwitchProductMenu();
                await expect(menu.marketplaceMenuItem).toHaveCount(0);
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the Marketplace is hidden when "Enable Plugins" is false.
     */
    test(
        'MM-T1959 Marketplace is not available when "Enable Plugins" is false',
        {tag: '@marketplace'},
        async ({pw}) => {
            const {adminClient, adminUser, team} = await pw.initSetup();
            const restore = await patchConfigWithRestore(adminClient, {
                PluginSettings: {
                    Enable: false,
                    EnableMarketplace: true,
                    MarketplaceURL: marketplaceUrl,
                },
            });

            try {
                const {channelsPage} = await pw.testBrowser.login(adminUser);
                await channelsPage.goto(team.name, 'town-square');
                await channelsPage.toBeVisible();

                // * Verify Plugin Marketplace does not exist in the product menu
                const menu = await channelsPage.globalHeader.openSwitchProductMenu();
                await expect(menu.marketplaceMenuItem).toHaveCount(0);
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the Marketplace becomes available after an admin enables plugins in the System Console.
     */
    test('MM-T1960 Marketplace is available when "Enable Plugins" is true', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: false,
                EnableMarketplace: true,
                MarketplaceURL: marketplaceUrl,
            },
        });

        try {
            // # Enable plugins from Plugin Management
            const {channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto('/admin_console/plugins/plugin_management');
            await expect(systemConsolePage.page.getByTestId('enablefalse')).toBeChecked();
            await systemConsolePage.page.getByTestId('enabletrue').check();
            await systemConsolePage.pluginManagement.save();

            // * Verify the Plugin Marketplace is available
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            const menu = await channelsPage.globalHeader.openSwitchProductMenu();
            await expect(menu.marketplaceMenuItem).toBeVisible();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace becomes available after an admin enables the marketplace in the System Console.
     */
    test(
        'MM-T1958 Marketplace is available when "Enable Marketplace" is set to true',
        {tag: '@marketplace'},
        async ({pw}) => {
            const {adminClient, adminUser, team} = await pw.initSetup();
            const restore = await patchConfigWithRestore(adminClient, {
                PluginSettings: {
                    Enable: true,
                    EnableMarketplace: false,
                    MarketplaceURL: marketplaceUrl,
                },
            });

            try {
                // # Enable the marketplace from Plugin Management
                const {channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto('/admin_console/plugins/plugin_management');
                await expect(systemConsolePage.page.getByTestId('enableMarketplacefalse')).toBeChecked();
                await systemConsolePage.page.getByTestId('enableMarketplacetrue').check();
                await systemConsolePage.pluginManagement.save();

                // * Verify the Plugin Marketplace is available
                await channelsPage.goto(team.name, 'town-square');
                await channelsPage.toBeVisible();
                const menu = await channelsPage.globalHeader.openSwitchProductMenu();
                await expect(menu.marketplaceMenuItem).toBeVisible();
            } finally {
                await restore();
            }
        },
    );
});
