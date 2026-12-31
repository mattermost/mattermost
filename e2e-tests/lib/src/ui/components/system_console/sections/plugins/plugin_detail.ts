// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Plugins -> a plugin's own settings page (`/admin_console/plugins/plugin_<id>`)
 */
export default class PluginDetail {
    readonly container: Locator;

    readonly metadataPanel: Locator;
    readonly metadataStatus: Locator;
    readonly runningStatus: Locator;
    readonly unsavedChangesWarning: Locator;
    readonly removePluginDialog: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.metadataPanel = container.getByTestId('plugin-metadata-panel');
        this.metadataStatus = container.getByTestId('plugin-metadata-status');
        this.runningStatus = container.getByText('Running', {exact: true});
        // The warning may be shown outside the page content, so it is found from the page
        this.unsavedChangesWarning = page.getByText('Please save unsaved changes first');
        this.removePluginDialog = page.getByRole('dialog', {name: 'Remove plugin?'});
    }

    async toBeVisible() {
        await expect(this.metadataPanel).toBeVisible();
    }

    /** The enable switch (an input with an aria-checked state), whose click target is its label. */
    enableToggle(pluginId: string): Locator {
        return this.container.getByTestId(`PluginSettings.PluginStates.${pluginId.replace(/\./g, '+')}.Enable-button`);
    }

    /** The Compass switch input is not the hit target; clicks go through the `<label for>` that wraps its track. */
    enableToggleLabel(pluginId: string): Locator {
        return this.container.locator(
            `label[for="PluginSettings.PluginStates.${pluginId.replace(/\./g, '+')}.Enable"]`,
        );
    }

    /** A setting input of the plugin, found by its setting key. */
    settingInput(pluginId: string, settingKey: string): Locator {
        return this.container.getByTestId(`PluginSettings.Plugins.${pluginId.replace(/\./g, '+')}.${settingKey}input`);
    }

    actionsMenuButton(pluginId: string): Locator {
        return this.container.locator(`[id="plugin-actions-menu-button-${pluginId}"]`);
    }

    uninstallMenuItem(pluginId: string): Locator {
        return this.container.page().locator(`[id="plugin-actions-uninstall-${pluginId}"]`);
    }

    /** Opens the plugin actions menu and picks Uninstall. */
    async clickUninstall(pluginId: string) {
        await this.actionsMenuButton(pluginId).click();
        await this.uninstallMenuItem(pluginId).click();
    }
}
