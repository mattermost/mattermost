// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveAndWaitForSettled, saveSettingButton} from '@/ui/components/system_console/base_components';
import ConfirmModal from '@/ui/components/confirm_modal';
import {duration} from '@/util';

/**
 * System Console -> Plugins -> Plugin Management
 */
export default class PluginManagement {
    readonly container: Locator;

    readonly pluginFileInput: Locator;
    readonly uploadButton: Locator;
    readonly saveButton: Locator;
    readonly marketplaceUrlInput: Locator;

    readonly enablePluginsTrue: Locator;
    readonly enablePluginsFalse: Locator;
    readonly enableMarketplaceTrue: Locator;
    readonly enableMarketplaceFalse: Locator;

    readonly restrictUnauthenticatedWebappPluginsTrue: Locator;
    readonly restrictUnauthenticatedWebappPluginsFalse: Locator;
    readonly restrictUnauthenticatedWebappPluginsHelpText: Locator;

    readonly installedPluginsHeading: Locator;
    readonly uploadSuccessMessage: Locator;
    readonly uploadDropzoneHint: Locator;
    readonly overwriteReview: Locator;
    readonly overwriteReviewUpgradeNotice: Locator;
    readonly overwriteSuccessMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        // A plain <input type="file">, no testid/id — exactly one on this page.
        this.pluginFileInput = container.locator('input[type="file"]');
        this.uploadButton = container.locator('#uploadPlugin');
        this.saveButton = saveSettingButton(container);
        this.marketplaceUrlInput = container.getByTestId('marketplaceUrlinput');

        this.enablePluginsTrue = container.getByTestId('enabletrue');
        this.enablePluginsFalse = container.getByTestId('enablefalse');
        this.enableMarketplaceTrue = container.getByTestId('enableMarketplacetrue');
        this.enableMarketplaceFalse = container.getByTestId('enableMarketplacefalse');

        this.installedPluginsHeading = container.page().getByText(/Installed Plugins/);
        this.uploadSuccessMessage = container.page().getByText(/Successfully uploaded plugin/);
        this.uploadDropzoneHint = container.page().getByText('Click or drop plugin bundle to upload');
        this.overwriteReview = container.page().getByTestId('plugin-upload-overwrite-review');
        this.overwriteReviewUpgradeNotice = this.overwriteReview.getByText('This upload upgrades the existing plugin.');
        // Its wording depends on how the page compares the old and new versions, so only the outcome is matched
        this.overwriteSuccessMessage = container
            .page()
            .getByText(/Successfully (upgraded|updated|replaced|downgraded) plugin/);

        this.restrictUnauthenticatedWebappPluginsTrue = container.getByTestId(
            'restrictUnauthenticatedWebappPluginstrue',
        );
        this.restrictUnauthenticatedWebappPluginsFalse = container.getByTestId(
            'restrictUnauthenticatedWebappPluginsfalse',
        );
        this.restrictUnauthenticatedWebappPluginsHelpText = container.getByTestId(
            'restrictUnauthenticatedWebappPluginshelp-text',
        );
    }

    async toBeVisible() {
        await expect(this.container.getByText('Plugin Management', {exact: true})).toBeVisible();
    }

    async save() {
        await saveAndWaitForSettled(this.saveButton);
    }

    /**
     * Locates an installed plugin's row by its manifest id.
     */
    pluginRow(pluginId: string): Locator {
        return this.container.getByTestId(pluginId);
    }

    async notToHavePlugin(pluginId: string) {
        await expect(this.pluginRow(pluginId)).not.toBeVisible();
    }

    /**
     * Removes the given plugin via its "Remove" control and confirms the "Remove plugin?" dialog.
     * The Enable/Remove controls in this list aren't real buttons or links (no ARIA role, no href),
     * so this uses a scoped text locator rather than getByRole.
     */
    async removePlugin(pluginId: string) {
        const row = this.pluginRow(pluginId);
        await row.getByText('Remove', {exact: true}).click();

        const confirmModal = new ConfirmModal(this.container.page().getByRole('dialog', {name: 'Remove plugin?'}));
        await confirmModal.toBeVisible();
        await confirmModal.confirm();
    }

    /**
     * Uploads a plugin bundle (.tar.gz) via the real <input type="file">, then clicks "Upload".
     * If a plugin with the same id is already installed, confirms the "Overwrite existing
     * plugin?" dialog that appears instead of failing.
     */
    async uploadPlugin(filePath: string) {
        await this.pluginFileInput.setInputFiles(filePath);
        await expect(this.uploadButton).toBeEnabled();
        await this.uploadButton.click();

        const overwriteDialog = this.container.page().getByRole('dialog', {name: 'Overwrite existing plugin?'});
        const sawOverwriteDialog = await overwriteDialog
            .waitFor({state: 'visible', timeout: duration.ten_sec})
            .then(() => true)
            .catch(() => false);
        if (sawOverwriteDialog) {
            await new ConfirmModal(overwriteDialog).confirm();
        }
    }

    /**
     * Clicks "Enable" on an already-installed plugin's row. Uploading a plugin does not
     * auto-enable it — this is always a separate step.
     */
    async enablePlugin(pluginId: string) {
        const row = this.pluginRow(pluginId);
        await row.getByText('Enable', {exact: true}).click();
    }

    async toBeEnabled(pluginId: string) {
        await expect(this.pluginRow(pluginId).getByText('Enable', {exact: true})).not.toBeVisible();
    }

    /** The title of an installed plugin's row. */
    rowTitle(pluginId: string): Locator {
        return this.pluginRow(pluginId).locator('strong');
    }

    /** A control of an installed plugin's row: Enable, Disable, Remove or Settings. They are not real buttons or links. */
    rowAction(pluginId: string, action: 'Enable' | 'Disable' | 'Remove' | 'Settings'): Locator {
        return this.pluginRow(pluginId).getByText(action, {exact: true});
    }

    /** Any text of an installed plugin's row, e.g. the reason a plugin failed to start. */
    rowMessage(pluginId: string, text: string): Locator {
        return this.pluginRow(pluginId).getByText(text);
    }

    notEnabledMessage(pluginId: string): Locator {
        return this.rowMessage(pluginId, 'This plugin is not enabled.');
    }

    runningMessage(pluginId: string): Locator {
        return this.rowMessage(pluginId, 'This plugin is running.');
    }

    failedToStartMessage(pluginId: string): Locator {
        return this.rowMessage(pluginId, 'This plugin failed to start.');
    }

    /** The id or the version shown in an installed plugin's row. */
    rowMetadata(pluginId: string, field: 'id' | 'version'): Locator {
        return this.pluginRow(pluginId).getByTestId(`plugin-metadata-${field}`);
    }

    /** The line of the overwrite review that shows an upgrade from the given version, e.g. "v0.8.0 → v0.11.0". */
    overwriteUpgradeLine(fromVersion: string): Locator {
        return this.overwriteReview.getByText(
            new RegExp(`^v${fromVersion.replace(/\./g, '\\.')} \u2192 v\\d+\\.\\d+\\.\\d+`),
        );
    }

    async disablePlugin(pluginId: string) {
        await this.rowAction(pluginId, 'Disable').click();
    }
}
