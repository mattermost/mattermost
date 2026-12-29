// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, patchConfigWithRestore, removePluginIfInstalled, test} from '@mattermost/playwright-lib';
import type {MarketplaceModal, PlaywrightExtended} from '@mattermost/playwright-lib';

import {githubPluginOld} from '../../plugins/helpers';

// A small plugin the live marketplace lists on its second page (it no longer lists the webex plugin)
const pluginId = 'com.mattermost.wrangler';
const errorMessage = 'Error connecting to the marketplace server';
const itemsPerPage = 15;
const pluginRowSelector = '[id^="marketplace-plugin-"]';

test.describe('Plugin Marketplace', () => {
    async function openMarketplace(pw: PlaywrightExtended) {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Enable Plugin Marketplace and the remote marketplace
        const restore = await patchConfigWithRestore(adminClient, {
            PluginSettings: {
                Enable: true,
                EnableMarketplace: true,
                EnableRemoteMarketplace: true,
                MarketplaceURL: 'https://api.integrations.mattermost.com',
            },
        });
        await removePluginIfInstalled(adminClient, pluginId);
        await removePluginIfInstalled(adminClient, githubPluginOld.id);

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Marketplace
        await channelsPage.globalHeader.openAppMarketplace();
        const marketplace = channelsPage.marketplaceModal;
        await marketplace.toBeVisible();

        // * Verify no error is shown and the plugin list is visible
        await expect(marketplace.container.getByText(errorMessage)).toHaveCount(0);
        await expect(marketplace.container.locator(pluginRowSelector).first()).toBeVisible();

        return {adminClient, channelsPage, marketplace, restore};
    }

    /**
     * @objective Verify the Marketplace modal can be closed.
     */
    test('should close the modal on demand', {tag: '@marketplace'}, async ({pw}) => {
        const {marketplace, restore} = await openMarketplace(pw);

        try {
            // * Verify the Marketplace is visible
            await marketplace.toBeVisible();

            // # Close the Marketplace modal
            await marketplace.close();

            // * Verify the Marketplace is no longer visible
            await marketplace.notToBeVisible();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify a plugin can be installed from the Marketplace listing and then offers Configure.
     */
    test('should install a plugin on demand', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, marketplace, restore} = await openMarketplace(pw);

        try {
            // * Verify the plugin is listed on the second page
            await marketplace.container.getByRole('button', {name: 'Next'}).click();
            const row = marketplace.pluginRow(pluginId);
            await expect(row).toBeVisible();

            // # Install the plugin
            await row.getByRole('button', {name: 'Install', exact: true}).click();

            // * Verify it shows "Configure" after installation
            await expect(row.getByRole('link', {name: 'Configure'})).toBeVisible({timeout: 60_000});
        } finally {
            await removePluginIfInstalled(adminClient, pluginId);
            await restore();
        }
    });

    /**
     * @objective Verify an outdated GitHub plugin shows an update prompt and can be updated from the Marketplace.
     */
    test('should prompt to update an old GitHub plugin from all plugins', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, channelsPage, marketplace, restore} = await openMarketplace(pw);

        try {
            // # Install the old version of the GitHub plugin
            await adminClient.installPluginFromUrl(githubPluginOld.url, true);
            const row = marketplace.pluginRow(githubPluginOld.id);

            // * Verify the plugin has an update prompt with an Update link
            await expect(row).toBeVisible();
            await expect(row.getByText('Update available')).toBeVisible();
            const updateLink = row.getByText('Update', {exact: true});
            await expect(updateLink).toBeVisible();

            // # Update the GitHub plugin
            await updateLink.click();

            // * Verify the confirmation modal is shown. Its dialog keeps the name "App Marketplace", so it is
            // * found by its title
            const confirmTitle = channelsPage.page.getByRole('heading', {name: 'Confirm Plugin Update'});
            const confirmDialog = channelsPage.page.getByRole('dialog').filter({has: confirmTitle});
            await expect(confirmTitle).toBeVisible();

            // # Confirm the update
            await confirmDialog.getByRole('button', {name: 'Update', exact: true}).click();

            // * Verify the confirmation modal is closed and the update prompt is gone
            await expect(confirmTitle).toHaveCount(0);
            await expect(row.getByText('Update available')).toHaveCount(0, {timeout: 60_000});

            // * Verify the plugin shows "Configure" and is still visible
            await expect(row.getByRole('link', {name: 'Configure'})).toBeVisible({timeout: 60_000});
        } finally {
            await removePluginIfInstalled(adminClient, githubPluginOld.id);
            await restore();
        }
    });

    /** Pages forward until the plugin's row is visible and returns it. */
    async function showPluginRow(marketplace: MarketplaceModal, pluginId: string): Promise<Locator> {
        const row = marketplace.pluginRow(pluginId);
        const next = marketplace.container.getByRole('button', {name: 'Next'});
        while (!(await row.isVisible()) && (await next.isEnabled())) {
            await next.click();
        }
        await expect(row).toBeVisible();
        return row;
    }

    /**
     * @objective Verify keyboard focus is placed inside the Marketplace modal when it is reopened.
     */
    test('MM-T2001 autofocus inside the Marketplace modal on open', {tag: '@marketplace'}, async ({pw}) => {
        const {channelsPage, marketplace, restore} = await openMarketplace(pw);

        try {
            // # Close and reopen the Marketplace
            await marketplace.close();
            await marketplace.notToBeVisible();
            await channelsPage.globalHeader.openAppMarketplace();
            await marketplace.toBeVisible();

            // * Verify the focused element is inside the Marketplace modal
            await expect
                .poll(() => marketplace.container.evaluate((el: HTMLElement) => el.contains(document.activeElement)))
                .toBe(true);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace renders one paginated list of plugins by default, without tabs or a search box.
     */
    test('render the list of all plugins by default', {tag: '@marketplace'}, async ({pw}) => {
        const {marketplace, restore} = await openMarketplace(pw);

        try {
            // # Read the plugins listed on the first page
            // * Verify the first page lists at most one page of plugins
            const rows = marketplace.container.locator(pluginRowSelector);
            expect(await rows.count()).toBeLessThanOrEqual(itemsPerPage);

            // * Verify there are no tabs and no search input
            await expect(marketplace.container.getByRole('tab')).toHaveCount(0);
            await expect(marketplace.container.getByRole('textbox')).toHaveCount(0);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify an installed plugin is still listed with a Configure link when the Marketplace is reopened.
     */
    test('render the list of installed plugins on demand', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, channelsPage, marketplace, restore} = await openMarketplace(pw);

        try {
            // # Install the plugin from the listing
            const row = await showPluginRow(marketplace, pluginId);
            await row.getByRole('button', {name: 'Install', exact: true}).click();
            await expect(row.getByRole('link', {name: 'Configure'})).toBeVisible({timeout: 60_000});

            // # Close and reopen the Marketplace
            await marketplace.close();
            await marketplace.notToBeVisible();
            await channelsPage.globalHeader.openAppMarketplace();
            await marketplace.toBeVisible();

            // * Verify the installed plugin is listed with a Configure link
            const reopenedRow = await showPluginRow(marketplace, pluginId);
            await expect(reopenedRow.getByRole('link', {name: 'Configure'})).toBeVisible();
        } finally {
            await removePluginIfInstalled(adminClient, pluginId);
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace listing can be paged forward and back.
     */
    test('should paginate the plugin list', {tag: '@marketplace'}, async ({pw}) => {
        const {marketplace, restore} = await openMarketplace(pw);

        try {
            const rows = marketplace.container.locator(pluginRowSelector);
            const previous = marketplace.container.getByRole('button', {name: 'Previous'});
            const next = marketplace.container.getByRole('button', {name: 'Next'});

            // * Verify the first page is full and Previous is disabled
            await expect(rows).toHaveCount(itemsPerPage);
            await expect(previous).toBeDisabled();
            const firstPageIds = await rows.evaluateAll((els: Element[]) => els.map((el) => el.id));

            // # Go to the next page
            await next.click();

            // * Verify a different set of plugins is listed
            await expect(previous).toBeEnabled();
            await expect(rows.first()).not.toHaveAttribute('id', firstPageIds[0]);

            // # Go back to the previous page
            await previous.click();

            // * Verify the first page is listed again
            await expect(rows.first()).toHaveAttribute('id', firstPageIds[0]);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace stays on the same page of the listing after installing a plugin from it.
     */
    test('should install a plugin from a later page and keep the page', {tag: '@marketplace'}, async ({pw}) => {
        const {adminClient, marketplace, restore} = await openMarketplace(pw);

        try {
            // # Go to the page that lists the plugin and install it
            const row = await showPluginRow(marketplace, pluginId);
            const previous = marketplace.container.getByRole('button', {name: 'Previous'});
            await expect(previous).toBeEnabled();
            await row.getByRole('button', {name: 'Install', exact: true}).click();

            // * Verify the plugin shows Configure while the same page is still displayed
            await expect(row.getByRole('link', {name: 'Configure'})).toBeVisible({timeout: 60_000});
            await expect(previous).toBeEnabled();
        } finally {
            await removePluginIfInstalled(adminClient, pluginId);
            await restore();
        }
    });

    /**
     * @objective Verify the Marketplace links to the web marketplace for discovering more integrations.
     */
    test('MM-T1986 link to the web marketplace', {tag: '@marketplace'}, async ({pw}) => {
        const {marketplace, restore} = await openMarketplace(pw);

        try {
            // # Locate the community integrations banner
            // * Verify the community integrations banner links to the web marketplace
            const link = marketplace.container.getByRole('link', {name: /Discover community integrations/});
            await expect(link).toBeVisible();
            await expect(link).toHaveAttribute('href', /^https:\/\/mattermost\.com\/marketplace(\?|$)/);
        } finally {
            await restore();
        }
    });
});
