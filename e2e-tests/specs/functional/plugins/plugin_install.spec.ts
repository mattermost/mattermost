// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {downloadPluginBundle, expect, removePluginIfInstalled, test} from '@mattermost/playwright-lib';

import {demoPlugin, pluginEnableToggleLabel, pluginEnableToggleTestId, pluginSettingInputTestId} from './helpers';

const longTimeout = 5 * 60 * 1000;

test.describe('Plugins Management', () => {
    test.beforeEach(async ({pw}) => {
        const {adminClient} = await pw.initSetup();
        await removePluginIfInstalled(adminClient, demoPlugin.id);
    });

    test.afterEach(async ({pw}) => {
        // The demo plugin is shared with other specs, so put it back as found
        await pw.ensureDemoPlugin();
    });

    /**
     * @objective Verify a plugin can be uploaded, enabled and disabled from Plugin Management with the right status text at each step.
     */
    test('MM-T2400 Plugins Management', {tag: ['@channels', '@system_console', '@plugins']}, async ({pw}) => {
        test.setTimeout(10 * 60 * 1000);
        const {adminUser} = await pw.initSetup();
        const bundlePath = await downloadPluginBundle(demoPlugin);
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page, pluginManagement} = systemConsolePage;

        // # Visit the plugin management page and upload the demo plugin
        await systemConsolePage.gotoPluginManagement();
        await pluginManagement.pluginFileInput.setInputFiles(bundlePath);

        // * The plugin is listed in its initial disabled state
        const row = pluginManagement.pluginRow(demoPlugin.id);
        await expect(row).toBeVisible({timeout: longTimeout});
        await expect(row.getByText('Enable', {exact: true})).toBeVisible();
        await expect(row.getByText('Remove', {exact: true})).toBeVisible();
        await expect(row.getByText('This plugin is not enabled.')).toBeVisible();

        // # Reload so the plugin's Settings link appears
        await page.reload();

        // * The disabled state shows Enable, Remove and Settings
        await expect(row).toBeVisible();
        await expect(row.getByText('Enable', {exact: true})).toBeVisible();
        await expect(row.getByText('Remove', {exact: true})).toBeVisible();
        await expect(row.getByText('Settings', {exact: true})).toBeVisible();
        await expect(row.getByText('This plugin is not enabled.')).toBeVisible();

        // # Enable the plugin
        await row.getByText('Enable', {exact: true}).click();

        // * It goes through the starting state to running
        await expect(row.getByText('This plugin is running.')).toBeVisible({timeout: longTimeout});

        // # Open the plugin settings page
        await row.getByText('Settings', {exact: true}).click();

        // * The status is also shown on the plugin settings page
        await expect(page.getByTestId('plugin-metadata-panel')).toBeVisible();
        await expect(page.getByText('Running', {exact: true})).toBeVisible();

        // # Return to Plugin Management and disable the plugin
        await systemConsolePage.gotoPluginManagement();
        await row.getByText('Disable', {exact: true}).click();

        // * The final state is disabled again
        await expect(row.getByText('This plugin is not enabled.')).toBeVisible({timeout: longTimeout});
        await expect(row.getByText('Enable', {exact: true})).toBeVisible();
    });

    /**
     * @objective Verify a plugin can be disabled, re-enabled and uninstalled from its own settings page.
     */
    test(
        'MM-T5714 Enable, disable and uninstall a plugin from its settings page',
        {tag: ['@channels', '@system_console', '@plugins']},
        async ({pw}) => {
            const {adminClient, adminUser} = await pw.initSetup();
            await adminClient.installPluginFromUrl(demoPlugin.url, true);
            await adminClient.enablePlugin(demoPlugin.id);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;
            await page.goto(`/admin_console/plugins/plugin_${demoPlugin.id}`);

            // * The enable toggle reflects the running state
            await expect(page.getByTestId('plugin-metadata-panel')).toBeVisible();
            const toggle = page.getByTestId(pluginEnableToggleTestId(demoPlugin.id));
            await expect(toggle).toHaveAttribute('aria-checked', 'true');
            await expect(toggle).toHaveAttribute('aria-label', 'Disable plugin');

            // # Disable the plugin from the settings page
            await pluginEnableToggleLabel(page, demoPlugin.id).click();

            // * It disables in place, without needing Save
            await expect(page.getByTestId('plugin-metadata-status')).toContainText('Not running');
            await expect(toggle).toHaveAttribute('aria-checked', 'false');
            await expect(toggle).toHaveAttribute('aria-label', 'Enable plugin');

            // # Re-enable the plugin from the settings page
            await pluginEnableToggleLabel(page, demoPlugin.id).click();
            await expect(page.getByTestId('plugin-metadata-status')).toContainText('Running');

            // # Uninstall the plugin from the settings page
            await page.locator(`[id="plugin-actions-menu-button-${demoPlugin.id}"]`).click();
            await page.locator(`[id="plugin-actions-uninstall-${demoPlugin.id}"]`).click();

            // * The confirmation dialog is shown
            const dialog = page.getByRole('dialog', {name: 'Remove plugin?'});
            await expect(dialog).toBeVisible();
            await dialog.locator('#confirmModalButton').click();

            // * It redirects to Plugin Management and the plugin is gone
            await expect(page).toHaveURL(/\/admin_console\/plugins\/plugin_management/);
            await expect(systemConsolePage.pluginManagement.pluginRow(demoPlugin.id)).toHaveCount(0);
        },
    );

    /**
     * @objective Verify plugin enable/uninstall actions on the settings page are blocked while there are unsaved changes.
     */
    test(
        'MM-T5715 Blocks plugin actions on the settings page when there are unsaved changes',
        {tag: ['@channels', '@system_console', '@plugins']},
        async ({pw}) => {
            const {adminClient, adminUser} = await pw.initSetup();
            await adminClient.installPluginFromUrl(demoPlugin.url, true);
            await adminClient.enablePlugin(demoPlugin.id);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;
            await page.goto(`/admin_console/plugins/plugin_${demoPlugin.id}`);

            // # Dirty a plugin setting without saving
            await page.getByTestId(pluginSettingInputTestId(demoPlugin.id, 'channelname')).fill('a_new_channel_name');

            // # Attempt to disable the plugin while unsaved changes exist
            const toggle = page.getByTestId(pluginEnableToggleTestId(demoPlugin.id));
            await pluginEnableToggleLabel(page, demoPlugin.id).click();

            // * The action is blocked with the expected warning and the plugin stays enabled
            await expect(page.getByText('Please save unsaved changes first')).toBeVisible();
            await expect(toggle).toHaveAttribute('aria-checked', 'true');

            // # Attempt to uninstall the plugin while unsaved changes exist
            await page.locator(`[id="plugin-actions-menu-button-${demoPlugin.id}"]`).click();
            await page.locator(`[id="plugin-actions-uninstall-${demoPlugin.id}"]`).click();

            // * The action is still blocked: no confirmation dialog, warning still shown
            await expect(page.getByRole('dialog', {name: 'Remove plugin?'})).toHaveCount(0);
            await expect(page.getByText('Please save unsaved changes first')).toBeVisible();
        },
    );
});
