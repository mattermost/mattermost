// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, removePluginIfInstalled, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {githubPlugin} from '../../plugins/helpers';

const errorMessage = 'Error connecting to the marketplace server';

test.describe('Plugin Marketplace with the remote marketplace disabled', () => {
    async function openMarketplace(pw: PlaywrightExtended) {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Enable Plugin Marketplace and disable the remote marketplace and automatic prepackaged plugins
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: true,
                EnableMarketplace: true,
                EnableRemoteMarketplace: false,
                AutomaticPrepackagedPlugins: false,
            },
        });

        try {
            const {channelsPage} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Open the Marketplace
            await channelsPage.globalHeader.openAppMarketplace();
            await channelsPage.marketplaceModal.toBeVisible();

            return {adminClient, channelsPage, restore};
        } catch (error) {
            await restore();
            throw error;
        }
    }

    /**
     * @objective Verify the Marketplace lists only the plugins the server already has (prepackaged or installed) and shows no
     * error when the remote marketplace is disabled.
     */
    test('not display any plugins and no error bar', {tag: ['@marketplace', '@plugins_uninstall']}, async ({pw}) => {
        // # Open the Marketplace with the remote marketplace disabled
        const {adminClient, channelsPage, restore} = await openMarketplace(pw);

        try {
            const marketplace = channelsPage.marketplaceModal;

            // # Wait for the listing request to settle so a late plugin row or error bar would already be shown
            await channelsPage.page.waitForLoadState('networkidle');

            // * Verify no remote plugin is listed: the server always offers its prepackaged plugins, so the list matches what the server holds locally
            const localPlugins = await adminClient.getMarketplacePlugins('', true);
            await expect(marketplace.pluginRows).toHaveCount(localPlugins.length, {timeout: 20000});

            // * Verify no error is shown
            await expect(marketplace.text(errorMessage)).toHaveCount(0);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify a locally installed plugin is listed with a Configure link and no error is shown.
     */
    test('MM-T1979 display installed plugins', {tag: ['@marketplace', '@plugins_uninstall']}, async ({pw}) => {
        const {adminClient, channelsPage, restore} = await openMarketplace(pw);

        try {
            // # Install one plugin
            await adminClient.installPluginFromUrl(githubPlugin.url, true);

            // * Verify the installed plugin shows up with a Configure link
            const marketplace = channelsPage.marketplaceModal;
            await expect(marketplace.pluginRow(githubPlugin.id)).toBeVisible();
            await expect(marketplace.configureLink(githubPlugin.id)).toBeVisible();

            // * Verify no error is shown
            await expect(marketplace.text(errorMessage)).toHaveCount(0);
        } finally {
            await removePluginIfInstalled(adminClient, githubPlugin.id);
            await restore();
        }
    });
});
