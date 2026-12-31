// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, removePluginIfInstalled, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {githubPlugin} from '../../plugins/helpers';

const errorMessage = 'Error connecting to the marketplace server';

test.describe('Plugin Marketplace with an invalid marketplace URL', () => {
    async function openMarketplace(pw: PlaywrightExtended) {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Enable Plugin Marketplace and the remote marketplace with a URL that cannot be reached
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: true,
                EnableMarketplace: true,
                EnableRemoteMarketplace: true,
                MarketplaceURL: 'example.com',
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
     * @objective Verify the Marketplace shows an error when it cannot reach the marketplace server.
     */
    test('render an error bar', {tag: ['@marketplace', '@plugins_uninstall']}, async ({pw}) => {
        // # Open the Marketplace with an unreachable marketplace URL
        const {channelsPage, restore} = await openMarketplace(pw);

        try {
            // * Verify there is an error connecting to the marketplace server
            await expect(channelsPage.marketplaceModal.text(errorMessage)).toBeVisible();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace keeps showing the connection error when the marketplace is reopened.
     *
     * The streamlined Marketplace no longer has a search box, so this reopens the modal, which
     * refetches the listing, instead of filtering for "jira".
     */
    test('show an error bar on failing to filter', {tag: ['@marketplace', '@plugins_uninstall']}, async ({pw}) => {
        const {channelsPage, restore} = await openMarketplace(pw);

        try {
            const marketplace = channelsPage.marketplaceModal;
            await expect(marketplace.text(errorMessage)).toBeVisible();

            // # Close and reopen the Marketplace
            await marketplace.close();
            await marketplace.notToBeVisible();
            await channelsPage.globalHeader.openAppMarketplace();

            // * Verify there is still an error connecting to the marketplace server
            await expect(marketplace.text(errorMessage)).toBeVisible();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify an installed plugin is listed with a Configure link alongside the connection error.
     */
    test('display installed plugins and error bar', {tag: ['@marketplace', '@plugins_uninstall']}, async ({pw}) => {
        const {adminClient, channelsPage, restore} = await openMarketplace(pw);

        try {
            // # Install one plugin
            await adminClient.installPluginFromUrl(githubPlugin.url, true);

            // * Verify the installed plugin shows up with a Configure link
            const marketplace = channelsPage.marketplaceModal;
            await expect(marketplace.configureLink(githubPlugin.id)).toBeVisible();

            // * Verify there is an error connecting to the marketplace server
            await expect(marketplace.text(errorMessage)).toBeVisible();
        } finally {
            await removePluginIfInstalled(adminClient, githubPlugin.id);
            await restore();
        }
    });
});
