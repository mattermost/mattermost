// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {duration} from '@/util';

export default class MarketplaceModal {
    readonly container: Locator;

    readonly closeButton;
    readonly nextButton;
    readonly previousButton;
    readonly pluginRows;
    readonly installButtons;
    readonly tabs;
    readonly textboxes;
    readonly communityIntegrationsLink;
    readonly updateConfirmTitle;
    readonly updateConfirmDialog;
    readonly updateConfirmButton;

    constructor(container: Locator) {
        this.container = container;

        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.nextButton = container.getByRole('button', {name: 'Next'});
        this.previousButton = container.getByRole('button', {name: 'Previous'});
        this.pluginRows = container.locator('[id^="marketplace-plugin-"]');
        this.installButtons = container.getByRole('button', {name: 'Install', exact: true});
        this.tabs = container.getByRole('tab');
        this.textboxes = container.getByRole('textbox');
        this.communityIntegrationsLink = container.getByRole('link', {name: /Discover community integrations/});

        // The update confirmation keeps the dialog name "App Marketplace", so it is found by its title
        const page = container.page();
        this.updateConfirmTitle = page.getByRole('heading', {name: 'Confirm Plugin Update'});
        this.updateConfirmDialog = page.getByRole('dialog').filter({has: this.updateConfirmTitle});
        this.updateConfirmButton = this.updateConfirmDialog.getByRole('button', {name: 'Update', exact: true});
    }

    /** Text shown in the modal, such as the "Error connecting to the marketplace server" message. */
    text(text: string): Locator {
        return this.container.getByText(text);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async notToBeVisible() {
        await expect(this.container).not.toBeVisible();
    }

    async close() {
        await this.closeButton.click();
    }

    /**
     * Locates a plugin's row by its manifest id (e.g. "com.mattermost.plugin-channel-export").
     * Uses an attribute-equals selector rather than a `#id` locator since manifest ids contain
     * dots, which have special meaning in compound CSS id selectors.
     */
    pluginRow(pluginId: string): Locator {
        return this.container.locator(`[id="marketplace-plugin-${pluginId}"]`);
    }

    /** The "Install" button of a plugin's row. */
    installButton(pluginId: string): Locator {
        return this.pluginRow(pluginId).getByRole('button', {name: 'Install', exact: true});
    }

    /** The "Configure" link of an installed plugin's row. */
    configureLink(pluginId: string): Locator {
        return this.pluginRow(pluginId).getByRole('link', {name: 'Configure'});
    }

    /** The "Update available" notice of a plugin's row. */
    updateAvailableText(pluginId: string): Locator {
        return this.pluginRow(pluginId).getByText('Update available');
    }

    /** The "Update" link of a plugin's row. */
    updateLink(pluginId: string): Locator {
        return this.pluginRow(pluginId).getByText('Update', {exact: true});
    }

    /** Pages forward until the plugin's row is visible and returns it. */
    async showPluginRow(pluginId: string): Promise<Locator> {
        const row = this.pluginRow(pluginId);
        while (!(await row.isVisible()) && (await this.nextButton.isEnabled())) {
            await this.nextButton.click();
        }
        await expect(row).toBeVisible();
        return row;
    }

    /**
     * Installs the first plugin in the list that isn't already installed (i.e. still shows an
     * "Install" button, as opposed to "Configure"), and waits for its button to flip to
     * "Configure". Returns the installed plugin's manifest id.
     */
    async installFirstAvailablePlugin(): Promise<string> {
        const installButton = this.installButtons.first();
        await expect(installButton).toBeVisible();

        const pluginId = await installButton.evaluate((el) => {
            const row = el.closest('[id^="marketplace-plugin-"]');
            return row ? row.id.replace('marketplace-plugin-', '') : null;
        });
        if (!pluginId) {
            throw new Error('Could not determine the plugin id for the first available "Install" button');
        }

        await installButton.click();
        await expect(this.configureLink(pluginId)).toBeVisible({
            timeout: duration.one_min,
        });

        return pluginId;
    }

    /**
     * Clicks "Configure" for the given plugin, which navigates to its System Console settings page.
     */
    async clickConfigure(pluginId: string) {
        await this.configureLink(pluginId).click();
    }
}
